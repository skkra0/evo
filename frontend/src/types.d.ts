type Point = {
  nutrition: number;
  water: number;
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
  orgs: Org[];
  stats: Stats;
};

/** @deprecated Tick player frame is binary extras-only; kept for docs/tools. */
type PlayerView = {
  type: "player";
  ownedOrgs: OwnedOrg[];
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
