import { Container, Graphics } from "pixi.js";
import { game } from "./lib/store.svelte";
import { OWNED_COLOR, playerColor } from "./lib/palette";

/** World-space swatch footprint, used for the follow ring and popup anchor. */
export type MarkerLayout = { cx: number; cy: number; r: number };

export const Organisms = (
  onSelectPlayer: (coord: Coord, playerID: number, slot: number) => void,
  cellSize: number,
) => {
  const tilePadding = cellSize * 0.12;
  const maxMarkerSize = cellSize * 0.24;

  const container = new Container();

  const Swatch = (coord: Coord, playerID: number, slot: number) => {
    const swatch = new Graphics();
    swatch.cullable = true;
    swatch.eventMode = "static";
    swatch.cursor = "pointer";
    swatch.on("pointertap", (e) => {
      if (game.picking) return; // bubble up: the tap picks a spawn tile
      e.stopPropagation();
      onSelectPlayer(coord, playerID, slot);
    });
    swatch.on("pointerover", () => swatch.scale.set(1.15));
    swatch.on("pointerout", () => swatch.scale.set(1));

    return swatch;
  };

  const rendered = new Map<string, Graphics>();
  const layouts = new Map<string, MarkerLayout>();
  const swatchKey = (x: number, y: number, playerID: number, slot: number) =>
    `${x},${y},${playerID},${slot}`;
  /** Ring/popup anchor keyed by tile+player only (not slot): representative
   *  position for whichever of that player's orgs there the server follows. */
  const layoutKey = (x: number, y: number, playerID: number) => `${x},${y},${playerID}`;

  const getMarkerLayout = (index: number, count: number) => {
    if (count === 1) {
      return {
        size: maxMarkerSize,
        centerX: cellSize / 2,
        centerY: cellSize / 2,
      };
    }

    if (count === 2) {
      const size = maxMarkerSize;
      const offset = cellSize * 0.14;
      return {
        size,
        centerX: cellSize / 2 + (index === 0 ? -offset : offset),
        centerY: cellSize / 2,
      };
    }

    if (count === 3) {
      const size = maxMarkerSize;
      const offset = cellSize * 0.14;
      const positions = [
        { centerX: cellSize / 2, centerY: cellSize / 2 - offset },
        { centerX: cellSize / 2 - offset, centerY: cellSize / 2 + offset },
        { centerX: cellSize / 2 + offset, centerY: cellSize / 2 + offset },
      ];
      return { size, ...positions[index] };
    }

    const usableWidth = cellSize - tilePadding * 2;
    const size = Math.min(maxMarkerSize, usableWidth / count);
    return {
      size,
      centerX: tilePadding + size / 2 + index * size,
      centerY: cellSize / 2,
    };
  };

  const updateTiles = (tiles: TileOrgCounts[]) => {
    const seen = new Set<string>();
    const seenLayouts = new Set<string>();

    for (const tile of tiles) {
      const playerIDs = Object.keys(tile.counts)
        .map(Number)
        .sort((a, b) => a - b);

      // One dot per organism (not per player), matching pre-follow-protocol
      // density: a player with several orgs on a tile still shows that many dots.
      const slots: number[] = [];
      for (const playerID of playerIDs) {
        for (let i = 0; i < tile.counts[playerID]; i++) slots.push(playerID);
      }

      const bySlotIndex = new Map<number, number>(); // playerID -> next slot index
      slots.forEach((playerID, index) => {
        const slot = bySlotIndex.get(playerID) ?? 0;
        bySlotIndex.set(playerID, slot + 1);

        const key = swatchKey(tile.x, tile.y, playerID, slot);
        seen.add(key);

        let swatch = rendered.get(key);
        if (!swatch) {
          swatch = Swatch({ x: tile.x, y: tile.y }, playerID, slot);
          rendered.set(key, swatch);
          container.addChild(swatch);
        }

        const owned = playerID === game.playerID;
        const layout = getMarkerLayout(index, slots.length);
        const r = layout.size / 2;
        swatch
          .clear()
          .circle(0, 0, r)
          .fill(owned ? OWNED_COLOR : playerColor(playerID));
        if (owned) {
          swatch.circle(0, 0, r - 1).stroke({ color: 0xffffff, width: 1.5, alpha: 0.9 });
        }
        swatch.x = tile.x * cellSize + layout.centerX;
        swatch.y = tile.y * cellSize + layout.centerY;

        const lKey = layoutKey(tile.x, tile.y, playerID);
        if (!seenLayouts.has(lKey)) {
          seenLayouts.add(lKey);
          layouts.set(lKey, { cx: swatch.x, cy: swatch.y, r });
        }
      });
    }

    for (const [key, swatch] of rendered.entries()) {
      if (!seen.has(key)) {
        swatch.destroy();
        rendered.delete(key);
      }
    }
    for (const key of layouts.keys()) {
      if (!seenLayouts.has(key)) layouts.delete(key);
    }
  };

  return {
    container,
    updateTiles,
    getLayout: (x: number, y: number, playerID: number): MarkerLayout | undefined =>
      layouts.get(layoutKey(x, y, playerID)),
  };
};
