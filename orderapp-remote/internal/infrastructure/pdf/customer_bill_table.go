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
	billTop          = 44.
	billHeaderHeight = 9.
	billBottom       = 285.
	billTotalHeight  = 12.
	billLabelWidth   = 55.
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

// Each order gets a shared header and one or more individually priced fees.
// Keep the shared details and fee-specific shipments separate during layout.
type billBlock struct {
	fee  *app.SettlementLineSummary
	note string
	rows []billDetailRow
}

type billSection struct {
	title, date, subtotal string
	blocks                []billBlock
}

func (s billSizing) blockHeight(block billBlock) float64 {
	var height float64
	if block.fee != nil {
		height = s.amountHeight
		if block.note != "" {
			height += s.lineHeight
		}
	}
	if len(block.rows) > 0 {
		height += float64(len(block.rows))*s.lineHeight + s.padding
	}
	return height
}

func (s billSizing) sectionHeight(section billSection) float64 {
	h := s.amountHeight
	for _, block := range section.blocks {
		h += s.blockHeight(block)
	}
	return h
}

func (block *billBlock) add(p *gofpdf.Fpdf, pairs ...string) {
	// SplitText can consume the Chinese character it uses for a line break.
	// Wrap at measured glyph widths with the exact font used below.
	start := len(block.rows)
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
		// A small type adjustment keeps a trailing glyph with its address.
		width := w - labelW
		if !strings.ContainsAny(value, "\r\n") && p.GetStringWidth(value)+2*p.GetCellMargin() <= width*1.025 {
			width *= 1.025
		}
		for j, part := range salesOrderWrapCellText(p, value, width) {
			if start+j == len(block.rows) {
				block.rows = append(block.rows, nil)
			}
			row := block.rows[start+j]
			if j == 0 && label != "" {
				row = append(row, billField{x, labelW, true, label})
			}
			block.rows[start+j] = append(row, billField{x + labelW, w - labelW, false, part})
		}
	}
}

func billMoney(cents int64) string { return fmt.Sprintf("%.2f", float64(cents)/100) }

func (block *billBlock) shipment(p *gofpdf.Fpdf, ship app.AccountShipment) {
	kg := strings.TrimSpace(ship.SettlementWeightKG)
	if kg != "" {
		kg += " kg"
	}
	block.add(p, "运单号", ship.TrackingNo, "发货时间", ship.ShippedAt, "寄件重量", kg)
}

func makeBillSection(p *gofpdf.Fpdf, group app.BillingOrderGroup, size float64) billSection {
	p.SetFont("bill", "", size)
	section := billSection{title: group.OrderNo, date: group.OccurredAt}
	if group.OrderID != 0 || group.OrderNo != "" {
		if section.title == "" {
			section.title = "订单号未记录"
		}
		section.subtotal = "本单未收小计  ¥" + billMoney(group.Totals.DueCents)
	} else {
		section.title = "独立费用"
	}
	// A cargo list is an order-level reference, never another billable row.
	stock := group.Detail != nil && group.Detail.FulfillmentMode == "stock"
	if d := group.Detail; d != nil {
		var shared billBlock
		if stock {
			shared.add(p, "收货地址", d.ReceiverAddress)
		} else {
			shipped := false
			for _, line := range group.Lines {
				if line.Detail != nil && len(line.Detail.Shipments) != 0 {
					shipped = true
					break
				}
			}
			if !shipped && d.DeliveryMode == "customer_stock" {
				shared.add(p, "收货地址", d.ReceiverAddress, "发货时间", "—")
			} else {
				shared.add(p, "收货地址", d.ReceiverAddress)
				if !shipped {
					shared.add(p, "发货时间", "")
				}
			}
			for _, ship := range group.ReferenceShipments() {
				shared.shipment(p, ship)
			}
		}
		for _, item := range app.BillingItemDetailText(*d) {
			if label, value, ok := strings.Cut(item, "："); ok {
				shared.add(p, label, value)
			} else {
				shared.add(p, "", item)
			}
		}
		if !stock && (d.InformationSource == "原单当前信息" || (d.ReceiverAddressSource == "订单当前收货地址" && d.DeliveryMode != "customer_stock")) {
			shared.add(p, "信息来源", "原单当前信息")
		}
		section.blocks = append(section.blocks, shared)
	}
	for i := range group.Lines {
		line := &group.Lines[i]
		block := billBlock{fee: line}
		if d := line.Detail; !stock && d != nil && line.ChargeType == "shipping" {
			for _, ship := range d.Shipments {
				block.shipment(p, ship)
			}
		}
		if source := line.OtherSourceNumbers(group.OrderNo); !stock && source != "" {
			block.add(p, "来源单号", source)
		}
		if name := strings.TrimSpace(line.Description); name != "" && name != app.AccountFeeLabel(line.ChargeType) {
			if !strings.ContainsAny(name, "\r\n") && p.GetStringWidth(name) < billLabelWidth-6 {
				block.note = name
			} else {
				block.add(p, "费用名称", name)
			}
		}
		section.blocks = append(section.blocks, block)
	}
	return section
}

// Prefer generous type on short bills. Only compact the statement when the
// measured content fits one sheet. Longer bills keep a readable normal size.
func billLayout(p *gofpdf.Fpdf, groups []app.BillingOrderGroup, reserve float64) (billSizing, []billSection) {
	normal := billSizing{11.5, 5.6, 9.5, 1.4}
	var fallback []billSection
	for _, s := range []billSizing{{13, 6.8, 11, 2}, normal, {11, 5, 7.8, 1}, {10.5, 4.7, 6.8, .7}} {
		y := billTop + billHeaderHeight + reserve
		sections := make([]billSection, 0, len(groups))
		for _, group := range groups {
			section := makeBillSection(p, group, s.size)
			y += s.sectionHeight(section)
			sections = append(sections, section)
			if y > billBottom && s != normal {
				break
			}
		}
		if y <= billBottom {
			return s, sections
		}
		if s == normal {
			fallback = sections
		}
	}
	return normal, fallback
}

// The embedded variable font defaults to a thin weight. A matching stroke
// improves legibility at the original size and in the phone preview.
func billText(p *gofpdf.Fpdf, x, y, w, h, size float64, value, align string, style billTextStyle) {
	p.SetFont("bill", "", size)
	if tw := p.GetStringWidth(value); tw > w-2*p.GetCellMargin() {
		p.SetFont("bill", "", size*(w-2*p.GetCellMargin())/tw)
	}
	r, g, b := 67, 85, 93
	p.SetLineWidth(.09)
	if style != billRegular {
		r, g, b = 23, 44, 54
		p.SetLineWidth(.16)
	}
	if style == billGreen {
		r, g, b = 16, 107, 67
	}
	p.SetTextColor(r, g, b)
	p.SetDrawColor(r, g, b)
	p.SetTextRenderingMode(2)
	p.SetXY(x, y)
	p.CellFormat(w, h, value, "", 0, align, false, 0, "")
	p.SetTextRenderingMode(0)
}

type billTextStyle int

const (
	billRegular billTextStyle = iota
	billBold
	billGreen
)

func billRule(p *gofpdf.Fpdf, y float64, strong bool) {
	p.SetDrawColor(211, 225, 217)
	p.SetLineWidth(.22)
	if strong {
		p.SetDrawColor(16, 107, 67)
		p.SetLineWidth(.4)
	}
	p.Line(billLeft, y, billLeft+billWidth, y)
}

func billAmountRow(p *gofpdf.Fpdf, y, h, size float64, values [6]string, note string, header, total bool) {
	if header || total {
		p.SetFillColor(244, 247, 246)
		p.Rect(billLeft, y, billWidth, h, "F")
	}
	x := billLeft
	for i, w := range [...]float64{billLabelWidth, 26, 26, 28, 28, 27} {
		style := billRegular
		if header || total || i == 0 || i == 5 {
			style = billBold
		}
		if total && i == 5 {
			style = billGreen
		}
		if i == 0 {
			if note != "" {
				billText(p, x+2, y+.4, w-2, h*.55, size, values[i], "L", style)
				billText(p, x+2, y+h*.5, w-2, h*.42, size-1, note, "L", billRegular)
			} else {
				billText(p, x+2, y, w-2, h, size, values[i], "L", style)
			}
		} else {
			billText(p, x, y, w-1, h, size, values[i], "R", style)
		}
		x += w
	}
}

// Keep category figures distinct from payments and internal adjustments.
func billCategories(p *gofpdf.Fpdf, lines []app.SettlementLineSummary) []string {
	p.SetFont("bill", "", 10)
	var order []string
	totals := make(map[string]int64)
	counts := make(map[string]int)
	for _, line := range lines {
		if counts[line.ChargeType] == 0 {
			order = append(order, line.ChargeType)
		}
		totals[line.ChargeType] += line.AmountCents
		counts[line.ChargeType]++
	}
	if len(order) < 2 {
		return nil
	}
	for _, line := range lines {
		if line.AdjustmentCents != 0 && counts[line.ChargeType] == 1 {
			return nil
		}
	}
	var rows []string
	row := "原出账分类"
	for _, charge := range order {
		value := app.AccountFeeLabel(charge) + " ¥" + billMoney(totals[charge])
		if p.GetStringWidth(row+"　"+value) > billWidth-37 {
			rows = append(rows, row)
			row = value
		} else {
			row += "　" + value
		}
	}
	return append(rows, row)
}

func drawBillTable(p *gofpdf.Fpdf, bill app.BillingBill) {
	p.SetMargins(billLeft, 6, billLeft)
	p.SetAutoPageBreak(false, 0)
	p.AliasNbPages("")
	p.SetFooterFunc(func() {
		billText(p, billLeft+billWidth-34, 286, 34, 8, 10, fmt.Sprintf("第 %d / {nb} 页", p.PageNo()), "R", billRegular)
	})
	page := func() float64 {
		p.AddPage()
		billText(p, billLeft, 6, 80, 12, 23, "客户对账单", "L", billBold)
		billText(p, billLeft, 18, 80, 7, 11, "账单号  "+bill.SettlementNo, "L", billRegular)
		billText(p, billLeft+80, 6, 65, 7, 11, "当前未收（元）", "R", billRegular)
		billText(p, billLeft+80, 13, 65, 12, 22, "¥"+billMoney(bill.DueAmountCents), "R", billGreen)
		p.SetDrawColor(16, 107, 67)
		p.SetLineWidth(.5)
		p.Line(billLeft, 26, billLeft+145, 26)
		billText(p, billLeft, 27, 72, 8, 12, "客户  "+bill.CustomerName, "L", billBold)
		billText(p, billLeft+72, 27, 73, 8, 11, "出账日期  "+bill.IssuedAt, "R", billRegular)
		period := bill.PeriodFrom
		if period != bill.PeriodTo {
			period += " 至 " + bill.PeriodTo
		}
		billText(p, billLeft, 35, 145, 7, 11, "费用期间  "+period, "L", billRegular)
		billAmountRow(p, billTop, billHeaderHeight, 11, [6]string{"费用项目 / 订单日期", "当前应收", "原出账", "出账前已收", "出账后已收", "当前未收"}, "", true, false)
		return billTop + billHeaderHeight
	}
	top := page()
	categories := billCategories(p, bill.Lines)
	lastReserve := billTotalHeight + float64(max(0, len(categories)-1))*6
	s, sections := billLayout(p, app.BillingOrderGroups(bill.Lines), lastReserve)
	y := top
	for i, section := range sections {
		reserve := 0.
		if i == len(sections)-1 {
			reserve = lastReserve
		}
		// Keep ordinary orders intact. An oversized order continues on a new
		// page with its identity but never repeats its subtotal or charges.
		if y > top && y+s.sectionHeight(section)+reserve > billBottom {
			y = page()
		}
		heading := func(continued bool) {
			title := section.title
			if continued {
				y = page()
				title = "续页  " + title
			}
			p.SetFillColor(238, 248, 243)
			p.Rect(billLeft, y, billWidth, s.amountHeight, "F")
			billText(p, billLeft+2, y, 63, s.amountHeight, s.size+1, title, "L", billGreen)
			billText(p, billLeft+65, y, 51, s.amountHeight, s.size, section.date, "L", billRegular)
			if !continued {
				billText(p, billLeft+116, y, 72, s.amountHeight, s.size, section.subtotal, "R", billGreen)
			}
			y += s.amountHeight
		}
		heading(false)
		for j, block := range section.blocks {
			tail := 0.
			if j == len(section.blocks)-1 {
				tail = reserve
			}
			if line := block.fee; line != nil {
				// Start a fresh sheet only if the fee then fits. Very long
				// notes can start here and flow onto continuation pages.
				height := s.blockHeight(block) + tail
				if y+height > billBottom && (top+s.amountHeight+height <= billBottom || y+s.amountHeight+s.lineHeight > billBottom) {
					heading(true)
				}
				h := s.amountHeight
				if block.note != "" {
					h += s.lineHeight
				}
				billAmountRow(p, y, h, s.size+1, [6]string{app.AccountFeeLabel(line.ChargeType), billMoney(line.ReceivableCents), billMoney(line.AmountCents), billMoney(line.IssuedReceivedCents), billMoney(line.ReceivedCents), billMoney(line.DueCents)}, block.note, false, false)
				y += h
			}
			for k, row := range block.rows {
				next := s.lineHeight
				if k == len(block.rows)-1 {
					next += s.padding + tail
				}
				if y+next > billBottom {
					heading(true)
				}
				if block.fee == nil {
					p.SetFillColor(238, 248, 243)
					p.Rect(billLeft, y, billWidth, next, "F")
				}
				for _, f := range row {
					style := billRegular
					if f.label {
						style = billBold
					}
					billText(p, f.x, y, f.width, s.lineHeight, s.size, f.value, "L", style)
				}
				y += s.lineHeight
			}
			if len(block.rows) > 0 {
				y += s.padding
			}
			billRule(p, y, false)
		}
	}
	billAmountRow(p, y, billTotalHeight, 13, [6]string{"账单合计", billMoney(bill.ReceivableCents), billMoney(bill.TotalAmountCents), billMoney(sumIssuedReceived(bill.Lines)), billMoney(bill.ReceivedCents), billMoney(bill.DueAmountCents)}, "", false, true)
	billRule(p, y, true)
	y += billTotalHeight
	billRule(p, y, true)
	for _, text := range categories {
		billText(p, billLeft+1, y+1, billWidth-35, 7, 10, text, "L", billRegular)
		y += 6
	}
}
