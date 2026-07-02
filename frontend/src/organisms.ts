import { Container, Graphics } from "pixi.js";
import { game } from "./lib/store.svelte";
import { OWNED_COLOR, playerColor } from "./lib/palette";

interface RenderOrgView {
  id: number;
  playerID: number;
  x: number;
  y: number;
}

/** World-space marker footprint, used for the selection ring and popup anchor. */
export type MarkerLayout = { cx: number; cy: number; r: number };

export const Organisms = (
  setOrganism: (orgID: number, owned: boolean) => void,
  cellSize: number,
) => {
  const tilePadding = cellSize * 0.12;
  const maxMarkerSize = cellSize * 0.24;

  const container = new Container();

  const Marker = (orgID: number, owned: boolean) => {
    const marker = new Graphics();
    marker.cullable = true;
    marker.eventMode = "static";
    marker.cursor = "pointer";
    marker.on("pointertap", (e) => {
      if (game.picking) return; // bubble up: the tap picks a spawn tile
      e.stopPropagation();
      setOrganism(orgID, owned);
    });
    marker.on("pointerover", () => marker.scale.set(1.15));
    marker.on("pointerout", () => marker.scale.set(1));

    return marker;
  };

  const renderedOrgs = new Map<number, Graphics>();
  const layouts = new Map<number, MarkerLayout>();
  const getTileKey = (org: RenderOrgView) => `${org.x},${org.y}`;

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

  const updateOrgs = (ownedOrgs: Org[], allOrgs: Org[]) => {
    const seen = new Set<number>();
    const orgsByTile = new Map<string, Array<{ org: RenderOrgView; owned: boolean }>>();
    const pid = ownedOrgs.length > 0 ? ownedOrgs[0].playerID : -1;

    for (const org of ownedOrgs) {
      const key = getTileKey(org);
      if (orgsByTile.has(key)) {
        orgsByTile.get(key)!.push({ org, owned: true });
      } else {
        orgsByTile.set(key, [{ org, owned: true }]);
      }
    }

    for (const org of allOrgs) {
      if (org.playerID == pid) {
        continue;
      }
      const key = getTileKey(org);
      if (orgsByTile.has(key)) {
        orgsByTile.get(key)!.push({ org, owned: false });
      } else {
        orgsByTile.set(key, [{ org, owned: false }]);
      }
    }

    const upsertOrg = (org: RenderOrgView, owned: boolean, tileIndex: number, tileCount: number) => {
      seen.add(org.id);

      let marker = renderedOrgs.get(org.id);
      if (!marker) {
        marker = Marker(org.id, owned);
        renderedOrgs.set(org.id, marker);
        container.addChild(marker);
      }

      const layout = getMarkerLayout(tileIndex, tileCount);
      const r = layout.size / 2;
      marker
        .clear()
        .circle(0, 0, r)
        .fill(owned ? OWNED_COLOR : playerColor(org.playerID));
      if (owned) {
        marker.circle(0, 0, r - 1).stroke({ color: 0xffffff, width: 1.5, alpha: 0.9 });
      }
      marker.x = org.x * cellSize + layout.centerX;
      marker.y = org.y * cellSize + layout.centerY;
      layouts.set(org.id, { cx: marker.x, cy: marker.y, r });
    };

    for (const orgs of orgsByTile.values()) {
      orgs.sort((a, b) => a.org.id - b.org.id);
      for (const [index, { org, owned }] of orgs.entries()) {
        upsertOrg(org, owned, index, orgs.length);
      }
    }

    for (const [id, rendered] of renderedOrgs.entries()) {
      if (!seen.has(id)) {
        rendered.destroy();
        renderedOrgs.delete(id);
        layouts.delete(id);
      }
    }
  };

  return {
    container,
    updateOrgs,
    getLayout: (id: number): MarkerLayout | undefined => layouts.get(id),
  };
};
