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
//
// No context takeover is also why deltas can't be dismissed as "deflate would
// have squeezed the repetition out anyway": every frame is compressed from a
// cold dictionary, so an unchanged tile costs bytes again every single tick.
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

// streamStats is what one measurement run observed over its steady-state
// window. Every "avg" field is per tick, per connection.
type streamStats struct {
	ticks int

	avgKeyframeRaw  float64
	avgKeyframeComp float64
	avgDeltaRaw     float64
	avgDeltaComp    float64

	// avgWireRaw/avgWireComp are what a synced connection actually receives:
	// the frame selectSharedFrame picks each tick, which is a delta except on
	// the periodic keyframe boundary.
	avgWireRaw  float64
	avgWireComp float64

	// avgFollowComp is the per-tick cost of the followed-organism message,
	// which rides alongside the shared frame only while a client is following.
	avgFollowComp float64

	avgEntries        float64
	avgChangedEntries float64

	finalOrgs  int
	finalTiles int
}

// measureStream drives a fresh maxed-resource world to steady state and
// measures real encoder output — no estimating occupancy, churn, or
// compression ratio. Both frames are built the way getWorldView builds them,
// and the frame a synced connection would actually receive is chosen by the
// real selectSharedFrame policy.
//
// Every sampled tick it also checks that applying the delta to the previous
// tick's decoded state reproduces that tick's keyframe exactly, so these
// numbers are only ever reported for a stream that is genuinely correct.
func measureStream(t *testing.T, numPlayers, width, height, numTicks, warmupTicks int) streamStats {
	t.Helper()

	w := newBenchWorld(t, numPlayers, width, height)

	var prevSnap, prevDecoded map[Coord]PIDCounts
	var s streamStats
	var sumKeyRaw, sumKeyComp, sumDeltaRaw, sumDeltaComp float64
	var sumWireRaw, sumWireComp, sumFollowComp float64
	var totalEntries, changedEntries int

	for i := 0; i < numTicks; i++ {
		w.tick()

		// One canonical snapshot feeds both encoders, mirroring getWorldView.
		cur := buildTileSnapshot(w)
		keyframe := encodeShared(w, cur)
		changes := diffTileSnapshots(prevSnap, cur)
		delta := encodeSharedDelta(w, w.currentTick-1, changes)

		decodedKey, err := decodeShared(keyframe)
		if err != nil {
			t.Fatalf("tick %d: decode keyframe: %v", w.currentTick, err)
		}

		if i >= warmupTicks && prevDecoded != nil {
			decodedDelta, err := decodeSharedDelta(delta)
			if err != nil {
				t.Fatalf("tick %d: decode delta: %v", w.currentTick, err)
			}
			if applied := applyDelta(prevDecoded, decodedDelta.Changes); !reflect.DeepEqual(applied, decodedKey.TileCounts) {
				t.Fatalf("tick %d: delta applied to prior state diverged from keyframe", w.currentTick)
			}

			for _, tile := range cur {
				totalEntries += len(tile)
			}
			for _, tile := range changes {
				changedEntries += len(tile)
			}

			keyRaw, keyComp := float64(len(keyframe)), float64(compressedSize(keyframe))
			deltaRaw, deltaComp := float64(len(delta)), float64(compressedSize(delta))
			sumKeyRaw += keyRaw
			sumKeyComp += keyComp
			sumDeltaRaw += deltaRaw
			sumDeltaComp += deltaComp

			// What a connection exactly one tick behind gets this tick.
			if w.currentTick%periodicKeyframeInterval == 0 {
				sumWireRaw += keyRaw
				sumWireComp += keyComp
			} else {
				sumWireRaw += deltaRaw
				sumWireComp += deltaComp
			}

			sumFollowComp += float64(followMsgCompressedSize(w))
			s.ticks++
		}

		prevDecoded = decodedKey.TileCounts
		prevSnap = cur
	}

	n := float64(s.ticks)
	s.avgKeyframeRaw, s.avgKeyframeComp = sumKeyRaw/n, sumKeyComp/n
	s.avgDeltaRaw, s.avgDeltaComp = sumDeltaRaw/n, sumDeltaComp/n
	s.avgWireRaw, s.avgWireComp = sumWireRaw/n, sumWireComp/n
	s.avgFollowComp = sumFollowComp / n
	s.avgEntries = float64(totalEntries) / n
	s.avgChangedEntries = float64(changedEntries) / n
	s.finalOrgs, s.finalTiles = len(w.orgs), len(w.orgsByPoint)
	return s
}

// followMsgCompressedSize is the compressed size of the per-tick organism
// message a client receives while following one of its own organisms — the
// private (larger) variant, since that's what a player following their own
// organism gets. Returns 0 if player 1 has no organisms this tick.
func followMsgCompressedSize(w *World) int {
	wv := w.latestView.Load()
	if wv == nil {
		return 0
	}
	for id := range wv.orgsByPlayer[PlayerID(1)] {
		return compressedSize(encodeOrg(wv, PlayerID(1), id))
	}
	return 0
}

const ticksPerMonth = 2 * 60 * 60 * 24 * 30 // 2 ticks/sec, 30-day month

func gbPerMonth(bytesPerTick float64) float64 {
	return bytesPerTick * ticksPerMonth / 1e9
}

// TestBandwidthEstimate is a throwaway measurement harness, not a correctness
// test: it drives a 40x25 world to steady state with 20 players sharing one
// genome and reports what a connected client costs now that the shared frame
// is delta-encoded — keyframe vs delta size, the blended cost of the real
// frame-selection policy (a delta each tick, a keyframe every
// periodicKeyframeInterval ticks), and the monthly egress that implies.
func TestBandwidthEstimate(t *testing.T) {
	const width, height = 40, 25
	const numPlayers = 20
	const numTicks = 1500
	const warmupTicks = 500 // let population reach steady state before sampling

	s := measureStream(t, numPlayers, width, height, numTicks, warmupTicks)

	fmt.Printf("\n=== Bandwidth estimate, delta-encoded (20 players, 40x25 map, steady state) ===\n")
	fmt.Printf("organisms alive (final):   %d\n", s.finalOrgs)
	fmt.Printf("occupied tiles (final):    %d / %d\n", s.finalTiles, width*height)
	fmt.Printf("steady-state window:       ticks %d-%d (%d samples)\n", warmupTicks, numTicks, s.ticks)

	fmt.Printf("\n-- tile churn --\n")
	fmt.Printf("(tile,player) entries/tick: %.0f\n", s.avgEntries)
	fmt.Printf("changed entries/tick:       %.0f\n", s.avgChangedEntries)
	fmt.Printf("entry churn rate:           %.1f%%\n", 100*s.avgChangedEntries/s.avgEntries)

	fmt.Printf("\n-- frame sizes (avg bytes) --\n")
	fmt.Printf("keyframe: raw=%.0f compressed=%.0f (%.0f%% of raw)\n",
		s.avgKeyframeRaw, s.avgKeyframeComp, 100*s.avgKeyframeComp/s.avgKeyframeRaw)
	fmt.Printf("delta:    raw=%.0f compressed=%.0f (%.0f%% of raw)\n",
		s.avgDeltaRaw, s.avgDeltaComp, 100*s.avgDeltaComp/s.avgDeltaRaw)
	fmt.Printf("delta vs keyframe: %.0f%% raw, %.0f%% compressed-vs-compressed\n",
		100*s.avgDeltaRaw/s.avgKeyframeRaw, 100*s.avgDeltaComp/s.avgKeyframeComp)

	fmt.Printf("\n-- what a synced connection actually receives --\n")
	fmt.Printf("frame policy: delta each tick, keyframe every %d ticks\n", periodicKeyframeInterval)
	fmt.Printf("blended: raw=%.0fB compressed=%.0fB per tick\n", s.avgWireRaw, s.avgWireComp)

	fmt.Printf("\n-- monthly egress (2 Hz, 30-day month) --\n")
	before := gbPerMonth(s.avgKeyframeComp)
	after := gbPerMonth(s.avgWireComp)
	fmt.Printf("%-24s %10s %9s\n", "", "GB/player", "GB/map")
	fmt.Printf("%-24s %10.2f %9.2f\n", "keyframe every tick", before, before*numPlayers)
	fmt.Printf("%-24s %10.2f %9.2f\n", "delta stream (current)", after, after*numPlayers)
	fmt.Printf("saving: %.1fx less (%.0f%% reduction)\n", before/after, 100*(1-after/before))

	follow := gbPerMonth(s.avgFollowComp)
	fmt.Printf("\nfollowed-organism stream (only while following): %.0fB/tick compressed, +%.2f GB/mo/player\n",
		s.avgFollowComp, follow)
	fmt.Printf("worst case (every player following, always): %.2f GB/mo/player, %.2f GB/mo/map\n",
		after+follow, (after+follow)*numPlayers)
}

// TestBandwidthSweep sweeps players-per-map to see how the delta-encoded
// stream scales with density, so we can reason about whether cramming more
// players onto one map is worse than spreading them across more maps. The
// keyframe column is the pre-delta baseline, kept for comparison.
func TestBandwidthSweep(t *testing.T) {
	playerCounts := []int{5, 10, 20, 40, 80}

	fmt.Printf("\n=== Bandwidth sweep: delta-encoded stream vs players/map (40x25, maxed resources) ===\n")
	fmt.Printf("%7s %7s %7s %9s %9s %7s %11s %11s %10s\n",
		"players", "orgs", "tiles", "keyComp", "wireComp", "churn", "GB/mo/plyr", "GB/mo/map", "vs keyfrm")
	for _, n := range playerCounts {
		s := measureStream(t, n, 40, 25, 1500, 500)
		perPlayer := gbPerMonth(s.avgWireComp)
		baseline := gbPerMonth(s.avgKeyframeComp)
		fmt.Printf("%7d %7d %7d %9.0f %9.0f %6.1f%% %11.2f %11.2f %9.1fx\n",
			n, s.finalOrgs, s.finalTiles, s.avgKeyframeComp, s.avgWireComp,
			100*s.avgChangedEntries/s.avgEntries, perPlayer, perPlayer*float64(n), baseline/perPlayer)
	}
}
