package main

import (
	"testing"
)

func uniformResources(w, h int, nutrition, water float64) [][]Resources {
	grid := make([][]Resources, h)
	for y := range h {
		grid[y] = make([]Resources, w)
		for x := range w {
			grid[y][x] = Resources{Nutrition: nutrition, Water: water}
		}
	}
	return grid
}

func TestClampPredictParams(t *testing.T) {
	h, tr := clampPredictParams(0, 0)
	if h != defaultPredictHorizon || tr != defaultPredictTrials {
		t.Fatalf("defaults: got horizon=%d trials=%d", h, tr)
	}
	h, tr = clampPredictParams(5, 2)
	if h != minPredictHorizon || tr != minPredictTrials {
		t.Fatalf("min clamp: got horizon=%d trials=%d", h, tr)
	}
	h, tr = clampPredictParams(999, 999)
	if h != maxPredictHorizon || tr != maxPredictTrials {
		t.Fatalf("max clamp: got horizon=%d trials=%d", h, tr)
	}
}

func TestRunPredictInvalidCoords(t *testing.T) {
	res := uniformResources(4, 4, 8, 8)
	got := RunPredict(res, PredictPayload{
		Stats: Genes{Metabolism: 1, MaxHPGrowth: 5, Aggression: 1, Offspring: 1, InitialResources: 2, WaterPreference: 5},
		X:     10,
		Y:     0,
	})
	if got.Error == "" {
		t.Fatal("expected error for invalid coordinates")
	}
}

func TestRunPredictInvalidGenes(t *testing.T) {
	res := uniformResources(4, 4, 8, 8)
	got := RunPredict(res, PredictPayload{
		Stats: Genes{Metabolism: 0, MaxHPGrowth: 5, Aggression: 1, Offspring: 1, InitialResources: 2, WaterPreference: 5},
		X:     1,
		Y:     1,
	})
	if got.Error == "" {
		t.Fatal("expected error for invalid genes")
	}
}

func TestRunPredictGoodFitHighPersistence(t *testing.T) {
	// Rich tiles, balanced genes (met covers adult upkeep), water preference matches.
	// High MaxHPGrowth dampens effective metabolism (slow growth/fertility) — keep it modest.
	res := uniformResources(8, 8, 9, 5)
	genes := Genes{
		Metabolism:       3,
		MaxHPGrowth:      5,
		Aggression:       1,
		Offspring:        2,
		InitialResources: 2,
		WaterPreference:  5,
	}
	got := RunPredict(res, PredictPayload{
		Stats:   genes,
		X:       3,
		Y:       3,
		Horizon: 80,
		Trials:  24,
	})
	if got.Error != "" {
		t.Fatalf("unexpected error: %s", got.Error)
	}
	if got.LineagePersistence < 0.5 {
		t.Fatalf("expected good-fit lineage persistence >= 0.5, got %f (neverRepro=%f medianLiving=%f)",
			got.LineagePersistence, got.NeverReproRate, got.MedianLivingAtEnd)
	}
	if got.MedianTicksToRepro == nil {
		t.Fatal("expected median ticks to repro for a thriving lineage")
	}
}

func TestRunPredictBadPreferenceWorseThanMatch(t *testing.T) {
	res := uniformResources(8, 8, 9, 5)
	base := Genes{
		Metabolism:       3,
		MaxHPGrowth:      5,
		Aggression:       1,
		Offspring:        2,
		InitialResources: 2,
		WaterPreference:  5,
	}
	matched := RunPredict(res, PredictPayload{Stats: base, X: 3, Y: 3, Horizon: 80, Trials: 32})
	mismatched := base
	mismatched.WaterPreference = 10
	bad := RunPredict(res, PredictPayload{Stats: mismatched, X: 3, Y: 3, Horizon: 80, Trials: 32})

	if matched.Error != "" || bad.Error != "" {
		t.Fatalf("errors: matched=%q bad=%q", matched.Error, bad.Error)
	}
	// Mismatch should not beat a matched preference (allow small MC noise).
	if bad.LineagePersistence > matched.LineagePersistence+0.15 {
		t.Fatalf("mismatched preference should not clearly outperform match: match=%f bad=%f",
			matched.LineagePersistence, bad.LineagePersistence)
	}
}

func TestRunPredictImpossibleEconomyLowPersistence(t *testing.T) {
	// Poor tiles + very high drain: should rarely persist.
	res := uniformResources(6, 6, 2, 2)
	genes := Genes{
		Metabolism:       10,
		MaxHPGrowth:      15,
		Aggression:       10,
		Offspring:        5,
		InitialResources: 10,
		WaterPreference:  10, // far from tile water 2
	}
	got := RunPredict(res, PredictPayload{
		Stats:   genes,
		X:       2,
		Y:       2,
		Horizon: 80,
		Trials:  24,
	})
	if got.Error != "" {
		t.Fatalf("unexpected error: %s", got.Error)
	}
	if got.LineagePersistence > 0.15 {
		t.Fatalf("expected near-zero persistence for impossible economy, got %f", got.LineagePersistence)
	}
}

func TestMedianInt(t *testing.T) {
	if got := medianInt([]int{1, 3, 2}); got != 2 {
		t.Fatalf("odd median: got %f", got)
	}
	if got := medianInt([]int{1, 2, 3, 4}); got != 2.5 {
		t.Fatalf("even median: got %f", got)
	}
	if got := medianInt(nil); got != 0 {
		t.Fatalf("empty median: got %f", got)
	}
}
