package excel

import (
	"fmt"
	"github.com/xuri/excelize/v2"
	app "orderapp/internal/application/customerportal"
)

func RenderProcessingHistory(customer string, q app.ProcessingHistoryQuery, sheets []app.ProcessingHistoryPage) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	if err := f.SetSheetName("Sheet1", "报表范围"); err != nil {
		return nil, err
	}
	style, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "FFFFFF"}, Fill: excelize.Fill{Type: "pattern", Color: []string{"385647"}, Pattern: 1}})
	if err != nil {
		return nil, err
	}
	for i, row := range [][]any{{"客户", "起始日期", "截止日期", "商品", "单号", "状态"}, {customer, q.DateFrom, q.DateTo, q.Product, q.Document, q.Status}} {
		if err = f.SetSheetRow("报表范围", fmt.Sprintf("A%d", i+1), &row); err != nil {
			return nil, err
		}
	}
	if err = f.SetCellStyle("报表范围", "A1", "F1", style); err != nil {
		return nil, err
	}
	if err = f.SetColWidth("报表范围", "A", "F", 22); err != nil {
		return nil, err
	}
	if err = f.SetSheetDimension("报表范围", "A1:F2"); err != nil {
		return nil, err
	}
	for _, s := range sheets {
		if _, err = f.NewSheet(s.Title); err != nil {
			return nil, err
		}
		if err = f.SetSheetRow(s.Title, "A1", &s.Columns); err != nil {
			return nil, err
		}
		columnCount := max(1, len(s.Columns))
		last, err := excelize.ColumnNumberToName(columnCount)
		if err != nil {
			return nil, err
		}
		if err = f.SetCellStyle(s.Title, "A1", last+"1", style); err != nil {
			return nil, err
		}
		if err = f.SetColWidth(s.Title, "A", last, 23); err != nil {
			return nil, err
		}
		if err = f.SetPanes(s.Title, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}); err != nil {
			return nil, err
		}
		for i, row := range s.Rows {
			if i+2 > excelize.TotalRows {
				return nil, fmt.Errorf("%s数据量超过 Excel 单表上限，请缩小日期范围", s.Title)
			}
			columnCount = max(columnCount, len(row.Cells))
			cells := append([]any(nil), row.Cells...)
			for k, v := range cells {
				if v == nil || v == "" {
					cells[k] = "未记录"
				}
			}
			if err = f.SetSheetRow(s.Title, fmt.Sprintf("A%d", i+2), &cells); err != nil {
				return nil, err
			}
		}
		end, err := excelize.CoordinatesToCellName(columnCount, len(s.Rows)+1)
		if err != nil {
			return nil, err
		}
		if err = f.SetSheetDimension(s.Title, "A1:"+end); err != nil {
			return nil, err
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
