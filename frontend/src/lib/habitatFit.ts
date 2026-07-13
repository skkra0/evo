/**
 * Instant habitat diagnostics for the spawn dialog.
 * Mirrors formulas in backend/genes.go + organism.go — keep in sync.
 */

const MinResource = 1;
const MaxResource = 10;
const maxLowHP = 8;

export type HabitatFit = {
  waterMatch: "good" | "ok" | "poor";
  waterStress: number;
  /** Net intake − upkeep per resource at growth≈0 (young). */
  energyYoung: number;
  /** Net intake − upkeep per resource at growth=1 (adult). */
  energyAdult: number;
  energyLabel: "surplus" | "tight" | "deficit";
  /** Rough solo lifecycle on this tile only (no dispersal). */
  lifecycle: "likely" | "risky" | "unlikely";
  lifecycleHint: string;
  maxAge: number;
};

const currentMaxHP = (maxHPGrowth: number, growth: number): number => {
  const g = Math.min(1, Math.max(0, growth));
  const mult = 4;
  const ratio = Math.log1p(g * mult) / Math.log1p(mult);
  return MinResource + maxHPGrowth * ratio;
};

// 1.0 at maxHPGrowth<=1, linearly down to 0.5 at maxHPGrowth=20, clamped beyond.
const metabolismDampening = (maxHPGrowth: number): number =>
  Math.min(1, Math.max(0.5, 1 - 0.5 * (maxHPGrowth - 1) / 19));

const baseResourceCost = (genes: Genes): number =>
  genes.metabolism * metabolismDampening(genes.maxHPGrowth) + genes.aggression * 0.2;

const resourceCostAtGrowth = (genes: Genes, growth: number): number => {
  const cost = baseResourceCost(genes);
  const hp = currentMaxHP(genes.maxHPGrowth, growth);
  if (hp <= maxLowHP) {
    const discount = 0.5 * (maxLowHP - hp) / maxLowHP;
    return Math.max(0.3, cost * (1 - discount));
  }
  return cost;
};

// Mirrors getResourceMult tiers in backend/organism.go.
const resourceMult = (level: number): number => {
  const pct = Math.min(1, Math.max(0, level / MaxResource));
  if (pct <= 0) return -1;
  if (pct < 0.2) return -0.6;
  if (pct < 0.45) return 0;
  if (pct < 0.7) return 0.6;
  return 1;
};

const waterPreferenceStress = (tileWater: number, pref: number): number => {
  const diff = Math.abs(tileWater - pref);
  if (diff <= 0.7) return 0;
  return (diff - 0.7) * 0.6;
};

const energyMargin = (genes: Genes, tile: Point, growth: number): number => {
  const cost = resourceCostAtGrowth(genes, growth);
  // Solo tile: full share. Usable capped by dampened metabolism for each resource.
  const intakeCap = genes.metabolism * metabolismDampening(genes.maxHPGrowth);
  const nutrNet = Math.min(intakeCap, tile.nutrition) - cost;
  const waterNet = Math.min(intakeCap, tile.water) - cost;
  // Conservative: worst of the two resources drives starvation.
  return Math.min(nutrNet, waterNet);
};

const maxAge = (maxHPGrowth: number): number => 6 + maxHPGrowth * 2;

const reproductionCostNW = (genes: Genes): number =>
  genes.initialResources * genes.offspring;

/**
 * Deterministic sketch: walk a solo organism on this tile (no mutation/dispersal)
 * until death or maxAge+buffer, see if it can reproduce at least once with net-positive
 * adult energy and filled fertility/growth.
 */
const sketchLifecycle = (
  genes: Genes,
  tile: Point,
): { lifecycle: HabitatFit["lifecycle"]; hint: string } => {
  const ageLimit = maxAge(genes.maxHPGrowth);
  const adultEnergy = energyMargin(genes, tile, 1);
  const youngEnergy = energyMargin(genes, tile, 0);
  const stress = waterPreferenceStress(tile.water, genes.waterPreference);
  const reproNeed = reproductionCostNW(genes) + 3;

  if (adultEnergy < -0.5 && youngEnergy < 0) {
    return {
      lifecycle: "unlikely",
      hint: "Upkeep exceeds solo intake on this tile — founder will starve.",
    };
  }
  if (stress > 1.5) {
    return {
      lifecycle: "unlikely",
      hint: "Water preference is far from this tile; HP drains from stress.",
    };
  }
  if (adultEnergy < 0) {
    return {
      lifecycle: "risky",
      hint: "Adult energy is slightly negative — may grow then starve before banking offspring.",
    };
  }
  if (reproNeed > MaxResource) {
    return {
      lifecycle: "unlikely",
      hint: "Reproduction cost exceeds max stock — cannot bank enough to repro.",
    };
  }
  // Fertility/growth scale with metabolism rate; very low met + high IR is slow.
  const metabRate =
    Math.max(0.25, genes.metabolism / 3) * metabolismDampening(genes.maxHPGrowth);
  // Healthy steady state: viable orgs (this branch only runs when adultEnergy >= 0)
  // bank resources toward MaxResource, so getResourceBonus ≈ nutMult + watMult at
  // full = 2.0 (see getResourceBonus in organism.go).
  const bonusFactor = resourceMult(MaxResource) * 2; // = 2.0
  const fertPerTick =
    (0.02 + bonusFactor * 0.1) * metabRate / Math.sqrt(genes.initialResources);
  const growthPerTick = 0.2 * bonusFactor * metabRate;
  const ticksToAdult = Math.ceil(1 / Math.max(1e-6, growthPerTick));
  const ticksToFertile = Math.ceil(1 / Math.max(1e-6, fertPerTick));
  const ticksToReady = Math.max(ticksToAdult, ticksToFertile) + 5; // bank buffer
  if (ticksToReady > ageLimit) {
    return {
      lifecycle: "unlikely",
      hint: `Needs ~${ticksToReady} ticks to repro but max age is ~${ageLimit}.`,
    };
  }
  if (ticksToReady > ageLimit * 0.7 || stress > 0.5 || adultEnergy < 0.15) {
    return {
      lifecycle: "risky",
      hint: `May reach repro around tick ${ticksToReady} (max age ~${ageLimit}).`,
    };
  }
  return {
    lifecycle: "likely",
    hint: `Solo lifecycle looks viable before age ~${ageLimit}.`,
  };
};

export const computeHabitatFit = (genes: Genes, tile: Point): HabitatFit => {
  const stress = waterPreferenceStress(tile.water, genes.waterPreference);
  let waterMatch: HabitatFit["waterMatch"] = "good";
  if (stress > 1.2) waterMatch = "poor";
  else if (stress > 0) waterMatch = "ok";

  const energyYoung = energyMargin(genes, tile, 0);
  const energyAdult = energyMargin(genes, tile, 1);
  let energyLabel: HabitatFit["energyLabel"] = "surplus";
  if (energyAdult < -0.25) energyLabel = "deficit";
  else if (energyAdult < 0.2) energyLabel = "tight";

  const life = sketchLifecycle(genes, tile);

  return {
    waterMatch,
    waterStress: stress,
    energyYoung,
    energyAdult,
    energyLabel,
    lifecycle: life.lifecycle,
    lifecycleHint: life.hint,
    maxAge: maxAge(genes.maxHPGrowth),
  };
};
