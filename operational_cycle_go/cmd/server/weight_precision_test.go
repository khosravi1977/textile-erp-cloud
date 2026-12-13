package main

import (
	"math"
	"testing"
)

func TestRoundKilogramToHundredth(t *testing.T) {
	cases := []struct { name string; in, want float64 }{
		{"long fractional", 62.936800000000006, 62.94},
		{"below half hundredth", 0.004, 0},
		{"half hundredth rounds up", 0.005, 0.01},
		{"exact hundredth", 0.01, 0.01},
		{"negative movement", -1.236, -1.24},
	}
	for _, tc := range cases { t.Run(tc.name, func(t *testing.T) {
		if got := roundKilogram(tc.in); math.Abs(got-tc.want) > 1e-9 {
			t.Fatalf("roundKilogram(%v) = %.8f, want %.8f", tc.in, got, tc.want)
		}
	}) }
}

func TestSalonWeightToleranceIsInclusiveAtOneHundredth(t *testing.T) {
	if salonWeightToleranceKg != 0.01 { t.Fatalf("tolerance = %.4f kg, want 0.01 kg", salonWeightToleranceKg) }
	if 0.01 > salonWeightToleranceKg { t.Fatal("exactly 0.01 kg must be accepted") }
	if 0.010001 <= salonWeightToleranceKg { t.Fatal("amounts greater than 0.01 kg must not be accepted") }
}
