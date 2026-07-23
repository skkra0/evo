import { SvelteMap } from "svelte/reactivity";

export type ConnectionStatus = "connecting" | "open" | "closed";
export type JoinPayload = { stats: Genes; x: number; y: number };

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

  /** Organism popup: selection + screen-space anchor written by the Pixi ticker */
  selected: null as { id: number; owned: boolean } | null,
  selectedScreen: { x: 0, y: 0 },
});

/** Live organisms, keyed by id. Owned entries carry genes/orgStats. */
export const orgs = new SvelteMap<number, Org>();

/** Static terrain; set once from the init message. Not reactive on purpose. */
export const world = {
  points: [] as Point[][],
  rows: 0,
  cols: 0,
};

export const getPoint = (row: number, col: number): Point | undefined =>
  world.points[row]?.[col];

export const initWorld = (points: Point[][]) => {
  world.points = points;
  world.rows = points.length;
  world.cols = points[0]?.length ?? 0;
  game.worldReady = true;
};

/** Private fields for owned orgs (binary player frame). */
export type OwnedExtra = {
  id: number;
  hp: number;
  nutrition: number;
  water: number;
  growth: number;
  fertility: number;
  age: number;
  genes: Genes;
  orgStats: OrgStats;
};

/**
 * Apply a shared snapshot + owned extras. Returns full owned org objects for the
 * marker layer (public fields from shared, private detail from extras).
 */
export const updateFromServer = (
  shared: SharedView,
  ownedExtras: OwnedExtra[],
): OwnedOrg[] => {
  game.tick = shared.tick;
  game.stats = shared.stats;

  const count = shared.stats?.TickStats?.orgCount ?? shared.orgs.length;
  game.populationHistory.push({ tick: shared.tick, count });
  if (game.populationHistory.length > POP_HISTORY_LIMIT) {
    game.populationHistory.shift();
  }

  const extraById = new Map(ownedExtras.map((e) => [e.id, e]));
  const ownedOrgs: OwnedOrg[] = [];

  const seen = new Set<number>();
  for (const org of shared.orgs) {
    const extra = extraById.get(org.id);
    if (extra) {
      const full: OwnedOrg = {
        id: org.id,
        playerID: org.playerID,
        x: org.x,
        y: org.y,
        hp: extra.hp,
        nutrition: extra.nutrition,
        water: extra.water,
        growth: extra.growth,
        fertility: extra.fertility,
        age: extra.age,
        genes: extra.genes,
        orgStats: extra.orgStats,
      };
      orgs.set(org.id, full);
      ownedOrgs.push(full);
      if (game.playerID < 0) game.playerID = org.playerID;
    } else {
      orgs.set(org.id, org);
    }
    seen.add(org.id);
  }
  for (const id of orgs.keys()) {
    if (!seen.has(id)) orgs.delete(id);
  }
  return ownedOrgs;
};

export const selectOrganism = (id: number, owned: boolean) => {
  game.selected = { id, owned };
};

export const clearSelection = () => {
  game.selected = null;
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
