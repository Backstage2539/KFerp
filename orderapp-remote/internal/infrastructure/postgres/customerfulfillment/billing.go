package customerfulfillment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	resolutionpg "orderapp/internal/infrastructure/postgres/orderresolution"
	salespg "orderapp/internal/infrastructure/postgres/sales"
	"slices"
	"sort"
	"strings"

	app "orderapp/internal/application/customerfulfillment"
	postgresinfra "orderapp/internal/infrastructure/postgres"
	messagepg "orderapp/internal/infrastructure/postgres/messagecenter"

	"github.com/jackc/pgx/v5"
)

type billingRows interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

type billingReader interface {
	billingRows
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (r *Repository) ListUnbilledCharges(ctx context.Context, query app.BillingQuery) (app.BillingPage, error) {
	includeProcessing := query.IncludePurchaseProcessing
	if includeProcessing && !query.ProcessingOnly {
		capabilities, err := r.listCustomerCapabilityCodes(ctx, query.CustomerID)
		if err != nil {
			return app.BillingPage{}, err
		}
		includeProcessing = slices.Contains(capabilities, "settlement")
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return app.BillingPage{}, err
	}
	defer tx.Rollback(ctx)
	// Options describe the entire date range, including other types and pages.
	allTypes := query
	allTypes.FeeType = ""
	var rows []app.BillingCharge
	if !query.ProcessingOnly {
		rows, err = r.loadUnbilledCharges(ctx, tx, allTypes)
		if err != nil {
			return app.BillingPage{}, err
		}
	}
	sales := salespg.NewRepository(r.pool, r.schema)
	var work []salespg.UnbilledProcessingItem
	if includeProcessing && relationExists(ctx, tx, r.schema+".processing_job_requests") &&
		relationExists(ctx, tx, r.schema+".customer_processing_production_demands") &&
		relationExists(ctx, tx, r.schema+".processing_billing_work_orders") && relationExists(ctx, tx, r.schema+".work_orders") {
		work, err = sales.UnbilledProcessingDetails(ctx, tx, query.CustomerID, query.DateFrom, query.DateTo)
		if err != nil {
			return app.BillingPage{}, err
		}
		rows = appendProcessingCharges(rows, work)
	}
	if includeProcessing && relationExists(ctx, tx, r.schema+".order_purchase_processing") {
		processing, pending, err := r.unbilledDripRows(ctx, tx, query)
		if err != nil {
			return app.BillingPage{}, err
		}
		// Only completed work contributes to the filtered subtotal, even
		// when its sales order falls beyond the visible page.
		if query.GroupProcessing || query.FeeType == "" || query.FeeType == purchaseProcessingCharge {
			for i := range processing {
				row := &processing[i]
				work, ok := pending[row.SourceID]
				if !ok {
					continue
				}
				if query.GroupProcessing {
					items, err := sales.UnbilledPurchaseProcessingWork(ctx, tx, query.CustomerID, work.version, work.ids)
					if err != nil {
						return app.BillingPage{}, err
					}
					row.ProcessingItems = appendProcessingCharges(nil, items)
					for j, entry := range row.ProcessingItems {
						row.ProcessingTotalCents += entry.DisplayAmountCents
						row.ProcessingItems[j].SourceNo = row.SourceNo
					}
					row.DisplayAmountCents = row.ProcessingTotalCents
					continue
				}
				amount, err := sales.UnbilledPurchaseProcessingAmount(ctx, tx, query.CustomerID, work.version, work.ids)
				if err != nil {
					return app.BillingPage{}, err
				}
				row.DisplayAmountCents = int64(math.Round(amount * 100))
			}
		}
		rows = append(rows, processing...)
	}
	sortBillingCharges(rows)
	if includeProcessing && query.IncludeStockSources {
		if err := r.attachStockProcessingSources(ctx, tx, query.CustomerID, rows, query.FeeType); err != nil {
			return app.BillingPage{}, err
		}
	}
	page := filterBillingCharges(rows, query)
	if query.GroupProcessing && len(work) > 0 {
		if err := r.attachProcessingOutputs(ctx, tx, query.CustomerID, page.Rows, work); err != nil {
			return app.BillingPage{}, err
		}
	}
	for i := range page.Rows {
		row := &page.Rows[i]
		if row.Processing != nil || row.SourceType == "purchase_processing_item" || row.ChargeType == stockDispatchReference {
			continue
		}
		line := app.SettlementLineSummary{ChargeType: row.ChargeType, SourceType: row.SourceType, SourceID: row.SourceID, AmountCents: row.DueCents}
		detail, detailErr := r.billingLineDetail(ctx, tx, query.CustomerID, line, "原单当前信息")
		if detailErr != nil {
			return app.BillingPage{}, detailErr
		}
		if detail != nil && detail.OrderID > 0 {
			row.Detail = detail
		}
	}
	if err := r.attachBillingServiceFees(ctx, tx, query.CustomerID, page.Rows); err != nil {
		return app.BillingPage{}, err
	}
	return page, nil
}

// billingFeeSourcesSQL supplies both the unbilled picker and period-based
// settlement drafts. A fee's posting timestamp stays on the original ledger.
// The order must belong to the same customer, including for actual freight
// where source_id identifies an entry, not the shipment or the order.
func (r *Repository) billingFeeSourcesSQL(ctx context.Context, q queryRower) string {
	freightJoin, freightOrder := "", ""
	sourceNo := "COALESCE(o.order_no,'')"
	if relationExists(ctx, q, r.schema+".freight_actual_entries") && relationExists(ctx, q, r.schema+".freight_actual_shipments") {
		freightJoin = fmt.Sprintf(`LEFT JOIN %[1]s.freight_actual_entries fe ON f.source_type='freight_actual' AND fe.id=f.source_id
		LEFT JOIN %[1]s.freight_actual_shipments fs ON fs.id=fe.shipment_id AND fs.customer_id=f.customer_id`, r.schema)
		freightOrder = "WHEN f.source_type='freight_actual' THEN fs.order_id"
		sourceNo = "CASE WHEN f.fee_type='shipping' AND f.source_type='freight_actual' THEN " + freightSourceTrackingSQL(r.schema) + " ELSE COALESCE(o.order_no,'') END"
	}
	return fmt.Sprintf(`
		SELECT f.id,f.customer_id,f.source_type,f.source_id,f.fee_type,f.note,f.status,f.settlement_batch_id,
		       (round(f.amount*100)::bigint-COALESCE((to_jsonb(f)->>'resolution_credit_cents')::bigint,0)) AS net_cents,
		       COALESCE(o.order_date, (f.occurred_at AT TIME ZONE 'Asia/Shanghai')::date) AS billing_date,
		       %[2]s AS billing_source_no,o.id AS billing_order_id
		FROM %[1]s.customer_fee_items f
		%[3]s
		LEFT JOIN %[1]s.orders o ON o.customer_id=f.customer_id AND o.id=CASE
			WHEN f.source_type IN ('order','direct_ship_order') THEN f.source_id
			%[4]s END
		WHERE f.customer_id=$1 AND COALESCE((to_jsonb(f)->>'processing_billing_run_id')::bigint,0)=0`, r.schema, sourceNo, freightJoin, freightOrder)
}

func (r *Repository) loadUnbilledCharges(ctx context.Context, q billingReader, query app.BillingQuery) ([]app.BillingCharge, error) {
	from, to := query.DateFrom, query.DateTo
	if from == "" {
		from = "1900-01-01"
	}
	if to == "" {
		to = "2999-12-31"
	}
	orderLines, err := customerSettlementOrderChargesTx(ctx, q, r.schema, query.CustomerID, from, to, false, 0)
	if err != nil {
		return nil, err
	}
	billedOrders, err := r.issuedOrderGoodsSources(ctx, q, query.CustomerID)
	if err != nil {
		return nil, err
	}
	out := make([]app.BillingCharge, 0, len(orderLines))
	for _, line := range orderLines {
		if line.ChargeType != "order_goods" || line.DueCents <= 0 || billedOrders[line.SourceID] || query.FeeType != "" && query.FeeType != line.ChargeType {
			continue
		}
		out = append(out, app.BillingCharge{OrderID: line.SourceID, ID: billingSourceID(line.ChargeType, line.SourceType, line.SourceID), BillingSource: app.BillingSource{ChargeType: line.ChargeType, SourceType: line.SourceType, SourceID: line.SourceID}, SourceNo: line.SourceNo, Description: line.Description, OccurredAt: line.OccurredAt, ReceivableCents: line.ReceivableCents, ReceivedCents: line.ReceivedCents, DueCents: line.DueCents, ConfirmationStatus: line.ConfirmationStatus, SettlementStatus: "unsettled"})
	}
	fees, err := q.Query(ctx, fmt.Sprintf(`
		WITH fees AS (%s)
		SELECT f.id,coalesce(f.source_type,''),coalesce(f.source_id,0),f.fee_type,coalesce(f.note,''),
		       f.net_cents,to_char(f.billing_date,'YYYY-MM-DD'),
		       COALESCE(f.billing_order_id,0),f.billing_source_no,CASE WHEN f.fee_type='shipping' AND f.source_type<>'freight_actual' THEN 'pending_billing' ELSE 'confirmed' END,
		       CASE WHEN b.status='draft' THEN 'draft' ELSE 'unsettled' END
		FROM fees f
		LEFT JOIN %s.customer_settlement_batches b ON b.id=f.settlement_batch_id AND b.customer_id=f.customer_id
		WHERE f.fee_type<>'order_goods'
		  AND (f.status='unsettled' OR (f.status='settled' AND b.status='draft' AND COALESCE(b.processing_billing_run_id,0)=0))
		  AND (f.fee_type<>'direct_ship_service' OR (%[3]s AND NOT EXISTS(
			  SELECT 1 FROM %[2]s.customer_settlement_lines l
			  JOIN %[2]s.customer_settlement_batches issued ON issued.id=l.settlement_batch_id AND issued.customer_id=l.customer_id
			  WHERE l.customer_id=f.customer_id AND l.source_type='customer_fee_item' AND l.source_id=f.id
			    AND l.charge_type=f.fee_type AND l.reversed_at IS NULL AND issued.status IN('confirmed','paid','settled')
		  )))
		  AND f.billing_date BETWEEN $2::date AND $3::date
		  AND ($4='' OR f.fee_type=$4)
		  AND NOT (f.fee_type='shipping' AND f.source_type<>'freight_actual')
		ORDER BY f.billing_date DESC,f.id DESC
	`, r.billingFeeSourcesSQL(ctx, q), r.schema, pendingServiceFee), query.CustomerID, from, to, query.FeeType)
	if err != nil {
		return nil, err
	}
	for fees.Next() {
		var row app.BillingCharge
		var feeID int64
		if err := fees.Scan(&feeID, &row.SourceType, &row.SourceID, &row.ChargeType, &row.Description, &row.DueCents, &row.OccurredAt, &row.OrderID, &row.SourceNo, &row.ConfirmationStatus, &row.SettlementStatus); err != nil {
			fees.Close()
			return nil, err
		}
		if row.DueCents <= 0 {
			continue
		}
		row.ID = billingSourceID(row.ChargeType, "customer_fee_item", feeID)
		row.SourceType, row.SourceID = "customer_fee_item", feeID
		if row.ChargeType == "shipping" {
			row.Description = "运费"
		}
		row.ReceivableCents, row.DueCents = row.DueCents, row.DueCents
		out = append(out, row)
	}
	err = fees.Err()
	fees.Close()
	if err != nil {
		return nil, err
	}
	return out, nil
}

func sortBillingCharges(out []app.BillingCharge) {
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].OccurredAt == out[j].OccurredAt {
			return out[i].ID > out[j].ID
		}
		return out[i].OccurredAt > out[j].OccurredAt
	})
}

func (r *Repository) issuedOrderGoodsSQL() string {
	return fmt.Sprintf(`
		SELECT DISTINCT l.source_id
		FROM %s.customer_settlement_lines l
		JOIN %s.customer_settlement_batches b ON b.id=l.settlement_batch_id AND b.customer_id=l.customer_id
		WHERE l.customer_id=$1 AND l.charge_type='order_goods' AND l.source_type='order'
		  AND l.reversed_at IS NULL AND b.status IN('confirmed','paid','settled')
		  AND COALESCE(b.processing_billing_run_id,0)=0
	`, r.schema, r.schema)
}

func (r *Repository) issuedOrderGoodsSources(ctx context.Context, q billingRows, customerID int64) (map[int64]bool, error) {
	rows, err := q.Query(ctx, r.issuedOrderGoodsSQL(), customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64]bool)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func billingSourceID(chargeType, sourceType string, sourceID int64) string {
	return fmt.Sprintf("%s:%s:%d", chargeType, sourceType, sourceID)
}

func pageBillingCharges(rows []app.BillingCharge, page, limit int) app.BillingPage {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 50
	}
	start := (page - 1) * limit
	end := start + limit
	if start > len(rows) {
		start = len(rows)
	}
	if end > len(rows) {
		end = len(rows)
	}
	return app.BillingPage{Rows: rows[start:end], Total: len(rows), Page: page, Limit: limit}
}

func (r *Repository) BillingSummary(ctx context.Context, customerID int64) (app.BillingTotals, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return app.BillingTotals{}, err
	}
	defer tx.Rollback(ctx)
	charges, err := r.loadUnbilledCharges(ctx, tx, app.BillingQuery{CustomerID: customerID, Page: 1, Limit: 200})
	if err != nil {
		return app.BillingTotals{}, err
	}
	totals := app.BillingTotals{}
	for _, row := range charges {
		totals.UnbilledCents += row.DueCents
	}
	var ids []int64
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT id FROM %s.customer_settlement_batches WHERE customer_id=$1 AND status IN('confirmed','paid','settled') AND COALESCE(processing_billing_run_id,0)=0`, r.schema), customerID)
	if err != nil {
		return totals, err
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return totals, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return totals, err
	}
	for _, id := range ids {
		bill, err := r.getIssuedBill(ctx, tx, customerID, id, nil)
		if err != nil {
			return totals, err
		}
		totals.IssuedCents += bill.DueAmountCents
	}
	totals.TotalUnpaidCents = totals.UnbilledCents + totals.IssuedCents
	return totals, nil
}

func (r *Repository) ListIssuedBills(ctx context.Context, query app.BillingQuery) (app.BillingBillsPage, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return app.BillingBillsPage{}, err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT id FROM %s.customer_settlement_batches WHERE customer_id=$1 AND (($4 AND status='merged') OR (NOT $4 AND status IN('confirmed','paid','settled'))) AND COALESCE(processing_billing_run_id,0)=0 AND ($2='' OR (COALESCE(confirmed_at,created_at) AT TIME ZONE 'Asia/Shanghai')::date >= NULLIF($2,'')::date) AND ($3='' OR (COALESCE(confirmed_at,created_at) AT TIME ZONE 'Asia/Shanghai')::date <= NULLIF($3,'')::date) ORDER BY COALESCE(confirmed_at,created_at) DESC,id DESC`, r.schema), query.CustomerID, query.DateFrom, query.DateTo, query.Status == "merged")
	if err != nil {
		return app.BillingBillsPage{}, err
	}
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return app.BillingBillsPage{}, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return app.BillingBillsPage{}, err
	}
	out := make([]app.BillingBill, 0, len(ids))
	for _, id := range ids {
		bill, err := r.getIssuedBill(ctx, tx, query.CustomerID, id, nil)
		if err != nil {
			return app.BillingBillsPage{}, err
		}
		if query.Status == "unpaid" && bill.DueAmountCents == 0 || query.Status == "paid" && bill.DueAmountCents > 0 {
			continue
		}
		out = append(out, bill)
	}
	app.SortIssuedBills(out, query.OrderDateSort)
	page, limit := query.Page, query.Limit
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 50
	}
	start := (page - 1) * limit
	end := start + limit
	if start > len(out) {
		start = len(out)
	}
	if end > len(out) {
		end = len(out)
	}
	summary := app.SummarizeIssuedBills(out)
	if query.Status == "merged" {
		summary = app.IssuedBillSummary{Count: len(out)}
	}
	return app.BillingBillsPage{Rows: out[start:end], Total: len(out), Page: page, Limit: limit, Summary: summary}, nil
}

func (r *Repository) GetIssuedBill(ctx context.Context, customerID, batchID int64) (app.BillingBill, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return app.BillingBill{}, err
	}
	defer tx.Rollback(ctx)
	return r.getIssuedBill(ctx, tx, customerID, batchID, nil)
}

func (r *Repository) getIssuedBill(ctx context.Context, query billingReader, customerID, batchID int64, receipts map[int64]int64) (app.BillingBill, error) {
	var out app.BillingBill
	var total int64
	var mergeInfo, archived []byte
	err := query.QueryRow(ctx, fmt.Sprintf(`SELECT b.settlement_no,COALESCE(to_char(b.period_from,'YYYY-MM-DD'),''),COALESCE(to_char(b.period_to,'YYYY-MM-DD'),''),b.status,round(b.total_amount*100)::bigint,COALESCE(to_char(COALESCE(b.confirmed_at,b.created_at) AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI'),''),COALESCE(c.name,''),b.merge_info,b.merged_snapshot FROM %s.customer_settlement_batches b LEFT JOIN %s.customers c ON c.id=b.customer_id WHERE b.id=$1 AND b.customer_id=$2 AND b.status IN('confirmed','paid','settled','merged') AND COALESCE(b.processing_billing_run_id,0)=0`, r.schema, r.schema), batchID, customerID).Scan(&out.SettlementNo, &out.PeriodFrom, &out.PeriodTo, &out.Status, &total, &out.IssuedAt, &out.CustomerName, &mergeInfo, &archived)
	if err != nil {
		return out, err
	}
	if out.Status == "merged" {
		var snapshot app.BillingBill
		if json.Unmarshal(archived, &snapshot) != nil || snapshot.CustomerID != customerID || snapshot.BatchID != batchID || snapshot.Status != "merged" || snapshot.MergedIntoID <= 0 {
			return out, fmt.Errorf("原账单合并记录不完整，请核对")
		}
		return snapshot, nil
	}
	lines, err := listSettlementLines(ctx, query, r.schema, customerID, batchID)
	if err != nil {
		return out, err
	}
	if err = r.hydrateBillingLineDetails(ctx, query, customerID, lines); err != nil {
		return out, err
	}
	if len(mergeInfo) > 0 {
		var info billMergeInfo
		if err = json.Unmarshal(mergeInfo, &info); err != nil {
			return out, err
		}
		out.MergedBills = info.Sources
		for i := range lines {
			lines[i].SourceSettlementNo = info.LineOrigins[lines[i].ID]
		}
	}
	for i := range lines {
		line := &lines[i]
		if line.ChargeType != "shipping" {
			continue
		}
		line.Description = "运费"
		// Keep the issued snapshot as the source for every parcel of this charge.
		var trackingNos []string
		if line.Detail != nil {
			for _, parcel := range line.Detail.Shipments {
				if parcel.TrackingNo != "" {
					trackingNos = append(trackingNos, parcel.TrackingNo)
				}
			}
		}
		if len(trackingNos) > 0 {
			line.SourceNo = strings.Join(trackingNos, "\n")
		} else if line.SourceType == "customer_fee_item" && relationExists(ctx, query, r.schema+".freight_actual_entries") && relationExists(ctx, query, r.schema+".freight_actual_shipments") {
			var tracking string
			err := query.QueryRow(ctx, fmt.Sprintf(`SELECT %[2]s FROM %[1]s.customer_fee_items f JOIN %[1]s.freight_actual_entries fe ON f.source_type='freight_actual' AND fe.id=f.source_id JOIN %[1]s.freight_actual_shipments fs ON fs.id=fe.shipment_id AND fs.customer_id=f.customer_id WHERE f.id=$1 AND f.customer_id=$2`, r.schema, freightSourceTrackingSQL(r.schema)), line.SourceID, customerID).Scan(&tracking)
			if err != nil && err != pgx.ErrNoRows {
				return out, err
			}
			line.SourceNo = tracking
		}
	}
	sort.SliceStable(lines, func(i, j int) bool {
		left, right := int64(0), int64(0)
		if lines[i].Detail != nil {
			left = lines[i].Detail.OrderID
		}
		if lines[j].Detail != nil {
			right = lines[j].Detail.OrderID
		}
		if left == right {
			return false
		}
		if left == 0 {
			return false
		}
		if right == 0 {
			return true
		}
		return left < right
	})
	out.CustomerID = customerID
	out.BatchID = batchID
	out.TotalAmountCents = total
	out.Lines = lines
	out.FeeItems = len(lines)
	if relationExists(ctx, query, r.schema+".customer_settlement_payments") {
		if err := query.QueryRow(ctx, fmt.Sprintf(`SELECT COUNT(*) FILTER (WHERE reversed_at IS NULL)>0,COUNT(*)*2-COUNT(*) FILTER (WHERE reversed_at IS NULL) FROM %s.customer_settlement_payments WHERE customer_id=$1 AND settlement_batch_id=$2`, r.schema), customerID, batchID).Scan(&out.PaymentReversible, &out.PaymentRevision); err != nil {
			return out, err
		}
	}
	hasActivePayments := out.PaymentReversible
	hasReceipts := relationExists(ctx, query, r.schema+".cash_receipts")
	if out.PaymentReversible {
		var used bool
		if err := query.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.customer_fee_items f WHERE f.settlement_batch_id=$1 AND f.customer_id=$2 AND COALESCE((to_jsonb(f)->>'resolution_cash_tracked')::boolean,false) AND COALESCE((to_jsonb(f)->>'resolution_cash_received_cents')::bigint,0)>0 AND COALESCE((to_jsonb(f)->>'resolution_credit_cents')::bigint,0)>0)`, r.schema), batchID, customerID).Scan(&used); err != nil {
			return out, err
		}
		if used {
			out.PaymentReversible = false
			out.PaymentReversalReason = "关联费用已有冲减或资金处置，须通过财务更正保留原收款"
		}
	}
	adjustments := map[int64]int64{}
	if relationExists(ctx, query, r.schema+".order_resolution_billing_adjustments") {
		rows, e := query.Query(ctx, fmt.Sprintf(`SELECT a.line_id,sum(a.credit_cents)::bigint FROM %[1]s.order_resolution_billing_adjustments a JOIN %[1]s.customer_settlement_lines l ON l.id=a.line_id WHERE l.settlement_batch_id=$1 AND l.customer_id=$2 GROUP BY a.line_id`, r.schema), batchID, customerID)
		if e != nil {
			return out, e
		}
		for rows.Next() {
			var id, credit int64
			if e = rows.Scan(&id, &credit); e != nil {
				rows.Close()
				return out, e
			}
			adjustments[id] = credit
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return out, e
		}
	}
	out.PaymentAdditionalAllowed = len(adjustments) > 0 || (out.PaymentReversible && out.Status == "confirmed")
	out.DueAmountCents = total
	var reviewAllocations map[int64]int64
	lineAllocationsExist := relationExists(ctx, query, r.schema+".customer_settlement_payment_line_allocations") && relationExists(ctx, query, r.schema+".customer_settlement_payments")
	for i := range out.Lines {
		line := &out.Lines[i]
		credit, adjusted := adjustments[line.ID]
		line.AdjustmentCents = credit
		line.ReceivableCents = max(int64(0), line.ReceivableCents-credit)
		out.AdjustmentCents += credit
		out.ReceivableCents += line.ReceivableCents
		out.ChargeTypes = appendChargeType(out.ChargeTypes, line.ChargeType)
		line.IssuedReceivedCents = line.ReceivedCents
		currentReceived := int64(0)
		if line.ChargeType == "order_goods" && line.SourceType == "order" {
			if receipts == nil {
				var err error
				receipts, err = r.currentOrderReceipts(ctx, query, customerID)
				if err != nil {
					return out, err
				}
			}
			currentReceived = max(int64(0), receipts[line.SourceID]-line.ReceivedCents)
			// Pending orders are omitted from new charges, but their bill may
			// already have its own cash receipts. These allocations are entirely
			// post-issue: do not subtract the original prepayment a second time.
			if hasActivePayments && hasReceipts && lineAllocationsExist && !adjusted {
				if reviewAllocations == nil {
					reviewAllocations, err = r.pendingReviewBillAllocations(ctx, query, customerID, batchID)
					if err != nil {
						return out, err
					}
				}
				currentReceived = max(currentReceived, reviewAllocations[line.ID])
			}
		} else if line.SourceType == "order" && line.ChargeType == "shipping" {
			// This is the original freight on the order. A bill payment and
			// a separate order receipt both update the same shipping bucket.
			paid, err := r.orderShippingReceived(ctx, query, customerID, line.SourceID)
			if err != nil {
				return out, err
			}
			currentReceived = max(int64(0), paid-line.IssuedReceivedCents)
		} else if out.Status == "paid" {
			currentReceived = line.AmountCents
		} else if lineAllocationsExist {
			if err := query.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(sum(a.amount_cents),0)::bigint FROM %[1]s.customer_settlement_payment_line_allocations a JOIN %[1]s.customer_settlement_payments p ON p.id=a.payment_id WHERE p.customer_id=$1 AND p.settlement_batch_id=$2 AND p.reversed_at IS NULL AND a.line_id=$3`, r.schema), customerID, batchID, line.ID).Scan(&currentReceived); err != nil {
				return out, err
			}
		}
		if currentReceived > line.AmountCents {
			currentReceived = line.AmountCents
		}
		line.ReceivedCents = currentReceived
		line.DueCents = max(int64(0), line.AmountCents-currentReceived)
		if adjusted && line.SourceType == "order" && line.ChargeType == "order_goods" {
			// Original issued cash stays in the snapshot, but later refunds must
			// not hide a newly reopened receivable.
			settled := max(int64(0), receipts[line.SourceID])
			line.DueCents = max(int64(0), line.ReceivableCents-settled)
			line.ReceivedCents = max(int64(0), min(line.ReceivableCents, settled)-min(line.IssuedReceivedCents, settled))
		} else if adjusted && line.SourceType == "customer_fee_item" {
			var cash, outgoing int64
			if err := query.QueryRow(ctx, fmt.Sprintf(`SELECT %s,COALESCE((to_jsonb(f)->>'resolution_settled_out_cents')::bigint,0) FROM %s.customer_fee_items f WHERE f.id=$1 AND f.customer_id=$2`, resolutionpg.FeeCashCentsSQL("f", "$3::text"), r.schema), line.SourceID, customerID, out.Status).Scan(&cash, &outgoing); err != nil {
				return out, err
			}
			line.CashReceivedCents = cash
			line.SettledOutCents = outgoing
			settled := max(int64(0), cash-outgoing)
			line.ReceivedCents = min(line.ReceivableCents, settled)
			line.DueCents = max(int64(0), line.ReceivableCents-settled)
		} else if adjusted {
			line.DueCents = max(int64(0), line.AmountCents-credit-currentReceived)
		}
		out.ReceivedCents += line.ReceivedCents
		out.DueAmountCents += line.DueCents - line.AmountCents
	}
	if out.DueAmountCents < 0 {
		out.DueAmountCents = 0
	}
	if hasReceipts && relationExists(ctx, query, r.schema+".customer_settlement_payments") {
		rows, e := query.Query(ctx, fmt.Sprintf(`SELECT r.receipt_no,COALESCE(r.receipt_date::text,''),r.actual_cents,r.reversed_at IS NOT NULL FROM %[1]s.cash_receipts r JOIN %[1]s.customer_settlement_payments p ON p.id=r.source_id AND r.source_type='billing_payment' WHERE r.customer_id=$1 AND p.customer_id=$1 AND p.settlement_batch_id=$2 ORDER BY r.id`, r.schema), customerID, batchID)
		if e != nil {
			return out, e
		}
		for rows.Next() {
			var receipt app.BillingReceipt
			if e = rows.Scan(&receipt.ReceiptNo, &receipt.ReceiptDate, &receipt.AmountCents, &receipt.Reversed); e != nil {
				rows.Close()
				return out, e
			}
			out.Receipts = append(out.Receipts, receipt)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return out, e
		}
	}
	return out, nil
}

// orderShippingReceived also covers inventory dispatches that are intentionally
// omitted from the goods selector. Never use an order payment label as cash.
func (r *Repository) orderShippingReceived(ctx context.Context, q billingReader, customerID, orderID int64) (int64, error) {
	var total, freight, pre, goodsPaid, shippingPaid, legacy, offset, outgoing int64
	var actual *int64
	err := q.QueryRow(ctx, fmt.Sprintf(`
		SELECT round(%s*100)::bigint,
			GREATEST(0,round(COALESCE(o.shipping_amount,0)*100)::bigint-COALESCE((to_jsonb(o)->>'resolution_shipping_credit_cents')::bigint,0)),
			round(COALESCE(o.prepayment_amount,0)*100)::bigint,
			round(COALESCE(o.payment_goods_amount,0)*100)::bigint,
			round(COALESCE(o.payment_shipping_amount,0)*100)::bigint,
			COALESCE((to_jsonb(o)->>'resolution_legacy_cash_cents')::bigint,0),
			COALESCE((to_jsonb(o)->>'resolution_offset_cents')::bigint,0),
			COALESCE((to_jsonb(o)->>'resolution_settled_out_cents')::bigint,0),
			(to_jsonb(o)->>'finance_actual_cents')::bigint
		FROM %s.orders o WHERE o.id=$1 AND o.customer_id=$2`, resolutionpg.ReceivableAmountSQL("o"), r.schema),
		orderID, customerID).Scan(&total, &freight, &pre, &goodsPaid, &shippingPaid, &legacy, &offset, &outgoing, &actual)
	if err != nil {
		return 0, err
	}
	// Finance confirmation supersedes the recorded split, including an explicit
	// zero. Legacy unsplit totals are applied to goods before freight.
	goods := max(int64(0), total-freight)
	if actual != nil {
		shippingPaid = *actual + offset - outgoing - goods
	} else if legacy != 0 || offset != 0 || outgoing != 0 {
		shippingPaid = max(pre, goodsPaid+shippingPaid) + legacy + offset - outgoing - goods
	} else if goodsPaid == 0 && shippingPaid == 0 {
		shippingPaid = pre - goods
	}
	return min(freight, max(int64(0), shippingPaid)), nil
}

// A finance decision, including zero, supersedes the pending-review fallback.
// A paid label, a voucher or a reversed payment alone cannot establish cash.
func (r *Repository) pendingReviewBillAllocations(ctx context.Context, q billingReader, customerID, batchID int64) (map[int64]int64, error) {
	amounts := make(map[int64]int64)
	rows, err := q.Query(ctx, fmt.Sprintf(`
		SELECT a.line_id, sum(a.amount_cents)::bigint
		FROM %[1]s.customer_settlement_payments p
		JOIN %[1]s.cash_receipts c ON c.customer_id=p.customer_id AND c.source_type='billing_payment'
			AND c.source_id=p.id AND c.reversed_at IS NULL AND c.actual_cents=p.actual_cents
		JOIN %[1]s.customer_settlement_payment_line_allocations a ON a.payment_id=p.id
		JOIN %[1]s.customer_settlement_lines l ON l.id=a.line_id AND l.customer_id=p.customer_id
			AND l.settlement_batch_id=p.settlement_batch_id AND l.reversed_at IS NULL
		JOIN %[1]s.orders o ON o.id=l.source_id AND o.customer_id=l.customer_id
		WHERE p.customer_id=$1 AND p.settlement_batch_id=$2 AND p.reversed_at IS NULL
			AND l.source_type='order' AND l.charge_type='order_goods' AND NOT COALESCE(o.is_void,false)
			AND to_jsonb(o) ? 'finance_actual_cents' AND to_jsonb(o)->>'finance_actual_cents' IS NULL
			AND COALESCE((to_jsonb(o)->>'resolution_settled_out_cents')::bigint,0)=0
		GROUP BY a.line_id`, r.schema), customerID, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var lineID, amount int64
		if err := rows.Scan(&lineID, &amount); err != nil {
			return nil, err
		}
		amounts[lineID] = amount
	}
	return amounts, rows.Err()
}

func (r *Repository) currentOrderReceipts(ctx context.Context, query billingReader, customerID int64) (map[int64]int64, error) {
	current, err := customerSettlementOrderChargesTx(ctx, query, r.schema, customerID, "1900-01-01", "2999-12-31", true, 0)
	if err != nil {
		return nil, err
	}
	receipts := make(map[int64]int64, len(current))
	for _, line := range current {
		if line.ChargeType == "order_goods" {
			receipts[line.SourceID] = line.ReceivedCents
		}
	}
	return receipts, nil
}

func (r *Repository) loadAccountUnpaidSources(ctx context.Context, query billingReader, customerID int64) ([]app.AccountUnpaidSource, error) {
	charges, err := r.loadUnbilledCharges(ctx, query, app.BillingQuery{CustomerID: customerID})
	if err != nil {
		return nil, err
	}
	result := make([]app.AccountUnpaidSource, 0, len(charges))
	for _, line := range charges {
		result = append(result, app.AccountUnpaidSource{ChargeType: line.ChargeType, SourceType: line.SourceType, SourceID: line.SourceID, SourceNo: line.SourceNo, Description: line.Description, OccurredAt: line.OccurredAt, ReceivableCents: line.ReceivableCents, ReceivedCents: line.ReceivedCents, DueCents: line.DueCents})
	}
	rows, err := query.Query(ctx, fmt.Sprintf(`SELECT id FROM %s.customer_settlement_batches WHERE customer_id=$1 AND status IN('confirmed','paid','settled') AND COALESCE(processing_billing_run_id,0)=0 ORDER BY id`, r.schema), customerID)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	var receipts map[int64]int64
	if len(ids) > 0 {
		receipts, err = r.currentOrderReceipts(ctx, query, customerID)
		if err != nil {
			return nil, err
		}
	}
	for _, id := range ids {
		bill, err := r.getIssuedBill(ctx, query, customerID, id, receipts)
		if err != nil {
			return nil, err
		}
		var lineDue int64
		for _, line := range bill.Lines {
			lineDue += line.DueCents
			if line.DueCents <= 0 {
				continue
			}
			result = append(result, app.AccountUnpaidSource{ChargeType: line.ChargeType, SourceType: line.SourceType, SourceID: line.SourceID, SourceNo: line.SourceNo, Description: line.Description, OccurredAt: line.OccurredAt, ReceivableCents: line.ReceivableCents, ReceivedCents: line.IssuedReceivedCents + line.ReceivedCents, DueCents: line.DueCents})
		}
		if residual := bill.DueAmountCents - lineDue; bill.Status != "paid" && residual > 0 {
			result = append(result, app.AccountUnpaidSource{ChargeType: "adjustment", SourceType: "settlement_bill", SourceID: id, SourceNo: bill.SettlementNo, Description: "历史账单未列明费用 · " + bill.SettlementNo, OccurredAt: bill.PeriodTo, ReceivableCents: residual, DueCents: residual})
		}
	}
	return result, nil
}

func appendChargeType(values []string, value string) []string {
	for _, v := range values {
		if v == value {
			return values
		}
	}
	return append(values, value)
}

func (r *Repository) PreviewBilling(ctx context.Context, cmd app.BillingPreviewCommand) (app.BillingPreview, error) {
	// Load the fee ledger and its live settings in a single consistent read.
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return app.BillingPreview{}, err
	}
	defer tx.Rollback(ctx)
	return r.previewBillingTx(ctx, tx, cmd)
}

func billingPreviewVersion(p app.BillingPreview) string {
	h := sha256.New()
	// Previous previews did not include customer-visible address/weight and
	// must be reviewed again after this contract changes.
	fmt.Fprintln(h, "billing-preview-detail-v1")
	fmt.Fprintf(h, "%d|%s|%s|%d\n", p.CustomerID, p.PeriodFrom, p.PeriodTo, p.TotalAmountCents)
	for _, l := range p.Lines {
		fmt.Fprintf(h, "%s|%s|%d|%s|%s|%s|%d|%d|%d\n", l.ChargeType, l.SourceType, l.SourceID, l.OccurredAt, l.SourceNo, l.Description, l.ReceivableCents, l.ReceivedCents, l.DueCents)
		detail := billingPreviewDetailVersion(l.Detail)
		fmt.Fprintf(h, "%d:%s\n", len(detail), detail)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func billingPreviewDetailVersion(detail *app.BillingLineDetail) string {
	if detail == nil || detail.OrderID <= 0 {
		return ""
	}
	type shipmentVersion struct{ TrackingNo, Weight, ShippedAt string }
	v := struct {
		OrderID      int64
		DeliveryMode string
		Address      string
		Shipments    []shipmentVersion
		Cargo        []app.BillingCargoItem `json:",omitempty"`
		ServiceFee   *app.BillingServiceFee `json:",omitempty"`
	}{OrderID: detail.OrderID, DeliveryMode: detail.DeliveryMode, Address: detail.ReceiverAddress, Cargo: detail.Cargo, ServiceFee: detail.ServiceFee}
	for _, s := range detail.Shipments {
		v.Shipments = append(v.Shipments, shipmentVersion{TrackingNo: s.TrackingNo, Weight: s.SettlementWeightKG, ShippedAt: s.ShippedAt})
	}
	raw, _ := json.Marshal(v)
	return string(raw)
}

func (r *Repository) IssueBilling(ctx context.Context, cmd app.IssueBillingCommand) (app.BillingBill, error) {
	if err := r.requireCustomerCapability(ctx, cmd.CustomerID, "settlement"); err != nil {
		return app.BillingBill{}, err
	}
	if existing, err := r.findIdempotentBill(ctx, cmd.CustomerID, cmd.IdempotencyKey); err == nil {
		return existing, nil
	} else if !errorsIsNoRows(err) {
		return app.BillingBill{}, err
	}
	preview, err := r.PreviewBilling(ctx, cmd.BillingPreviewCommand)
	if err != nil {
		return app.BillingBill{}, err
	}
	if preview.PreviewVersion != cmd.PreviewVersion {
		return app.BillingBill{}, fmt.Errorf("billing preview changed; review again")
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return app.BillingBill{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, key := range []string{fmt.Sprintf("mini-direct-ship:%d", cmd.CustomerID), r.schema + ":finance-period"} {
		if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, key); err != nil {
			return app.BillingBill{}, err
		}
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1),hashtext('customer_settlement'))`, fmt.Sprint(cmd.CustomerID)); err != nil {
		return app.BillingBill{}, err
	}
	if existing, e := r.findIdempotentBillTx(ctx, tx, cmd.CustomerID, cmd.IdempotencyKey); e == nil {
		return existing, tx.Commit(ctx)
	} else if !errorsIsNoRows(e) {
		return app.BillingBill{}, e
	}
	current, err := r.previewBillingTx(ctx, tx, cmd.BillingPreviewCommand)
	if err != nil {
		return app.BillingBill{}, err
	}
	if current.PreviewVersion != cmd.PreviewVersion {
		return app.BillingBill{}, fmt.Errorf("billing preview changed; review again")
	}
	if err := r.lockBillingSourcesTx(ctx, tx, cmd.CustomerID, cmd.Sources); err != nil {
		return app.BillingBill{}, err
	}
	current, err = r.previewBillingTx(ctx, tx, cmd.BillingPreviewCommand)
	if err != nil {
		return app.BillingBill{}, err
	}
	if current.PreviewVersion != cmd.PreviewVersion {
		return app.BillingBill{}, fmt.Errorf("billing preview changed; review again")
	}
	keyHash := sha256.Sum256([]byte(cmd.IdempotencyKey))
	billNo := fmt.Sprintf("CB-%d-%s", cmd.CustomerID, hex.EncodeToString(keyHash[:6]))
	var batchID int64
	if err = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customer_settlement_batches(customer_id,settlement_no,period_from,period_to,status,total_amount,confirmed_at,created_by) VALUES($1,$2,$3,$4,'confirmed',$5,now(),$6) RETURNING id`, r.schema), cmd.CustomerID, billNo, current.PeriodFrom, current.PeriodTo, float64(current.TotalAmountCents)/100, cmd.Actor).Scan(&batchID); err != nil {
		return app.BillingBill{}, err
	}
	for _, line := range current.Lines {
		// Legacy drafts can reserve a fee before it is issued. Only release
		// draft reservations, even if the fee row has lost its batch link.
		if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.customer_settlement_lines
			SET reversed_at=now(),settlement_status='draft_archived'
			WHERE customer_id=$1 AND charge_type=$2 AND source_type=$3 AND source_id=$4 AND reversed_at IS NULL
			AND settlement_batch_id IN(SELECT id FROM %[1]s.customer_settlement_batches
				WHERE customer_id=$1 AND status='draft' AND COALESCE(processing_billing_run_id,0)=0)`, r.schema), cmd.CustomerID, line.ChargeType, line.SourceType, line.SourceID); err != nil {
			return app.BillingBill{}, err
		}
		if line.SourceType == "customer_fee_item" {
			if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.customer_fee_items SET settlement_batch_id=0,status='unsettled'
				WHERE id=$1 AND customer_id=$2 AND settlement_batch_id IN(SELECT id FROM %[1]s.customer_settlement_batches
					WHERE customer_id=$2 AND status='draft' AND COALESCE(processing_billing_run_id,0)=0)`, r.schema), line.SourceID, cmd.CustomerID); err != nil {
				return app.BillingBill{}, err
			}
		}
		detail, detailErr := r.billingLineDetail(ctx, tx, cmd.CustomerID, line, "出账快照")
		if detailErr != nil {
			return app.BillingBill{}, detailErr
		}
		// The second preview ran after locking both the finance period and
		// fee sources. Freeze that exact pricing basis only on this bill line.
		if detail != nil && line.Detail != nil && line.ChargeType == "direct_ship_service" && detail.OrderID == line.Detail.OrderID {
			detail.ServiceFee = line.Detail.ServiceFee
		}
		if billingPreviewDetailVersion(line.Detail) != billingPreviewDetailVersion(detail) {
			return app.BillingBill{}, fmt.Errorf("billing preview changed; review again")
		}
		snapshot, detailErr := json.Marshal(detail)
		if detailErr != nil {
			return app.BillingBill{}, detailErr
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.customer_settlement_lines(customer_id,settlement_batch_id,charge_type,source_type,source_id,source_no,description,occurred_at,receivable_cents,amount_cents,received_cents,due_cents,confirmation_status,settlement_status,detail_snapshot) VALUES($1,$2,$3,$4,$5,$6,$7,$8::date,$9,$10,$11,$12,$13,'confirmed',$14::jsonb)`, r.schema), cmd.CustomerID, batchID, line.ChargeType, line.SourceType, line.SourceID, line.SourceNo, line.Description, line.OccurredAt, line.ReceivableCents, line.AmountCents, line.ReceivedCents, line.DueCents, line.ConfirmationStatus, snapshot); err != nil {
			return app.BillingBill{}, err
		}
		if line.SourceType == "customer_fee_item" {
			if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_fee_items SET settlement_batch_id=$2,status='settled' WHERE id=$1 AND customer_id=$3`, r.schema), line.SourceID, batchID, cmd.CustomerID); err != nil {
				return app.BillingBill{}, err
			}
		}
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_settlement_batches b SET status='reversed' WHERE b.customer_id=$1 AND b.status='draft' AND COALESCE(b.processing_billing_run_id,0)=0 AND NOT EXISTS(SELECT 1 FROM %s.customer_settlement_lines l WHERE l.settlement_batch_id=b.id AND l.reversed_at IS NULL)`, r.schema, r.schema), cmd.CustomerID); err != nil {
		return app.BillingBill{}, err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.customer_settlement_issue_keys(customer_id,idempotency_key,batch_id) VALUES($1,$2,$3)`, r.schema), cmd.CustomerID, cmd.IdempotencyKey, batchID); err != nil {
		return app.BillingBill{}, err
	}
	if err = postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "customer_fulfillment_settlement", &batchID, "issue", nil, nil, postgresinfra.StrPtr(billNo), postgresinfra.AuditMeta{"customer_id": cmd.CustomerID, "settlement_no": billNo, "line_count": len(current.Lines), "total_amount_cents": current.TotalAmountCents, "preview_version": cmd.PreviewVersion, "idempotency_key": cmd.IdempotencyKey}); err != nil {
		return app.BillingBill{}, err
	}
	if err = messagepg.RecordBusinessEvent(ctx, tx, r.schema, "bill_issued", fmt.Sprintf("bill_issued:%d", batchID), 0, cmd.CustomerID, map[string]any{"bill_id": batchID, "bill_no": billNo, "customer_name": current.CustomerName, "amount_cents": current.TotalAmountCents, "period_from": current.PeriodFrom, "period_to": current.PeriodTo}); err != nil {
		return app.BillingBill{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return app.BillingBill{}, err
	}
	return r.GetIssuedBill(ctx, cmd.CustomerID, batchID)
}

func (r *Repository) lockBillingSourcesTx(ctx context.Context, tx pgx.Tx, customerID int64, sources []app.BillingSource) error {
	for _, source := range sources {
		if source.SourceType == "order" {
			var id int64
			if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT id FROM %s.orders WHERE id=$1 AND customer_id=$2 AND COALESCE(is_void,false)=false FOR UPDATE`, r.schema), source.SourceID, customerID).Scan(&id); err != nil {
				return fmt.Errorf("billing source changed; review again")
			}
			continue
		}
		if source.SourceType != "customer_fee_item" {
			return fmt.Errorf("billing source invalid")
		}
		var amount int64
		var status, batchStatus string
		err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT (round(f.amount*100)::bigint-COALESCE((to_jsonb(f)->>'resolution_credit_cents')::bigint,0)),f.status,COALESCE(b.status,'') FROM %s.customer_fee_items f LEFT JOIN %s.customer_settlement_batches b ON b.id=f.settlement_batch_id AND b.customer_id=f.customer_id WHERE f.id=$1 AND f.customer_id=$2 FOR UPDATE OF f`, r.schema, r.schema), source.SourceID, customerID).Scan(&amount, &status, &batchStatus)
		if err != nil || !(status == "unsettled" || status == "settled" && batchStatus == "draft") {
			return fmt.Errorf("billing source changed; review again")
		}
		if amount <= 0 {
			return fmt.Errorf("billing source changed; review again")
		}
	}
	return nil
}

func (r *Repository) previewBillingTx(ctx context.Context, tx pgx.Tx, cmd app.BillingPreviewCommand) (app.BillingPreview, error) {
	// The same source query is rerun after taking the customer lock so changed amounts or source ownership block stale confirmation.
	query := app.BillingQuery{CustomerID: cmd.CustomerID, Page: 1, Limit: 200}
	charges, err := r.loadUnbilledCharges(ctx, tx, query)
	if err != nil {
		return app.BillingPreview{}, err
	}
	byKey := map[string]app.BillingCharge{}
	for _, c := range charges {
		byKey[c.ID] = c
	}
	p := app.BillingPreview{CustomerID: cmd.CustomerID, Lines: make([]app.SettlementLineSummary, 0, len(cmd.Sources))}
	for _, s := range cmd.Sources {
		row, ok := byKey[billingSourceID(s.ChargeType, s.SourceType, s.SourceID)]
		if !ok {
			return p, fmt.Errorf("billing source changed or unavailable")
		}
		p.Lines = append(p.Lines, app.SettlementLineSummary{ChargeType: row.ChargeType, SourceType: row.SourceType, SourceID: row.SourceID, SourceNo: row.SourceNo, Description: row.Description, OccurredAt: row.OccurredAt, ReceivableCents: row.ReceivableCents, AmountCents: row.DueCents, ReceivedCents: row.ReceivedCents, IssuedReceivedCents: row.ReceivedCents, DueCents: row.DueCents, ConfirmationStatus: row.ConfirmationStatus, SettlementStatus: row.SettlementStatus})
		p.TotalAmountCents += row.DueCents
		if p.PeriodFrom == "" || row.OccurredAt < p.PeriodFrom {
			p.PeriodFrom = row.OccurredAt
		}
		if p.PeriodTo == "" || row.OccurredAt > p.PeriodTo {
			p.PeriodTo = row.OccurredAt
		}
	}
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT name FROM %s.customers WHERE id=$1`, r.schema), cmd.CustomerID).Scan(&p.CustomerName); err != nil {
		return p, err
	}
	if err = r.fillBillingPreviewDetails(ctx, tx, cmd.CustomerID, p.Lines); err != nil {
		return p, err
	}
	p.FeeItems = len(p.Lines)
	p.PreviewVersion = billingPreviewVersion(p)
	return p, nil
}

func (r *Repository) fillBillingPreviewDetails(ctx context.Context, q billingReader, customerID int64, lines []app.SettlementLineSummary) error {
	var orders []int64
	for i := range lines {
		detail, err := r.billingLineDetail(ctx, q, customerID, lines[i], "原单当前信息")
		if err != nil {
			return err
		}
		if detail != nil && detail.OrderID > 0 {
			lines[i].Detail = detail
			if lines[i].ChargeType == "direct_ship_service" {
				orders = append(orders, detail.OrderID)
			}
		}
	}
	// Legacy issued bills also use billingLineDetail for missing shipment
	// data. They must never pick up the current service fee through that path.
	if len(orders) == 0 {
		return nil
	}
	fees, err := r.billingServiceFees(ctx, q, customerID, orders)
	if err != nil {
		return err
	}
	for _, line := range lines {
		if line.ChargeType == "direct_ship_service" && line.Detail != nil {
			line.Detail.ServiceFee = fees[line.Detail.OrderID]
		}
	}
	return nil
}

func (r *Repository) findIdempotentBill(ctx context.Context, customerID int64, key string) (app.BillingBill, error) {
	var id int64
	err := r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT batch_id FROM %s.customer_settlement_issue_keys WHERE customer_id=$1 AND idempotency_key=$2`, r.schema), customerID, key).Scan(&id)
	if err != nil {
		return app.BillingBill{}, err
	}
	return r.GetIssuedBill(ctx, customerID, id)
}
func (r *Repository) findIdempotentBillTx(ctx context.Context, tx pgx.Tx, customerID int64, key string) (app.BillingBill, error) {
	var id int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT batch_id FROM %s.customer_settlement_issue_keys WHERE customer_id=$1 AND idempotency_key=$2`, r.schema), customerID, key).Scan(&id)
	if err != nil {
		return app.BillingBill{}, err
	}
	return r.GetIssuedBill(ctx, customerID, id)
}
func errorsIsNoRows(err error) bool { return err == pgx.ErrNoRows }

func (r *Repository) GetBillingPDFSettings(ctx context.Context, customerID, settlementID int64) (app.BillingPDFSettings, error) {
	var out app.BillingPDFSettings
	var raw []byte
	var hasSavedSettings bool
	out.CustomerID, out.SettlementID = customerID, settlementID
	err := r.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(p.seal_asset_id,0),COALESCE(p.placements,'[]'::jsonb),p.customer_id IS NOT NULL
		FROM %s.customer_settlement_batches b
		LEFT JOIN %s.customer_settlement_bill_pdf_settings p ON p.customer_id=b.customer_id AND p.settlement_id=b.id
		WHERE b.customer_id=$1 AND b.id=$2 AND b.status IN('confirmed','paid','settled') AND COALESCE(b.processing_billing_run_id,0)=0
	`, r.schema, r.schema), customerID, settlementID).Scan(&out.SealAssetID, &raw, &hasSavedSettings)
	if err != nil {
		return app.BillingPDFSettings{}, err
	}
	if !hasSavedSettings && relationExists(ctx, r.pool, r.schema+".sales_order_settings") {
		if err := r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE((SELECT seal_asset_id FROM %s.sales_order_settings WHERE id=1),0)`, r.schema)).Scan(&out.SealAssetID); err != nil {
			return app.BillingPDFSettings{}, err
		}
	}
	if err = json.Unmarshal(raw, &out.Placements); err != nil {
		return app.BillingPDFSettings{}, err
	}
	if out.Placements == nil {
		out.Placements = []app.BillingPDFPlacement{}
	}
	return app.ApplyBillingSealDefault(out, hasSavedSettings), nil
}

func (r *Repository) SaveBillingPDFSettings(ctx context.Context, settings app.BillingPDFSettings, actor string) (app.BillingPDFSettings, error) {
	if settings.SealAssetID > 0 {
		var valid bool
		if err := r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.sales_order_assets WHERE id=$1 AND kind='seal')`, r.schema), settings.SealAssetID).Scan(&valid); err != nil {
			return app.BillingPDFSettings{}, err
		}
		if !valid {
			return app.BillingPDFSettings{}, fmt.Errorf("seal asset unavailable")
		}
	}
	raw, err := json.Marshal(settings.Placements)
	if err != nil {
		return app.BillingPDFSettings{}, err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return app.BillingPDFSettings{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var exists bool
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.customer_settlement_batches WHERE id=$1 AND customer_id=$2 AND status IN('confirmed','paid','settled') AND COALESCE(processing_billing_run_id,0)=0) FOR UPDATE`, r.schema), settings.SettlementID, settings.CustomerID).Scan(&exists); err != nil {
		return app.BillingPDFSettings{}, err
	}
	if !exists {
		return app.BillingPDFSettings{}, fmt.Errorf("bill unavailable")
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.customer_settlement_bill_pdf_settings(customer_id,settlement_id,seal_asset_id,placements,updated_by,updated_at) VALUES($1,$2,$3,$4::jsonb,$5,now()) ON CONFLICT(customer_id,settlement_id) DO UPDATE SET seal_asset_id=excluded.seal_asset_id,placements=excluded.placements,updated_by=excluded.updated_by,updated_at=now()`, r.schema), settings.CustomerID, settings.SettlementID, settings.SealAssetID, raw, actor); err != nil {
		return app.BillingPDFSettings{}, err
	}
	var entityID = int64(settings.SettlementID)
	if err = postgresinfra.AuditInsertTx(ctx, tx, r.schema, actor, "customer_fulfillment_settlement", &entityID, "pdf_layout", nil, nil, postgresinfra.StrPtr(string(raw)), postgresinfra.AuditMeta{"customer_id": settings.CustomerID, "settlement_id": settings.SettlementID, "seal_asset_id": settings.SealAssetID}); err != nil {
		return app.BillingPDFSettings{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return app.BillingPDFSettings{}, err
	}
	return settings, nil
}
