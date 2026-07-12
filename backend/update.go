package main

import (
	"encoding/json"
	"errors"
	"log"
	"time"
)

func (w WorldView) GetPlayerView(p PlayerID) PlayerView {
	ownedOrgs := make([]Org, 0, len(w.orgsByPlayer[p]))
	for id := range w.orgsByPlayer[p] {
		ownedOrgs = append(ownedOrgs, w.orgs[id])
	}

	return PlayerView{
		Type:      "player",
		OwnedOrgs: ownedOrgs,
	}
}

func (p Player) update() {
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
			p.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			err := p.conn.WritePreparedMessage(wv.sharedView)
			if err != nil {
				handleWriteErr(err)
				return
			}
			err = p.conn.WriteJSON(wv.GetPlayerView(p.PlayerID))
			if err != nil {
				handleWriteErr(err)
				return
			}
		case reply := <-p.replies:
			p.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := p.conn.WriteJSON(reply); err != nil {
				handleWriteErr(err)
				return
			}
		}
	}
}

func (p Player) handleMessage(data []byte) error {
	var msg Message
	if err := json.Unmarshal(data, &msg); err != nil {
		return err
	}

	switch msg.Action {
	case Join:
		var ja JoinAction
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
		result := RunPredict(game.worlds[p.worldID].Resources, payload)
		select {
		case p.replies <- result:
		default:
			log.Printf("predict reply dropped for player %d (queue full)", p.PlayerID)
		}
		return nil
	default:
		return errors.New("invalid action")
	}
}

func (p Player) readLoop() error {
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
