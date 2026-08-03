package main

import (
	"testing"

	"github.com/gorilla/websocket"
)

// Frame selection is the one place where the delta scheme can silently corrupt
// a client's view: applying a delta to a baseline the client doesn't have
// leaves it permanently wrong. Every path that isn't "exactly one tick ahead"
// must therefore fall back to a keyframe.
func TestSelectSharedFrame(t *testing.T) {
	keyframe, err := websocket.NewPreparedMessage(websocket.BinaryMessage, []byte{msgTypeShared})
	if err != nil {
		t.Fatal(err)
	}
	delta, err := websocket.NewPreparedMessage(websocket.BinaryMessage, []byte{msgTypeSharedDelta})
	if err != nil {
		t.Fatal(err)
	}

	const (
		wantNil = "nil"
		wantKey = "keyframe"
		wantDel = "delta"
	)

	cases := []struct {
		name         string
		tick         uint64
		lastSentTick uint64
		want         string
	}{
		{"new connection gets a keyframe", 1, 0, wantKey},
		{"new connection mid-game gets a keyframe", 500, 0, wantKey},
		{"one tick ahead gets a delta", 5, 4, wantDel},
		{"same tick sends nothing", 5, 5, wantNil},
		{"skipped tick falls back to a keyframe", 7, 5, wantKey},
		{"large gap falls back to a keyframe", 900, 5, wantKey},
		// Can happen if a connection somehow reads a stale view; a delta would
		// be nonsense here, so it must resync.
		{"world behind the connection falls back to a keyframe", 4, 9, wantKey},
		{"periodic interval forces a keyframe", periodicKeyframeInterval, periodicKeyframeInterval - 1, wantKey},
		{"tick just after the interval resumes deltas", periodicKeyframeInterval + 1, periodicKeyframeInterval, wantDel},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wv := &WorldView{tick: tc.tick, sharedKeyframe: keyframe, sharedDeltaView: delta}
			got := selectSharedFrame(wv, tc.lastSentTick)

			var name string
			switch got {
			case nil:
				name = wantNil
			case keyframe:
				name = wantKey
			case delta:
				name = wantDel
			default:
				t.Fatalf("unexpected frame %v", got)
			}
			if name != tc.want {
				t.Fatalf("tick=%d lastSent=%d: got %s, want %s", tc.tick, tc.lastSentTick, name, tc.want)
			}
		})
	}
}

// Walking a connection through a realistic tick sequence: the first frame must
// be a keyframe, and every gap must resync rather than silently applying a
// delta across it.
func TestSelectSharedFrameSequence(t *testing.T) {
	keyframe, _ := websocket.NewPreparedMessage(websocket.BinaryMessage, []byte{msgTypeShared})
	delta, _ := websocket.NewPreparedMessage(websocket.BinaryMessage, []byte{msgTypeSharedDelta})

	// A duplicate tick (2) and a skipped tick (6 missing) in one run.
	ticks := []uint64{1, 2, 2, 3, 4, 5, 7, 8}
	want := []string{"key", "delta", "nil", "delta", "delta", "delta", "key", "delta"}

	var lastSentTick uint64
	for i, tick := range ticks {
		wv := &WorldView{tick: tick, sharedKeyframe: keyframe, sharedDeltaView: delta}
		got := selectSharedFrame(wv, lastSentTick)

		var name string
		switch got {
		case nil:
			name = "nil"
		case keyframe:
			name = "key"
		case delta:
			name = "delta"
		}
		if name != want[i] {
			t.Fatalf("step %d (tick %d, lastSent %d): got %s, want %s", i, tick, lastSentTick, name, want[i])
		}
		if got != nil {
			lastSentTick = tick
		}
	}
}
