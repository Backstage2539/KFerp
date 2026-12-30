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

func TestGroupedBillDownloadsKeepLineIdentity(t *testing.T) {
	var bill app.BillingBill
	bill.CustomerID, bill.BatchID, bill.SettlementNo = 149, 88, "BILL-001"
	bill.TotalAmountCents, bill.DueAmountCents, bill.ReceivableCents = 30900, 30900, 30900
	for i, v := range []int64{5200, 25500, 50, 150} {
		order := int64(5 - i%2)
		source, charge := "order", "order_goods"
		if i > 1 {
			source, charge = "customer_fee_item", "direct_ship_service"
		}
		bill.Lines = append(bill.Lines, app.SettlementLineSummary{
			ID: int64(i + 1), SourceType: source, SourceID: order, ChargeType: charge, OccurredAt: "2026-12-29",
			Detail:      &app.BillingLineDetail{OrderID: order, OrderNo: map[int64]string{5: "SO-5", 4: "SO-4"}[order]},
			AmountCents: v, DueCents: v, ReceivableCents: v,
		})
	}
	e := echo.New()
	RegisterRoutes(e, Dependencies{CustomerFulfillment: &fakeCustomerFulfillmentService{billResult: bill}})
	read := func(ext, mime string) *bytes.Buffer {
		t.Helper()
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest("GET", "/api/customer-fulfillment/149/billing/bills/88"+ext, nil))
		if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), mime) {
			t.Fatalf("%s: %d %s", ext, rec.Code, rec.Header().Get("Content-Type"))
		}
		return rec.Body
	}
	book, err := excelize.OpenReader(read(".xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	if got := book.GetSheetName(book.GetActiveSheetIndex()); got != "按订单汇总" {
		t.Errorf("active sheet %q", got)
	}
	rows, err := book.GetRows("按订单汇总")
	if err != nil {
		t.Error(err)
	} else {
		var totals []string
		for _, r := range rows {
			if len(r) >= 6 && (strings.Contains(r[0], "SO-") || r[0] == "账单合计") {
				totals = append(totals, r[5])
			}
		}
		if strings.Join(totals, ",") != "52.50,256.50,309.00" {
			t.Errorf("group subtotals %v", totals)
		}
	}
	if !bytes.HasPrefix(read(".pdf?unstamped=1", "application/pdf").Bytes(), []byte("%PDF")) {
		t.Error("expected PDF")
	}
	var result app.BillingBill
	if err = json.Unmarshal(read("", "application/json").Bytes(), &result); err != nil || len(result.Lines) != 4 || result.Lines[1].ID != 2 || result.Lines[2].ID != 3 {
		t.Fatalf("changed source order: %+v err %v", result.Lines, err)
	}
}
