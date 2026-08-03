import {
  game,
  initWorld,
  applySharedView,
  applyFollowedOrg,
  applyFollowResult,
  applyPredictResult,
  type JoinPayload,
} from "./store.svelte";
import { decodeOrg, decodeShared, decodeSharedDelta, msgTypeOf } from "./binaryCodec";

const WS_URL: string =
  (import.meta.env.VITE_WS_URL as string | undefined) ?? "ws://localhost:8080";

const MSG_SHARED = 1;
const MSG_ORG_PRIVATE = 2;
const MSG_ORG_PUBLIC = 3;
const MSG_SHARED_DELTA = 4;

export type WsHandlers = {
  /** Fires once terrain arrives (again after a reconnect). */
  onWorldInit: (points: Point[][]) => void;
  /** Fires on each shared tick, for the Pixi per-tile marker layer. */
  onTiles: (update: TileUpdate) => void;
};

let socket: WebSocket | null = null;
/** Bumped per connect(), captured by that attempt's handlers. Tile state is
 *  now cumulative across messages, so a straggling frame from a superseded
 *  socket must not patch the new connection's state. */
let generation = 0;

export const connect = (handlers: WsHandlers) => {
  game.connection = "connecting";

  const ws = new WebSocket(WS_URL);
  ws.binaryType = "arraybuffer";
  socket = ws;

  const myGeneration = ++generation;
  let initialized = false;

  ws.onopen = () => {
    game.connection = "open";
  };

  ws.onmessage = (e) => {
    if (myGeneration !== generation) return; // superseded socket

    // First message is JSON init; predict/follow replies stay JSON text.
    if (typeof e.data === "string") {
      const msg = JSON.parse(e.data);

      if (!initialized) {
        initialized = true;
        initWorld(msg.resources as Point[][], msg.playerID as number);
        handlers.onWorldInit(msg.resources as Point[][]);
        return;
      }

      if (msg.type === "predict") {
        applyPredictResult(msg as PredictResult);
      } else if (msg.type === "follow") {
        applyFollowResult(msg as FollowResult);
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
        const shared = decodeShared(buf);
        applySharedView(shared);
        handlers.onTiles({ type: "full", tiles: shared.tiles });
      } catch (err) {
        console.error("decode shared", err);
      }
      return;
    }

    if (kind === MSG_SHARED_DELTA) {
      try {
        const delta = decodeSharedDelta(buf);
        // Stats ride on every frame in full, so this path is the same as a
        // keyframe's; only the tile update is incremental.
        applySharedView(delta);
        handlers.onTiles({ type: "delta", changes: delta.changes });
      } catch (err) {
        console.error("decode shared delta", err);
      }
      return;
    }

    if (kind === MSG_ORG_PRIVATE || kind === MSG_ORG_PUBLIC) {
      try {
        const decoded = decodeOrg(buf);
        applyFollowedOrg(decoded.owned, decoded.org);
      } catch (err) {
        console.error("decode org", err);
      }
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

export const sendFollow = (coord: Coord | null, playerID: number) => {
  const payload: FollowPayload = { coord, playerID };
  socket?.send(JSON.stringify({ action: 2, payload }));
};
