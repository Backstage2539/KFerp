package pdf

import (
	"fmt"
	"strings"

	"github.com/jung-kurt/gofpdf"
	app "orderapp/internal/application/customerfulfillment"
)

// A4 portrait, in mm. The header reserves the top right for the default
// 108 pt seal. The totals stay with the last entry, above the page number.
const (
	billLeft         = 10.
	billWidth        = 190.
	billTop          = 47.
	billHeaderHeight = 10.
	billBottom       = 285.
	billTotalHeight  = 12.
)

type billSizing struct {
	size, lineHeight, amountHeight, padding float64
}

type billField struct {
	x, width float64
	label    bool
	value    string
}
type billDetailRow []billField

func billOrderNumber(line app.SettlementLineSummary) string {
	if line.Detail != nil && strings.TrimSpace(line.Detail.OrderNo) != "" {
		return strings.TrimSpace(line.Detail.OrderNo)
	}
	return strings.TrimSpace(line.SourceNo)
}

func billDetailRows(p *gofpdf.Fpdf, line app.SettlementLineSummary, size float64) []billDetailRow {
	p.SetFont("bill", "", size)
	var rows []billDetailRow
	// SplitText can consume the Chinese character it uses for a line break.
	// Wrap at measured glyph widths with the exact font used below.
	add := func(pairs ...string) {
		start := len(rows)
		w := (billWidth - 4) / float64(len(pairs)/2)
		for i := 0; i < len(pairs); i += 2 {
			label, value := pairs[i], strings.TrimSpace(pairs[i+1])
			if value == "" {
				value = "未记录"
			}
			x := billLeft + 2 + float64(i/2)*w
			labelW := 0.
			if label != "" {
				labelW = max(p.GetStringWidth(label), p.GetStringWidth("收货地址")) + 2
			}
			// A small type adjustment in billText keeps a trailing glyph
			// together with its address. Longer text wraps without truncation.
			width := w - labelW
			if !strings.ContainsAny(value, "\r\n") && p.GetStringWidth(value)+2*p.GetCellMargin() <= width*1.025 {
				width *= 1.025
			}
			for j, part := range salesOrderWrapCellText(p, value, width) {
				if start+j == len(rows) {
					rows = append(rows, nil)
				}
				row := rows[start+j]
				if j == 0 && label != "" {
					row = append(row, billField{x, labelW, true, label})
				}
				rows[start+j] = append(row, billField{x + labelW, w - labelW, false, part})
			}
		}
	}
	d := line.Detail
	source := strings.TrimSpace(line.SourceNo)
	if source == billOrderNumber(line) {
		source = ""
	}
	if d != nil {
		for _, ship := range d.Shipments {
			kg := strings.TrimSpace(ship.SettlementWeightKG)
			if kg != "" {
				kg += " kg"
			}
			add("运单号", ship.TrackingNo, "发货时间", ship.ShippedAt, "寄件重量", kg)
			if source == ship.TrackingNo {
				source = ""
			}
		}
		if d.DeliveryMode == "customer_stock" && len(d.Shipments) == 0 {
			add("收货地址", d.ReceiverAddress, "发货时间", "—")
		} else {
			if len(d.Shipments) == 0 {
				add("发货时间", "")
			}
			add("收货地址", d.ReceiverAddress)
		}
	}
	if source != "" {
		add("来源单号", source)
	}
	if name := strings.TrimSpace(line.Description); name != "" && name != app.AccountFeeLabel(line.ChargeType) {
		add("费用名称", name)
	}
	if d != nil {
		for _, item := range app.BillingItemDetailText(*d) {
			if label, value, ok := strings.Cut(item, "："); ok {
				add(label, value)
			} else {
				add("", item)
			}
		}
		if d.InformationSource == "原单当前信息" || (d.ReceiverAddressSource == "订单当前收货地址" && d.DeliveryMode != "customer_stock") {
			add("信息来源", "原单当前信息")
		}
	}
	if line.AdjustmentCents > 0 {
		add("冲减金额", fmt.Sprintf("¥%.2f", float64(line.AdjustmentCents)/100))
	}
	return rows
}

// Prefer generous type and spacing for shorter bills. Only compact the
// entire statement if the measured content then fits one sheet.
func billLayout(p *gofpdf.Fpdf, lines []app.SettlementLineSummary) billSizing {
	normal := billSizing{11.5, 5.6, 9.5, 1.4}
	for _, s := range []billSizing{{13, 6.8, 11, 2}, normal, {11.5, 5.5, 8.8, 1}, {10.5, 5, 8.2, 1}} {
		y := billTop + billHeaderHeight + billTotalHeight
		for _, line := range lines {
			y += s.amountHeight + s.detailHeight(len(billDetailRows(p, line, s.size)))
			if y > billBottom {
				break
			}
		}
		if y <= billBottom {
			return s
		}
	}
	return normal
}

func (s billSizing) detailHeight(count int) float64 {
	if count == 0 {
		return 0
	}
	return float64(count)*s.lineHeight + 2*s.padding
}

// The embedded variable font defaults to a thin weight. A matching stroke
// improves legibility at the original size and in the phone preview.
func billText(p *gofpdf.Fpdf, x, y, w, h, size float64, value, align string, bold bool) {
	p.SetFont("bill", "", size)
	if tw := p.GetStringWidth(value); tw > w-2*p.GetCellMargin() {
		p.SetFont("bill", "", size*(w-2*p.GetCellMargin())/tw)
	}
	p.SetTextColor(55, 70, 85)
	p.SetDrawColor(55, 70, 85)
	p.SetLineWidth(.09)
	if bold {
		p.SetTextColor(24, 42, 60)
		p.SetDrawColor(24, 42, 60)
		p.SetLineWidth(.16)
	}
	p.SetTextRenderingMode(2)
	p.SetXY(x, y)
	p.CellFormat(w, h, value, "", 0, align, false, 0, "")
	p.SetTextRenderingMode(0)
}

func billAmountRow(p *gofpdf.Fpdf, y, h, size float64, values [8]string, header, total bool) {
	if header || total {
		p.SetFillColor(230, 237, 244)
		p.Rect(billLeft, y, billWidth, h, "F")
	}
	x := billLeft
	for i, w := range [...]float64{25, 23, 43, 18, 19, 21.5, 21.5, 19} {
		align := "R"
		if i < 3 {
			align = "L"
		}
		billText(p, x, y, w, h, size, values[i], align, header || total || i == 1 || i == 4 || i == 7)
		x += w
	}
}

func drawBillTable(p *gofpdf.Fpdf, bill app.BillingBill) {
	p.SetMargins(billLeft, 6, billLeft)
	p.SetAutoPageBreak(false, 0)
	p.SetFooterFunc(func() {
		billText(p, billLeft, 286, billWidth, 8, 10, fmt.Sprintf("第 %d 页", p.PageNo()), "C", false)
	})
	money := func(cents int64) string { return fmt.Sprintf("%.2f", float64(cents)/100) }
	page := func() float64 {
		p.AddPage()
		billText(p, billLeft, 7, 68, 13, 24, "客户对账单", "L", true)
		billText(p, billLeft+68, 7, 77, 13, 17, "当前未收  ¥"+money(bill.DueAmountCents), "L", true)
		billText(p, billLeft, 22, 68, 9, 15, bill.CustomerName, "L", true)
		billText(p, billLeft+68, 22, 77, 9, 12, "账单号  "+bill.SettlementNo, "L", false)
		billText(p, billLeft, 32, 68, 8, 12, "出账日期  "+bill.IssuedAt, "L", false)
		billText(p, billLeft+68, 32, 77, 8, 12, "费用期间  "+bill.PeriodFrom+" 至 "+bill.PeriodTo, "L", false)
		billAmountRow(p, billTop, billHeaderHeight, 10.5, [8]string{
			"订单日期", "费用类型", "关联单号", "当前应收", "原出账", "出账前已收", "出账后已收", "当前未收",
		}, true, false)
		return billTop + billHeaderHeight
	}
	top := page()
	s := billLayout(p, bill.Lines)
	y := top
	for i, line := range bill.Lines {
		rows := billDetailRows(p, line, s.size)
		reserve := 0.
		if i == len(bill.Lines)-1 {
			reserve = billTotalHeight
		}
		if y > top && y+s.amountHeight+s.detailHeight(len(rows))+reserve > billBottom {
			y = page()
		}
		no := billOrderNumber(line)
		billAmountRow(p, y, s.amountHeight, s.size+1, [8]string{
			line.OccurredAt, app.AccountFeeLabel(line.ChargeType), no, money(line.ReceivableCents),
			money(line.AmountCents), money(line.IssuedReceivedCents), money(line.ReceivedCents), money(line.DueCents),
		}, false, false)
		y += s.amountHeight
		// A single oversized entry may continue, but never duplicate a charge
		// or leave the total alone on a page.
		for len(rows) > 0 {
			n := min(len(rows), int((billBottom-y-2*s.padding)/s.lineHeight))
			if n == len(rows) && y+s.detailHeight(n)+reserve > billBottom {
				n--
			}
			y += s.padding
			for _, row := range rows[:n] {
				for _, f := range row {
					billText(p, f.x, y, f.width, s.lineHeight, s.size, f.value, "L", f.label)
				}
				y += s.lineHeight
			}
			y += s.padding
			rows = rows[n:]
			if len(rows) > 0 {
				y = page()
				billText(p, billLeft, y, billWidth, s.amountHeight, s.size, "续页  "+no, "L", true)
				y += s.amountHeight
			}
		}
		p.SetDrawColor(181, 196, 211)
		p.SetLineWidth(.24)
		p.Line(billLeft, y, billLeft+billWidth, y)
	}
	credit := ""
	if bill.AdjustmentCents > 0 {
		credit = "已冲减 " + money(bill.AdjustmentCents)
	}
	billAmountRow(p, y, billTotalHeight, 13, [8]string{
		"合计（元）", "", credit, money(bill.ReceivableCents), money(bill.TotalAmountCents),
		money(sumIssuedReceived(bill.Lines)), money(bill.ReceivedCents), money(bill.DueAmountCents),
	}, false, true)
}
