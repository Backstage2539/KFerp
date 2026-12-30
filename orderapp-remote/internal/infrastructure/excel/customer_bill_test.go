package excel

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
	app "orderapp/internal/application/customerfulfillment"
)

func TestRenderCustomerBillIncludesSnapshotAndCurrentBalances(t *testing.T) {
	body, err := RenderCustomerBill(app.BillingBill{
		SettlementResult: app.SettlementResult{SettlementNo: "CB-488-001", PeriodFrom: "2026-10-01", PeriodTo: "2026-10-31", TotalAmountCents: 1800, ReceivedCents: 500, DueAmountCents: 1300,
			Lines: []app.SettlementLineSummary{{ChargeType: "shipping", OccurredAt: "2026-10-22", SourceNo: "SF001", Description: "顺丰运费", ReceivableCents: 2000, AmountCents: 1800, IssuedReceivedCents: 200, ReceivedCents: 500, DueCents: 1300}}},
		CustomerName: "吴国宏",
	})
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	for cell, want := range map[string]string{"B1": "吴国宏", "D1": "CB-488-001", "A5": "费用类型分类小计", "A6": "运费", "B6": "18", "A7": "费用类型", "B7": "订单日期", "B8": "2026-10-22", "C7": "单号", "D8": "顺丰运费", "E8": "20", "F8": "18", "G8": "2", "H8": "5", "I8": "13"} {
		got, err := book.GetCellValue("费用明细", cell)
		if err != nil || got != want {
			t.Fatalf("%s=%q err=%v want %q", cell, got, err, want)
		}
	}
}

func TestRenderCustomerBillIncludesOrderAndWaybillDetails(t *testing.T) {
	bill := app.BillingBill{SettlementResult: app.SettlementResult{SettlementNo: "CB-1", Lines: []app.SettlementLineSummary{{ChargeType: "shipping", AmountCents: 1110, Detail: &app.BillingLineDetail{OrderNo: "SO-117", ChargeType: "shipping", InformationSource: "出账快照", Shipments: []app.AccountShipment{{TrackingNo: "SF-123", ShippedAt: "2026-10-26", SettlementWeightKG: "1.2"}}}}}}}
	body, err := RenderCustomerBill(bill)
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	detail, err := book.GetCellValue("费用明细", "J8")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"SO-117", "SF-123", "1.2", "出账快照"} {
		if !strings.Contains(detail, want) {
			t.Fatalf("detail %q missing %q", detail, want)
		}
	}
	amount, _ := book.GetCellValue("费用明细", "F8")
	if amount != "11.1" {
		t.Fatalf("amount=%q", amount)
	}
	for cell, want := range map[string]string{"A2": "SO-117", "C2": "11.1", "M2": "SF-123", "N2": "1.2", "O1": "收货地址", "P1": "地址来源", "O2": "未记录"} {
		got, err := book.GetCellValue("订单明细", cell)
		if err != nil || got != want {
			t.Fatalf("订单明细 %s=%q err=%v, want %q", cell, got, err, want)
		}
	}
}

func TestRenderCustomerBillShowsOrderAddressSource(t *testing.T) {
	var detail app.BillingLineDetail
	if err := json.Unmarshal([]byte(`{"order_id":190,"order_no":"SO-190","charge_type":"shipping","information_source":"出账快照","receiver_address":"云南省昆明市测试路1号","receiver_address_source":"出账时订单收货地址","shipments":[{"tracking_no":"SF123","settlement_weight_kg":"1.25"}]}`), &detail); err != nil {
		t.Fatal(err)
	}
	body, err := RenderCustomerBill(app.BillingBill{SettlementResult: app.SettlementResult{Lines: []app.SettlementLineSummary{{ChargeType: "shipping", AmountCents: 100, Detail: &detail}}}})
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	for cell, want := range map[string]string{"N2": "1.25", "O2": "云南省昆明市测试路1号", "P2": "出账快照"} {
		got, err := book.GetCellValue("订单明细", cell)
		if err != nil || got != want {
			t.Fatalf("订单明细 %s=%q err=%v want %q", cell, got, err, want)
		}
	}
	text, err := book.GetCellValue("费用明细", "J8")
	if err != nil || !strings.Contains(text, "云南省昆明市测试路1号") || !strings.Contains(text, "收货地址：云南省昆明市测试路1号") || strings.Contains(text, "出账时订单收货地址") || !strings.Contains(text, "1.25 kg") {
		t.Fatalf("费用明细 J8=%q err=%v", text, err)
	}
}

func TestRenderCustomerBillFilterableDeliveryFields(t *testing.T) {
	bill := app.BillingBill{SettlementResult: app.SettlementResult{Lines: []app.SettlementLineSummary{
		{ChargeType: "shipping", AmountCents: 800, Detail: &app.BillingLineDetail{
			OrderID: 12, OrderNo: "SO-012", ReceiverAddress: "昆明市咖啡路 8 号", ReceiverAddressSource: "订单当前收货地址",
			Shipments: []app.AccountShipment{{TrackingNo: "SF001", ShippedAt: "2026-12-09 10:00"}, {TrackingNo: "SF002", ShippedAt: "2026-12-10 12:00"}},
		}},
		{ChargeType: "order_goods", AmountCents: 5000, Detail: &app.BillingLineDetail{
			OrderID: 13, OrderNo: "SO-013", DeliveryMode: "customer_stock", ReceiverAddress: "留厂库存", ReceiverAddressSource: "出账时订单收货地址",
		}},
		{ChargeType: "order_goods", AmountCents: 1000, Detail: &app.BillingLineDetail{OrderID: 14, OrderNo: "SO-014"}},
		{ChargeType: "shipping", AmountCents: 200, SourceNo: "SF004"},
	}}}
	body, err := RenderCustomerBill(bill)
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	for sheet, checks := range map[string]map[string]string{
		"费用明细": {
			"K8": "订单", "L8": "收货地址", "M8": "发货时间",
			"F9": "8", "K9": "SO-012", "L9": "昆明市咖啡路 8 号", "M9": "2026-12-09 10:00\n2026-12-10 12:00",
			"F10": "50", "K10": "SO-013", "L10": "留厂库存", "M10": "—",
			"F11": "10", "K11": "SO-014", "L11": "未记录", "M11": "未记录",
			"F12": "2", "K12": "", "L12": "", "M12": "",
		},
		"订单明细": {
			"C2": "8", "C3": "", "L2": "2026-12-09 10:00", "L3": "2026-12-10 12:00",
			"M2": "SF001", "M3": "SF002", "P2": "当前订单", "O4": "留厂库存", "L4": "—",
		},
	} {
		for cell, want := range checks {
			got, err := book.GetCellValue(sheet, cell)
			if err != nil || got != want {
				t.Errorf("%s %s=%q err=%v want %q", sheet, cell, got, err, want)
			}
		}
	}
}

func TestRenderCustomerBillUnpricedCargo(t *testing.T) {
	var d app.BillingLineDetail
	if err := json.Unmarshal([]byte(`{"order_id":7,"order_no":"SO-A","charge_type":"shipping","information_source":"出账快照","cargo":[{"name":"咖啡豆（454g）","quantity":"2","unit":"袋","spec":"454g"},{"name":"赠品","spec":"4g","quantity":"1","unit":"袋"}],"cargo_source":"原单当前信息","shipments":[{"tracking_no":"SF-A"}]}`), &d); err != nil {
		t.Fatal(err)
	}
	body, err := RenderCustomerBill(app.BillingBill{SettlementResult: app.SettlementResult{Lines: []app.SettlementLineSummary{{ChargeType: "shipping", AmountCents: 1550, Detail: &d}}}})
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	for sheet, cells := range map[string]map[string]string{
		"费用明细": {"F8": "15.5", "N7": "订单货物", "N8": "咖啡豆（454g） × 2袋、赠品 4g × 1袋（原单当前信息）"},
		"订单明细": {"C2": "15.5", "M2": "SF-A", "C3": "", "D3": "原单当前信息", "E3": "咖啡豆（454g）", "F3": "454g", "G3": "2", "H3": "袋", "I3": "", "J3": "", "K3": "", "E4": "赠品", "C4": ""},
	} {
		for cell, want := range cells {
			if got, err := book.GetCellValue(sheet, cell); err != nil || got != want {
				t.Errorf("%s %s=%q want %q err=%v", sheet, cell, got, want, err)
			}
		}
	}
}

func TestRenderCustomerBillCreditKeepsOriginalAmountAndCash(t *testing.T) {
	bill := app.BillingBill{
		SettlementResult: app.SettlementResult{
			TotalAmountCents: 104750,
			Lines: []app.SettlementLineSummary{
				{ChargeType: "order_goods", AmountCents: 103200, AdjustmentCents: 103200},
				{ChargeType: "shipping", AmountCents: 1550, ReceivableCents: 1550, DueCents: 1550},
			},
		},
		AdjustmentCents: 103200, DueAmountCents: 1550,
	}
	body, err := RenderCustomerBill(bill)
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	for cell, want := range map[string]string{
		"B4": "1047.5", "F4": "0", "H4": "15.5", "I4": "冲减合计", "J4": "1032",
		"N8": "订单货物", "O8": "冲减（元）",
		"E9": "0", "F9": "1032", "H9": "0", "I9": "0", "O9": "1032",
		"E10": "15.5", "I10": "15.5", "O10": "0",
	} {
		if got, err := book.GetCellValue("费用明细", cell); err != nil || got != want {
			t.Errorf("费用明细 %s=%q want %q err=%v", cell, got, want, err)
		}
	}
}
