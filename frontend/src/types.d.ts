type Point = {
  nutrition: number;
  water: number;
};

type Coord = {
  x: number;
  y: number;
};

/** Per-tile organism counts by player, from the shared binary frame. */
type TileOrgCounts = {
  x: number;
  y: number;
  counts: Record<number, number>;
};

type Genes = {
  aggression: number;
  initialResources: number;
  metabolism: number;
  maxHPGrowth: number;
  offspring: number;
  waterPreference: number;
};

type OrgStats = {
  offspring: number;
};

/** Public org snapshot (shared wire / OrgView). */
type Org = {
  id: number;
  playerID: number;
  x: number;
  y: number;
  /** Present only on owned orgs (player extras). */
  genes?: Genes;
  hp?: number;
  nutrition?: number;
  water?: number;
  growth?: number;
  fertility?: number;
  age?: number;
  orgStats?: OrgStats;
};

type OwnedOrg = Org & {
  genes: Genes;
  hp: number;
  nutrition: number;
  water: number;
  growth: number;
  fertility: number;
  age: number;
  orgStats: OrgStats;
};

type Stats = {
  tick: number;
  allTimeStats: {
    orgCount: number;
    deathCount: number;
    avgLifespan: number;
    avgOffspring: number;
  };
  // Capital T matches the backend's json tag (world.go).
  TickStats: {
    orgCount: number;
    avgAge: number;
    avgOffspring: number;
    avgGenes: Genes;
  };
};

type SharedView = {
  type: "shared";
  tick: number;
  tiles: TileOrgCounts[];
  stats: Stats;
};

/**
 * Incremental update to the previous tick's tile state. `changes` holds only
 * the tiles that changed, with absolute per-player counts; a count of 0 means
 * that player no longer has organisms on that tile.
 */
type SharedDelta = {
  type: "sharedDelta";
  tick: number;
  baseTick: number;
  changes: TileOrgCounts[];
  stats: Stats;
};

/** Either kind of shared-state update, as handed to the marker layer. */
type TileUpdate =
  | { type: "full"; tiles: TileOrgCounts[] }
  | { type: "delta"; changes: TileOrgCounts[] };

/** Outbound follow request (action: 2). Coord null unfollows. */
type FollowPayload = {
  coord: Coord | null;
  playerID: number;
};

/** Reply to a follow request, and later notice that the followed org died. */
type FollowResult = {
  type: "follow";
  ok: boolean;
  error?: string;
};

/** Solo-lineage Monte Carlo estimate from the backend (action: 1). */
type PredictResult = {
  type: "predict";
  requestId: string;
  horizon: number;
  trials: number;
  lineagePersistence: number;
  medianLivingAtEnd: number;
  medianTicksToRepro: number | null;
  neverReproRate: number;
  error?: string;
};

type PredictPayload = {
  stats: Genes;
  x: number;
  y: number;
  horizon?: number;
  trials?: number;
  requestId: string;
};

type PredictStatus = "idle" | "pending" | "ready" | "error";
