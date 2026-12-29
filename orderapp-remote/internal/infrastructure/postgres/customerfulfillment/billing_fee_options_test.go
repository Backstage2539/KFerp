package customerfulfillment

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerfulfillment"
	sales "orderapp/internal/application/sales"
	salespg "orderapp/internal/infrastructure/postgres/sales"
	fulfillmenthttp "orderapp/internal/interfaces/http/customerfulfillment"
)

func TestUnbilledOptionsAndServiceSnapshotHTTP(t *testing.T) {
	r := seedBillingOrderDates(t)
	_, err := r.pool.Exec(context.Background(), fmt.Sprintf(`INSERT INTO %[1]s.fulfillment_order_fee_snapshots(order_id,customer_id,mode,quote_json) VALUES
 (360,840,'on_demand','{"settings_revision":3,"package_qty":3,"fixed_fee_cents":0,"per_package_fee_cents":50,"calculated_service_fee_cents":150,"service_fee_cents":200,"adjustment_reason":"private","fee_quote_token":"private"}'),
 (362,841,'stock','{"package_qty":2,"fixed_fee_cents":200,"per_package_fee_cents":50,"calculated_service_fee_cents":300,"service_fee_cents":300}')`, r.schema))
	if err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	fulfillmenthttp.RegisterRoutes(e, fulfillmenthttp.Dependencies{CustomerFulfillment: app.NewService(r)})
	get := func(params string) (page struct {
		Total      int `json:"total"`
		Selectable int `json:"selectable_total"`
		Options    []struct {
			Value string `json:"value"`
		} `json:"fee_options"`
		Rows []struct {
			ID  int64 `json:"source_id"`
			Fee *struct {
				Mode       string `json:"mode"`
				Qty        int    `json:"package_qty"`
				Rate       int    `json:"per_package_fee_cents"`
				Total      int    `json:"service_fee_cents"`
				Calculated int    `json:"calculated_service_fee_cents"`
			} `json:"service_fee"`
		} `json:"rows"`
	}) {
		t.Helper()
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/customer-fulfillment/840/billing/unbilled?"+params, nil))
		if rec.Code != 200 || strings.Contains(rec.Body.String(), "private") || json.Unmarshal(rec.Body.Bytes(), &page) != nil {
			t.Fatalf("unsafe response or invalid status: %d", rec.Code)
		}
		return
	}
	page := get("fee_type=direct_ship_service&limit=1")
	if page.Total != 2 || page.Selectable != 2 || len(page.Rows) != 1 || page.Rows[0].ID != 102 || len(page.Options) != 4 {
		t.Fatalf("filter must keep options across all pages: %+v", page)
	}
	fee := page.Rows[0].Fee
	if fee == nil || fee.Mode != "on_demand" || fee.Qty != 3 || fee.Rate != 50 || fee.Calculated != 150 || fee.Total != 200 {
		t.Fatalf("missing order snapshot %+v", fee)
	}
	if p := get("fee_type=direct_ship_service&limit=1&page=2"); p.Rows[0].Fee != nil {
		t.Fatal("another customer's snapshot exposed")
	}
	if p := get("date_from=2026-12-09&date_to=2026-12-09&fee_type=storage"); p.Total != 0 || len(p.Options) != 2 {
		t.Fatalf("date isolation %+v", p)
	}
}

func TestProcessingChargeOptionsBeforePagination(t *testing.T) {
	work := salespg.UnbilledProcessingItem{WorkOrderID: 101, WorkOrderNo: "WO-101", RequestNo: "PJ-3", BatchNo: "PJ-4", VersionNo: 10, Date: "2026-12-29", Lines: []sales.ProcessingBillingLine{
		{OperationID: 5, OperationName: "挂耳", FeeName: "挂耳加工费", Amount: 774},
		{OperationID: 5, OperationName: "挂耳", FeeName: "手封", Basis: "actual_units", Amount: 483.75},
		{OperationID: 7, OperationName: "包装", FeeName: "手封", Amount: 12.30},
	}}
	rows := appendProcessingCharges([]app.BillingCharge{{BillingSource: app.BillingSource{ChargeType: "order_goods"}, DueCents: 299}}, []salespg.UnbilledProcessingItem{work, {WorkOrderID: 102, NeedsReview: true}})
	rows = append(rows, app.BillingCharge{BillingSource: app.BillingSource{ChargeType: "purchase_processing"}, ConfirmationStatus: "pending_billing", DisplayAmountCents: 100},
		app.BillingCharge{BillingSource: app.BillingSource{ChargeType: "purchase_processing"}, ConfirmationStatus: "awaiting_completion", DisplayAmountCents: 25500})
	page := filterBillingCharges(rows, app.BillingQuery{Limit: 1})
	if page.Total != 7 || page.FulfillmentCents != 299 || page.ProcessingCents != 127105 || page.SelectableTotal != 1 || len(page.FeeOptions) != 6 {
		t.Fatalf("all charges %+v", page)
	}
	seen := map[string]bool{}
	for _, row := range rows[1:5] {
		if seen[row.ID] || row.DueCents != 0 || row.SourceType != "processing_work_order" {
			t.Fatalf("unexpected processing row %+v", row)
		}
		seen[row.ID] = true
	}
	for _, opt := range page.FeeOptions {
		if opt.Label != "挂耳 · 手封" {
			continue
		}
		p := filterBillingCharges(rows, app.BillingQuery{FeeType: opt.Value, Limit: 1})
		if len(p.FeeOptions) != 6 || p.Total != 1 || p.SelectableTotal != 0 || p.ProcessingCents != 48375 || p.Rows[0].Processing.BatchNo != "PJ-4" || p.Rows[0].Processing.Basis != "actual_units" {
			t.Fatalf("filtered %+v", p)
		}
		return
	}
	t.Fatal("missing processing fee option")
}

func TestProcessingAccessAndSelectionHTTP(t *testing.T) {
	r := seedBillingOrderDates(t)
	_, err := r.pool.Exec(context.Background(), fmt.Sprintf(`
 CREATE TABLE IF NOT EXISTS %[1]s.work_orders(id bigint PRIMARY KEY,work_order_no text,product_name text,customer_id bigint,status text,completed_at timestamptz,sales_spec_snapshot_json jsonb,processing_request_item_id bigint);
 CREATE TABLE IF NOT EXISTS %[1]s.processing_billing_work_orders(work_order_id bigint,run_kind text);
 INSERT INTO %[1]s.processing_job_requests(id,customer_id,request_no) VALUES(7,840,'PJ-LEGACY');
 INSERT INTO %[1]s.customer_processing_production_demands(request_id,customer_id,request_no,linked_work_order_id) VALUES(7,840,'PJ-LEGACY',70);
 INSERT INTO %[1]s.work_orders(id,work_order_no,product_name,customer_id,status,completed_at) VALUES(70,'WO-LEGACY','旧版挂耳',840,'completed',now());`, r.schema))
	if err != nil {
		t.Fatal(err)
	}
	for _, canRead := range []bool{false, true} {
		e := echo.New()
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c echo.Context) error { c.Set("basic_auth_admin", canRead); return next(c) }
		})
		fulfillmenthttp.RegisterRoutes(e, fulfillmenthttp.Dependencies{CustomerFulfillment: app.NewService(r)})
		res := httptest.NewRecorder()
		e.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/customer-fulfillment/840/billing/unbilled?fee_type=processing_work", nil))
		var p app.BillingPage
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &p) != nil {
			t.Fatalf("unbilled: %s", res.Body)
		}
		if !canRead {
			if p.Total != 0 || strings.Contains(res.Body.String(), "processing_work") {
				t.Fatal("processing info leaked")
			}
			continue
		}
		if p.Total != 1 || p.SelectableTotal != 0 || p.Rows[0].ConfirmationStatus != "needs_review" || p.Rows[0].SourceNo != "PJ-LEGACY" {
			t.Fatalf("legacy not flagged for review: %+v", p)
		}
		body, _ := json.Marshal(app.BillingPreviewCommand{Sources: []app.BillingSource{p.Rows[0].BillingSource}})
		req := httptest.NewRequest(http.MethodPost, "/api/customer-fulfillment/840/settlements/preview", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		res = httptest.NewRecorder()
		e.ServeHTTP(res, req)
		if res.Code != 400 && res.Code != 409 {
			t.Fatalf("processing preview %d %s", res.Code, res.Body)
		}
	}
}
