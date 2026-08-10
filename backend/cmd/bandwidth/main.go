// Command bandwidth measures the real, delta-encoded shared-broadcast cost
// of a maxed-resource evo map at steady-state population, and projects it to
// a monthly-egress-per-player figure.
package main

import (
	"flag"
	"fmt"
	"os"

	sim "github.com/skkra0/evo/sim"
)

// spawnPlayers joins numPlayers organisms, one per player, spread evenly
// across the map, all sharing one genome. A maxed-resource map plus one
// organism per player is the worst-case-density scenario: population grows
// to the map's carrying capacity rather than being limited by terrain.
func spawnPlayers(w *sim.World, numPlayers, width, height int) error {
	genes := sim.Genes{Metabolism: 5, Aggression: 1, InitialResources: 3, MaxHPGrowth: 5, Offspring: 2, WaterPreference: 10}
	if err := genes.ValidateOnJoin(); err != nil {
		return fmt.Errorf("genome invalid: %w", err)
	}
	for i := range numPlayers {
		ja := sim.JoinPayload{
			PID:   sim.PlayerID(i + 1),
			Stats: genes,
			X:     (i * width) / numPlayers,
			Y:     (i * height) / numPlayers,
		}
		if err := ja.Apply(w); err != nil {
			return fmt.Errorf("join player %d: %w", i, err)
		}
	}
	return nil
}

// awaitSteadyState ticks w until population stops trending: it compares the
// mean population over a trailing window against the window immediately
// before it, and considers the world steady once that relative change stays
// under threshold for streak consecutive checks in a row (one flat window
// isn't enough — logistic growth to carrying capacity is noisy). Checks run
// every window ticks. Returns the tick steady state was declared, or an
// error if maxTicks is reached first (e.g. an oscillating or extinct world).
func awaitSteadyState(w *sim.World, window, streak int, threshold float64, maxTicks int) (int, error) {
	history := make([]int, 0, maxTicks)
	consecutive := 0

	for tick := 1; tick <= maxTicks; tick++ {
		fmt.Printf("%d %d\n", tick, w.PopulationCount())
		w.Tick()
		history = append(history, w.PopulationCount())

		if tick < 2*window || tick%window != 0 {
			continue
		}

		mean := func(s []int) float64 {
			sum := 0
			for _, n := range s {
				sum += n
			}
			return float64(sum) / float64(len(s))
		}
		recent := mean(history[tick-window : tick])
		prev := mean(history[tick-2*window : tick-window])

		relChange := 0.0
		if prev > 0 {
			relChange = (recent - prev) / prev
			if relChange < 0 {
				relChange = -relChange
			}
		}

		if relChange < threshold {
			consecutive++
			if consecutive >= streak {
				return tick, nil
			}
		} else {
			consecutive = 0
		}
	}

	return maxTicks, fmt.Errorf("population did not settle within %d ticks (last count: %d)", maxTicks, w.PopulationCount())
}

// measure samples numSampleTicks of real encoder output starting from w's
// current (assumed steady-state) tick, and reports the blended per-connection
// wire cost under the real frame-selection policy (delta every tick, full
// keyframe every sim.PeriodicKeyframeInterval ticks).
func measure(w *sim.World, numSampleTicks int) (avgWireRaw, avgWireComp, avgEntries, avgChanged float64) {
	var prevSnap map[sim.Coord]sim.PIDCounts
	var sumRaw, sumComp, sumEntries, sumChanged float64

	for i := range numSampleTicks {
		w.Tick()
		fmt.Println(i)

		var sample sim.FrameSample
		sample, prevSnap = w.BuildFrame(prevSnap)

		raw, comp := sample.WireBytes()
		sumRaw += float64(raw)
		sumComp += float64(comp)
		sumEntries += float64(sample.Entries)
		sumChanged += float64(sample.ChangedEntries)
	}

	n := float64(numSampleTicks)
	return sumRaw / n, sumComp / n, sumEntries / n, sumChanged / n
}

func gbPerMonth(bytesPerTick float64) float64 {
	return bytesPerTick * sim.TicksPerMonth / 1e9
}

func main() {
	var players, maps, width, height int
	var window, streak, sampleTicks, maxTicks int
	var threshold float64
	flag.IntVar(&players, "players", 20, "players per map (one organism each)")
	flag.IntVar(&maps, "maps", 20, "number of maps, for scaling the total")
	flag.IntVar(&width, "width", 40, "map width")
	flag.IntVar(&height, "height", 25, "map height")
	flag.IntVar(&window, "window", 100, "ticks per steady-state comparison window")
	flag.IntVar(&streak, "streak", 3, "consecutive stable windows required")
	flag.Float64Var(&threshold, "threshold", 0.02, "max relative population change between windows to call it stable")
	flag.IntVar(&maxTicks, "max-ticks", 5000, "give up on steady state after this many ticks")
	flag.IntVar(&sampleTicks, "sample-ticks", 1000, "ticks to sample once steady")
	flag.Parse()

	w := sim.NewIdealWorld(0, width, height)
	if err := spawnPlayers(&w, players, width, height); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	steadyTick, err := awaitSteadyState(&w, window, streak, threshold, maxTicks)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("steady state reached at tick %d (population %d)\n", steadyTick, w.PopulationCount())

	avgWireRaw, avgWireComp, avgEntries, avgChanged := measure(&w, sampleTicks)

	fmt.Printf("\n-- tile churn (%d sampled ticks) --\n", sampleTicks)
	fmt.Printf("(tile,player) entries/tick: %.0f\n", avgEntries)
	fmt.Printf("changed entries/tick:       %.0f\n", avgChanged)
	fmt.Printf("entry churn rate:           %.1f%%\n", 100*avgChanged/avgEntries)

	fmt.Printf("\n-- what a synced connection receives (delta/tick, keyframe every %d) --\n", sim.PeriodicKeyframeInterval)
	fmt.Printf("blended: raw=%.0fB compressed=%.0fB per tick\n", avgWireRaw, avgWireComp)

	perPlayer := gbPerMonth(avgWireComp)
	fmt.Printf("\n-- monthly egress (2 Hz, 30-day month) --\n")
	fmt.Printf("GB/mo/player: %.2f\n", perPlayer)
	fmt.Printf("GB/mo/map (%d players): %.2f\n", players, perPlayer*float64(players))
	fmt.Printf("GB/mo total (%d maps):  %.2f\n", maps, perPlayer*float64(players)*float64(maps))

	_, followComp := sim.FollowedOrgWireSize()
	followGB := gbPerMonth(float64(followComp))
	fmt.Printf("\nfollowed-organism stream: %dB/tick compressed, +%.2f GB/mo/player\n", followComp, followGB)
	fmt.Printf("worst case (always following): %.2f GB/mo/player\n", perPlayer+followGB)
}
