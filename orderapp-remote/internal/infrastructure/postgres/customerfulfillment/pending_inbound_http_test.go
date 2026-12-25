package customerfulfillment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerfulfillment"
	portalapp "orderapp/internal/application/customerportal"
	salesapp "orderapp/internal/application/sales"
	"orderapp/internal/infrastructure/postgres/customerstock"
	postgressales "orderapp/internal/infrastructure/postgres/sales"
	portalhttp "orderapp/internal/interfaces/http/customerportal"
	saleshttp "orderapp/internal/interfaces/http/sales"
)

type inventoryBookingPrincipal struct{ portalhttp.Service }

func (inventoryBookingPrincipal) Me(context.Context, string) (portalapp.CurrentContext, error) {
	return portalapp.CurrentContext{CurrentCustomerID: 501, MiniUserID: 711, Capabilities: []portalapp.Capability{{Code: portalapp.CapabilityInventoryCustody, Enabled: true}, {Code: portalapp.CapabilityDirectShip, Enabled: true}}}, nil
}
func TestCustomerPendingInboundBookingHTTP(t *testing.T) {
	pool, schema := seedPR703StockProduct(t)
	seedPR706FrozenWeightMaterials(t, pool, schema)
	configurePR703StockFees(t, pool, schema, 7031)
	ctx := context.Background()
	_, err := pool.Exec(ctx, fmt.Sprintf(`
 INSERT INTO %[1]s.orders(id,order_no,customer_id,delivery_mode,delivery_warehouse_code) VALUES
 (81701,'PENDING-SALE-1',501,'customer_stock','DEV-E2E-A1'),
 (81702,'PENDING-SALE-2',501,'customer_stock','DEV-E2E-A1'),(81704,'OTHER-CUSTOMER-SALE',502,'customer_stock','DEV-E2E-B1');
 INSERT INTO %[1]s.order_items(order_id,product_id,bom_spec_id,bom_variant_id,item_name,qty,unit) VALUES
 (81701,910,7031,7032,'客户挂耳',20,'袋'),(81702,910,7031,7032,'客户挂耳',100,'袋'),(81704,910,7031,7032,'他客商品',30,'袋');`, schema))
	if err != nil {
		t.Fatal(err)
	}
	svc := app.NewService(NewRepository(pool, schema))
	sales := salesapp.NewService(postgressales.NewRepository(pool, schema))
	svc.UseSalesOrderService(sales)
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error { c.Set("employee_id", int64(703)); return next(c) }
	})
	saleshttp.RegisterRoutes(e, saleshttp.Dependencies{Sales: sales})
	portalhttp.RegisterRoutes(e, portalhttp.Dependencies{CustomerPortal: inventoryBookingPrincipal{}, CustomerFulfillment: svc})
	call := func(method, path string, body any, status int, out any) {
		t.Helper()
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(encoded))
		req.Header.Set(echo.HeaderAuthorization, "Bearer inventory-test")
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s %s: HTTP %d: %s", method, path, rec.Code, rec.Body.String())
		}
		if out != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	inventory := func(physical, occupied float64, pending, booked float64, free int64) int64 {
		t.Helper()
		var data struct {
			Rows    []app.CustomerAssetInventory `json:"rows"`
			Pending []app.CustomerPendingInbound `json:"pending_inbound"`
		}
		call(http.MethodGet, "/api/mini/customer-inventory/assets?customer_id=999", nil, http.StatusOK, &data)
		if physical == 0 && len(data.Rows) != 0 || physical > 0 && (len(data.Rows) != 1 || data.Rows[0].TotalQty != physical || data.Rows[0].OccupiedQty != occupied || data.Rows[0].Warehouses[0].TotalQty != physical) {
			t.Fatalf("physical rows: %+v", data.Rows)
		}
		for _, row := range data.Pending {
			if row.OrderID == 81704 {
				t.Fatal("another customer's sale was visible")
			}
		}
		for _, row := range data.Pending {
			if row.OrderID == 81701 {
				if pending == 0 || row.PendingInboundQty != pending || row.PendingReservedQty != booked || row.AvailableToReserveQty != free || row.OrderableQty != int64(physical-occupied)+free || row.CanReserveDispatch != (free > 0) {
					t.Fatalf("pending entitlement: %+v", row)
				}
				return row.EntitlementID
			}
		}
		if pending != 0 {
			t.Fatalf("missing source entitlement: %+v", data.Pending)
		}
		return 0
	}
	id := inventory(0, 0, 20, 0, 20)
	cmd := app.MiniDirectShipCommand{SourceEntitlementID: id, FreightProtocol: "deferred_freight_v1", FulfillmentMode: "stock", IdempotencyKey: "CHOSEN-PENDING", RecipientName: "测试客户", RecipientPhone: "13800000000", Province: "云南省", City: "大理市", DetailAddress: "测试路", Items: []app.MiniDirectShipItemCommand{{ProductID: 910, BomSpecID: 7031, BomVariantID: 7032, Qty: 21}}}
	var preview app.MiniDirectShipPreview
	call(http.MethodPost, "/api/mini/direct-ship/preview", cmd, http.StatusOK, &preview)
	if preview.CanSubmit || !preview.NeedsTopup {
		t.Fatal("used rights from another sale")
	}
	var strangerID int64
	if err = pool.QueryRow(ctx, fmt.Sprintf("SELECT id FROM %s.customer_stock_entitlements WHERE source_order_id=81704", schema)).Scan(&strangerID); err != nil {
		t.Fatal(err)
	}
	cmd.Items[0].Qty = 20
	call(http.MethodPost, "/api/mini/direct-ship/preview", cmd, http.StatusOK, &preview)
	cmd.PriceQuoteToken, cmd.FeeQuoteToken = preview.PriceQuoteToken, preview.FeeQuoteToken
	cmd.SourceEntitlementID = strangerID
	call(http.MethodPost, "/api/mini/direct-ship/preview", cmd, http.StatusBadRequest, nil)
	call(http.MethodPost, "/api/mini/direct-ship/requests", cmd, http.StatusBadRequest, nil)
	assertMiniDirectShipCount(t, pool, schema, "customer_direct_ship_requests", "customer_id=501", 0)
	cmd.SourceEntitlementID = id
	book := func(key string, qty int64) app.MiniDirectShipRequest {
		t.Helper()
		cmd.IdempotencyKey = key
		cmd.Items[0].Qty = qty
		call(http.MethodPost, "/api/mini/direct-ship/preview", cmd, http.StatusOK, &preview)
		if !preview.CanSubmit || preview.StockReady {
			t.Fatalf("prebooking preview %+v", preview)
		}
		cmd.PriceQuoteToken, cmd.FeeQuoteToken = preview.PriceQuoteToken, preview.FeeQuoteToken
		var req app.MiniDirectShipRequest
		call(http.MethodPost, "/api/mini/direct-ship/requests", cmd, http.StatusCreated, &req)
		if req.ID <= 0 || req.OrderID <= 0 {
			t.Fatalf("missing order identity %+v", req)
		}
		return req
	}
	cancel := book("CANCEL-PREBOOK", 3)
	inventory(0, 0, 20, 3, 17)
	if _, err = cancelDirectShipResolutionFixture(ctx, pool, schema, 501, cancel.ID, "customer_cancel", "employee:703"); err != nil {
		t.Fatal(err)
	}
	inventory(0, 0, 20, 0, 20)
	req := book("CHOSEN-PENDING", 20)
	inventory(0, 0, 20, 20, 0)
	receive := func(batch string, units int64) {
		t.Helper()

		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		_, err = tx.Exec(ctx, fmt.Sprintf(`
 UPDATE %[1]s.finished_inventory SET onhand_units=onhand_units+$1 WHERE product_id=910 AND warehouse='DEV-E2E-A1' AND bom_spec_id=7031;`, schema), units)
		if err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.stock_batches(batch_code,item_type,item_id,owner_customer_id,bom_spec_id,bom_variant_id,qty_units,remaining_units,quality_status) VALUES($1,'finished_product',910,501,7031,7032,$2::bigint,$2::bigint,'pass')`, schema), batch, units)
		if err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,warehouse,owner_customer_id,bom_spec_id,bom_variant_id,source_batch_code,qty_change_units,qty_after_units) VALUES('finished_product',910,'DEV-E2E-A1',501,7031,7032,$1,$2::bigint,(SELECT onhand_units FROM %[1]s.finished_inventory WHERE product_id=910 AND warehouse='DEV-E2E-A1' AND bom_spec_id=7031))`, schema), batch, units)
		if err != nil {
			t.Fatal(err)
		}
		if err = customerstock.ReceiveProductionTx(ctx, tx, schema, 817, 910, 7031, 7032, 0, units, batch, batch, "DEV-E2E-A1", "PENDING-SALE-1", "employee:703"); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	shipPath := fmt.Sprintf("/api/orders/%d/shipping-tracking", req.OrderID)
	tracking := map[string]string{"tracking_no": "SF-PENDING-20"}
	receive("PENDING-8", 8)
	inventory(8, 8, 12, 12, 0)
	call(http.MethodPost, shipPath, tracking, http.StatusBadRequest, nil)
	inventory(8, 8, 12, 12, 0)
	receive("PENDING-12", 12)
	inventory(20, 20, 0, 0, 0)
	call(http.MethodPost, shipPath, tracking, http.StatusOK, nil)
	inventory(0, 0, 0, 0, 0)
	assertMiniDirectShipCount(t, pool, schema, "stock_batches", "batch_code IN ('PENDING-8','PENDING-12') AND remaining_units=0", 2)
}

func TestCustomerPhysicalInventoryFindsLooseGreenInActualWarehouse(t *testing.T) {
	pool, schema := seedPR703StockProduct(t)
	ctx := context.Background()
	_, err := pool.Exec(ctx, fmt.Sprintf(`
 INSERT INTO %[1]s.warehouses(code,name,kind,customer_id,is_virtual,active) VALUES('ACTUAL-RAW','客户原料','raw',501,true,true);
 UPDATE %[1]s.products SET product_kind='green_bean' WHERE id=910;
 UPDATE %[1]s.production_bom_specs SET inventory_unit='kg' WHERE id=7031;
 UPDATE %[1]s.production_bom_version_variants SET inventory_unit='kg' WHERE id=7032;
 INSERT INTO %[1]s.finished_inventory(product_id,bom_spec_id,bom_variant_id,spec_g,warehouse,owner_customer_id,onhand_loose_g) VALUES(910,7031,7032,0,'ACTUAL-RAW',501,30625);
 INSERT INTO %[1]s.stock_batches(batch_code,item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,qty_g,remaining_g,quality_status) VALUES('RAW-30.625','finished_product',910,7031,7032,501,30625,30625,'pass');
 INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,warehouse,source_batch_code,qty_change_g,qty_after_g) VALUES('finished_product',910,7031,7032,501,'ACTUAL-RAW','RAW-30.625',30625,30625);
 INSERT INTO %[1]s.orders(id,order_no,customer_id,delivery_mode,delivery_warehouse_code) VALUES(81703,'SPLIT-60',501,'customer_stock','DEV-E2E-A1');
 INSERT INTO %[1]s.order_items(order_id,product_id,bom_spec_id,bom_variant_id,qty,unit,material_unit_weight_g) VALUES(81703,910,7031,7032,60,'kg',1000);`, schema))
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err = customerstock.ReceiveProductionWeightTx(ctx, tx, schema, 81703, 910, 7031, 7032, 0, 0, 30625, "RAW-30625", "RAW-30.625", "ACTUAL-RAW", "SPLIT-60", "test"); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool, schema)
	stock, err := repo.ListCustomerAssetInventory(ctx, app.CustomerAssetInventoryQuery{CustomerID: 501, PhysicalOnly: true})
	if err != nil || len(stock) != 1 {
		t.Fatalf("physical green %+v: %v", stock, err)
	}
	if stock[0].TotalQty != 30.625 || len(stock[0].Warehouses) != 1 || stock[0].Warehouses[0].WarehouseCode != "ACTUAL-RAW" || stock[0].Warehouses[0].TotalQty != 30.625 || len(stock[0].Batches) != 1 || stock[0].Batches[0].BatchNo != "RAW-30.625" {
		t.Fatalf("raw warehouse balance %+v", stock[0])
	}
	pending, err := repo.ListCustomerPendingInbound(ctx, 501)
	if err != nil || len(pending) != 1 || pending[0].PendingInboundQty != 29.375 || pending[0].OrderableQty != 29 || pending[0].PendingReservedQty != 0 {
		t.Fatalf("remaining rights %+v: %v", pending, err)
	}
	ledger, err := repo.ListCustomerAssetInventoryLedger(ctx, app.CustomerAssetInventoryLedgerQuery{CustomerID: 501, InventoryType: "finished_product", ItemID: 910, BomSpecID: 7031, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, l := range ledger {
		if l.BatchNo == "RAW-30.625" && l.WarehouseCode == "ACTUAL-RAW" && l.QuantityDelta == 30.625 {
			found = true
		}
	}
	if !found {
		t.Fatalf("actual receipt missing from ledger %+v", ledger)
	}
	qty, err := repo.ListInventoryDispatchAvailable(ctx, 501, []app.MiniDirectShipItemCommand{{ProductID: 910, BomSpecID: 7031}})
	if err != nil || len(qty) != 1 || qty[0] != 0 {
		t.Fatalf("raw warehouse offered immediate dispatch: %v (%v)", qty, err)
	}
	_, err = pool.Exec(ctx, fmt.Sprintf(`
 UPDATE %[1]s.finished_inventory SET onhand_loose_g=1300 WHERE product_id=910 AND bom_spec_id=7031 AND warehouse='DEV-E2E-A1';
 INSERT INTO %[1]s.stock_batches(batch_code,item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,qty_g,remaining_g,quality_status)
 SELECT b,'finished_product',910,7031,7032,501,650,650,'pass' FROM (VALUES('LOOSE-650-A'),('LOOSE-650-B')) x(b);
 INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,warehouse,source_batch_code,qty_change_g,qty_after_g)
 VALUES('finished_product',910,7031,7032,501,'DEV-E2E-A1','LOOSE-650-A',650,650),('finished_product',910,7031,7032,501,'DEV-E2E-A1','LOOSE-650-B',650,1300);
`, schema))
	if err != nil {
		t.Fatal(err)
	}
	pending, err = repo.ListCustomerPendingInbound(ctx, 501)
	if err != nil || len(pending) != 1 || pending[0].OrderableQty != 30 {
		t.Fatalf("two 650g lots in the dispatch warehouse plus 29 bookable kg: %+v (%v)", pending, err)
	}
}
