/** Binary tick protocol (little-endian), version 1. Matches backend/binary_codec.go. */

const WIRE_VERSION = 1;
const MSG_SHARED = 1;
const MSG_ORG_PRIVATE = 2;
const MSG_ORG_PUBLIC = 3;

const SHARED_HEADER = 6; // type u8, version u8, tick u32
const STATS_SIZE = 52;
const PLAYER_PER_TILE_SIZE = 3; // pid u16, count u8

const ORG_HEADER = 6; // type u8, version u8, tick u32
/** id u32, playerID u16, x u8, y u8 */
const ORG_PUBLIC_SIZE = 8;
/**
 * id u32, playerID u16, x u8, y u8, hp f32, nutrition f32, water f32,
 * growth u8, fert u8, age u8, 6×gene u8, offspring u8
 */
const ORG_PRIVATE_SIZE = 30;

const u8ToUnit = (v: number) => v / 255;

export const decodeShared = (buf: ArrayBuffer): SharedView => {
  const v = new DataView(buf);
  if (buf.byteLength < SHARED_HEADER + STATS_SIZE + 2) {
    throw new Error(`shared: truncated (${buf.byteLength})`);
  }
  if (v.getUint8(0) !== MSG_SHARED) {
    throw new Error(`shared: bad msgType ${v.getUint8(0)}`);
  }
  if (v.getUint8(1) !== WIRE_VERSION) {
    throw new Error(`shared: unsupported version ${v.getUint8(1)}`);
  }

  const tick = v.getUint32(2, true);
  let off = SHARED_HEADER;

  const allTimeOrgCount = v.getUint32(off, true);
  off += 4;
  const deathCount = v.getUint32(off, true);
  off += 4;
  const avgLifespan = v.getFloat32(off, true);
  off += 4;
  const avgOffspringAll = v.getFloat32(off, true);
  off += 4;

  const tickOrgCount = v.getUint32(off, true);
  off += 4;
  const avgAge = v.getFloat32(off, true);
  off += 4;
  const avgOffspringTick = v.getFloat32(off, true);
  off += 4;

  const avgGenes: Genes = {
    aggression: v.getFloat32(off, true),
    initialResources: v.getFloat32(off + 4, true),
    metabolism: v.getFloat32(off + 8, true),
    maxHPGrowth: v.getFloat32(off + 12, true),
    offspring: v.getFloat32(off + 16, true),
    waterPreference: v.getFloat32(off + 20, true),
  };
  off += 24;

  const nTiles = v.getUint16(off, true);
  off += 2;

  const tiles: TileOrgCounts[] = new Array(nTiles);
  for (let i = 0; i < nTiles; i++) {
    if (off + 3 > buf.byteLength) {
      throw new Error(`shared: truncated tile header at ${off}`);
    }
    const x = v.getUint8(off);
    const y = v.getUint8(off + 1);
    const nplayers = v.getUint8(off + 2);
    off += 3;

    const need = nplayers * PLAYER_PER_TILE_SIZE;
    if (off + need > buf.byteLength) {
      throw new Error(`shared: truncated tile counts, need ${off + need} have ${buf.byteLength}`);
    }

    const counts: Record<number, number> = {};
    for (let p = 0; p < nplayers; p++) {
      const pid = v.getUint16(off, true);
      const n = v.getUint8(off + 2);
      counts[pid] = n;
      off += PLAYER_PER_TILE_SIZE;
    }
    tiles[i] = { x, y, counts };
  }

  if (off !== buf.byteLength) {
    throw new Error(`shared: ${buf.byteLength - off} trailing bytes`);
  }

  return {
    type: "shared",
    tick,
    tiles,
    stats: {
      tick,
      allTimeStats: {
        orgCount: allTimeOrgCount,
        deathCount,
        avgLifespan,
        avgOffspring: avgOffspringAll,
      },
      TickStats: {
        orgCount: tickOrgCount,
        avgAge,
        avgOffspring: avgOffspringTick,
        avgGenes,
      },
    },
  };
};

export type DecodedOrg =
  | { owned: true; tick: number; org: OwnedOrg }
  | { owned: false; tick: number; org: Org };

/** Decodes the single-organism follow stream (public or private variant). */
export const decodeOrg = (buf: ArrayBuffer): DecodedOrg => {
  const v = new DataView(buf);
  if (buf.byteLength < ORG_HEADER) {
    throw new Error(`org: truncated header (${buf.byteLength})`);
  }
  const msgType = v.getUint8(0);
  if (v.getUint8(1) !== WIRE_VERSION) {
    throw new Error(`org: unsupported version ${v.getUint8(1)}`);
  }
  const tick = v.getUint32(2, true);
  const off = ORG_HEADER;

  if (msgType === MSG_ORG_PRIVATE) {
    if (buf.byteLength < off + ORG_PRIVATE_SIZE) {
      throw new Error(`org: truncated private (${buf.byteLength})`);
    }
    const org: OwnedOrg = {
      id: v.getUint32(off, true),
      playerID: v.getUint16(off + 4, true),
      x: v.getUint8(off + 6),
      y: v.getUint8(off + 7),
      hp: v.getFloat32(off + 8, true),
      nutrition: v.getFloat32(off + 12, true),
      water: v.getFloat32(off + 16, true),
      growth: u8ToUnit(v.getUint8(off + 20)),
      fertility: u8ToUnit(v.getUint8(off + 21)),
      age: v.getUint8(off + 22),
      genes: {
        aggression: v.getUint8(off + 23),
        initialResources: v.getUint8(off + 24),
        metabolism: v.getUint8(off + 25),
        maxHPGrowth: v.getUint8(off + 26),
        offspring: v.getUint8(off + 27),
        waterPreference: v.getUint8(off + 28),
      },
      orgStats: { offspring: v.getUint8(off + 29) },
    };
    return { owned: true, tick, org };
  }

  if (msgType === MSG_ORG_PUBLIC) {
    if (buf.byteLength < off + ORG_PUBLIC_SIZE) {
      throw new Error(`org: truncated public (${buf.byteLength})`);
    }
    const org: Org = {
      id: v.getUint32(off, true),
      playerID: v.getUint16(off + 4, true),
      x: v.getUint8(off + 6),
      y: v.getUint8(off + 7),
    };
    return { owned: false, tick, org };
  }

  throw new Error(`org: bad msgType ${msgType}`);
};

export const msgTypeOf = (buf: ArrayBuffer): number =>
  buf.byteLength > 0 ? new DataView(buf).getUint8(0) : -1;
