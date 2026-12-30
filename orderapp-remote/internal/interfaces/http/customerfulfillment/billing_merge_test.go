package customerfulfillment

import (
	"context"
	"github.com/labstack/echo/v4"
	"net/http/httptest"
	app "orderapp/internal/application/customerfulfillment"
	"slices"
	"strings"
	"testing"
)

type mergeFake struct {
	fakeCustomerFulfillmentService
	cmd app.MergeIssuedBillsCommand
}

func (s *mergeFake) PreviewBillMerge(_ context.Context, c int64, ids []int64) (app.BillingBill, error) {
	s.cmd = app.MergeIssuedBillsCommand{CustomerID: c, BillIDs: ids}
	return app.BillingBill{Status: "merge_preview", MergeVersion: "version"}, nil
}
func (s *mergeFake) MergeIssuedBills(_ context.Context, cmd app.MergeIssuedBillsCommand) (app.BillingBill, error) {
	s.cmd = cmd
	return app.BillingBill{Status: "confirmed", SettlementResult: app.SettlementResult{BatchID: 123}}, nil
}
func TestBillMergeAPI(t *testing.T) {
	for _, allowed := range []bool{false, true} {
		f := &mergeFake{}
		e := echo.New()
		permissions := []string{"stock.read"}
		if allowed {
			permissions = append(permissions, "stock.write")
		}
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c echo.Context) error { c.Set("employee_id", int64(23)); c.Set("actor", "tester"); return next(c) }
		})
		RegisterRoutes(e, Dependencies{CustomerFulfillment: f, Authz: historyEmployeePermissions{codes: permissions}})
		get := func(method, path, body string) *httptest.ResponseRecorder {
			req := httptest.NewRequest(method, "/api/customer-fulfillment/74/billing/bills/"+path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			return rec
		}
		preview := get("GET", "merged?bill_ids=2,4&order_date_sort=asc", "")
		if allowed && (preview.Code != 200 || !strings.Contains(preview.Body.String(), "merge_preview") || !slices.Equal(f.cmd.BillIDs, []int64{2, 4})) {
			t.Fatal(preview.Code, preview.Body.String())
		}
		submit := get("POST", "merge", `{"customer_id":99,"actor":"attacker","bill_ids":[2,4],"merge_version":"version","idempotency_key":"key"}`)
		if !allowed {
			if submit.Code != 403 || preview.Code != 403 || f.cmd.CustomerID != 0 {
				t.Fatalf("permissions: %d, %d", preview.Code, submit.Code)
			}
			continue
		}
		if submit.Code != 200 || f.cmd.Actor != "tester" || f.cmd.CustomerID != 74 || f.cmd.MergeVersion != "version" || f.cmd.IdempotencyKey != "key" || !slices.Equal(f.cmd.BillIDs, []int64{2, 4}) {
			t.Fatal(submit.Code, f.cmd)
		}
		if r := get("GET", "merged?bill_ids=1,bad", ""); r.Code != 400 {
			t.Fatal("invalid id", r.Code)
		}
		f.billResult = app.BillingBill{Status: "merged", MergedIntoID: 123}
		if r := get("GET", "2.pdf", ""); r.Code != 409 {
			t.Fatal("old bill exported", r.Code)
		}
	}
}

func TestMergedBillPortalUsesNewNumberOnly(t *testing.T) {
	b := app.BillingBill{Status: "confirmed", SettlementResult: app.SettlementResult{CustomerID: 74, BatchID: 42, SettlementNo: "CBM-74-new", Lines: []app.SettlementLineSummary{{ID: 111, SourceSettlementNo: "CB-74-old"}}}, MergedBills: []app.BillingBill{{SettlementResult: app.SettlementResult{BatchID: 1, SettlementNo: "CB-74-old"}}}}
	f := &fakeCustomerFulfillmentService{billResult: b, billsResult: app.BillingBillsPage{Rows: []app.BillingBill{b}}, customerOverviewResult: app.CustomerPortalOverview{CustomerID: 74, Capabilities: []string{"settlement"}}}
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error { c.Set("employee_id", int64(23)); return next(c) }
	})
	RegisterRoutes(e, Dependencies{CustomerFulfillment: f})
	check := func(path string, code int) {
		t.Helper()
		r := httptest.NewRecorder()
		e.ServeHTTP(r, httptest.NewRequest("GET", "/api/customer-processing/portal/fulfillment/billing/bills"+path, nil))
		if r.Code != code || strings.Contains(r.Body.String(), "CB-74-old") || code == 200 && !strings.Contains(r.Body.String(), "CBM-74-new") {
			t.Fatalf("path %s: %d %s", path, r.Code, r.Body.String())
		}
	}
	check("", 200)
	check("/42", 200)
	check("?status=merged", 403)
	f.billResult.Status = "merged"
	check("/1", 409)
	check("/1.xlsx", 409)
}
