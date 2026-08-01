package main

import (
	"bytes"
	"compress/flate"
	"fmt"
	"testing"
)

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

	w := NewWorld(0, width, height)

	// Max out every tile's nutrition and water.
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			w.resources[y][x] = Resources{Nutrition: MaxResource, Water: MaxResource}
		}
	}

	genes := Genes{
		Metabolism:       5,
		Aggression:       1,
		InitialResources: 3,
		MaxHPGrowth:      5,
		Offspring:        2,
		WaterPreference:  10,
	}
	if err := genes.validateOnJoin(); err != nil {
		t.Fatalf("genome invalid: %v", err)
	}

	// Spread the 20 players out across the map so they start on distinct tiles.
	for i := 0; i < numPlayers; i++ {
		x := (i * width) / numPlayers
		y := (i * height) / numPlayers
		ja := JoinPayload{PID: PlayerID(i + 1), Stats: genes, X: x, Y: y}
		if err := ja.Apply(&w); err != nil {
			t.Fatalf("join %d failed: %v", i, err)
		}
	}

	const totalTiles = width * height
	const warmupTicks = 500 // let population reach steady state before sampling

	var maxShared, minShared int = 0, 1 << 30
	var sumShared, sumCompressed, sampleCount int
	for i := 0; i < numTicks; i++ {
		w.tick()
		shared := encodeShared(&w)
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
			shared := encodeShared(&w)
			sumRaw += float64(len(shared))
			sumCompressed += float64(compressedSize(shared))
			count++
		}
	}
	return sumRaw / float64(count), sumCompressed / float64(count), len(w.orgs), len(w.orgsByPoint)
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
