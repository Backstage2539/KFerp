package excel

import (
	"bytes"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
	app "orderapp/internal/application/customerfulfillment"
)

func RenderCustomerBill(bill app.BillingBill) ([]byte, error) {
	bill = bill.CustomerDocument()
	f := excelize.NewFile()
	defer f.Close()
	// Preview rows carry the same advance payment in both receipt fields.
	// A receipt cannot be post-issue until a bill has actually been issued.
	if bill.Status == "preview" {
		bill.Lines = slices.Clone(bill.Lines)
		bill.ReceivedCents = 0
		bill.DueAmountCents = bill.TotalAmountCents
		bill.ReceivableCents = 0
		for i := range bill.Lines {
			line := &bill.Lines[i]
			bill.ReceivableCents += line.ReceivableCents
			line.ReceivedCents = 0
			line.DueCents = line.AmountCents
		}
	}
	if err := f.SetSheetName("Sheet1", billOrderSheet); err != nil {
		return nil, err
	}
	if _, err := f.NewSheet("费用明细"); err != nil {
		return nil, err
	}
	money := func(v int64) float64 { return float64(v) / 100 }
	issuedReceived := int64(0)
	chargeTotals := make(map[string]int64)
	for _, line := range bill.Lines {
		issuedReceived += line.IssuedReceivedCents
		chargeTotals[line.ChargeType] += line.AmountCents
	}
	chargeTypes := make([]string, 0, len(chargeTotals))
	for chargeType := range chargeTotals {
		chargeTypes = append(chargeTypes, chargeType)
	}
	sort.Strings(chargeTypes)
	head := [][]any{
		{"客户", bill.CustomerName, "账单号", bill.SettlementNo},
		{"状态", map[string]string{"preview": "出账预览", "confirmed": "已出账", "paid": "已收清", "settled": "已出账"}[bill.Status]},
		{"出账日期", bill.IssuedAt, "费用期间", bill.PeriodFrom + " 至 " + bill.PeriodTo},
		{"账单金额", money(bill.TotalAmountCents), "出账前已收", money(issuedReceived), "当前已收", money(bill.ReceivedCents), "当前未收", money(bill.DueAmountCents)},
	}
	for i, row := range head {
		if err := f.SetSheetRow("费用明细", fmt.Sprintf("A%d", i+1), &row); err != nil {
			return nil, err
		}
	}
	if err := f.SetSheetRow("费用明细", "A5", &[]any{"费用类型分类小计", "金额（元）"}); err != nil {
		return nil, err
	}
	for i, chargeType := range chargeTypes {
		row := []any{app.AccountFeeLabel(chargeType), money(chargeTotals[chargeType])}
		if err := f.SetSheetRow("费用明细", fmt.Sprintf("A%d", i+6), &row); err != nil {
			return nil, err
		}
	}
	headerRow := 6 + len(chargeTypes)
	if err := f.SetSheetRow("费用明细", fmt.Sprintf("A%d", headerRow), &[]any{"费用类型", "订单日期", "单号", "费用名称", "应收", "出账金额", "出账前已收", "当前已收", "当前未收", "订单及发货明细", "订单", "收货地址", "发货时间", "订单货物"}); err != nil {
		return nil, err
	}
	for i, line := range bill.Lines {
		var detail, order, address, shipped, cargo string
		if d := line.Detail; d != nil {
			detail = strings.Join(app.BillingDetailText(*d), "\n")
			order = d.OrderNo
			address, _ = billOrderAddress(d)
			shipped = billShippingTimes(d)
			cargo = app.BillingCargoText(*d)
		}
		row := []any{app.AccountFeeLabel(line.ChargeType), line.OccurredAt, line.SourceNo, line.Description, money(line.ReceivableCents), money(line.AmountCents), money(line.IssuedReceivedCents), money(line.ReceivedCents), money(line.DueCents), detail, order, address, shipped, cargo}
		if err := f.SetSheetRow("费用明细", fmt.Sprintf("A%d", i+headerRow+1), &row); err != nil {
			return nil, err
		}
	}
	if err := f.SetColWidth("费用明细", "J", "J", 70); err != nil {
		return nil, err
	}
	if err := f.SetColWidth("费用明细", "K", "M", 24); err != nil {
		return nil, err
	}
	if err := f.SetColWidth("费用明细", "N", "N", 48); err != nil {
		return nil, err
	}
	if err := f.SetColWidth("费用明细", "L", "L", 55); err != nil {
		return nil, err
	}
	style, err := f.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{WrapText: true, Vertical: "top"}})
	if err != nil {
		return nil, err
	}
	if last := headerRow + len(bill.Lines); last > headerRow {
		if err := f.SetCellStyle("费用明细", fmt.Sprintf("J%d", headerRow+1), fmt.Sprintf("N%d", last), style); err != nil {
			return nil, err
		}
		if err := f.AutoFilter("费用明细", fmt.Sprintf("A%d:N%d", headerRow, last), nil); err != nil {
			return nil, err
		}
	}
	if _, err := f.NewSheet("订单明细"); err != nil {
		return nil, err
	}
	if err := f.SetSheetRow("订单明细", "A1", &[]any{"订单号", "费用类型", "本次出账金额", "信息来源", "商品", "规格", "数量", "单位", "单价", "商品金额", "订单优惠", "发货时间", "运单号", "寄件重量（kg）", "收货地址", "地址来源", "其他费用", "费用说明"}); err != nil {
		return nil, err
	}
	rowNum := 2
	parseNumber := func(s string) any {
		if n, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
			return n
		}
		return ""
	}
	for _, line := range bill.Lines {
		if line.Detail == nil {
			continue
		}
		d := line.Detail
		rows := make([][]any, 0, len(d.Items)+len(d.Shipments)+len(d.Cargo))
		stock := d.FulfillmentMode == "stock"
		if stock {
			// Stock dispatch identifies the prepaid goods without quoting a sale
			// or exposing parcel metadata in the filterable order sheet.
			for _, item := range d.Cargo {
				rows = append(rows, []any{d.OrderNo, app.AccountFeeLabel(line.ChargeType), nil, "", item.Name, item.Spec})
			}
			if len(rows) == 0 {
				for _, item := range d.Items {
					rows = append(rows, []any{d.OrderNo, app.AccountFeeLabel(line.ChargeType), nil, "", item.Name, item.Spec})
				}
			}
		} else {
			for _, item := range d.Items {
				rows = append(rows, []any{d.OrderNo, app.AccountFeeLabel(line.ChargeType), nil, d.InformationSource, item.Name, item.Spec, parseNumber(item.Quantity), item.Unit, parseNumber(item.UnitPrice), parseNumber(item.LineTotal), nil, "", "", ""})
			}
			for _, shipment := range d.Shipments {
				rows = append(rows, []any{d.OrderNo, app.AccountFeeLabel(line.ChargeType), nil, d.InformationSource, "", "", "", "", "", "", nil, shipment.ShippedAt, shipment.TrackingNo, parseNumber(shipment.SettlementWeightKG)})
			}
			// List order cargo once per fee, independently of the parcel rows.
			for _, item := range d.Cargo {
				rows = append(rows, []any{d.OrderNo, app.AccountFeeLabel(line.ChargeType), nil, d.CargoSource, item.Name, item.Spec, parseNumber(item.Quantity), item.Unit})
			}
		}
		if len(rows) == 0 {
			source := d.InformationSource
			if stock {
				source = ""
			}
			rows = append(rows, []any{d.OrderNo, app.AccountFeeLabel(line.ChargeType), nil, source, "未记录"})
		}
		rows[0][2] = money(line.AmountCents)
		if len(rows[0]) > 10 && (line.ChargeType == "order_goods" || line.ChargeType == "product") {
			rows[0][10] = money(d.DiscountCents)
		}
		address, addressSource := billOrderAddress(d)
		if stock {
			addressSource = ""
		}
		for i, row := range rows {
			for len(row) < 14 {
				row = append(row, "")
			}
			if !stock && i == 0 && len(d.Shipments) == 0 {
				row[11] = billShippingTimes(d)
			}
			row = append(row, address, addressSource)
			if !stock && i == 0 && d.OtherFeeCents > 0 {
				row = append(row, money(d.OtherFeeCents), d.OtherFeeNote)
			}
			if err := f.SetSheetRow("订单明细", fmt.Sprintf("A%d", rowNum), &row); err != nil {
				return nil, err
			}
			rowNum++
		}
	}
	if rowNum > 2 {
		if err := f.SetCellStyle("订单明细", "O2", fmt.Sprintf("O%d", rowNum-1), style); err != nil {
			return nil, err
		}
		if err := f.AutoFilter("订单明细", fmt.Sprintf("A1:R%d", rowNum-1), nil); err != nil {
			return nil, err
		}
	}
	if err := f.SetColWidth("订单明细", "A", "N", 20); err != nil {
		return nil, err
	}
	if err := f.SetColWidth("订单明细", "O", "O", 55); err != nil {
		return nil, err
	}
	if err := f.SetColWidth("订单明细", "P", "P", 24); err != nil {
		return nil, err
	}
	if err := f.SetColWidth("费用明细", "A", "I", 20); err != nil {
		return nil, err
	}
	if err := writeBillOrders(f, bill, issuedReceived); err != nil {
		return nil, err
	}
	f.SetActiveSheet(0)
	var out bytes.Buffer
	if err := f.Write(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Keep the provenance separate from the customer-facing address label.
func billOrderAddress(d *app.BillingLineDetail) (address, source string) {
	if d.OrderID == 0 && d.OrderNo == "" {
		return "", ""
	}
	address = strings.TrimSpace(d.ReceiverAddress)
	if address == "" {
		address = "未记录"
	}
	source = strings.TrimSpace(d.ReceiverAddressSource)
	switch source {
	case "出账时订单收货地址":
		source = "出账快照"
	case "订单当前收货地址":
		source = "当前订单"
	}
	return address, source
}

// All times stay in shipment order on one fee row, without repeating amounts.
func billShippingTimes(d *app.BillingLineDetail) string {
	if d.FulfillmentMode == "stock" {
		return ""
	}
	if len(d.Shipments) == 0 {
		if d.DeliveryMode == "customer_stock" {
			return "—"
		}
		if d.OrderID == 0 && d.OrderNo == "" {
			return ""
		}
		return "未记录"
	}
	times := make([]string, len(d.Shipments))
	for i, shipment := range d.Shipments {
		times[i] = strings.TrimSpace(shipment.ShippedAt)
		if times[i] == "" {
			times[i] = "未记录"
		}
	}
	return strings.Join(times, "\n")
}
