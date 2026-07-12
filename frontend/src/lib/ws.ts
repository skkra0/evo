import {
  game,
  initWorld,
  updateFromServer,
  applyPredictResult,
  type JoinPayload,
} from "./store.svelte";

const WS_URL: string =
  (import.meta.env.VITE_WS_URL as string | undefined) ?? "ws://localhost:8080";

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
  socket = ws;

  let initialized = false;
  let pendingShared: SharedView | null = null;

  ws.onopen = () => {
    game.connection = "open";
  };

  ws.onmessage = (e) => {
    const msg = JSON.parse(e.data);

    if (!initialized) {
      initialized = true;
      initWorld(msg.resources as Point[][]);
      handlers.onWorldInit(msg.resources as Point[][]);
      return;
    }

    if (msg.type === "shared") {
      pendingShared = msg as SharedView;
    } else if (msg.type === "player") {
      if (pendingShared) {
        const player = msg as PlayerView;
        updateFromServer(pendingShared, player);
        handlers.onOrgs(player.ownedOrgs, pendingShared.orgs);
        pendingShared = null;
      }
    } else if (msg.type === "predict") {
      applyPredictResult(msg as PredictResult);
    } else {
      console.error("unexpected message", msg);
    }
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
