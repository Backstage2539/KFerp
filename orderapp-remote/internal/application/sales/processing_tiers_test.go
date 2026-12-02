package sales

import "testing"

func TestProcessingServiceTierPricesAllUnitsOfOneWorkOrder(t *testing.T) {
	rules := []OutsourceTemplateRule{
		{Name: "烘焙", Basis: BillingBasisActualInputKG, ProcessingRulePricing: ProcessingRulePricing{OperationID: 8, BillingUnit: "kg", Tiers: []ProcessingTier{{0, 12}, {10, 10}}}},
		{Name: "挂耳", Basis: BillingBasisActualUnits, ProcessingRulePricing: ProcessingRulePricing{OperationID: 9, BillingUnit: "袋", Tiers: []ProcessingTier{{0, .8}, {100, .7}}}},
	}
	metrics := ProcessingBillingMetrics{Operations: map[int64]ProcessingOperationMeasure{8: {InputKG: 12}}}
	lines, total, err := CalculateProcessingBillingLines(metrics, rules)
	if err != nil || len(lines) != 1 || total != 120 || lines[0].TierMinQuantity != 10 {
		t.Fatalf("lines=%+v total=%v err=%v", lines, total, err)
	}
	for _, tc := range []struct{ qty, want float64 }{{9.5, 114}, {10, 100}} {
		metrics.Operations[8] = ProcessingOperationMeasure{InputKG: tc.qty}
		_, total, err = CalculateProcessingBillingLines(metrics, rules)
		if err != nil || total != tc.want {
			t.Fatalf("%v got %v %v", tc, total, err)
		}
	}
	metrics.Operations = map[int64]ProcessingOperationMeasure{9: {OutputQty: 12, OutputUnit: "盒"}}
	metrics.BagsPerBox = 10
	lines, total, err = CalculateProcessingBillingLines(metrics, rules)
	if err != nil || len(lines) != 1 || total != 84 || lines[0].BaseQuantity != 120 {
		t.Fatalf("converted=%v %v %v", lines, total, err)
	}
	metrics.BagsPerBox = 0
	if _, _, err = CalculateProcessingBillingLines(metrics, rules); err == nil {
		t.Fatal("missing conversion accepted")
	}
}
func TestProcessingTierRejectsAmbiguousOrMissingThresholds(t *testing.T) {
	for _, tiers := range [][]ProcessingTier{{{1, 2}}, {{0, 1}, {0, 2}}, {{0, -1}}, {{0, 2}, {.5, 2}}} {
		r := ProcessingRulePricing{BillingUnit: "袋", Tiers: tiers, OperationID: 3}
		if err := r.Validate(BillingBasisActualUnits); err == nil {
			t.Fatalf("accepted %v", tiers)
		}
	}
}
