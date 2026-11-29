package stock

import (
	"context"
	"fmt"
	app "orderapp/internal/application/stock"
	"testing"
)

func TestProcessingPlanTransferAndActualConsumptionRetainOwnerAndSourceBatch(t *testing.T) {
	p, s := newStockTestDB(t)
	ctx := context.Background()
	t.Cleanup(func() { _, _ = p.Exec(ctx, "DROP SCHEMA IF EXISTS "+s+" CASCADE"); p.Close() })
	mustExecStockSQL(t, ctx, p, fmt.Sprintf(`
 CREATE TABLE %[1]s.production_plan_items(id bigint,production_plan_id bigint,processing_request_item_id bigint,customer_id bigint,sales_spec_snapshot_json jsonb);
 CREATE TABLE %[1]s.work_orders(id bigint,production_plan_item_id bigint,processing_request_item_id bigint,customer_id bigint);
 CREATE TABLE %[1]s.production_plan_material_transfer_links(production_plan_id bigint,production_plan_item_id bigint,stock_entry_id bigint,stock_entry_item_id bigint);
 CREATE TABLE %[1]s.stock_entries(id bigint,status text,source_type text,source_id bigint,is_return bool,work_order_id bigint,purpose text);
 CREATE TABLE %[1]s.stock_entry_items(id bigint,stock_entry_id bigint,material_id bigint,product_id bigint,item_type text,from_warehouse text,to_warehouse text,owner_customer_id bigint);
 CREATE TABLE %[1]s.stock_entry_batch_allocations(stock_entry_item_id bigint,material_batch_id bigint,qty_g bigint,qty_units bigint);
 CREATE TABLE %[1]s.customer_processing_material_reservations(id bigserial primary key,request_id bigint,request_item_id bigint,customer_id bigint,material_id bigint,component_type text,component_product_id bigint default 0,component_spec_g bigint default 0,component_bom_spec_id bigint default 0,bom_spec_id bigint default 0,bom_variant_id bigint default 0,required_g bigint default 0,required_units bigint default 0,reserved_g bigint default 0,reserved_units bigint default 0,consumed_g bigint default 0,consumed_units bigint default 0,returned_g bigint default 0,returned_units bigint default 0,source_owner_type text,source_customer_id bigint,source_warehouse_code text,material_batch_id bigint default 0,finished_stock_batch_id bigint default 0,production_plan_id bigint,production_plan_item_id bigint,work_order_id bigint,status text,created_at timestamptz default now(),updated_at timestamptz default now(),consumption_warehouse_code text not null default '');
 INSERT INTO %[1]s.production_plan_items VALUES(10,1,91,42,'{}');INSERT INTO %[1]s.work_orders VALUES(88,10,91,42);
 INSERT INTO %[1]s.stock_entries VALUES(100,'submitted','production_plan_material_transfer',1,false,0,'material_transfer'),(102,'submitted','work_order',88,false,88,'material_transfer_for_manufacture');
 INSERT INTO %[1]s.stock_entry_items VALUES(101,100,12,0,'material','P','wip',0),(103,102,12,0,'material','wip','station',0);
 INSERT INTO %[1]s.stock_entry_batch_allocations VALUES(101,400,0,4),(103,400,0,4);
 INSERT INTO %[1]s.production_plan_material_transfer_links VALUES(1,10,100,101);
 CREATE TABLE %[1]s.stock_entry_finished_batch_moves(stock_entry_item_id bigint,source_batch_id bigint,target_batch_id bigint,qty_g bigint,qty_units bigint);
 INSERT INTO %[1]s.stock_entry_items VALUES(111,100,0,55,'finished_product','P','wip',42),(113,102,0,55,'finished_product','wip','station',42);
 INSERT INTO %[1]s.production_plan_material_transfer_links VALUES(1,10,100,111);
 INSERT INTO %[1]s.stock_entry_finished_batch_moves VALUES(111,550,551,0,4),(113,551,552,0,3);
 INSERT INTO %[1]s.customer_processing_material_reservations(request_id,request_item_id,customer_id,material_id,component_type,component_product_id,finished_stock_batch_id,required_units,reserved_units,source_owner_type,source_customer_id,source_warehouse_code,production_plan_id,production_plan_item_id,work_order_id,status) VALUES(1,91,42,55,'finished_product',55,550,4,4,'customer',42,'P',1,10,88,'reserved');
 UPDATE %[1]s.customer_processing_material_reservations SET component_bom_spec_id=51,bom_spec_id=51,bom_variant_id=73 WHERE component_product_id=55;
 INSERT INTO %[1]s.customer_processing_material_reservations(request_id,request_item_id,customer_id,material_id,component_type,required_units,reserved_units,source_owner_type,source_customer_id,source_warehouse_code,production_plan_id,production_plan_item_id,work_order_id,status) VALUES
 (1,91,42,12,'material',7,7,'factory',0,'P',1,10,88,'reserved'),(1,91,42,12,'material',3,3,'customer',42,'P',1,10,88,'reserved'),(1,77,42,12,'material',5,5,'factory',0,'P',2,20,99,'reserved');
 `, s))
	tx, err := p.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	doc := app.StockDocumentDetail{StockDocumentRow: app.StockDocumentRow{ID: 100, SourceID: 1, SourceType: planMaterialTransferSource, Purpose: app.PurposeMaterialTransfer}}
	row := app.StockDocumentItemRow{ID: 101, ItemType: "material", MaterialID: 12, FromWarehouse: "P", ToWarehouse: "wip", OwnerCustomerID: 0}
	id, err := processingPlanTransferItemTx(ctx, tx, s, doc, row)
	if err != nil || id != 91 {
		t.Fatalf("expected linked processing row: %d %v", id, err)
	}
	row.OwnerCustomerID = 42
	if id, err = processingPlanTransferItemTx(ctx, tx, s, doc, row); err == nil || id != 0 {
		t.Fatalf("forged owner bypassed: %d", id)
	}
	for _, c := range []struct{ batch, owner, qty int64 }{{999, 0, 3}, {400, 42, 3}, {400, 0, 3}, {400, 0, 3}} {
		if err = consumeOperationProcessingReservationTx(ctx, tx, s, 88, c.batch, 12, c.owner, "station", 0, c.qty, false); err != nil {
			t.Fatal(err)
		}
	}
	if err = consumeOperationProcessingReservationTx(ctx, tx, s, 88, 552, 55, 42, "station", 0, 3, true); err != nil {
		t.Fatal(err)
	}
	if err = returnProcessingConsumptionTx(ctx, tx, s, 88, 0, 552, 55, "station", 42, 0, 2); err != nil {
		t.Fatal(err)
	}
	var retained, consumed, original int64
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT SUM(reserved_units),SUM(consumed_units),SUM(reserved_units) FILTER(WHERE finished_stock_batch_id=550) FROM %s.customer_processing_material_reservations WHERE component_product_id=55`, s)).Scan(&retained, &consumed, &original); err != nil || retained != 4 || consumed != 1 || original != 1 {
		t.Fatalf("finished batch return: retained=%d consumed=%d original=%d: %v", retained, consumed, original, err)
	}
	if err = consumeOperationProcessingReservationTx(ctx, tx, s, 88, 552, 55, 42, "station", 0, 2, true); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT SUM(consumed_units) FROM %s.customer_processing_material_reservations WHERE finished_stock_batch_id=552`, s)).Scan(&consumed); err != nil || consumed != 3 {
		t.Fatalf("restarted: %d %v", consumed, err)
	}
	var copied int
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %s.customer_processing_material_reservations WHERE component_product_id=55 AND component_bom_spec_id=51 AND bom_spec_id=51 AND bom_variant_id=73`, s)).Scan(&copied); err != nil || copied != 2 {
		t.Fatalf("partially issued product must retain both frozen rows: got %d, %v", copied, err)
	}
	var charged, unbound, customer, other int64
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(SUM(consumed_units) FILTER(WHERE work_order_id=88 AND source_customer_id=0 AND material_batch_id=400),0),COALESCE(SUM(reserved_units-consumed_units) FILTER(WHERE work_order_id=88 AND source_customer_id=0),0),SUM(consumed_units) FILTER(WHERE source_customer_id=42),SUM(consumed_units) FILTER(WHERE work_order_id=99) FROM %s.customer_processing_material_reservations WHERE component_type='material'`, s)).Scan(&charged, &unbound, &customer, &other); err != nil || charged != 4 || unbound != 3 || customer != 0 || other != 0 {
		t.Fatalf("attribution factory=%d remaining=%d customer=%d other=%d %v", charged, unbound, customer, other, err)
	}
}
