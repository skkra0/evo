package main

import (
	"log"
	"math/rand"
	"net/http"
	_ "net/http/pprof"
	"sync/atomic"

	"github.com/gorilla/websocket"
	"github.com/skkra0/evo/sim"
)

type webSocketHandler struct {
	upgrader     websocket.Upgrader
	nextPlayerID *atomic.Int64
	numWorlds    int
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

	playerID := sim.PlayerID(wsh.nextPlayerID.Add(1))
	sim.HandleClient(c, playerID, rand.Intn(wsh.numWorlds))
}

func main() {
	worlds := 1
	sim.StartGame(worlds, 40, 25)
	webSocketHandler := webSocketHandler{
		upgrader: websocket.Upgrader{
			EnableCompression: true,
		},
		nextPlayerID: &atomic.Int64{},
		numWorlds:    worlds,
	}

	webSocketHandler.upgrader.CheckOrigin = func(r *http.Request) bool {
		return true
		// return r.Header.Get("Origin") == "http://localhost:5173"
	}

	http.Handle("/", webSocketHandler)
	log.Print("starting server")
	log.Fatal(http.ListenAndServe("localhost:8080", nil))
}
