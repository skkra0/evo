import { Graphics, Sprite, Color, type Renderer } from "pixi.js";
import { TERRAIN, GRID_LINE } from "./lib/palette";

const lerp = (a: number, b: number, t: number) => a + (b - a) * t;

const mixColors = (a: Color, b: Color, t: number) =>
  new Color({
    r: lerp(a.red, b.red, t) * 255,
    g: lerp(a.green, b.green, t) * 255,
    b: lerp(a.blue, b.blue, t) * 255,
    a: lerp(a.alpha, b.alpha, t),
  });

const dryLowNutrition = new Color(TERRAIN.dryLowNutrition);
const dryHighNutrition = new Color(TERRAIN.dryHighNutrition);
const wetLowNutrition = new Color(TERRAIN.wetLowNutrition);
const wetHighNutrition = new Color(TERRAIN.wetHighNutrition);

/** Renders the terrain (plus hairline tile grid) into a single sprite. */
export const createTerrainSprite = (
  renderer: Renderer,
  points: Point[][],
  cellSize: number,
): Sprite => {
  const grid = new Graphics();
  for (let i = 0; i < points.length; i++) {
    for (let j = 0; j < points[i].length; j++) {
      const point = points[i][j];
      grid
        .rect(j * cellSize, i * cellSize, cellSize, cellSize)
        .fill(
          mixColors(
            mixColors(dryLowNutrition, dryHighNutrition, point.nutrition / 10),
            mixColors(wetLowNutrition, wetHighNutrition, point.nutrition / 10),
            point.water / 10,
          ),
        );
    }
  }

  const width = points[0].length * cellSize;
  const height = points.length * cellSize;
  for (let i = 1; i < points.length; i++) {
    grid.moveTo(0, i * cellSize).lineTo(width, i * cellSize);
  }
  for (let j = 1; j < points[0].length; j++) {
    grid.moveTo(j * cellSize, 0).lineTo(j * cellSize, height);
  }
  grid.stroke({ color: GRID_LINE.color, alpha: GRID_LINE.alpha, width: 1 });

  const texture = renderer.generateTexture(grid);
  grid.destroy();
  return new Sprite(texture);
};
