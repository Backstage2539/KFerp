package stock

import (
	"context"
	"fmt"
	app "orderapp/internal/application/stock"
	"testing"
)

func TestGrindingConsumesAndReversesTenKgOfCustomerRoast(t *testing.T) {
	ctx := context.Background()
	pool, schema := setupOperationProductStock(t)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, fmt.Sprintf(`
 UPDATE %[1]s.finished_inventory SET bom_spec_id=466,spec_g=0,owner_customer_id=310,onhand_units=0,onhand_loose_g=10500;
 UPDATE %[1]s.stock_batches SET bom_spec_id=466,spec_g=0,owner_customer_id=310,remaining_g=10500,remaining_units=0,unit_cost=12 WHERE id=2;
 UPDATE %[1]s.stock_ledger_entries SET owner_customer_id=310 WHERE source_batch_code='CHOSEN';
 UPDATE %[1]s.work_order_material_reservations SET component_bom_spec_id=466,component_spec_g=0,source_owner_customer_id=310,reserved_g=10000 WHERE id=1;
 INSERT INTO %[1]s.work_order_material_reservation_batches(reservation_id,work_order_id,stock_batch_id,batch_code,warehouse,owner_customer_id,reserved_g,status) VALUES(1,10,2,'CHOSEN','wip',310,10000,'reserved');
 ALTER TABLE %[1]s.stock_entry_items ADD COLUMN item_name text DEFAULT '客供熟豆';
 CREATE TABLE %[1]s.production_started_inputs(id bigint,work_order_id bigint,job_card_id bigint,status text,material_snapshot jsonb);
 CREATE TABLE %[1]s.production_started_input_components(id bigint,input_id bigint,component_key text,component_type text,component_id bigint,bom_spec_id bigint,bom_variant_id bigint,spec_g bigint,material_batch_id bigint,stock_batch_id bigint,warehouse text,owner_customer_id bigint,unit text,remaining_qty numeric,remaining_cost numeric,stock_entry_item_id bigint);
 CREATE TABLE %[1]s.production_started_input_returns(component_id bigint,event_id bigint,qty numeric,cost numeric);
 CREATE TABLE %[1]s.production_operation_events(id bigint,work_order_id bigint,job_card_id bigint,kind text,status text);
 INSERT INTO %[1]s.production_started_inputs VALUES(5,10,11,'posted','[{"key":"product:7:466:0","reservation_id":1}]');
 INSERT INTO %[1]s.production_operation_events VALUES(7,10,11,'start_reversal','posting');
 `, schema))
	if err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool, schema)
	item := app.StockDocumentItemRow{ID: 1, ItemType: "finished_product", ProductID: 7, BomSpecID: 466, BomVariantID: 3, InventoryUnit: "kg", FromWarehouse: "wip", QtyG: 10000, BatchCode: "CHOSEN", OwnerCustomerID: 310, ItemName: "客供熟豆"}
	detail := app.StockDocumentDetail{StockDocumentRow: app.StockDocumentRow{ID: 1, WorkOrderID: 10, EntryNo: "TEST-START"}}
	if err = repo.consumeOperationProductTx(ctx, tx, detail, &item, "研磨"); err != nil {
		t.Fatal(err)
	}
	verify := func(wantG, wantConsumed int64) {
		t.Helper()
		var batch, loose, units, used, ledger int64
		err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT b.remaining_g,f.onhand_loose_g,f.onhand_units,r.consumed_g,(SELECT sum(COALESCE(qty_change_g,0)) FROM %[1]s.stock_ledger_entries WHERE source_batch_code='CHOSEN')
    FROM %[1]s.stock_batches b JOIN %[1]s.finished_inventory f ON f.product_id=b.item_id AND f.bom_spec_id=b.bom_spec_id AND f.owner_customer_id=b.owner_customer_id CROSS JOIN %[1]s.work_order_material_reservations r WHERE b.id=2 AND r.id=1`, schema)).Scan(&batch, &loose, &units, &used, &ledger)
		if err != nil || batch != wantG || loose != wantG || units != 0 || used != wantConsumed || ledger != -wantConsumed {
			t.Fatalf("batch=%d loose=%d units=%d consumed=%d ledger=%d want g=%d consumed=%d: %v", batch, loose, units, used, ledger, wantG, wantConsumed, err)
		}
	}
	verify(500, 10000)
	_, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s.production_started_input_components SELECT 19,5,'product:7:466:0','product',7,466,3,0,a.material_batch_id,a.stock_batch_id,'wip',310,'g',a.qty_g,i.total_cost,i.id FROM %[1]s.stock_entry_batch_allocations a JOIN %[1]s.stock_entry_items i ON a.stock_entry_item_id=i.id WHERE a.stock_batch_id=2`, schema))
	if err != nil {
		t.Fatal(err)
	}
	returned, err := repo.ReturnStartedComponentTx(ctx, tx, 19, 7, 10000, "撤销测试")
	if err != nil || returned != 120 {
		t.Fatalf("reversal cost=%v expected 120: %v", returned, err)
	}
	verify(10500, 0)
}
