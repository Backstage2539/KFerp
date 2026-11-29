package stock

import (
	"context"
	"fmt"
	"testing"
)

func TestOperationProductWarehouseHoldRespectsFrozenLotAndOtherSpec(t *testing.T) {
	ctx := context.Background()
	pool, s := setupOperationProductStock(t)
	mustExecStockSQL(t, ctx, pool, fmt.Sprintf(`
 UPDATE %[1]s.stock_batches SET spec_g=0,bom_spec_id=5,remaining_units=0 WHERE id IN(1,2);
 UPDATE %[1]s.stock_ledger_entries SET bom_spec_id=5 WHERE item_id=7;
 INSERT INTO %[1]s.stock_batches(id,batch_code,item_type,item_id,bom_spec_id,bom_variant_id,spec_g,owner_customer_id,remaining_g,remaining_units,quality_status) VALUES(3,'OTHER-SPEC','finished_product',7,6,19,0,0,2000,0,'pass');
 INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,owner_customer_id,warehouse,source_batch_code,bom_spec_id) VALUES('finished_product',7,0,'wip','OTHER-SPEC',6);
 INSERT INTO %[1]s.work_order_material_reservation_batches(reservation_id,work_order_id,stock_batch_id,warehouse,owner_customer_id,status,reserved_g) VALUES(1,10,1,'wip',0,'reserved',1000);
 CREATE TABLE %[1]s.customer_processing_material_reservations(id bigserial PRIMARY KEY,work_order_id bigint DEFAULT 0,request_item_id bigint,material_id bigint DEFAULT 0,component_type text,component_product_id bigint,component_bom_spec_id bigint,material_batch_id bigint DEFAULT 0,finished_stock_batch_id bigint DEFAULT 0,source_owner_type text DEFAULT 'factory',source_customer_id bigint DEFAULT 0,source_warehouse_code text,status text DEFAULT 'reserved',reserved_g bigint,reserved_units bigint DEFAULT 0,consumed_g bigint DEFAULT 0,consumed_units bigint DEFAULT 0,returned_g bigint DEFAULT 0,returned_units bigint DEFAULT 0);
 INSERT INTO %[1]s.customer_processing_material_reservations(request_item_id,component_type,component_product_id,component_bom_spec_id,source_warehouse_code,reserved_g) VALUES(100,'finished_product',7,5,'wip',600),(101,'finished_product',7,6,'wip',1800);
 `, s))
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	for batch, want := range map[int64]int64{1: 0, 2: 600, 3: 1800} {
		grams, units, e := OperationOtherProcessingReservedTx(ctx, tx, s, 10, batch, 7, 0, "wip", true)
		if e != nil || grams != want || units != 0 {
			t.Fatalf("batch %d: %dg/%d, want %dg/0, err=%v", batch, grams, units, want, e)
		}
	}
}
