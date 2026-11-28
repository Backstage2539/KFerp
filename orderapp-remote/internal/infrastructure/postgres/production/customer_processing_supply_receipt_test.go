package production

import (
	"context"
	"fmt"
	"testing"
)

func TestProcessingMaterialActualShortfallUsesDeliveredPowderOnce(t *testing.T) {
	pool, schema := newProductionTestDB(t)
	ctx := context.Background()
	defer func() { _, _ = pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); pool.Close() }()
	mustExecProductionSQL(t, ctx, pool, fmt.Sprintf(`
 CREATE TABLE %[1]s.processing_job_request_items(id BIGINT PRIMARY KEY,linked_work_order_id BIGINT,request_id BIGINT);
 CREATE TABLE %[1]s.audit_logs(id bigserial primary key,actor text,entity_type text,entity_id bigint,action text,field text,old_value text,new_value text,meta jsonb,created_at timestamptz);
 CREATE TABLE %[1]s.processing_job_requests(id BIGINT PRIMARY KEY,customer_id BIGINT);
 CREATE TABLE %[1]s.work_orders(id BIGINT PRIMARY KEY,customer_id BIGINT,status TEXT,output_type TEXT,output_material_id BIGINT);
 CREATE TABLE %[1]s.work_order_dependencies(work_order_id BIGINT,depends_on_work_order_id BIGINT,component_type TEXT,component_id BIGINT,delivered_g BIGINT,delivered_units BIGINT);
 CREATE TABLE %[1]s.customer_processing_supply_reservations(id BIGINT PRIMARY KEY,customer_id BIGINT,supplier_request_item_id BIGINT,consumer_request_item_id BIGINT,component_type TEXT,component_id BIGINT,required_g BIGINT,required_units BIGINT,converted_g BIGINT DEFAULT 0,converted_units BIGINT DEFAULT 0,shortfall_g BIGINT DEFAULT 0,shortfall_units BIGINT DEFAULT 0,reported_shortfall_g BIGINT DEFAULT 0,reported_shortfall_units BIGINT DEFAULT 0,source_received_qty numeric,supplier_unit_factor numeric,status TEXT DEFAULT 'partially_converted',created_at timestamptz DEFAULT now());
 INSERT INTO %[1]s.processing_job_requests VALUES(1,7),(2,6);
 INSERT INTO %[1]s.processing_job_request_items VALUES(101,11,1),(102,12,1),(103,13,2);
 INSERT INTO %[1]s.work_orders VALUES(11,7,'completed','product',0),(12,7,'released','product',0),(23,7,'running','material',88),(13,6,'released','product',0);
 INSERT INTO %[1]s.work_order_dependencies VALUES(12,23,'material',88,3000,0),(13,23,'material',88,100,0);
 INSERT INTO %[1]s.customer_processing_supply_reservations(id,customer_id,supplier_request_item_id,consumer_request_item_id,component_type,component_id,required_g,required_units,source_received_qty,supplier_unit_factor) VALUES(501,7,101,102,'material',88,9800,0,10,980),(502,6,NULL,103,'material',88,100,0,1,100);
 `, schema))
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err = refreshCustomerProcessingMaterialSupplyTx(ctx, tx, schema, 23, false); err != nil {
		t.Fatal(err)
	}
	check := func(id, g, gap int64, status string) {
		t.Helper()
		var actual, short int64
		var state string
		if e := tx.QueryRow(ctx, fmt.Sprintf("SELECT converted_g,shortfall_g,status FROM %s.customer_processing_supply_reservations WHERE id=$1", schema), id).Scan(&actual, &short, &state); e != nil || actual != g || short != gap || state != status {
			t.Fatalf("claim %d actual=%d gap=%d state=%s err=%v", id, actual, short, state, e)
		}
	}
	check(501, 3000, 0, "partially_converted")
	check(502, 0, 0, "partially_converted")
	if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.work_order_dependencies SET delivered_g=9600 WHERE work_order_id=12`, schema)); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = closeCustomerProcessingSupplyTx(ctx, tx, schema, 23); err != nil {
			t.Fatal(err)
		}
	}
	check(501, 9600, 200, "shortfall")
	var count int
	if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s.audit_logs WHERE entity_id=501 AND action='processing_supply_shortfall'", schema)).Scan(&count); err != nil || count != 1 {
		t.Fatalf("shortfall log count=%d %v", count, err)
	}
}
