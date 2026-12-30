package pdf

import (
	"bytes"
	"context"
	"os/exec"
	"testing"

	"github.com/jung-kurt/gofpdf"
	app "orderapp/internal/application/customerfulfillment"
)

func mergedStatementBill() app.BillingBill {
	bill := groupedCustomerBill()
	bill.Status, bill.IssuedAt, bill.SettlementNo = "confirmed", "2026-12-31 16:00", "CBM-74-0123456789ab"
	// The same orders have goods on one bill and service charges on a later bill.
	bill.MergedBills = []app.BillingBill{
		{SettlementResult: app.SettlementResult{SettlementNo: "CB-74-aaaaaabbbbbb", TotalAmountCents: 30700}, IssuedAt: "2026-12-30 09:25", DueAmountCents: 30700},
		{SettlementResult: app.SettlementResult{SettlementNo: "CB-74-ccccccdddddd", TotalAmountCents: 103400}, IssuedAt: "2026-12-31 14:15", DueAmountCents: 200},
	}
	for i := range bill.Lines {
		bill.Lines[i].SourceSettlementNo = bill.MergedBills[i/2].SettlementNo
	}
	// Only the new bill has a payment. The old amounts are historical snapshots.
	bill.ReceivedCents, bill.DueAmountCents = 1470, 29430
	bill.Lines[0].ReceivedCents, bill.Lines[0].DueCents = 1470, 3730
	bill.TotalAmountCents += 103200
	bill.AdjustmentCents = 103200
	bill.Lines = append(bill.Lines, app.SettlementLineSummary{
		SourceSettlementNo: bill.MergedBills[1].SettlementNo, SourceID: 9, SourceType: "order", ChargeType: "order_goods",
		AmountCents: 103200, AdjustmentCents: 103200, Detail: &app.BillingLineDetail{OrderID: 9, FulfillmentMode: "stock"},
	})
	return bill
}

func TestMergedCustomerBillPDFShowsOnlyNewStatement(t *testing.T) {
	gofpdf.SetDefaultCompression(false)
	defer gofpdf.SetDefaultCompression(true)
	bill := mergedStatementBill()
	data, err := RenderCustomerBill(bill)
	if err != nil {
		t.Fatal(err)
	}
	for label, want := range map[string]int{
		"客户对账单": 1, bill.SettlementNo: 1, bill.IssuedAt: 1, "SO-20261229-0005": 1, "本单未收小计": 2,
		"¥37.80": 1, "¥256.50": 1, "账单合计": 1, "309.00": 2, "14.70": 2, "¥294.30": 1,
		"合并": 0, "原账单": 0, "CB-74-": 0, "2026-12-30 09:25": 0, "2026-12-31 14:15": 0,
		"1032.00": 0, "1341.00": 0, "冲减": 0,
	} {
		if got := billPDFTextCount(t, data, label); got != want {
			t.Errorf("%s count %d, want %d", label, got, want)
		}
	}
}

func TestMergedCustomerBillPNGMatchesSingleStatement(t *testing.T) {
	for _, tool := range []string{"pdfinfo", "pdftoppm"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s unavailable", tool)
		}
	}
	render := func(b app.BillingBill) []byte {
		data, err := RenderCustomerBillPNG(context.Background(), b, app.BillingPDFSettings{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	bill := mergedStatementBill()
	merged := render(bill)
	bill.MergedBills = nil
	for i := range bill.Lines {
		bill.Lines[i].SourceSettlementNo = ""
	}
	if !bytes.Equal(merged, render(bill)) {
		t.Fatal("internal merge history changed the customer image")
	}
}
