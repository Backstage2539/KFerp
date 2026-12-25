package production

import (
	"context"
	"fmt"
	domain "orderapp/internal/domain/production"
	"testing"
)

func TestRoastBatchNeverUsesPriorSupply(t *testing.T) {
	bean := domain.ManufacturingItemRef{Type: "material", ID: 77, Scope: "roast:20", Unit: "kg"}
	bag := domain.ManufacturingItemRef{Type: "product", ID: 22, BomSpecID: 11, BomVariantID: 19, Scope: "root:2", Unit: "袋"}
	e := manufacturingExpansion{RoastItems: map[string]roastPlanItem{
		bean.Key(): {RoastBatchNode: RoastBatchNode{Qty: 3.2}},
		bag.Key():  {RoastBatchNode: RoastBatchNode{Qty: 173}},
	}}
	refs := map[string]domain.ManufacturingItemRef{"material:77": bean, "product:22:bom_spec:11": bag}
	input := map[string][]materialConsumptionNeed{
		"pack":    {{MaterialID: 77, DeductG: 1454}},
		bag.Key(): {{MaterialID: 77, DeductG: 1730}},
		"box":     {{ComponentType: "finished_product", ComponentProductID: 22, ComponentBomSpecID: 11, ComponentBomVariantID: 19, ConsumeUnit: "unit_per_box", Qty: 170, DeductUnits: 170}},
	}
	keys := []string{bean.Key(), "pack", bag.Key(), "box"}
	if err := e.connectRoastBatch(keys, bean.Key(), refs, input); err != nil || len(e.Plan.Edges) != 3 || e.Plan.Edges[2].ShortageQty != 170 {
		t.Fatalf("one shared roast: %+v %v", e.Plan, err)
	}
	input["pack"][0].DeductG = 1500
	if err := e.connectRoastBatch(keys, bean.Key(), refs, input); err == nil {
		t.Fatal("allowed excess allocation")
	}
	input["pack"][0].DeductG = 1454
	input["box"][0].ComponentBomVariantID = 99
	if err := e.connectRoastBatch(keys, bean.Key(), refs, input); err == nil {
		t.Fatal("allowed variant substitution")
	}
}

func TestRoastBatchShortfallAndRemainder(t *testing.T) {
	pool, schema := newProductionTestDB(t)
	ctx := context.Background()
	defer func() { _, _ = pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); pool.Close() }()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, fmt.Sprintf(`
 CREATE TABLE %[1]s.processing_job_requests(id bigint,customer_id bigint,roast_batch jsonb);
 CREATE TABLE %[1]s.work_orders(id bigint,customer_id bigint,status text,sales_spec_snapshot_json jsonb,planned_inventory_qty numeric,inventory_unit text,output_type text,production_plan_item_id bigint);
 CREATE TABLE %[1]s.production_plan_items(id bigint,processing_minimums_json jsonb);
 CREATE TABLE %[1]s.production_material_receipts(work_order_id bigint,finished_g bigint);
 CREATE TABLE %[1]s.work_order_dependencies(work_order_id bigint,depends_on_work_order_id bigint,component_type text,component_id bigint,required_g bigint,required_units bigint,delivered_g bigint,delivered_units bigint);
 CREATE TABLE %[1]s.work_order_material_reservations(work_order_id bigint,component_type text,component_id bigint,consumed_g bigint);
 INSERT INTO %[1]s.processing_job_requests VALUES(7,12,'{}');
 INSERT INTO %[1]s.work_orders VALUES (1,12,'completed','{"roast_request_id":7,"roast_input_g":4000}',3.2,'kg','material',1),
 (2,12,'released','{"roast_request_id":7}',100,'袋','product',2),(3,12,'completed','{"roast_request_id":7}',4,'袋','product',3);
 INSERT INTO %[1]s.production_plan_items VALUES(2,'[{"minimum_qty":100}]');
 INSERT INTO %[1]s.production_material_receipts VALUES(1,2000),(1,980),(99,10000);
 INSERT INTO %[1]s.work_order_dependencies VALUES (2,1,'material',42,1000,0,980,0),(3,1,'material',42,2000,0,2000,0);
 INSERT INTO %[1]s.work_order_material_reservations VALUES(2,'material',42,0),(3,'material',42,2000);`, schema))
	if err != nil {
		t.Fatal(err)
	}
	if err = refreshRoastActualsTx(ctx, tx, schema, 1, true); err != nil {
		t.Fatal(err)
	}
	var actual int64
	var remaining *int64
	query := fmt.Sprintf("SELECT (roast_batch->>'actual_output_g')::bigint,(roast_batch->>'actual_remaining_g')::bigint FROM %s.processing_job_requests", schema)
	if err = tx.QueryRow(ctx, query).Scan(&actual, &remaining); err != nil || actual != 2980 || remaining != nil {
		t.Fatal(actual, remaining, err)
	}
	var shortage roastShortfall
	if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT sales_spec_snapshot_json->'roast_shortfall' FROM %s.work_orders WHERE id=2", schema)).Scan(&shortage); err != nil || shortage.Suggested != 98 || shortage.Minimum != 100 {
		t.Fatal(shortage, err)
	}
	if _, err = tx.Exec(ctx, "UPDATE "+schema+".work_orders SET status='cancelled' WHERE id=2"); err != nil {
		t.Fatal(err)
	}
	if err = refreshRoastActualsTx(ctx, tx, schema, 2, true); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow(ctx, query).Scan(&actual, &remaining); err != nil || actual != 2980 || remaining == nil || *remaining != 980 {
		t.Fatal(actual, remaining, err)
	}
}
