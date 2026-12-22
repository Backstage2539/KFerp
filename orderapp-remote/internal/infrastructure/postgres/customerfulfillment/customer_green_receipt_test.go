package customerfulfillment

import (
	"context"
	"fmt"
	"testing"
	"time"

	salesapp "orderapp/internal/application/sales"
	stockapp "orderapp/internal/application/stock"
	"orderapp/internal/infrastructure/postgres/customerstock"
	pc "orderapp/internal/infrastructure/postgres/productcreator"
	salespg "orderapp/internal/infrastructure/postgres/sales"
	stockpg "orderapp/internal/infrastructure/postgres/stock"
)

func TestGreenRetainedMaterialReceipt(t *testing.T) {
	pool, schema := seedPR703StockProduct(t)
	ctx := context.Background()
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(sql, schema)); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO %[1]s.warehouses(code,name,kind,customer_id,is_virtual,active) VALUES('RAW-A','甲原料仓','raw',501,true,true);
 UPDATE %[1]s.products SET product_kind='green_bean' WHERE id=910;
 UPDATE %[1]s.production_bom_version_variants SET inventory_unit='kg' WHERE id=7032;
 UPDATE %[1]s.production_bom_specs SET inventory_unit='kg' WHERE id=7031;
 UPDATE %[1]s.products SET unit_rule_override_json='{"default_sales_unit":"kg","inventory_unit":"kg","unit_conversion_json":{"kg":{"kg":1}}}' WHERE id=910;`)
	warehouseRepo := NewRepository(pool, schema)
	if err := warehouseRepo.validateRetainedPurchaseWarehouse(ctx, pool, 501, "RAW-A", false, 910); err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct{ owner, product int64 }{{502, 910}, {501, 911}} {
		if err := warehouseRepo.validateRetainedPurchaseWarehouse(ctx, pool, check.owner, "RAW-A", false, check.product); err == nil {
			t.Fatal("错选仓库或商品", check)
		}
	}
	price := 30.0
	product := int64(910)
	sale, err := salespg.NewRepository(pool, schema).SaveOrder(ctx, salesapp.SaveOrderCommand{CustomerID: 501, PayStatusID: 1, ShipStatusID: 1, OrderDate: time.Now(), DocumentDate: time.Now(), DeliveryMode: "customer_stock", DeliveryWarehouseCode: "RAW-A", Actor: "employee:703", Items: []salesapp.OrderItemCommand{{ProductID: &product, Name: "同款生豆", Units: 20, BomSpecID: 7031, BomVariantID: 7032, SalesUnit: "kg", ManualPrice: &price}}})
	if err != nil {
		t.Fatal(err)
	}
	count := func(sql string, args ...any) int64 {
		t.Helper()
		var n int64
		if err := pool.QueryRow(ctx, fmt.Sprintf(sql, schema), args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count("SELECT count(*) FROM %s.customer_green_receipts"); n != 0 {
		t.Fatal("promise created raw receipt")
	}
	exec(`INSERT INTO %[1]s.finished_inventory(product_id,bom_spec_id,bom_variant_id,spec_g,warehouse,owner_customer_id,onhand_loose_g)VALUES(910,7031,7032,0,'RAW-A',501,20000);
 INSERT INTO %[1]s.stock_batches(batch_code,item_type,item_id,item_name,bom_spec_id,bom_variant_id,spec_g,owner_customer_id,qty_g,remaining_g,quality_status)VALUES('SRC','finished_product',910,'同款生豆',7031,7032,0,501,20000,20000,'passed')`)
	receive := func(key string, g int64) {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if err = customerstock.ReceiveProductionTx(ctx, tx, schema, 806, 910, 7031, 7032, 0, 0, key, "SRC", "RAW-A", sale.OrderNo, "test", g); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	existing := count("INSERT INTO %s.materials(code,name,kind,unit,cost_unit,owner_customer_id,is_customer_supplied) VALUES('RAW-501','同款生豆','green_bean','kg','kg',501,true) RETURNING id")
	binding := pc.NewRepository(pool, schema)
	if err := binding.BindGreenReceiptMaterial(ctx, 502, product, existing, "test"); err == nil {
		t.Fatal("another customer bound the material")
	}
	for i := 0; i < 2; i++ {
		if err := binding.BindGreenReceiptMaterial(ctx, 501, product, existing, "test"); err != nil {
			t.Fatal(err)
		}
	}
	receive("first", 5500)
	receive("first", 5500)
	receive("second", 14500)
	if n := count("SELECT sum(quantity_g) FROM %s.customer_green_receipts"); n != 20000 {
		t.Fatal(n)
	}
	if n := count("SELECT sum(onhand_g) FROM %s.materials WHERE owner_customer_id=501"); n != 0 {
		t.Fatal(n)
	}
	if n := count("SELECT sum(qty_g) FROM %s.material_batch_locations WHERE warehouse='RAW-A'"); n != 20000 {
		t.Fatal(n)
	}
	if n := count("SELECT remaining_g FROM %s.stock_batches WHERE batch_code='SRC'"); n != 0 {
		t.Fatal(n)
	}
	if n := count("SELECT onhand_loose_g FROM %s.finished_inventory WHERE warehouse='RAW-A'"); n != 0 {
		t.Fatal(n)
	}
	if n := count("SELECT received_qty FROM %s.customer_stock_entitlements WHERE source_order_id=$1", sale.OrderID); n != 20 {
		t.Fatal(n)
	}
	material := count("SELECT material_id FROM %s.customer_green_sale_materials WHERE customer_id=501 AND product_id=910")
	if material != existing {
		t.Fatal("duplicate green material", material, existing)
	}
	stock := stockapp.NewService(stockpg.NewRepository(pool, schema))
	brought := stockapp.CustomerMaterialReceipt{CustomerID: 501, MaterialID: material, Warehouse: "RAW-A", LotNo: "CUST-10", Unit: "kg", QtyG: 10000, RequestKey: "delivery"}
	for i := 0; i < 2; i++ {
		if _, err := stock.ReceiveCustomerMaterial(ctx, brought, "test"); err != nil {
			t.Fatal(err)
		}
	}
	if n := count("SELECT sum(l.qty_g) FROM %[1]s.material_batch_locations l JOIN %[1]s.material_batches b ON b.id=l.material_batch_id WHERE b.owner_customer_id=501 AND b.material_id=$1 AND l.warehouse='RAW-A'", material); n != 30000 {
		t.Fatal("combined available raw weight", n)
	}
	inventory, err := stock.ListWarehouseInventory(ctx, stockapp.WarehouseInventoryQuery{Warehouse: "RAW-A", CustomerID: 501, ItemType: "material", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	var total int64
	sources := map[string]int{}
	for _, line := range inventory.Rows {
		if line.ItemID != material {
			continue
		}
		lot := line.CustomerLot
		if lot == nil || lot.OwnerID != 501 || lot.OwnerName == "" || lot.DocumentNo == "" || line.BatchCode == "" || lot.AvailableG != line.QtyG {
			t.Fatalf("incomplete lot: %+v details=%+v", line, lot)
		}
		total += lot.AvailableG
		sources[lot.Source]++
	}
	if total != 30000 || sources["留厂购豆"] != 2 || sources["客户来料"] != 1 {
		t.Fatalf("inventory %d %+v", total, sources)
	}
	held := inventory.Rows[0].BatchID
	if _, err := pool.Exec(ctx, fmt.Sprintf("UPDATE %s.material_batches SET quality_status='hold' WHERE id=$1", schema), held); err != nil {
		t.Fatal(err)
	}
	checked, err := stock.ListWarehouseInventory(ctx, stockapp.WarehouseInventoryQuery{Warehouse: "RAW-A", CustomerID: 501, ItemType: "material", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, line := range checked.Rows {
		if line.BatchID == held {
			found = true
			if line.QtyG <= 0 || line.CustomerLot == nil || line.CustomerLot.AvailableG != 0 {
				t.Fatalf("质检冻结的实物不应可领：%+v", line)
			}
		}
	}
	if !found {
		t.Fatal("冻结批次应仍显示账存")
	}
	other, err := stock.ListWarehouseInventory(ctx, stockapp.WarehouseInventoryQuery{CustomerID: 502, ItemType: "material", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range other.Rows {
		if line.CustomerLot != nil && line.CustomerLot.OwnerID == 501 {
			t.Fatal("其他货主看到了甲的批次")
		}
	}
	brought.CustomerID = 502
	brought.RequestKey = "wrong"
	if _, err = stock.ReceiveCustomerMaterial(ctx, brought, "test"); err == nil {
		t.Fatal("cross-customer receipt accepted")
	}
}
