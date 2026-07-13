package main

import "testing"

func TestUsableResource(t *testing.T) {
	testGenes := []Genes{
		{Metabolism: 6},
		{Metabolism: 2},
		{Metabolism: 3},
		{Metabolism: 9},
	}

	for _, genes := range testGenes {
		o := Org{Genes: genes}
		for share := 0.0; share <= 10.0; share += 0.5 {
			got := o.getUsableResource(share)
			if got < 0.0 {
				t.Fatalf("Usable resource %f was negative for genes %+v, share %f", got, genes, share)
			}

			if got > share {
				t.Fatalf("Usable resource %f for genes %+v exceeded share %f", got, genes, share)
			}

			if got > float64(genes.Metabolism) {
				t.Fatalf("Usable resource %f for share %f exceeded metabolism for genes %+v", got, share, genes)
			}
		}
	}

	t.Run("Extraction cap decreases as maxHPGrowth rises", func(t *testing.T) {
		const share = 100.0
		o := Org{Genes: Genes{Metabolism: 8}}

		lastCap := 0.0
		for _, hp := range []int{1, 5, 10, 15, 20} {
			o.Genes.MaxHPGrowth = hp
			got := o.getUsableResource(share)
			if lastCap != 0 && got >= lastCap {
				t.Errorf("Extraction cap %f did not decrease with maxHPGrowth %d, lastCap %f", got, hp, lastCap)
			}
			lastCap = got
		}

		o.Genes.MaxHPGrowth = 20
		if got := o.getUsableResource(share); !floatsClose(got, 4.0) {
			t.Errorf("Extraction cap at maxHPGrowth 20 was %f, want half of metabolism (4.0)", got)
		}
	})
}

func TestMetabolismDampening(t *testing.T) {
	baseOrg := Org{
		Genes: Genes{
			Aggression:       1,
			Metabolism:       6,
			InitialResources: 3,
			Offspring:        1,
			WaterPreference:  4,
		},
		Nutrition: MaxResource,
		Water:     MaxResource,
	}
	tileWater := float64(baseOrg.Genes.WaterPreference) // no water stress

	t.Run("Growth and fertility decrease as maxHPGrowth rises", func(t *testing.T) {
		lastGrowth := 0.0
		lastFertility := 0.0
		for _, hp := range []int{1, 5, 10, 15, 20} {
			o := baseOrg
			o.Genes.MaxHPGrowth = hp

			dGrowth := o.getDeltaGrowth(tileWater)
			dFertility := o.getDeltaFertility()
			if lastGrowth != 0 && dGrowth >= lastGrowth {
				t.Errorf("Delta growth %f did not decrease with maxHPGrowth %d, last %f", dGrowth, hp, lastGrowth)
			}
			if lastFertility != 0 && dFertility >= lastFertility {
				t.Errorf("Delta fertility %f did not decrease with maxHPGrowth %d, last %f", dFertility, hp, lastFertility)
			}
			lastGrowth = dGrowth
			lastFertility = dFertility
		}
	})

	t.Run("Healing uses the undampened metabolism rate", func(t *testing.T) {
		tile := Resources{Nutrition: MaxResource, Water: tileWater}
		for _, hp := range []int{1, 10, 20} {
			o := baseOrg
			o.Genes.MaxHPGrowth = hp

			hpStep := min(20.0, max(0.25, float64(hp)/40.0))
			want := o.getResourceBonus(hpStep * o.metabolismRate())
			if got := o.getDeltaHP(tile); !floatsClose(got, want) {
				t.Errorf("Delta HP %f at maxHPGrowth %d, want undampened %f", got, hp, want)
			}
		}
	})
}
