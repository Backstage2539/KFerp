package customerfulfillment

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/customerfulfillment"
	salespg "orderapp/internal/infrastructure/postgres/sales"
)

const processingWorkCharge = "processing_work"

// Work orders are settled by processing billing. Their lines have display
// amounts only and never enter the fulfillment preview, writer or receivables.
func appendProcessingCharges(rows []app.BillingCharge, work []salespg.UnbilledProcessingItem) []app.BillingCharge {
	for _, item := range work {
		source := app.BillingSource{ChargeType: processingWorkCharge, SourceType: "processing_work_order", SourceID: item.WorkOrderID}
		base := app.BillingCharge{BillingSource: source, ID: billingSourceID(source.ChargeType, source.SourceType, source.SourceID), SourceNo: item.RequestNo, OccurredAt: item.Date, ConfirmationStatus: "pending_billing"}
		detail := app.BillingProcessingDetail{TemplateID: item.TemplateID, VersionID: item.VersionID, ProductQuantity: item.ProductQuantity, ProductUnit: item.ProductUnit, Updated: item.Updated, WorkOrderNo: item.WorkOrderNo, ProductName: item.ProductName, BatchNo: item.BatchNo, VersionNo: item.VersionNo}
		if item.NeedsReview {
			base.Processing = &detail
			base.Description = "请核对计价模板与工单实绩"
			base.ConfirmationStatus = "needs_review"
			rows = append(rows, base)
			continue
		}
		for i, line := range item.Lines {
			row := base
			row.ID = fmt.Sprintf("%s:%d:%d", base.ID, line.RuleID, i)
			row.Description = strings.TrimSpace(line.FeeName)
			if row.Description == "" {
				row.Description = line.FeeType
			}
			row.DisplayAmountCents = int64(math.Round(line.Amount * 100))
			d := detail
			d.RuleID, d.Position = line.RuleID, i+1
			d.Manual, d.CalculatedCents = line.Manual, int64(math.Round(line.CalculatedAmount*100))
			d.Basis = line.Basis
			d.OperationID, d.OperationName = line.OperationID, strings.TrimSpace(line.OperationName)
			d.BaseQuantity, d.BillingUnit, d.UnitPrice = line.BaseQuantity, line.BillingUnit, line.UnitPrice
			row.Processing = &d
			rows = append(rows, row)
		}
	}
	return rows
}

func processingOption(row app.BillingCharge) (string, string) {
	d := row.Processing
	if d == nil || row.ConfirmationStatus != "pending_billing" {
		return "", ""
	}
	label := row.Description
	if d.OperationName != "" && d.OperationName != label {
		label = d.OperationName + " · " + label
	}
	return fmt.Sprintf("%s:%d:%s", processingWorkCharge, d.OperationID, row.Description), label
}

// Group before paging. A fee filter narrows the subtotal, while inspection and
// settlement always use the complete work order, including sibling operations.
func groupProcessingCharges(rows []app.BillingCharge) []app.BillingCharge {
	out := make([]app.BillingCharge, 0, len(rows))
	indexes := make(map[string]int)
	for _, row := range rows {
		if row.ChargeType != processingWorkCharge || row.Processing == nil {
			out = append(out, row)
			continue
		}
		key := strings.TrimSpace(row.SourceNo)
		if key == "" {
			key = fmt.Sprintf("wo-%d", row.SourceID)
		}
		key += ":" + row.ConfirmationStatus
		index, exists := indexes[key]
		if !exists {
			index = len(out)
			indexes[key] = index
			parent := row
			parent.ID = "processing_group:" + key
			parent.Description = row.Processing.ProductName
			parent.DisplayAmountCents = 0
			out = append(out, parent)
		}
		g := &out[index]
		g.ProcessingItems = append(g.ProcessingItems, row)
		g.ProcessingTotalCents += row.DisplayAmountCents
	}
	for i := range out {
		items := out[i].ProcessingItems
		sort.SliceStable(items, func(a, b int) bool {
			if items[a].SourceID != items[b].SourceID {
				return items[a].SourceID < items[b].SourceID
			}
			return items[a].Processing.Position < items[b].Processing.Position
		})
	}
	return out
}

// Different rules may share an operation, and identical fee names may occur
// on different operations. A republished template need not split the same fee.
func filterBillingCharges(rows []app.BillingCharge, query app.BillingQuery) app.BillingPage {
	options := make([]app.BillingFeeOption, 0)
	seen := make(map[string]bool)
	add := func(value, label string) {
		if !seen[value] && value != "" {
			options = append(options, app.BillingFeeOption{Value: value, Label: label})
			seen[value] = true
		}
	}
	if query.GroupProcessing {
		rows = groupProcessingCharges(rows)
	}
	selected := make([]app.BillingCharge, 0, len(rows))
	var amount, fulfillment int64
	selectable := 0
	for _, row := range rows {
		add(row.ChargeType, "")
		match := query.FeeType == "" || query.FeeType == row.ChargeType
		if len(row.ProcessingItems) > 0 {
			whole := match
			row.DisplayAmountCents = 0
			for i := range row.ProcessingItems {
				item := &row.ProcessingItems[i]
				key, label := processingOption(*item)
				if key != "" {
					add(key, label)
				}
				item.OutsideFilter = !whole && key != query.FeeType
				if !item.OutsideFilter {
					match = true
					row.DisplayAmountCents += item.DisplayAmountCents
				}
			}
		} else if d := row.Processing; d != nil && row.ConfirmationStatus == "pending_billing" {
			key, label := processingOption(row)
			add(key, label)
			match = match || query.FeeType == key
		}
		if !match {
			continue
		}
		selected = append(selected, row)
		if row.Processing != nil || row.ChargeType == purchaseProcessingCharge && row.ConfirmationStatus == "pending_billing" {
			amount += row.DisplayAmountCents
		}
		if row.DueCents > 0 {
			fulfillment += row.DueCents
			selectable++
		}
	}
	var page app.BillingPage
	if query.GroupOrders {
		page = pageOrderCharges(selected, query.Page, query.Limit)
	} else {
		page = pageBillingCharges(selected, query.Page, query.Limit)
	}
	page.FeeOptions = options
	page.ProcessingCents = amount
	page.FulfillmentCents = fulfillment
	page.SelectableTotal = selectable
	return page
}

func (r *Repository) attachBillingServiceFees(ctx context.Context, tx pgx.Tx, customerID int64, rows []app.BillingCharge) error {
	var orders []int64
	for _, row := range rows {
		if row.ChargeType == "direct_ship_service" && row.Detail != nil && row.Detail.OrderID > 0 {
			orders = append(orders, row.Detail.OrderID)
		}
	}
	if len(orders) == 0 || !relationExists(ctx, tx, r.schema+".fulfillment_order_fee_snapshots") {
		return nil
	}
	result, err := tx.Query(ctx, fmt.Sprintf(`SELECT order_id,mode,quote_json FROM %s.fulfillment_order_fee_snapshots
 WHERE customer_id=$1 AND order_id=ANY($2)
 AND quote_json ?& ARRAY['settings_revision','package_qty','fixed_fee_cents','per_package_fee_cents','calculated_service_fee_cents','service_fee_cents']`, r.schema), customerID, orders)
	if err != nil {
		return err
	}
	defer result.Close()
	quotes := make(map[int64]*app.BillingServiceFee)
	for result.Next() {
		var orderID int64
		var mode string
		var raw []byte
		if err = result.Scan(&orderID, &mode, &raw); err != nil {
			return err
		}
		var quote app.BillingServiceFee
		if json.Unmarshal(raw, &quote) == nil && quote.PackageQty > 0 {
			quote.Mode = mode
			quotes[orderID] = &quote
		}
	}
	if err = result.Err(); err != nil {
		return err
	}
	for i, row := range rows {
		if row.ChargeType == "direct_ship_service" && row.Detail != nil {
			rows[i].ServiceFee = quotes[row.Detail.OrderID]
		}
	}
	return nil
}

// Keep the wire representation flat so preview and issue still use individual
// fee sources. Count orders before paging, after filtering. Processing parents
// and unrelated fees each consume one slot even if their source numbers match.
func pageOrderCharges(rows []app.BillingCharge, page, limit int) app.BillingPage {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 50
	}
	result := app.BillingPage{Rows: []app.BillingCharge{}, Page: page, Limit: limit}
	positions := make(map[int64]int)
	groups := make([][]int, 0)
	for i, l := range rows {
		processing := l.ChargeType == purchaseProcessingCharge || l.ChargeType == processingWorkCharge
		if !processing {
			result.FeeTotal++
		}
		if !processing && l.OrderID > 0 {
			if index, ok := positions[l.OrderID]; ok {
				groups[index] = append(groups[index], i)
				continue
			}
			positions[l.OrderID] = len(groups)
		}
		groups = append(groups, []int{i})
	}
	result.Total, result.OrderTotal = len(groups), len(positions)
	if page-1 > len(groups)/limit {
		return result
	}
	start := (page - 1) * limit
	for _, group := range groups[start:min(start+limit, len(groups))] {
		for _, i := range group {
			result.Rows = append(result.Rows, rows[i])
		}
	}
	return result
}
