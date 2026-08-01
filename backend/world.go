package main

import (
	"fmt"
	"maps"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

type PlayerID int

type Coord struct {
	X, Y int
}

type World struct {
	baseWorld
	ID           int
	currentTick  uint64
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
		baseWorld:    newBaseWorld(generateResources(worldWidth, worldHeight), 0),
		ID:           ID,
		orgsByPlayer: map[PlayerID]OrgIDSet{},
		actions:      make(chan Action),
		latestView:   atomic.Pointer[WorldView]{},
		killPlayer:   make(chan PlayerID),
	}
}

type WorldView struct {
	tick         uint64
	orgs         map[OrgID]Org
	orgsByPlayer map[PlayerID]OrgIDSet
	sharedView   *websocket.PreparedMessage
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

	newOrgs, deaths := w.step()
	TickStats.AvgOffspring = float64(len(newOrgs))

	for _, o := range deaths {
		delete(w.orgsByPlayer[o.PlayerID], o.ID)

		allTimeStats.AvgOffspring = (allTimeStats.AvgOffspring*float64(allTimeStats.DeathCount) + float64(o.OrgStats.Offspring)) / float64(allTimeStats.DeathCount+1)
		allTimeStats.AvgLifespan = (allTimeStats.AvgLifespan*float64(allTimeStats.DeathCount) + float64(o.Age)) / float64(allTimeStats.DeathCount+1)
		allTimeStats.DeathCount++
	}

	for _, o := range w.orgs {
		TickStats.OrgCount++
		TickStats.AvgAge += float64(o.Age)
		avgGenes.Aggression += float32(o.Genes.Aggression)
		avgGenes.Metabolism += float32(o.Genes.Metabolism)
		avgGenes.MaxHPGrowth += float32(o.Genes.MaxHPGrowth)
		avgGenes.Offspring += float32(o.Genes.Offspring)
		avgGenes.InitialResources += float32(o.Genes.InitialResources)
		avgGenes.WaterPreference += float32(o.Genes.WaterPreference)
	}
	for _, o := range newOrgs {
		id := w.baseWorld.distributeOrg(o)
		w.orgsByPlayer[o.PlayerID][id] = true

		allTimeStats.OrgCount++
		TickStats.OrgCount++
		avgGenes.Aggression += float32(o.Genes.Aggression)
		avgGenes.InitialResources += float32(o.Genes.InitialResources)
		avgGenes.MaxHPGrowth += float32(o.Genes.MaxHPGrowth)
		avgGenes.Metabolism += float32(o.Genes.Metabolism)
		avgGenes.Offspring += float32(o.Genes.Offspring)
		avgGenes.WaterPreference += float32(o.Genes.WaterPreference)
	}

	if TickStats.OrgCount > 0 {
		TickStats.AvgAge /= float64(TickStats.OrgCount)
		TickStats.AvgOffspring /= float64(TickStats.OrgCount)
		avgGenes.Aggression /= float32(TickStats.OrgCount)
		avgGenes.Metabolism /= float32(TickStats.OrgCount)
		avgGenes.MaxHPGrowth /= float32(TickStats.OrgCount)
		avgGenes.Offspring /= float32(TickStats.OrgCount)
		avgGenes.InitialResources /= float32(TickStats.OrgCount)
		avgGenes.WaterPreference /= float32(TickStats.OrgCount)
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
	sharedBytes := encodeShared(w)
	sharedView, err := websocket.NewPreparedMessage(websocket.BinaryMessage, sharedBytes)
	if err != nil {
		panic(err) // this should never happen
	}

	wv := WorldView{
		tick:         w.currentTick,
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

func (w *World) killOrgsByPlayer(p PlayerID) {
	for id := range w.orgsByPlayer[p] {
		delete(w.orgsByPoint[Coord{X: w.orgs[id].X, Y: w.orgs[id].Y}], id)
		delete(w.orgsByPlayer[p], id)
		delete(w.orgs, id)
	}
	delete(w.orgsByPlayer, p)
}
