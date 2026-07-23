import {
  game,
  initWorld,
  updateFromServer,
  applyPredictResult,
  type JoinPayload,
} from "./store.svelte";
import { decodePlayer, decodeShared, msgTypeOf } from "./binaryCodec";

const WS_URL: string =
  (import.meta.env.VITE_WS_URL as string | undefined) ?? "ws://localhost:8080";

const MSG_SHARED = 1;
const MSG_PLAYER = 2;

export type WsHandlers = {
  /** Fires once terrain arrives (again after a reconnect). */
  onWorldInit: (points: Point[][]) => void;
  /** Fires on each shared/player update pair, for the Pixi marker layer. */
  onOrgs: (ownedOrgs: Org[], allOrgs: Org[]) => void;
};

let socket: WebSocket | null = null;

export const connect = (handlers: WsHandlers) => {
  game.connection = "connecting";

  const ws = new WebSocket(WS_URL);
  ws.binaryType = "arraybuffer";
  socket = ws;

  let initialized = false;
  let pendingShared: SharedView | null = null;

  ws.onopen = () => {
    game.connection = "open";
  };

  ws.onmessage = (e) => {
    // First message is JSON init; predict replies stay JSON text.
    if (typeof e.data === "string") {
      const msg = JSON.parse(e.data);

      if (!initialized) {
        initialized = true;
        initWorld(msg.resources as Point[][]);
        handlers.onWorldInit(msg.resources as Point[][]);
        return;
      }

      if (msg.type === "predict") {
        applyPredictResult(msg as PredictResult);
      } else {
        console.error("unexpected text message", msg);
      }
      return;
    }

    if (!initialized) {
      console.error("unexpected binary before world init");
      return;
    }

    const buf = e.data as ArrayBuffer;
    const kind = msgTypeOf(buf);

    if (kind === MSG_SHARED) {
      try {
        pendingShared = decodeShared(buf);
      } catch (err) {
        console.error("decode shared", err);
        pendingShared = null;
      }
      return;
    }

    if (kind === MSG_PLAYER) {
      if (!pendingShared) return;
      try {
        const player = decodePlayer(buf);
        const ownedOrgs = updateFromServer(pendingShared, player.owned);
        handlers.onOrgs(ownedOrgs, pendingShared.orgs);
      } catch (err) {
        console.error("decode player", err);
      }
      pendingShared = null;
      return;
    }

    console.error("unexpected binary msgType", kind);
  };

  ws.onclose = () => {
    if (socket === ws) game.connection = "closed";
  };

  ws.onerror = () => ws.close();
};

export const sendJoin = (payload: JoinPayload) => {
  socket?.send(JSON.stringify({ action: 0, payload }));
};

export const sendPredict = (payload: PredictPayload) => {
  socket?.send(JSON.stringify({ action: 1, payload }));
};
