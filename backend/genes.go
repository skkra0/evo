package main

import (
	"errors"
	"math"
	"math/rand/v2"
)

const (
	MaxGene = 10
	MinGene = 1
)

type FloatGenes struct {
	Aggression       float64 `json:"aggression"`
	InitialResources float64 `json:"initialResources"`
	Metabolism       float64 `json:"metabolism"`
	MaxHPGrowth      float64 `json:"maxHPGrowth"`
	Offspring        float64 `json:"offspring"`
	WaterPreference  float64 `json:"waterPreference"`
}

type Genes struct {
	//	Heat             int `json:"heat"`

	Aggression int `json:"aggression"` // Competitive bonus
	// HPGrowthMult  int `json:"hpGrowthMult"`     // Commented out until it has a clear tradeoff.
	InitialResources int `json:"initialResources"` // Initial water and nutrition of offspring
	Metabolism       int `json:"metabolism"`       // Base resource consumption rate
	MaxHPGrowth      int `json:"maxHPGrowth"`      // durability via slower effective metabolism
	Offspring        int `json:"offspring"`        // Number of offspring to produce
	WaterPreference  int `json:"waterPreference"`  // Preferred tile water level
}

func (g Genes) values() map[string]int {
	return map[string]int{
		// "heat":             g.Heat,
		"aggression":       g.Aggression,
		"initialResources": g.InitialResources,
		"metabolism":       g.Metabolism,
		"maxHPGrowth":      g.MaxHPGrowth,
		"offspring":        g.Offspring,
		"waterPreference":  g.WaterPreference,
	}
}

func (g Genes) currentMaxHP(growth float64) float64 {
	growth = min(1.0, max(0.0, growth))
	baseHP := float64(MinResource)

	const mult = 4.0
	maxHPGrowth := float64(g.MaxHPGrowth)
	ratio := math.Log1p(growth*mult) / math.Log1p(mult)
	return baseHP + maxHPGrowth*ratio
}

func (g Genes) maxHP() float64 {
	return float64(MinResource + g.MaxHPGrowth)
}

func (g Genes) mutate(parent int) int {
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

	return max(1, parent+delta)
}

// metabolismDampening scales effective metabolism down as MaxHPGrowth rises:
// 1.0 at MaxHPGrowth<=1, linearly down to 0.5 at MaxHPGrowth=20, clamped beyond.
func (g Genes) metabolismDampening() float64 {
	return min(1.0, max(0.5, 1.0-0.5*(float64(g.MaxHPGrowth)-1.0)/19.0))
}

func (g Genes) baseResourceCost() float64 {
	return float64(g.Metabolism)*g.metabolismDampening() + float64(g.Aggression)*0.2
}

func (g Genes) makeOffspringGenes() Genes {
	var offspring Genes
	// offspring.Heat = g.mutate(g.Heat)
	offspring.Aggression = g.mutate(g.Aggression)
	offspring.Metabolism = g.mutate(g.Metabolism)
	offspring.MaxHPGrowth = g.mutate(g.MaxHPGrowth)
	offspring.Offspring = g.mutate(g.Offspring)
	offspring.InitialResources = min(20, g.mutate(g.InitialResources))
	offspring.WaterPreference = g.mutate(g.WaterPreference)
	return offspring
}

func (g Genes) validate() error {
	var errs []error
	for k, v := range g.values() {
		if v <= 0 {
			errs = append(errs, errors.New(k+" is invalid"))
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
		HP:        float64(g.maxHP()) / 2 * offspringCost / maxOffspringCost,
	}
}
