package customerfulfillment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v4"

	productionapp "orderapp/internal/application/production"
	salesapp "orderapp/internal/application/sales"
	"orderapp/internal/infrastructure/postgres/customerstock"
	productionpg "orderapp/internal/infrastructure/postgres/production"
	salespg "orderapp/internal/infrastructure/postgres/sales"
	saleshttp "orderapp/internal/interfaces/http/sales"
)

func TestEmployeeRetainedWarehouseTypesThroughSalesAndProduction(t *testing.T) {
	pool, schema := seedPR703StockProduct(t)
	ctx := context.Background()
	_, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.warehouses (code,name,kind,customer_id,is_virtual,active) VALUES
		  ('PR805-RAW','客户生豆仓','raw',501,true,true),
		  ('PR805-ROAST','客户熟豆仓','wip',501,true,true),
		  ('PR805-OFF','停用的客户仓','raw',501,true,false);
	`, schema))
	if err != nil {
		t.Fatal(err)
	}

	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("basic_auth_admin", true)
			c.Set("employee_id", int64(703))
			c.Set("actor", "employee:703")
			return next(c)
		}
	})
	saleshttp.RegisterRoutes(e, saleshttp.Dependencies{Sales: salesapp.NewService(salespg.NewRepository(pool, schema))})
	submit := func(warehouse string) *httptest.ResponseRecorder {
		t.Helper()
		payload := map[string]any{
			"customer_id": 501, "order_date": time.Now().Format("2006-01-02"),
			"pay_status_id": 1, "ship_status_id": 1, "delivery_mode": "customer_stock", "delivery_warehouse_code": warehouse,
			"product_id": []string{"910"}, "bom_spec_id": []string{"7031"}, "bom_variant_id": []string{"7032"},
			"item_name": []string{"留厂测试商品"}, "qty": []string{"2"}, "sales_unit": []string{"bag"},
			"tier_id": []string{"manual"}, "price_selection_mode": []string{"manual"}, "unit_price": []string{"30"},
		}
		data, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/order", bytes.NewReader(data))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}

	for _, warehouse := range []string{"PR805-RAW", "PR805-ROAST", "DEV-E2E-A1"} {
		t.Run(warehouse, func(t *testing.T) {
			rec := submit(warehouse)
			if rec.Code != 200 {
				t.Fatalf("save retained sales order: %d %s", rec.Code, rec.Body.String())
			}
			var saved struct {
				ID int64  `json:"order_id"`
				No string `json:"order_no"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &saved); err != nil || saved.ID <= 0 {
				t.Fatalf("missing order identity: %s (%v)", rec.Body.String(), err)
			}
			var dest, entitlementDest, status, auditWarehouse string
			var owner, promised, received int64
			if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT o.delivery_warehouse_code, e.warehouse_code, o.delivery_status, e.customer_id, e.promised_qty, e.received_qty,
				COALESCE((SELECT new_value::jsonb->>'delivery_warehouse_code' FROM %[1]s.audit_logs WHERE entity_type='order' AND entity_id=o.id AND action='create' ORDER BY id DESC LIMIT 1),'')
				FROM %[1]s.orders o JOIN %[1]s.customer_stock_entitlements e ON e.source_order_id=o.id WHERE o.id=$1`, schema), saved.ID).
				Scan(&dest, &entitlementDest, &status, &owner, &promised, &received, &auditWarehouse); err != nil {
				t.Fatal(err)
			}
			if dest != warehouse || entitlementDest != warehouse || status != "pending_receipt" || owner != 501 || promised != 2 || received != 0 || auditWarehouse != warehouse {
				t.Fatalf("retained warehouse facts: order=%q entitlement=%q status=%q owner=%d promised=%d received=%d audit=%q", dest, entitlementDest, status, owner, promised, received, auditWarehouse)
			}

			plan, err := productionpg.NewRepository(pool, schema).PlanSummary(ctx, productionapp.PlanSummaryQuery{CustomerID: 501})
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, row := range plan.Rows {
				if row.ProductID != 910 || !strings.Contains(row.OrderNos, saved.No) {
					continue
				}
				var frozen struct {
					CustomerID      int64  `json:"customer_id"`
					TargetWarehouse string `json:"target_warehouse"`
				}
				if err := json.Unmarshal([]byte(row.SalesSpecSnapshotJSON), &frozen); err != nil {
					t.Fatalf("decode production demand snapshot: %v", err)
				}
				if frozen.TargetWarehouse == warehouse && frozen.CustomerID == 501 {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("production demand does not carry order %q's warehouse %q: %+v", saved.No, warehouse, plan.Rows)
			}

			// Simulate the already-posted production batch, then exercise the receipt
			// hook that settles this sale's saved entitlement in the output transaction.
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			batch := "PR805-BATCH-" + warehouse
			if _, err := tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.stock_batches
				(batch_code,item_type,item_id,item_name,bom_spec_id,bom_variant_id,spec_g,owner_customer_id,qty_units,remaining_units,quality_status)
				VALUES($1,'finished_product',910,'留厂测试商品',7031,7032,0,501,2,2,'passed')`, schema), batch); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 2; i++ {
				if err := customerstock.ReceiveProductionTx(ctx, tx, schema, 805, 910, 7031, 7032, 0, 2, batch, batch, warehouse, saved.No, "employee:703"); err != nil {
					t.Fatal(err)
				}
			}
			var receiptDest string
			if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT o.delivery_status,e.received_qty,r.warehouse_code
				FROM %[1]s.orders o JOIN %[1]s.customer_stock_entitlements e ON e.source_order_id=o.id
				JOIN %[1]s.customer_stock_entitlement_receipts r ON r.entitlement_id=e.id WHERE o.id=$1`, schema), saved.ID).Scan(&status, &received, &receiptDest); err != nil {
				t.Fatal(err)
			}
			if status != "received" || received != 2 || receiptDest != warehouse {
				t.Fatalf("posted receipt: status=%q received=%d dest=%q", status, received, receiptDest)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, warehouse := range []string{"DEV-E2E-B1", "PR805-OFF", "raw_materials", ""} {
		rec := submit(warehouse)
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), "留厂交付必须选择当前客户") {
			t.Fatalf("invalid destination %q: %d %s", warehouse, rec.Code, rec.Body.String())
		}
	}
	var validOrders int
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %s.orders WHERE delivery_mode='customer_stock'`, schema)).Scan(&validOrders); err != nil || validOrders != 3 {
		t.Fatalf("partially committed invalid orders: count=%d err=%v", validOrders, err)
	}
}
