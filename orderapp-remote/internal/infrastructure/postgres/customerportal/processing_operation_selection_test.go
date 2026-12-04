package customerportal

import (
	salesapp "orderapp/internal/application/sales"
	"testing"
)

func TestProcessingOperationSelectionFreezesOnlyChosenRouteSteps(t *testing.T) {
	ops := []salesapp.OrderOperationOption{{StepID: 3, OperationID: 8}, {StepID: 6, OperationID: 9}}
	got, err := selectProcessingOperations(ops, []int64{6}, true)
	if err != nil || len(got) != 1 || got[0].OperationID != 9 {
		t.Fatalf("selection = %+v, %v", got, err)
	}
	for _, ids := range [][]int64{nil, {99}, {3, 3}} {
		if _, err := selectProcessingOperations(ops, ids, true); err == nil {
			t.Errorf("accepted invalid selection %v", ids)
		}
	}
	if got, err := selectProcessingOperations(ops, nil, false); err != nil || len(got) != 0 {
		t.Errorf("legacy = %+v, %v", got, err)
	}
}

func TestProcessingRecipeWeightIncludesRoastLossOnce(t *testing.T) {
	row := portalProcessingMaterialSnapshotRow{Unit: "kg", ConsumeUnit: "ratio_pct", RatioPct: 100, MaterialLossRate: 0.15, OutputUnit: "kg", OutputQty: 1}
	grams, units, err := portalProcessingFixedMaterialNeed(row, 10)
	if err != nil || grams != 11765 || units != 0 {
		t.Fatalf("10 kg target at 85%% = %d/%d, %v", grams, units, err)
	}
	row.MaterialLossRate = 0
	grams, _, err = portalProcessingFixedMaterialNeed(row, 10)
	if err != nil || grams != 10000 {
		t.Fatalf("no loss = %d, %v", grams, err)
	}
}

func TestProcessingOperationSelectionAddsOnlyNeededIntermediate(t *testing.T) {
	options := []salesapp.OrderOperationOption{{StepID: 10, OutputType: "product", OutputID: 100}, {StepID: 9, OutputType: "material", OutputID: 99}, {StepID: 8, OutputType: "product", OutputID: 98}}
	got, err := selectProcessingOperationsWithIntermediates(options, []int64{10}, true, map[int64]bool{99: true})
	if err != nil || len(got) != 2 || got[0].StepID != 9 || got[1].StepID != 10 {
		t.Fatalf("drip needs grinding: %+v %v", got, err)
	}
	got, err = selectProcessingOperationsWithIntermediates(options, []int64{10}, true, nil)
	if err != nil || len(got) != 1 {
		t.Fatalf("physical powder: %+v %v", got, err)
	}
	if _, err = selectProcessingOperationsWithIntermediates(options, []int64{10}, true, map[int64]bool{1234: true}); err == nil {
		t.Fatal("unknown intermediate route accepted")
	}
}

func TestProcessingRecipeDripUsesGramsPerBagInKilogramMaterialWarehouse(t *testing.T) {
	row := portalProcessingMaterialSnapshotRow{Unit: "kg", ConsumeUnit: "g_per_bag", QtyPerUnit: 10, OutputUnit: "袋"}
	g, n, err := portalProcessingFixedMaterialNeed(row, 980)
	if err != nil || g != 9800 || n != 0 {
		t.Fatalf("980 drip bags require 9800 grams: %d/%d %v", g, n, err)
	}
}

func TestProcessingBasketSharesOneRoastBetweenDirectAndGroundProjections(t *testing.T) {
	budget := processingPreviewBudget{}
	direct := []processingAvailabilitySource{{SupplierItemID: 77, SupplierUnitFactor: 1000, OwnerType: "virtual", AvailableG: 10000}}
	budget.available(direct, 20, 3, "finished_product", 5000, 0)
	powder := []processingAvailabilitySource{{SupplierItemID: 77, SupplierUnitFactor: 980, OwnerType: "virtual", AvailableG: 9800}}
	budget.available(powder, 99, 0, "material", 9800, 0)
	if powder[0].AvailableG != 4900 {
		t.Fatalf("same confirmed 10kg served twice: %v", powder)
	}
}
