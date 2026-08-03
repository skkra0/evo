package main

import (
	"encoding/json"
	"errors"
	"log"
	"time"

	"github.com/gorilla/websocket"
)

// periodicKeyframeInterval forces a full frame every N ticks (30s at 2 Hz).
// Gap detection in Player.update already resyncs any connection it can see
// falling behind, so this is defense in depth: it bounds how long a bug in the
// diff/apply path could keep a client's view wrong before it self-corrects.
const periodicKeyframeInterval = 60

type FollowPayload struct {
	Coord    *Coord   `json:"coord"`
	PlayerID PlayerID `json:"playerID"`
}

type FollowResult struct {
	Type  string `json:"type"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// resolveFollowTarget picks some organism belonging to pid at coord in wv.
// Go's random map iteration order is what makes "some organism" random.
func resolveFollowTarget(wv *WorldView, coord Coord, pid PlayerID) (OrgID, bool) {
	for id := range wv.orgsByPlayer[pid] {
		o := wv.orgs[id]
		if o.X == coord.X && o.Y == coord.Y {
			return id, true
		}
	}
	return 0, false
}

// send queues a JSON message for the update loop (the sole conn writer),
// evicting the oldest queued message if the buffer is full. readLoop is the
// only producer, so this never blocks and never leaks if the writer dies.
func (p *Player) send(msg any) {
	for {
		select {
		case p.outbound <- msg:
			return
		default:
			select {
			case <-p.outbound:
			default:
			}
		}
	}
}

// selectSharedFrame picks the frame to send a connection whose last successful
// send was lastSentTick (0 = nothing sent yet), or nil if there's nothing new.
//
// The world's ticker and each connection's ticker run independently, so this
// can legitimately see the same tick twice or skip one outright under
// scheduler contention. That was harmless when every frame was a full
// snapshot; with deltas it is not, so anything other than "exactly one tick
// ahead" falls back to a keyframe rather than applying a delta to a baseline
// the client doesn't actually have.
func selectSharedFrame(wv *WorldView, lastSentTick uint64) *websocket.PreparedMessage {
	switch {
	case wv.tick == lastSentTick:
		// Already sent this tick; the world hasn't advanced yet.
		return nil
	case lastSentTick == 0, wv.tick != lastSentTick+1:
		// New connection, or a gap wider than the single tick of lookback the
		// world keeps. Only a full frame can resync.
		return wv.sharedKeyframe
	case wv.tick%periodicKeyframeInterval == 0:
		// Safety net: bounds how long any undetected divergence can persist.
		// Same precomputed frame for everyone, so it costs nothing extra.
		return wv.sharedKeyframe
	default:
		return wv.sharedDeltaView
	}
}

func (p *Player) update() {
	handleWriteErr := func(err error) {
		game.worlds[p.worldID].killPlayer <- p.PlayerID
		p.writeErr <- err
	}
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			wv := game.worlds[p.worldID].latestView.Load()
			if wv == nil {
				continue
			}
			if payload := selectSharedFrame(wv, p.lastSentTick); payload != nil {
				p.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if err := p.conn.WritePreparedMessage(payload); err != nil {
					handleWriteErr(err)
					return
				}
				p.lastSentTick = wv.tick
			}
			if following := p.following.Load(); following != nil {
				_, ok := wv.orgs[*following]
				if !ok {
					// CompareAndSwap, not Store: a concurrent handleMessage may have
					// already pointed p.following at a newer (live) org, in which case
					// this stale death-cleanup must not clobber it.
					if p.following.CompareAndSwap(following, nil) {
						p.send(FollowResult{Type: "follow", OK: false, Error: "death"})
					}
					continue
				}

				if err := p.conn.WriteMessage(websocket.BinaryMessage, encodeOrg(wv, p.PlayerID, *following)); err != nil {
					handleWriteErr(err)
					return
				}
			}
		case out := <-p.outbound:
			p.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
			if err := p.conn.WriteJSON(out); err != nil {
				handleWriteErr(err)
				return
			}
		}
	}
}

func (p *Player) handleMessage(data []byte) error {
	var msg Message
	if err := json.Unmarshal(data, &msg); err != nil {
		return err
	}

	switch msg.Action {
	case Join:
		var ja JoinPayload
		if err := json.Unmarshal(msg.Payload, &ja); err != nil {
			return err
		}
		ja.PID = p.PlayerID
		log.Printf("join action: %+v", ja)
		game.worlds[p.worldID].actions <- ja
		return nil
	case Predict:
		var payload PredictPayload
		if err := json.Unmarshal(msg.Payload, &payload); err != nil {
			return err
		}
		result := RunPredict(game.worlds[p.worldID].resources, payload)
		p.send(result)
		return nil
	case Follow:
		var fa FollowPayload
		if err := json.Unmarshal(msg.Payload, &fa); err != nil {
			return err
		}
		// Unfollow, or follow some org of fa.PlayerID at fa.Coord in the latest snapshot.
		if fa.Coord == nil {
			p.following.Store(nil)
			p.send(FollowResult{Type: "follow", OK: true})
			return nil
		}
		wv := game.worlds[p.worldID].latestView.Load()
		if wv != nil {
			if id, ok := resolveFollowTarget(wv, *fa.Coord, fa.PlayerID); ok {
				p.following.Store(&id)
				p.send(FollowResult{Type: "follow", OK: true})
				return nil
			}
		}
		p.send(FollowResult{Type: "follow", OK: false, Error: "no matching organism"})
		return nil
	default:
		return errors.New("invalid action")
	}
}

func (p *Player) readLoop() error {
	for {
		_, message, err := p.conn.ReadMessage()
		log.Printf("read message: %s", message)
		if err != nil {
			return err
		}
		if err := p.handleMessage([]byte(message)); err != nil {
			return err
		}
	}
}
