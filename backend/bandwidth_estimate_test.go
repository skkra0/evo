package main

import (
	"bytes"
	"compress/flate"
	"fmt"
	"reflect"
	"testing"
)

// newBenchWorld builds the shared measurement scenario: a fully-maxed-resource
// map (so population reaches the map's carrying capacity rather than being
// limited by terrain) seeded with numPlayers players spread across it, all
// sharing one genome. This is a worst-case density scenario, which is the
// right basis for a bandwidth ceiling.
func newBenchWorld(t *testing.T, numPlayers, width, height int) *World {
	t.Helper()

	w := NewWorld(0, width, height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			w.resources[y][x] = Resources{Nutrition: MaxResource, Water: MaxResource}
		}
	}

	genes := Genes{Metabolism: 5, Aggression: 1, InitialResources: 3, MaxHPGrowth: 5, Offspring: 2, WaterPreference: 10}
	if err := genes.validateOnJoin(); err != nil {
		t.Fatalf("genome invalid: %v", err)
	}
	for i := 0; i < numPlayers; i++ {
		ja := JoinPayload{
			PID:   PlayerID(i + 1),
			Stats: genes,
			X:     (i * width) / numPlayers,
			Y:     (i * height) / numPlayers,
		}
		if err := ja.Apply(&w); err != nil {
			t.Fatalf("join %d failed: %v", i, err)
		}
	}
	return &w
}

// compressedSize replicates gorilla/websocket's permessage-deflate framing
// exactly: server.go never calls SetCompressionLevel, so the wire uses the
// library default (level 1, no context takeover — see compression.go:18,44).
// Each message is compressed independently with a fresh writer, flushed
// (sync flush, not Close, since gorilla pools+reuses the flate.Writer across
// messages), and the trailing 0x00 0x00 0xff 0xff sync marker is stripped
// per RFC 7692 before going on the wire.
func compressedSize(data []byte) int {
	var buf bytes.Buffer
	fw, err := flate.NewWriter(&buf, 1)
	if err != nil {
		panic(err)
	}
	if _, err := fw.Write(data); err != nil {
		panic(err)
	}
	if err := fw.Flush(); err != nil {
		panic(err)
	}
	out := buf.Bytes()
	tail := out[len(out)-4:]
	if !bytes.Equal(tail, []byte{0, 0, 0xff, 0xff}) {
		panic(fmt.Sprintf("unexpected flate sync-flush trailer: %x", tail))
	}
	return len(out) - 4
}

// TestBandwidthEstimate is a throwaway measurement harness, not a
// correctness test: it drives a 40x25 world to steady state with 20
// max-resource tiles and 20 players sharing one genome, then reports the
// real encodeShared() payload size (raw and permessage-deflate-compressed)
// so we can extrapolate monthly egress instead of guessing at tile/player
// occupancy or compression ratio.
func TestBandwidthEstimate(t *testing.T) {
	const width, height = 40, 25
	const numPlayers = 20
	const numTicks = 1500

	w := newBenchWorld(t, numPlayers, width, height)

	const totalTiles = width * height
	const warmupTicks = 500 // let population reach steady state before sampling

	var maxShared, minShared int = 0, 1 << 30
	var sumShared, sumCompressed, sampleCount int
	for i := 0; i < numTicks; i++ {
		w.tick()
		shared := encodeShared(w, buildTileSnapshot(w))
		l := len(shared)
		if i >= warmupTicks {
			sumShared += l
			sumCompressed += compressedSize(shared)
			sampleCount++
			if l > maxShared {
				maxShared = l
			}
			if l < minShared {
				minShared = l
			}
		}
		if i%100 == 0 || i == numTicks-1 {
			t.Logf("tick %5d: orgs=%6d occupiedTiles=%4d/%d sharedBytes=%5d",
				w.currentTick, len(w.orgs), len(w.orgsByPoint), totalTiles, l)
		}
	}

	avgShared := float64(sumShared) / float64(sampleCount)
	avgCompressed := float64(sumCompressed) / float64(sampleCount)

	fmt.Printf("\n=== Bandwidth estimate (20 players, 40x25 map, steady state) ===\n")
	fmt.Printf("final tick:                 %d\n", w.currentTick)
	fmt.Printf("organisms alive (final):    %d\n", len(w.orgs))
	fmt.Printf("occupied tiles (final):     %d / %d\n", len(w.orgsByPoint), totalTiles)
	fmt.Printf("steady-state window:        ticks %d-%d (%d samples)\n", warmupTicks, numTicks, sampleCount)
	fmt.Printf("shared payload (raw):        avg=%.0f min=%d max=%d bytes\n", avgShared, minShared, maxShared)
	fmt.Printf("shared payload (compressed): avg=%.0f bytes (%.0f%% of raw)\n", avgCompressed, 100*avgCompressed/avgShared)

	const ticksPerMonth = 2 * 60 * 60 * 24 * 30 // 2 ticks/sec, 30-day month
	rawMonthlyPerPlayer := avgShared * float64(ticksPerMonth)
	compMonthlyPerPlayer := avgCompressed * float64(ticksPerMonth)
	fmt.Printf("\nticks/month (2 Hz): %d\n", ticksPerMonth)
	fmt.Printf("raw:        %.2f GB/mo/player   %.2f GB/mo/map (x%d)\n", rawMonthlyPerPlayer/1e9, rawMonthlyPerPlayer*numPlayers/1e9, numPlayers)
	fmt.Printf("compressed: %.2f GB/mo/player   %.2f GB/mo/map (x%d)\n", compMonthlyPerPlayer/1e9, compMonthlyPerPlayer*numPlayers/1e9, numPlayers)
}

// steadyStateSharedBytes drives a fresh 40x25, all-max-resource world with
// numPlayers players (same fixed genome, spread across the map) and returns
// the average raw and permessage-deflate-compressed encodeShared() payload
// size over a steady-state window.
func steadyStateSharedBytes(t *testing.T, numPlayers, numTicks, warmupTicks int) (avgRaw, avgCompressed float64, finalOrgs, finalTiles int) {
	const width, height = 40, 25
	w := NewWorld(0, width, height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			w.resources[y][x] = Resources{Nutrition: MaxResource, Water: MaxResource}
		}
	}
	genes := Genes{Metabolism: 5, Aggression: 1, InitialResources: 3, MaxHPGrowth: 5, Offspring: 2, WaterPreference: 10}

	for i := 0; i < numPlayers; i++ {
		x := (i * width) / numPlayers
		y := (i * height) / numPlayers
		ja := JoinPayload{PID: PlayerID(i + 1), Stats: genes, X: x, Y: y}
		if err := ja.Apply(&w); err != nil {
			t.Fatalf("join %d failed: %v", i, err)
		}
	}

	var sumRaw, sumCompressed float64
	var count int
	for i := 0; i < numTicks; i++ {
		w.tick()
		if i >= warmupTicks {
			shared := encodeShared(&w, buildTileSnapshot(&w))
			sumRaw += float64(len(shared))
			sumCompressed += float64(compressedSize(shared))
			count++
		}
	}
	return sumRaw / float64(count), sumCompressed / float64(count), len(w.orgs), len(w.orgsByPoint)
}

// TestDeltaEncodingMeasured reports the real bandwidth saving of the delta
// encoding by encoding actual delta frames against consecutive ticks'
// canonical snapshots — no estimation. It also verifies, every sampled tick,
// that applying the delta to the previous tick's decoded state reproduces the
// current keyframe exactly, so the reported saving is only ever quoted for a
// stream that is actually correct.
func TestDeltaEncodingMeasured(t *testing.T) {
	const width, height = 40, 25
	const numPlayers = 20
	const numTicks = 1500
	const warmupTicks = 500
	const ticksPerMonth = 2 * 60 * 60 * 24 * 30

	w := newBenchWorld(t, numPlayers, width, height)

	var prevSnap, prevDecoded map[Coord]PIDCounts
	var totalEntries, changedEntries, sampleTicks int
	var sumRaw, sumCompressed, sumDelta, sumDeltaCompressed float64

	for i := 0; i < numTicks; i++ {
		w.tick()

		cur := buildTileSnapshot(w)
		keyframe := encodeShared(w, cur)
		changes := diffTileSnapshots(prevSnap, cur)
		delta := encodeSharedDelta(w, w.currentTick-1, changes)

		if i >= warmupTicks && prevDecoded != nil {
			decodedDelta, err := decodeSharedDelta(delta)
			if err != nil {
				t.Fatalf("tick %d: %v", w.currentTick, err)
			}
			decodedKey, err := decodeShared(keyframe)
			if err != nil {
				t.Fatalf("tick %d: %v", w.currentTick, err)
			}
			// The measurement is only meaningful if the stream is correct.
			applied := applyDelta(prevDecoded, decodedDelta.Changes)
			if !reflect.DeepEqual(applied, decodedKey.TileCounts) {
				t.Fatalf("tick %d: delta applied to prior state diverged from keyframe", w.currentTick)
			}

			for _, tile := range cur {
				totalEntries += len(tile)
			}
			for _, tile := range changes {
				changedEntries += len(tile)
			}
			sampleTicks++
			sumRaw += float64(len(keyframe))
			sumCompressed += float64(compressedSize(keyframe))
			sumDelta += float64(len(delta))
			sumDeltaCompressed += float64(compressedSize(delta))

			prevDecoded = decodedKey.TileCounts
		} else if i >= warmupTicks-1 {
			decodedKey, err := decodeShared(keyframe)
			if err != nil {
				t.Fatalf("tick %d: %v", w.currentTick, err)
			}
			prevDecoded = decodedKey.TileCounts
		}

		prevSnap = cur
	}

	n := float64(sampleTicks)
	avgRaw, avgCompressed := sumRaw/n, sumCompressed/n
	avgDelta, avgDeltaCompressed := sumDelta/n, sumDeltaCompressed/n

	fmt.Printf("\n=== Delta encoding, measured (20 players, 40x25 map, steady state) ===\n")
	fmt.Printf("avg (tile,player) entries/tick: %.0f\n", float64(totalEntries)/n)
	fmt.Printf("avg changed entries/tick:       %.0f\n", float64(changedEntries)/n)
	fmt.Printf("entry churn rate:               %.1f%%\n", 100*float64(changedEntries)/float64(totalEntries))
	fmt.Printf("\nkeyframe: raw=%.0fB compressed=%.0fB\n", avgRaw, avgCompressed)
	fmt.Printf("delta:    raw=%.0fB compressed=%.0fB\n", avgDelta, avgDeltaCompressed)
	fmt.Printf("delta vs keyframe: %.0f%% raw, %.0f%% compressed-vs-compressed\n",
		100*avgDelta/avgRaw, 100*avgDeltaCompressed/avgCompressed)

	// Per-player monthly cost, accounting for the periodic keyframe that
	// interrupts the delta stream every periodicKeyframeInterval ticks.
	keyEvery := float64(periodicKeyframeInterval)
	blendedCompressed := (avgCompressed + (keyEvery-1)*avgDeltaCompressed) / keyEvery
	before := avgCompressed * ticksPerMonth
	after := blendedCompressed * ticksPerMonth
	fmt.Printf("\nwith a keyframe every %d ticks, compressed avg/tick: %.0fB\n", periodicKeyframeInterval, blendedCompressed)
	fmt.Printf("GB/mo/player: %.2f -> %.2f (%.1fx less)\n", before/1e9, after/1e9, before/after)
	fmt.Printf("GB/mo/map (x%d): %.2f -> %.2f\n", numPlayers, before*numPlayers/1e9, after*numPlayers/1e9)
}

// TestBandwidthSweep sweeps players-per-map to see how the shared payload
// (raw and compressed) scales with density, so we can reason about whether
// cramming more players onto one map is worse than spreading them across
// more maps.
func TestBandwidthSweep(t *testing.T) {
	const ticksPerMonth = 2 * 60 * 60 * 24 * 30

	playerCounts := []int{5, 10, 20, 40, 80}
	fmt.Printf("\n=== Bandwidth sweep: shared payload vs players/map (40x25, maxed resources) ===\n")
	fmt.Printf("%8s %8s %8s %10s %10s %14s %14s %14s\n",
		"players", "orgs", "tiles", "rawBytes", "compBytes", "GB/mo/plyr", "GB/mo/plyr(c)", "GB/mo/map(c)")
	for _, n := range playerCounts {
		avgRaw, avgComp, orgs, tiles := steadyStateSharedBytes(t, n, 1500, 500)
		perPlayerMonthlyRaw := avgRaw * float64(ticksPerMonth)
		perPlayerMonthlyComp := avgComp * float64(ticksPerMonth)
		mapMonthlyComp := perPlayerMonthlyComp * float64(n)
		fmt.Printf("%8d players %8d orgs %8d tiles %10.0f avgRaw %10.0f avgComp %14.2f gbPlayer %14.2f gbPlayerComp %14.2f gbMapComp\n",
			n, orgs, tiles, avgRaw, avgComp, perPlayerMonthlyRaw/1e9, perPlayerMonthlyComp/1e9, mapMonthlyComp/1e9)
	}
}
