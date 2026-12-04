package customerportal

import (
	"context"
	"strings"

	app "orderapp/internal/application/customerportal"
)

const postedProcessingBills = `
 FROM @.customer_settlement_batches s
 JOIN @.processing_billing_runs b ON b.id=s.processing_billing_run_id AND b.customer_id=s.customer_id
 WHERE s.customer_id=$1 AND s.status IN ('confirmed','paid','settled','reversed')
 AND b.status IN ('confirmed','paid','reversed')`

func (r Repository) ProcessingCharges(ctx context.Context, customerID int64, requestNo string) (app.ProcessingCharges, error) {
	result := app.ProcessingCharges{Bills: []app.ProcessingChargeBill{}}
	if requestNo == "" {
		// Keep settlement balances distinct from processing invoices. A paid invoice
		// retains its cash receipt after reversal until the credit itself is paid.
		sql := `WITH invoices AS (SELECT s.total_amount, (s.paid_at IS NOT NULL OR s.status='paid') AS paid` + postedProcessingBills + `),
   service_charges AS (
    SELECT f.fee_type,COALESCE(l.amount_cents,round(100*f.amount)-f.resolution_credit_cents) AS cents
    FROM @.customer_fee_items f
    LEFT JOIN @.customer_settlement_batches s ON s.id=f.settlement_batch_id AND s.customer_id=f.customer_id AND s.status<>'draft'
    LEFT JOIN @.customer_settlement_lines l ON l.settlement_batch_id=s.id AND l.customer_id=f.customer_id AND l.source_type='customer_fee_item' AND l.source_id=f.id AND l.reversed_at IS NULL
    WHERE f.customer_id=$1 AND COALESCE(f.processing_billing_run_id,0)=0
     AND (f.fee_type='direct_ship_service' OR (f.fee_type='shipping' AND f.source_type='freight_actual'))
   )
   SELECT COALESCE((SELECT round(100*SUM(total_amount)) FROM invoices),0)::bigint,
   COALESCE((SELECT round(100*SUM(total_amount)) FROM invoices WHERE paid),0)::bigint,
   COALESCE((SELECT SUM(cents) FROM service_charges WHERE fee_type='direct_ship_service'),0)::bigint,
   COALESCE((SELECT SUM(cents) FROM service_charges WHERE fee_type='shipping'),0)::bigint`
		err := r.pool.QueryRow(ctx, strings.ReplaceAll(sql, "@.", r.schema+"."), customerID).Scan(&result.NetCents, &result.ReceivedCents, &result.DirectShipCents, &result.FreightCents)
		return result, err
	}

	// Include only this application's lines, even when another application shares
	// a bill. Untargeted bill adjustments are attributable only to a single PJ.
	sql := `WITH invoices AS (SELECT s.id,s.settlement_no,s.status,b.id AS run_id,
 (s.paid_at IS NOT NULL OR s.status='paid') AS paid` + postedProcessingBills + `),
 scoped_work AS (
 SELECT w.billing_run_id,w.work_order_id,w.work_order_no,w.request_no FROM @.processing_billing_work_orders w
 JOIN invoices b ON b.run_id=w.billing_run_id
 JOIN @.processing_job_requests r ON r.customer_id=$1 AND r.request_no=$2 AND r.request_no=w.request_no
 )
 SELECT b.id,b.settlement_no,b.status,b.paid,COALESCE(w.work_order_no,''),
 COALESCE(NULLIF(l.calculation_json->>'operation_name','')||' · ','')||l.fee_name,l.base_quantity::float8,
 COALESCE(l.calculation_json->>'billing_unit',''),l.unit_price::float8,round(100*l.amount)::bigint,
 CASE WHEN jsonb_typeof(l.calculation_json->'tier_min_quantity')='number' THEN (l.calculation_json->>'tier_min_quantity')::float8 END
 FROM invoices b JOIN @.processing_billing_line_snapshots l ON l.billing_run_id=b.run_id
 LEFT JOIN scoped_work w ON w.billing_run_id=b.run_id AND w.work_order_id=l.work_order_id
 WHERE w.work_order_id IS NOT NULL OR (l.work_order_id=0
 AND EXISTS(SELECT 1 FROM scoped_work sw WHERE sw.billing_run_id=b.run_id)
 AND NOT EXISTS(SELECT 1 FROM @.processing_billing_work_orders other WHERE other.billing_run_id=b.run_id AND other.request_no<>$2))
 ORDER BY b.id,l.id`
	rows, err := r.pool.Query(ctx, strings.ReplaceAll(sql, "@.", r.schema+"."), customerID, requestNo)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var line app.ProcessingChargeLine
		var id int64
		var number, status string
		var paid bool
		if err := rows.Scan(&id, &number, &status, &paid, &line.WorkOrder, &line.Service, &line.Quantity, &line.Unit, &line.UnitPrice, &line.AmountCents, &line.TierMinQuantity); err != nil {
			return result, err
		}
		if len(result.Bills) == 0 || result.Bills[len(result.Bills)-1].ID != id {
			result.Bills = append(result.Bills, app.ProcessingChargeBill{ID: id, Number: number, Status: app.HistoryStatusLabel(status)})
		}
		bill := &result.Bills[len(result.Bills)-1]
		bill.AmountCents += line.AmountCents
		bill.Lines = append(bill.Lines, line)
		result.NetCents += line.AmountCents
		if paid {
			result.ReceivedCents += line.AmountCents
		}
	}
	return result, rows.Err()
}
