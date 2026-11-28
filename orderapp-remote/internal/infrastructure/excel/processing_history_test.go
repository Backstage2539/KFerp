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
