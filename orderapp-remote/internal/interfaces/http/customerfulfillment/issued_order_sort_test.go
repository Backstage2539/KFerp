package customerfulfillment

import (
	"bytes"
	"encoding/json"
	"github.com/labstack/echo/v4"
	"github.com/xuri/excelize/v2"
	"net/http"
	"net/http/httptest"
	app "orderapp/internal/application/customerfulfillment"
	"strings"
	"testing"
)

func TestIssuedOrderSortHTTP(t *testing.T) {
	svc := &fakeCustomerFulfillmentService{}
	svc.billResult.Lines = []app.SettlementLineSummary{
		{ID: 1, OccurredAt: "2026-11-29", ChargeType: "shipping"},
		{ID: 2, OccurredAt: "2026-12-27", ChargeType: "shipping"},
		{ID: 3, OccurredAt: "2026-12-27", ChargeType: "shipping"},
		{ID: 4, ChargeType: "shipping"},
	}
	e := echo.New()
	RegisterRoutes(e, Dependencies{CustomerFulfillment: svc})
	get := func(path string, code int) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/customer-fulfillment/149/billing/bills"+path, nil))
		if rec.Code != code {
			t.Errorf("%s status=%d want=%d", path, rec.Code, code)
		}
		return rec
	}
	for _, tc := range []struct {
		sort string
		ids  []int64
	}{{"desc", []int64{2, 3, 1, 4}}, {"asc", []int64{1, 2, 3, 4}}, {"", []int64{1, 2, 3, 4}}} {
		var got app.BillingBill
		if err := json.Unmarshal(get("/88?order_date_sort="+tc.sort, 200).Body.Bytes(), &got); err != nil || len(got.Lines) != 4 {
			t.Fatalf("detail failed: %v", err)
		}
		for i, id := range tc.ids {
			if got.Lines[i].ID != id {
				t.Errorf("sort %s at %d got %d want %d", tc.sort, i, got.Lines[i].ID, id)
			}
		}
	}
	if svc.billResult.Lines[0].ID != 1 {
		t.Error("mutated original lines")
	}
	x, err := excelize.OpenReader(get("/88.xlsx?order_date_sort=desc", 200).Body)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	if d, err := x.GetCellValue("费用明细", "B8"); d != "2026-12-27" || err != nil {
		t.Errorf("first exported date %s: %v", d, err)
	}
	pdf := get("/88.pdf?order_date_sort=desc&unstamped=1", 200)
	if !strings.HasPrefix(pdf.Header().Get("Content-Type"), "application/pdf") || !bytes.HasPrefix(pdf.Body.Bytes(), []byte("%PDF")) {
		t.Error("PDF download failed")
	}
	for _, path := range []string{"", "/88", "/88.pdf", "/88/pdf-settings"} {
		get(path+"?order_date_sort=bogus", 400)
	}
}
