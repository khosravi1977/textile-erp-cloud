package main

import (
	"fmt"
	"math"
)

type salonStockCheck struct {
	Allowed   bool
	Required  float64
	Available float64
	Deficit   float64
}

func finiteSalonNumber(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func salonMaterialRequirements(weight, warpPercent, weftPercent float64) (float64, float64, bool) {
	if !finiteSalonNumber(weight) || !finiteSalonNumber(warpPercent) || !finiteSalonNumber(weftPercent) || weight <= 0 || warpPercent <= 0 || weftPercent <= 0 || !formulaIsValid(warpPercent, weftPercent) {
		return 0, 0, false
	}
	return weight * warpPercent / 100, weight * weftPercent / 100, true
}

func decideSalonStock(required, available float64, priorUsage, tolerance float64) salonStockCheck {
	result := salonStockCheck{Required: required, Available: available}
	if !finiteSalonNumber(required) || !finiteSalonNumber(available) || !finiteSalonNumber(priorUsage) || required < 0 || available < 0 || priorUsage < 0 {
		return result
	}
	result.Deficit = math.Max(0, required-available)
	result.Allowed = required <= available+tolerance && (priorUsage > salonWeftEpsilon || available > salonWeftEpsilon)
	return result
}

func salonStockDeficitMessage(material string, check salonStockCheck) string {
	return fmt.Sprintf("مانده %s کافی نیست؛ نیاز %.3f، مانده قابل استفاده %.3f، کسری %.3f کیلوگرم", material, check.Required, check.Available, check.Deficit)
}
