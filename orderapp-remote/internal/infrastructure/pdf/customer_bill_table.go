package pdf

import (
	"fmt"
	"strings"

	"github.com/jung-kurt/gofpdf"
	app "orderapp/internal/application/customerfulfillment"
)

// Keep A4 landscape and its point coordinates for previously saved stamps.
// The first row aligns amounts across entries. The second is a full-width
// cell whose order, shipment and product fields may wrap independently.
const (
	billLeft         = 9.
	billWidth        = 279.
	billBottom       = 198.
	billAmountHeight = 13.
	billDetailHeight = 10.
	billDetailSize   = 22.
)

type billField struct {
	x, width float64
	label    bool
	value    string
}
type billDetailRow []billField

func billDetailRows(p *gofpdf.Fpdf, line app.SettlementLineSummary) []billDetailRow {
	p.SetFont("bill", "", billDetailSize)
	var rows []billDetailRow
	// Measure with the same font as the rendered cells. SplitText can consume
	// the Chinese character it uses for a line break.
	add := func(pairs ...string) {
		start := len(rows)
		w := (billWidth - 6) / float64(len(pairs)/2)
		for i := 0; i < len(pairs); i += 2 {
			label, value := pairs[i], strings.TrimSpace(pairs[i+1])
			if value == "" {
				value = "未记录"
			}
			x := billLeft + 3 + float64(i/2)*w
			labelW := 0.
			if label != "" {
				labelW = p.GetStringWidth(label) + 4
			}
			for j, part := range salesOrderWrapCellText(p, value, w-labelW) {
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
	if d == nil {
		d = &app.BillingLineDetail{}
	}
	source := strings.TrimSpace(line.SourceNo)
	orderNo := d.OrderNo
	if orderNo == "" && line.SourceType == "order" {
		orderNo = source
	}
	if source == orderNo {
		source = ""
	}
	if orderNo != "" || d.OrderID != 0 || len(d.Shipments) > 0 || line.Detail != nil {
		if len(d.Shipments) == 0 {
			shipped := ""
			if d.DeliveryMode == "customer_stock" {
				shipped = "—"
			}
			add("订单", orderNo, "发货时间", shipped)
		}
		for i, ship := range d.Shipments {
			if i == 0 {
				add("订单", orderNo, "发货时间", ship.ShippedAt)
			} else {
				add("发货时间", ship.ShippedAt)
			}
			kg := strings.TrimSpace(ship.SettlementWeightKG)
			if kg != "" {
				kg += " kg"
			}
			add("运单号", ship.TrackingNo, "寄件重量", kg)
			if source == ship.TrackingNo {
				source = ""
			}
		}
		add("收货地址", d.ReceiverAddress)
	}
	if source != "" {
		add("单号", source)
	}
	if name := strings.TrimSpace(line.Description); name != "" && name != app.AccountFeeLabel(line.ChargeType) {
		add("费用名称", name)
	}
	for _, item := range app.BillingItemDetailText(*d) {
		add("", item)
	}
	if d.InformationSource == "原单当前信息" || (d.ReceiverAddressSource == "订单当前收货地址" && d.DeliveryMode != "customer_stock") {
		add("信息来源", "原单当前信息")
	}
	if len(rows) == 0 {
		add("单号", "")
	}
	return rows
}

// The embedded variable font defaults to a thin weight. A small matching
// stroke keeps it legible when the entire page is scaled to a phone screen.
func billText(p *gofpdf.Fpdf, x, y, w, h, size float64, value, align string, accent bool) {
	p.SetFont("bill", "", size)
	if tw := p.GetStringWidth(value); tw > w-2*p.GetCellMargin() {
		p.SetFont("bill", "", size*(w-2*p.GetCellMargin())/tw)
	}
	p.SetTextColor(25, 44, 54)
	p.SetDrawColor(25, 44, 54)
	p.SetLineWidth(.16)
	if accent {
		p.SetTextColor(15, 93, 78)
		p.SetDrawColor(15, 93, 78)
		p.SetLineWidth(.22)
	}
	p.SetTextRenderingMode(2)
	p.SetXY(x, y)
	p.CellFormat(w, h, value, "", 0, align, false, 0, "")
	p.SetTextRenderingMode(0)
}

func billAmountRow(p *gofpdf.Fpdf, y float64, kind, date string, values [5]string, header, total bool) {
	p.SetFillColor(240, 247, 244)
	if header || total {
		p.SetFillColor(215, 235, 227)
	}
	p.Rect(billLeft, y, billWidth, billAmountHeight, "F")
	if total {
		billText(p, billLeft, y, 79, billAmountHeight, 22, "合计（元）", "C", true)
	} else {
		billText(p, billLeft+1, y, 36, billAmountHeight, 21, kind, "C", true)
		billText(p, billLeft+37, y, 42, billAmountHeight, 20, date, "C", false)
	}
	for i, value := range values {
		size := 24.
		if header {
			size = 19
		}
		x := billLeft + 79 + float64(i)*40
		p.SetDrawColor(183, 207, 200)
		p.SetLineWidth(.27)
		p.Line(x, y, x, y+billAmountHeight)
		billText(p, x+1, y, 38, billAmountHeight, size, value, "C", i == 1 || i == 4)
	}
}

func drawBillTable(p *gofpdf.Fpdf, bill app.BillingBill) {
	p.SetMargins(billLeft, 6, billLeft)
	p.SetAutoPageBreak(false, 0)
	p.SetFooterFunc(func() {
		billText(p, billLeft, 199, billWidth, 8, 14, fmt.Sprintf("第 %d 页", p.PageNo()), "C", false)
	})
	page := func() float64 {
		p.AddPage()
		billText(p, billLeft, 5, 77, 13, 29, "客户费用明细", "L", true)
		billText(p, billLeft+77, 5, billWidth-77, 13, 22, bill.CustomerName+"　"+bill.SettlementNo, "R", false)
		billText(p, billLeft, 18, 116, 10, 19, "出账日期  "+bill.IssuedAt, "L", false)
		billText(p, billLeft+116, 18, billWidth-116, 10, 19, "费用期间  "+bill.PeriodFrom+" 至 "+bill.PeriodTo, "R", false)
		billAmountRow(p, 31, "类型", "订单日期", [5]string{"应收", "出账金额", "出账前已收", "出账后已收", "当前未收"}, true, false)
		return 31 + billAmountHeight
	}
	money := func(cents int64) string { return fmt.Sprintf("%.2f", float64(cents)/100) }
	top := page()
	y := top
	for i, line := range bill.Lines {
		rows := billDetailRows(p, line)
		need := billAmountHeight + float64(len(rows))*billDetailHeight + 4
		last := i == len(bill.Lines)-1
		if last {
			need += billAmountHeight + 3
		}
		if y > top && y+need > billBottom {
			y = page()
		}
		billAmountRow(p, y, app.AccountFeeLabel(line.ChargeType), line.OccurredAt, [5]string{money(line.ReceivableCents), money(line.AmountCents), money(line.IssuedReceivedCents), money(line.ReceivedCents), money(line.DueCents)}, false, false)
		y += billAmountHeight
		// A normal entry stays together. Continue only an oversized detail, never
		// repeat the monetary row on a new page.
		for len(rows) > 0 {
			n := min(len(rows), int((billBottom-y-4)/billDetailHeight))
			// Keep the total with the end of an oversized final entry.
			if last && n == len(rows) && y+float64(n)*billDetailHeight+4+billAmountHeight+3 > billBottom {
				n -= 2
			}
			height := float64(n)*billDetailHeight + 4
			p.SetDrawColor(172, 198, 193)
			p.SetLineWidth(.35)
			p.Rect(billLeft, y, billWidth, height, "D")
			y += 2
			for _, row := range rows[:n] {
				for _, f := range row {
					billText(p, f.x, y, f.width, billDetailHeight, billDetailSize, f.value, "L", f.label)
				}
				y += billDetailHeight
			}
			y += 2
			rows = rows[n:]
			if len(rows) > 0 {
				y = page()
				billText(p, billLeft, y, billWidth, 10, 19, "续页  "+line.SourceNo, "L", true)
				y += 10
			}
		}
	}
	billAmountRow(p, y+3, "", "", [5]string{"", money(bill.TotalAmountCents), money(sumIssuedReceived(bill.Lines)), money(bill.ReceivedCents), money(bill.DueAmountCents)}, false, true)
}
