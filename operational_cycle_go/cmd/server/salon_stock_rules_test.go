package main

import (
	"math"
	"strings"
	"testing"
)

func TestDecideSalonStock(t *testing.T) {
	warp, weft, valid := salonMaterialRequirements(20, 40, 60)
	if !valid || warp != 8 || weft != 12 {
		t.Fatalf("requirements = %.2f / %.2f, valid=%v", warp, weft, valid)
	}
	if _, _, valid := salonMaterialRequirements(20, 40, 50); valid {
		t.Fatal("invalid formula was accepted")
	}
	tests := []struct {
		name                       string
		required, available, prior float64
		allowed                    bool
		deficit                    float64
	}{
		{"exact", 8, 8, 0, true, 0},
		{"tolerance", 8.01, 8, 0, true, 0.01},
		{"short", 8.02, 8, 0, false, 0.02},
		{"edit prior usage", 8, 8, 8, true, 0},
		{"no stock", 0, 0, 0, false, 0},
		{"invalid", math.NaN(), 8, 0, false, 0},
	}
	if decideSalonStock(8.0001, 8, 0, salonWeftEpsilon).Allowed {
		t.Fatal("strict warp allowance accepted a material shortfall")
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := decideSalonStock(test.required, test.available, test.prior, salonWeightToleranceKg)
			if got.Allowed != test.allowed || math.Abs(got.Deficit-test.deficit) > salonWeftEpsilon {
				t.Fatalf("decision = %+v", got)
			}
		})
	}
	message := salonStockDeficitMessage("تار", decideSalonStock(8, 7, 0, salonWeightToleranceKg))
	if !strings.Contains(message, "نیاز 8.000") || !strings.Contains(message, "مانده قابل استفاده 7.000") || !strings.Contains(message, "کسری 1.000") {
		t.Fatalf("deficit message = %q", message)
	}
}
