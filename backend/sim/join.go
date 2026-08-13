package sim

import (
	"errors"
)

type JoinPayload struct {
	PID   PlayerID
	Stats Genes `json:"stats"`
	X     int   `json:"x"`
	Y     int   `json:"y"`
}

func (ja JoinPayload) Apply(w *World) error {
	if ja.X < 0 || ja.X >= w.width || ja.Y < 0 || ja.Y >= w.height {
		return errors.New("invalid coordinates")
	}

	if err := ja.Stats.ValidateOnJoin(); err != nil {
		return err
	}

	id := w.nextOrgID
	w.nextOrgID++

	o := Org{
		ID:        id,
		PlayerID:  ja.PID,
		Genes:     ja.Stats,
		HP:        ja.Stats.currentMaxHP(0),
		Nutrition: 3,
		Water:     3,
		X:         ja.X,
		Y:         ja.Y,
	}
	// fmt.Printf("Adding organism %+v\n", o)

	w.placeOrg(o)

	if w.orgsByPlayer[ja.PID] == nil {
		w.orgsByPlayer[ja.PID] = make(OrgIDSet)
	}
	w.orgsByPlayer[ja.PID][id] = true

	w.stats.AllTimeStats.OrgCount++
	return nil
}

// AbandonPayload ends a player's lineage on request, so they can start over
// with a different genome without waiting for the old one to die out.
//
// The payload carries no fields the client controls: PID is filled in from the
// connection, so nobody can end somebody else's lineage. Killed organisms are
// not counted as deaths — they didn't die of anything, and folding them into
// the lifespan averages would skew them.
type AbandonPayload struct {
	PID PlayerID
}

func (aa AbandonPayload) Apply(w *World) error {
	w.killOrgsByPlayer(aa.PID)
	return nil
}
