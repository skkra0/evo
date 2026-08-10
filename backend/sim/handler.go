package sim

import (
	"encoding/json"
	"log"

	"github.com/gorilla/websocket"
)

type ActionType int

const (
	Join ActionType = iota
	Predict
	Follow
	Abandon
)

// maxMessageSize bounds a single inbound client message. The largest legitimate
// one is a predict request, which is a handful of numbers.
const maxMessageSize = 4096

type Action interface {
	Apply(w *World) error
}

type Message struct {
	Action  ActionType      `json:"action"`
	Payload json.RawMessage `json:"payload"`
}

// HandleClient serves one connection for its lifetime. resumed reports whether
// p came from a valid resume token, i.e. whether this player may still own
// organisms from an earlier connection.
func HandleClient(c *websocket.Conn, p PlayerID, worldID int, resumed bool) {
	log.Printf("handling client %d (resumed=%v)", p, resumed)

	defer c.Close()

	if worldID < 0 || worldID >= len(game.worlds) {
		log.Printf("world %d not found", worldID)
		return
	}
	world := &game.worlds[worldID]

	c.SetReadLimit(maxMessageSize)

	player := &Player{
		PlayerID: p,
		worldID:  worldID,
		conn:     c,
		readErr:  make(chan error, 1),
		writeErr: make(chan error, 1),
		outbound: make(chan any, 8),
	}

	initMsg := struct {
		Resources [][]Resources `json:"resources"`
		PlayerID  PlayerID      `json:"playerID"`
		Token     string        `json:"token"`
		Resumed   bool          `json:"resumed"`
	}{
		Resources: world.resources,
		PlayerID:  p,
		Token:     MintToken(p, worldID),
		Resumed:   resumed,
	}
	if err := c.WriteJSON(initMsg); err != nil {
		log.Printf("error %s sending world data to client", err)
		return
	}

	// Mark present only once the client is actually established, and always
	// mark absent on the way out — the grace period starts here, not at the
	// moment the socket errored.
	world.SetPresence(p, true)
	defer world.SetPresence(p, false)

	go func() { player.readErr <- player.readLoop() }()
	go player.update()

	select {
	case err := <-player.readErr:
		log.Printf("error %s reading message from client", err)
	case err := <-player.writeErr:
		log.Printf("error %s writing message to client", err)
	}
}
