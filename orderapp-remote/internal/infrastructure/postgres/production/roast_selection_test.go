package production

import (
	"context"
	"fmt"
	"testing"

	app "orderapp/internal/application/production"
	pgm "orderapp/internal/infrastructure/postgres/manufacturing"
)

func TestRoastSelectionCoverage(t *testing.T) {
	type split = app.ProductionPlanOperationSplit
	item := app.ProductionPlanItem{
		ProcessSnapshotJSON:   `{"operations":[{"seq":1,"operation_id":5,"operation":"烘焙"}]}`,
		SalesSpecSnapshotJSON: `{"roast_input_g":4000,"roast_operation_id":5,"roast_custom":true}`,
	}
	qty := 4.0
	row := split{OperationSeq: 1, SchedulingMode: "batch", BatchSizeQty: qty, BatchSizeUnit: "kg", PlannedQty: qty, PlannedQtyG: 4000, PlannedBatchCount: 1, CustomBatchSizeQty: &qty}
	check := func(rows ...split) error { return validateProductionPlanOperationSplitCoverage(item, rows) }
	if err := check(row); err != nil {
		t.Fatal("custom weight equal to a preset is still custom", err)
	}
	if check(row, row) == nil {
		t.Fatal("duplicate batch")
	}
	preset := row
	preset.CustomBatchSizeQty = nil
	if check(preset) == nil || check(preset, row) == nil {
		t.Fatal("custom replaced by, or combined with, preset")
	}
	half := row
	halfQty := 2.0
	half.BatchSizeQty, half.PlannedQty, half.PlannedQtyG, half.CustomBatchSizeQty = halfQty, halfQty, 2000, &halfQty
	if check(half) == nil || check(half, half) == nil {
		t.Fatal("changed or split custom weight")
	}
	row.CustomBatchSizeQty = &halfQty
	if check(row) == nil {
		t.Fatal("mismatched custom quantity")
	}
}

func TestRoastSelectionPostgres(t *testing.T) {
	ctx := context.Background()
	db, schema := newProductionTestDB(t)
	defer db.Close()
	defer db.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE")
	if err := pgm.EnsureSchema(ctx, db, schema); err != nil {
		t.Fatal(err)
	}
	if err := EnsureSchema(ctx, db, schema); err != nil {
		t.Fatal(err)
	}
	mustExecProductionSQL(t, ctx, db, fmt.Sprintf(`
 CREATE TABLE %[1]s.company_employees(id bigint,name text,active boolean);
 INSERT INTO %[1]s.manufacturing_operations(id,name) VALUES(5,'烘焙');
 INSERT INTO %[1]s.manufacturing_workstations(id,name) VALUES(1,'烘焙机');
 INSERT INTO %[1]s.manufacturing_workstation_operations(workstation_id,operation_id) VALUES(1,5);
 INSERT INTO %[1]s.manufacturing_workstation_capacities(id,workstation_id,batch_size_qty,batch_size_unit,scheduling_mode) VALUES(11,1,4,'kg','batch'),(12,1,3,'kg','batch');
 INSERT INTO %[1]s.production_plan_items(id,production_plan_id,planned_g,planned_output_g,process_route_snapshot_json,sales_spec_snapshot_json)
 VALUES(8,15,3501,2800,'{"operations":[{"seq":1,"operation_id":5,"operation":"烘焙"}]}','{"roast_operation_id":5,"roast_input_g":3501,"roast_custom":true}');
 INSERT INTO %[1]s.work_orders(id,work_order_no,production_plan_id,production_plan_item_id,planned_g,planned_output_g,output_unit,inventory_unit) VALUES (9,'ROAST-820',15,8,3501,2800,'kg','kg');`, schema))
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	custom := app.ProductionPlanOperationSplit{OperationSeq: 1, ProductionPlanItemID: 8, WorkstationCapacityID: 11, PlannedBatchCount: 1}
	qty := 3.501
	custom.CustomBatchSizeQty = &qty
	saved, err := replaceProductionPlanOperationSplitsTx(ctx, tx, schema, 15, []app.ProductionPlanOperationSplit{custom}, false)
	if err != nil {
		t.Fatal("save", err)
	}
	items, err := loadProductionPlanItemsTx(ctx, tx, schema, 15)
	if err != nil || len(items) != 1 {
		t.Fatalf("plan: %v %v", items, err)
	}
	if err := validateProductionPlanOperationSplitCoverage(items[0], saved); err != nil {
		t.Fatal("release", err)
	}
	if err := validateProcessingStationsTx(ctx, tx, schema, items[0], saved); err != nil {
		t.Fatal("capacity", err)
	}
	cards, err := createPendingJobCardsForWorkOrderTx(ctx, tx, schema, 9, items[0].ProcessSnapshotJSON, 0, 3501, 0, saved)
	if err != nil || len(cards) != 1 || cards[0].PlannedInputQty != 3501 {
		t.Fatalf("roast cards: %+v, %v", cards, err)
	}
	if len(saved) != 1 || saved[0].CustomBatchSizeQty == nil || *saved[0].CustomBatchSizeQty != qty {
		t.Fatalf("custom quantity not preserved: %+v", saved)
	}
	custom.WorkstationCapacityID = 12
	saved, err = replaceProductionPlanOperationSplitsTx(ctx, tx, schema, 15, []app.ProductionPlanOperationSplit{custom}, false)
	if err != nil || len(saved) != 1 || saved[0].PlannedQtyG != 3501 {
		t.Fatal("changing base capacity changed custom weight", err)
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.manufacturing_workstation_capacities SET status='inactive' WHERE id=12", schema)); err != nil {
		t.Fatal(err)
	}
	if err = validateProcessingStationsTx(ctx, tx, schema, items[0], saved); err == nil {
		t.Fatal("custom cannot use disabled capacity")
	}
}
