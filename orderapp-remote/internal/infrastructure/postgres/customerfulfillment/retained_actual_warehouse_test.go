package customerfulfillment

import (
	"context"
	"fmt"
	"testing"

	"orderapp/internal/infrastructure/postgres/customerstock"
)

func TestRetainedSaleReceivesIntoActualCustomerWarehouse(t *testing.T) {
	ctx := context.Background()
	pool, schema := seedPR703StockProduct(t)
	_, err := pool.Exec(ctx, fmt.Sprintf(`
INSERT INTO %[1]s.warehouses(code,name,kind,customer_id,is_virtual,active) VALUES ('PR816-RAW','本次客户原料仓','raw',501,true,true);
INSERT INTO %[1]s.orders(id,order_no,customer_id,delivery_mode,delivery_warehouse_code) VALUES (81601,'PR816-SALE',501,'customer_stock','DEV-E2E-A1');
INSERT INTO %[1]s.order_items(order_id,line_no,product_id,item_name,spec,qty,unit,bom_spec_id,bom_variant_id) VALUES(81601,1,910,'留厂生豆','1kg',20,'kg',7031,7032);
INSERT INTO %[1]s.stock_batches(batch_code,item_type,item_id,bom_spec_id,bom_variant_id,spec_g,owner_customer_id,qty_units,remaining_units) VALUES('PR816-ACTUAL','finished_product',910,7031,7032,0,501,8,8);`, schema))
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	for i := 0; i < 2; i++ {
		if err := customerstock.ReceiveProductionTx(ctx, tx, schema, 816, 910, 7031, 7032, 0, 8, "PR816:actual", "PR816-ACTUAL", "PR816-RAW", "PR816-SALE", "test"); err != nil {
			t.Fatal(err)
		}
	}
	var got int64
	if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT received_qty FROM %s.customer_stock_entitlements WHERE source_order_id=81601", schema)).Scan(&got); err != nil || got != 8 {
		t.Fatalf("actual customer warehouse receipt credited %d units, want 8; err=%v", got, err)
	}
	var count int
	if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT count(*) FROM %s.customer_stock_entitlement_receipts WHERE warehouse_code='PR816-RAW' AND receipt_key='PR816:actual'", schema)).Scan(&count); err != nil || count != 1 {
		t.Fatalf("receipt trace count %d, want 1; err=%v", count, err)
	}
}

func TestBulkRetainedSaleCreditsFractionalReceiptsOnce(t *testing.T) {
	ctx := context.Background()
	p, s := seedPR703StockProduct(t)
	if _, err := p.Exec(ctx, fmt.Sprintf(`
INSERT INTO %[1]s.production_bom_specs(id,bom_id,code,spec_key,name,inventory_unit) VALUES(8163,7030,'PR816-KG','KG','散装千克','kg');
INSERT INTO %[1]s.production_bom_version_variants(id,version_id,bom_spec_id,spec_name_snapshot,inventory_unit) VALUES (8164,7030,8163,'散装千克','kg');
INSERT INTO %[1]s.orders(id,order_no,customer_id,delivery_mode,delivery_warehouse_code) VALUES (81602,'PR816-WEIGHT',501,'customer_stock','DEV-E2E-A1');
INSERT INTO %[1]s.order_items(order_id,line_no,product_id,item_name,spec,qty,unit,bom_spec_id,bom_variant_id) VALUES(81602,1,910,'留厂生豆','1kg',2,'kg',8163,8164);`, s)); err != nil {
		t.Fatal(err)
	}
	for i, step := range []struct {
		g, received, free int64
		pending           float64
	}{{400, 0, 1, 1.6}, {600, 1, 1, 1}, {1000, 2, 0, 0}} {
		key := fmt.Sprintf("PR816-WEIGHT-%d", i)
		tx, err := p.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err = tx.Exec(ctx, fmt.Sprintf("INSERT INTO %s.stock_batches(batch_code,item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,qty_g,remaining_g) VALUES($1,'finished_product',910,8163,8164,501,$2,$2)", s), key, step.g); err != nil {
			t.Fatal(err)
		}
		for retry := 0; retry < 2; retry++ {
			if err = customerstock.ReceiveProductionWeightTx(ctx, tx, s, 816, 910, 8163, 8164, 0, 0, step.g, key, key, "DEV-E2E-A1", "PR816-WEIGHT", "test"); err != nil {
				t.Fatal(err)
			}
		}
		var received int64
		if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT received_qty FROM %s.customer_stock_entitlements WHERE source_order_id=81602", s)).Scan(&received); err != nil || received != step.received {
			t.Fatalf("step %d received=%d err=%v", i, received, err)
		}
		rows, err := customerstock.ListSupply(ctx, tx, s, 501, "", false)
		if err != nil {
			t.Fatal(err)
		}
		if step.free > 0 && (len(rows) != 1 || rows[0].AvailableQty != step.free || rows[0].PendingNativeQty != step.pending) {
			t.Fatalf("step %d rows=%+v", i, rows)
		}
		if step.pending == 0 && len(rows) != 0 {
			t.Fatalf("unexpected pending after receipt: %+v", rows)
		}
		if err = tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBulkRetainedMixedReceiptSharesOneBudgetAcrossSales(t *testing.T) {
	ctx := context.Background()
	p, s := seedPR703StockProduct(t)
	if _, err := p.Exec(ctx, fmt.Sprintf(`
INSERT INTO %[1]s.production_bom_specs(id,bom_id,code,spec_key,name,inventory_unit) VALUES(8163,7030,'PR816-KG','KG','散装千克','kg');
INSERT INTO %[1]s.production_bom_version_variants(id,version_id,bom_spec_id,spec_name_snapshot,inventory_unit) VALUES (8164,7030,8163,'散装千克','kg');
INSERT INTO %[1]s.orders(id,order_no,customer_id,delivery_mode,delivery_warehouse_code) VALUES
(81602,'PR816-MIXED-1',501,'customer_stock','DEV-E2E-A1'),(81603,'PR816-MIXED-2',501,'customer_stock','DEV-E2E-A1');
INSERT INTO %[1]s.order_items(order_id,line_no,product_id,item_name,spec,qty,unit,bom_spec_id,bom_variant_id) VALUES
(81602,1,910,'生豆','1kg',1,'kg',8163,8164),(81603,1,910,'生豆','1kg',2,'kg',8163,8164);
INSERT INTO %[1]s.stock_batches(batch_code,item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,qty_g,remaining_g) VALUES('PR816-MIXED','finished_product',910,8163,8164,501,1500,1500);`, s)); err != nil {
		t.Fatal(err)
	}
	tx, err := p.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err = customerstock.ReceiveProductionWeightTx(ctx, tx, s, 816, 910, 8163, 8164, 0, 1, 500, "mixed-receipt", "PR816-MIXED", "DEV-E2E-A1", "PR816-MIXED-1,PR816-MIXED-2", "test"); err != nil {
		t.Fatal(err)
	}
	var units, grams int64
	if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT SUM(quantity), SUM(loose_g) FROM %s.customer_stock_entitlement_receipts WHERE receipt_key='mixed-receipt'", s)).Scan(&units, &grams); err != nil || units != 1 || grams != 1500 {
		t.Fatalf("credited %d whole units, %dg across both sales; want 1 whole unit and 1500g total received: %v", units, grams, err)
	}
}
