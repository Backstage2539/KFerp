package production

import (
	"context"
	"fmt"
	"testing"

	app "orderapp/internal/application/production"
)

func TestProcessingDemandTracksExactRequestItem(t *testing.T) {
	pool, schema := newProductionTestDB(t)
	ctx := context.Background()
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE")
		pool.Close()
	})
	mustExecProductionSQL(t, ctx, pool, fmt.Sprintf(`
 CREATE TABLE %[1]s.production_plans(id bigint PRIMARY KEY, plan_no text, status text);
 CREATE TABLE %[1]s.production_plan_items(id bigint PRIMARY KEY, production_plan_id bigint, processing_request_item_id bigint, replan_status text);
 CREATE TABLE %[1]s.work_orders(id bigint PRIMARY KEY, production_plan_id bigint, production_plan_item_id bigint, processing_request_item_id bigint, work_order_no text, status text);
 INSERT INTO %[1]s.production_plans VALUES
  (41,'P41','submitted'),(42,'P42','draft'),(43,'P43','cancelled'),(44,'P44','stopped'),(45,'P45','completed');
 INSERT INTO %[1]s.production_plan_items VALUES
  (100,41,2,'active'),(101,42,2,'active'),(102,42,3,'active'),(103,43,4,'active'),
  (104,44,5,'active'),(105,42,6,'withdrawn'),(106,41,7,'active'),(107,45,8,'active');
 INSERT INTO %[1]s.work_orders VALUES
  (186,41,100,2,'W186','released'),(187,43,103,4,'W187','cancelled'),(188,44,104,5,'W188','stopped'),
  (189,41,106,7,'W189','cancelled'),(190,45,107,8,'W190','completed'),(191,0,0,9,'W191','running');
 `, schema))
	// These are different lines of the same processing request and the same
	// BOM specification. No sales order line or legacy gram identity exists.
	input := []UnprodNeedRow{}
	for id := int64(1); id <= 9; id++ {
		input = append(input, UnprodNeedRow{
			ProductID: 20, BomSpecID: 81, BomVariantID: 90, InventoryUnit: "袋",
			ProcessingRequestItemID: id, OrderNos: "PJ-1", DemandSource: "customer_processing",
			SalesSpecSnapshotJSON: fmt.Sprintf(`{"processing_request_item_id":%d}`, id),
			SalesSpecCount:        645, NeedInventoryQty: 645, GapInventoryQty: 645, GapSalesSpecCount: 645,
		})
	}
	repo := NewRepository(pool, schema)
	split, err := repo.splitUnproducedNeedsByProductionPlan(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	rows := unprodRowsToApp(split)
	if err := repo.attachProductionDemandStatuses(ctx, rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(input) {
		t.Fatalf("got %d processing demands, want %d", len(rows), len(input))
	}
	planned := map[int64]productionDemandPlanState{
		2: {Status: "in_production", ProductionPlanID: 41, ProductionPlanNo: "P41", WorkOrderID: 186, WorkOrderNo: "W186"},
		3: {Status: "in_production", ProductionPlanID: 42, ProductionPlanNo: "P42"},
		8: {Status: "completed", ProductionPlanID: 45, ProductionPlanNo: "P45", WorkOrderID: 190, WorkOrderNo: "W190"},
		9: {Status: "in_production", WorkOrderID: 191, WorkOrderNo: "W191"},
	}
	for _, row := range rows {
		id := row.ProcessingRequestItemID
		selection := selectedProductionPlanStartNeeds(rows, map[string]bool{row.SelectionID: true})
		if want, ok := planned[id]; ok {
			got := productionDemandPlanState{Status: row.DemandStatus, ProductionPlanID: row.ProductionPlanID, ProductionPlanNo: row.ProductionPlanNo, WorkOrderID: row.WorkOrderID, WorkOrderNo: row.WorkOrderNo}
			if got != want || row.NeedInventoryQty != 645 || row.GapInventoryQty != 0 || row.GapSalesSpecCount != 0 || row.DemandSelectable || len(selection) != 0 {
				t.Errorf("request item %d: got %+v gap %g selected %d, want %+v without a gap or selection", id, got, row.GapInventoryQty, len(selection), want)
			}
		} else if !row.DemandSelectable || row.DemandStatus != "unplanned" || row.GapInventoryQty != 645 || len(selection) != 1 || selection[0].ProcessingRequestItemID != id {
			t.Errorf("unplanned request item %d should remain independently selectable: %+v", id, row)
		}
	}
	others, err := activeProcessingPlanStates(ctx, pool, schema, []int64{1, 2, 3}, 42)
	if err != nil || len(others) != 1 || others[2] != planned[2] {
		t.Fatalf("excluding P42 should only leave the released work order in P41: %+v %v", others, err)
	}
}

func TestProcessingDemandKeepsOwnStatusAlongsideLegacyDripSales(t *testing.T) {
	processing := app.UnprodNeedRow{ProductID: 20, SpecG: 10, OrderNos: "PJ-1", ProcessingRequestItemID: 2, ProductionPlanID: 41, DemandStatus: "in_production"}
	sale := app.UnprodNeedRow{ProductID: 20, SpecG: 10, OrderNos: "SO-1", GapG: 300}
	rows := mergeDripPlanRows([]app.UnprodNeedRow{processing}, []app.UnprodNeedRow{sale})
	if len(rows) != 2 || rows[0].OrderNos != "SO-1" || rows[1].ProcessingRequestItemID != 2 || rows[1].ProductionPlanID != 41 || rows[1].DemandStatus != "in_production" {
		t.Fatalf("same-spec drip sale must not replace a processing request: %+v", rows)
	}
}
