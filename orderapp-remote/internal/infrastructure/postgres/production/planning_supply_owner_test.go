package production

import (
	app "orderapp/internal/application/production"
	domain "orderapp/internal/domain/production"
	"testing"
)

func TestReservedRoastOnlyChecksOwnersInTheScheduledPlan(t *testing.T) {
	green := domain.ManufacturingItemRef{Type: "material", ID: 166, Name: "生豆 A", Unit: "kg"}
	roast := domain.ManufacturingItemRef{Type: "product", ID: 1157, BomSpecID: 466, Name: "熟豆 A", Unit: "kg"}
	claimedRoast := roast
	claimedRoast.Scope = "processing:21:material:167:input"
	powder := domain.ManufacturingItemRef{Type: "material", ID: 167, Name: "粉 A", Unit: "kg", Scope: "processing:21:material:167"}
	drip := domain.ManufacturingItemRef{Type: "product", ID: 1158, BomSpecID: 467, Name: "挂耳", Unit: "袋", Scope: "root:21"}
	boms := []domain.ManufacturingBOM{
		{VersionID: 1, Output: roast, OutputQty: 10, Components: []domain.ManufacturingBOMComponent{{Item: green, Qty: 11.765}}},
		{VersionID: 2, Output: powder, OutputQty: 9.8, Components: []domain.ManufacturingBOMComponent{{Item: claimedRoast, Qty: 10}}},
		{VersionID: 3, Output: drip, OutputQty: 980, Components: []domain.ManufacturingBOMComponent{{Item: powder, Qty: 9.8}}},
	}
	plan, err := domain.BuildMultilevelManufacturingPlanWithSupply([]domain.ManufacturingDemand{{Item: drip, Qty: 980}}, boms, nil, map[string]float64{claimedRoast.Key(): 10})
	if err != nil {
		t.Fatal(err)
	}
	e := manufacturingExpansion{Plan: plan, Roots: map[string]app.ProductionPlanItem{drip.Key(): {CustomerID: 310}}, Owners: map[string]int64{green.Key(): 310, claimedRoast.Key(): 310, powder.Key(): 310}}
	if err := validateManufacturingPlanOwners(e); err != nil {
		t.Fatalf("reserved roast requires only the grinding and drip plan: %v", err)
	}
	e.Owners[claimedRoast.Key()] = 311
	if err := validateManufacturingPlanOwners(e); err == nil {
		t.Fatal("the actual reserved material of another customer must be rejected")
	}
}
