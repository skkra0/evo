import { Application, Graphics, type Sprite } from "pixi.js";
import { Viewport } from "pixi-viewport";
import { createTerrainSprite } from "./grid";
import { Organisms } from "./organisms";
import { game, orgs, getPoint, clearSelection, selectOrganism } from "./lib/store.svelte";
import { CANVAS_BG } from "./lib/palette";

export const GameView = async () => {
  let viewport: Viewport | undefined;
  let terrain: Sprite | undefined;

  const app = new Application();
  await app.init({ resizeTo: window, autoDensity: true, background: CANVAS_BG });

  Object.assign(app.canvas.style, {
    position: "fixed",
    top: "0",
    left: "0",
    width: "100%",
    height: "100%",
  });

  document.querySelector("#app")!.appendChild(app.canvas);

  const cellSize = 50;

  const organisms = Organisms(selectOrganism, cellSize);
  const highlight = new Graphics();

  const createViewport = (worldWidth: number, worldHeight: number) => {
    viewport = new Viewport({
      screenWidth: window.innerWidth,
      screenHeight: window.innerHeight,
      worldWidth,
      worldHeight,
      events: app.renderer.events,
    });

    app.stage.addChild(viewport);

    viewport
      .drag()
      .pinch()
      .wheel()
      .decelerate()
      .clamp({ direction: "all" })
      .clampZoom({ minScale: 0.75, maxScale: 2 });

    viewport.on("pointertap", (e) => {
      const world = e.getLocalPosition(viewport!);
      const col = Math.floor(world.x / cellSize);
      const row = Math.floor(world.y / cellSize);

      if (game.picking) {
        if (getPoint(row, col)) {
          game.spawnAt = { x: col, y: row };
          game.picking = false;
          game.joinOpen = true;
        }
        return;
      }
      clearSelection();
    });

    viewport.on("pointermove", (e) => {
      // Pixi tracks moves document-wide; ignore ones over DOM chrome panels.
      if (!(e.nativeEvent.target instanceof HTMLCanvasElement)) {
        game.hover = null;
        return;
      }
      const world = e.getLocalPosition(viewport!);
      const col = Math.floor(world.x / cellSize);
      const row = Math.floor(world.y / cellSize);
      const point = getPoint(row, col);

      if (!point) {
        game.hover = null;
        return;
      }
      game.hover = {
        col,
        row,
        nutrition: point.nutrition,
        water: point.water,
        clientX: e.clientX,
        clientY: e.clientY,
      };
      if (terrain) terrain.cursor = game.picking ? "crosshair" : "default";
    });

    viewport.on("pointerleave", () => {
      game.hover = null;
    });

    window.addEventListener("resize", () => {
      viewport!.resize(window.innerWidth, window.innerHeight);
    });

    // Selection ring + popup anchor track the marker every frame.
    app.ticker.add(() => {
      highlight.clear();
      const sel = game.selected;
      if (!sel || !viewport) return;

      const layout = organisms.getLayout(sel.id);
      if (layout) {
        highlight
          .circle(layout.cx, layout.cy, layout.r + 3)
          .stroke({ color: 0xffffff, width: 2, alpha: 0.9 });
      }

      const org = orgs.get(sel.id);
      const wx = layout ? layout.cx + layout.r : org ? (org.x + 1) * cellSize : undefined;
      const wy = layout ? layout.cy - layout.r : org ? org.y * cellSize : undefined;
      if (wx === undefined || wy === undefined) return; // deceased: keep last anchor

      const screen = viewport.toScreen(wx, wy);
      game.selectedScreen.x = screen.x;
      game.selectedScreen.y = screen.y;
    });
  };

  const init = (points: Point[][]) => {
    const worldWidth = cellSize * points[0].length;
    const worldHeight = cellSize * points.length;

    if (!viewport) {
      createViewport(worldWidth, worldHeight);
      viewport!.addChild(organisms.container);
      viewport!.addChild(highlight);
      app.start();
    } else {
      // Reconnect may hand us a brand-new world; refresh bounds and scene.
      viewport.resize(window.innerWidth, window.innerHeight, worldWidth, worldHeight);
      clearSelection();
    }

    terrain?.destroy({ texture: true });
    terrain = createTerrainSprite(app.renderer, points, cellSize);
    terrain.eventMode = "static";
    viewport!.addChildAt(terrain, 0);
  };

  return {
    app,
    init,
    updateOrgs: (ownedOrgs: Org[], allOrgs: Org[]) => {
      organisms.updateOrgs(ownedOrgs, allOrgs);
    },
    getViewport: () => viewport,
  };
};
