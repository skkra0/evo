package sim

import (
	"encoding/binary"
	"math"
)

const maxLowHP = 8.0

type ResourceMult int

type OrgID int
type OrgIDSet map[OrgID]bool

type OrgView struct {
	ID       OrgID    `json:"id"`
	PlayerID PlayerID `json:"playerID"`
	X        int      `json:"x"`
	Y        int      `json:"y"`
}

type Org struct {
	ID        OrgID    `json:"id"`
	PlayerID  PlayerID `json:"playerID"`
	Genes     Genes    `json:"genes"`
	Nutrition float64  `json:"nutrition"`
	Water     float64  `json:"water"`
	HP        float64  `json:"hp"`
	Growth    float64  `json:"growth"`
	Fertility float64  `json:"fertility"`
	Age       int      `json:"age"`
	X         int      `json:"x"`
	Y         int      `json:"y"`
	OrgStats  OrgStats `json:"orgStats"`
}

type OrgStats struct {
	Offspring int `json:"offspring"`
}

type TickResult struct {
	alive     bool
	offspring []Org
}

type TickInput struct {
	Share Resources
	Tile  Resources
}

func (o *Org) tick(input TickInput) (tr TickResult) {
	o.Age++

	o.updateStats(input)

	tr.alive = o.HP > 0

	if o.canReproduce() {
		tr.offspring = o.makeOffspring()
	}
	return tr
}

func (o Org) CurrentMaxHP() float64 {
	return o.Genes.currentMaxHP(o.Growth)
}

// The age at which the organism starts to take a HP penalty
func (o Org) maxAge() int {
	return 6 + o.Genes.MaxHPGrowth*2
}

func (o Org) canReproduce() bool {
	if o.Growth < 1 {
		return false
	}
	if o.Fertility < 1 {
		return false
	}
	cost := o.Genes.getReproductionCost()
	return o.Nutrition >= cost.Nutrition+3 && o.Water >= cost.Water+3 && o.HP >= cost.HP+o.CurrentMaxHP()/10
}

func (o *Org) makeOffspring() []Org {
	offspring := make([]Org, 0, o.Genes.Offspring)
	for i := 0; i < o.Genes.Offspring; i++ {
		genes := o.Genes.makeOffspringGenes()
		offspring = append(offspring, Org{})
		offspring[i].PlayerID = o.PlayerID
		offspring[i].Nutrition = float64(o.Genes.InitialResources)
		offspring[i].Water = float64(o.Genes.InitialResources)
		offspring[i].HP = genes.currentMaxHP(offspring[i].Growth)
		offspring[i].Genes = genes
		offspring[i].X = o.X
		offspring[i].Y = o.Y
	}

	cost := o.Genes.getReproductionCost()
	o.Nutrition = max(0, o.Nutrition-cost.Nutrition)
	o.Water = max(0, o.Water-cost.Water)
	o.HP = max(0, o.HP-cost.HP)
	o.Fertility = 0
	o.OrgStats.Offspring += len(offspring)

	return offspring
}

func (o Org) getResourceBonus(base float64) float64 {
	getResourceMult := func(r float64) float64 {
		pct := min(1.0, max(0.0, r/MaxResource))
		switch {
		case pct <= 0:
			return -1.0
		case pct < 0.2:
			return -0.6
		case pct < 0.45:
			return 0.0
		case pct < 0.7:
			return 0.6
		default:
			return 1
		}
	}

	nutrMult := getResourceMult(o.Nutrition)
	waterMult := getResourceMult(o.Water)
	bonus := base*nutrMult + base*waterMult
	return bonus
}

func (o Org) waterPreferenceStress(tileWater float64) float64 {
	diff := math.Abs(tileWater - float64(o.Genes.WaterPreference))
	if diff <= 0.7 {
		return 0
	}
	return (diff - 0.7) * 0.6
}

func (o Org) metabolismRate() float64 {
	return float64(o.Genes.Metabolism)
}

func (o Org) effectiveMetabolismRate() float64 {
	return o.metabolismRate() * o.Genes.metabolismDamper()
}

func (o Org) getDeltaHP(tile Resources) float64 {
	hpStep := clampFloat64(float64(o.Genes.MaxHPGrowth)/40.0, 0.25, 20.0)
	dHP := o.getResourceBonus(hpStep * o.metabolismRate())
	dHP -= o.waterPreferenceStress(tile.Water) * hpStep
	if dAge := o.Age - o.maxAge(); dAge > 0 {
		dHP -= float64(dAge) * hpStep
	}
	return dHP
}

func (o Org) getDeltaGrowth(tileWater float64) float64 {
	bonus := o.getResourceBonus(0.2) * o.effectiveMetabolismRate()
	return max(0, bonus-o.waterPreferenceStress(tileWater)*0.1)
}

func (o Org) getDeltaFertility() float64 {
	resourceMult := max(0, o.getResourceBonus(1))
	initialCost := math.Sqrt(float64(o.Genes.InitialResources))
	return (0.02 + resourceMult*0.1) * o.effectiveMetabolismRate() / initialCost
}

func (o Org) resourceCost() float64 {
	cost := o.Genes.baseResourceCost()
	if currentMaxHP := o.CurrentMaxHP(); currentMaxHP <= maxLowHP {
		discount := 0.5 * (maxLowHP - currentMaxHP) / maxLowHP
		return max(0.3, cost*(1-discount))
	}
	return cost
}

func (o Org) getUsableResource(share float64) float64 {
	// baseExtractionEfficiency := 1.15 // always extract more than burned
	// return min(float64(o.Genes.Metabolism)*o.Genes.metabolismDamper()*baseExtractionEfficiency, share)
	return min(o.effectiveMetabolismRate(), share)
}

func (o *Org) updateStats(input TickInput) {
	rc := o.resourceCost()
	o.Nutrition = min(MaxResource, max(0, o.Nutrition+o.getUsableResource(input.Share.Nutrition)-rc))
	o.Water = min(MaxResource, max(0, o.Water+o.getUsableResource(input.Share.Water)-rc))
	o.Fertility = min(1, max(0, o.Fertility+o.getDeltaFertility()))
	o.Growth = min(1, o.Growth+o.getDeltaGrowth(input.Tile.Water))
	o.HP = min(max(0, o.HP+o.getDeltaHP(input.Tile)), o.Genes.currentMaxHP(o.Growth))
}

func (o Org) getCompetitionWeight() float64 {
	weight := float64(o.Genes.Aggression) + o.Growth + o.CurrentMaxHP()*0.5
	w2 := weight * weight
	return w2 * w2 * w2
}

func (o Org) encodePublic() []byte {
	b := make([]byte, 0, orgPublicSize)
	b = binary.LittleEndian.AppendUint32(b, uint32(o.ID))
	b = binary.LittleEndian.AppendUint16(b, uint16(o.PlayerID))
	b = append(b, uint8(o.X), uint8(o.Y))
	return b
}

func (o Org) encodePrivate() []byte {
	b := make([]byte, 0, orgPrivateSize)
	b = binary.LittleEndian.AppendUint32(b, uint32(o.ID))
	b = binary.LittleEndian.AppendUint16(b, uint16(o.PlayerID))
	b = append(b, uint8(o.X), uint8(o.Y))
	b = appendF32(b, float32(o.HP))
	b = appendF32(b, float32(o.Nutrition))
	b = appendF32(b, float32(o.Water))
	b = append(b, unitToU8(o.Growth), unitToU8(o.Fertility))
	b = append(b, uint8(o.Age))
	g := o.Genes
	b = append(b,
		uint8(g.Aggression),
		uint8(g.InitialResources),
		uint8(g.Metabolism),
		uint8(g.MaxHPGrowth),
		uint8(g.Offspring),
		uint8(g.WaterPreference),
	)
	b = append(b, uint8(o.OrgStats.Offspring))
	return b
}
