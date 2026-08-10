package sim

import (
	"sync/atomic"

	"github.com/gorilla/websocket"
)

type Player struct {
	PlayerID  PlayerID
	worldID   int
	conn      *websocket.Conn
	readErr   chan error
	writeErr  chan error
	outbound  chan any // JSON messages (predict/follow replies) for the update loop, the sole conn writer.
	following atomic.Pointer[OrgID]
	// lastSentTick is the last world tick successfully written to this conn,
	// used to choose between a delta and a full keyframe. Zero means nothing
	// has been sent yet, so a fresh (or reconnected) Player always starts with
	// a keyframe. Only update() touches it, hence no atomic.
	lastSentTick uint64
}

type GameState struct {
	worlds []World
}

// NewGameState builds the worlds the server will run. ideal swaps generated
// terrain for maxed-out resources everywhere (NewIdealWorld), which drives a
// population to carrying capacity in seconds — useful when exercising
// population-dependent behaviour by hand, not for real play.
func NewGameState(worlds int, worldWidth int, worldHeight int, ideal bool) GameState {
	gs := GameState{}
	gs.worlds = make([]World, worlds)
	for i := range worlds {
		if ideal {
			gs.worlds[i] = NewIdealWorld(i, worldWidth, worldHeight)
		} else {
			gs.worlds[i] = NewWorld(i, worldWidth, worldHeight)
		}
	}
	return gs
}

func (gs *GameState) Run() {
	for i := range gs.worlds {
		go gs.worlds[i].Run()
	}
}

var game GameState

func StartGame(worlds, worldWidth, worldHeight int, ideal bool) {
	game = NewGameState(worlds, worldWidth, worldHeight, ideal)
	game.Run()
}
