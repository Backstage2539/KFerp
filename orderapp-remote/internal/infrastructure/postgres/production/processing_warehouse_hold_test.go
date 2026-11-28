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
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.stock_entries SET status='cancelled';", s)); err != nil {
		t.Fatal(err)
	}
	check("raw", 0, map[int64]int64{0: 11765})
}
