package stock

import (
	"context"
	"fmt"
	"testing"

	stockapp "orderapp/internal/application/stock"
)

func TestCustomerStockViewUsesOwnerAcrossSharedWarehouses(t *testing.T) {
	pool, schema := setupUnifiedStockDocumentTest(t)
	ctx := context.Background()
	repo := NewRepository(pool, schema)
	mustExecStockSQL(t, ctx, pool, fmt.Sprintf(`
CREATE TABLE %[1]s.business_groups(id bigint, name text);
CREATE TABLE %[1]s.business_group_items(id bigint, name text);
CREATE TABLE %[1]s.business_group_assignments(id bigint,group_id bigint,group_item_id bigint,usage_key text,object_key text,object_id bigint,object_ref text);
CREATE TABLE %[1]s.production_bom_specs(id bigint,name text,inventory_unit text);
CREATE TABLE %[1]s.production_bom_version_variants(id bigint,bom_spec_id bigint,spec_name_snapshot text,inventory_unit text);
UPDATE %[1]s.warehouses SET customer_id=11 WHERE code='wip';
INSERT INTO %[1]s.material_batches(batch_code,material_id,owner_customer_id,remaining_g)
VALUES('MB-A',1,11,111),('MB-B',1,12,222),('MB-F',1,0,333);
INSERT INTO %[1]s.material_batch_locations(material_batch_id,batch_code,material_id,warehouse,qty_g)
SELECT id,batch_code,material_id,CASE WHEN batch_code='MB-A' THEN 'raw_materials' ELSE 'wip' END,remaining_g FROM %[1]s.material_batches;
INSERT INTO %[1]s.stock_batches(batch_code,item_type,item_id,item_name,owner_customer_id,remaining_units)
VALUES ('FP-A','finished_product',9,'同名',11,4),('FP-B','finished_product',9,'同名',12,5);
INSERT INTO %[1]s.stock_ledger_entries(source_batch_code,item_type,item_id,item_name,owner_customer_id,warehouse)
SELECT batch_code,item_type,item_id,item_name,owner_customer_id,'finished_goods' FROM %[1]s.stock_batches;
INSERT INTO %[1]s.finished_inventory(product_id,spec_g,warehouse,owner_customer_id,onhand_units)
VALUES(9,123,'finished_goods',11,8),(9,456,'wip',12,7);
`, schema))
	inv, err := repo.ListWarehouseInventory(ctx, stockapp.WarehouseInventoryQuery{CustomerID: 11, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	codes := map[string]bool{}
	for _, row := range inv.Rows {
		codes[row.BatchCode] = true
		if row.Warehouse == "wip" {
			t.Errorf("another owner's inventory leaked: %+v", row)
		}
	}
	if inv.Total != 3 || !codes["MB-A"] || !codes["FP-A"] || !codes[""] {
		t.Fatalf("customer inventory: %+v", inv)
	}
	all, err := repo.ListWarehouseInventory(ctx, stockapp.WarehouseInventoryQuery{Limit: 50})
	if err != nil || all.Total != 7 {
		t.Fatalf("factory inventory: %+v %v", all, err)
	}
	material, err := repo.ListMaterialBatches(ctx, stockapp.MaterialBatchQuery{CustomerID: 11, Q: "MB-", Limit: 1})
	if err != nil || material.Total != 1 || len(material.Rows) != 1 || material.Rows[0].BatchCode != "MB-A" {
		t.Fatalf("material batches: %+v %v", material, err)
	}
	batches, err := repo.ListBatches(ctx, stockapp.BatchQuery{CustomerID: 11, Q: "同名", Limit: 1})
	if err != nil || batches.Total != 1 || len(batches.Rows) != 1 || batches.Rows[0].BatchCode != "FP-A" {
		t.Fatalf("stock batches: %+v %v", batches, err)
	}
	ledger, err := repo.ListLedger(ctx, stockapp.LedgerQuery{CustomerID: 11, Q: "同名", Limit: 1})
	if err != nil || ledger.Total != 1 || len(ledger.Rows) != 1 || ledger.Rows[0].SourceBatchCode != "FP-A" {
		t.Fatalf("ledger: %+v %v", ledger, err)
	}
}

func TestCustomerStockDocumentsFilterBeforeTotalsAndPaging(t *testing.T) {
	pool, schema := setupUnifiedStockDocumentTest(t)
	ctx := context.Background()
	repo := NewRepository(pool, schema)
	mustExecStockSQL(t, ctx, pool, fmt.Sprintf(`
INSERT INTO %[1]s.stock_entries(id,entry_no,purpose) VALUES(1,'SE-1','material_transfer'),(2,'SE-2','material_transfer'),(3,'SE-3','material_transfer');
INSERT INTO %[1]s.stock_entry_items(stock_entry_id,owner_customer_id,target_owner_customer_id,qty_units,total_cost)
VALUES (1,11,0,1,3),(1,12,0,2,6),(2,0,11,3,9),(3,12,0,4,12);
INSERT INTO %[1]s.material_receipts(material_id,qty_g,unit_cost,status,operator,note) VALUES(1,1000,42,'submitted','old','历史原料入库');
`, schema))
	for offset := 0; offset < 2; offset++ {
		rows, err := repo.ListStockDocuments(ctx, stockapp.StockDocumentQuery{CustomerID: 11, Limit: 1, Offset: offset})
		if err != nil || rows.Total != 2 || len(rows.Rows) != 1 || rows.Rows[0].ID != int64(2-offset) || rows.Rows[0].ItemCount != 1 || rows.Rows[0].TotalQtyUnits != int64(3-offset*2) || rows.Rows[0].TotalCost != float64(9-offset*6) {
			t.Fatalf("offset %d: %+v, err=%v", offset, rows, err)
		}
	}
	all, err := repo.ListStockDocuments(ctx, stockapp.StockDocumentQuery{Limit: 50})
	if err != nil || all.Total != 4 {
		t.Fatalf("factory stock documents: %+v %v", all, err)
	}
}
