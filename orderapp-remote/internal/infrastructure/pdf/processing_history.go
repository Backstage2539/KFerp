package pdf

import (
	"bytes"
	"fmt"
	"github.com/jung-kurt/gofpdf"
	app "orderapp/internal/application/customerportal"
	"path/filepath"
	"strings"
)

func RenderProcessingBill(customer string, b app.CustomerBillDetail) ([]byte, error) {
	font, err := (SalesOrderRenderer{}).resolveFontPath()
	if err != nil {
		return nil, err
	}
	p := gofpdf.New("P", "mm", "A4", filepath.Dir(font))
	p.SetMargins(16, 15, 16)
	p.SetAutoPageBreak(true, 17)
	p.AddUTF8Font("bill", "", filepath.Base(font))
	p.SetHeaderFunc(func() {
		p.SetFont("bill", "", 17)
		p.CellFormat(0, 10, "代加工费用账单", "", 1, "L", false, 0, "")
		p.SetFont("bill", "", 10)
		p.MultiCell(0, 6, customer+"　"+b.SettlementNo, "", "L", false)
		p.Ln(2)
	})
	p.SetFooterFunc(func() {
		p.SetY(-12)
		p.SetFont("bill", "", 9)
		p.CellFormat(0, 6, fmt.Sprintf("第 %d 页", p.PageNo()), "", 0, "C", false, 0, "")
	})
	p.AddPage()
	p.SetFont("bill", "", 11)
	p.MultiCell(0, 7, fmt.Sprintf("%s　金额 %s %s　出账 %s", app.HistoryStatusLabel(b.Status), b.TotalAmount, b.Currency, b.ConfirmedAt), "", "L", false)
	p.Ln(3)
	sheet := app.BillSheets(b)[1]
	for _, row := range sheet.Rows {
		parts := make([]string, len(row.Cells))
		for i, v := range row.Cells {
			value := fmt.Sprint(v)
			if v == nil || value == "" {
				value = "未记录"
			}
			parts[i] = sheet.Columns[i] + " " + value
		}
		p.SetFont("bill", "", 10)
		p.MultiCell(0, 6, strings.Join(parts[:4], "　"), "", "L", false)
		p.MultiCell(0, 6, strings.Join(parts[4:], "　"), "", "L", false)
		p.Ln(3)
	}
	var buf bytes.Buffer
	if err = p.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
