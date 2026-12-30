package pdf

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/jung-kurt/gofpdf"
	app "orderapp/internal/application/customerfulfillment"
)

// The ledger can interleave different orders, with all goods before all services.
func groupedCustomerBill() app.BillingBill {
	bill := app.BillingBill{
		SettlementResult: app.SettlementResult{
			SettlementNo: "BILL-20261230-001", PeriodFrom: "2026-12-29", PeriodTo: "2026-12-29",
			TotalAmountCents: 30900, ReceivableCents: 30900,
		},
		CustomerName: "示例客户", IssuedAt: "2026-12-30", DueAmountCents: 30900,
	}
	for _, charge := range []string{"order_goods", "direct_ship_service"} {
		for i, id := range []int64{5, 4} {
			d := &app.BillingLineDetail{OrderID: id, OrderNo: fmt.Sprintf("SO-20261229-%04d", id), ReceiverAddress: []string{"示例门店甲", "示例门店乙"}[i], ChargeType: charge}
			qty, product := []string{"1", "3"}[i], []string{"示例单品豆", "示例拼配豆"}[i]
			amount, desc := []int64{5200, 25500}[i], "现做现发货款"
			if charge == "order_goods" {
				d.Items = []app.AccountOrderItem{{Name: product, Spec: "227g", Quantity: qty, Unit: "袋", UnitPrice: []string{"52.00", "85.00"}[i], LineTotal: []string{"52.00", "255.00"}[i]}}
			} else {
				d.Cargo = []app.BillingCargoItem{{Name: product, Spec: "227g", Quantity: qty, Unit: "袋"}}
				amount, desc = []int64{50, 150}[i], "现做现发 · "+qty+" 份"
			}
			bill.Lines = append(bill.Lines, app.SettlementLineSummary{ChargeType: charge, SourceNo: d.OrderNo, OccurredAt: bill.PeriodFrom,
				Detail: d, Description: desc, AmountCents: amount, ReceivableCents: amount, DueCents: amount})
		}
	}
	return bill
}

func TestCustomerBillGroupsFeesUnderEachOrder(t *testing.T) {
	gofpdf.SetDefaultCompression(false)
	defer gofpdf.SetDefaultCompression(true)
	data, err := RenderCustomerBill(groupedCustomerBill())
	if err != nil {
		t.Fatal(err)
	}
	for label, want := range map[string]int{
		"SO-20261229-0005": 1, "SO-20261229-0004": 1, "示例门店甲": 1, "示例门店乙": 1, "示例单品豆": 1, "示例拼配豆": 1,
		"本单未收小计": 2, "¥52.50": 1, "¥256.50": 1, "现做现发货款": 2, "账单合计": 1,
		"¥309.00": 1, "¥307.00": 1, "¥2.00": 1,
	} {
		if got := billPDFTextCount(t, data, label); got != want {
			t.Errorf("PDF contains %q %d times, want %d", label, got, want)
		}
	}
	for _, value := range []string{"SO-20261229-0005", "现做现发货款", "现做现发 · 1 份", "SO-20261229-0004", "现做现发货款", "现做现发 · 3 份", "账单合计"} {
		var ok bool
		if _, data, ok = bytes.Cut(data, billPDFText(t, value)); !ok {
			t.Fatalf("missing or out of order: %q", value)
		}
	}
}

func TestCustomerBillContinuesSingleOrderWithoutRepeatingFees(t *testing.T) {
	gofpdf.SetDefaultCompression(false)
	defer gofpdf.SetDefaultCompression(true)
	var bill app.BillingBill
	for i := 0; i < 48; i++ {
		no := fmt.Sprintf("SF-123-%03d", i)
		d := &app.BillingLineDetail{OrderID: 1, OrderNo: "SO-LONG", ReceiverAddress: "示例门店",
			Shipments: []app.AccountShipment{{TrackingNo: no, SettlementWeightKG: "1.50", ShippedAt: "2026-12-29 11:00"}},
			Cargo:     []app.BillingCargoItem{{Name: "日晒拼配", Quantity: "48", Unit: "袋"}},
		}
		bill.Lines = append(bill.Lines, app.SettlementLineSummary{ChargeType: "shipping", Detail: d, SourceNo: no, AmountCents: 125, ReceivableCents: 125, DueCents: 125})
	}
	bill.TotalAmountCents, bill.ReceivableCents, bill.DueAmountCents = 6000, 6000, 6000
	data, err := RenderCustomerBill(bill)
	if err != nil {
		t.Fatal(err)
	}
	pages := bytes.Split(data, []byte("/Type /Page\n"))[1:]
	if len(pages) < 2 {
		t.Fatal("expected a multi-page order")
	}
	for i, page := range pages {
		if billPDFTextCount(t, page, "SO-LONG") != 1 || (i > 0 && billPDFTextCount(t, page, "续页") != 1) {
			t.Errorf("page %d missing order context or duplicating headers", i+1)
		}
	}
	for label, want := range map[string]int{"本单未收小计": 1, "账单合计": 1, "日晒拼配": 1, "示例门店": 1, "SF-123-": 48, "1.50 kg": 48, "1.25": 3 * 48} {
		if got := billPDFTextCount(t, data, label); got != want {
			t.Errorf("statement contains %q %d times, want %d", label, got, want)
		}
	}
}

func TestCustomerBillShipmentReferencesOncePerOrder(t *testing.T) {
	gofpdf.SetDefaultCompression(false)
	defer gofpdf.SetDefaultCompression(true)
	var bill app.BillingBill
	a := app.AccountShipment{TrackingNo: "TRACK-A", ShippedAt: "2026-12-29 12:00", SettlementWeightKG: "0.5"}
	b := app.AccountShipment{TrackingNo: "TRACK-B", ShippedAt: "2026-12-30 14:00", SettlementWeightKG: "0.7"}
	for _, charge := range []string{"order_goods", "direct_ship_service", "shipping"} {
		d := &app.BillingLineDetail{OrderID: 5, OrderNo: "SO-5", Shipments: []app.AccountShipment{a, b}}
		if charge == "shipping" {
			d.Shipments = []app.AccountShipment{a}
		}
		bill.Lines = append(bill.Lines, app.SettlementLineSummary{Detail: d, ChargeType: charge})
	}
	data, err := RenderCustomerBill(bill)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"TRACK-A", "TRACK-B"} {
		if count := billPDFTextCount(t, data, s); count != 1 {
			t.Errorf("%s appears %d times", s, count)
		}
	}
}

func TestCustomerBillStockDispatchShowsOnlyAddressAndCargo(t *testing.T) {
	gofpdf.SetDefaultCompression(false)
	defer gofpdf.SetDefaultCompression(true)
	d := app.BillingLineDetail{
		FulfillmentMode: "stock", OrderID: 9, OrderNo: "SO-STOCK", ReceiverAddress: "示例门店", ReceiverAddressSource: "订单当前收货地址",
		InformationSource: "原单当前信息", CargoSource: "原单当前信息",
		Cargo:     []app.BillingCargoItem{{Name: "示例拼配", Spec: "454g", Quantity: "24", Unit: "袋"}},
		Shipments: []app.AccountShipment{{TrackingNo: "TEST-TRACK", ShippedAt: "12:34", SettlementWeightKG: "11.37"}},
	}
	goods, service, shipping := d, d, d
	goods.ChargeType, service.ChargeType, shipping.ChargeType = "order_goods", "direct_ship_service", "shipping"
	goods.Cargo = nil
	goods.Items = []app.AccountOrderItem{{Name: "示例拼配", Spec: "454g", Quantity: "24", Unit: "袋", UnitPrice: "43.00", LineTotal: "1032.00"}}
	service.Shipments = []app.AccountShipment{{TrackingNo: "OTHER-TRACK", ShippedAt: "12:35"}}
	bill := app.BillingBill{Status: "confirmed", CustomerName: "示例客户", IssuedAt: "2026-12-30", DueAmountCents: 3010, AdjustmentCents: 103200, SettlementResult: app.SettlementResult{
		SettlementNo: "BILL-TEST", PeriodFrom: "2026-12-27", PeriodTo: "2026-12-27", TotalAmountCents: 106210, ReceivableCents: 3010, FeeItems: 3,
		Lines: []app.SettlementLineSummary{
			{ChargeType: goods.ChargeType, SourceType: "order", SourceID: 9, SourceNo: d.OrderNo, OccurredAt: "2026-12-27", Detail: &goods, AmountCents: 103200, AdjustmentCents: 103200},
			{ChargeType: service.ChargeType, SourceType: "customer_fee_item", SourceID: 11, SourceNo: d.OrderNo, OccurredAt: "2026-12-27", Description: "库存代发 · 24 份", Detail: &service, AmountCents: 300, ReceivableCents: 300, DueCents: 300},
			{ChargeType: shipping.ChargeType, SourceType: "customer_fee_item", SourceID: 12, SourceNo: "TEST-TRACK\nLEGACY-TRACK", OccurredAt: "2026-12-27", Detail: &shipping, AmountCents: 2710, ReceivableCents: 2710, DueCents: 2710},
		},
	}}
	data, err := RenderCustomerBill(bill)
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"SO-STOCK", "收货地址", "示例门店", "订单货物", "示例拼配", "454g", "代发服务费", "运费", "27.10", "3.00", "30.10"} {
		if billPDFTextCount(t, data, label) == 0 {
			t.Errorf("missing %q", label)
		}
	}
	for _, label := range []string{"订单款项", "订单优惠", "发货时间", "信息来源", "原单当前信息", "运单号", "寄件重量", "TRACK", "11.37", "12:34", "数量", "24袋", "24 份", "单价", "43.00", "1032.00", "1062.10"} {
		if billPDFTextCount(t, data, label) != 0 {
			t.Errorf("stock dispatch includes %q", label)
		}
	}
	if len(bill.Lines) != 3 || len(shipping.Shipments) != 1 || len(goods.Items) != 1 {
		t.Fatal("modified source bill")
	}
}

func TestCustomerBillStockWithoutShipmentDoesNotHideOtherOrders(t *testing.T) {
	gofpdf.SetDefaultCompression(false)
	defer gofpdf.SetDefaultCompression(true)
	bill := groupedCustomerBill()
	bill.Lines = append(bill.Lines, app.SettlementLineSummary{
		ChargeType: "direct_ship_service", SourceNo: "SO-STOCK", AmountCents: 200, ReceivableCents: 200, DueCents: 200,
		Detail: &app.BillingLineDetail{FulfillmentMode: "stock", OrderID: 6, OrderNo: "SO-STOCK", ReceiverAddress: "第三门店",
			Cargo: []app.BillingCargoItem{{Name: "发货样品", Spec: "150g", Quantity: "13", Unit: "袋"}}},
	})
	bill.TotalAmountCents, bill.ReceivableCents, bill.DueAmountCents = 31100, 31100, 31100
	data, err := RenderCustomerBill(bill)
	if err != nil {
		t.Fatal(err)
	}
	for label, want := range map[string]int{"发货时间": 2, "商品": 2, "单价": 2, "订单优惠": 2, "第三门店": 1, "发货样品": 1, "13袋": 0, "150g": 1} {
		if got := billPDFTextCount(t, data, label); got != want {
			t.Errorf("PDF contains %q %d times, want %d", label, got, want)
		}
	}
}
