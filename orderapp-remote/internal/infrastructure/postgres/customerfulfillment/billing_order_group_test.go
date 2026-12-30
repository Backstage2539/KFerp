package customerfulfillment

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerfulfillment"
	api "orderapp/internal/interfaces/http/customerfulfillment"
)

func TestBillingGroupedOrderHTTPPaging(t *testing.T) {
	r := seedBillingOrderDates(t)
	e := echo.New()
	api.RegisterRoutes(e, api.Dependencies{CustomerFulfillment: app.NewService(r)})
	type pageResult struct {
		app.BillingPage
		Orders int `json:"order_total"`
		Fees   int `json:"fee_total"`
	}
	read := func(q string) pageResult {
		t.Helper()
		w := httptest.NewRecorder()
		e.ServeHTTP(w, httptest.NewRequest("GET", "/api/customer-fulfillment/840/billing/unbilled?limit=1&"+q, nil))
		var p pageResult
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &p) != nil {
			t.Fatalf("page %s: %d %.300s", q, w.Code, w.Body.String())
		}
		return p
	}
	if p := read(""); p.Total != 7 || len(p.Rows) != 1 {
		t.Fatalf("old client changed: %+v", p)
	}
	seen := map[int64]bool{}
	for i, want := range []struct {
		id int64
		n  int
	}{{0, 1}, {0, 1}, {360, 2}, {362, 3}, {0, 0}} {
		page := read(fmt.Sprintf("group_orders=1&group_processing=1&page=%d", i+1))
		if page.Orders != 2 || page.Total != 4 || page.Fees != 7 || len(page.Rows) != want.n || page.SelectableTotal != 7 || page.FulfillmentCents != 5130 {
			t.Fatalf("page %d: %+v", i+1, page)
		}
		for _, l := range page.Rows {
			if l.OrderID != want.id || seen[l.SourceID] || want.id == 0 && l.Detail != nil || want.id > 0 && (l.Detail == nil || l.Detail.OrderID != want.id) {
				t.Fatalf("wrong group or duplicate: %+v", l)
			}
			seen[l.SourceID] = true
		}
	}
	if len(seen) != 7 {
		t.Fatal(seen)
	}
	p := read("group_orders=1&fee_type=shipping&page=2")
	if p.Total != 3 || p.Orders != 2 || p.Fees != 3 || p.FulfillmentCents != 2930 || len(p.Rows) != 1 || p.Rows[0].SourceNo != "SF-360" {
		t.Fatalf("filtered page: %+v", p)
	}
}
