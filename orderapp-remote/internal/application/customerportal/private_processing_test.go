package customerportal

import (
	"encoding/json"
	"testing"
)

func TestPrivateProductWorkOrderCanOmitStockSource(t *testing.T) {
	var cmd CreateProcessingRequestCommand
	if err := json.Unmarshal([]byte(`{"work_order_type_id":12,"type_version_id":34,"product_id":56,"bom_spec_id":78,"qty":50}`), &cmd.ProcessingWorkOrderInput); err != nil {
		t.Fatal(err)
	}
	if err := normalizeProcessingTarget(&cmd); err != nil {
		t.Fatalf("published private product should be accepted without choosing raw material: %v", err)
	}
	cmd.StockSource = &ProcessingStockSource{InventoryType: "green_bean", ItemID: 99}
	if err := normalizeProcessingTarget(&cmd); err == nil {
		t.Fatal("private product accepted a manually substituted ingredient")
	}
}
