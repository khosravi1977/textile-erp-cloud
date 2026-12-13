package main

import "math"

// roundKilogram rounds newly calculated operational weights to 0.01 kg.
// Existing historical records are deliberately not rewritten.
func roundKilogram(weight float64) float64 {
	if math.IsNaN(weight) || math.IsInf(weight, 0) {
		return weight
	}
	return math.Round(weight*100) / 100
}
