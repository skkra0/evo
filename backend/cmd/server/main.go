package main

import (
	"flag"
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

// identify resolves the connection's player from its resume token, falling
// back to a fresh identity in a random world. A token that is missing,
// malformed, tampered with, or names a world that no longer exists is treated
// identically: this is a new player.
func (wsh webSocketHandler) identify(r *http.Request) (pid sim.PlayerID, worldID int, resumed bool) {
	if token := r.URL.Query().Get("token"); token != "" {
		if pid, worldID, ok := sim.ParseToken(token); ok && worldID >= 0 && worldID < wsh.numWorlds {
			return pid, worldID, true
		}
		log.Println("ignoring unusable resume token")
	}
	return sim.PlayerID(wsh.nextPlayerID.Add(1)), rand.Intn(wsh.numWorlds), false
}

func (wsh webSocketHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	pid, worldID, resumed := wsh.identify(r)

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

	sim.HandleClient(c, pid, worldID, resumed)
}

func main() {
	var worlds, width, height int
	var ideal bool
	flag.IntVar(&worlds, "worlds", 1, "number of worlds to simulate")
	flag.IntVar(&width, "width", 40, "world width in tiles")
	flag.IntVar(&height, "height", 25, "world height in tiles")
	flag.BoolVar(&ideal, "ideal", false, "maxed resources on every tile, so populations reach carrying capacity in seconds (development only)")
	flag.Parse()

	sim.StartGame(worlds, width, height, ideal)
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
