package production

import (
	"context"
	"fmt"
	"orderapp/internal/infrastructure/postgres/customerstock"
	"testing"
)

func TestPlanPostedCoffeeIsHeldInWIPBeforeAndAfterWorkBinding(t *testing.T) {
	pool, s := newProductionTestDB(t)
	ctx := context.Background()
	defer func() { _, _ = pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+s+" CASCADE"); pool.Close() }()
	mustExecProductionSQL(t, ctx, pool, fmt.Sprintf(`
 CREATE TABLE %[1]s.customer_processing_material_reservations(id bigint,request_item_id bigint,work_order_id bigint,component_type text,material_id bigint,component_product_id bigint default 0,component_bom_spec_id bigint,source_customer_id bigint,source_warehouse_code text,material_batch_id bigint,finished_stock_batch_id bigint,reserved_g bigint,consumed_g bigint,returned_g bigint,reserved_units bigint default 0,consumed_units bigint default 0,returned_units bigint default 0,status text default 'reserved');
 CREATE TABLE %[1]s.production_plan_items(id bigint,production_plan_id bigint,processing_request_item_id bigint);
 CREATE TABLE %[1]s.production_plan_material_transfer_links(production_plan_item_id bigint,production_plan_id bigint,stock_entry_item_id bigint,stock_entry_id bigint);
 CREATE TABLE %[1]s.stock_entries(id bigint,status text,source_type text,source_id bigint,is_return boolean);
 CREATE TABLE %[1]s.stock_entry_items(id bigint,stock_entry_id bigint,material_id bigint,product_id bigint,item_type text,owner_customer_id bigint,from_warehouse text,to_warehouse text,bom_spec_id bigint);
 CREATE TABLE %[1]s.stock_entry_batch_allocations(stock_entry_item_id bigint,material_batch_id bigint,qty_g bigint,qty_units bigint);
 CREATE TABLE %[1]s.work_order_material_reservation_batches(work_order_id bigint,component_id bigint,component_type text,component_bom_spec_id bigint,owner_customer_id bigint,material_batch_id bigint,stock_batch_id bigint,warehouse text,reserved_g bigint,consumed_g bigint,returned_g bigint,reserved_units bigint,consumed_units bigint,returned_units bigint,status text);
 INSERT INTO %[1]s.customer_processing_material_reservations(id,request_item_id,work_order_id,component_type,material_id,component_bom_spec_id,source_customer_id,source_warehouse_code,material_batch_id,finished_stock_batch_id,reserved_g,consumed_g,returned_g) VALUES(1,20,0,'material',166,0,310,'raw',0,0,10000,0,0),(2,20,0,'material',166,0,310,'raw',0,0,1765,0,0);
 INSERT INTO %[1]s.production_plan_items VALUES(9,123,20);
 INSERT INTO %[1]s.production_plan_material_transfer_links VALUES(9,123,100,200),(9,123,101,200);
 INSERT INTO %[1]s.stock_entries VALUES(200,'submitted','production_plan_material_transfer',123,false);
 INSERT INTO %[1]s.stock_entry_items VALUES(100,200,166,0,'material',310,'raw','wip',0),(101,200,166,0,'material',310,'raw','wip',0);
 INSERT INTO %[1]s.stock_entry_batch_allocations VALUES(100,65,10000,0),(101,67,1765,0);
 `, s))
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	check := func(wh string, req int64, want map[int64]int64) {
		t.Helper()
		rows, e := customerstock.ProcessingWarehouseHoldRowsTx(ctx, tx, s, "material", 166, 0, 310, wh, req, 0)
		if e != nil {
			t.Fatal(e)
		}
		got := map[int64]int64{}
		for _, r := range rows {
			got[r.BatchID] += r.G
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("%s exclude=%d protected=%v want=%v", wh, req, got, want)
		}
	}
	check("wip", 0, map[int64]int64{65: 10000, 67: 1765})
	check("raw", 0, map[int64]int64{})
	check("wip", 20, map[int64]int64{})
	if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.customer_processing_material_reservations SET work_order_id=70;
 INSERT INTO %[1]s.work_order_material_reservation_batches VALUES(70,166,'material',0,310,65,0,'wip',10000,0,0,0,0,0,'reserved'),(70,166,'material',0,310,67,0,'wip',1765,0,0,0,0,0,'reserved');`, s)); err != nil {
		t.Fatal(err)
	}
	check("wip", 0, map[int64]int64{})
	check("raw", 0, map[int64]int64{})
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.work_order_material_reservation_batches SET reserved_g=0 WHERE material_batch_id=65", s)); err != nil {
		t.Fatal(err)
	}
	check("wip", 0, map[int64]int64{65: 10000})
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.work_order_material_reservation_batches SET reserved_g=10000 WHERE material_batch_id=65", s)); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.stock_entries SET status='cancelled';", s)); err != nil {
		t.Fatal(err)
	}
	check("raw", 0, map[int64]int64{0: 11765})
	// The old draft selected another plan's WIP before the work order was bound.
	_, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.stock_entries SET status='submitted';
 ALTER TABLE %[1]s.customer_processing_material_reservations ADD COLUMN customer_id bigint DEFAULT 310,ADD COLUMN required_g bigint DEFAULT 1000,ADD COLUMN required_units bigint DEFAULT 0,ADD COLUMN updated_at timestamptz;
 ALTER TABLE %[1]s.production_plan_items ADD COLUMN customer_id bigint DEFAULT 310;
 INSERT INTO %[1]s.production_plan_items VALUES(10,124,22,310),(11,125,22,310);
 ALTER TABLE %[1]s.customer_processing_material_reservations ADD COLUMN production_plan_id bigint DEFAULT 124;
 UPDATE %[1]s.customer_processing_material_reservations SET production_plan_id=123 WHERE request_item_id=20;
 INSERT INTO %[1]s.customer_processing_material_reservations(id,request_item_id,work_order_id,component_type,material_id,component_bom_spec_id,source_customer_id,source_warehouse_code,material_batch_id,finished_stock_batch_id,reserved_g,consumed_g,returned_g) VALUES(3,22,0,'material',166,0,310,'wip',0,0,1000,0,0),(4,22,0,'material',166,0,310,'wip',0,0,1000,0,0);
 CREATE TABLE %[1]s.materials(id bigint,owner_customer_id bigint);INSERT INTO %[1]s.materials VALUES(166,310);
 CREATE TABLE %[1]s.customers(id bigint,name text); INSERT INTO %[1]s.customers VALUES(310,'测试客户');
 CREATE TABLE %[1]s.warehouses(code text,name text,kind text,customer_id bigint,sort_order int,active bool);INSERT INTO %[1]s.warehouses VALUES('raw','自有原料仓','raw',310,1,true),('wip','在制仓','wip',0,2,true);
 CREATE TABLE %[1]s.material_batches(id bigint,owner_customer_id bigint,status text,quality_status text);
 INSERT INTO %[1]s.material_batches VALUES(65,310,'active','pass'),(67,310,'active','pass'),(271,310,'active','pass'),(999,99,'active','pass');
 CREATE TABLE %[1]s.material_batch_locations(material_batch_id bigint,material_id bigint,warehouse text,qty_g bigint,qty_units bigint);
 INSERT INTO %[1]s.material_batch_locations VALUES(65,166,'wip',10000,0),(67,166,'wip',1765,0),(271,166,'raw',2000,0),(999,166,'raw',30000,0);
 CREATE TABLE %[1]s.audit_logs(actor text,entity_type text,entity_id bigint,action text,field text,old_value text,new_value text,meta jsonb);
 `, s))
	if err != nil {
		t.Fatal(err)
	}
	// The duplicate draft must not relocate the real plan's holds on refresh.
	shifted, err := correctDraftProcessingMaterialHoldsTx(ctx, tx, s, 125, "调度")
	if err != nil || shifted {
		t.Fatalf("foreign draft changed source: changed=%v %v", shifted, err)
	}
	shifted, err = correctDraftProcessingMaterialHoldsTx(ctx, tx, s, 124, "调度")
	if err != nil || !shifted {
		t.Fatalf("stale WIP source: changed=%v %v", shifted, err)
	}
	check("raw", 0, map[int64]int64{0: 2000})
	check("wip", 0, map[int64]int64{})
	shifted, err = correctDraftProcessingMaterialHoldsTx(ctx, tx, s, 124, "调度")
	if err != nil || shifted {
		t.Fatalf("stable retry: changed=%v %v", shifted, err)
	}
	var count int
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %s.audit_logs WHERE action='relocate_processing_reservation'`, s)).Scan(&count); err != nil || count != 2 {
		t.Fatalf("audit rows=%d %v", count, err)
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.customer_processing_material_reservations SET source_warehouse_code='wip' WHERE request_item_id=20;`, s))
	if err != nil {
		t.Fatal(err)
	}
	check("wip", 0, map[int64]int64{})
	// Finished-product picking creates a new station batch for only the second WIP lot.
	_, err = tx.Exec(ctx, fmt.Sprintf(`CREATE TABLE %[1]s.stock_entry_finished_batch_moves(stock_entry_item_id bigint,source_batch_id bigint,target_batch_id bigint,qty_g bigint,qty_units bigint);
 ALTER TABLE %[1]s.stock_entries ADD COLUMN purpose text,ADD COLUMN work_order_id bigint;
 INSERT INTO %[1]s.customer_processing_material_reservations(id,request_item_id,work_order_id,component_type,component_product_id,component_bom_spec_id,source_customer_id,source_warehouse_code,material_batch_id,finished_stock_batch_id,reserved_g,consumed_g,returned_g) VALUES(5,20,70,'finished_product',250,11,310,'customer_finished',0,0,3000,0,0);
 INSERT INTO %[1]s.stock_entries VALUES(201,'submitted','production_plan_material_transfer',123,false,'material_transfer',0),(202,'submitted','',0,false,'material_transfer_for_manufacture',70);
 INSERT INTO %[1]s.stock_entry_items VALUES(110,201,0,250,'finished_product',310,'customer_finished','wip',11),(111,201,0,250,'finished_product',310,'customer_finished','wip',11),(112,202,0,250,'finished_product',310,'wip','station',11);
 INSERT INTO %[1]s.production_plan_material_transfer_links VALUES(9,123,110,201),(9,123,111,201);
 INSERT INTO %[1]s.stock_entry_finished_batch_moves VALUES(110,350,362,2000,0),(111,351,363,1000,0),(112,363,501,1000,0);
 INSERT INTO %[1]s.work_order_material_reservation_batches VALUES(70,250,'product',11,310,0,501,'station',1000,0,0,0,0,0,'reserved');`, s))
	if err != nil {
		t.Fatal(err)
	}
	protected, err := customerstock.ProcessingWarehouseHoldRowsTx(ctx, tx, s, "finished_product", 250, 11, 310, "wip", 0, 0)
	if err != nil || len(protected) != 1 || protected[0].BatchID != 362 || protected[0].G != 2000 {
		t.Fatalf("finished pick must release the exact WIP lot: %+v %v", protected, err)
	}

}
