package sim

import (
	"bytes"
	"compress/flate"
	"fmt"
)

func (w *World) Tick() { w.tick() }

func (w *World) PopulationCount() int { return len(w.orgs) }

// 2Hz for 30 days
const TicksPerMonth = 2 * 60 * 60 * 24 * 30

// Output from one tick
type FrameSample struct {
	Tick                            uint64
	KeyframeRaw, KeyframeCompressed int
	DeltaRaw, DeltaCompressed       int
	Entries, ChangedEntries         int
}

// Raw and compressed bytes sent this tick to an up-to-date connection
func (s FrameSample) WireBytes() (raw, compressed int) {
	if s.Tick%PeriodicKeyframeInterval == 0 {
		return s.KeyframeRaw, s.KeyframeCompressed
	}
	return s.DeltaRaw, s.DeltaCompressed
}

// Builds a FrameSample by diffing world state with a prev snapshot
func (w *World) BuildFrame(prevSnap map[Coord]PIDCounts) (FrameSample, map[Coord]PIDCounts) {
	cur := buildTileSnapshot(w)
	changes := diffTileSnapshots(prevSnap, cur)

	keyframe := encodeShared(w, cur)
	delta := encodeSharedDelta(w, w.currentTick-1, changes)

	entries, changedEntries := 0, 0
	for _, tile := range cur {
		entries += len(tile)
	}
	for _, tile := range changes {
		changedEntries += len(tile)
	}

	s := FrameSample{
		Tick:               w.currentTick,
		KeyframeRaw:        len(keyframe),
		KeyframeCompressed: CompressedSize(keyframe),
		DeltaRaw:           len(delta),
		DeltaCompressed:    CompressedSize(delta),
		Entries:            entries,
		ChangedEntries:     changedEntries,
	}
	return s, cur
}

// FollowedOrgWireSize is the per-tick wire cost of the private (owned)
// organism message a client receives while following one of its own
// organisms. encodePrivate writes only fixed-width fields, so the raw size
// is the same 36 bytes for every organism regardless of its state; the
// compressed size is measured once from a representative sample rather than
// looked up per tick, since deflate's output size only wobbles by a byte or
// two across different (mostly-noisy float) field values.
func FollowedOrgWireSize() (raw, compressed int) {
	sample := Org{
		ID:        1,
		PlayerID:  1,
		X:         20,
		Y:         12,
		HP:        5,
		Nutrition: 5,
		Water:     5,
		Growth:    0.5,
		Fertility: 0.5,
		Age:       50,
		Genes: Genes{
			Aggression: 5, InitialResources: 5, Metabolism: 5,
			MaxHPGrowth: 5, Offspring: 5, WaterPreference: 5,
		},
	}
	buf := make([]byte, 0, playerHeaderSize+orgPrivateSize)
	buf = append(buf, msgTypeOrgPrivate, wireVersion, 0, 0, 0, 0)
	buf = append(buf, sample.encodePrivate()...)
	return len(buf), CompressedSize(buf)
}

// CompressedSize replicates gorilla/websocket's permessage-deflate framing
// exactly: server.go never calls SetCompressionLevel, so the wire uses the
// library default (level 1, no context takeover). Each message is compressed
// independently with a fresh writer, flushed (sync flush, not Close, since
// gorilla pools+reuses the flate.Writer across messages), and the trailing
// 0x00 0x00 0xff 0xff sync marker is stripped per RFC 7692 before going on
// the wire.
func CompressedSize(data []byte) int {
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
