package main

import (
	"log"
	"math/rand"
	"net/http"
	_ "net/http/pprof"
	"sync/atomic"

	"github.com/gorilla/websocket"
)

type PlayerView struct {
	Type      string `json:"type"`
	OwnedOrgs []Org  `json:"ownedOrgs"`
}

type Player struct {
	PlayerID PlayerID
	worldID  int
	conn     *websocket.Conn
	readErr  chan error
	writeErr chan error
	replies  chan any // replies are request/response messages (e.g. predict). The update loop is the sole writer.
}

type GameState struct {
	worlds []World
}

func NewGameState(worlds int, worldWidth int, worldHeight int) GameState {
	gs := GameState{}
	gs.worlds = make([]World, worlds)
	for i := range worlds {
		gs.worlds[i] = NewWorld(i, worldWidth, worldHeight)
	}
	return gs
}

func (gs *GameState) Run() {
	for i := range gs.worlds {
		go gs.worlds[i].Run()
	}
}

var game GameState

type webSocketHandler struct {
	upgrader     websocket.Upgrader
	nextPlayerID *atomic.Int64
}

func (wsh webSocketHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c, err := wsh.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("error %s when upgrading to ws", err)
		return
	}
	c.EnableWriteCompression(true)
	log.Println("upgraded connection")
	defer func() {
		log.Println("closing connection")
		c.Close()
	}()

	playerID := PlayerID(wsh.nextPlayerID.Add(1))
	HandleClient(c, playerID, rand.Intn(len(game.worlds)))
}

func main() {
	game = NewGameState(1, 40, 25)
	game.Run()
	webSocketHandler := webSocketHandler{
		upgrader: websocket.Upgrader{
			EnableCompression: true,
		},
		nextPlayerID: &atomic.Int64{},
	}

	webSocketHandler.upgrader.CheckOrigin = func(r *http.Request) bool {
		return true
		// return r.Header.Get("Origin") == "http://localhost:5173"
	}

	http.Handle("/", webSocketHandler)
	log.Print("starting server")
	log.Fatal(http.ListenAndServe("localhost:8080", nil))
}
