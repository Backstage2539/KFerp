package production

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	app "orderapp/internal/application/production"
	pgm "orderapp/internal/infrastructure/postgres/manufacturing"
)

func TestProcessingPieceSplit(t *testing.T) {
	item := app.ProductionPlanItem{InventoryUnit: "袋", OutputType: "product", SalesSpecCount: 120, SalesSpecSnapshotJSON: `{"roast_request_id":1}`, ProcessSnapshotJSON: `{"operations":[{"seq":1,"operation_id":2,"operation":"制袋"}]}`}
	// A pre-existing frozen station rule must not prevent small splits.
	if err := json.Unmarshal([]byte(`{"processing_minimums":[{"workstation_id":1,"operation_id":2,"minimum_qty":100,"unit":"袋"}]}`), &item); err != nil {
		t.Fatal(err)
	}
	row := app.ProductionPlanOperationSplit{OperationSeq: 1, OperationID: 2, WorkstationID: 1, PlannedQty: 1, BatchSizeUnit: "件", SchedulingMode: "quantity"}
	other := row
	other.WorkstationID, other.PlannedQty = 2, 119
	if err := validateProcessingAllocations(item, []app.ProductionPlanOperationSplit{row, other}, true); err != nil {
		t.Fatal(err)
	}
	if validateProcessingAllocations(item, []app.ProductionPlanOperationSplit{row}, true) == nil {
		t.Fatal("short allocation")
	}
	other.PlannedQty = 120
	if validateProcessingAllocations(item, []app.ProductionPlanOperationSplit{row, other}, false) == nil {
		t.Fatal("over allocation")
	}
	for _, q := range []float64{0, -1, 1.5} {
		row.PlannedQty = q
		if validateProcessingAllocations(item, []app.ProductionPlanOperationSplit{row}, false) == nil {
			t.Fatalf("invalid quantity %g", q)
		}
	}
	row.PlannedQty = 120
	row.BatchSizeUnit = "盒"
	if validateProcessingAllocations(item, []app.ProductionPlanOperationSplit{row}, true) == nil {
		t.Fatal("incompatible unit")
	}
	if err := validateProcessingAllocations(app.ProductionPlanItem{}, []app.ProductionPlanOperationSplit{row}, true); err != nil {
		t.Fatal(err)
	}
}

func TestProcessingRoastPresetSplit(t *testing.T) {
	item := app.ProductionPlanItem{PlannedG: 4000, PlannedOutputG: 3200, ProcessSnapshotJSON: `{"operations":[{"seq":1,"operation_id":5,"operation":"烘焙"}]}`, SalesSpecSnapshotJSON: `{"roast_input_g":4000,"roast_operation_id":5}`}
	split := app.ProductionPlanOperationSplit{OperationSeq: 1, SchedulingMode: "batch", BatchSizeQty: 4, BatchSizeUnit: "kg", PlannedQty: 4, PlannedQtyG: 4000, PlannedBatchCount: 1}
	check := func(rows ...app.ProductionPlanOperationSplit) error {
		return validateProductionPlanOperationSplitCoverage(item, rows)
	}
	if err := check(split); err != nil {
		t.Fatal(err)
	}
	if check(split, split) == nil {
		t.Fatal("duplicate roast")
	}
	qty := 4.0
	split.CustomBatchSizeQty = &qty
	if check(split) == nil {
		t.Fatal("custom roast")
	}
	split.CustomBatchSizeQty = nil
	split.BatchSizeQty = 5
	if check(split) == nil {
		t.Fatal("different preset")
	}
}

func TestProcessingPieceRechecksBeforeRelease(t *testing.T) {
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
 INSERT INTO %[1]s.manufacturing_operations(id,name) VALUES(10,'制袋');
 INSERT INTO %[1]s.manufacturing_workstations(id,name) VALUES(1,'A'),(2,'B');
 INSERT INTO %[1]s.manufacturing_workstation_operations(workstation_id,operation_id) VALUES(1,10),(2,10);
 INSERT INTO %[1]s.manufacturing_workstation_capacities(id,workstation_id,batch_size_unit,scheduling_mode) VALUES(11,1,'袋','quantity'),(12,2,'袋','quantity');
 INSERT INTO %[1]s.production_plan_items(id,production_plan_id,sales_spec_count,planned_g,planned_output_g,inventory_unit,sales_spec_snapshot_json,process_route_snapshot_json) VALUES(8,15,120,1200,1200,'袋','{"roast_request_id":1}','{"operations":[{"seq":1,"operation_id":10,"operation":"制袋"}]}')`, schema))
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	row := app.ProductionPlanOperationSplit{OperationSeq: 1, ProductionPlanItemID: 8, WorkstationCapacityID: 12, WorkstationID: 1, PlannedQty: 120}
	save := func(rows ...app.ProductionPlanOperationSplit) error {
		_, e := replaceProductionPlanOperationSplitsTx(ctx, tx, schema, 15, rows, false)
		return e
	}
	other := row
	other.WorkstationCapacityID = 11
	row.PlannedQty = 1
	other.PlannedQty = 119
	if err := save(row, other); err != nil {
		t.Fatal(err)
	}
	rows, err := loadProductionPlanOperationSplitsTx(ctx, tx, schema, 15)
	if err != nil {
		t.Fatal(err)
	}
	items, err := loadProductionPlanItemsTx(ctx, tx, schema, 15)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateProductionPlanOperationSplitCoverage(items[0], rows); err != nil {
		t.Fatal(err)
	}
	if err := validateProcessingStationsTx(ctx, tx, schema, items[0], rows); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.manufacturing_workstations SET status='inactive' WHERE id=1", schema)); err != nil {
		t.Fatal(err)
	}
	if err := validateProcessingStationsTx(ctx, tx, schema, items[0], rows); err == nil {
		t.Fatal("inactive station at release")
	}
}
