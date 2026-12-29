package customerfulfillment

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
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
		detail := app.BillingProcessingDetail{WorkOrderNo: item.WorkOrderNo, ProductName: item.ProductName, BatchNo: item.BatchNo, VersionNo: item.VersionNo}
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
			d.Basis = line.Basis
			d.OperationID, d.OperationName = line.OperationID, strings.TrimSpace(line.OperationName)
			d.BaseQuantity, d.BillingUnit, d.UnitPrice = line.BaseQuantity, line.BillingUnit, line.UnitPrice
			row.Processing = &d
			rows = append(rows, row)
		}
	}
	return rows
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
	selected := make([]app.BillingCharge, 0, len(rows))
	var amount, fulfillment int64
	selectable := 0
	for _, row := range rows {
		add(row.ChargeType, "")
		match := query.FeeType == "" || query.FeeType == row.ChargeType
		if d := row.Processing; d != nil && row.ConfirmationStatus == "pending_billing" {
			key := fmt.Sprintf("%s:%d:%s", processingWorkCharge, d.OperationID, row.Description)
			label := row.Description
			if d.OperationName != "" && d.OperationName != label {
				label = d.OperationName + " · " + label
			}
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
	page := pageBillingCharges(selected, query.Page, query.Limit)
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
