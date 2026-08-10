import {
  game,
  initWorld,
  applySharedView,
  applyOwnedTiles,
  applyFollowedOrg,
  applyFollowResult,
  applyPredictResult,
  requestFollow,
  resetForReconnect,
  type JoinPayload,
} from "./store.svelte";
import { decodeOrg, decodeShared, decodeSharedDelta, msgTypeOf } from "./binaryCodec";

const WS_URL: string =
  (import.meta.env.VITE_WS_URL as string | undefined) ?? "ws://localhost:8080";

const MSG_SHARED = 1;
const MSG_ORG_PRIVATE = 2;
const MSG_ORG_PUBLIC = 3;
const MSG_SHARED_DELTA = 4;

const ACTION_JOIN = 0;
const ACTION_PREDICT = 1;
const ACTION_FOLLOW = 2;
const ACTION_ABANDON = 3;

/** Resume token, minted by the server and replayed on the next connect. */
const TOKEN_KEY = "evo.session";

const BASE_RETRY_MS = 500;
const MAX_RETRY_MS = 30_000;
/**
 * Roughly matches the server's five-minute grace period: past this many
 * attempts the lineage is gone anyway, so we stop and let the player decide.
 */
const MAX_RETRIES = 10;

export type WsHandlers = {
  /** Fires once terrain arrives (again after a reconnect). */
  onWorldInit: (points: Point[][]) => void;
  /** Fires on each shared tick, for the Pixi per-tile marker layer. */
  onTiles: (update: TileUpdate) => void;
};

let socket: WebSocket | null = null;
/** Bumped per attempt, captured by that attempt's handlers. Tile state is
 *  cumulative across messages, so a straggling frame — or a close event — from
 *  a superseded socket must not touch the new connection's state. */
let generation = 0;
let handlers: WsHandlers | null = null;
let retryTimer: ReturnType<typeof setTimeout> | null = null;
let attempt = 0;
/** Follow target carried across a reconnect, captured before state is reset. */
let refollow: { coord: Coord; playerID: number; slot: number } | null = null;

/** localStorage throws in some privacy modes; a session that can't persist
 *  simply behaves like it always has — every connect is a new player. */
const readToken = (): string | null => {
  try {
    return localStorage.getItem(TOKEN_KEY);
  } catch {
    return null;
  }
};

const writeToken = (token: string) => {
  try {
    localStorage.setItem(TOKEN_KEY, token);
  } catch {
    /* ignore */
  }
};

const socketURL = (): string => {
  const url = new URL(WS_URL);
  const token = readToken();
  if (token) url.searchParams.set("token", token);
  return url.toString();
};

/** Exponential backoff, jittered so a server restart doesn't bring every
 *  client back in lockstep. */
const retryDelay = (n: number): number => {
  const capped = Math.min(BASE_RETRY_MS * 2 ** n, MAX_RETRY_MS);
  return capped / 2 + Math.random() * (capped / 2);
};

const cancelRetry = () => {
  if (retryTimer !== null) {
    clearTimeout(retryTimer);
    retryTimer = null;
  }
};

const scheduleRetry = () => {
  // Remember what we were watching before the reset clears it.
  const { status, coord, playerID, slot } = game.follow;
  refollow =
    status === "active" && coord && playerID !== null
      ? { coord, playerID, slot: slot ?? 0 }
      : null;

  // Everything cumulative belongs to the connection that produced it.
  resetForReconnect();

  if (attempt >= MAX_RETRIES) {
    game.connection = "closed";
    return;
  }

  const delay = retryDelay(attempt);
  attempt += 1;
  game.reconnectAttempt = attempt;
  game.connection = "reconnecting";
  retryTimer = setTimeout(open, delay);
};

const open = () => {
  if (!handlers) return;
  const active = handlers;

  cancelRetry();

  // Supersede any previous socket before opening the next one. The old one was
  // never closed here, which leaked it until the server's write deadline.
  const myGeneration = ++generation;
  const previous = socket;
  socket = null;
  previous?.close();

  const ws = new WebSocket(socketURL());
  ws.binaryType = "arraybuffer";
  socket = ws;

  game.connection = attempt === 0 ? "connecting" : "reconnecting";
  game.reconnectAttempt = attempt;

  let initialized = false;

  ws.onopen = () => {
    if (myGeneration !== generation) return;
    attempt = 0;
    game.reconnectAttempt = 0;
    game.connection = "open";
  };

  ws.onmessage = (e) => {
    if (myGeneration !== generation) return; // superseded socket

    // First message is JSON init; predict/follow replies stay JSON text.
    if (typeof e.data === "string") {
      const msg = JSON.parse(e.data);

      if (!initialized) {
        initialized = true;
        const resumed = msg.resumed === true;
        if (typeof msg.token === "string") writeToken(msg.token);
        initWorld(msg.resources as Point[][], msg.playerID as number, resumed);
        active.onWorldInit(msg.resources as Point[][]);

        // Only restore a follow when the server recognised us. Without a
        // resume our player ID changed and the old target is meaningless.
        if (resumed && refollow) {
          requestFollow(refollow.coord, refollow.playerID, refollow.slot);
          sendFollow(refollow.coord, refollow.playerID);
        }
        refollow = null;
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
        const update: TileUpdate = { type: "full", tiles: shared.tiles };
        applyOwnedTiles(update);
        active.onTiles(update);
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
        const update: TileUpdate = { type: "delta", changes: delta.changes };
        applyOwnedTiles(update);
        active.onTiles(update);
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
    if (myGeneration !== generation) return;
    socket = null;
    scheduleRetry();
  };

  ws.onerror = () => ws.close();
};

export const connect = (h: WsHandlers) => {
  handlers = h;
  attempt = 0;
  open();
};

/** Manual retry from the connection overlay: start the backoff over. */
export const reconnectNow = () => {
  attempt = 0;
  open();
};

/**
 * Actions are dropped rather than queued when the socket isn't open. Replaying
 * a queued join across a reconnect would spawn a second organism — joins are
 * unacknowledged, so the client can't tell whether the original landed.
 */
const send = (action: number, payload: unknown) => {
  if (socket?.readyState !== WebSocket.OPEN) {
    console.warn("dropped action", action, "— socket not open");
    return;
  }
  socket.send(JSON.stringify({ action, payload }));
};

export const sendJoin = (payload: JoinPayload) => send(ACTION_JOIN, payload);

export const sendPredict = (payload: PredictPayload) => send(ACTION_PREDICT, payload);

export const sendFollow = (coord: Coord | null, playerID: number) =>
  send(ACTION_FOLLOW, { coord, playerID } satisfies FollowPayload);

/** End this player's lineage: the server kills every organism they own. */
export const sendAbandon = () => send(ACTION_ABANDON, {});
