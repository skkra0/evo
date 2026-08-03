export type ConnectionStatus = "connecting" | "open" | "closed";
export type JoinPayload = { stats: Genes; x: number; y: number };
export type FollowStatus = "idle" | "pending" | "active" | "error";

const POP_HISTORY_LIMIT = 120;

export const game = $state({
  connection: "connecting" as ConnectionStatus,
  worldReady: false,
  tick: 0,
  stats: null as Stats | null,
  populationHistory: [] as { tick: number; count: number }[],
  playerID: -1,

  /** Join dialog + pick-spawn-on-map flow */
  joinOpen: false,
  picking: false,
  spawnAt: null as { x: number; y: number } | null,

  /** Latest lineage-success estimate for the spawn dialog */
  predictStatus: "idle" as PredictStatus,
  predictRequestId: null as string | null,
  predictResult: null as PredictResult | null,

  /** Tile under the cursor (canvas hover) */
  hover: null as {
    col: number;
    row: number;
    nutrition: number;
    water: number;
    clientX: number;
    clientY: number;
  } | null,

  /**
   * Followed organism. Clicking a per-player tile swatch sends a follow
   * request (status "pending"); the server resolves it to one organism at
   * that tile and streams per-tick updates for it ("active") until
   * unfollowed or it dies ("error", with a message).
   */
  follow: {
    status: "idle" as FollowStatus,
    coord: null as Coord | null,
    playerID: null as number | null,
    /** Which of the player's stacked dots on the tile was clicked (see
     *  organisms.ts), so re-clicking that same dot is a no-op but clicking a
     *  different one of that player's dots on the tile sends a new request. */
    slot: null as number | null,
    owned: false,
    org: null as Org | OwnedOrg | null,
    error: undefined as string | undefined,
  },
  /** Screen-space anchor for the follow popup, written by the Pixi ticker. */
  followScreen: { x: 0, y: 0 },
});

/** Static terrain; set once from the init message. Not reactive on purpose. */
export const world = {
  points: [] as Point[][],
  rows: 0,
  cols: 0,
};

export const getPoint = (row: number, col: number): Point | undefined =>
  world.points[row]?.[col];

export const initWorld = (points: Point[][], playerID: number) => {
  world.points = points;
  world.rows = points.length;
  world.cols = points[0]?.length ?? 0;
  game.playerID = playerID;
  game.worldReady = true;
};

/** Apply a shared frame's stats + population history. Both keyframes and
 *  deltas carry the stats block in full, so both land here; only tile counts
 *  differ, and those go straight to the Pixi marker layer (see ws.ts). */
export const applySharedView = (shared: { tick: number; stats: Stats }) => {
  game.tick = shared.tick;
  game.stats = shared.stats;

  game.populationHistory.push({
    tick: shared.tick,
    count: shared.stats.TickStats.orgCount,
  });
  if (game.populationHistory.length > POP_HISTORY_LIMIT) {
    game.populationHistory.shift();
  }
};

/** True while already pending/active on this exact dot, so re-clicking it
 *  doesn't send a new request — the backend picks an arbitrary org matching
 *  (coord, playerID) each time it resolves one, so resending could silently
 *  swap onto a different org in that player's cluster. Clicking a *different*
 *  dot of the same player on the same tile (different slot) still requests. */
export const isFollowingTarget = (coord: Coord, playerID: number, slot: number): boolean =>
  (game.follow.status === "pending" || game.follow.status === "active") &&
  game.follow.coord?.x === coord.x &&
  game.follow.coord?.y === coord.y &&
  game.follow.playerID === playerID &&
  game.follow.slot === slot;

/** Clicked a tile swatch: mark the request in flight and wait for either a
 *  FollowResult (rejection) or the first followed-org stream message. */
export const requestFollow = (coord: Coord, playerID: number, slot: number) => {
  game.follow = {
    status: "pending",
    coord,
    playerID,
    slot,
    owned: playerID === game.playerID,
    org: null,
    error: undefined,
  };
};

/** Server reply to a follow request, or a later "your followed org died" notice. */
export const applyFollowResult = (result: FollowResult) => {
  if (result.ok) return; // live data arrives via applyFollowedOrg below
  game.follow = {
    status: "error",
    coord: game.follow.coord,
    playerID: game.follow.playerID,
    slot: game.follow.slot,
    owned: game.follow.owned,
    org: null,
    error: result.error,
  };
};

export const applyFollowedOrg = (owned: boolean, org: Org | OwnedOrg) => {
  game.follow = {
    status: "active",
    coord: { x: org.x, y: org.y },
    playerID: org.playerID,
    slot: game.follow.slot,
    owned,
    org,
    error: undefined,
  };
};

export const clearFollow = () => {
  game.follow = {
    status: "idle",
    coord: null,
    playerID: null,
    slot: null,
    owned: false,
    org: null,
    error: undefined,
  };
};

export const beginPredict = (requestId: string) => {
  game.predictRequestId = requestId;
  game.predictStatus = "pending";
};

export const applyPredictResult = (result: PredictResult) => {
  // Drop stale replies when the user has already requested a newer estimate.
  if (result.requestId !== game.predictRequestId) return;
  game.predictResult = result;
  game.predictStatus = result.error ? "error" : "ready";
};

export const clearPredict = () => {
  game.predictStatus = "idle";
  game.predictRequestId = null;
  game.predictResult = null;
};
