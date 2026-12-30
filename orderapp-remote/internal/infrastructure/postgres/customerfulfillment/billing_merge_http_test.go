package customerfulfillment

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerfulfillment"
	fulfillmenthttp "orderapp/internal/interfaces/http/customerfulfillment"
)

func TestMergeIssuedBillsHTTPWithLateOrder(t *testing.T) {
	r := seedMergeIssuedBills(t)
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("operator_employee", "merge-tester")
			c.Set("basic_auth_admin", true)
			return next(c)
		}
	})
	fulfillmenthttp.RegisterRoutes(e, fulfillmenthttp.Dependencies{CustomerFulfillment: app.NewService(r)})
	call := func(method, path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/api/customer-fulfillment/840/billing/bills/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		e.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s returned %d %s", method, path, rec.Code, rec.Body.String())
		}
		return rec
	}
	call("GET", "merged?bill_ids=701,704", "", 409)
	call("GET", "merged?bill_ids=701,701", "", 409)
	var p, b app.BillingBill
	if err := json.Unmarshal(call("GET", "merged?bill_ids=707,701,702&order_date_sort=desc", "", 200).Body.Bytes(), &p); err != nil || p.DueAmountCents != 241220 || len(p.MergedBills) != 3 {
		t.Fatalf("preview %v %v", p, err)
	}
	body := fmt.Sprintf(`{"bill_ids":[707,701,702],"merge_version":%q,"idempotency_key":"http-merge"}`, p.MergeVersion)
	if err := json.Unmarshal(call("POST", "merge", body, 200).Body.Bytes(), &b); err != nil || b.BatchID <= 0 || !strings.HasPrefix(b.SettlementNo, "CBM-840-") || b.DueAmountCents != 241220 {
		t.Fatalf("merge %v %v", b, err)
	}
	call("GET", "701.xlsx", "", 409)
	for ext, signature := range map[string]string{"pdf": "%PDF", "xlsx": "PK"} {
		r := call("GET", fmt.Sprintf("%d.%s", b.BatchID, ext), "", 200)
		if !strings.Contains(r.Header().Get("Content-Disposition"), b.SettlementNo+"."+ext) || !bytes.HasPrefix(r.Body.Bytes(), []byte(signature)) {
			t.Fatalf("bad download %s", ext)
		}
	}
}
