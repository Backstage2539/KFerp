package customerportal

import (
	"math"
	app "orderapp/internal/application/customerportal"
)

// The stock ledger measures kilograms to a gram. Counted products and grams
// must use whole quantities. The supported imperial weight units allow decimals.
func processingQuantityScale(unit string) float64 {
	if portalProcessingWeightUnitGrams(unit) > 1 {
		return 1000
	}
	return 1
}
func validateProcessingQuantity(qty float64, unit string) error {
	scale := processingQuantityScale(unit)
	steps := qty * scale
	if steps < 1 || math.IsNaN(qty) || math.IsInf(qty, 0) || steps >= 1<<53 {
		return app.ProcessingQuantityError("加工数量超出范围")
	}
	if math.Abs(steps-math.Round(steps)) > 1e-8 {
		if scale == 1 {
			return app.ProcessingQuantityError("该规格的数量须为正整数")
		}
		return app.ProcessingQuantityError("重量最多可填三位小数")
	}
	return nil
}
func maxProcessingQuantity(available int64, requested float64, required int64, unit string, rate float64) float64 {
	if available <= 0 || required <= 0 {
		return 0
	}
	scale := processingQuantityScale(unit)
	if rate <= 0 {
		rate = float64(required) / requested
	}
	return math.Floor(float64(available)*scale/rate+1e-8) / scale
}
