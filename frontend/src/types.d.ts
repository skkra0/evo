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

type Org = {
  id: number;
  playerID: number;
  genes?: Genes;
  nutrition: number;
  water: number;
  hp: number;
  growth: number;
  fertility: number;
  age: number;
  x: number;
  y: number;
  orgStats?: OrgStats;
};

type OwnedOrg = Org & { genes: Genes; orgStats: OrgStats };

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

type PlayerView = {
  type: "player";
  ownedOrgs: OwnedOrg[];
};
