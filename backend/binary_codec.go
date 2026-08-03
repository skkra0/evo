package main

import (
	"encoding/binary"
	"fmt"
	"log"
	"maps"
	"math"
	"slices"
)

const (
	wireVersion = 1

	msgTypeShared      = 1
	msgTypeOrgPrivate  = 2
	msgTypeOrgPublic   = 3
	msgTypeSharedDelta = 4

	// type u8, version u8, tick u32
	sharedHeaderSize = 6

	// type u8, version u8, tick u32, baseTick u32
	deltaHeaderSize = 10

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

func clampU8(n int) uint8 {
	if n > 255 {
		log.Printf("binary_codec: count %d exceeds uint8, clamping to 255", n)
		return 255
	}
	return uint8(n)
}

func buildTileSnapshot(w *World) map[Coord]PIDCounts {
	tiles := make(map[Coord]PIDCounts, len(w.orgsByPoint))
	for coord, orgIDs := range w.orgsByPoint {
		if len(orgIDs) == 0 {
			continue
		}
		tile := make(PIDCounts)
		for id := range orgIDs {
			tile[w.orgs[id].PlayerID]++
		}
		tiles[coord] = tile
	}
	return tiles
}

func appendTileSnapshot(b []byte, snap map[Coord]PIDCounts) []byte {
	// sort the coords for stable snapshot ordering
	coords := make([]Coord, 0, len(snap))
	for coord := range snap {
		coords = append(coords, coord)
	}
	slices.SortFunc(coords, func(a, b Coord) int {
		if a.Y != b.Y {
			return a.Y - b.Y
		}
		return a.X - b.X
	})

	b = binary.LittleEndian.AppendUint16(b, uint16(len(coords)))
	for _, coord := range coords {
		playersOnTile := snap[coord]
		b = append(b, uint8(coord.X), uint8(coord.Y))

		pids := make([]PlayerID, 0, len(playersOnTile))
		for pid := range playersOnTile {
			pids = append(pids, pid)
		}
		slices.Sort(pids)

		// Clamp, don't let the header and the entries actually written
		// disagree — that would desync the decoder the same way an
		// unclamped wraparound would.
		nplayers := clampU8(len(pids))
		b = append(b, nplayers)
		for _, pid := range pids[:int(nplayers)] {
			b = binary.LittleEndian.AppendUint16(b, uint16(pid))
			b = append(b, clampU8(playersOnTile[pid]))
		}
	}

	return b
}

func diffTileSnapshots(prev, cur map[Coord]PIDCounts) map[Coord]PIDCounts {
	changes := make(map[Coord]PIDCounts)
	set := func(coord Coord, pid PlayerID, n int) {
		if changes[coord] == nil {
			changes[coord] = make(PIDCounts)
		}
		changes[coord][pid] = n
	}

	for coord, curTile := range cur {
		prevTile := prev[coord]
		for pid, n := range curTile {
			// A missing entry reads as 0, and a real count is never 0,
			// so this covers both "new" and "changed".
			if prevTile[pid] != n {
				set(coord, pid, n)
			}
		}
	}
	for coord, prevTile := range prev {
		curTile := cur[coord]
		for pid := range prevTile {
			if _, stillThere := curTile[pid]; !stillThere {
				set(coord, pid, 0)
			}
		}
	}

	return changes
}

func applyDelta(base, changes map[Coord]PIDCounts) map[Coord]PIDCounts {
	out := make(map[Coord]PIDCounts, len(base))
	for coord, tile := range base {
		cp := make(PIDCounts, len(tile))
		maps.Copy(cp, tile)
		out[coord] = cp
	}

	for coord, tile := range changes {
		for pid, n := range tile {
			if n == 0 {
				if cur, ok := out[coord]; ok {
					delete(cur, pid)
					if len(cur) == 0 {
						delete(out, coord)
					}
				}
				continue
			}
			if out[coord] == nil {
				out[coord] = make(PIDCounts)
			}
			out[coord][pid] = n
		}
	}

	return out
}

func encodeShared(w *World, snap map[Coord]PIDCounts) []byte {
	buf := make([]byte, 0, sharedHeaderSize+statsBlockSize+nTilesSize+approxTileBlockSize*len(snap))

	buf = append(buf, msgTypeShared, wireVersion)
	buf = binary.LittleEndian.AppendUint32(buf, uint32(w.currentTick))

	buf = appendStats(buf, w.stats)

	buf = appendTileSnapshot(buf, snap)

	return buf
}

func encodeSharedDelta(w *World, baseTick uint64, changes map[Coord]PIDCounts) []byte {
	buf := make([]byte, 0, deltaHeaderSize+statsBlockSize+nTilesSize+approxTileBlockSize*len(changes))

	buf = append(buf, msgTypeSharedDelta, wireVersion)
	buf = binary.LittleEndian.AppendUint32(buf, uint32(w.currentTick))
	buf = binary.LittleEndian.AppendUint32(buf, uint32(baseTick))

	buf = appendStats(buf, w.stats)

	buf = appendTileSnapshot(buf, changes)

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

type decodedSharedDelta struct {
	Tick     uint64
	BaseTick uint64
	Stats    Stats
	Changes  map[Coord]PIDCounts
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

func decodeSharedDelta(data []byte) (decodedSharedDelta, error) {
	var out decodedSharedDelta
	if len(data) < deltaHeaderSize+nTilesSize+statsBlockSize {
		return out, fmt.Errorf("shareddelta: truncated header (%d bytes)", len(data))
	}
	if data[0] != msgTypeSharedDelta {
		return out, fmt.Errorf("shareddelta: bad msgType %d", data[0])
	}
	if data[1] != wireVersion {
		return out, fmt.Errorf("shareddelta: unsupported version %d", data[1])
	}
	out.Tick = uint64(binary.LittleEndian.Uint32(data[2:6]))
	out.BaseTick = uint64(binary.LittleEndian.Uint32(data[6:10]))

	off := deltaHeaderSize
	stats, err := readStats(data[off : off+statsBlockSize])
	if err != nil {
		return out, err
	}
	stats.Tick = out.Tick
	out.Stats = stats
	off += statsBlockSize

	nTiles := int(binary.LittleEndian.Uint16(data[off : off+2]))
	off += 2
	changes, err := readPlayerCountsByTile(data[off:], nTiles)
	if err != nil {
		return out, err
	}

	out.Changes = changes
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
