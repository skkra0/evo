package main

import (
	"math"
	"math/rand/v2"
	"slices"
	"sort"
)

const (
	defaultPredictHorizon = 80
	defaultPredictTrials  = 24
	minPredictHorizon     = 20
	maxPredictHorizon     = 200
	minPredictTrials      = 8
	maxPredictTrials      = 48
	maxOrgsPerTrial       = 64
)

// PredictPayload is the client request for a solo-lineage Monte Carlo estimate.
type PredictPayload struct {
	Stats     Genes  `json:"stats"`
	X         int    `json:"x"`
	Y         int    `json:"y"`
	Horizon   int    `json:"horizon"`
	Trials    int    `json:"trials"`
	RequestID string `json:"requestId"`
}

// PredictResult is sent back to the client as type "predict".
type PredictResult struct {
	Type               string  `json:"type"`
	RequestID          string  `json:"requestId"`
	Horizon            int     `json:"horizon"`
	Trials             int     `json:"trials"`
	LineagePersistence float64 `json:"lineagePersistence"`
	MedianLivingAtEnd  float64 `json:"medianLivingAtEnd"`
	// MedianTicksToRepro is null when fewer than half of trials ever reproduced.
	MedianTicksToRepro *int    `json:"medianTicksToRepro"`
	NeverReproRate     float64 `json:"neverReproRate"`
	Error              string  `json:"error,omitempty"`
}

func clampPredictParams(horizon, trials int) (int, int) {
	if horizon <= 0 {
		horizon = defaultPredictHorizon
	}
	if trials <= 0 {
		trials = defaultPredictTrials
	}

	horizon = clampInt(horizon, minPredictHorizon, maxPredictHorizon)
	trials = clampInt(trials, minPredictTrials, maxPredictTrials)
	return horizon, trials
}

// RunPredict simulates a solo lineage (no live-world competitors) on the given
// resource map and aggregates Monte Carlo outcomes.
func RunPredict(resources [][]Resources, payload PredictPayload) PredictResult {
	horizon, trials := clampPredictParams(payload.Horizon, payload.Trials)
	result := PredictResult{
		Type:      "predict",
		RequestID: payload.RequestID,
		Horizon:   horizon,
		Trials:    trials,
	}

	if len(resources) == 0 || len(resources[0]) == 0 {
		result.Error = "world has no resources"
		return result
	}
	height := len(resources)
	width := len(resources[0])
	if payload.X < 0 || payload.X >= width || payload.Y < 0 || payload.Y >= height {
		result.Error = "invalid coordinates"
		return result
	}
	if err := payload.Stats.validateOnJoin(); err != nil {
		result.Error = "invalid genes"
		return result
	}

	livingCounts := make([]int, 0, trials)
	reproTicks := make([]int, 0, trials)
	neverRepro := 0
	survived := 0

	for range trials {
		tr := runPredictTrial(resources, payload.Stats, payload.X, payload.Y, horizon)
		livingCounts = append(livingCounts, tr.livingAtEnd)
		if tr.livingAtEnd > 0 {
			survived++
		}
		if tr.firstReproTick == 0 {
			neverRepro++
		} else {
			reproTicks = append(reproTicks, tr.firstReproTick)
		}
	}

	result.LineagePersistence = float64(survived) / float64(trials)
	result.NeverReproRate = float64(neverRepro) / float64(trials)
	result.MedianLivingAtEnd = medianInt(livingCounts)

	// Only report median time-to-repro when at least half of trials reproduced.
	if len(reproTicks) >= (trials+1)/2 {
		m := int(math.Round(medianInt(reproTicks)))
		result.MedianTicksToRepro = &m
	}

	return result
}

type trialOutcome struct {
	livingAtEnd    int
	firstReproTick int // 0 if never
}

type microWorld struct {
	resources   [][]Resources
	orgs        map[OrgID]Org
	orgsByPoint map[Coord]OrgIDSet
	nextOrgID   OrgID
	width       int
	height      int
}

func runPredictTrial(resources [][]Resources, genes Genes, x, y, horizon int) trialOutcome {
	h := len(resources)
	w := len(resources[0])
	mw := microWorld{
		resources:   resources,
		orgs:        make(map[OrgID]Org),
		orgsByPoint: make(map[Coord]OrgIDSet),
		nextOrgID:   1,
		width:       w,
		height:      h,
	}

	founder := Org{
		ID:        mw.nextOrgID,
		PlayerID:  0,
		Genes:     genes,
		HP:        genes.currentMaxHP(0),
		Nutrition: 5,
		Water:     5,
		X:         x,
		Y:         y,
	}
	mw.nextOrgID++
	mw.placeOrg(founder)

	firstRepro := 0
	for tick := 1; tick <= horizon; tick++ {
		if len(mw.orgs) == 0 {
			break
		}
		newOrgs := mw.step()
		if firstRepro == 0 && len(newOrgs) > 0 {
			firstRepro = tick
		}
		for _, o := range newOrgs {
			if len(mw.orgs) >= maxOrgsPerTrial {
				break
			}
			mw.distributeOrg(o)
		}
	}

	return trialOutcome{
		livingAtEnd:    len(mw.orgs),
		firstReproTick: firstRepro,
	}
}

func (mw *microWorld) placeOrg(o Org) {
	mw.orgs[o.ID] = o
	coord := Coord{X: o.X, Y: o.Y}
	if mw.orgsByPoint[coord] == nil {
		mw.orgsByPoint[coord] = make(OrgIDSet)
	}
	mw.orgsByPoint[coord][o.ID] = true
}

func (mw *microWorld) step() []Org {
	shares := mw.getResourceShares()
	newOrgs := make([]Org, 0)
	for id, o := range mw.orgs {
		input := TickInput{
			Share: shares[id],
			Tile:  mw.resources[o.Y][o.X],
		}
		tr := o.tick(input)
		if len(tr.offspring) > 0 {
			newOrgs = append(newOrgs, tr.offspring...)
		}
		if !tr.alive {
			delete(mw.orgsByPoint[Coord{X: o.X, Y: o.Y}], id)
			delete(mw.orgs, id)
			continue
		}
		mw.orgs[id] = o
	}
	return newOrgs
}

func (mw *microWorld) getResourceShares() map[OrgID]Resources {
	shares := make(map[OrgID]Resources)
	for coord, idSet := range mw.orgsByPoint {
		if len(idSet) == 0 {
			continue
		}
		if len(idSet) == 1 {
			for id := range idSet {
				shares[id] = mw.resources[coord.Y][coord.X]
			}
			continue
		}
		totalWeight := 0.0
		weightMap := make(map[OrgID]float64, len(idSet))
		for id := range idSet {
			weight := mw.orgs[id].getCompetitionWeight()
			totalWeight += weight
			weightMap[id] = weight
		}
		tile := mw.resources[coord.Y][coord.X]
		for id := range idSet {
			shares[id] = Resources{
				Nutrition: tile.Nutrition * weightMap[id] / totalWeight,
				Water:     tile.Water * weightMap[id] / totalWeight,
			}
		}
	}
	return shares
}

func (mw *microWorld) distributeOrg(o Org) {
	coords := make([]Coord, 0, 8)
	for x := o.X - 1; x <= o.X+1; x++ {
		for y := o.Y - 1; y <= o.Y+1; y++ {
			if x == o.X && y == o.Y {
				continue
			}
			if x < 0 || x >= mw.width || y < 0 || y >= mw.height {
				continue
			}
			coords = append(coords, Coord{X: x, Y: y})
		}
	}
	if len(coords) == 0 {
		// Edge case: 1×1 world — keep on parent tile.
		coords = append(coords, Coord{X: o.X, Y: o.Y})
	}
	coord := coords[rand.IntN(len(coords))]
	o.X = coord.X
	o.Y = coord.Y
	o.ID = mw.nextOrgID
	mw.nextOrgID++
	mw.placeOrg(o)
}

func medianInt(values []int) float64 {
	if len(values) == 0 {
		return 0
	}
	cp := slices.Clone(values)
	sort.Ints(cp)
	n := len(cp)
	if n%2 == 1 {
		return float64(cp[n/2])
	}
	return float64(cp[n/2-1]+cp[n/2]) / 2
}
