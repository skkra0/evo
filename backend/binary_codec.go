package main

import (
	"encoding/binary"
	"fmt"
	"log"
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

	msgTypeShared     = 1
	msgTypeOrgPrivate = 2
	msgTypeOrgPublic  = 3

	// type u8, version u8, tick u32
	sharedHeaderSize = 6

	nTilesSize = 2

	playerPerTileSize = 3
	// x u8, y u8, nplayers u8, (pid u16, norgs u8) * ?
	approxTileBlockSize = 3 + playerPerTileSize
	statsBlockSize      = 52

	playerHeaderSize = 6

	// id u32, playerID u16, x u8, y u8
	orgPublicSize = 8

	// id u32, playerID u16, x u8, y u8 hp f32, nutrition f32, water f32, growth u8, fert u8, age u16,
	// 6×gene u8, offspring u16
	orgPrivateSize = 30
)

type PIDCounts map[PlayerID]int

// clampU8 caps counts that ride on a single wire byte (players per tile,
// organisms per player per tile). These should stay well under 255 with
// current sim params; clamping (vs. letting a wraparound desync the decoder)
// just undercounts on the rare tile, and the log makes that visible.
func clampU8(n int) uint8 {
	if n > 255 {
		log.Printf("binary_codec: count %d exceeds uint8, clamping to 255", n)
		return 255
	}
	return uint8(n)
}

func appendPlayersOrgsByTile(b []byte, w *World) []byte {
	tiles := make(map[Coord]map[PlayerID]int, len(w.orgsByPoint))

	for coord, orgIDs := range w.orgsByPoint {
		if len(orgIDs) == 0 {
			continue
		}

		tiles[coord] = make(map[PlayerID]int)
		tile := tiles[coord]
		for id := range orgIDs {
			org := w.orgs[id]
			tile[org.PlayerID] += 1
		}
	}

	b = binary.LittleEndian.AppendUint16(b, uint16(len(tiles)))
	for coord, playersOnTile := range tiles {
		b = append(b, uint8(coord.X))
		b = append(b, uint8(coord.Y))
		// Clamp, don't let the header and the entries actually written
		// disagree — that would desync the decoder the same way an
		// unclamped wraparound would.
		nplayers := clampU8(len(playersOnTile))
		b = append(b, nplayers)
		written := 0
		for playerID, orgCt := range playersOnTile {
			if written >= int(nplayers) {
				break
			}
			b = binary.LittleEndian.AppendUint16(b, uint16(playerID))
			b = append(b, clampU8(orgCt))
			written++
		}
	}

	return b
}

func encodeShared(w *World) []byte {
	buf := make([]byte, 0, sharedHeaderSize+statsBlockSize+nTilesSize+approxTileBlockSize*len(w.orgsByPoint))

	buf = append(buf, msgTypeShared, wireVersion)
	buf = binary.LittleEndian.AppendUint32(buf, uint32(w.currentTick))

	buf = appendStats(buf, w.stats)

	buf = appendPlayersOrgsByTile(buf, w)

	return buf
}

func encodeOrg(wv *WorldView, p PlayerID, o OrgID) []byte {
	buf := make([]byte, 0, playerHeaderSize)
	org := wv.orgs[o]
	if wv.orgsByPlayer[p][o] {
		buf = append(buf, msgTypeOrgPrivate, wireVersion)
		buf = binary.LittleEndian.AppendUint32(buf, uint32(wv.tick))
		buf = append(buf, org.encodePrivate()...)
	} else {
		buf = append(buf, msgTypeOrgPublic, wireVersion)
		buf = binary.LittleEndian.AppendUint32(buf, uint32(wv.tick))
		buf = append(buf, org.encodePublic()...)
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
	Tick       uint64
	Stats      Stats
	TileCounts map[Coord]PIDCounts
}

type decodedOrgPublic struct {
	ID  uint32
	PID uint16
	X   uint8
	Y   uint8
}

type decodedGenes struct {
	Aggression       uint8
	InitialResources uint8
	Metabolism       uint8
	MaxHPGrowth      uint8
	Offspring        uint8
	WaterPreference  uint8
}
type decodedOrgPrivate struct {
	ID        uint32
	PID       uint16
	X         uint8
	Y         uint8
	HP        float32
	Nutrition float32
	Water     float32
	Growth    uint8
	Fertility uint8
	Age       uint8
	Genes     decodedGenes
	Offspring uint8
}

func decodeShared(data []byte) (decodedShared, error) {
	var out decodedShared
	if len(data) < sharedHeaderSize+nTilesSize+statsBlockSize {
		return out, fmt.Errorf("shared: truncated header (%d bytes)", len(data))
	}
	if data[0] != msgTypeShared {
		return out, fmt.Errorf("shared: bad msgType %d", data[0])
	}
	if data[1] != wireVersion {
		return out, fmt.Errorf("shared: unsupported version %d", data[1])
	}
	out.Tick = uint64(binary.LittleEndian.Uint32(data[2:6]))
	off := sharedHeaderSize
	stats, err := readStats(data[off : off+statsBlockSize])
	if err != nil {
		return out, err
	}
	stats.Tick = out.Tick
	out.Stats = stats
	off += statsBlockSize

	nTiles := int(binary.LittleEndian.Uint16(data[off : off+2]))
	off += 2
	tileCounts, err := readPlayerCountsByTile(data[off:], nTiles)
	if err != nil {
		return out, err
	}

	out.TileCounts = tileCounts
	return out, nil
}

func decodeOrgPublic(data []byte) (decodedOrgPublic, error) {
	decoded := decodedOrgPublic{}
	if len(data) < orgPublicSize {
		return decoded, fmt.Errorf("orgpublic: truncated (%d bytes)", len(data))
	}

	decoded.ID = binary.LittleEndian.Uint32(data[:4])
	decoded.PID = binary.LittleEndian.Uint16(data[4:6])
	decoded.X = data[6]
	decoded.Y = data[7]
	return decoded, nil
}

func decodeOrgPrivate(data []byte) (decodedOrgPrivate, error) {
	decoded := decodedOrgPrivate{}
	if len(data) < orgPrivateSize {
		return decoded, fmt.Errorf("orgprivate: truncated (%d bytes)", len(data))
	}

	decoded.ID = binary.LittleEndian.Uint32(data[:4])
	decoded.PID = binary.LittleEndian.Uint16(data[4:6])
	decoded.X = data[6]
	decoded.Y = data[7]
	decoded.HP = math.Float32frombits(binary.LittleEndian.Uint32(data[8:12]))
	decoded.Nutrition = math.Float32frombits(binary.LittleEndian.Uint32(data[12:16]))
	decoded.Water = math.Float32frombits(binary.LittleEndian.Uint32(data[16:20]))
	decoded.Growth = data[20]
	decoded.Fertility = data[21]
	decoded.Age = data[22]
	decoded.Genes = decodedGenes{
		Aggression:       data[23],
		InitialResources: data[24],
		Metabolism:       data[25],
		MaxHPGrowth:      data[26],
		Offspring:        data[27],
		WaterPreference:  data[28],
	}
	decoded.Offspring = data[29]
	return decoded, nil
}

// decodedOrg is the result of decoding a full encodeOrg message (header + payload).
type decodedOrg struct {
	Tick    uint64
	Private bool
	Public  decodedOrgPublic
	Owned   decodedOrgPrivate
}

func decodeOrgMsg(data []byte) (decodedOrg, error) {
	var out decodedOrg
	if len(data) < playerHeaderSize {
		return out, fmt.Errorf("org: truncated header (%d bytes)", len(data))
	}
	if data[1] != wireVersion {
		return out, fmt.Errorf("org: unsupported version %d", data[1])
	}
	out.Tick = uint64(binary.LittleEndian.Uint32(data[2:6]))
	body := data[playerHeaderSize:]

	switch data[0] {
	case msgTypeOrgPrivate:
		out.Private = true
		owned, err := decodeOrgPrivate(body)
		if err != nil {
			return out, err
		}
		out.Owned = owned
	case msgTypeOrgPublic:
		pub, err := decodeOrgPublic(body)
		if err != nil {
			return out, err
		}
		out.Public = pub
	default:
		return out, fmt.Errorf("org: bad msgType %d", data[0])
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

func readPlayerCountsByTile(b []byte, nTiles int) (map[Coord]PIDCounts, error) {
	out := make(map[Coord]PIDCounts, nTiles)

	off := 0
	for range nTiles {
		if off+3 > len(b) {
			return nil, fmt.Errorf("playercounts: truncated tile header at %d bytes", off)
		}
		x, y, nplayers := int(b[off]), int(b[off+1]), int(b[off+2])
		off += 3
		if off+nplayers*playerPerTileSize > len(b) {
			return nil, fmt.Errorf("playercounts: need %d bytes", off+nplayers*playerPerTileSize)
		}

		coord := Coord{X: x, Y: y}
		out[coord] = make(PIDCounts, nplayers)
		tile := out[coord]
		for range nplayers {
			pid := PlayerID(binary.LittleEndian.Uint16(b[off : off+2]))
			n := int(b[off+2])
			tile[pid] = n
			off += 3
		}
	}

	if off != len(b) {
		return nil, fmt.Errorf("playercounts: %d trailing bytes", len(b)-off)
	}
	if len(out) != nTiles {
		return nil, fmt.Errorf("playercounts: expected %d tiles, decoded %d", nTiles, len(out))
	}

	return out, nil
}
