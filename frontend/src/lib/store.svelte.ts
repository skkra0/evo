export type ConnectionStatus = "connecting" | "reconnecting" | "open" | "closed";
export type JoinPayload = { stats: Genes; x: number; y: number };
export type FollowStatus = "idle" | "pending" | "active" | "error";

const POP_HISTORY_LIMIT = 120;

export const game = $state({
  connection: "connecting" as ConnectionStatus,
  /** Retry number while reconnecting, for the overlay's progress copy. */
  reconnectAttempt: 0,
  worldReady: false,
  tick: 0,
  stats: null as Stats | null,
  populationHistory: [] as { tick: number; count: number }[],
  playerID: -1,

  /**
   * True when the server accepted our resume token, meaning the organisms we
   * had before the drop may still be alive. Cleared once the player answers
   * the resume prompt (see LineageDialog).
   */
  resumed: false,
  /** How many organisms this player currently owns; see applyOwnedTiles. */
  ownedCount: 0,

  /** Join dialog + pick-spawn-on-map flow */
  joinOpen: false,
  picking: false,
  spawnAt: null as { x: number; y: number } | null,
  /** Confirmation before ending the current lineage. */
  endLineageOpen: false,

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

/**
 * This player's organism count per tile, keyed "x,y". The full cumulative tile
 * model lives in the Pixi marker layer (organisms.ts); the UI only needs to
 * know whether *we* have a lineage, so we keep just our own slice of it here.
 * Not reactive — game.ownedCount is the reactive view of it.
 */
const ownedTiles = new Map<string, number>();

export const getPoint = (row: number, col: number): Point | undefined =>
  world.points[row]?.[col];

export const initWorld = (
  points: Point[][],
  playerID: number,
  resumed: boolean,
) => {
  world.points = points;
  world.rows = points.length;
  world.cols = points[0]?.length ?? 0;
  game.playerID = playerID;
  game.resumed = resumed;
  game.worldReady = true;
};

/**
 * Track how many organisms this player owns, from the same tile stream the
 * marker layer consumes.
 *
 * Delta entries carry absolute per-(tile, player) counts rather than
 * increments, so a running total only needs each tile's previous value — no
 * second copy of the whole world.
 */
export const applyOwnedTiles = (update: TileUpdate) => {
  const mine = game.playerID;

  if (update.type === "full") {
    ownedTiles.clear();
    let total = 0;
    for (const tile of update.tiles) {
      const n = tile.counts[mine] ?? 0;
      if (n > 0) {
        ownedTiles.set(`${tile.x},${tile.y}`, n);
        total += n;
      }
    }
    game.ownedCount = total;
  } else {
    for (const tile of update.changes) {
      if (!(mine in tile.counts)) continue;
      const key = `${tile.x},${tile.y}`;
      // 0 means we left the tile; a real count is always >= 1.
      const next = tile.counts[mine];
      game.ownedCount += next - (ownedTiles.get(key) ?? 0);
      if (next > 0) ownedTiles.set(key, next);
      else ownedTiles.delete(key);
    }
  }

  // Owning nothing settles the resume question: there is no lineage left to
  // resume. Checked here rather than only on a keyframe because a lineage
  // usually dies out via deltas — including while the prompt is on screen,
  // where the dialog closes itself without telling us. A stale `resumed` would
  // then re-open the prompt the moment the player spawns something new, about
  // an organism they just created.
  //
  // After the loop, never inside it: one delta batch can carry a tile emptying
  // and another filling, so the running total may dip through 0 mid-update.
  if (game.ownedCount === 0) game.resumed = false;
};

/**
 * Drop everything tied to the previous connection. Cumulative state (tile
 * counts, population history) would otherwise splice the old session's data
 * onto the new one. playerID survives: it is only replaced once the new init
 * message arrives, so the marker layer keeps colouring our organisms correctly
 * in the meantime.
 */
export const resetForReconnect = () => {
  game.tick = 0;
  game.stats = null;
  game.populationHistory = [];
  game.ownedCount = 0;
  ownedTiles.clear();

  game.picking = false;
  game.spawnAt = null;
  game.endLineageOpen = false;

  clearPredict();
  clearFollow();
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
