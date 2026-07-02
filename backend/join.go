package main

import (
	"errors"
	"fmt"
)

type JoinAction struct {
	PID   PlayerID
	Stats Genes `json:"stats"`
	X     int   `json:"x"`
	Y     int   `json:"y"`
}

func (ja JoinAction) Apply(w *World) error {
	// if err := ja.Stats.Validate(); err != nil {
	// 	// TODO: handle
	// 	return err
	// }
	fmt.Printf("join action: %+v\n", ja)
	if ja.X < 0 || ja.X >= len(w.Resources[0]) || ja.Y < 0 || ja.Y >= len(w.Resources) {
		return errors.New("invalid coordinates")
	}

	id := w.nextOrgID
	w.nextOrgID++

	o := Org{
		ID:        id,
		PlayerID:  ja.PID,
		Genes:     ja.Stats,
		HP:        ja.Stats.currentMaxHP(0),
		Nutrition: 5,
		Water:     5,
		X:         ja.X,
		Y:         ja.Y,
	}
	fmt.Printf("Adding organism %+v\n", o)

	w.orgs[id] = o
	coord := Coord{X: ja.X, Y: ja.Y}
	if w.orgsByPoint[coord] == nil {
		w.orgsByPoint[coord] = make(OrgIDSet)
	}
	w.orgsByPoint[coord][id] = true

	if w.orgsByPlayer[ja.PID] == nil {
		w.orgsByPlayer[ja.PID] = make(OrgIDSet)
	}
	w.orgsByPlayer[ja.PID][id] = true

	w.stats.AllTimeStats.OrgCount++
	return nil
}
