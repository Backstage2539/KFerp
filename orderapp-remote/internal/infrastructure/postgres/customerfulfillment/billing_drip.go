package customerfulfillment

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/customerfulfillment"
)

const purchaseProcessingCharge = "purchase_processing"

type pendingDripWork struct {
	version int64
	ids     []int64
}

// The receipt ledger and settlement writer keep using ordinary charge sources.
// This projection only adds rows to the paginated customer statement.
func (r *Repository) unbilledDripRows(ctx context.Context, tx pgx.Tx, query app.BillingQuery) ([]app.BillingCharge, map[int64]pendingDripWork, error) {
	rows, err := tx.Query(ctx, fmt.Sprintf(`WITH sources AS (
 SELECT a.*,o.order_no,COALESCE(o.order_date,o.document_date,o.created_at::date) AS sale_date,
 regexp_replace(i.item_name,'[[:space:]]+[0-9]+([.][0-9]+)?[gG克]袋装$','') AS name
 FROM %[1]s.order_purchase_processing a
 JOIN %[1]s.orders o ON o.id=a.order_id AND o.customer_id=a.customer_id AND NOT o.is_void
 JOIN %[1]s.order_items i ON i.id=a.source_item_id AND i.order_id=o.id
 WHERE a.customer_id=$1
 )
 SELECT s.source_item_id,s.order_id,s.order_no,to_char(s.sale_date,'YYYY-MM-DD'),s.name,s.expected_units,
 (s.quote->'route'->>'drip_grams')::bigint,round((s.quote->>'fee')::numeric*100)::bigint,(s.quote->>'template_version_id')::bigint,
 j.pending,j.billed_plan FROM sources s CROSS JOIN LATERAL (
 SELECT COALESCE(array_agg(w.id ORDER BY w.id) FILTER (WHERE billed.work_order_id IS NULL),'{}'::bigint[]) AS pending,
 COALESCE(sum(j.planned_units) FILTER(WHERE billed.work_order_id IS NOT NULL),0)::bigint AS billed_plan
 FROM %[1]s.order_purchase_processing_jobs j JOIN %[1]s.work_orders w ON w.id=j.work_order_id AND w.status='completed'
 LEFT JOIN %[1]s.processing_billing_work_orders billed ON billed.work_order_id=j.work_order_id AND billed.run_kind='standard'
 WHERE j.source_item_id=s.source_item_id AND j.completed
 ) j WHERE (cardinality(j.pending)>0 OR j.billed_plan<s.expected_units)
 AND (NULLIF($2,'')::date IS NULL OR s.sale_date>=NULLIF($2,'')::date)
 AND (NULLIF($3,'')::date IS NULL OR s.sale_date<=NULLIF($3,'')::date)`, r.schema), query.CustomerID, query.DateFrom, query.DateTo)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var charges []app.BillingCharge
	pending := make(map[int64]pendingDripWork)
	for rows.Next() {
		var row app.BillingCharge
		var name string
		var grams, expected, billedPlan int64
		var work pendingDripWork
		if err := rows.Scan(&row.SourceID, &row.OrderID, &row.SourceNo, &row.OccurredAt, &name, &expected, &grams, &row.DisplayAmountCents, &work.version, &work.ids, &billedPlan); err != nil {
			return nil, nil, err
		}
		row.ChargeType = purchaseProcessingCharge
		row.SourceType = "purchase_processing_item"
		row.ID = billingSourceID(row.ChargeType, row.SourceType, row.SourceID)
		row.Description = fmt.Sprintf("%s挂耳 %dg × %d袋", name, grams, expected)
		row.ConfirmationStatus = "awaiting_completion"
		if billedPlan > 0 {
			row.ConfirmationStatus = "partially_billed"
		}
		if len(work.ids) > 0 {
			pending[row.SourceID] = work
			row.ConfirmationStatus = "pending_billing"
		}
		charges = append(charges, row)
	}
	return charges, pending, rows.Err()
}
