package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

type PlayerID int

type Coord struct {
	X, Y int
}

type World struct {
	ID           int
	currentTick  uint64
	nextOrgID    OrgID
	Resources    [][]Resources `json:"resources"`
	orgs         map[OrgID]Org
	orgsByPoint  map[Coord]OrgIDSet
	orgsByPlayer map[PlayerID]OrgIDSet
	actions      chan Action
	latestView   atomic.Pointer[WorldView]
	killPlayer   chan PlayerID
	stats        Stats
}

type Stats struct {
	Tick         uint64       `json:"tick"`
	AllTimeStats AllTimeStats `json:"allTimeStats"`
	TickStats    TickStats    `json:"TickStats"`
}

type AllTimeStats struct {
	OrgCount     int     `json:"orgCount"`
	DeathCount   int     `json:"deathCount"`
	AvgLifespan  float64 `json:"avgLifespan"`
	AvgOffspring float64 `json:"avgOffspring"`
}

type TickStats struct {
	OrgCount     int        `json:"orgCount"`
	AvgAge       float64    `json:"avgAge"`
	AvgOffspring float64    `json:"avgOffspring"`
	AvgGenes     FloatGenes `json:"avgGenes"`
}

func NewWorld(ID int, worldWidth int, worldHeight int) World {
	return World{
		ID:           ID,
		nextOrgID:    0,
		Resources:    generateResources(worldWidth, worldHeight),
		orgs:         map[OrgID]Org{},
		orgsByPoint:  map[Coord]OrgIDSet{},
		orgsByPlayer: map[PlayerID]OrgIDSet{},
		actions:      make(chan Action),
		latestView:   atomic.Pointer[WorldView]{},
		killPlayer:   make(chan PlayerID),
	}
}

type SharedView struct {
	Type  string    `json:"type"`
	Tick  uint64    `json:"tick"`
	Orgs  []OrgView `json:"orgs"`
	Stats Stats     `json:"stats"`
}

func NewSharedView(w *World) SharedView {
	sv := SharedView{
		Type:  "shared",
		Tick:  w.currentTick,
		Stats: w.stats,
		Orgs:  make([]OrgView, 0, len(w.orgs)),
	}

	for _, o := range w.orgs {
		sv.Orgs = append(sv.Orgs, o.view())
	}
	return sv
}

type WorldView struct {
	orgs         map[OrgID]Org
	orgsByPlayer map[PlayerID]OrgIDSet
	sharedView   *websocket.PreparedMessage
}

func (w *World) getResourceShares() map[OrgID]Resources {
	shares := make(map[OrgID]Resources)
	for coord, idSet := range w.orgsByPoint {
		if len(idSet) == 0 {
			continue
		}
		if len(idSet) == 1 {
			for id := range idSet {
				shares[id] = w.Resources[coord.Y][coord.X]
			}
			continue
		}

		totalWeight := 0.0
		weightMap := make(map[OrgID]float64, len(idSet))
		for id := range idSet {
			weight := w.orgs[id].getCompetitionWeight()
			totalWeight += weight
			weightMap[id] = weight
		}
		for id := range idSet {
			shares[id] = Resources{
				Nutrition: w.Resources[coord.Y][coord.X].Nutrition * weightMap[id] / totalWeight,
				Water:     w.Resources[coord.Y][coord.X].Water * weightMap[id] / totalWeight,
			}
		}
	}
	return shares
}

func (w *World) Run() {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			w.tick()
		case action := <-w.actions:
			if err := action.Apply(w); err != nil {
				fmt.Printf("failed to apply action: %v\n", err)
			}
		case p := <-w.killPlayer:
			w.killOrgsByPlayer(p)
		}
	}
}

func (w *World) tick() {
	w.currentTick++
	w.stats.Tick = w.currentTick
	w.stats.TickStats = TickStats{}
	TickStats := &w.stats.TickStats

	allTimeStats := &w.stats.AllTimeStats
	avgGenes := &w.stats.TickStats.AvgGenes

	newOrgs := make([]Org, 0)
	resourceShares := w.getResourceShares()
	for id, o := range w.orgs {
		input := TickInput{
			Share: resourceShares[id],
			Tile:  w.Resources[o.Y][o.X],
		}
		var tr TickResult = o.tick(input)

		if len(tr.offspring) > 0 {
			newOrgs = append(newOrgs, tr.offspring...)
			TickStats.AvgOffspring += float64(len(tr.offspring))
		}
		if !tr.alive {
			delete(w.orgsByPoint[Coord{X: o.X, Y: o.Y}], id)
			delete(w.orgsByPlayer[o.PlayerID], id)
			delete(w.orgs, id)

			allTimeStats.AvgOffspring = (allTimeStats.AvgOffspring*float64(allTimeStats.DeathCount) + float64(o.OrgStats.Offspring)) / float64(allTimeStats.DeathCount+1)
			allTimeStats.AvgLifespan = (allTimeStats.AvgLifespan*float64(allTimeStats.DeathCount) + float64(o.Age)) / float64(allTimeStats.DeathCount+1)
			allTimeStats.DeathCount++
			continue
		} else {
			w.orgs[id] = o
			TickStats.OrgCount++
			TickStats.AvgAge += float64(o.Age)
			avgGenes.Aggression += float64(o.Genes.Aggression)
			avgGenes.Metabolism += float64(o.Genes.Metabolism)
			avgGenes.MaxHPGrowth += float64(o.Genes.MaxHPGrowth)
			avgGenes.Offspring += float64(o.Genes.Offspring)
			avgGenes.InitialResources += float64(o.Genes.InitialResources)
			avgGenes.WaterPreference += float64(o.Genes.WaterPreference)
		}
	}
	for _, o := range newOrgs {
		w.distributeOrg(o)
	}

	if TickStats.OrgCount > 0 {
		TickStats.AvgAge /= float64(TickStats.OrgCount)
		TickStats.AvgOffspring /= float64(TickStats.OrgCount)
		avgGenes.Aggression /= float64(TickStats.OrgCount)
		avgGenes.Metabolism /= float64(TickStats.OrgCount)
		avgGenes.MaxHPGrowth /= float64(TickStats.OrgCount)
		avgGenes.Offspring /= float64(TickStats.OrgCount)
		avgGenes.InitialResources /= float64(TickStats.OrgCount)
		avgGenes.WaterPreference /= float64(TickStats.OrgCount)
	}

	wv := w.getWorldView()
	w.latestView.Store(&wv)

	// log to a file instead?
	// fmt.Printf("All time organisms: %d\n", w.stats.AllTimeStats.OrgCount)
	// fmt.Printf("All time deaths: %d\n", w.stats.AllTimeStats.DeathCount)
	// fmt.Printf("All time average lifespan: %f\n", w.stats.AllTimeStats.AvgLifespan)
	// fmt.Printf("All time average offspring: %f\n", w.stats.AllTimeStats.AvgOffspring)
	// fmt.Printf("Tick: %d\n", w.currentTick)
	// fmt.Printf("Org count: %d\n", w.stats.TickStats.OrgCount)
	// fmt.Printf("Average age: %f\n", w.stats.TickStats.AvgAge)
	// fmt.Printf("Average offspring: %f\n", w.stats.TickStats.AvgOffspring)
	// fmt.Printf("Average aggression: %f\n", w.stats.TickStats.AvgGenes.Aggression)
	// fmt.Printf("Average metabolism: %f\n", w.stats.TickStats.AvgGenes.Metabolism)
	// fmt.Printf("Average max HP: %f\n", w.stats.TickStats.AvgGenes.MaxHP)
	// fmt.Printf("Average offspring: %f\n", w.stats.TickStats.AvgGenes.Offspring)
	// fmt.Printf("Average initial resources: %f\n", w.stats.TickStats.AvgGenes.InitialResources)
	// fmt.Printf("Average water preference: %f\n", w.stats.TickStats.AvgGenes.WaterPreference)
}

func (w *World) getWorldView() WorldView {
	sv := NewSharedView(w)

	sharedViewJSON, err := json.Marshal(sv)
	if err != nil {
		panic(err) // TODO: improve handling
	}

	sharedView, err := websocket.NewPreparedMessage(websocket.TextMessage, sharedViewJSON)
	if err != nil {
		panic(err) // TODO: improve handling
	}

	wv := WorldView{
		orgs:         make(map[OrgID]Org),
		orgsByPlayer: make(map[PlayerID]OrgIDSet),
		sharedView:   sharedView,
	}

	maps.Copy(wv.orgs, w.orgs)

	for playerID, orgIDSet := range w.orgsByPlayer {
		wv.orgsByPlayer[playerID] = make(OrgIDSet)
		for orgID := range orgIDSet {
			wv.orgsByPlayer[playerID][orgID] = true
		}
	}
	return wv
}

func (w *World) distributeOrg(o Org) {
	coords := make([]Coord, 0, 8)
	for x := o.X - 1; x <= o.X+1; x++ {
		for y := o.Y - 1; y <= o.Y+1; y++ {
			if x == o.X && y == o.Y {
				continue
			}
			if x < 0 || x >= len(w.Resources[0]) || y < 0 || y >= len(w.Resources) {
				continue
			}
			coords = append(coords, Coord{X: x, Y: y})
		}
	}
	coord := coords[rand.IntN(len(coords))]

	o.X = coord.X
	o.Y = coord.Y

	// if len(w.orgsByPoint[coord]) > 0 {
	// 	return
	// }

	var id = w.nextOrgID
	w.nextOrgID++
	o.ID = id
	w.orgs[id] = o
	w.orgsByPlayer[o.PlayerID][id] = true

	if w.orgsByPoint[coord] == nil {
		w.orgsByPoint[coord] = make(OrgIDSet)
	}
	w.orgsByPoint[coord][id] = true
	w.stats.AllTimeStats.OrgCount++
	tickStats := &w.stats.TickStats
	tickStats.OrgCount++
	avgGenes := &tickStats.AvgGenes
	avgGenes.Aggression += float64(o.Genes.Aggression)
	avgGenes.InitialResources += float64(o.Genes.InitialResources)
	avgGenes.MaxHPGrowth += float64(o.Genes.MaxHPGrowth)
	avgGenes.Metabolism += float64(o.Genes.Metabolism)
	avgGenes.Offspring += float64(o.Genes.Offspring)
	avgGenes.WaterPreference += float64(o.Genes.WaterPreference)
}

func (w *World) killOrgsByPlayer(p PlayerID) {
	for id := range w.orgsByPlayer[p] {
		delete(w.orgsByPoint[Coord{X: w.orgs[id].X, Y: w.orgs[id].Y}], id)
		delete(w.orgsByPlayer[p], id)
		delete(w.orgs, id)
	}
	delete(w.orgsByPlayer, p)
}
