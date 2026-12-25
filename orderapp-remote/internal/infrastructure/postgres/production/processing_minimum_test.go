package production

import (
	"context"
	"fmt"
	m "orderapp/internal/application/manufacturing"
	app "orderapp/internal/application/production"
	pgm "orderapp/internal/infrastructure/postgres/manufacturing"
	"strings"
	"testing"
)

func TestProcessingMinimumSplit(t *testing.T) {
	item := app.ProductionPlanItem{SalesSpecCount: 120, ProcessingMinimums: []m.ProcessingMinimum{
		{WorkstationID: 1, OperationID: 2, MinimumQty: 100, Unit: "袋"},
		{WorkstationID: 2, OperationID: 2, MinimumQty: 150, Unit: "袋"},
	}}
	row := app.ProductionPlanOperationSplit{OperationID: 2, WorkstationID: 1, PlannedQty: 120, BatchSizeUnit: "件", SchedulingMode: "quantity"}
	if err := validateProcessingSplit(item, row); err != nil {
		t.Fatal(err)
	}
	for _, station := range []int64{2, 3} {
		row.WorkstationID = station
		if validateProcessingSplit(item, row) == nil {
			t.Errorf("120 must not be accepted by station %d", station)
		}
	}
	row.WorkstationID = 1
	row.PlannedQty = 60
	if validateProcessingSplit(item, row) == nil {
		t.Fatal("60+60 split")
	}
	if validateProcessingSplit(app.ProductionPlanItem{}, row) != nil {
		t.Fatal("ordinary production must be unaffected")
	}
	row.PlannedQty = 120
	row.BatchSizeUnit = "盒"
	if validateProcessingSplit(item, row) == nil {
		t.Fatal("unit mismatch")
	}
}

func TestProcessingMinimumPresetSplit(t *testing.T) {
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

func TestProcessingMinimumRechecksBeforeRelease(t *testing.T) {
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
 INSERT INTO %[1]s.manufacturing_workstations(id,name,minimum_rules) VALUES(1,'A','[{"operation_id":10,"unit":"袋","minimum_qty":500}]'),(2,'B','[]');
 INSERT INTO %[1]s.manufacturing_workstation_operations(workstation_id,operation_id) VALUES(1,10),(2,10);
 INSERT INTO %[1]s.manufacturing_workstation_capacities(id,workstation_id,batch_size_unit,scheduling_mode) VALUES(11,1,'袋','quantity'),(12,2,'袋','quantity');
 INSERT INTO %[1]s.production_plan_items(id,production_plan_id,sales_spec_count,planned_g,planned_output_g,process_route_snapshot_json) VALUES(8,15,120,1200,1200,'{"operations":[{"seq":1,"operation_id":10,"operation":"制袋"}]}')`, schema))
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err := pgm.FreezePlanMinimums(ctx, tx, schema, 8, []pgm.ProcessingMinimum{{OperationID: 10, WorkstationID: 1, MinimumQty: 100, Unit: "袋"}, {OperationID: 10, WorkstationID: 2, MinimumQty: 150, Unit: "袋"}}); err != nil {
		t.Fatal(err)
	}
	// The API sends only the sequence. A client-provided workstation must not override the capacity's real owner.
	row := app.ProductionPlanOperationSplit{OperationSeq: 1, ProductionPlanItemID: 8, WorkstationCapacityID: 12, WorkstationID: 1, PlannedQty: 120}
	save := func(rows ...app.ProductionPlanOperationSplit) error {
		_, e := replaceProductionPlanOperationSplitsTx(ctx, tx, schema, 15, rows, false)
		return e
	}
	if err := save(row); err == nil || !strings.Contains(err.Error(), "150") {
		t.Fatalf("wrong station: %v", err)
	}
	row.WorkstationCapacityID = 11
	row.PlannedQty = 60
	if err := save(row, row); err == nil || !strings.Contains(err.Error(), "100") {
		t.Fatalf("below minimum: %v", err)
	}
	row.PlannedQty = 120
	if err := save(row); err != nil {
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
