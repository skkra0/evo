package main

import "math/rand/v2"

// baseWorld holds the core simulation state and mechanics shared by the live
// World and the solo-lineage prediction runs in predict.go.
type baseWorld struct {
	resources   [][]Resources
	orgs        map[OrgID]Org
	orgsByPoint map[Coord]OrgIDSet
	nextOrgID   OrgID
	width       int
	height      int
}

func newBaseWorld(resources [][]Resources, firstOrgID OrgID) baseWorld {
	return baseWorld{
		resources:   resources,
		orgs:        make(map[OrgID]Org),
		orgsByPoint: make(map[Coord]OrgIDSet),
		nextOrgID:   firstOrgID,
		width:       len(resources[0]),
		height:      len(resources),
	}
}

func (bw *baseWorld) placeOrg(o Org) {
	bw.orgs[o.ID] = o
	coord := Coord{X: o.X, Y: o.Y}
	if bw.orgsByPoint[coord] == nil {
		bw.orgsByPoint[coord] = make(OrgIDSet)
	}
	bw.orgsByPoint[coord][o.ID] = true
}

// step ticks every organism once, removing the dead and returning offspring
// (not yet placed — callers distribute them) along with the removed dead orgs.
func (bw *baseWorld) step() (newOrgs []Org, deaths []Org) {
	shares := bw.getResourceShares()
	newOrgs = make([]Org, 0)
	for id, o := range bw.orgs {
		input := TickInput{
			Share: shares[id],
			Tile:  bw.resources[o.Y][o.X],
		}
		tr := o.tick(input)
		if len(tr.offspring) > 0 {
			newOrgs = append(newOrgs, tr.offspring...)
		}
		if !tr.alive {
			c := Coord{X: o.X, Y: o.Y}
			delete(bw.orgsByPoint[c], id)
			if len(bw.orgsByPoint[c]) == 0 {
				delete(bw.orgsByPoint, c)
			}
			delete(bw.orgs, id)
			deaths = append(deaths, o)
			continue
		}
		bw.orgs[id] = o
	}
	return newOrgs, deaths
}

func (bw *baseWorld) getResourceShares() map[OrgID]Resources {
	shares := make(map[OrgID]Resources)
	for coord, idSet := range bw.orgsByPoint {
		if len(idSet) == 0 {
			continue
		}
		if len(idSet) == 1 {
			for id := range idSet {
				shares[id] = bw.resources[coord.Y][coord.X]
			}
			continue
		}
		totalWeight := 0.0
		weightMap := make(map[OrgID]float64, len(idSet))
		for id := range idSet {
			weight := bw.orgs[id].getCompetitionWeight()
			totalWeight += weight
			weightMap[id] = weight
		}
		tile := bw.resources[coord.Y][coord.X]
		for id := range idSet {
			shares[id] = Resources{
				Nutrition: tile.Nutrition * weightMap[id] / totalWeight,
				Water:     tile.Water * weightMap[id] / totalWeight,
			}
		}
	}
	return shares
}

// distributeOrg places a newborn on a random neighboring tile, assigns it a
// fresh ID, and returns that ID so callers can do extra bookkeeping.
func (bw *baseWorld) distributeOrg(o Org) OrgID {
	coords := make([]Coord, 0, 8)
	for x := o.X - 1; x <= o.X+1; x++ {
		for y := o.Y - 1; y <= o.Y+1; y++ {
			if x == o.X && y == o.Y {
				continue
			}
			if x < 0 || x >= bw.width || y < 0 || y >= bw.height {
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
	o.ID = bw.nextOrgID
	bw.nextOrgID++
	bw.placeOrg(o)
	return o.ID
}
