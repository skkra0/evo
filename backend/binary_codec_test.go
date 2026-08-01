package main

import (
	"math"
	"testing"
)

func newStatsFixture(tick uint64) Stats {
	return Stats{
		Tick: tick,
		AllTimeStats: AllTimeStats{
			OrgCount:     10,
			DeathCount:   2,
			AvgLifespan:  12.5,
			AvgOffspring: 1.25,
		},
		TickStats: TickStats{
			OrgCount:     2,
			AvgAge:       3.5,
			AvgOffspring: 0.5,
			AvgGenes: FloatGenes{
				Aggression:       4.1,
				InitialResources: 5.2,
				Metabolism:       6.3,
				MaxHPGrowth:      7.4,
				Offspring:        2.5,
				WaterPreference:  3.6,
			},
		},
	}
}

func approxEqual(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func TestEncodeDecodeSharedRoundTrip(t *testing.T) {
	w := NewWorld(0, 40, 25)
	w.currentTick = 42
	w.stats = newStatsFixture(42)

	// Tile (3,4): two orgs from player 7 (count 2), one from player 9.
	w.orgs[1] = Org{ID: 1, PlayerID: 7, X: 3, Y: 4}
	w.orgs[2] = Org{ID: 2, PlayerID: 7, X: 3, Y: 4}
	w.orgs[3] = Org{ID: 3, PlayerID: 9, X: 3, Y: 4}
	w.orgsByPoint[Coord{X: 3, Y: 4}] = OrgIDSet{1: true, 2: true, 3: true}

	// Tile (39,24): a single org from player 1.
	w.orgs[4] = Org{ID: 4, PlayerID: 1, X: 39, Y: 24}
	w.orgsByPoint[Coord{X: 39, Y: 24}] = OrgIDSet{4: true}

	raw := encodeShared(&w)
	if raw[0] != msgTypeShared || raw[1] != wireVersion {
		t.Fatalf("header type/version = %d/%d", raw[0], raw[1])
	}

	got, err := decodeShared(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.Tick != 42 {
		t.Fatalf("tick = %d", got.Tick)
	}
	if got.Stats.TickStats.OrgCount != 2 {
		t.Fatalf("tick orgCount = %d", got.Stats.TickStats.OrgCount)
	}
	if !approxEqual(float64(got.Stats.TickStats.AvgGenes.MaxHPGrowth), 7.4, 1e-4) {
		t.Fatalf("avg maxHPGrowth = %v", got.Stats.TickStats.AvgGenes.MaxHPGrowth)
	}

	if len(got.TileCounts) != 2 {
		t.Fatalf("tiles = %d, want 2", len(got.TileCounts))
	}

	tile1, ok := got.TileCounts[Coord{X: 3, Y: 4}]
	if !ok {
		t.Fatalf("missing tile (3,4)")
	}
	if tile1[7] != 2 {
		t.Fatalf("player 7 count on (3,4) = %d, want 2", tile1[7])
	}
	if tile1[9] != 1 {
		t.Fatalf("player 9 count on (3,4) = %d, want 1", tile1[9])
	}

	tile2, ok := got.TileCounts[Coord{X: 39, Y: 24}]
	if !ok {
		t.Fatalf("missing tile (39,24)")
	}
	if tile2[1] != 1 {
		t.Fatalf("player 1 count on (39,24) = %d, want 1", tile2[1])
	}
}

func TestEncodeDecodeSharedEmptyWorld(t *testing.T) {
	w := NewWorld(0, 10, 10)
	w.stats = newStatsFixture(0)

	raw := encodeShared(&w)
	got, err := decodeShared(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.TileCounts) != 0 {
		t.Fatalf("expected no tiles, got %d", len(got.TileCounts))
	}
}

// A tile count that overflows a single byte (e.g. a populous 40×25 world)
// must not wrap around and desync the decoder.
func TestEncodeDecodeSharedManyTiles(t *testing.T) {
	const width, height = 40, 25 // 1000 tiles, > 255
	w := NewWorld(0, width, height)
	w.stats = newStatsFixture(0)

	id := OrgID(1)
	wantTiles := 0
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			wantTiles++
			w.orgs[id] = Org{ID: id, PlayerID: 1, X: x, Y: y}
			w.orgsByPoint[Coord{X: x, Y: y}] = OrgIDSet{id: true}
			id++
		}
	}
	if wantTiles <= 255 {
		t.Fatalf("test setup: need > 255 tiles, got %d", wantTiles)
	}

	raw := encodeShared(&w)
	got, err := decodeShared(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.TileCounts) != wantTiles {
		t.Fatalf("tiles = %d, want %d", len(got.TileCounts), wantTiles)
	}
}

func TestDecodeSharedRejectsBadType(t *testing.T) {
	w := NewWorld(0, 10, 10)
	w.stats = newStatsFixture(0)
	raw := encodeShared(&w)
	raw[0] = msgTypeOrgPublic
	if _, err := decodeShared(raw); err == nil {
		t.Fatal("expected error for bad msgType")
	}
}

func TestDecodeSharedRejectsTruncated(t *testing.T) {
	w := NewWorld(0, 10, 10)
	w.stats = newStatsFixture(0)
	w.orgs[1] = Org{ID: 1, PlayerID: 1, X: 1, Y: 1}
	w.orgsByPoint[Coord{X: 1, Y: 1}] = OrgIDSet{1: true}
	raw := encodeShared(&w)

	for _, n := range []int{0, 1, sharedHeaderSize, sharedHeaderSize + statsBlockSize, len(raw) - 1} {
		if _, err := decodeShared(raw[:n]); err == nil {
			t.Fatalf("expected error decoding %d of %d bytes", n, len(raw))
		}
	}
}

func TestReadPlayerCountsByTileRejectsTruncated(t *testing.T) {
	// One tile: x=1,y=2,nplayers=1, then (pid u16, count u8).
	full := []byte{1, 2, 1, 5, 0, 3}
	if _, err := readPlayerCountsByTile(full, 1); err != nil {
		t.Fatalf("valid input rejected: %v", err)
	}
	for n := range len(full) {
		if _, err := readPlayerCountsByTile(full[:n], 1); err == nil {
			t.Fatalf("expected error for %d-byte truncated input", n)
		}
	}
	// Trailing garbage after the declared tile count should also error.
	if _, err := readPlayerCountsByTile(append(full, 0xFF), 1); err == nil {
		t.Fatal("expected error for trailing bytes")
	}
	// Fewer tiles decoded than declared should error.
	if _, err := readPlayerCountsByTile(full, 2); err == nil {
		t.Fatal("expected error when nTiles doesn't match decoded tile count")
	}
}

func TestEncodeDecodeOrgPublicRoundTrip(t *testing.T) {
	wv := WorldView{
		tick: 7,
		orgs: map[OrgID]Org{
			5: {ID: 5, PlayerID: 3, X: 12, Y: 34},
		},
		orgsByPlayer: map[PlayerID]OrgIDSet{
			1: {}, // requester doesn't own org 5
		},
	}

	raw := encodeOrg(&wv, 1, 5)
	if raw[0] != msgTypeOrgPublic {
		t.Fatalf("msgType = %d, want public", raw[0])
	}

	decoded, err := decodeOrgMsg(raw)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Private {
		t.Fatal("expected public decode")
	}
	if decoded.Tick != 7 {
		t.Fatalf("tick = %d", decoded.Tick)
	}
	if decoded.Public.ID != 5 || decoded.Public.PID != 3 || decoded.Public.X != 12 || decoded.Public.Y != 34 {
		t.Fatalf("public: %+v", decoded.Public)
	}
}

func TestEncodeDecodeOrgPrivateRoundTrip(t *testing.T) {
	wv := WorldView{
		tick: 99,
		orgs: map[OrgID]Org{
			10: {
				ID: 10, PlayerID: 1,
				X: 8, Y: 9,
				HP: 3.75, Nutrition: 4.5, Water: 3.25, Growth: 0.5, Fertility: 0.25, Age: 12,
				Genes: Genes{
					Aggression: 3, InitialResources: 4, Metabolism: 5,
					MaxHPGrowth: 6, Offspring: 2, WaterPreference: 7,
				},
				OrgStats: OrgStats{Offspring: 11},
			},
		},
		orgsByPlayer: map[PlayerID]OrgIDSet{
			1: {10: true},
		},
	}

	raw := encodeOrg(&wv, 1, 10)
	if raw[0] != msgTypeOrgPrivate {
		t.Fatalf("msgType = %d, want private", raw[0])
	}

	decoded, err := decodeOrgMsg(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !decoded.Private {
		t.Fatal("expected private decode")
	}
	if decoded.Tick != 99 {
		t.Fatalf("tick = %d", decoded.Tick)
	}

	owned := decoded.Owned
	if owned.ID != 10 || owned.PID != 1 || owned.X != 8 || owned.Y != 9 {
		t.Fatalf("owned meta: %+v", owned)
	}
	if !approxEqual(float64(owned.HP), 3.75, 1e-5) {
		t.Fatalf("owned HP: %v", owned.HP)
	}
	if !approxEqual(float64(owned.Nutrition), 4.5, 1e-5) || !approxEqual(float64(owned.Water), 3.25, 1e-5) {
		t.Fatalf("owned resources: %+v", owned)
	}
	if !approxEqual(u8ToUnit(owned.Growth), 0.5, 0.01) || !approxEqual(u8ToUnit(owned.Fertility), 0.25, 0.01) {
		t.Fatalf("owned growth/fertility: %+v", owned)
	}
	if owned.Age != 12 {
		t.Fatalf("owned age: %d", owned.Age)
	}
	if owned.Genes.Aggression != 3 || owned.Genes.WaterPreference != 7 {
		t.Fatalf("owned genes: %+v", owned.Genes)
	}
	if owned.Offspring != 11 {
		t.Fatalf("owned offspring: %d", owned.Offspring)
	}
}

func TestDecodeOrgMsgRejectsTruncated(t *testing.T) {
	wv := WorldView{
		tick:         1,
		orgs:         map[OrgID]Org{1: {ID: 1, PlayerID: 1, X: 1, Y: 1}},
		orgsByPlayer: map[PlayerID]OrgIDSet{1: {1: true}},
	}
	raw := encodeOrg(&wv, 1, 1)
	for _, n := range []int{0, 1, playerHeaderSize, len(raw) - 1} {
		if _, err := decodeOrgMsg(raw[:n]); err == nil {
			t.Fatalf("expected error decoding %d of %d bytes", n, len(raw))
		}
	}
}

func TestUnitToU8RoundTrip(t *testing.T) {
	cases := []float64{0, 0.25, 0.5, 0.75, 1}
	for _, v := range cases {
		got := u8ToUnit(unitToU8(v))
		if !approxEqual(got, v, 0.01) {
			t.Fatalf("unitToU8/u8ToUnit(%v) round trip = %v", v, got)
		}
	}
	if unitToU8(-1) != 0 {
		t.Fatal("unitToU8(-1) should clamp to 0")
	}
	if unitToU8(2) != 255 {
		t.Fatal("unitToU8(2) should clamp to 255")
	}
}
