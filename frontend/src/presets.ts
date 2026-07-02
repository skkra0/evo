// Gene ranges: backend clamps to >= 1 (MinGene); MaxGene is 10.
// maxHPGrowth / initialResources tolerate higher values by design.
export type GeneMeta = {
  key: keyof Genes;
  label: string;
  hint: string;
  min: number;
  max: number;
};

export const geneMeta: GeneMeta[] = [
  { key: "metabolism", label: "Metabolism", hint: "Base resource consumption rate", min: 1, max: 10 },
  { key: "maxHPGrowth", label: "Max HP Growth", hint: "Durability, at the cost of higher consumption", min: 1, max: 20 },
  { key: "aggression", label: "Aggression", hint: "Competitive bonus when sharing a tile", min: 1, max: 10 },
  { key: "offspring", label: "Offspring", hint: "Number of offspring per reproduction", min: 1, max: 10 },
  { key: "initialResources", label: "Initial Resources", hint: "Starting water and nutrition of offspring", min: 1, max: 20 },
  { key: "waterPreference", label: "Water Preference", hint: "Preferred tile water level", min: 1, max: 10 },
];

const LowMetabolism: Genes = {
  metabolism: 1,
  maxHPGrowth: 10,
  offspring: 2,
  initialResources: 2,
  aggression: 1,
  waterPreference: 3,
};

const AverageEverything: Genes = {
  metabolism: 5,
  maxHPGrowth: 15,
  offspring: 2,
  initialResources: 3,
  aggression: 1,
  waterPreference: 8,
};

export const presets: Record<string, Genes> = {
  "Average Everything": AverageEverything,
  "Low Metabolism": LowMetabolism,
};
