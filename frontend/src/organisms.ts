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

  /** Authoritative per-tile counts, mirroring the server's snapshot. Deltas
   *  patch this, so it — not the incoming message — is what gets rendered. */
  const tileModel = new Map<string, Record<number, number>>();
  /** Swatch keys per tile, so one tile can be re-rendered or torn down without
   *  scanning every swatch on the board. */
  const renderedByTile = new Map<string, Set<string>>();
  const tileKey = (x: number, y: number) => `${x},${y}`;

  /** Destroys everything drawn for one tile. */
  const removeTile = (x: number, y: number) => {
    const tKey = tileKey(x, y);
    for (const key of renderedByTile.get(tKey) ?? []) {
      rendered.get(key)?.destroy();
      rendered.delete(key);
      // layoutKey is a prefix of swatchKey (tile+player, minus the slot).
      layouts.delete(key.slice(0, key.lastIndexOf(",")));
    }
    renderedByTile.delete(tKey);
    tileModel.delete(tKey);
  };

  /** Draws one tile from scratch off the model. Slot positions depend on the
   *  tile's *total* occupant count, so a single player's count changing means
   *  redrawing every dot on that tile, not just theirs. */
  const renderTile = (x: number, y: number) => {
    const tKey = tileKey(x, y);
    const counts = tileModel.get(tKey);
    if (!counts) return;

    const playerIDs = Object.keys(counts)
      .map(Number)
      .sort((a, b) => a - b);

    // One dot per organism (not per player), matching pre-follow-protocol
    // density: a player with several orgs on a tile still shows that many dots.
    const slots: number[] = [];
    for (const playerID of playerIDs) {
      for (let i = 0; i < counts[playerID]; i++) slots.push(playerID);
    }

    const stale = renderedByTile.get(tKey) ?? new Set<string>();
    const live = new Set<string>();
    const seenLayouts = new Set<string>();

    const bySlotIndex = new Map<number, number>(); // playerID -> next slot index
    slots.forEach((playerID, index) => {
      const slot = bySlotIndex.get(playerID) ?? 0;
      bySlotIndex.set(playerID, slot + 1);

      const key = swatchKey(x, y, playerID, slot);
      live.add(key);

      let swatch = rendered.get(key);
      if (!swatch) {
        swatch = Swatch({ x, y }, playerID, slot);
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
      swatch.x = x * cellSize + layout.centerX;
      swatch.y = y * cellSize + layout.centerY;

      const lKey = layoutKey(x, y, playerID);
      if (!seenLayouts.has(lKey)) {
        seenLayouts.add(lKey);
        layouts.set(lKey, { cx: swatch.x, cy: swatch.y, r });
      }
    });

    // Drop dots this tile no longer needs (its population shrank).
    for (const key of stale) {
      if (live.has(key)) continue;
      rendered.get(key)?.destroy();
      rendered.delete(key);
      const lKey = key.slice(0, key.lastIndexOf(","));
      if (!seenLayouts.has(lKey)) layouts.delete(lKey);
    }
    renderedByTile.set(tKey, live);
  };

  /** Full snapshot: rebuild the model, then reconcile every tile. Always safe
   *  to call, so it doubles as the recovery path after a gap or reconnect. */
  const applyFull = (tiles: TileOrgCounts[]) => {
    const gone = new Set(tileModel.keys());
    for (const tile of tiles) gone.delete(tileKey(tile.x, tile.y));
    for (const tKey of gone) {
      const [x, y] = tKey.split(",").map(Number);
      removeTile(x, y);
    }

    for (const tile of tiles) {
      tileModel.set(tileKey(tile.x, tile.y), { ...tile.counts });
      renderTile(tile.x, tile.y);
    }
  };

  /** Incremental update: patch the model, then redraw only touched tiles. */
  const applyDelta = (changes: TileOrgCounts[]) => {
    for (const tile of changes) {
      const tKey = tileKey(tile.x, tile.y);
      const counts = { ...(tileModel.get(tKey) ?? {}) };

      for (const [pidStr, n] of Object.entries(tile.counts)) {
        const pid = Number(pidStr);
        // 0 means the player left; a real count is always >= 1.
        if (n === 0) delete counts[pid];
        else counts[pid] = n;
      }

      if (Object.keys(counts).length === 0) {
        removeTile(tile.x, tile.y);
        continue;
      }
      tileModel.set(tKey, counts);
      renderTile(tile.x, tile.y);
    }
  };

  const updateTiles = (update: TileUpdate) => {
    if (update.type === "full") applyFull(update.tiles);
    else applyDelta(update.changes);
  };

  return {
    container,
    updateTiles,
    getLayout: (x: number, y: number, playerID: number): MarkerLayout | undefined =>
      layouts.get(layoutKey(x, y, playerID)),
  };
};
