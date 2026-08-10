package sim

import "testing"

// Offspring used to be exact clones: valuesPtr had a value receiver, so the
// mutation rolls were written into a discarded copy. Nothing failed — the sim
// ran, organisms reproduced, and there was simply no variation for selection
// to act on. These tests assert per-gene that mutation reaches the returned
// genome, which is what makes the silent-clone failure visible.
//
// The sampling is statistical because the mutation RNG isn't seeded yet. Each
// draw leaves a gene unchanged 60% of the time, and 90% for the two halved
// genes, so over this many samples a gene that never moves is not bad luck.
const mutationSamples = 500

func TestMakeOffspringGenesMutatesEveryGene(t *testing.T) {
	parent := Genes{
		Aggression: 5, InitialResources: 5, Metabolism: 5,
		MaxHPGrowth: 5, Offspring: 5, WaterPreference: 5,
	}

	moved := make(map[string]bool, len(parent.values()))
	for range mutationSamples {
		child := parent.makeOffspringGenes()
		for name, before := range parent.values() {
			if child.values()[name] != before {
				moved[name] = true
			}
		}
	}

	for name := range parent.values() {
		if !moved[name] {
			t.Errorf("gene %q never changed across %d offspring", name, mutationSamples)
		}
	}
}

// Mutation may drive a gene down, but never below the floor a valid genome has.
func TestMakeOffspringGenesClampsAtOne(t *testing.T) {
	parent := Genes{
		Aggression: 1, InitialResources: 1, Metabolism: 1,
		MaxHPGrowth: 1, Offspring: 1, WaterPreference: 1,
	}

	for range mutationSamples {
		for name, v := range parent.makeOffspringGenes().values() {
			if v < 1 {
				t.Fatalf("gene %q mutated to %d, below the floor of 1", name, v)
			}
		}
	}
}

// The parent reproduces many times; its own genome must not drift.
func TestMakeOffspringGenesLeavesParentAlone(t *testing.T) {
	parent := Genes{
		Aggression: 5, InitialResources: 5, Metabolism: 5,
		MaxHPGrowth: 5, Offspring: 5, WaterPreference: 5,
	}
	want := parent

	for range mutationSamples {
		parent.makeOffspringGenes()
	}

	if parent != want {
		t.Fatalf("parent genome drifted: got %+v, want %+v", parent, want)
	}
}

func TestBaseResourceCost(t *testing.T) {
	baseGenes := Genes{
		Aggression:       1,
		Metabolism:       1,
		InitialResources: 3,
		Offspring:        1,
		WaterPreference:  4,
	}

	t.Run("Cost increases with metabolism", func(t *testing.T) {
		lastCost := 0.0
		lastMetabolism := 0
		for i := minGeneOnJoin("metabolism"); i <= maxGeneOnJoin("metabolism"); i++ {
			genes := baseGenes
			genes.Metabolism = i

			got := genes.baseResourceCost()
			if got < 0 {
				t.Errorf("Cost %f was negative for genes %+v", got, genes)
			}

			if got <= lastCost {
				t.Errorf("Cost %f did not increase with metabolism %d, lastCost %f, lastMetabolism %d", got, i, lastCost, lastMetabolism)
			}

			lastCost = got
			lastMetabolism = i
		}
	})

	t.Run("Cost increases with aggression", func(t *testing.T) {
		lastCost := 0.0
		lastAggr := 0
		for i := minGeneOnJoin("aggression"); i <= maxGeneOnJoin("aggression"); i++ {
			genes := baseGenes
			genes.Aggression = i

			got := genes.baseResourceCost()
			if got < 0 {
				t.Errorf("Cost %f was negative for genes %+v", got, genes)
			}

			if got <= lastCost {
				t.Errorf("Cost %f did not increase with metabolism %d, lastCost %f, lastMetabolism %d", got, i, lastCost, lastAggr)
			}

			lastCost = got
			lastAggr = i
		}
	})

	t.Run("Cost increases faster for metabolism than aggression", func(t *testing.T) {
		genes := baseGenes

		for _, i := range []int{1, 4, 8} {
			genes.Metabolism = i
			genes.Aggression = i

			genes.Metabolism++
			metabolismCost := genes.baseResourceCost()
			genes.Metabolism--
			genes.Aggression++
			aggressionCost := genes.baseResourceCost()
			genes.Aggression--
			if metabolismCost <= aggressionCost {
				t.Fatalf("Cost does not increase faster for metabolism than aggression at %+v", genes)
			}
		}
	})

	t.Run("Cost decreases as maxHPGrowth rises", func(t *testing.T) {
		genes := baseGenes
		genes.Metabolism = 8

		lastCost := 0.0
		for _, hp := range []int{1, 5, 10, 15, 20} {
			genes.MaxHPGrowth = hp
			got := genes.baseResourceCost()
			if lastCost != 0 && got >= lastCost {
				t.Errorf("Cost %f did not decrease with maxHPGrowth %d, lastCost %f", got, hp, lastCost)
			}
			lastCost = got
		}

		genes.MaxHPGrowth = 20
		want := 8*0.5 + float64(genes.Aggression)*0.2
		if got := genes.baseResourceCost(); !floatsClose(got, want) {
			t.Errorf("Cost at maxHPGrowth 20 was %f, want %f (half metabolism)", got, want)
		}
	})

	t.Run("Max metabolism and min aggression cannot survive on one tile with max resources", func(t *testing.T) {
		genes := baseGenes
		genes.Aggression = minGeneOnJoin("aggression")
		genes.Metabolism = maxGeneOnJoin("aggression")
		got := genes.baseResourceCost()
		if got < MaxResource {
			t.Errorf("baseResourceCost %f was less than MaxResource for genes %+v", got, genes)
		}
	})

	t.Run("Minimum metabolism and aggression survives on very low resources", func(t *testing.T) {
		poorResourceShare := MinResource + 0.05*(MaxResource-MinResource)
		genes := baseGenes
		genes.Metabolism = minGeneOnJoin("metabolism")
		genes.Aggression = minGeneOnJoin("aggression")
		got := genes.baseResourceCost()
		if got >= poorResourceShare {
			t.Errorf("min metabolism / min aggression costs %f but should cost < %f, genes %+v", got, poorResourceShare, genes)
		}
	})
}

func floatsClose(a, b float64) bool {
	const epsilon = 1e-9
	diff := a - b
	if diff < 0 {
		diff = -diff
	}
	return diff <= epsilon
}

func TestCurrentMaxHP(t *testing.T) {
	baseGenes := Genes{
		Aggression:       1,
		Metabolism:       1,
		InitialResources: 1,
		Offspring:        1,
		WaterPreference:  1,
		MaxHPGrowth:      1,
	}

	t.Run("Current max HP is positive, increasing, and at most max HP", func(t *testing.T) {
		genes := baseGenes
		for _, maxHPGrowth := range []int{1, 5, 10, 15, 25, 40, 50} {
			lastHP := -1.0
			lastGrowth := -1.0
			genes.MaxHPGrowth = maxHPGrowth
			for growth := 0.0; growth <= 1.0; growth += 0.1 {
				got := genes.currentMaxHP(growth)
				if got <= 0 {
					t.Fatalf("currentMaxHP(%f) = %f for genes %+v, want > 0", growth, got, genes)
				}

				if got <= lastHP {
					t.Fatalf("currentMaxHP(%f) = %f, want > currentMaxHP(%f) = %f, genes %+v", growth, got, lastGrowth, lastHP, genes)
				}

				if got > genes.maxHP() {
					t.Fatalf("currentMaxHP(%f) = %f for genes %+v, want <= MaxHP %f", growth, got, genes.MaxHPGrowth, genes.maxHP())
				}

				lastHP = got
				lastGrowth = growth
			}
		}
	})

	t.Run("Max HP gains decrease as growth approaches adulthood", func(t *testing.T) {
		genes := baseGenes
		for _, maxHP := range []int{1, 5, 10, 15, 25, 40, 50} {
			genes.MaxHPGrowth = maxHP

			earlyGain := genes.currentMaxHP(0.2) - genes.currentMaxHP(0.1)
			lateGain := genes.currentMaxHP(0.9) - genes.currentMaxHP(0.8)

			if earlyGain <= 0 {
				t.Fatalf("early HP gain was not positive: %f for genes %+v", earlyGain, genes)
			}

			if lateGain <= 0 {
				t.Fatalf("late HP gain was not positive: %f for genes %+v", lateGain, genes)
			}

			if earlyGain <= lateGain {
				t.Fatalf("currentMaxHP should grow faster early and taper late; early gain %f, late gain %f, genes %+v", earlyGain, lateGain, genes)
			}
		}
	})

	t.Run("Full growth results in max HP", func(t *testing.T) {
		genes := baseGenes
		for _, maxHPGrowth := range []int{1, 5, 10, 15, 25, 40, 50} {
			genes.MaxHPGrowth = maxHPGrowth
			got := genes.currentMaxHP(1.0)

			if !floatsClose(got, genes.maxHP()) {
				t.Fatalf("currentMaxHP %f should be equal to max HP %f for genes %+v", got, genes.maxHP(), genes)
			}
		}
	})
}

func TestReproductionCost(t *testing.T) {
	baseGenes := Genes{
		Aggression:       1,
		Metabolism:       1,
		InitialResources: 1,
		Offspring:        1,
		WaterPreference:  1,
		MaxHPGrowth:      50,
	}

	t.Run("Nutrition", func(t *testing.T) {
		lastCost := 0.0
		for initialResources := minGeneOnJoin("initialResources"); initialResources <= maxGeneOnJoin("initialResources"); initialResources++ {
			genes := baseGenes
			genes.InitialResources = initialResources
			genes.Offspring = minGeneOnJoin("offspring")

			got := genes.getReproductionCost().Nutrition

			if got <= 0 {
				t.Fatalf("nutrition reproduction cost %f was not positive for genes %+v", got, genes)
			}

			if got <= lastCost {
				t.Fatalf("nutrition reproduction cost %f did not increase with InitialResources %d, previous cost %f, genes %+v", got, initialResources, lastCost, genes)
			}

			lastCost = got
		}

		lastCost = 0.0
		for offspring := minGeneOnJoin("offspring"); offspring <= maxGeneOnJoin("offspring"); offspring++ {
			genes := baseGenes
			genes.InitialResources = minGeneOnJoin("initialResources")
			genes.Offspring = offspring

			got := genes.getReproductionCost().Nutrition

			if got <= 0 {
				t.Fatalf("nutrition reproduction cost %f was not positive for genes %+v", got, genes)
			}

			if got <= lastCost {
				t.Fatalf("nutrition reproduction cost %f did not increase with Offspring %d, previous cost %f, genes %+v", got, offspring, lastCost, genes)
			}

			lastCost = got
		}
	})

	t.Run("Water", func(t *testing.T) {
		lastCost := 0.0
		for initialResources := minGeneOnJoin("initialResources"); initialResources <= maxGeneOnJoin("initialResources"); initialResources++ {
			genes := baseGenes
			genes.InitialResources = initialResources
			genes.Offspring = minGeneOnJoin("offspring")

			got := genes.getReproductionCost().Water

			if got <= 0 {
				t.Fatalf("water reproduction cost %f was not positive for genes %+v", got, genes)
			}

			if got <= lastCost {
				t.Fatalf("water reproduction cost %f did not increase with InitialResources %d, previous cost %f, genes %+v", got, initialResources, lastCost, genes)
			}

			lastCost = got
		}

		lastCost = 0.0
		for offspring := minGeneOnJoin("offspring"); offspring <= maxGeneOnJoin("offspring"); offspring++ {
			genes := baseGenes
			genes.InitialResources = minGeneOnJoin("initialResources")
			genes.Offspring = offspring

			got := genes.getReproductionCost().Water

			if got <= 0 {
				t.Fatalf("water reproduction cost %f was not positive for genes %+v", got, genes)
			}

			if got <= lastCost {
				t.Fatalf("water reproduction cost %f did not increase with Offspring %d, previous cost %f, genes %+v", got, offspring, lastCost, genes)
			}

			lastCost = got
		}
	})

	t.Run("HP", func(t *testing.T) {
		lastCost := 0.0
		lastInvestmentShare := 0.0
		for _, tc := range []struct {
			initialResources int
			offspring        int
		}{
			{initialResources: 1, offspring: 1},
			{initialResources: 2, offspring: 1},
			{initialResources: 2, offspring: 2},
			{initialResources: 4, offspring: 2},
		} {
			genes := baseGenes
			genes.InitialResources = tc.initialResources
			genes.Offspring = tc.offspring

			investmentShare := float64(tc.initialResources*tc.offspring) / MaxResource
			got := genes.getReproductionCost().HP

			if got <= 0 {
				t.Fatalf("HP reproduction cost %f was not positive for genes %+v", got, genes)
			}

			if investmentShare > lastInvestmentShare && got <= lastCost {
				t.Fatalf("HP reproduction cost should increase with initialResources * offspring / MaxResource; got %f for share %f, previous cost %f for share %f, genes %+v", got, investmentShare, lastCost, lastInvestmentShare, genes)
			}

			lastCost = got
			lastInvestmentShare = investmentShare
		}
	})
}
