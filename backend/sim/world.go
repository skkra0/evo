package sim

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

// GracePeriodTicks is how long a disconnected player's organisms survive
// before being reclaimed. At the 500ms tick in Run that is five minutes —
// long enough that a tunnel, a sleeping laptop, or a wifi handoff costs the
// player nothing, short enough that genuinely abandoned lineages stop
// crowding the map.
const GracePeriodTicks = 600

// presenceEntry tracks whether a player currently holds a connection, and if
// not, when they lost it. Only the world goroutine touches this.
type presenceEntry struct {
	connected          bool
	disconnectedAtTick uint64
}

type presenceEvent struct {
	pid       PlayerID
	connected bool
}

type World struct {
	baseWorld
	ID           int
	currentTick  uint64
	orgsByPlayer map[PlayerID]OrgIDSet
	actions      chan Action
	latestView   atomic.Pointer[WorldView]
	presence     map[PlayerID]presenceEntry
	// presenceEvents is buffered so tearing down a connection never blocks on
	// the world goroutine — a disconnect is reported from the failing writer,
	// which has no business waiting for a tick to finish.
	presenceEvents chan presenceEvent
	stats          Stats
	// prevTileSnapshot is the previous tick's canonical tile snapshot, the
	// baseline each tick's delta is computed against. Only a single tick of
	// lookback is kept: a connection that falls further behind than that gets
	// a keyframe instead (see Player.update).
	prevTileSnapshot map[Coord]PIDCounts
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
		baseWorld:      newBaseWorld(generateResources(worldWidth, worldHeight), 0),
		ID:             ID,
		orgsByPlayer:   map[PlayerID]OrgIDSet{},
		actions:        make(chan Action),
		latestView:     atomic.Pointer[WorldView]{},
		presence:       map[PlayerID]presenceEntry{},
		presenceEvents: make(chan presenceEvent, 64),
	}
}

func NewIdealWorld(ID int, worldWidth int, worldHeight int) World {
	resources := make([][]Resources, 0, worldHeight)
	row := make([]Resources, 0, worldWidth)
	for range worldWidth {
		row = append(row, Resources{Nutrition: 10, Water: 10})
	}
	for range worldHeight {
		resources = append(resources, row)
	}

	return World{
		baseWorld:      newBaseWorld(resources, 0),
		ID:             ID,
		orgsByPlayer:   map[PlayerID]OrgIDSet{},
		actions:        make(chan Action),
		latestView:     atomic.Pointer[WorldView]{},
		presence:       map[PlayerID]presenceEntry{},
		presenceEvents: make(chan presenceEvent, 64),
	}
}

type WorldView struct {
	tick         uint64
	orgs         map[OrgID]Org
	orgsByPlayer map[PlayerID]OrgIDSet
	// Both frames are built once per tick and broadcast as-is to every
	// connection: the delta is relative to tick-1, which every synced client
	// shares, so no per-connection encoding is needed. Each connection just
	// picks one based on how far behind it is.
	sharedKeyframe  *websocket.PreparedMessage
	sharedDeltaView *websocket.PreparedMessage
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
		case e := <-w.presenceEvents:
			w.applyPresence(e)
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

	// Reclaim abandoned lineages before stepping, so this tick's stats and
	// view already reflect the removal.
	w.reapAbsent()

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
	prepare := func(b []byte) *websocket.PreparedMessage {
		pm, err := websocket.NewPreparedMessage(websocket.BinaryMessage, b)
		if err != nil {
			panic(err) // this should never happen
		}
		return pm
	}

	// One canonical snapshot feeds both encoders, so the keyframe and the
	// delta can never be built from differently-ordered or differently-timed
	// views of the world.
	cur := buildTileSnapshot(w)
	changes := diffTileSnapshots(w.prevTileSnapshot, cur)

	wv := WorldView{
		tick:            w.currentTick,
		orgs:            make(map[OrgID]Org),
		orgsByPlayer:    make(map[PlayerID]OrgIDSet),
		sharedKeyframe:  prepare(encodeShared(w, cur)),
		sharedDeltaView: prepare(encodeSharedDelta(w, w.currentTick-1, changes)),
	}

	w.prevTileSnapshot = cur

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
		c := Coord{X: w.orgs[id].X, Y: w.orgs[id].Y}
		delete(w.orgsByPoint[c], id)
		// Drop the tile's set once it empties, matching baseWorld.step. Left
		// behind, these accumulate one empty map per tile a lineage ever
		// occupied — cheap to ignore when this ran only on disconnect, not
		// now that ending a lineage is a button.
		if len(w.orgsByPoint[c]) == 0 {
			delete(w.orgsByPoint, c)
		}
		delete(w.orgsByPlayer[p], id)
		delete(w.orgs, id)
	}
	delete(w.orgsByPlayer, p)
}

// applyPresence records a connect/disconnect. Connecting cancels any pending
// reap, which is the whole point: a client that comes back inside the grace
// window keeps everything.
func (w *World) applyPresence(e presenceEvent) {
	if e.connected {
		w.presence[e.pid] = presenceEntry{connected: true}
		return
	}
	w.presence[e.pid] = presenceEntry{connected: false, disconnectedAtTick: w.currentTick}
}

// reapAbsent kills the lineages of players who have been gone longer than the
// grace period.
func (w *World) reapAbsent() {
	for pid, entry := range w.presence {
		if entry.connected || w.currentTick-entry.disconnectedAtTick < GracePeriodTicks {
			continue
		}
		w.killOrgsByPlayer(pid)
		delete(w.presence, pid)
	}
}

// SetPresence reports a connect or disconnect to the world. It never blocks:
// the channel is buffered, and a full buffer means the world is so far behind
// that dropping a presence update is the least of the problems. A dropped
// disconnect costs a lineage its reap until the player returns and leaves
// again; a dropped connect is corrected by the next event.
func (w *World) SetPresence(pid PlayerID, connected bool) {
	select {
	case w.presenceEvents <- presenceEvent{pid: pid, connected: connected}:
	default:
		fmt.Printf("world %d: presence buffer full, dropped %v for player %d\n", w.ID, connected, pid)
	}
}

func (w *World) SendAction(action Action) {
	w.actions <- action
}
