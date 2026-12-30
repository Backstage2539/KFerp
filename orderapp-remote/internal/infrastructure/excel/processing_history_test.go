package excel

import (
	"bytes"
	"encoding/json"
	"github.com/xuri/excelize/v2"
	app "orderapp/internal/application/customerportal"
	"testing"
)

func TestProcessingHistoryWorkbookUsesNumericCellsAndLiteralNames(t *testing.T) {
	data, err := RenderProcessingHistory("马孝金", app.ProcessingHistoryQuery{DateFrom: "2026-11-01"}, []app.ProcessingHistoryPage{{Title: "库存收发存", Columns: []string{"商品", "期初", "期末"}, Rows: []app.ProcessingHistoryRow{{Cells: []any{"=1+1", 10.25, 12.5}}, {Cells: []any{"历史", nil, 0}}}}})
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if v, _ := f.GetCellValue("库存收发存", "A2"); v != "=1+1" {
		t.Fatal(v)
	}
	if formula, _ := f.GetCellFormula("库存收发存", "A2"); formula != "" {
		t.Fatal(formula)
	}
	if v, _ := f.GetCellValue("库存收发存", "C2"); v != "12.5" {
		t.Fatal(v)
	}
	if v, _ := f.GetCellValue("库存收发存", "B3"); v != "未记录" {
		t.Fatal(v)
	}
}

func TestProcessingHistoryWorkbookPublishesAllUsedRanges(t *testing.T) {
	data, err := RenderProcessingHistory("客户", app.ProcessingHistoryQuery{}, []app.ProcessingHistoryPage{
		{Title: "加工费明细", Columns: []string{"工单号", "数量", "金额"}, Rows: []app.ProcessingHistoryRow{{Cells: []any{"WO1", 2, 26}}, {Cells: []any{"WO2", 5, 65}}}},
		{Title: "空表", Columns: []string{"运单", "数量"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, w := range []struct{ sheet, area string }{{"报表范围", "A1:F2"}, {"加工费明细", "A1:C3"}, {"空表", "A1:B1"}} {
		actual, err := f.GetSheetDimension(w.sheet)
		if err != nil || actual != w.area {
			t.Errorf("%s range %s, expected %s, err=%v", w.sheet, actual, w.area, err)
		}
	}
}

func TestProcessingBillManualAmountsRemainNumeric(t *testing.T) {
	var b app.CustomerBillDetail
	if err := json.Unmarshal([]byte(`{"total_amount":"13.50","lines":[{"operation_name":"包装","fee_name":"装盒","base_quantity":"5","unit_price":"3.0","manual":true,"calculated_amount":"15.00","amount":"12.50"},{"fee_name":"手封","amount":"1.00"},{"fee_name":"免收","manual":true,"calculated_amount":"2.35","amount":"0.00"}]}`), &b); err != nil {
		t.Fatal(err)
	}
	data, err := RenderProcessingHistory("测试客户", app.ProcessingHistoryQuery{}, app.BillSheets(b))
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for cell, want := range map[string]string{"C2": "包装", "I1": "出账金额", "I2": "12.5", "J1": "原试算金额", "J2": "15", "K1": "调整差额", "K2": "-2.5", "L2": "手动调整", "J3": "—", "I4": "0", "K4": "-2.35"} {
		value, _ := f.GetCellValue("加工费明细", cell, excelize.Options{RawCellValue: true})
		if value != want {
			t.Errorf("%s = %q, want %q", cell, value, want)
		}
	}
	for _, cell := range []string{"I2", "J2", "K2", "I4"} {
		typ, _ := f.GetCellType("加工费明细", cell)
		if typ != excelize.CellTypeNumber && typ != excelize.CellTypeUnset {
			t.Fatalf("numeric cell %s has type %d", cell, typ)
		}
	}
	if cols := app.BillSheets(app.CustomerBillDetail{})[1].Columns; len(cols) != 9 || cols[8] != "金额" {
		t.Fatalf("legacy export changed: %v", cols)
	}
}
