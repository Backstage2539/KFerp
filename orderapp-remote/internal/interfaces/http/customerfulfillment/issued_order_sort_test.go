package customerfulfillment

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/xuri/excelize/v2"
	app "orderapp/internal/application/customerfulfillment"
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

func TestBillingPortraitSettingsScopeAndBounds(t *testing.T) {
	svc := &fakeCustomerFulfillmentService{}
	svc.billingPDFSettings = app.ApplyBillingSealDefault(app.BillingPDFSettings{SealAssetID: 1, Placements: []app.BillingPDFPlacement{{PageNumber: 4, X: 675, Y: 75, Width: 105, Height: 105}}}, true)
	e := echo.New()
	RegisterRoutes(e, Dependencies{CustomerFulfillment: svc})
	send := func(method, body string, code int) app.BillingPDFSettings {
		t.Helper()
		req := httptest.NewRequest(method, "/api/customer-fulfillment/149/billing/bills/88/pdf-settings?order_date_sort=desc", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		var s app.BillingPDFSettings
		if rec.Code != code || json.Unmarshal(rec.Body.Bytes(), &s) != nil {
			t.Fatalf("status %d %s", rec.Code, rec.Body.String())
		}
		return s
	}
	got := send("GET", "", 200)
	if got.LayoutNotice == "" || len(got.Placements) != 1 || got.Placements[0].PageNumber != 1 || svc.billingPDFSettings.Placements[0].PageNumber != 4 {
		t.Fatalf("preview %+v", got)
	}
	send("PUT", `{"layout_version":2,"seal_asset_id":1,"placements":[{"page_number":2,"x":10,"y":10,"width":50,"height":50}]}`, 400)
	send("PUT", `{"layout_version":2,"seal_asset_id":1,"placements":[{"page_number":1,"x":550,"y":10,"width":50,"height":50}]}`, 400)
	saved := send("PUT", `{"layout_version":2,"seal_asset_id":1,"placements":[{"page_number":1,"x":415,"y":30,"width":85,"height":85}]}`, 200)
	if len(saved.Placements) != 1 || saved.Placements[0].LayoutVersion != 2 || saved.Placements[0].X != 415 || saved.SettlementID != 88 || saved.CustomerID != 149 {
		t.Fatalf("saved %+v", saved)
	}
}
