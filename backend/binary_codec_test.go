package main

import (
	"bytes"
	"math"
	"reflect"
	"slices"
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

	raw := encodeShared(&w, buildTileSnapshot(&w))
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

	raw := encodeShared(&w, buildTileSnapshot(&w))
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

	raw := encodeShared(&w, buildTileSnapshot(&w))
	got, err := decodeShared(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.TileCounts) != wantTiles {
		t.Fatalf("tiles = %d, want %d", len(got.TileCounts), wantTiles)
	}
}

// placeOrgsForTest replaces the world's organisms with exactly the ones
// described by tiles, so a test can express "this is the whole world now" and
// tick-to-tick transitions read as before/after states.
func placeOrgsForTest(w *World, tiles map[Coord]PIDCounts) {
	w.orgs = map[OrgID]Org{}
	w.orgsByPoint = map[Coord]OrgIDSet{}
	id := OrgID(1)
	for coord, counts := range tiles {
		for pid, n := range counts {
			for range n {
				w.orgs[id] = Org{ID: id, PlayerID: pid, X: coord.X, Y: coord.Y}
				if w.orgsByPoint[coord] == nil {
					w.orgsByPoint[coord] = OrgIDSet{}
				}
				w.orgsByPoint[coord][id] = true
				id++
			}
		}
	}
}

// The core delta invariant: applying a delta to the previous tick's state must
// produce exactly what a fresh keyframe of the new tick decodes to.
func TestEncodeDecodeSharedDeltaRoundTrip(t *testing.T) {
	cases := []struct {
		name       string
		before     map[Coord]PIDCounts
		after      map[Coord]PIDCounts
		wantChange int // distinct (tile,player) entries expected on the wire
	}{{
		name:       "count changed on a shared tile",
		before:     map[Coord]PIDCounts{{X: 3, Y: 4}: {7: 2, 9: 1}},
		after:      map[Coord]PIDCounts{{X: 3, Y: 4}: {7: 5, 9: 1}},
		wantChange: 1,
	}, {
		name:       "organism moves between tiles",
		before:     map[Coord]PIDCounts{{X: 1, Y: 1}: {7: 1}},
		after:      map[Coord]PIDCounts{{X: 2, Y: 1}: {7: 1}},
		wantChange: 2, // old tile removed, new tile added
	}, {
		name:       "tile empties completely",
		before:     map[Coord]PIDCounts{{X: 5, Y: 5}: {1: 1}, {X: 6, Y: 6}: {2: 3}},
		after:      map[Coord]PIDCounts{{X: 6, Y: 6}: {2: 3}},
		wantChange: 1,
	}, {
		name:       "one player joins a tile as another leaves",
		before:     map[Coord]PIDCounts{{X: 8, Y: 2}: {1: 2}},
		after:      map[Coord]PIDCounts{{X: 8, Y: 2}: {4: 3}},
		wantChange: 2,
	}, {
		name:       "world empties entirely",
		before:     map[Coord]PIDCounts{{X: 0, Y: 0}: {1: 1}},
		after:      map[Coord]PIDCounts{},
		wantChange: 1,
	}, {
		name:       "nothing changes",
		before:     map[Coord]PIDCounts{{X: 3, Y: 3}: {1: 2}},
		after:      map[Coord]PIDCounts{{X: 3, Y: 3}: {1: 2}},
		wantChange: 0,
	}}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := NewWorld(0, 40, 25)
			w.stats = newStatsFixture(1)

			w.currentTick = 1
			placeOrgsForTest(&w, tc.before)
			prevSnap := buildTileSnapshot(&w)
			baseDecoded, err := decodeShared(encodeShared(&w, prevSnap))
			if err != nil {
				t.Fatal(err)
			}

			w.currentTick = 2
			placeOrgsForTest(&w, tc.after)
			curSnap := buildTileSnapshot(&w)
			changes := diffTileSnapshots(prevSnap, curSnap)

			rawDelta := encodeSharedDelta(&w, 1, changes)
			if rawDelta[0] != msgTypeSharedDelta || rawDelta[1] != wireVersion {
				t.Fatalf("delta header type/version = %d/%d", rawDelta[0], rawDelta[1])
			}

			gotDelta, err := decodeSharedDelta(rawDelta)
			if err != nil {
				t.Fatal(err)
			}
			if gotDelta.Tick != 2 || gotDelta.BaseTick != 1 {
				t.Fatalf("tick/baseTick = %d/%d, want 2/1", gotDelta.Tick, gotDelta.BaseTick)
			}

			gotEntries := 0
			for _, tile := range gotDelta.Changes {
				gotEntries += len(tile)
			}
			if gotEntries != tc.wantChange {
				t.Fatalf("changed entries = %d, want %d", gotEntries, tc.wantChange)
			}

			// A quiet tick should cost only the fixed header + stats block.
			if tc.wantChange == 0 && len(rawDelta) != deltaHeaderSize+statsBlockSize+nTilesSize {
				t.Fatalf("unchanged delta = %d bytes, want %d",
					len(rawDelta), deltaHeaderSize+statsBlockSize+nTilesSize)
			}

			wantDecoded, err := decodeShared(encodeShared(&w, curSnap))
			if err != nil {
				t.Fatal(err)
			}
			applied := applyDelta(baseDecoded.TileCounts, gotDelta.Changes)
			if !reflect.DeepEqual(applied, wantDecoded.TileCounts) {
				t.Fatalf("delta applied to base = %v, want %v", applied, wantDecoded.TileCounts)
			}
		})
	}
}

// Canonical ordering: identical logical state must produce identical bytes,
// which is what makes snapshot diffing (and this assertion) meaningful given
// Go's randomized map iteration.
func TestCanonicalOrderingIsStable(t *testing.T) {
	w := NewWorld(0, 40, 25)
	w.currentTick = 3
	w.stats = newStatsFixture(3)
	placeOrgsForTest(&w, map[Coord]PIDCounts{
		{X: 3, Y: 4}:   {7: 2, 9: 1, 2: 4},
		{X: 39, Y: 24}: {1: 1},
		{X: 0, Y: 0}:   {5: 2, 3: 1},
	})

	want := encodeShared(&w, buildTileSnapshot(&w))
	for i := range 50 {
		if got := encodeShared(&w, buildTileSnapshot(&w)); !bytes.Equal(got, want) {
			t.Fatalf("encode %d differs from first encode of identical state", i)
		}
	}
}

func TestDiffTileSnapshots(t *testing.T) {
	tileA, tileB := Coord{X: 1, Y: 1}, Coord{X: 2, Y: 2}

	cases := []struct {
		name       string
		prev, cur  map[Coord]PIDCounts
		wantChange map[Coord]PIDCounts
	}{{
		name:       "added tile",
		prev:       map[Coord]PIDCounts{},
		cur:        map[Coord]PIDCounts{tileA: {1: 2}},
		wantChange: map[Coord]PIDCounts{tileA: {1: 2}},
	}, {
		name:       "removed tile encodes count 0",
		prev:       map[Coord]PIDCounts{tileA: {1: 2}},
		cur:        map[Coord]PIDCounts{},
		wantChange: map[Coord]PIDCounts{tileA: {1: 0}},
	}, {
		name:       "count changed",
		prev:       map[Coord]PIDCounts{tileA: {1: 2}},
		cur:        map[Coord]PIDCounts{tileA: {1: 3}},
		wantChange: map[Coord]PIDCounts{tileA: {1: 3}},
	}, {
		name:       "simultaneous add and remove on one tile",
		prev:       map[Coord]PIDCounts{tileA: {1: 2}},
		cur:        map[Coord]PIDCounts{tileA: {2: 1}},
		wantChange: map[Coord]PIDCounts{tileA: {1: 0, 2: 1}},
	}, {
		name:       "untouched tile is omitted",
		prev:       map[Coord]PIDCounts{tileA: {1: 2}, tileB: {3: 1}},
		cur:        map[Coord]PIDCounts{tileA: {1: 2}, tileB: {3: 9}},
		wantChange: map[Coord]PIDCounts{tileB: {3: 9}},
	}, {
		name:       "no changes",
		prev:       map[Coord]PIDCounts{tileA: {1: 2}},
		cur:        map[Coord]PIDCounts{tileA: {1: 2}},
		wantChange: map[Coord]PIDCounts{},
	}, {
		name:       "empty to empty",
		prev:       map[Coord]PIDCounts{},
		cur:        map[Coord]PIDCounts{},
		wantChange: map[Coord]PIDCounts{},
	}}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := diffTileSnapshots(tc.prev, tc.cur)
			if !reflect.DeepEqual(got, tc.wantChange) {
				t.Fatalf("diff = %v, want %v", got, tc.wantChange)
			}
			// Whatever the diff says, applying it must reproduce cur.
			if applied := applyDelta(tc.prev, got); !reflect.DeepEqual(applied, tc.cur) {
				t.Fatalf("applying diff to prev = %v, want %v", applied, tc.cur)
			}
		})
	}
}

func TestDecodeSharedDeltaRejectsBadInput(t *testing.T) {
	w := NewWorld(0, 10, 10)
	w.currentTick = 2
	w.stats = newStatsFixture(2)
	placeOrgsForTest(&w, map[Coord]PIDCounts{{X: 1, Y: 1}: {1: 1}})
	raw := encodeSharedDelta(&w, 1, buildTileSnapshot(&w))

	for _, n := range []int{0, 1, deltaHeaderSize, deltaHeaderSize + statsBlockSize, len(raw) - 1} {
		if _, err := decodeSharedDelta(raw[:n]); err == nil {
			t.Fatalf("expected error decoding %d of %d bytes", n, len(raw))
		}
	}

	badType := slices.Clone(raw)
	badType[0] = msgTypeShared
	if _, err := decodeSharedDelta(badType); err == nil {
		t.Fatal("expected error for bad msgType")
	}

	badVersion := slices.Clone(raw)
	badVersion[1] = wireVersion + 1
	if _, err := decodeSharedDelta(badVersion); err == nil {
		t.Fatal("expected error for bad version")
	}
}

func TestDecodeSharedRejectsBadType(t *testing.T) {
	w := NewWorld(0, 10, 10)
	w.stats = newStatsFixture(0)
	raw := encodeShared(&w, buildTileSnapshot(&w))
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
	raw := encodeShared(&w, buildTileSnapshot(&w))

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
