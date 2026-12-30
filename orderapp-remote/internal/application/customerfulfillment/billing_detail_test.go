package customerfulfillment

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBillingDetailUsesOnlyMatchedShipmentAndPreservesAmount(t *testing.T) {
	line := SettlementLineSummary{ChargeType: "shipping", SourceType: "customer_fee_item", SourceID: 21, AmountCents: 1110}
	fee := AccountFee{ID: 21, OrderID: 7, OrderNo: "SO-7", TrackingNo: "SF-A"}
	order := AccountOrder{ID: 7, OrderNo: "SO-7"}
	shipments := []AccountShipment{{OrderID: 7, TrackingNo: "SF-A", ShippedAt: "2026-10-26 10:00", SettlementWeightKG: "1.2"}, {OrderID: 7, TrackingNo: "SF-B"}}
	detail := BuildBillingLineDetail(line, order, fee, shipments, "原单当前信息")
	if detail.OrderNo != "SO-7" || detail.AmountCents != 1110 || len(detail.Shipments) != 1 || detail.Shipments[0].TrackingNo != "SF-A" || detail.InformationSource != "原单当前信息" {
		t.Fatalf("incorrect bill detail: %+v", detail)
	}
}

func TestBillingDetailDoesNotAddGoodsToServiceFee(t *testing.T) {
	line := SettlementLineSummary{ChargeType: "direct_ship_service", AmountCents: 300}
	order := AccountOrder{ID: 7, OrderNo: "SO-7", Items: []AccountOrderItem{{Name: "咖啡豆"}}}
	detail := BuildBillingLineDetail(line, order, AccountFee{}, nil, "出账快照")
	if len(detail.Items) != 0 || detail.AmountCents != 300 {
		t.Fatalf("service line leaked goods: %+v", detail)
	}
}

func TestBillingDetailTextShowsMissingFieldsWithoutInventingThem(t *testing.T) {
	d := BillingLineDetail{OrderNo: "SO-7", InformationSource: "原单当前信息", Shipments: []AccountShipment{{TrackingNo: "SF-1"}}}
	got := BillingDetailText(d)
	joined := strings.Join(got, " ")
	for _, want := range []string{"SO-7", "原单当前信息", "SF-1", "未记录"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("detail %q missing %q", joined, want)
		}
	}
}

func TestOtherFeeAppearsOnlyInBilledOrderDetail(t *testing.T) {
	order := AccountOrder{ID: 9, OtherFeeCents: 2350, OtherFeeNote: "定制标签"}
	for _, tt := range []struct {
		charge  string
		amount  int64
		wantFee int64
	}{{"order_goods", 12350, 2350}, {"shipping", 2000, 0}} {
		detail := BuildBillingLineDetail(SettlementLineSummary{ChargeType: tt.charge, AmountCents: tt.amount}, order, AccountFee{}, nil, "出账快照")
		if detail.AmountCents != tt.amount || detail.OtherFeeCents != tt.wantFee {
			t.Fatalf("%s detail: %+v", tt.charge, detail)
		}
		shown := strings.Contains(strings.Join(BillingDetailText(detail), "\n"), "其他费用：¥23.50（定制标签）")
		if shown != (tt.wantFee != 0) {
			t.Fatalf("%s detail text: %v", tt.charge, BillingDetailText(detail))
		}
	}
}

func TestOrderFeeGroupIncludesOtherFeeInOrderAmountOnce(t *testing.T) {
	order := AccountOrder{ID: 1, TotalCents: 15200, ShippingCents: 1200, OtherFeeCents: 4000, OtherFeeNote: "贴标", PaidCents: 5000, InPeriod: true}
	groups, summary := BuildOrderFeeGroups([]AccountOrder{order}, nil)
	if summary.PayableCents != 15200 || summary.DueCents != 10200 || len(groups[0].FeeLines) != 2 || !strings.Contains(groups[0].FeeLines[0].FeeName, "其他费用：¥40.00（贴标）") {
		t.Fatalf("customer order charges: %+v, %+v", groups, summary)
	}
}

func TestBillingGroupShowsOnlySelectedPackages(t *testing.T) {
	order := AccountOrder{ID: 12}
	fee := AccountFee{TrackingNo: "SF-A\nSF-C"}
	shipments := []AccountShipment{{OrderID: 12, TrackingNo: "SF-A"}, {OrderID: 12, TrackingNo: "SF-B"}, {OrderID: 12, TrackingNo: "SF-C"}}
	detail := BuildBillingLineDetail(SettlementLineSummary{ChargeType: "shipping"}, order, fee, shipments, "出账快照")
	if len(detail.Shipments) != 2 || detail.Shipments[0].TrackingNo != "SF-A" || detail.Shipments[1].TrackingNo != "SF-C" {
		t.Fatalf("group packages %+v", detail.Shipments)
	}
}

func TestBillingDetailTextUsesShortAddressLabelWithoutLosingProvenance(t *testing.T) {
	for _, source := range []string{"出账时订单收货地址", "订单当前收货地址", ""} {
		d := BillingLineDetail{OrderID: 12, ReceiverAddress: "留厂库存", ReceiverAddressSource: source}
		got := BillingDetailText(d)
		if len(got) != 2 || got[1] != "收货地址：留厂库存" || d.ReceiverAddressSource != source {
			t.Fatalf("address label: %+v", got)
		}
	}
}

func TestBillingGoodsDetailShowsOnlyOwnActualShipments(t *testing.T) {
	shipments := []AccountShipment{
		{OrderID: 12, TrackingNo: "A", ShippedAt: "2026-12-03 12:30", ShippingCents: 1500},
		{OrderID: 13, TrackingNo: "B", ShippedAt: "2026-12-04 12:30"},
		{OrderID: 12, TrackingNo: "PENDING"},
	}
	for _, kind := range []string{"order_goods", "product"} {
		got := BuildBillingLineDetail(SettlementLineSummary{ChargeType: kind, AmountCents: 4500}, AccountOrder{ID: 12}, AccountFee{}, shipments, "出账快照")
		if len(got.Shipments) != 1 || got.Shipments[0].TrackingNo != "A" || got.Shipments[0].ShippingCents != 0 || got.AmountCents != 4500 {
			t.Fatalf("%s: %+v", kind, got)
		}
	}
}

func TestBillingCargoTextHasNoGoodsCharges(t *testing.T) {
	var d BillingLineDetail
	if err := json.Unmarshal([]byte(`{"charge_type":"direct_ship_service","cargo_source":"原单当前信息","cargo":[{"name":"咖啡豆（454g）","quantity":"2","unit":"袋","spec":"454g"},{"name":"赠品","spec":"4g","quantity":"1","unit":"袋"}]}`), &d); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(BillingItemDetailText(d), " "); got != "订单货物：咖啡豆（454g） × 2袋、赠品 4g × 1袋（原单当前信息）" {
		t.Fatalf("unpriced cargo detail %q", got)
	}
}
