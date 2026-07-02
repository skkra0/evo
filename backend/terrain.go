package main

import "math/rand/v2"

const MinResource = 1
const MaxResource = 10

const noisePeriod = 6
const frequency = 0.12

type Resources struct {
	Nutrition float64 `json:"nutrition"`
	Water     float64 `json:"water"`
}

func lerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

type Noise2D struct {
	values    [][]float64
	frequency float64
}

func (n Noise2D) eval(x, y float64) float64 {
	x, y = x*n.frequency, y*n.frequency

	tx := x - float64(int(x))
	ty := y - float64(int(y))

	x0, y0 := int(x)%len(n.values), int(y)%len(n.values[0])
	x1, y1 := (x0+1)%len(n.values), (y0+1)%len(n.values[0])

	rx0 := lerp(n.values[y0][x0], n.values[y0][x1], tx)
	rx1 := lerp(n.values[y1][x0], n.values[y1][x1], tx)

	return lerp(rx0, rx1, ty)
}

func generateNoise() Noise2D {
	noise := Noise2D{values: make([][]float64, noisePeriod), frequency: frequency}
	for i := range noisePeriod {
		noise.values[i] = make([]float64, noisePeriod)
		for j := range noisePeriod {
			noise.values[i][j] = rand.Float64()
		}
	}
	return noise
}

func generateResources(w int, l int) [][]Resources {
	nutr, water := generateNoise(), generateNoise()
	resources := make([][]Resources, l)
	for i := range l {
		resources[i] = make([]Resources, w)
		for j := range w {
			resources[i][j] = Resources{
				Nutrition: nutr.eval(float64(j), float64(i))*float64(MaxResource-MinResource+1) + float64(MinResource),
				Water:     water.eval(float64(j), float64(i))*float64(MaxResource-MinResource+1) + float64(MinResource),
			}
		}
	}
	return resources
}
