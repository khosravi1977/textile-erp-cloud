package main

import "math"

// roundKilogram normalizes newly calculated operational yarn/beam movements to 0.01 kg.
// Historical rows are not rewritten.
func roundKilogram(weight float64) float64 {
	if math.IsNaN(weight) || math.IsInf(weight, 0) { return weight }
	return math.Round(weight*100) / 100
}
