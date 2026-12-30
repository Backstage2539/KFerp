package excel

import (
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
	app "orderapp/internal/application/customerfulfillment"
)

const billOrderSheet = "按订单汇总"

// The outline covers only the rows under an order. A collapse keeps the
// order subtotal visible and cannot change any amounts or source rows.
func writeBillOrders(f *excelize.File, bill app.BillingBill, issuedReceived int64) error {
	const sheet = billOrderSheet
	no := false
	if err := f.SetSheetProps(sheet, &excelize.SheetPropsOptions{OutlineSummaryBelow: &no}); err != nil {
		return err
	}
	if err := f.SetSheetView(sheet, 0, &excelize.ViewOptions{ShowGridLines: &no}); err != nil {
		return err
	}
	if err := f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 2, TopLeftCell: "A3", ActivePane: "bottomLeft"}); err != nil {
		return err
	}
	if err := f.SetColWidth(sheet, "A", "A", 52); err != nil {
		return err
	}
	if err := f.SetColWidth(sheet, "B", "F", 16); err != nil {
		return err
	}

	const (
		title = iota
		header
		order
		info
		fee
		total
	)
	// Each pair contains the label style and right-aligned monetary style.
	var styles [6][2]int
	for i, palette := range []struct {
		bg, ink string
		size    float64
		bold    bool
	}{
		title:  {"116A45", "FFFFFF", 13, true},
		header: {"F4F7F6", "425950", 11, true},
		order:  {"E5F4EC", "106B43", 11, true},
		info:   {"F7FAF9", "52675D", 10, false},
		fee:    {"FFFFFF", "172C36", 11, false},
		total:  {"D1EADA", "075935", 12, true},
	} {
		for col := 0; col < 2; col++ {
			s := &excelize.Style{
				Font:      &excelize.Font{Color: palette.ink, Size: palette.size, Bold: palette.bold},
				Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{palette.bg}},
				Border:    []excelize.Border{{Type: "bottom", Color: "DCE6E2", Style: 1}},
				Alignment: &excelize.Alignment{Vertical: "center", Horizontal: "left", WrapText: true, Indent: 1},
			}
			if col == 1 {
				s.Alignment = &excelize.Alignment{Vertical: "center", Horizontal: "right", ShrinkToFit: true, Indent: 1}
				if i != header {
					s.NumFmt = 4
				}
			} else if i == fee {
				s.Alignment.Indent = 2
			}
			id, err := f.NewStyle(s)
			if err != nil {
				return err
			}
			styles[i][col] = id
		}
	}
	n := 0
	row := func(kind int, label string, values ...any) error {
		width := 42
		if len(values) == 0 {
			width = 104
		}
		// Merged cells cannot auto-fit, and Excel limits each row to
		// 409 points. Continue long product lists without repeating money.
		lines := billOrderTextLines(label, width)
		for len(lines) > 0 {
			n++
			count := min(len(lines), 18)
			a, b, end := fmt.Sprintf("A%d", n), fmt.Sprintf("B%d", n), fmt.Sprintf("F%d", n)
			cells := append([]any{strings.Join(lines[:count], "\n")}, values...)
			if err := f.SetSheetRow(sheet, a, &cells); err != nil {
				return err
			}
			if len(values) == 0 {
				if err := f.MergeCell(sheet, a, end); err != nil {
					return err
				}
			} else if err := f.SetCellStyle(sheet, b, end, styles[kind][1]); err != nil {
				return err
			}
			if err := f.SetCellStyle(sheet, a, a, styles[kind][0]); err != nil {
				return err
			}
			if kind == info || kind == fee {
				if err := f.SetRowOutlineLevel(sheet, n, 1); err != nil {
					return err
				}
			}
			if err := f.SetRowHeight(sheet, n, float64(18*count+9)); err != nil {
				return err
			}
			lines, values, kind = lines[count:], nil, info
		}
		return nil
	}
	amounts := func(kind int, label string, l app.SettlementLineSummary) error {
		return row(kind, label, float64(l.ReceivableCents)/100, float64(l.AmountCents)/100, float64(l.IssuedReceivedCents)/100, float64(l.ReceivedCents)/100, float64(l.DueCents)/100)
	}
	if err := row(title, strings.TrimSpace(bill.CustomerName+"　客户对账单　"+bill.SettlementNo)); err != nil {
		return err
	}
	issued := "原出账"
	if bill.Status == "preview" {
		issued = "本次出账"
	}
	if err := row(header, "订单 / 费用项目", "当前应收", issued, "出账前已收", "出账后已收", "当前未收"); err != nil {
		return err
	}
	for _, g := range app.BillingOrderGroups(bill.Lines) {
		if g.OrderID == 0 && g.OrderNo == "" {
			l := g.Lines[0]
			if err := amounts(order, strings.TrimSpace(billFeeLabel(l, "")+"　"+l.OccurredAt), l); err != nil {
				return err
			}
			continue
		}
		number := g.OrderNo
		if number == "" {
			number = fmt.Sprintf("订单 #%d", g.OrderID)
		}
		if err := amounts(order, number+"　"+g.OccurredAt+"　小计", g.Totals); err != nil {
			return err
		}
		if d := g.Detail; d != nil {
			address, source := billOrderAddress(d)
			details := []string{"收货地址：" + address}
			if d.FulfillmentMode != "stock" {
				if source == "当前订单" && d.DeliveryMode != "customer_stock" {
					details[0] += "（原单当前信息）"
				}
				if d.InformationSource == "原单当前信息" && len(d.Items) > 0 {
					details = append(details, "商品来源：原单当前信息")
				}
				for _, ship := range g.ReferenceShipments() {
					details = append(details, "发货信息："+billParcelText(ship))
				}
			}
			details = append(details, app.BillingItemDetailText(*d)...)
			if err := row(info, strings.Join(details, "\n")); err != nil {
				return err
			}
		}
		for _, l := range g.Lines {
			if err := amounts(fee, billFeeLabel(l, g.OrderNo), l); err != nil {
				return err
			}
		}
	}
	return amounts(total, "账单合计", app.SettlementLineSummary{
		ReceivableCents: bill.ReceivableCents, AmountCents: bill.TotalAmountCents, IssuedReceivedCents: issuedReceived,
		ReceivedCents: bill.ReceivedCents, DueCents: bill.DueAmountCents,
	})
}

func billParcelText(s app.AccountShipment) string {
	weight := strings.TrimSpace(s.SettlementWeightKG)
	if weight != "" {
		weight += " kg"
	}
	return strings.TrimSpace(s.TrackingNo + "　" + s.ShippedAt + "　" + weight)
}

func billFeeLabel(l app.SettlementLineSummary, orderNo string) string {
	name := app.AccountFeeLabel(l.ChargeType)
	if note := strings.TrimSpace(l.Description); note != "" && note != name && note != orderNo {
		name += "　" + note
	}
	if l.Detail != nil && l.Detail.FulfillmentMode == "stock" {
		return name
	}
	if d := l.Detail; d != nil && l.ChargeType == "shipping" {
		for _, ship := range d.Shipments {
			name += "\n" + billParcelText(ship)
		}
	}
	if source := l.OtherSourceNumbers(orderNo); source != "" {
		name += "　" + source
	}
	return name
}

// Estimate Excel column units, preserving explicit breaks and whole runes.
func billOrderTextLines(text string, width int) []string {
	var lines []string
	for _, part := range strings.Split(text, "\n") {
		start, used := 0, 0
		for i, r := range part {
			units := 1
			if r > 127 {
				units = 2
			}
			if used+units > width {
				lines = append(lines, part[start:i])
				start, used = i, 0
			}
			used += units
		}
		lines = append(lines, part[start:])
	}
	return lines
}
