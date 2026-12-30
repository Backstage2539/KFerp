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

func billPDFText(t *testing.T, label string) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := binary.Write(&buf, binary.BigEndian, utf16.Encode([]rune(label))); err != nil {
		t.Fatal(err)
	}
	return []byte(strings.NewReplacer(`\`, `\\`, `(`, `\(`, `)`, `\)`, "\r", `\r`).Replace(buf.String()))
}

// Count text operands only. Short UTF-16 sequences, especially the dash
// for a retained order, also occur in the embedded font's binary stream.
func billPDFTextCount(t *testing.T, data []byte, label string) int {
	t.Helper()
	needle := billPDFText(t, label)
	count := 0
	for _, operand := range bytes.Split(data, []byte(" Td ("))[1:] {
		if value, _, ok := bytes.Cut(operand, []byte(")Tj ET")); ok {
			count += bytes.Count(value, needle)
		}
	}
	return count
}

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
		if got := billPDFTextCount(t, body, label); got != want {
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
		if got := billPDFTextCount(t, data, label); got != want {
			t.Errorf("bill contains %q %d times, want %d", label, got, want)
		}
	}
	if !bytes.Contains(data, []byte(" 13.00 Tf")) || !bytes.Contains(data, []byte(" 14.00 Tf")) {
		t.Error("expected large detail and amount fonts in the bill table")
	}
}

func TestCustomerBillKeepsLastDetailWithTotal(t *testing.T) {
	gofpdf.SetDefaultCompression(false)
	defer gofpdf.SetDefaultCompression(true)
	line := app.SettlementLineSummary{ChargeType: "adjustment", Description: strings.Repeat("说明\n", 50) + "LAST-DETAIL", AmountCents: 1521}
	data, err := RenderCustomerBill(app.BillingBill{SettlementResult: app.SettlementResult{Lines: []app.SettlementLineSummary{line}, TotalAmountCents: 1521}})
	if err != nil {
		t.Fatal(err)
	}
	end := billPDFText(t, "LAST-DETAIL")
	pages := bytes.Split(data, []byte("/Type /Page\n"))
	if len(pages) != 3 || !bytes.Contains(pages[2], end) || bytes.Contains(pages[1], end) ||
		!bytes.Contains(pages[2], billPDFText(t, "合计")) || billPDFTextCount(t, data, "说明") != 50 {
		t.Fatalf("final page must contain part of the entry and its total (%d pages)", len(pages)-1)
	}
}

// Five shipping fees (including two long addresses), one retained purchase
// and one product charge should still read as one A4 statement.
func sampleCustomerBill() app.BillingBill {
	bill := app.BillingBill{
		SettlementResult: app.SettlementResult{SettlementNo: "CB-01-123456789abc", PeriodFrom: "2026-11-12", PeriodTo: "2026-12-27"},
		CustomerName:     "山禾咖啡（示例）", IssuedAt: "2026-12-29 10:03",
	}
	for i, amount := range []int64{1550, 1410, 96000, 115200, 1230, 1480, 1940} {
		date := []string{"2026-11-12", "2026-11-17", "2026-11-29", "2026-12-23", "2026-12-25", "2026-12-26", "2026-12-27"}[i]
		d := &app.BillingLineDetail{
			OrderID: int64(i + 1), OrderNo: "SO-" + strings.ReplaceAll(date, "-", "") + "-000123",
			ReceiverAddress: "云南省示例市山林路 100 号 2 幢 1 单元",
			ChargeType:      "shipping", InformationSource: "出账快照",
			Shipments: []app.AccountShipment{{TrackingNo: "SF123456789012" + string(rune('1'+i)), ShippedAt: date + " 10:11:12", SettlementWeightKG: "2.100"}},
		}
		source := d.Shipments[0].TrackingNo
		if i == 2 || i == 3 {
			d.ChargeType, source = "order_goods", d.OrderNo
			d.Items = []app.AccountOrderItem{{Name: "晨光拼配", Spec: "454g袋装", Quantity: "24", Unit: "袋", UnitPrice: []string{"40", "48"}[i-2], LineTotal: []string{"960", "1152"}[i-2]}}
			d.Shipments = nil
			if i == 2 {
				d.DeliveryMode, d.ReceiverAddress = "customer_stock", "留厂库存"
			} else {
				d.ReceiverAddress += "山林街道文创园区晨光咖啡办公室"
			}
		} else {
			d.CargoSource = "原单当前信息"
			d.Cargo = []app.BillingCargoItem{{Name: "晨光拼配", Spec: "454g袋装", Quantity: "4", Unit: "袋"}}
			if i == 1 || i == 5 {
				d.Cargo = append(d.Cargo, app.BillingCargoItem{Name: "云岭日晒", Spec: "250g袋装", Quantity: "2", Unit: "袋"})
				d.ReceiverAddress += "东侧办公室后门，靠近花园区的咖啡一号店，门口收件"
			}
		}
		line := app.SettlementLineSummary{ChargeType: d.ChargeType, SourceNo: source, OccurredAt: date, ReceivableCents: amount, AmountCents: amount, DueCents: amount, Detail: d}
		bill.Lines = append(bill.Lines, line)
		bill.TotalAmountCents += amount
		bill.ReceivableCents += amount
	}
	bill.DueAmountCents = bill.TotalAmountCents
	return bill
}

func TestCustomerBillTypicalFeesFitOnePortraitSheet(t *testing.T) {
	gofpdf.SetDefaultCompression(false)
	defer gofpdf.SetDefaultCompression(true)
	bill := sampleCustomerBill()
	data, err := RenderCustomerBill(bill)
	if err != nil {
		t.Fatal(err)
	}
	if got := bytes.Count(data, []byte("/Type /Page\n")); got != 1 {
		t.Errorf("seven fees should fit one page, got %d", got)
	}
	if n, err := CustomerBillPageCount(bill); n != 1 || err != nil {
		t.Errorf("stamp preview page count = %d, err = %v", n, err)
	}
	for label, want := range map[string]int{"订单货物": 5, "云岭日晒": 2, "原单当前信息": 5, "晨光拼配": 7, "订单优惠": 2, "单价": 2, "运单号": 5, "留厂库存": 1, "合计": 1} {
		if got := billPDFTextCount(t, data, label); got != want {
			t.Errorf("PDF contains %q %d times, want %d", label, got, want)
		}
	}
	if !bytes.Contains(data, []byte("/MediaBox [0 0 595.28 841.89]")) {
		t.Error("expected portrait A4")
	}
}

func TestCustomerBillCreditDoesNotLookLikePayment(t *testing.T) {
	gofpdf.SetDefaultCompression(false)
	defer gofpdf.SetDefaultCompression(true)
	bill := sampleCustomerBill()
	line := &bill.Lines[3]
	line.AdjustmentCents, line.ReceivableCents, line.DueCents = line.AmountCents, 0, 0
	bill.AdjustmentCents = line.AmountCents
	bill.ReceivableCents -= line.AmountCents
	bill.DueAmountCents -= line.AmountCents
	data, err := RenderCustomerBill(bill)
	if err != nil {
		t.Fatal(err)
	}
	// The original amount remains in its own column, never repeated as a credit.
	for label, want := range map[string]int{"冲减": 0, "1152.00": 1, "2188.10": 1, "1036.10": 3} {
		if got := billPDFTextCount(t, data, label); got != want {
			t.Errorf("statement contains %q %d times, want %d", label, got, want)
		}
	}
	for _, label := range []string{"当前应收", "原出账", "出账后已收", "当前未收"} {
		if !bytes.Contains(data, billPDFText(t, label)) {
			t.Errorf("missing %q", label)
		}
	}
	if pages := bytes.Count(data, []byte("/Type /Page\n")); pages != 1 {
		t.Fatalf("credit and total should still fit on one page, got %d", pages)
	}
}
