package customerfulfillment

import (
	"context"
	"fmt"
	"testing"

	app "orderapp/internal/application/customerfulfillment"
)

func TestCustomerPackagingClassificationIncludesLegacyConsumables(t *testing.T) {
	pool, schema, repo := inventoryScopeFixture(t)
	ctx := context.Background()
	_, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.warehouses(code,name,kind,customer_id,is_virtual) VALUES
		 ('cust-raw','客供原料','raw',501,true),('cust-pack','客供包材','packaging',501,true);
		INSERT INTO %[1]s.materials(id,code,name,kind,unit,cost_unit,owner_customer_id,is_semi_finished) VALUES
		 (7811,'M1','商标-咖啡豆袋-227g','other','pic','pic',501,false),
		 (7812,'M2','手包挂耳-挂耳包','other','pic','pic',501,false),
		 (7813,'M3','手包挂耳烘焙豆','other','kg','kg',501,false),
		 (7814,'M4','挂耳包用粉','other','kg','kg',501,true),
		 (7815,'M5','专用耗材','other','pic','pic',501,false),
		 (7816,'M6','糖块','other','pic','pic',501,false),
		 (7817,'M7','印刷耗材A','other','pic','pic',501,false);
		INSERT INTO %[1]s.business_groups(id,name) VALUES (8871,'客户供料');
		INSERT INTO %[1]s.business_group_items(id,group_id,name) VALUES (8872,8871,'通用物料');
		INSERT INTO %[1]s.customer_product_catalog_nodes(customer_id,source_group_id,source_item_id,name) VALUES
		 (501,8871,8872,'挂耳包材'),(501,8871,8873,'非目标节点'),(502,8871,8872,'其他物料');
		INSERT INTO %[1]s.business_group_assignments(group_id,group_item_id,usage_key,object_key,object_id)
		 VALUES (8871,8872,'material_catalog','material',7817);
		INSERT INTO %[1]s.material_classification_groups(id,name) VALUES (78,'客户包材');
		INSERT INTO %[1]s.material_classification_assignments(material_id, group_id) VALUES (7815,78);
		INSERT INTO %[1]s.material_batches(id,batch_code,material_id,owner_customer_id,qty_g,remaining_g,quality_status)
		 SELECT id,code,id,501,onhand_g,onhand_g,'passed' FROM %[1]s.materials WHERE id BETWEEN 7811 AND 7817;
		INSERT INTO %[1]s.material_batch_locations(material_batch_id,batch_code,material_id,warehouse,qty_g,qty_units)
		 SELECT id,code,id,'cust-raw',CASE WHEN unit='kg' THEN 6450 ELSE 0 END, CASE WHEN unit='pic' THEN 500 ELSE 0 END
		 FROM %[1]s.materials WHERE id BETWEEN 7811 AND 7817;
		INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,warehouse,owner_customer_id,qty_change_units,qty_after_units)
		 VALUES('material',7811,'cust-raw',501,500,500);
	`, schema))
	if err != nil {
		t.Fatal(err)
	}
	check := func(kind string, want int) []app.CustomerAssetInventory {
		t.Helper()
		rows, err := repo.ListCustomerAssetInventory(ctx, app.CustomerAssetInventoryQuery{CustomerID: 501, InventoryType: kind})
		if err != nil || len(rows) != want {
			t.Fatalf("category=%q rows=%d want=%d err=%v", kind, len(rows), want, err)
		}
		return rows
	}
	for _, row := range check("packaging", 4) {
		if row.ItemID != 7811 && row.ItemID != 7812 && row.ItemID != 7815 && row.ItemID != 7817 || row.Unit != "个" || row.PhysicalAvailableQty != 500 {
			t.Fatalf("unexpected packaging row %+v", row)
		}
	}
	check("green_bean", 2)
	check("semi_finished", 1)
	check("", 7)
	ledger, err := repo.ListCustomerAssetInventoryLedger(ctx, app.CustomerAssetInventoryLedgerQuery{CustomerID: 501, InventoryType: "packaging", ItemID: 7811, Limit: 5})
	if err != nil || len(ledger) != 1 || ledger[0].Unit != "个" || ledger[0].QuantityDelta != 500 {
		t.Fatalf("packaging ledger=%+v err=%v", ledger, err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf("INSERT INTO %s.customer_material_classification_settings(customer_id,mode,updated_by) VALUES (501,'default','test')", schema)); err != nil {
		t.Fatal(err)
	}
	check("packaging", 3)
	check("green_bean", 3)
	if _, err := pool.Exec(ctx, fmt.Sprintf("UPDATE %s.warehouses SET active=false WHERE code='cust-pack'", schema)); err != nil {
		t.Fatal(err)
	}
	check("packaging", 0)
	check("green_bean", 6)
}

func TestCustomerStockCatalogRespectsCurrentCustomerCategory(t *testing.T) {
	pool, schema := seedPR703StockProduct(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		UPDATE %[1]s.products SET product_kind='generic' WHERE id=910;
		INSERT INTO %[1]s.orders(id,order_no,customer_id,delivery_mode,delivery_warehouse_code) VALUES
		  (88701,'TEST-CATALOG-CATEGORY',501,'customer_stock','DEV-E2E-A1');
		INSERT INTO %[1]s.order_items(order_id,line_no,product_id,bom_spec_id,bom_variant_id,item_name,spec,qty,unit,unit_price,line_total)
		  VALUES(88701,1,910,7031,7032,'454g','454g',20,'袋',30,600);
		INSERT INTO %[1]s.customer_product_catalog_nodes(id,customer_id,source_group_id,source_item_id,name)
		  VALUES (88711,501,883,884,'熟豆'),(88712,502,883,884,'其他客户专属分类'),(88713,501,883,885,'已取消绑定');
		INSERT INTO %[1]s.product_customer_references(product_id,customer_id,customer_catalog_node_id)
		  VALUES (910,501,88711),(910,502,88712);
		INSERT INTO %[1]s.product_customer_references(product_id,customer_id,customer_catalog_node_id,active)
		  VALUES (910,501,88713,false);
	`, schema)); err != nil {
		t.Fatal(err)
	}
	catalog, err := NewRepository(pool, schema).MiniDirectShipCatalog(ctx, app.MiniDirectShipCatalogQuery{CustomerID: 501, FulfillmentMode: "stock"})
	if err != nil || len(catalog.ProductFamilies) != 1 {
		t.Fatalf("stock catalog=%+v err=%v", catalog, err)
	}
	family := catalog.ProductFamilies[0]
	if len(catalog.Categories) != 1 || catalog.Categories[0].Label != "熟豆" || family["product_type_name"] != "熟豆" || len(family["specs"].([]map[string]any)) != 1 {
		t.Fatalf("wrong stock classification or duplicate matched SKUs: %+v", family)
	}
}

func TestCustomerMaterialNameFallbackOnlyWithoutExplicitGroup(t *testing.T) {
	scope := app.CustomerInventoryScope{InventoryTypes: []string{"green_bean", "packaging"}}
	for _, tt := range []struct{ classification, want string }{
		{"原料", "raw_material"},
		{"熟豆", "raw_material"},
		{"客户辅料", "raw_material"},
		{"", "packaging"},
		{"其他物料", "packaging"},
		{"物料档案默认分组 其他", "packaging"},
		{"未分类", "packaging"},
	} {
		if got := customerMaterialGroup(scope, "other", false, "pic", "咖啡豆袋", tt.classification); got != tt.want {
			t.Errorf("group=%q got=%s want=%s", tt.classification, got, tt.want)
		}
	}
}

func TestCustomerPackagingAfterWarehouseTransfer(t *testing.T) {
	pool, schema, repo := inventoryScopeFixture(t)
	ctx := context.Background()
	_, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.warehouses(code,name,kind,customer_id,is_virtual) VALUES
		 ('cust-raw','客户原料仓','raw',501,true),('cust-pack','客户包材仓','packaging',501,true),
		 ('other-pack','其他客户仓','packaging',501,true),('factory-pack','工厂仓','packaging',0,false);
		INSERT INTO %[1]s.materials(id,code,name,kind,unit,cost_unit,owner_customer_id) VALUES
		 (7821,'B1','227g印刷耗材','other','pic','pic',501),(7822,'R1','糖块','other','pic','pic',501);
		INSERT INTO %[1]s.business_groups(id,name) VALUES (8871,'客户供料');
		INSERT INTO %[1]s.business_group_items(id,group_id,name) VALUES (8872,8871,'通用物料');
		INSERT INTO %[1]s.customer_product_catalog_nodes(customer_id,source_group_id,source_item_id,name)
		 VALUES (501,8871,8872,'咖啡豆包材');
		INSERT INTO %[1]s.business_group_assignments(group_id,group_item_id,usage_key,object_key,object_id)
		 VALUES (8871,8872,'material_catalog','material',7821);
		INSERT INTO %[1]s.material_batches(id,batch_code,material_id,owner_customer_id,quality_status) VALUES
		 (7821,'B',7821,501,'unchecked'),(7822,'R',7822,501,'passed'),(7823,'X',7821,502,'passed');
		INSERT INTO %[1]s.material_batch_locations(material_batch_id,batch_code,material_id,warehouse,qty_units) VALUES
		 (7821,'B',7821,'cust-raw',100),(7821,'B',7821,'cust-pack',400),
		 (7821,'B',7821,'other-pack',10),(7821,'B',7821,'factory-pack',20),
		 (7822,'R',7822,'cust-pack',30),(7823,'X',7821,'cust-pack',40);
		INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,warehouse,owner_customer_id,qty_change_units)
		 VALUES('material',7821,'cust-raw',501,-400),('material',7821,'cust-pack',501,400);
		-- Simulate a historical warehouse rebind after the balance was recorded.
		UPDATE %[1]s.warehouses SET customer_id=502 WHERE code='other-pack';
	`, schema))
	if err != nil {
		t.Fatal(err)
	}
	check := func(filter string, locations int) {
		t.Helper()
		rows, err := repo.ListCustomerAssetInventory(ctx, app.CustomerAssetInventoryQuery{CustomerID: 501, InventoryType: filter, PhysicalOnly: true})
		if err != nil || len(rows) != 1 {
			t.Errorf("filter=%q rows=%+v err=%v", filter, rows, err)
			return
		}
		row := rows[0]
		if row.ItemID != 7821 || row.InventoryType != "packaging" || row.TotalQty != 500 || row.PhysicalAvailableQty != 500 ||
			len(row.Warehouses) != locations || len(row.Batches) != locations {
			t.Errorf("expected 500 packages across %d locations, got %+v", locations, row)
			return
		}
		if locations == 1 && (row.Warehouses[0].WarehouseCode != "cust-pack" || row.Batches[0].WarehouseCode != "cust-pack" || row.Batches[0].BatchID != 7821) {
			t.Fatalf("transferred batch missing from packaging warehouse: %+v", row)
		}
	}
	check("", 2)
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		UPDATE %[1]s.material_batch_locations SET qty_units=CASE warehouse WHEN 'cust-pack' THEN 500 ELSE 0 END
		WHERE material_batch_id=7821 AND warehouse IN ('cust-raw','cust-pack')
	`, schema)); err != nil {
		t.Fatal(err)
	}
	check("", 1)
	check("packaging", 1)
	if _, err := pool.Exec(ctx, fmt.Sprintf("UPDATE %s.warehouses SET active=false WHERE code='cust-raw'", schema)); err != nil {
		t.Fatal(err)
	}
	check("packaging", 1)
	ledger, err := repo.ListCustomerAssetInventoryLedger(ctx, app.CustomerAssetInventoryLedgerQuery{CustomerID: 501, InventoryType: "packaging", ItemID: 7821, Limit: 5})
	if err != nil || len(ledger) != 1 || ledger[0].WarehouseCode != "cust-pack" || ledger[0].QuantityDelta != 400 {
		t.Fatalf("packaging warehouse ledger=%+v err=%v", ledger, err)
	}
}
