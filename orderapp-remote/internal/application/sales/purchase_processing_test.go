package sales

import "testing"

func TestPurchaseProcessingByInput(t *testing.T) {
	r := PurchaseProcessingRoute{SourceGrams: 454, DripGrams: 10, GroundPerBean: 1, PowderPerBag: 10, DripOperationID: 5}
	rule := OutsourceTemplateRule{Basis: BillingBasisActualUnits, FeeType: "processing", Name: "制袋", ProcessingRulePricing: ProcessingRulePricing{OperationID: 5, BillingUnit: "袋", Tiers: []ProcessingTier{{0, 1.2}, {300, 1}}}}
	for _, c := range []struct{ buy, part, remain, bags, grams int64 }{{10, 2, 8, 90, 908}, {10, 10, 0, 454, 4540}} {
		q, err := r.Estimate(c.buy, c.part)
		if err != nil || q.WholeUnits != c.remain || q.Bags != c.bags || q.InputGrams != c.grams {
			t.Fatalf("estimate=%+v err=%v", q, err)
		}
	}
	r.GroundPerBean = 0.98
	q, err := r.Estimate(10, 2)
	if err != nil || q.Bags != 88 {
		t.Fatalf("loss estimate=%+v err=%v", q, err)
	}
	_, total, err := r.ProcessingCharges(q.Bags, []OutsourceTemplateRule{rule}, nil)
	if err != nil || total != 105.60 {
		t.Fatalf("88 bags fee %v err=%v", total, err)
	}
	_, total, err = r.ProcessingCharges(300, []OutsourceTemplateRule{rule}, nil)
	if err != nil || total != 300 {
		t.Fatalf("tier crossing: %v %v", total, err)
	}
	if _, err = r.Estimate(1, 2); err == nil {
		t.Fatal("accepted excessive input")
	}
}
