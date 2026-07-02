/**
 * Shared color constants so the Pixi canvas and DOM chrome agree.
 * Categorical player palette validated for the dark surface
 * (CVD floor band — identity is never color-alone: owned markers get a
 * ring and the popup labels every organism).
 */

export const OWNED_COLOR = "#3987e5"; // categorical slot 1 (blue) = you

/** Slots 2–8 in validated adjacency order, assigned to opponents in join order. */
export const OPPONENT_COLORS = [
  "#199e70", // aqua
  "#c98500", // yellow
  "#008300", // green
  "#9085e9", // violet
  "#e66767", // red
  "#d55181", // magenta
  "#d95926", // orange
] as const;

const assigned = new Map<number, string>();

/** Stable per-player color, assigned in join order. Canvas and DOM share it. */
export const playerColor = (playerID: number): string => {
  let color = assigned.get(playerID);
  if (!color) {
    color = OPPONENT_COLORS[assigned.size % OPPONENT_COLORS.length];
    assigned.set(playerID, color);
  }
  return color;
};

/** Resource bars: nutrition reads green, water reads blue. 0–10 scale. */
export const RESOURCE_MAX = 10;
export const NUTRITION_COLOR = "#199e70";
export const WATER_COLOR = "#3987e5";

/** Terrain anchors: nutrition (low→high) mixed across dryness (dry→wet). */
export const TERRAIN = {
  dryLowNutrition: "#e8d5b0",
  dryHighNutrition: "#4a3120",
  wetLowNutrition: "#a3c455",
  wetHighNutrition: "#0d5230",
} as const;

/** Hairline drawn between tiles, matches surface-0 at low alpha. */
export const GRID_LINE = { color: 0x121211, alpha: 0.18 } as const;

/** Canvas letterbox behind the world (surface-0). */
export const CANVAS_BG = "#121211";
