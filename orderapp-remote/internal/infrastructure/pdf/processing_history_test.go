package pdf

import (
	"bytes"
	"fmt"
	app "orderapp/internal/application/customerportal"
	"testing"
)

func TestProcessingBillPDFRendersChineseAndMultiplePages(t *testing.T) {
	b := app.CustomerBillDetail{CustomerBillSummary: app.CustomerBillSummary{SettlementNo: "PB-测试-0001", Status: "confirmed", ConfirmedAt: "2026-11-28", TotalAmount: "360.00", Currency: "CNY"}, WorkOrders: []app.CustomerBillWorkOrder{{WorkOrderID: 9, WorkOrderNo: "WO-009", ProductName: "客户拼配挂耳咖啡"}}}
	for i := 1; i <= 45; i++ {
		b.Lines = append(b.Lines, app.CustomerBillLine{WorkOrderID: 9, FeeName: fmt.Sprintf("挂耳分装 %d", i), BillingUnit: "袋", BaseQuantity: "10", TierMinQuantity: "5", UnitPrice: "0.80", Amount: "8.00"})
	}
	data, err := RenderProcessingBill("马孝金", b)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) || bytes.Count(data, []byte("/Type /Page\n")) < 2 {
		t.Fatal("expected multipage PDF")
	}
}

func TestProcessingBillPDFShowsManualTrialAndFinalAmounts(t *testing.T) {
	for _, tc := range []struct{ calc, final, want string }{
		{"2100.00", "2000.00", "原试算 2100.00 元　调整差额 -100.00 元　手动调整后 2000.00 元"},
		{"25.00", "0.00", "原试算 25.00 元　调整差额 -25.00 元　手动调整后 0.00 元"},
		{"-25.00", "-20.00", "原试算 -25.00 元　调整差额 5.00 元　手动调整后 -20.00 元"},
		{"", "0.00", "原试算 未记录　调整差额 未记录　手动调整后 0.00 元"},
	} {
		if got := processingBillAdjustmentText(app.CustomerBillLine{Manual: true, CalculatedAmount: tc.calc, Amount: tc.final}); got != tc.want {
			t.Fatalf("adjustment %q, want %q", got, tc.want)
		}
	}
}
