package main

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
)

type Action interface {
	Apply(w *World) error
}

type Message struct {
	Action  ActionType      `json:"action"`
	Payload json.RawMessage `json:"payload"`
}

func HandleClient(c *websocket.Conn, p PlayerID, worldID int) {
	log.Printf("handling client %d", p)

	defer c.Close()

	if worldID < 0 || worldID >= len(game.worlds) {
		log.Printf("world %d not found", worldID)
		return
	}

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
	}{
		Resources: game.worlds[worldID].resources,
		PlayerID:  p,
	}
	if err := c.WriteJSON(initMsg); err != nil {
		log.Printf("error %s sending world data to client", err)
		return
	}

	go player.readLoop()
	go player.update()

	select {
	case err := <-player.readErr:
		log.Printf("error %s reading message from client", err)
	case err := <-player.writeErr:
		log.Printf("error %s writing message to client", err)
	}
}
