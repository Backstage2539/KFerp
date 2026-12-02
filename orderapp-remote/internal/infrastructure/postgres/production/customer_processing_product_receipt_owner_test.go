package production

import (
	"context"
	"fmt"
	"testing"
)

// The supplier may be a shared product SKU. Only the batch owner's consumer
// receives the actual coffee, including for old reservations with an unset owner.
func TestProcessingRoastReceiptGoesOnlyToCustomersGrindingWorkOrder(t *testing.T) {
	pool, s := newProductionTestDB(t)
	ctx := context.Background()
	t.Cleanup(func() { _, _ = pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+s+" CASCADE"); pool.Close() })
	mustExecProductionSQL(t, ctx, pool, fmt.Sprintf(`
 CREATE TABLE %[1]s.work_orders(id bigint primary key,customer_id bigint,running_item_id bigint,target_warehouse text);
 CREATE TABLE %[1]s.stock_batches(id bigint primary key,batch_code text,item_type text,item_id bigint,bom_spec_id bigint,spec_g bigint,source_doc_type text,source_doc_id bigint,owner_customer_id bigint);
 CREATE TABLE %[1]s.stock_ledger_entries(id bigint,warehouse text,item_type text,item_id bigint,bom_spec_id bigint,spec_g bigint,source_batch_code text,source_batch_id text);
 CREATE TABLE %[1]s.work_order_dependencies(id bigint primary key,work_order_id bigint,depends_on_work_order_id bigint,component_type text,component_id bigint,component_bom_spec_id bigint,component_spec_g bigint,required_g bigint,required_units bigint default 0,delivered_g bigint default 0,delivered_units bigint default 0);
 CREATE TABLE %[1]s.work_order_material_reservations(id bigint primary key,work_order_id bigint,component_type text,component_id bigint,component_bom_spec_id bigint,component_spec_g bigint,source_owner_customer_id bigint,source_warehouse text default '',required_g bigint,required_units bigint default 0,reserved_g bigint default 0,reserved_units bigint default 0,status text default 'reserved',updated_at timestamptz);
 CREATE TABLE %[1]s.work_order_material_reservation_batches(reservation_id bigint,work_order_id bigint,material_id bigint,component_type text,component_id bigint,component_bom_spec_id bigint,component_bom_variant_id bigint,component_spec_g bigint,material_batch_id bigint,stock_batch_id bigint,batch_code text,warehouse text,owner_customer_id bigint,reserved_g bigint,reserved_units bigint,status text,created_at timestamptz,updated_at timestamptz,UNIQUE(reservation_id,component_type,component_id,component_bom_spec_id,component_spec_g,material_batch_id,stock_batch_id,warehouse));
 INSERT INTO %[1]s.work_orders VALUES(10,310,70,'customer310'),(20,333,0,'wip'),(30,310,0,'wip');
 INSERT INTO %[1]s.stock_batches VALUES(1,'OWN-BATCH','finished_product',1157,466,0,'production_operation_event',77,310);
 INSERT INTO %[1]s.work_order_dependencies(id,work_order_id,depends_on_work_order_id,component_type,component_id,component_bom_spec_id,component_spec_g,required_g) VALUES(1,20,10,'product',1157,466,0,10000),(2,30,10,'product',1157,466,0,10000);
 INSERT INTO %[1]s.work_order_material_reservations(id,work_order_id,component_type,component_id,component_bom_spec_id,component_spec_g,source_owner_customer_id,required_g) VALUES(1,20,'product',1157,466,0,0,10000),(2,30,'product',1157,466,0,0,10000);
 `, s))
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err = allocateFinishedProductOutputToDownstreamReservationsTx(ctx, tx, s, 70, 1157, 466, 9, 0, 10000, 0, 77); err != nil {
		t.Fatal(err)
	}
	var other, own int64
	err = tx.QueryRow(ctx, fmt.Sprintf("SELECT SUM(delivered_g) FILTER(WHERE work_order_id=20), SUM(delivered_g) FILTER(WHERE work_order_id=30) FROM %s.work_order_dependencies", s)).Scan(&other, &own)
	if err != nil || other != 0 || own != 10000 {
		t.Fatalf("roast delivery other=%d, own=%d, err=%v", other, own, err)
	}
	var owner int64
	var source string
	err = tx.QueryRow(ctx, fmt.Sprintf("SELECT source_owner_customer_id,source_warehouse FROM %s.work_order_material_reservations WHERE work_order_id=30", s)).Scan(&owner, &source)
	if err != nil || owner != 310 || source != "customer310" {
		t.Fatalf("grind source owner=%d warehouse=%q err=%v", owner, source, err)
	}

}
