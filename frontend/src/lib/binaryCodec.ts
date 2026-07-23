/** Binary tick protocol (little-endian), version 1. Matches backend/binary_codec.go. */

const WIRE_VERSION = 1;
const MSG_SHARED = 1;
const MSG_PLAYER = 2;

const SHARED_HEADER = 10; // type u8, version u8, tick u32, orgCount u32
const STATS_SIZE = 52;
/** id u32, playerID u16, x u8, y u8 */
const ORG_PUBLIC = 8;
const PLAYER_HEADER = 6; // type u8, version u8, ownedCount u32
/**
 * id u32, hp f32, nutrition f32, water f32, growth u8, fert u8, age u16,
 * 6×gene u8, offspring u16
 */
const ORG_PRIVATE = 28;

export type PlayerExtras = {
  type: "player";
  owned: Array<{
    id: number;
    hp: number;
    nutrition: number;
    water: number;
    growth: number;
    fertility: number;
    age: number;
    genes: Genes;
    orgStats: OrgStats;
  }>;
};

const u8ToUnit = (v: number) => v / 255;

export const decodeShared = (buf: ArrayBuffer): SharedView => {
  const v = new DataView(buf);
  if (buf.byteLength < SHARED_HEADER + STATS_SIZE) {
    throw new Error(`shared: truncated (${buf.byteLength})`);
  }
  if (v.getUint8(0) !== MSG_SHARED) {
    throw new Error(`shared: bad msgType ${v.getUint8(0)}`);
  }
  if (v.getUint8(1) !== WIRE_VERSION) {
    throw new Error(`shared: unsupported version ${v.getUint8(1)}`);
  }

  const tick = v.getUint32(2, true);
  const orgCount = v.getUint32(6, true);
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

  const need = off + orgCount * ORG_PUBLIC;
  if (buf.byteLength < need) {
    throw new Error(`shared: truncated orgs want ${need} have ${buf.byteLength}`);
  }

  const orgs: Org[] = new Array(orgCount);
  for (let i = 0; i < orgCount; i++) {
    const id = v.getUint32(off, true);
    const playerID = v.getUint16(off + 4, true);
    const x = v.getUint8(off + 6);
    const y = v.getUint8(off + 7);
    orgs[i] = { id, playerID, x, y };
    off += ORG_PUBLIC;
  }

  return {
    type: "shared",
    tick,
    orgs,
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

export const decodePlayer = (buf: ArrayBuffer): PlayerExtras => {
  const v = new DataView(buf);
  if (buf.byteLength < PLAYER_HEADER) {
    throw new Error(`player: truncated (${buf.byteLength})`);
  }
  if (v.getUint8(0) !== MSG_PLAYER) {
    throw new Error(`player: bad msgType ${v.getUint8(0)}`);
  }
  if (v.getUint8(1) !== WIRE_VERSION) {
    throw new Error(`player: unsupported version ${v.getUint8(1)}`);
  }

  const ownedCount = v.getUint32(2, true);
  let off = PLAYER_HEADER;
  const need = off + ownedCount * ORG_PRIVATE;
  if (buf.byteLength < need) {
    throw new Error(`player: truncated extras want ${need} have ${buf.byteLength}`);
  }

  const owned: PlayerExtras["owned"] = new Array(ownedCount);
  for (let i = 0; i < ownedCount; i++) {
    const id = v.getUint32(off, true);
    owned[i] = {
      id,
      hp: v.getFloat32(off + 4, true),
      nutrition: v.getFloat32(off + 8, true),
      water: v.getFloat32(off + 12, true),
      growth: u8ToUnit(v.getUint8(off + 16)),
      fertility: u8ToUnit(v.getUint8(off + 17)),
      age: v.getUint16(off + 18, true),
      genes: {
        aggression: v.getUint8(off + 20),
        initialResources: v.getUint8(off + 21),
        metabolism: v.getUint8(off + 22),
        maxHPGrowth: v.getUint8(off + 23),
        offspring: v.getUint8(off + 24),
        waterPreference: v.getUint8(off + 25),
      },
      orgStats: {
        offspring: v.getUint16(off + 26, true),
      },
    };
    off += ORG_PRIVATE;
  }

  return { type: "player", owned };
};

export const msgTypeOf = (buf: ArrayBuffer): number =>
  buf.byteLength > 0 ? new DataView(buf).getUint8(0) : -1;
