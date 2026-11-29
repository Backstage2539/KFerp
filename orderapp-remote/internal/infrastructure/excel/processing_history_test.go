package excel

import (
	"bytes"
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
