package customerfulfillment

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/xuri/excelize/v2"
	app "orderapp/internal/application/customerfulfillment"
)

func TestIssuedBillManualCreditStaysInternal(t *testing.T) {
	bill := app.BillingBill{
		SettlementResult: app.SettlementResult{
			BatchID: 88, CustomerID: 149, TotalAmountCents: 103200, ReceivableCents: 83200,
			Lines: []app.SettlementLineSummary{{
				ChargeType: "order_goods", AmountCents: 103200, AdjustmentCents: 20000,
				ReceivableCents: 83200, DueCents: 83200,
			}},
		},
		AdjustmentCents: 20000, DueAmountCents: 83200,
	}
	e := echo.New()
	RegisterRoutes(e, Dependencies{CustomerFulfillment: &fakeCustomerFulfillmentService{billResult: bill}})
	get := func(ext string) *bytes.Buffer {
		t.Helper()
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/customer-fulfillment/149/billing/bills/88"+ext, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("bill%s status %d", ext, rec.Code)
		}
		return rec.Body
	}
	var internal app.BillingBill
	if err := json.Unmarshal(get("").Bytes(), &internal); err != nil || internal.AdjustmentCents != 20000 || len(internal.Lines) != 1 || internal.Lines[0].AdjustmentCents != 20000 {
		t.Fatalf("missing internal adjustment: %+v, %v", internal, err)
	}
	book, err := excelize.OpenReader(get(".xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	for cell, want := range map[string]string{"B4": "1032", "H4": "832", "I4": "", "J4": "", "E8": "832", "F8": "1032", "I8": "832", "O7": "", "O8": ""} {
		if got, err := book.GetCellValue("费用明细", cell); err != nil || got != want {
			t.Errorf("export %s=%q want %q err=%v", cell, got, want, err)
		}
	}
}
