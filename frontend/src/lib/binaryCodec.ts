/** Binary tick protocol (little-endian), version 1. Matches backend/binary_codec.go. */

const WIRE_VERSION = 1;
const MSG_SHARED = 1;
const MSG_ORG_PRIVATE = 2;
const MSG_ORG_PUBLIC = 3;
const MSG_SHARED_DELTA = 4;

const SHARED_HEADER = 6; // type u8, version u8, tick u32
const DELTA_HEADER = 10; // type u8, version u8, tick u32, baseTick u32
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

/** Reads the fixed 52-byte stats block. Identical in keyframe and delta frames. */
const readStats = (v: DataView, off: number, tick: number): Stats => ({
  tick,
  allTimeStats: {
    orgCount: v.getUint32(off, true),
    deathCount: v.getUint32(off + 4, true),
    avgLifespan: v.getFloat32(off + 8, true),
    avgOffspring: v.getFloat32(off + 12, true),
  },
  TickStats: {
    orgCount: v.getUint32(off + 16, true),
    avgAge: v.getFloat32(off + 20, true),
    avgOffspring: v.getFloat32(off + 24, true),
    avgGenes: {
      aggression: v.getFloat32(off + 28, true),
      initialResources: v.getFloat32(off + 32, true),
      metabolism: v.getFloat32(off + 36, true),
      maxHPGrowth: v.getFloat32(off + 40, true),
      offspring: v.getFloat32(off + 44, true),
      waterPreference: v.getFloat32(off + 48, true),
    },
  },
});

/**
 * Reads the tile-grouped body shared by keyframe and delta frames. In a
 * keyframe every count is >= 1; in a delta a count of 0 means "this player no
 * longer has organisms on this tile".
 */
const readTiles = (v: DataView, start: number, label: string): TileOrgCounts[] => {
  const total = v.byteLength;
  let off = start;

  const nTiles = v.getUint16(off, true);
  off += 2;

  const tiles: TileOrgCounts[] = new Array(nTiles);
  for (let i = 0; i < nTiles; i++) {
    if (off + 3 > total) {
      throw new Error(`${label}: truncated tile header at ${off}`);
    }
    const x = v.getUint8(off);
    const y = v.getUint8(off + 1);
    const nplayers = v.getUint8(off + 2);
    off += 3;

    const need = nplayers * PLAYER_PER_TILE_SIZE;
    if (off + need > total) {
      throw new Error(`${label}: truncated tile counts, need ${off + need} have ${total}`);
    }

    const counts: Record<number, number> = {};
    for (let p = 0; p < nplayers; p++) {
      counts[v.getUint16(off, true)] = v.getUint8(off + 2);
      off += PLAYER_PER_TILE_SIZE;
    }
    tiles[i] = { x, y, counts };
  }

  if (off !== total) {
    throw new Error(`${label}: ${total - off} trailing bytes`);
  }
  return tiles;
};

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
  return {
    type: "shared",
    tick,
    tiles: readTiles(v, SHARED_HEADER + STATS_SIZE, "shared"),
    stats: readStats(v, SHARED_HEADER, tick),
  };
};

/**
 * Decodes a delta frame: the changes taking baseTick's state to tick. Changes
 * carry absolute counts, with 0 meaning the player left that tile — see
 * applyTileDelta in backend/binary_codec.go for the reference semantics.
 */
export const decodeSharedDelta = (buf: ArrayBuffer): SharedDelta => {
  const v = new DataView(buf);
  if (buf.byteLength < DELTA_HEADER + STATS_SIZE + 2) {
    throw new Error(`sharedDelta: truncated (${buf.byteLength})`);
  }
  if (v.getUint8(0) !== MSG_SHARED_DELTA) {
    throw new Error(`sharedDelta: bad msgType ${v.getUint8(0)}`);
  }
  if (v.getUint8(1) !== WIRE_VERSION) {
    throw new Error(`sharedDelta: unsupported version ${v.getUint8(1)}`);
  }

  const tick = v.getUint32(2, true);
  return {
    type: "sharedDelta",
    tick,
    baseTick: v.getUint32(6, true),
    changes: readTiles(v, DELTA_HEADER + STATS_SIZE, "sharedDelta"),
    stats: readStats(v, DELTA_HEADER, tick),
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
