package sales

import (
	"context"
	"fmt"
	app "orderapp/internal/application/sales"
	"testing"
)

func TestRoastBatchChargesGrossOperationAndNetDeliverables(t *testing.T) {
	pool, s := newSalesPostgresTestDB(t)
	ctx := context.Background()
	defer func() { _, _ = pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+s+" CASCADE"); pool.Close() }()
	_, err := pool.Exec(ctx, fmt.Sprintf(`
 CREATE TABLE %[1]s.work_orders(id bigint,customer_id bigint,output_type text,status text,sales_spec_snapshot_json jsonb);
 CREATE TABLE %[1]s.work_order_dependencies(work_order_id bigint,depends_on_work_order_id bigint,component_type text,component_id bigint,component_bom_spec_id bigint);
 CREATE TABLE %[1]s.work_order_material_reservations(work_order_id bigint,component_type text,component_id bigint,component_bom_spec_id bigint,consumed_units bigint);
 INSERT INTO %[1]s.work_orders VALUES(1,11,'material','completed','{"roast_request_id":9,"roast_input_g":4000}'),(2,11,'material','completed','{"roast_request_id":9}'),(3,11,'product','completed','{"roast_request_id":9}'),(4,11,'product','completed','{"roast_request_id":9}'),(5,11,'product','completed','{}');
 INSERT INTO %[1]s.work_order_dependencies VALUES(4,3,'product',23,7);
 INSERT INTO %[1]s.work_order_material_reservations VALUES(4,'product',23,7,170),(4,'product',23,9,999);
 `, s))
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	rules := []app.OutsourceTemplateRule{
		{Basis: app.BillingBasisActualInputKG}, {Basis: app.BillingBasisFixedPerWorkOrder},
		{Basis: app.BillingBasisActualOutputKG}, {Basis: app.BillingBasisActualUnits},
		{Basis: app.BillingBasisActualUnits},
	}
	rules[4].OperationID = 18
	repo := NewRepository(pool, s)
	for id, want := range map[int64]int{1: 3, 2: 1, 3: 3, 4: 3, 5: 5} {
		m := app.ProcessingBillingMetrics{WorkOrderID: id, ActualOutputKG: 1.73, ActualUnits: 173, GramsPerUnit: 10, Operations: map[int64]app.ProcessingOperationMeasure{18: {OutputQty: 173}}}
		r, isRoast, err := repo.roastBillingRulesTx(ctx, tx, &m, rules)
		if err != nil || len(r) != want || isRoast != (id != 5) {
			t.Fatalf("work order %d rules %+v %v", id, r, err)
		}
		if id == 3 && (m.ActualUnits != 3 || m.ActualOutputKG != .03 || m.Operations[18].OutputQty != 173) {
			t.Fatalf("boxed singles counted twice: %+v", m)
		}
	}
	if _, err = tx.Exec(ctx, "UPDATE "+s+".work_orders SET status='running' WHERE id=4"); err != nil {
		t.Fatal(err)
	}
	if _, _, err = repo.roastBillingRulesTx(ctx, tx, &app.ProcessingBillingMetrics{WorkOrderID: 3}, rules); err == nil {
		t.Error("premature charge during boxing")
	}
}
