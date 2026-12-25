package production

import "testing"

func TestRoastBatchPlanRejectsPartialSelection(t *testing.T) {
	plan := RoastBatchPlan{RequestID: 42, CustomerID: 5, InputG: 4000, RoastedG: 3200, RoastMaterialID: 100, RoastOperationID: 9, Nodes: []RoastBatchNode{
		{RequestItemID: 10, OutputType: "material", OutputID: 100, BomVersionID: 7, Qty: 3200, Unit: "g"},
		{RequestItemID: 10, OutputType: "product", OutputID: 1, BomVersionID: 3, Qty: 2, Unit: "袋"},
		{RequestItemID: 11, OutputType: "product", OutputID: 2, BomVersionID: 4, Qty: 220, Unit: "袋"},
	}}
	if err := plan.checkSelection(map[int64]bool{10: true}); err == nil {
		t.Error("accepted incomplete processing request")
	}
	if err := plan.checkSelection(map[int64]bool{10: true, 11: true}); err != nil {
		t.Fatal(err)
	}
}
