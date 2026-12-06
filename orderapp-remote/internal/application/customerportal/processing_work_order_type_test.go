package customerportal

import "testing"

func TestProcessingWorkOrderTypeCommandHasOneAuthoritativeTarget(t *testing.T) {
	base := CreateProcessingRequestCommand{ProcessingWorkOrderInput: ProcessingWorkOrderInput{WorkOrderTypeID: 3, TypeVersionID: 5, Qty: 10, StockSource: &ProcessingStockSource{InventoryType: "green_bean", ItemID: 7}}}
	if err := normalizeProcessingTarget(&base); err != nil {
		t.Fatal(err)
	}
	for _, edit := range []func(*CreateProcessingRequestCommand){
		func(c *CreateProcessingRequestCommand) { c.TypeVersionID = 0 },
		func(c *CreateProcessingRequestCommand) { c.Qty = 0 },
		func(c *CreateProcessingRequestCommand) { c.StockSource = nil },
		func(c *CreateProcessingRequestCommand) {
			c.Items = []ProcessingRequestItemCommand{{ProductID: 9, Qty: 4, SpecG: 250}}
		},
		func(c *CreateProcessingRequestCommand) { c.WorkOrderTypeID = 0 },
	} {
		cmd := base
		edit(&cmd)
		if normalizeProcessingTarget(&cmd) == nil {
			t.Errorf("accepted invalid target: %+v", cmd)
		}
	}
}

func TestHistoricalWorkOrderScopeHonorsCurrentSettlement(t *testing.T) {
	none := func(string) bool { return false }
	if len(HistorySections(none, true)) != 2 || len(HistorySections(none)) != 0 {
		t.Fatal("archive should expose only owned production and operations")
	}
	sections := HistorySections(func(k string) bool { return k == CapabilitySettlement }, true)
	if len(sections) != 4 || sections[2] != "fees" || sections[3] != "bills" {
		t.Fatalf("archived fees: %v", sections)
	}
}
