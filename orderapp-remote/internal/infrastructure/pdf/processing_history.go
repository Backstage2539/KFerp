package pdf

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/jung-kurt/gofpdf"
	app "orderapp/internal/application/customerportal"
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
	pageW, pageH := p.GetPageSize()
	width := pageW - 32
	p.SetHeaderFunc(func() {
		p.SetTextColor(29, 65, 58)
		p.SetFont("bill", "", 17)
		p.CellFormat(0, 10, "代加工费用账单", "", 1, "L", false, 0, "")
		p.SetFont("bill", "", 10)
		for _, text := range salesOrderWrapCellText(p, customer+"　"+b.SettlementNo, width) {
			p.CellFormat(0, 6, text, "", 1, "L", false, 0, "")
		}
		p.Ln(2)
	})
	p.SetFooterFunc(func() {
		p.SetY(-12)
		p.SetFont("bill", "", 9)
		p.CellFormat(0, 6, fmt.Sprintf("第 %d 页", p.PageNo()), "", 0, "C", false, 0, "")
	})
	p.AddPage()
	p.SetFont("bill", "", 11)
	p.SetFillColor(227, 241, 235)
	p.SetTextColor(29, 65, 58)
	p.MultiCell(0, 10, fmt.Sprintf(" %s　出账合计 %s %s　出账时间 %s", app.HistoryStatusLabel(b.Status), b.TotalAmount, b.Currency, b.ConfirmedAt), "", "L", true)
	p.Ln(4)
	p.SetFont("bill", "", 10)
	p.SetDrawColor(208, 222, 217)
	sheet := app.BillSheets(b)[1]
	for index, row := range sheet.Rows {
		line := b.Lines[index]
		parts := make([]string, 8)
		for i, v := range row.Cells[:8] {
			value := fmt.Sprint(v)
			if v == nil || value == "" {
				value = "未记录"
			}
			parts[i] = sheet.Columns[i] + " " + value
		}
		amount := "出账金额 " + processingBillMoney(line.Amount)
		amountW := p.GetStringWidth(amount) + 6
		// Keep the work reference, price basis and change on the same page.
		// gofpdf's UTF-8 MultiCell can skip a Chinese character at a wrap.
		first := salesOrderWrapCellText(p, strings.Join(parts[:2], "　"), width-amountW)
		detail := salesOrderWrapCellText(p, strings.Join(parts[2:4], "　"), width)
		detail = append(detail, salesOrderWrapCellText(p, strings.Join(parts[4:], "　"), width)...)
		var manual []string
		if line.Manual {
			manual = salesOrderWrapCellText(p, processingBillAdjustmentText(line), width)
		}
		height := 6*float64(len(first)+len(detail)) + 8*float64(len(manual)) + 4
		if p.GetY()+height > pageH-17 && height < pageH-55 {
			p.AddPage()
		}
		p.SetTextColor(20, 49, 56)
		p.CellFormat(width-amountW, 6, first[0], "", 0, "L", false, 0, "")
		p.SetTextColor(11, 104, 74)
		p.CellFormat(amountW, 6, amount, "", 1, "R", false, 0, "")
		p.SetTextColor(20, 49, 56)
		for _, text := range first[1:] {
			p.CellFormat(0, 6, text, "", 1, "L", false, 0, "")
		}
		p.SetTextColor(69, 88, 99)
		for _, text := range detail {
			p.CellFormat(0, 6, text, "", 1, "L", false, 0, "")
		}
		p.SetTextColor(26, 87, 67)
		p.SetFillColor(240, 247, 244)
		for _, text := range manual {
			p.CellFormat(0, 8, text, "", 1, "L", true, 0, "")
		}
		p.Ln(1.5)
		p.Line(16, p.GetY(), pageW-16, p.GetY())
		p.Ln(2.5)
	}
	var buf bytes.Buffer
	if err = p.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func processingBillMoney(value string) string {
	if value == "" {
		return "未记录"
	}
	return value + " 元"
}

func processingBillAdjustmentText(line app.CustomerBillLine) string {
	return "原试算 " + processingBillMoney(line.CalculatedAmount) + "　调整差额 " + processingBillMoney(line.AdjustmentAmount()) + "　手动调整后 " + processingBillMoney(line.Amount)
}
