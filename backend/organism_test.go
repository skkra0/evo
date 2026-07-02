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
}
