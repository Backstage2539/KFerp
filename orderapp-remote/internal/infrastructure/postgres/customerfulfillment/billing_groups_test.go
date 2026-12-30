package customerfulfillment

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"

	app "orderapp/internal/application/customerfulfillment"
	sales "orderapp/internal/application/sales"
	pg "orderapp/internal/infrastructure/postgres/sales"
	api "orderapp/internal/interfaces/http/customerfulfillment"
)

func TestProcessingGroupBeforePagination(t *testing.T) {
	work := pg.UnbilledProcessingItem{RequestNo: "PJ-3", WorkOrderID: 273, WorkOrderNo: "WO-273", BatchNo: "PJ-4", Lines: []sales.ProcessingBillingLine{
		{RuleID: 3, OperationID: 3, OperationName: "烘焙", FeeName: "烘焙费", Amount: 266.37},
		{RuleID: 4, OperationID: 4, OperationName: "包装", FeeName: "制袋装盒", Amount: 2100},
	}}
	rows := appendProcessingCharges(nil, []pg.UnbilledProcessingItem{work})
	rows = append(rows, app.BillingCharge{BillingSource: app.BillingSource{ChargeType: "order_goods"}, DueCents: 500})
	q := app.BillingQuery{GroupProcessing: true, Limit: 1}
	for _, tc := range []struct {
		fee   string
		total int
		cents int64
	}{{"", 2, 236637}, {"processing_work:3:烘焙费", 1, 26637}} {
		q.FeeType = tc.fee
		page := filterBillingCharges(rows, q)
		if page.Total != tc.total || page.ProcessingCents != tc.cents || len(page.Rows) != 1 || page.Rows[0].DisplayAmountCents != tc.cents {
			t.Fatalf("missing grouped subtotal: %+v", page)
		}
		b, _ := json.Marshal(page.Rows[0])
		var group struct {
			Items []app.BillingCharge `json:"processing_items"`
			Full  int64               `json:"processing_total_cents"`
		}
		if json.Unmarshal(b, &group) != nil || len(group.Items) != 2 || group.Full != 236637 || group.Items[1].Processing.BatchNo != "PJ-4" {
			t.Fatalf("lost sibling operation: %s", b)
		}
	}
}

func TestFinanceUnbilledCannotExposeGoods(t *testing.T) {
	r := seedBillingOrderDates(t)
	for _, admin := range []bool{false, true} {
		e := echo.New()
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c echo.Context) error { c.Set("basic_auth_admin", admin); return next(c) }
		})
		api.RegisterRoutes(e, api.Dependencies{CustomerFulfillment: app.NewService(r)})
		w := httptest.NewRecorder()
		e.ServeHTTP(w, httptest.NewRequest("GET", "/api/finance/customer-processing-billing/unbilled/840", nil))
		var page app.BillingPage
		if !admin && w.Code != 403 || admin && (w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &page) != nil || page.Total != 0 || len(page.FeeOptions) != 0) {
			t.Fatalf("admin %v: %d %s", admin, w.Code, w.Body)
		}
	}
}

func TestUnbilledExcludesReversedProcessingFromFulfillment(t *testing.T) {
	r := seedBillingOrderDates(t)
	ctx := context.Background()
	_, err := r.pool.Exec(ctx, fmt.Sprintf(`ALTER TABLE %[1]s.customer_fee_items ADD COLUMN IF NOT EXISTS processing_billing_run_id bigint;
    UPDATE %[1]s.customer_fee_items SET processing_billing_run_id=731 WHERE id=105`, r.schema))
	if err != nil {
		t.Fatal(err)
	}
	page, err := r.ListUnbilledCharges(ctx, app.BillingQuery{CustomerID: 840, DateFrom: "2026-12-28", DateTo: "2026-12-28", GroupProcessing: true, Page: 1, Limit: 50})
	if err != nil || page.Total != 1 || len(page.Rows) != 1 || page.Rows[0].SourceID != 104 {
		t.Fatalf("processing fee leaked to regular settlement: %+v %v", page, err)
	}
}
