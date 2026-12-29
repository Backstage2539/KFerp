package pdf

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/jung-kurt/gofpdf"
	app "orderapp/internal/application/customerfulfillment"
)

func TestRenderCustomerBillProducesPDFWithLongFeeDetails(t *testing.T) {
	// Keep page streams readable to verify the actual repeated header and dates.
	gofpdf.SetDefaultCompression(false)
	defer gofpdf.SetDefaultCompression(true)
	lines := make([]app.SettlementLineSummary, 0, 70)
	for i := 0; i < 70; i++ {
		lines = append(lines, app.SettlementLineSummary{ChargeType: "shipping", OccurredAt: "2026-10-22", SourceNo: "SF5144416745654", Description: "超长中文费用名称：" + strings.Repeat("客户运费结算明细说明", 5), ReceivableCents: 1234, AmountCents: 1234})
	}
	body, err := RenderCustomerBill(app.BillingBill{SettlementResult: app.SettlementResult{SettlementNo: "CB-488-001", PeriodFrom: "2026-10-01", PeriodTo: "2026-10-31", TotalAmountCents: 86380, Lines: lines}, CustomerName: "吴国宏"})
	if err != nil {
		t.Fatal(err)
	}
	if len(body) < 1000 || !bytes.HasPrefix(body, []byte("%PDF")) {
		t.Fatalf("invalid PDF output: %d bytes", len(body))
	}
	pages := bytes.Count(body, []byte("/Type /Page\n"))
	if pages < 2 {
		t.Fatalf("long bill has %d pages", pages)
	}
	for label, want := range map[string]int{"订单日期": pages, "发生日期": 0, "2026-10-22": len(lines)} {
		var text bytes.Buffer
		if err := binary.Write(&text, binary.BigEndian, utf16.Encode([]rune(label))); err != nil {
			t.Fatal(err)
		}
		if got := bytes.Count(body, text.Bytes()); got != want {
			t.Errorf("PDF contains %q %d times, want %d", label, got, want)
		}
	}
}

func TestCustomerBillMobileDetailGroupsOrderAndShipment(t *testing.T) {
	gofpdf.SetDefaultCompression(false)
	defer gofpdf.SetDefaultCompression(true)
	lines := []app.SettlementLineSummary{
		{ChargeType: "shipping", SourceNo: "SF123", OccurredAt: "2026-12-09", ReceivableCents: 1620, AmountCents: 1620, Detail: &app.BillingLineDetail{
			OrderID: 1, OrderNo: "SO-20261209-000360", ReceiverAddressSource: "出账时订单收货地址", ReceiverAddress: "云南省昆明市试验路1号", InformationSource: "出账快照",
			Shipments: []app.AccountShipment{{TrackingNo: "SF123", ShippedAt: "2026-12-11 12:34", SettlementWeightKG: "1.50"}, {TrackingNo: "SF456", ShippedAt: "2026-12-12 13:45", SettlementWeightKG: "2.00"}},
		}},
		{ChargeType: "order_goods", SourceNo: "ZZ-2", OccurredAt: "2026-12-10", AmountCents: 5000, Detail: &app.BillingLineDetail{OrderID: 2, OrderNo: "ZZ-2", DeliveryMode: "customer_stock", ReceiverAddress: "留厂库存", Items: []app.AccountOrderItem{{Name: "红岩", Spec: "250g", Quantity: "2", Unit: "袋", UnitPrice: "25.00", LineTotal: "50.00"}}}},
	}
	data, err := RenderCustomerBill(app.BillingBill{SettlementResult: app.SettlementResult{Lines: lines, TotalAmountCents: 6620}})
	if err != nil {
		t.Fatal(err)
	}
	for label, want := range map[string]int{"收货地址": 2, "—": 1, "发货时间": 3, "运单号": 2, "SF123": 1, "SF456": 1, "1.50 kg": 1, "2.00 kg": 1, "SO-20261209-000360": 1, "ZZ-2": 1, "出账时订单收货地址": 0, "2026-12-11 12:34": 1, "2026-12-12 13:45": 1, "红岩": 1, "留厂库存": 1, "66.20": 1} {
		var buf bytes.Buffer
		if err := binary.Write(&buf, binary.BigEndian, utf16.Encode([]rune(label))); err != nil {
			t.Fatal(err)
		}
		if got := bytes.Count(data, []byte(strings.NewReplacer(`\`, `\\`, `(`, `\(`, `)`, `\)`, "\r", `\r`).Replace(buf.String()))); got != want {
			t.Errorf("bill contains %q %d times, want %d", label, got, want)
		}
	}
	if !bytes.Contains(data, []byte(" 22.00 Tf")) || !bytes.Contains(data, []byte(" 24.00 Tf")) {
		t.Error("expected large detail and amount fonts in the bill table")
	}
}

func TestCustomerBillKeepsLastDetailWithTotal(t *testing.T) {
	gofpdf.SetDefaultCompression(false)
	defer gofpdf.SetDefaultCompression(true)
	line := app.SettlementLineSummary{ChargeType: "adjustment", Description: strings.Repeat("说明\n", 12) + "LAST-DETAIL", AmountCents: 1521}
	data, err := RenderCustomerBill(app.BillingBill{SettlementResult: app.SettlementResult{Lines: []app.SettlementLineSummary{line}, TotalAmountCents: 1521}})
	if err != nil {
		t.Fatal(err)
	}
	var end bytes.Buffer
	if err = binary.Write(&end, binary.BigEndian, utf16.Encode([]rune("LAST-DETAIL"))); err != nil {
		t.Fatal(err)
	}
	pages := bytes.Split(data, []byte("/Type /Page\n"))
	if len(pages) != 3 || !bytes.Contains(pages[2], end.Bytes()) || bytes.Contains(pages[1], end.Bytes()) {
		t.Fatalf("final page must contain part of the entry and its total (%d pages)", len(pages)-1)
	}
}
