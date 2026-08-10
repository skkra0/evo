package sim

import "testing"

// A genome that survives comfortably on a maxed-resource map.
var testGenes = Genes{
	Metabolism: 5, Aggression: 1, InitialResources: 3,
	MaxHPGrowth: 5, Offspring: 2, WaterPreference: 10,
}

func joinPlayer(t *testing.T, w *World, pid PlayerID, x, y int) {
	t.Helper()
	if err := (JoinPayload{PID: pid, Stats: testGenes, X: x, Y: y}).Apply(w); err != nil {
		t.Fatalf("join player %d: %v", pid, err)
	}
}

func orgCount(w *World, pid PlayerID) int { return len(w.orgsByPlayer[pid]) }

// disconnectAt marks a player absent as of the given tick, without running the
// simulation forward to get there. These tests drive the reap policy directly:
// ticking out a real grace period would take hundreds of stochastic steps, and
// whether a lineage happened to survive them has nothing to do with what is
// being tested.
func disconnectAt(w *World, pid PlayerID, tick uint64) {
	w.presence[pid] = presenceEntry{connected: false, disconnectedAtTick: tick}
}

func TestReapAbsentHonoursGracePeriodBoundary(t *testing.T) {
	w := NewIdealWorld(0, 10, 10)
	joinPlayer(t, &w, 1, 5, 5)
	disconnectAt(&w, 1, 10)

	// One tick short of the deadline: untouched.
	w.currentTick = 10 + GracePeriodTicks - 1
	w.reapAbsent()
	if orgCount(&w, 1) == 0 {
		t.Fatal("lineage reaped before the grace period elapsed")
	}

	// Exactly at the deadline: gone.
	w.currentTick = 10 + GracePeriodTicks
	w.reapAbsent()
	if got := orgCount(&w, 1); got != 0 {
		t.Fatalf("lineage survived the grace period: %d organisms remain", got)
	}
	if _, stillTracked := w.presence[1]; stillTracked {
		t.Fatal("presence entry outlived the reap")
	}
}

// Reconnecting inside the window is the case that used to cost players their
// entire lineage on a ten-second write deadline.
func TestReconnectInsideGracePeriodCancelsReap(t *testing.T) {
	w := NewIdealWorld(0, 10, 10)
	joinPlayer(t, &w, 1, 5, 5)
	disconnectAt(&w, 1, 10)

	w.currentTick = 10 + GracePeriodTicks/2
	w.applyPresence(presenceEvent{pid: 1, connected: true})

	// Well past the deadline the original disconnect would have set.
	w.currentTick = 10 + GracePeriodTicks*2
	w.reapAbsent()
	if orgCount(&w, 1) == 0 {
		t.Fatal("reconnecting inside the grace period did not save the lineage")
	}
}

// One player going absent must not disturb anyone else's organisms.
func TestReapLeavesOtherPlayersAlone(t *testing.T) {
	w := NewIdealWorld(0, 10, 10)
	joinPlayer(t, &w, 1, 2, 2)
	joinPlayer(t, &w, 2, 7, 7)

	disconnectAt(&w, 1, 0)
	w.applyPresence(presenceEvent{pid: 2, connected: true})

	w.currentTick = GracePeriodTicks
	w.reapAbsent()

	if got := orgCount(&w, 1); got != 0 {
		t.Fatalf("absent player kept %d organisms", got)
	}
	if orgCount(&w, 2) == 0 {
		t.Fatal("present player lost their lineage")
	}
}

// The policy above is only worth anything if tick() actually runs it.
func TestTickReapsAbsentPlayers(t *testing.T) {
	w := NewIdealWorld(0, 10, 10)
	joinPlayer(t, &w, 1, 5, 5)

	w.currentTick = GracePeriodTicks
	disconnectAt(&w, 1, 0)

	w.tick()

	if got := orgCount(&w, 1); got != 0 {
		t.Fatalf("tick did not reap an absent lineage: %d organisms remain", got)
	}
}

// Abandon is the "end lineage and start over" button. It must leave no trace
// behind — including in orgsByPoint, which killOrgsByPlayer used to leak.
func TestAbandonClearsLineageAndAllowsRejoin(t *testing.T) {
	w := NewIdealWorld(0, 10, 10)
	// Spread across tiles by joining directly rather than waiting on
	// reproduction, so the test doesn't depend on a stochastic population.
	joinPlayer(t, &w, 1, 5, 5)
	joinPlayer(t, &w, 1, 6, 5)
	joinPlayer(t, &w, 1, 5, 6)
	joinPlayer(t, &w, 2, 1, 1)

	deathsBefore := w.stats.AllTimeStats.DeathCount

	if err := (AbandonPayload{PID: 1}).Apply(&w); err != nil {
		t.Fatalf("abandon: %v", err)
	}

	// Abandoned organisms didn't die of anything; folding them into the
	// lifespan averages would skew every all-time stat.
	if got := w.stats.AllTimeStats.DeathCount; got != deathsBefore {
		t.Fatalf("abandon counted %d deaths, want 0", got-deathsBefore)
	}

	if got := orgCount(&w, 1); got != 0 {
		t.Fatalf("orgsByPlayer still holds %d organisms", got)
	}
	if _, ok := w.orgsByPlayer[1]; ok {
		t.Fatal("orgsByPlayer entry not removed")
	}
	for id, o := range w.orgs {
		if o.PlayerID == 1 {
			t.Fatalf("organism %d survived in w.orgs", id)
		}
	}
	for coord, ids := range w.orgsByPoint {
		if len(ids) == 0 {
			t.Fatalf("empty organism set left behind at %v", coord)
		}
		for id := range ids {
			if w.orgs[id].PlayerID == 1 {
				t.Fatalf("organism %d survived in orgsByPoint at %v", id, coord)
			}
		}
	}
	if orgCount(&w, 2) == 0 {
		t.Fatal("abandoning one lineage killed another player's")
	}

	// Starting over has to work: killOrgsByPlayer deletes the player's set
	// outright, and join is responsible for recreating it.
	joinPlayer(t, &w, 1, 3, 3)
	if got := orgCount(&w, 1); got != 1 {
		t.Fatalf("rejoin produced %d organisms, want 1", got)
	}
	w.tick()
}
