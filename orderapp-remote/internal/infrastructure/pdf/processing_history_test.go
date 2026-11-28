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
