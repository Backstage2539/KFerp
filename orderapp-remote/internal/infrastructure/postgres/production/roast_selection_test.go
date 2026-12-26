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
		SalesSpecSnapshotJSON: `{"roast_input_g":11501,"roast_operation_id":5,"roast_preset_g":[3000,4000],"roast_custom_g":4501}`,
	}
	makeSplit := func(qty float64, unit string, custom bool) split {
		s := split{OperationSeq: 1, SchedulingMode: "batch", BatchSizeQty: qty, BatchSizeUnit: unit, PlannedQty: qty, PlannedQtyG: int64(qty*productionWeightUnitGrams(unit) + 0.5), PlannedBatchCount: 1}
		if custom {
			s.CustomBatchSizeQty = &qty
		}
		return s
	}
	a, b, c := makeSplit(3, "kg", false), makeSplit(4000, "g", false), makeSplit(4.501, "kg", true)
	check := func(rows ...split) error { return validateProductionPlanOperationSplitCoverage(item, rows) }
	if err := check(b, c, a); err != nil {
		t.Fatalf("expected one card for each selected quantity in any order: %v", err)
	}
	if err := validateProductionPlanOperationSplitIdentities(item, []split{c}); err != nil {
		t.Fatalf("incomplete draft: %v", err)
	}
	badCustom := c
	qty := 4.5
	badCustom.CustomBatchSizeQty = &qty
	two := a
	two.PlannedBatchCount = 2
	for name, rows := range map[string][]split{
		"missing": {a, c}, "duplicate": {a, a, c}, "batch count": {two, b, c},
		"merged into one":                   {makeSplit(11501, "g", true)},
		"changed weights same total":        {makeSplit(2, "kg", false), makeSplit(5, "kg", false), c},
		"custom as preset":                  {a, b, makeSplit(4501, "g", false)},
		"preset as custom":                  {a, makeSplit(4, "kg", true), c},
		"custom does not match stored size": {a, b, badCustom},
	} {
		if check(rows...) == nil {
			t.Errorf("accepted %s", name)
		}
	}
	item.SalesSpecSnapshotJSON = `{"roast_input_g":4501,"roast_operation_id":5,"roast_custom_g":4501}`
	if err := check(c); err != nil {
		t.Errorf("custom only: %v", err)
	}
	item.SalesSpecSnapshotJSON = `{"roast_input_g":7000,"roast_operation_id":5,"roast_preset_g":[3000,4000]}`
	if err := check(b, a); err != nil {
		t.Errorf("presets only: %v", err)
	}
	if check(makeSplit(7, "kg", false)) == nil {
		t.Fatal("replaced two presets with one")
	}
	item.SalesSpecSnapshotJSON = `{"roast_input_g":8000,"roast_operation_id":5,"roast_preset_g":[4000],"roast_custom_g":4000}`
	if err := check(b, makeSplit(4, "kg", true)); err != nil {
		t.Fatalf("custom and preset of same weight: %v", err)
	}
	if check(b, b) == nil {
		t.Fatal("used the same preset instead of the custom batch")
	}
	item.SalesSpecSnapshotJSON = `{"roast_input_g":7000,"roast_operation_id":5,"roast_preset_g":[3000],"roast_custom_g":3000}`
	if check(a, makeSplit(3, "kg", true)) == nil {
		t.Fatal("invalid frozen total")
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
 VALUES(8,15,7501,6000,'{"operations":[{"seq":1,"operation_id":5,"operation":"烘焙"}]}','{"roast_operation_id":5,"roast_input_g":7501,"roast_preset_g":[4000],"roast_custom_g":3501}');
 INSERT INTO %[1]s.work_orders(id,work_order_no,production_plan_id,production_plan_item_id,planned_g,planned_output_g,output_unit,inventory_unit) VALUES (9,'ROAST-820',15,8,7501,6000,'kg','kg');`, schema))
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	preset := app.ProductionPlanOperationSplit{OperationSeq: 1, ProductionPlanItemID: 8, WorkstationCapacityID: 11, PlannedBatchCount: 1}
	custom := preset
	qty := 3.501
	custom.CustomBatchSizeQty = &qty
	saved, err := replaceProductionPlanOperationSplitsTx(ctx, tx, schema, 15, []app.ProductionPlanOperationSplit{preset, custom}, false)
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
	cards, err := createPendingJobCardsForWorkOrderTx(ctx, tx, schema, 9, items[0].ProcessSnapshotJSON, 0, 7501, 0, saved)
	if err != nil || len(cards) != 2 || cards[0].PlannedInputQty+cards[1].PlannedInputQty != 7501 {
		t.Fatalf("roast cards: %+v, %v", cards, err)
	}
	if len(saved) != 2 || saved[1].CustomBatchSizeQty == nil || *saved[1].CustomBatchSizeQty != qty {
		t.Fatalf("custom quantity not preserved: %+v", saved)
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.manufacturing_workstation_capacities SET batch_size_qty=5 WHERE id=11", schema)); err != nil {
		t.Fatal(err)
	}
	if err = validateProcessingStationsTx(ctx, tx, schema, items[0], saved[:1]); err == nil {
		t.Fatal("changed preset weight")
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.manufacturing_workstation_capacities SET status='inactive' WHERE id=11", schema)); err != nil {
		t.Fatal(err)
	}
	if err = validateProcessingStationsTx(ctx, tx, schema, items[0], saved[1:]); err == nil {
		t.Fatal("custom cannot use disabled capacity")
	}
}
