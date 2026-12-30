package excel

import (
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
	app "orderapp/internal/application/customerfulfillment"
)

func TestMergedCustomerBillExcelShowsOnlyNewStatement(t *testing.T) {
	d := &app.BillingLineDetail{OrderID: 8, OrderNo: "SO-8", ReceiverAddress: "示例门店", FulfillmentMode: "stock"}
	bill := app.BillingBill{
		CustomerName: "示例客户", Status: "confirmed", IssuedAt: "2026-12-31 16:00", ReceivedCents: 200, DueAmountCents: 1770, AdjustmentCents: 103200,
		MergedBills: []app.BillingBill{
			{SettlementResult: app.SettlementResult{SettlementNo: "CB-74-1", TotalAmountCents: 105100}, IssuedAt: "2026-12-29 09:36", DueAmountCents: 1900},
			{SettlementResult: app.SettlementResult{SettlementNo: "CB-74-2", TotalAmountCents: 70}, IssuedAt: "2026-12-30 15:10", DueAmountCents: 70},
		},
		SettlementResult: app.SettlementResult{SettlementNo: "CBM-74-0123456789ab", ReceivableCents: 1970, TotalAmountCents: 105170, Lines: []app.SettlementLineSummary{
			{SourceSettlementNo: "CB-74-1", Detail: d, SourceType: "order", SourceID: 8, ChargeType: "order_goods", AmountCents: 103200, AdjustmentCents: 103200},
			{SourceSettlementNo: "CB-74-1", Detail: d, ChargeType: "shipping", ReceivableCents: 1900, AmountCents: 1900, ReceivedCents: 200, DueCents: 1700},
			{SourceSettlementNo: "CB-74-2", Detail: d, ChargeType: "direct_ship_service", ReceivableCents: 70, AmountCents: 70, DueCents: 70},
		}},
	}
	f := openBillOrders(t, bill)
	if f.GetActiveSheetIndex() != 0 || strings.Join(f.GetSheetList(), "/") != "按订单汇总/费用明细/订单明细" {
		t.Fatalf("unexpected sheet order %v", f.GetSheetList())
	}
	for sheet, wants := range map[string]map[string]string{
		"费用明细":  {"D1": bill.SettlementNo, "B2": "已出账", "B3": bill.IssuedAt, "B4": "19.7", "F4": "2", "H4": "17.7", "I9": "17", "I10": "0.7"},
		"订单明细":  {"B2": "运费", "C2": "19", "B3": "代发服务费", "C3": "0.7"},
		"按订单汇总": {"A7": "账单合计", "F3": "17.7", "E7": "2", "F7": "17.7"},
	} {
		for cell, want := range wants {
			if got, err := f.GetCellValue(sheet, cell, excelize.Options{RawCellValue: true}); err != nil || got != want {
				t.Errorf("%s %s got %q want %q %v", sheet, cell, got, want, err)
			}
		}
		rows, err := f.GetRows(sheet)
		if err != nil {
			t.Fatal(err)
		}
		var all strings.Builder
		for _, row := range rows {
			all.WriteString(strings.Join(row, "|") + "\n")
		}
		for _, value := range []string{"合并", "原账单", "CB-74-", "2026-12-29 09:36", "2026-12-30 15:10", "冲减", "1032", "1051.7", "订单款项"} {
			if strings.Contains(all.String(), value) {
				t.Errorf("%s exposes %s", sheet, value)
			}
		}
		if sheet == "按订单汇总" {
			for _, s := range []string{"客户对账单", bill.SettlementNo, "SO-8", "小计", "账单合计"} {
				if strings.Count(all.String(), s) != 1 {
					t.Errorf("%s repeated or absent in %q", s, all.String())
				}
			}
		}
	}
}
