import { Application, Graphics, type Sprite } from "pixi.js";
import { Viewport } from "pixi-viewport";
import { createTerrainSprite } from "./grid";
import { Organisms } from "./organisms";
import { game, getPoint, clearFollow, requestFollow, isFollowingTarget } from "./lib/store.svelte";
import { sendFollow } from "./lib/ws";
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

  const organisms = Organisms((coord, playerID, slot) => {
    if (isFollowingTarget(coord, playerID, slot)) return;
    requestFollow(coord, playerID, slot);
    sendFollow(coord, playerID);
  }, cellSize);
  const highlight = new Graphics();

  const unfollow = () => {
    clearFollow();
    sendFollow(null, game.playerID);
  };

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
      unfollow();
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

    // Follow ring + popup anchor track the followed org (or the pending/errored
    // request's tile) every frame.
    app.ticker.add(() => {
      highlight.clear();
      const follow = game.follow;
      if (follow.status === "idle" || !viewport) return;

      const coord = follow.org ? { x: follow.org.x, y: follow.org.y } : follow.coord;
      if (!coord) return;

      const layout =
        follow.playerID !== null ? organisms.getLayout(coord.x, coord.y, follow.playerID) : undefined;
      const cx = layout ? layout.cx : coord.x * cellSize + cellSize / 2;
      const cy = layout ? layout.cy : coord.y * cellSize + cellSize / 2;
      const r = layout ? layout.r : cellSize * 0.12;

      if (follow.status === "active") {
        highlight.circle(cx, cy, r + 3).stroke({ color: 0xffffff, width: 2, alpha: 0.9 });
      }

      const screen = viewport.toScreen(cx + r, cy - r);
      game.followScreen.x = screen.x;
      game.followScreen.y = screen.y;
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
      clearFollow();
    }

    terrain?.destroy({ texture: true });
    terrain = createTerrainSprite(app.renderer, points, cellSize);
    terrain.eventMode = "static";
    viewport!.addChildAt(terrain, 0);
  };

  return {
    app,
    init,
    updateTiles: (tiles: TileOrgCounts[]) => {
      organisms.updateTiles(tiles);
    },
    getViewport: () => viewport,
  };
};
