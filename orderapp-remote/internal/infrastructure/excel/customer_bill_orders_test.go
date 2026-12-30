package excel

import (
	"bytes"
	"strconv"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
	app "orderapp/internal/application/customerfulfillment"
)

func TestCustomerBillOrderSheetGroupsInterleavedFees(t *testing.T) {
	d5 := &app.BillingLineDetail{OrderID: 5, OrderNo: "SO-20261229-0005", ReceiverAddress: "示例门店", Cargo: []app.BillingCargoItem{{Name: "示例单品豆", Spec: "227g", Quantity: "1", Unit: "袋"}}}
	d4 := &app.BillingLineDetail{OrderID: 4, OrderNo: "SO-20261229-0004", ReceiverAddress: "二号门店", Items: []app.AccountOrderItem{{Name: "示例拼配豆", Spec: "227g", Quantity: "3", Unit: "袋", UnitPrice: "85", LineTotal: "255"}}}
	bill := app.BillingBill{CustomerName: "示例客户", DueAmountCents: 30900, SettlementResult: app.SettlementResult{SettlementNo: "CB-123", ReceivableCents: 30900, TotalAmountCents: 30900, Lines: []app.SettlementLineSummary{
		{ChargeType: "order_goods", Detail: d5, Description: "现做现发货款", OccurredAt: "2026-12-29", ReceivableCents: 5200, AmountCents: 5200, DueCents: 5200},
		{ChargeType: "order_goods", Detail: d4, Description: "现做现发货款", OccurredAt: "2026-12-29", ReceivableCents: 25500, AmountCents: 25500, DueCents: 25500},
		{ChargeType: "direct_ship_service", Detail: d5, Description: "现做现发 · 1 份", ReceivableCents: 50, AmountCents: 50, DueCents: 50},
		{ChargeType: "direct_ship_service", Detail: d4, Description: "现做现发 · 3 份", ReceivableCents: 150, AmountCents: 150, DueCents: 150},
	}}}
	book := openBillOrders(t, bill)
	const sheet = "按订单汇总"
	if got := strings.Join(book.GetSheetList(), "/"); got != "按订单汇总/费用明细/订单明细" || book.GetActiveSheetIndex() != 0 {
		t.Fatalf("sheet order %s active=%d", got, book.GetActiveSheetIndex())
	}
	props, err := book.GetSheetProps(sheet)
	if err != nil || props.OutlineSummaryBelow == nil || *props.OutlineSummaryBelow {
		t.Fatalf("expected summary above child rows, %v", err)
	}
	for i, want := range []uint8{0, 0, 0, 1, 1, 1, 0, 1, 1, 1, 0} {
		level, err := book.GetRowOutlineLevel(sheet, i+1)
		if err != nil || level != want {
			t.Errorf("row %d outline %d, want %d, %v", i+1, level, want, err)
		}
	}
	for cell, want := range map[string]string{"B2": "当前应收", "C2": "原出账", "D2": "出账前已收", "E2": "出账后已收", "F2": "当前未收", "B3": "52.50", "F3": "52.50", "C5": "52.00", "C6": "0.50", "F7": "256.50", "A11": "账单合计", "C11": "309.00", "F11": "309.00"} {
		if got, err := book.GetCellValue(sheet, cell); err != nil || got != want {
			t.Errorf("%s got %q want %q err=%v", cell, got, want, err)
		}
	}
	for cell, want := range map[string]string{"A1": "CB-123", "A3": "SO-20261229-0005", "A4": "示例门店", "A5": "订单款项", "A6": "代发服务费", "A7": "SO-20261229-0004", "A8": "示例拼配豆", "A10": "3 份"} {
		if got, err := book.GetCellValue(sheet, cell); err != nil || !strings.Contains(got, want) {
			t.Errorf("%s got %q missing %q err=%v", cell, got, want, err)
		}
	}
	rows, err := book.GetRows(sheet)
	if err != nil {
		t.Fatal(err)
	}
	var labels string
	for _, row := range rows {
		labels += row[0]
	}
	for _, s := range []string{"示例单品豆", "示例拼配豆", "示例门店", "二号门店", "SO-20261229-0004", "SO-20261229-0005"} {
		if strings.Count(labels, s) != 1 {
			t.Errorf("expected one %s in %q", s, labels)
		}
	}
	raw, err := book.GetCellValue(sheet, "C6", excelize.Options{RawCellValue: true})
	if err != nil || raw != "0.5" {
		t.Errorf("expected amount stored as number, got %q %v", raw, err)
	}
}

func TestCustomerBillOrderSheetStandaloneAndAdjustedBalances(t *testing.T) {
	d := &app.BillingLineDetail{OrderID: 8, OrderNo: "SO-8", Shipments: []app.AccountShipment{{TrackingNo: "SF-120", SettlementWeightKG: "1.25", ShippedAt: "2026-12-12"}}}
	bill := app.BillingBill{ReceivedCents: 200, DueAmountCents: 1770, SettlementResult: app.SettlementResult{ReceivableCents: 2070, TotalAmountCents: 2470, Lines: []app.SettlementLineSummary{
		{ChargeType: "shipping", SourceNo: "SF-120", Detail: d, ReceivableCents: 2000, AmountCents: 2400, IssuedReceivedCents: 100, ReceivedCents: 200, DueCents: 1700, AdjustmentCents: 500},
		{ChargeType: "storage", SourceNo: "ST01", OccurredAt: "2026-12-13", ReceivableCents: 70, AmountCents: 70, DueCents: 70},
	}}}
	book := openBillOrders(t, bill)
	const sheet = "按订单汇总"
	rows, err := book.GetRows(sheet)
	if err != nil {
		t.Fatal(err)
	}
	var text string
	for _, r := range rows {
		text += r[0]
	}
	for _, want := range []string{"SF-120", "1.25 kg", "2026-12-12", "ST01", "仓储费", "2026-12-13"} {
		if strings.Count(text, want) != 1 || strings.Contains(text, "冲减") {
			t.Fatalf("bad standalone or shipment detail %q, want %s", text, want)
		}
	}
	if got := strings.Join(rows[2][1:], "/"); got != "20.00/24.00/1.00/2.00/17.00" {
		t.Errorf("order subtotal %s", got)
	}
	if got := strings.Join(rows[len(rows)-1], "/"); got != "账单合计/20.70/24.70/1.00/2.00/17.70" {
		t.Errorf("grand total %s", got)
	}
	if level, err := book.GetRowOutlineLevel(sheet, len(rows)-1); err != nil || level != 0 {
		t.Errorf("standalone fee nested in previous order: %d %v", level, err)
	}
}

func TestCustomerBillPreviewPrepaymentIsNotPostIssueCash(t *testing.T) {
	bill := app.BillingBill{Status: "preview", SettlementResult: app.SettlementResult{TotalAmountCents: 1400, Lines: []app.SettlementLineSummary{
		{ChargeType: "order_goods", SourceID: 13, SourceType: "order", SourceNo: "SO-13", ReceivableCents: 1600, AmountCents: 1400, IssuedReceivedCents: 200, ReceivedCents: 200, DueCents: 1400},
	}}}
	book := openBillOrders(t, bill)
	rows, err := book.GetRows("按订单汇总", excelize.Options{RawCellValue: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows[2:] {
		if len(r) > 1 && strings.Join(r[1:], "/") != "16/14/2/0/14" {
			t.Errorf("preview row %q", r)
		}
	}
	if bill.Lines[0].ReceivedCents != 200 {
		t.Error("modified the input billing snapshot")
	}
	for cell, want := range map[string]string{"H4": "14", "G8": "2", "H8": "0", "I8": "14"} {
		if got, err := book.GetCellValue("费用明细", cell); err != nil || got != want {
			t.Errorf("preview %s got %s, want %s err=%v", cell, got, want, err)
		}
	}
}

func openBillOrders(t *testing.T, bill app.BillingBill) *excelize.File {
	t.Helper()
	b, err := RenderCustomerBill(bill)
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestCustomerBillOrderSheetLongProductsRemainReadable(t *testing.T) {
	d := &app.BillingLineDetail{OrderID: 8, OrderNo: "SO-8", ChargeType: "order_goods", InformationSource: "原单当前信息", ReceiverAddress: "明细店"}
	for i := 0; i < 45; i++ {
		d.Items = append(d.Items, app.AccountOrderItem{Name: "单品豆" + strconv.Itoa(i), Spec: "227g", Quantity: "1", Unit: "袋", UnitPrice: "10.50", LineTotal: "10.50"})
	}
	bill := app.BillingBill{SettlementResult: app.SettlementResult{Lines: []app.SettlementLineSummary{{ChargeType: "order_goods", Detail: d}}}}
	book := openBillOrders(t, bill)
	rows, err := book.GetRows("按订单汇总")
	if err != nil {
		t.Fatal(err)
	}
	var labels strings.Builder
	for i, row := range rows {
		labels.WriteString(row[0])
		h, err := book.GetRowHeight("按订单汇总", i+1)
		if err != nil || h < 15*float64(1+strings.Count(row[0], "\n")) {
			t.Fatalf("row %d text clipped at %.1f pt (%v)", i+1, h, err)
		}
	}
	if strings.Count(labels.String(), "单品豆") != 45 || strings.Count(labels.String(), "明细店") != 1 || !strings.Contains(labels.String(), "原单当前信息") {
		t.Errorf("missing provenance or product rows: %s", labels.String())
	}
}

func TestCustomerBillStockDispatchAcrossSheets(t *testing.T) {
	d := app.BillingLineDetail{
		FulfillmentMode: "stock", OrderID: 9, OrderNo: "SO-STOCK", ReceiverAddress: "示例门店", ReceiverAddressSource: "订单当前收货地址",
		InformationSource: "原单当前信息", CargoSource: "原单当前信息", ChargeType: "shipping",
		Cargo:     []app.BillingCargoItem{{Name: "示例拼配", Spec: "454g", Quantity: "24", Unit: "袋"}},
		Shipments: []app.AccountShipment{{TrackingNo: "TEST-TRACK", ShippedAt: "12:34", SettlementWeightKG: "11.37"}},
	}
	goods := d
	goods.ChargeType, goods.Cargo = "order_goods", nil
	goods.Items = []app.AccountOrderItem{{Name: "示例拼配", Spec: "454g", Quantity: "24", Unit: "袋", UnitPrice: "43.00", LineTotal: "1032.00"}}
	bill := app.BillingBill{Status: "confirmed", DueAmountCents: 2710, AdjustmentCents: 103200, SettlementResult: app.SettlementResult{
		TotalAmountCents: 105910, ReceivableCents: 2710, FeeItems: 2,
		Lines: []app.SettlementLineSummary{
			{ChargeType: goods.ChargeType, SourceType: "order", SourceID: 9, SourceNo: d.OrderNo, Detail: &goods, AmountCents: 103200, AdjustmentCents: 103200},
			{ChargeType: d.ChargeType, SourceType: "customer_fee_item", SourceID: 11, SourceNo: "TEST-TRACK\nLEGACY-TRACK", Detail: &d, AmountCents: 2710, ReceivableCents: 2710, DueCents: 2710},
		},
	}}
	book := openBillOrders(t, bill)
	for _, sheet := range book.GetSheetList() {
		rows, err := book.GetRows(sheet)
		if err != nil {
			t.Fatal(err)
		}
		var all strings.Builder
		for _, row := range rows {
			all.WriteString(strings.Join(row, "|") + "\n")
		}
		for _, want := range []string{"SO-STOCK", "示例门店", "示例拼配", "454g", "运费", "27.1"} {
			if !strings.Contains(all.String(), want) {
				t.Errorf("%s missing %q", sheet, want)
			}
		}
		for _, hidden := range []string{"订单款项", "订单优惠：", "原单当前信息", "当前订单", "TRACK", "11.37", "12:34", "24袋", "|24|", "43.00", "1032", "1059.1"} {
			if strings.Contains(all.String(), hidden) {
				t.Errorf("%s includes %q", sheet, hidden)
			}
		}
	}
	for _, cell := range []string{"D2", "G2", "H2", "I2", "J2", "K2", "L2", "M2", "N2", "P2", "A3"} {
		if value, err := book.GetCellValue("订单明细", cell); err != nil || value != "" {
			t.Errorf("订单明细 %s = %q, %v", cell, value, err)
		}
	}
}

func TestCustomerBillStockDispatchKeepsRealReceipt(t *testing.T) {
	d := &app.BillingLineDetail{FulfillmentMode: "stock", OrderID: 6, OrderNo: "SO-HIST", ChargeType: "order_goods", ReceiverAddress: "示例门店", Items: []app.AccountOrderItem{{Name: "测试咖啡", Spec: "200g", Quantity: "3", Unit: "袋", UnitPrice: "15.00", LineTotal: "45.00"}}}
	b := app.BillingBill{Status: "paid", ReceivedCents: 4500, SettlementResult: app.SettlementResult{
		TotalAmountCents: 4500, ReceivableCents: 4500,
		Lines: []app.SettlementLineSummary{{ChargeType: "order_goods", SourceType: "order", SourceID: 6, Detail: d, AmountCents: 4500, ReceivableCents: 4500, ReceivedCents: 4500}},
	}}
	book := openBillOrders(t, b)
	for cell, want := range map[string]string{"A2": "SO-HIST", "B2": "订单款项", "C2": "45", "E2": "测试咖啡", "F2": "200g", "G2": "", "I2": "", "J2": "", "K2": "", "O2": "示例门店"} {
		if got, err := book.GetCellValue("订单明细", cell); err != nil || got != want {
			t.Errorf("订单明细 %s = %q, want %q, %v", cell, got, want, err)
		}
	}
	for cell, want := range map[string]string{"B4": "45", "F4": "45", "H4": "0", "H8": "45", "I8": "0", "M8": ""} {
		if got, err := book.GetCellValue("费用明细", cell); err != nil || got != want {
			t.Errorf("费用明细 %s = %q, want %q, %v", cell, got, want, err)
		}
	}
}
