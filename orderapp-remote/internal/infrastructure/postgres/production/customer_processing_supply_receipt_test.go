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
 CREATE TABLE %[1]s.work_order_dependencies(work_order_id BIGINT,depends_on_work_order_id BIGINT,component_type TEXT,component_id BIGINT,delivered_g BIGINT,delivered_units BIGINT,id bigserial primary key,material_id bigint DEFAULT 88,required_g bigint DEFAULT 9800,required_units bigint DEFAULT 0);
 CREATE TABLE %[1]s.customer_processing_supply_reservations(id BIGINT PRIMARY KEY,customer_id BIGINT,supplier_request_item_id BIGINT,consumer_request_item_id BIGINT,component_type TEXT,component_id BIGINT,required_g BIGINT,required_units BIGINT,converted_g BIGINT DEFAULT 0,converted_units BIGINT DEFAULT 0,shortfall_g BIGINT DEFAULT 0,shortfall_units BIGINT DEFAULT 0,reported_shortfall_g BIGINT DEFAULT 0,reported_shortfall_units BIGINT DEFAULT 0,source_received_qty numeric,supplier_unit_factor numeric,status TEXT DEFAULT 'partially_converted',created_at timestamptz DEFAULT now());
 CREATE TABLE %[1]s.material_batches(id bigint primary key,material_id bigint default 88,owner_customer_id bigint,qty_g bigint,qty_units bigint default 0);
 CREATE TABLE %[1]s.material_batch_locations(material_batch_id bigint,warehouse text,updated_at timestamptz default now());
 CREATE TABLE %[1]s.work_order_material_reservations(id bigint primary key,work_order_id bigint,material_id bigint,source_owner_customer_id bigint,source_warehouse text default '',required_g bigint,required_units bigint default 0,reserved_g bigint default 0,reserved_units bigint default 0,status text default 'reserved',updated_at timestamptz);
 CREATE TABLE %[1]s.work_order_material_reservation_batches(reservation_id bigint,work_order_id bigint,material_id bigint,component_type text, component_id bigint,component_bom_spec_id bigint,component_bom_variant_id bigint,component_spec_g bigint,material_batch_id bigint,stock_batch_id bigint,batch_code text,warehouse text,owner_customer_id bigint,reserved_g bigint,reserved_units bigint,returned_g bigint default 0,returned_units bigint default 0,status text,created_at timestamptz,updated_at timestamptz, UNIQUE(reservation_id,component_type,component_id,component_bom_spec_id,component_spec_g,material_batch_id,stock_batch_id,warehouse));
 INSERT INTO %[1]s.material_batches(id,owner_customer_id,qty_g)VALUES(41,7,3000),(42,7,6600);
 INSERT INTO %[1]s.material_batch_locations(material_batch_id,warehouse) VALUES(41,'wip'),(42,'wip');
 INSERT INTO %[1]s.work_order_material_reservations(id,work_order_id,material_id,source_owner_customer_id,required_g)VALUES(80,12,88,0,9800),(81,9,88,0,100);
 INSERT INTO %[1]s.processing_job_requests VALUES(1,7),(2,6);
 INSERT INTO %[1]s.processing_job_request_items VALUES(101,11,1),(102,12,1),(103,9,2);
 INSERT INTO %[1]s.work_orders VALUES(11,7,'completed','product',0),(12,7,'released','product',0),(23,7,'running','material',88),(9,6,'released','product',0);
 INSERT INTO %[1]s.work_order_dependencies(work_order_id,depends_on_work_order_id,component_type,component_id,delivered_g,delivered_units) VALUES(12,23,'material',88,0,0),(9,23,'material',88,0,0);
 INSERT INTO %[1]s.customer_processing_supply_reservations(id,customer_id,supplier_request_item_id,consumer_request_item_id,component_type,component_id,required_g,required_units,source_received_qty,supplier_unit_factor) VALUES(501,7,101,102,'material',88,9800,0,10,980),(502,6,NULL,103,'material',88,100,0,1,100);
 `, schema))
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	deliver := func(batch, grams int64) {
		t.Helper()
		if err = allocateMaterialOutputToDownstreamReservationsTx(ctx, tx, schema, 23, 88, batch, fmt.Sprint(batch), grams, 0); err != nil {
			t.Fatal(err)
		}
	}
	deliver(41, 3000)
	deliver(41, 3000)
	check := func(id, g, gap int64, status string) {
		t.Helper()
		var actual, short int64
		var state string
		if e := tx.QueryRow(ctx, fmt.Sprintf("SELECT converted_g,shortfall_g,status FROM %s.customer_processing_supply_reservations WHERE id=$1", schema), id).Scan(&actual, &short, &state); e != nil || actual != g || short != gap || state != status {
			t.Fatalf("claim %d actual=%d gap=%d state=%s err=%v", id, actual, short, state, e)
		}
	}
	var origin int64
	var sourceWarehouse string
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT source_owner_customer_id,source_warehouse FROM %s.work_order_material_reservations WHERE id=80`, schema)).Scan(&origin, &sourceWarehouse); err != nil || origin != 7 || sourceWarehouse != "wip" {
		t.Fatalf("downstream replenishment source was not bound to actual powder: owner=%d warehouse=%q err=%v", origin, sourceWarehouse, err)
	}
	check(501, 3000, 0, "partially_converted")
	check(502, 0, 0, "partially_converted")
	deliver(42, 6600)
	deliver(42, 6600)
	var foreign int64
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT delivered_g FROM %s.work_order_dependencies WHERE work_order_id=9`, schema)).Scan(&foreign); err != nil || foreign != 0 {
		t.Fatalf("other customer's dependency received %dg err=%v", foreign, err)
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
