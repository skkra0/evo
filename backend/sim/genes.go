package sim

import (
	"errors"
	"math"
	"math/rand/v2"
)

type FloatGenes struct {
	Aggression       float32 `json:"aggression"`
	InitialResources float32 `json:"initialResources"`
	Metabolism       float32 `json:"metabolism"`
	MaxHPGrowth      float32 `json:"maxHPGrowth"`
	Offspring        float32 `json:"offspring"`
	WaterPreference  float32 `json:"waterPreference"`
}

type Genes struct {
	Aggression       int `json:"aggression"`       // Competitive bonus
	InitialResources int `json:"initialResources"` // Initial water and nutrition of offspring
	Metabolism       int `json:"metabolism"`       // Base resource consumption rate
	MaxHPGrowth      int `json:"maxHPGrowth"`      // durability via slower effective metabolism
	Offspring        int `json:"offspring"`        // Number of offspring to produce
	WaterPreference  int `json:"waterPreference"`  // Preferred tile water level
}

func (g Genes) values() map[string]int {
	return map[string]int{
		"aggression":       g.Aggression,
		"initialResources": g.InitialResources,
		"metabolism":       g.Metabolism,
		"maxHPGrowth":      g.MaxHPGrowth,
		"offspring":        g.Offspring,
		"waterPreference":  g.WaterPreference,
	}
}

func minGeneOnJoin(g string) int {
	return 1
}

func maxGeneOnJoin(g string) int {
	if g == "maxHPGrowth" {
		return 15
	}

	return 10
}

// valuesPtr must take a pointer receiver: with a value receiver the returned
// pointers address the method's own copy of g, so every write through them is
// discarded. That is exactly what made offspring perfect clones of their
// parent — the mutation rolls happened, then went nowhere.
func (g *Genes) valuesPtr() map[string]*int {
	return map[string]*int{
		"aggression":       &g.Aggression,
		"initialResources": &g.InitialResources,
		"metabolism":       &g.Metabolism,
		"maxHPGrowth":      &g.MaxHPGrowth,
		"offspring":        &g.Offspring,
		"waterPreference":  &g.WaterPreference,
	}
}

func (g Genes) currentMaxHP(growth float64) float64 {
	growth = clampFloat64(growth, 0.0, 1.0)
	baseHP := 1.0

	const mult = 10.0
	maxHPGrowth := float64(g.MaxHPGrowth)
	ratio := math.Log1p(growth*mult) / math.Log1p(mult)
	return baseHP + maxHPGrowth*ratio
}

func (g Genes) maxHP() float64 {
	return float64(MinResource + g.MaxHPGrowth)
}

func (g Genes) makeOffspringGenes() Genes {
	newGenes := g
	getBaseDelta := func() int {
		roll := rand.IntN(100)
		delta := 0
		switch {
		case roll < 5:
			delta = -2 // 5%
		case roll < 20:
			delta = -1 // 15%
		case roll < 80:
			delta = 0 // 60%
		case roll < 95:
			delta = 1 // 15%
		default:
			delta = 2
		}
		return delta
	}

	for name, ptr := range newGenes.valuesPtr() {
		delta := getBaseDelta()
		if name == "offspring" || name == "initialResources" {
			delta /= 2
		}
		*ptr = max(1, *ptr+delta)
	}

	return newGenes
}

// =1.0 for MaxHPGrowth <= 8, scales linearly down to 0.5 at MaxHPGrowth=20
func (g Genes) metabolismDamper() float64 {
	maxHP := 20
	return clampFloat64(-0.5*(float64(g.MaxHPGrowth)-maxLowHP)/float64(maxHP-maxLowHP)+1.0, 0.5, 1.0)
}

func (g Genes) baseResourceCost() float64 {
	m := float64(g.Metabolism)
	// with math.Pow(m, (exp. < 1)), as metabolism increases the margin between amount extracted
	// and amount to survive also increases --> growth and reproduction
	return math.Pow(m, 0.7)*g.metabolismDamper() + max(0.0, (float64(g.Aggression)-1.0)*0.2)
}

func (g Genes) ValidateOnJoin() error {
	var errs []error
	for k, v := range g.values() {
		if v <= 0 {
			errs = append(errs, errors.New(k+" is too small"))
		}

		if k == "maxHPGrowth" {
			if v > 20 {
				errs = append(errs, errors.New("maxHPGrowth should be at most 20"))
			}
		} else {
			if v > 10 {
				errs = append(errs, errors.New(k+" should be at most 10"))
			}
		}
	}

	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return nil
}

func (g Genes) getReproductionCost() struct {
	Nutrition float64
	Water     float64
	HP        float64
} {
	offspringCost := float64(g.InitialResources) * float64(g.Offspring)
	maxOffspringCost := float64(MaxResource)

	return struct {
		Nutrition float64
		Water     float64
		HP        float64
	}{
		Nutrition: float64(g.InitialResources) * float64(g.Offspring),
		Water:     float64(g.InitialResources) * float64(g.Offspring),
		HP:        float64(g.maxHP()) * 3 / 4 * offspringCost / maxOffspringCost, // maybe just make it a fraction of full max HP?
	}
}
