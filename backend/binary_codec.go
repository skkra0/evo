package main

import (
	"encoding/binary"
	"fmt"
	"math"
)

// Wire protocol for tick snapshots (little-endian).
// Init resources and predict replies stay JSON text frames.
//
// Public org row: id, playerID, x, y only (matches OrgView).
// Private owned fields (hp, resources, growth, fertility, age, genes, stats)
// ride on the player frame.
const (
	wireVersion = 1

	msgTypeShared = 1
	msgTypePlayer = 2

	// Shared: type u8, version u8, tick u32, orgCount u32, stats (52), then rows.
	sharedHeaderSize = 1 + 1 + 4 + 4
	statsBlockSize   = 52
	// id u32, playerID u16, x u8, y u8
	orgPublicStride = 8

	// Player: type u8, version u8, ownedCount u32, then private rows.
	playerHeaderSize = 1 + 1 + 4
	// id u32, hp f32, nutrition f32, water f32, growth u8, fert u8, age u16,
	// 6×gene u8, offspring u16
	orgPrivateStride = 28
)

func encodeShared(w *World) []byte {
	n := len(w.orgs)
	buf := make([]byte, 0, sharedHeaderSize+statsBlockSize+n*orgPublicStride)

	buf = append(buf, msgTypeShared, wireVersion)
	buf = binary.LittleEndian.AppendUint32(buf, uint32(w.currentTick))
	buf = binary.LittleEndian.AppendUint32(buf, uint32(n))
	buf = appendStats(buf, w.stats)

	for _, o := range w.orgs {
		buf = appendOrgPublic(buf, o)
	}
	return buf
}

func encodePlayer(wv *WorldView, p PlayerID) []byte {
	ids := wv.orgsByPlayer[p]
	n := len(ids)
	buf := make([]byte, 0, playerHeaderSize+n*orgPrivateStride)

	buf = append(buf, msgTypePlayer, wireVersion)
	buf = binary.LittleEndian.AppendUint32(buf, uint32(n))

	for id := range ids {
		o := wv.orgs[id]
		buf = appendOrgPrivate(buf, o)
	}
	return buf
}

func appendStats(b []byte, s Stats) []byte {
	b = binary.LittleEndian.AppendUint32(b, uint32(s.AllTimeStats.OrgCount))
	b = binary.LittleEndian.AppendUint32(b, uint32(s.AllTimeStats.DeathCount))
	b = appendF32(b, float32(s.AllTimeStats.AvgLifespan))
	b = appendF32(b, float32(s.AllTimeStats.AvgOffspring))

	b = binary.LittleEndian.AppendUint32(b, uint32(s.TickStats.OrgCount))
	b = appendF32(b, float32(s.TickStats.AvgAge))
	b = appendF32(b, float32(s.TickStats.AvgOffspring))

	g := s.TickStats.AvgGenes
	b = appendF32(b, float32(g.Aggression))
	b = appendF32(b, float32(g.InitialResources))
	b = appendF32(b, float32(g.Metabolism))
	b = appendF32(b, float32(g.MaxHPGrowth))
	b = appendF32(b, float32(g.Offspring))
	b = appendF32(b, float32(g.WaterPreference))
	return b
}

func appendOrgPublic(b []byte, o Org) []byte {
	b = binary.LittleEndian.AppendUint32(b, uint32(o.ID))
	b = binary.LittleEndian.AppendUint16(b, uint16(clampInt(int(o.PlayerID), 0, math.MaxUint16)))
	b = append(b, uint8(clampInt(o.X, 0, math.MaxUint8)), uint8(clampInt(o.Y, 0, math.MaxUint8)))
	return b
}

func appendOrgPrivate(b []byte, o Org) []byte {
	b = binary.LittleEndian.AppendUint32(b, uint32(o.ID))
	b = appendF32(b, float32(o.HP))
	b = appendF32(b, float32(o.Nutrition))
	b = appendF32(b, float32(o.Water))
	b = append(b, unitToU8(o.Growth), unitToU8(o.Fertility))
	b = binary.LittleEndian.AppendUint16(b, uint16(clampInt(o.Age, 0, math.MaxUint16)))
	g := o.Genes
	b = append(b,
		uint8(clampInt(g.Aggression, 0, math.MaxUint8)),
		uint8(clampInt(g.InitialResources, 0, math.MaxUint8)),
		uint8(clampInt(g.Metabolism, 0, math.MaxUint8)),
		uint8(clampInt(g.MaxHPGrowth, 0, math.MaxUint8)),
		uint8(clampInt(g.Offspring, 0, math.MaxUint8)),
		uint8(clampInt(g.WaterPreference, 0, math.MaxUint8)),
	)
	b = binary.LittleEndian.AppendUint16(b, uint16(clampInt(o.OrgStats.Offspring, 0, math.MaxUint16)))
	return b
}

func appendF32(b []byte, v float32) []byte {
	return binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
}

func unitToU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(math.Round(v * 255))
}

func u8ToUnit(v uint8) float64 {
	return float64(v) / 255
}

// --- Decode (tests + compress tooling) ---

type decodedShared struct {
	Tick  uint64
	Stats Stats
	Orgs  []OrgView
}

type decodedPlayer struct {
	Owned []decodedOwnedExtra
}

type decodedOwnedExtra struct {
	ID        OrgID
	HP        float64
	Nutrition float64
	Water     float64
	Growth    float64
	Fertility float64
	Age       int
	Genes     Genes
	OrgStats  OrgStats
}

func decodeShared(data []byte) (decodedShared, error) {
	var out decodedShared
	if len(data) < sharedHeaderSize+statsBlockSize {
		return out, fmt.Errorf("shared: truncated header (%d bytes)", len(data))
	}
	if data[0] != msgTypeShared {
		return out, fmt.Errorf("shared: bad msgType %d", data[0])
	}
	if data[1] != wireVersion {
		return out, fmt.Errorf("shared: unsupported version %d", data[1])
	}
	out.Tick = uint64(binary.LittleEndian.Uint32(data[2:6]))
	n := int(binary.LittleEndian.Uint32(data[6:10]))
	off := sharedHeaderSize
	stats, err := readStats(data[off : off+statsBlockSize])
	if err != nil {
		return out, err
	}
	stats.Tick = out.Tick
	out.Stats = stats
	off += statsBlockSize

	need := off + n*orgPublicStride
	if len(data) < need {
		return out, fmt.Errorf("shared: truncated orgs want %d have %d", need, len(data))
	}
	out.Orgs = make([]OrgView, n)
	for i := 0; i < n; i++ {
		row := data[off : off+orgPublicStride]
		out.Orgs[i] = OrgView{
			ID:       OrgID(binary.LittleEndian.Uint32(row[0:4])),
			PlayerID: PlayerID(binary.LittleEndian.Uint16(row[4:6])),
			X:        int(row[6]),
			Y:        int(row[7]),
		}
		off += orgPublicStride
	}
	return out, nil
}

func decodePlayer(data []byte) (decodedPlayer, error) {
	var out decodedPlayer
	if len(data) < playerHeaderSize {
		return out, fmt.Errorf("player: truncated header (%d bytes)", len(data))
	}
	if data[0] != msgTypePlayer {
		return out, fmt.Errorf("player: bad msgType %d", data[0])
	}
	if data[1] != wireVersion {
		return out, fmt.Errorf("player: unsupported version %d", data[1])
	}
	n := int(binary.LittleEndian.Uint32(data[2:6]))
	off := playerHeaderSize
	need := off + n*orgPrivateStride
	if len(data) < need {
		return out, fmt.Errorf("player: truncated extras want %d have %d", need, len(data))
	}
	out.Owned = make([]decodedOwnedExtra, n)
	for i := 0; i < n; i++ {
		row := data[off : off+orgPrivateStride]
		out.Owned[i] = decodedOwnedExtra{
			ID:        OrgID(binary.LittleEndian.Uint32(row[0:4])),
			HP:        float64(math.Float32frombits(binary.LittleEndian.Uint32(row[4:8]))),
			Nutrition: float64(math.Float32frombits(binary.LittleEndian.Uint32(row[8:12]))),
			Water:     float64(math.Float32frombits(binary.LittleEndian.Uint32(row[12:16]))),
			Growth:    u8ToUnit(row[16]),
			Fertility: u8ToUnit(row[17]),
			Age:       int(binary.LittleEndian.Uint16(row[18:20])),
			Genes: Genes{
				Aggression:       int(row[20]),
				InitialResources: int(row[21]),
				Metabolism:       int(row[22]),
				MaxHPGrowth:      int(row[23]),
				Offspring:        int(row[24]),
				WaterPreference:  int(row[25]),
			},
			OrgStats: OrgStats{
				Offspring: int(binary.LittleEndian.Uint16(row[26:28])),
			},
		}
		off += orgPrivateStride
	}
	return out, nil
}

func readStats(b []byte) (Stats, error) {
	if len(b) < statsBlockSize {
		return Stats{}, fmt.Errorf("stats: need %d bytes", statsBlockSize)
	}
	var s Stats
	s.AllTimeStats.OrgCount = int(binary.LittleEndian.Uint32(b[0:4]))
	s.AllTimeStats.DeathCount = int(binary.LittleEndian.Uint32(b[4:8]))
	s.AllTimeStats.AvgLifespan = float64(math.Float32frombits(binary.LittleEndian.Uint32(b[8:12])))
	s.AllTimeStats.AvgOffspring = float64(math.Float32frombits(binary.LittleEndian.Uint32(b[12:16])))

	s.TickStats.OrgCount = int(binary.LittleEndian.Uint32(b[16:20]))
	s.TickStats.AvgAge = float64(math.Float32frombits(binary.LittleEndian.Uint32(b[20:24])))
	s.TickStats.AvgOffspring = float64(math.Float32frombits(binary.LittleEndian.Uint32(b[24:28])))

	s.TickStats.AvgGenes = FloatGenes{
		Aggression:       math.Float32frombits(binary.LittleEndian.Uint32(b[28:32])),
		InitialResources: math.Float32frombits(binary.LittleEndian.Uint32(b[32:36])),
		Metabolism:       math.Float32frombits(binary.LittleEndian.Uint32(b[36:40])),
		MaxHPGrowth:      math.Float32frombits(binary.LittleEndian.Uint32(b[40:44])),
		Offspring:        math.Float32frombits(binary.LittleEndian.Uint32(b[44:48])),
		WaterPreference:  math.Float32frombits(binary.LittleEndian.Uint32(b[48:52])),
	}
	return s, nil
}
