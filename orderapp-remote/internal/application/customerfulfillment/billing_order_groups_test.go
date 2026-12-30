package customerfulfillment

import (
	"encoding/json"
	"testing"
)

func TestBillingOrderGroupsPreserveSourcesAndAmounts(t *testing.T) {
	lines := []SettlementLineSummary{
		{SourceType: "customer_fee_item", SourceID: 8, ChargeType: "shipping", SourceNo: "SF-1", Detail: &BillingLineDetail{OrderID: 5, OrderNo: "SO5", Cargo: []BillingCargoItem{{Name: "豆"}}, Shipments: []AccountShipment{{TrackingNo: "SF-1"}}}, ReceivableCents: 50, AmountCents: 50, DueCents: 50},
		{SourceType: "order", SourceID: 4, SourceNo: "SO4", ChargeType: "order_goods", AmountCents: 25500, DueCents: 25500},
		{SourceType: "order", SourceID: 5, ChargeType: "order_goods", OccurredAt: "2026-12-29", Detail: &BillingLineDetail{OrderID: 5, ReceiverAddress: "门店甲", ChargeType: "order_goods", Items: []AccountOrderItem{{Name: "豆"}}}, ReceivableCents: 5200, AmountCents: 5000, IssuedReceivedCents: 200, ReceivedCents: 300, DueCents: 4700},
		{SourceType: "customer_fee_item", SourceID: 4, SourceNo: "SO4", ChargeType: "storage", AmountCents: 10},
		{SourceType: "customer_fee_item", SourceID: 5, SourceNo: "SO4", ChargeType: "storage", AmountCents: 20},
		{SourceType: "customer_fee_item", SourceID: 9, SourceNo: "SF-2", ChargeType: "shipping", Detail: &BillingLineDetail{OrderID: 5, Shipments: []AccountShipment{{TrackingNo: "SF-2"}}}, ReceivableCents: 100, AmountCents: 100, DueCents: 100},
	}
	before, _ := json.Marshal(lines)
	groups := BillingOrderGroups(lines)
	if len(groups) != 4 || groups[1].OrderNo != "SO4" || groups[1].OrderID != 4 || groups[2].OrderID != 0 || groups[3].OrderID != 0 {
		t.Fatalf("groups %+v", groups)
	}
	g := groups[0]
	if g.OrderID != 5 || g.OrderNo != "SO5" || g.OccurredAt != "2026-12-29" || len(g.Lines) != 3 || g.Lines[0].SourceNo != "SF-1" || g.Lines[2].Detail.Shipments[0].TrackingNo != "SF-2" {
		t.Fatalf("order attribution: %+v", g)
	}
	if g.Detail == nil || g.Detail.ReceiverAddress != "门店甲" || len(g.Detail.Items) != 1 || len(g.Detail.Cargo) > 0 || len(g.Detail.Shipments) > 0 {
		t.Fatalf("shared detail: %+v", g.Detail)
	}
	if v := g.Totals; v.ReceivableCents != 5350 || v.AmountCents != 5150 || v.IssuedReceivedCents != 200 || v.ReceivedCents != 300 || v.DueCents != 4850 {
		t.Fatalf("totals %+v", v)
	}
	after, _ := json.Marshal(lines)
	if string(before) != string(after) {
		t.Fatal("grouping modified original lines")
	}
}

func TestBillingOrderGroupsPreserveSnapshot(t *testing.T) {
	g := BillingOrderGroups([]SettlementLineSummary{
		{Detail: &BillingLineDetail{OrderID: 10, OrderNo: "原单", ReceiverAddress: "原地址", ReceiverAddressSource: "出账时订单收货地址", Cargo: []BillingCargoItem{{Name: "货物"}}, CargoSource: "出账快照"}},
		{Detail: &BillingLineDetail{OrderID: 10, OrderNo: "原单", ReceiverAddress: "现地址", ReceiverAddressSource: "订单当前收货地址", Cargo: []BillingCargoItem{{Name: "货物"}}, CargoSource: "原单当前信息"}},
		{Detail: &BillingLineDetail{OrderID: 11, OrderNo: "原单"}},
	})
	if len(g) != 2 || len(g[0].Detail.Cargo) != 1 || g[0].Detail.CargoSource != "出账快照" || g[0].Detail.ReceiverAddress != "原地址" {
		t.Fatalf("merged conflicting orders or changed snapshot: %+v", g)
	}
}
