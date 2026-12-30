package customerfulfillment

import (
	"strings"
	"testing"
)

func TestStockDispatchBillDocument(t *testing.T) {
	d := &BillingLineDetail{OrderID: 5, OrderNo: "SO-X", FulfillmentMode: "stock", ChargeType: "order_goods", ReceiverAddress: "甲店", Items: []AccountOrderItem{{Name: "测试豆", Spec: "454g", Quantity: "24", Unit: "袋", UnitPrice: "43", LineTotal: "1032"}}}
	g := SettlementLineSummary{ChargeType: "order_goods", SourceType: "order", SourceID: 5, Detail: d, AmountCents: 103200, AdjustmentCents: 103200}
	ship := SettlementLineSummary{ChargeType: "shipping", SourceType: "order", SourceID: 5, AmountCents: 2710, ReceivableCents: 2710, DueCents: 2710, Detail: &BillingLineDetail{OrderID: 5, OrderNo: "SO-X", FulfillmentMode: "stock", ReceiverAddress: "甲店", ChargeType: "shipping", Cargo: []BillingCargoItem{{Name: "测试豆", Spec: "454g", Quantity: "24", Unit: "袋"}}}}
	bill := BillingBill{SettlementResult: SettlementResult{TotalAmountCents: 105910, ReceivableCents: 2710, Lines: []SettlementLineSummary{g, ship}}, DueAmountCents: 2710, AdjustmentCents: 103200}
	out := bill.CustomerDocument()
	if out.TotalAmountCents != 2710 || out.ReceivableCents != 2710 || out.DueAmountCents != 2710 || len(out.Lines) != 1 || out.Lines[0].ChargeType != "shipping" {
		t.Errorf("wrong document total %d, rows %d", out.TotalAmountCents, len(out.Lines))
	}
	for _, details := range []*BillingLineDetail{d, ship.Detail} {
		if text := strings.Join(BillingDetailText(*details), "\n"); text != "收货地址：甲店\n订单货物：测试豆 454g" {
			t.Errorf("details %q", text)
		}
	}
	if len(bill.Lines) != 2 || d.Items[0].Quantity != "24" || d.Items[0].UnitPrice != "43" || ship.Detail.Cargo[0].Quantity != "24" {
		t.Fatal("mutated internal data")
	}
	for _, change := range []func(*SettlementLineSummary){func(l *SettlementLineSummary) { l.AdjustmentCents-- }, func(l *SettlementLineSummary) { l.ReceivedCents = 1 }, func(l *SettlementLineSummary) { l.IssuedReceivedCents = 1 }, func(l *SettlementLineSummary) { l.SourceID++ }, func(l *SettlementLineSummary) {
		l.Detail = &BillingLineDetail{FulfillmentMode: "on_demand", OrderID: 5}
	}} {
		l := g
		change(&l)
		bill.Lines[0] = l
		if len(bill.CustomerDocument().Lines) != 2 {
			t.Fatal("lost a valid charge")
		}
	}
}
