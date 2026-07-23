package main

import (
	"math"
	"testing"
)

func TestEncodeDecodeSharedRoundTrip(t *testing.T) {
	w := NewWorld(0, 40, 25)
	w.currentTick = 42
	w.stats = Stats{
		Tick: 42,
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
	w.orgs[1] = Org{
		ID: 1, PlayerID: 7,
		Nutrition: 1.5, Water: 2.25, HP: 3.75,
		Growth: 0.5, Fertility: 1.0, Age: 9, X: 3, Y: 4,
	}
	w.orgs[2] = Org{
		ID: 2, PlayerID: 7,
		Nutrition: 0, Water: 0, HP: 0.1,
		Growth: 0, Fertility: 0.25, Age: 100, X: 39, Y: 24,
	}

	raw := encodeShared(&w)
	if raw[0] != msgTypeShared || raw[1] != wireVersion {
		t.Fatalf("header type/version = %d/%d", raw[0], raw[1])
	}
	if len(raw) != sharedHeaderSize+statsBlockSize+2*orgPublicStride {
		t.Fatalf("len = %d, want %d", len(raw), sharedHeaderSize+statsBlockSize+2*orgPublicStride)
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
	if len(got.Orgs) != 2 {
		t.Fatalf("orgs = %d", len(got.Orgs))
	}

	byID := map[OrgID]OrgView{}
	for _, o := range got.Orgs {
		byID[o.ID] = o
	}
	o1 := byID[1]
	if o1.PlayerID != 7 || o1.X != 3 || o1.Y != 4 {
		t.Fatalf("org1 meta: %+v", o1)
	}
	// Public view must not leak private fields (struct only has public ones).
	o2 := byID[2]
	if o2.X != 39 || o2.Y != 24 {
		t.Fatalf("org2: %+v", o2)
	}
}

func TestEncodeDecodePlayerExtrasRoundTrip(t *testing.T) {
	wv := WorldView{
		orgs: map[OrgID]Org{
			10: {
				ID: 10, PlayerID: 1,
				HP: 3.75, Nutrition: 4.5, Water: 3.25, Growth: 0.5, Fertility: 0.25, Age: 12,
				Genes: Genes{
					Aggression: 3, InitialResources: 4, Metabolism: 5,
					MaxHPGrowth: 6, Offspring: 2, WaterPreference: 7,
				},
				OrgStats: OrgStats{Offspring: 11},
			},
			11: {
				ID: 11, PlayerID: 1,
				Nutrition: 0, Water: 0, Growth: 0, Fertility: 0, Age: 0,
				Genes: Genes{
					Aggression: 1, InitialResources: 1, Metabolism: 1,
					MaxHPGrowth: 1, Offspring: 1, WaterPreference: 1,
				},
				OrgStats: OrgStats{Offspring: 0},
			},
		},
		orgsByPlayer: map[PlayerID]OrgIDSet{
			1: {10: true, 11: true},
			2: {},
		},
	}

	raw := encodePlayer(&wv, 1)
	if len(raw) != playerHeaderSize+2*orgPrivateStride {
		t.Fatalf("len = %d", len(raw))
	}
	got, err := decodePlayer(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Owned) != 2 {
		t.Fatalf("owned = %d", len(got.Owned))
	}
	byID := map[OrgID]decodedOwnedExtra{}
	for _, e := range got.Owned {
		byID[e.ID] = e
	}
	e10 := byID[10]
	if e10.Genes.Aggression != 3 || e10.Genes.WaterPreference != 7 || e10.OrgStats.Offspring != 11 {
		t.Fatalf("extra 10 genes/stats: %+v", e10)
	}
	if math.Abs(e10.HP-3.75) > 1e-5 {
		t.Fatalf("extra 10 hp: %+v", e10)
	}
	if math.Abs(e10.Nutrition-4.5) > 1e-5 || math.Abs(e10.Water-3.25) > 1e-5 {
		t.Fatalf("extra 10 resources: %+v", e10)
	}
	if math.Abs(e10.Growth-0.5) > 0.01 || math.Abs(e10.Fertility-0.25) > 0.01 || e10.Age != 12 {
		t.Fatalf("extra 10 growth/fert/age: %+v", e10)
	}

	empty := encodePlayer(&wv, 2)
	dec, err := decodePlayer(empty)
	if err != nil {
		t.Fatal(err)
	}
	if len(dec.Owned) != 0 {
		t.Fatalf("expected empty owned, got %d", len(dec.Owned))
	}
}

func TestDecodeSharedRejectsBadType(t *testing.T) {
	_, err := decodeShared([]byte{msgTypePlayer, wireVersion, 0, 0, 0, 0, 0, 0, 0, 0})
	if err == nil {
		t.Fatal("expected error")
	}
}
