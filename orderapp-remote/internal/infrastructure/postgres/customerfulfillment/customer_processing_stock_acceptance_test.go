package customerfulfillment

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	app "orderapp/internal/application/customerfulfillment"
	stockapp "orderapp/internal/application/stock"
	portal "orderapp/internal/infrastructure/postgres/customerportal"
	stockpg "orderapp/internal/infrastructure/postgres/stock"
)

func TestProcessingCustodyStockAcceptance(t *testing.T) {
	pool, schema := seedPR703StockProduct(t)
	ctx := context.Background()
	if err := portal.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	exec := func(t *testing.T, sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(sql, schema)); err != nil {
			t.Fatal(err)
		}
	}
	exec(t, `UPDATE %[1]s.warehouses SET is_virtual=true WHERE code='DEV-E2E-A1';
 UPDATE %[1]s.products SET product_kind='roasted_bean',is_processing_product=true,customer_id=501 WHERE id=910;
 UPDATE %[1]s.production_bom_specs SET inventory_unit='kg' WHERE id=7031;
 UPDATE %[1]s.production_bom_version_variants SET inventory_unit='kg' WHERE id=7032;
 UPDATE %[1]s.finished_inventory SET onhand_loose_g=1000 WHERE product_id=910 AND bom_spec_id=7031;
 INSERT INTO %[1]s.stock_batches(id,batch_code,item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,qty_g,remaining_g,quality_status) VALUES(8701,'LOOSE-KG','finished_product',910,7031,7032,501,1000,1000,'pass');
 INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,bom_spec_id,bom_variant_id,warehouse,owner_customer_id,source_batch_code,source_batch_id,qty_change_g,qty_after_g)
 VALUES('finished_product',910,7031,7032,'DEV-E2E-A1',501,'LOOSE-KG','RCPT-1',2000,2000),('finished_product',910,7031,7032,'DEV-E2E-A1',501,'LOOSE-KG','ISSUE-2',-2000,0),('finished_product',910,7031,7032,'DEV-E2E-A1',501,'LOOSE-KG','RCPT-3',1000,1000);
 INSERT INTO %[1]s.work_orders(id,work_order_no,running_item_id,product_id,bom_spec_id,bom_variant_id,status) VALUES(8701,'WO-LOOSE',8701,910,7031,7032,'completed');
 INSERT INTO %[1]s.processing_job_requests(id,customer_id,request_no,status)VALUES(8701,501,'PJ-LOOSE','planned');
 INSERT INTO %[1]s.processing_job_request_items(id,request_id,line_no,product_id,bom_spec_id,bom_variant_id,inventory_unit,target_qty,target_warehouse,linked_work_order_id) VALUES(8701,8701,1,910,7031,7032,'kg',5,'DEV-E2E-A1',8701);`)
	r := NewRepository(pool, schema)
	t.Run("finished work closes projection", func(t *testing.T) {
		rows, err := r.ListCustomerAssetInventory(ctx, app.CustomerAssetInventoryQuery{CustomerID: 501, InventoryType: "finished_product"})
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			if row.ProductID == 910 && row.BomSpecID == 7031 {
				if row.InProductionQty != 0 || row.DisplayCategory != "semi_finished" {
					t.Fatalf("completed work still in production %v", row.InProductionQty)
				}
				return
			}
		}
		t.Fatal("missing physical roasted stock")
	})
	t.Run("bulk is blocked in regular stock dispatch", func(t *testing.T) {
		cmd := app.MiniDirectShipCommand{CustomerID: 501, FulfillmentMode: "stock", Items: []app.MiniDirectShipItemCommand{{ProductID: 910, BomSpecID: 7031, BomVariantID: 7032, Qty: 1}}}
		preview, err := r.PreviewMiniDirectShip(ctx, cmd)
		if err == nil && len(preview.Shortages) == 0 {
			t.Fatalf("loose kg accepted for regular dispatch: %+v", preview)
		}
		if _, err = r.PrepareMiniDirectShipOrder(ctx, cmd); err == nil || !strings.Contains(err.Error(), "散装熟豆") {
			t.Fatalf("submission preparation accepted or obscured intermediate stock: %v", err)
		}
		cmd.FreightProtocol = "deferred_freight_v1"
		if _, err = r.QuoteFulfillmentFees(ctx, app.MiniFulfillmentFeeCommand(cmd)); err == nil || !strings.Contains(err.Error(), "散装熟豆") {
			t.Fatalf("fee quote failed to enforce stock role: %v", err)
		}
		if _, err = r.SubmitPreparedMiniDirectShipOrder(ctx, app.PreparedMiniDirectShipOrder{Command: cmd, RequestHash: "replay"}, app.SubmitCustomerDirectShipOrderCommand{CustomerID: 501}); err == nil || !strings.Contains(err.Error(), "散装熟豆") {
			t.Fatalf("stock submit transaction failed to reject intermediate stock: %v", err)
		}
		cat, err := r.MiniDirectShipCatalog(ctx, app.MiniDirectShipCatalogQuery{CustomerID: 501, FulfillmentMode: "stock"})
		if err != nil {
			t.Fatal(err)
		}
		for _, family := range cat.ProductFamilies {
			for _, spec := range family["specs"].([]map[string]any) {
				if spec["bom_spec_id"] == int64(7031) {
					t.Fatal("bulk spec in dispatch catalog")
				}
			}
		}
	})
	t.Run("replenishment plan for customer material shortage is visible", func(t *testing.T) {
		exec(t, `INSERT INTO %[1]s.customer_processing_supply_reservations(id,customer_id,consumer_request_item_id,component_type,component_id,supplier_product_id,supplier_bom_spec_id,supplier_unit_factor,required_g,converted_g,shortfall_g,status)
 VALUES(8702,501,8701,'material',920,910,7031,1000,9800,9600,200,'shortfall');
 INSERT INTO %[1]s.production_plans(id,plan_no,customer_id,status)VALUES(8702,'PP-TRACE',501,'draft'),(8703,'PP-FOREIGN',502,'draft');
 INSERT INTO %[1]s.production_replenishment_plan_links(production_plan_id,production_plan_item_id,source_work_order_id,consumer_work_order_id,material_id,owner_customer_id)VALUES(8702,8702,8704,8701,920,501),(8703,8703,8704,8701,920,502)`)
		detail, err := portal.NewRepository(pool, schema).GetProcessingRequest(ctx, 501, 8701)
		if err != nil {
			t.Fatal(err)
		}
		if detail.Status != "completed" || detail.RemainingReservableQty != 0 {
			t.Fatalf("terminal shortfall reopened: %+v", detail)
		}
		payload, _ := json.Marshal(detail.Items)
		if !strings.Contains(string(payload), "PP-TRACE") || strings.Contains(string(payload), "PP-FOREIGN") {
			t.Fatalf("customer shortage misses the correct plan: %s", payload)
		}
	})
	t.Run("weight ledger movements", func(t *testing.T) {
		rows, err := r.ListCustomerAssetInventoryLedger(ctx, app.CustomerAssetInventoryLedgerQuery{CustomerID: 501, InventoryType: "finished_product", ItemID: 910, BomSpecID: 7031, Limit: 3})
		if err != nil || len(rows) != 3 {
			t.Fatalf("rows %v err %v", rows, err)
		}
		for i, row := range rows {
			b, _ := json.Marshal(row)
			var props map[string]any
			_ = json.Unmarshal(b, &props)
			if row.Unit != "kg" || row.QuantityDelta != []float64{1, -2, 2}[i] || props["balance_after"] != []float64{1, 0, 2}[i] || row.SourceNo != []string{"RCPT-3", "ISSUE-2", "RCPT-1"}[i] {
				t.Fatalf("movement[%d] = %s", i, b)
			}
		}
	})
	t.Run("posted other material enters customer raw stock", func(t *testing.T) {
		exec(t, `INSERT INTO %[1]s.warehouses(code,name,kind,active,is_virtual,customer_id)VALUES('CUSTOMER-RAW','客户原料仓','raw',true,true,501);
 INSERT INTO %[1]s.materials(id,code,name,kind,unit,owner_customer_id)VALUES(8791,'CUSTOMER-OTHER','普咖2号','other','kg',501)`)
		svc := stockapp.NewService(stockpg.NewRepository(pool, schema))
		cmd := stockapp.CustomerMaterialReceipt{CustomerID: 501, MaterialID: 8791, Warehouse: "CUSTOMER-RAW", LotNo: "CUSTOMER-LOT", Unit: "kg", QtyG: 50000, RequestKey: "custody-proof"}
		receipt, err := svc.ReceiveCustomerMaterial(ctx, cmd, "库管")
		if err != nil {
			t.Fatal(err)
		}
		again, err := svc.ReceiveCustomerMaterial(ctx, cmd, "库管")
		if err != nil || again.ID != receipt.ID {
			t.Fatal("duplicate receipt", err)
		}
		rows, err := app.NewService(r).ListCustomerAssetInventory(ctx, app.CustomerAssetInventoryQuery{CustomerID: 501, InventoryType: "raw_material"})
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].AvailableQty != 50 || len(rows[0].Batches) != 1 || rows[0].Batches[0].BatchNo != receipt.Items[0].BatchCode {
			t.Fatalf("posted receipt absent from raw assets: %+v", rows)
		}
	})
}
