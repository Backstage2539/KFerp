package sales

import (
	"context"
	"fmt"
	app "orderapp/internal/application/sales"
)

// Source IDs come from commercial order lines already loaded within the caller's scope.
func (r Repository) PurchaseProcessingStatuses(ctx context.Context, ids []int64) (map[int64]*app.PurchaseProcessingStatus, error) {
	out := map[int64]*app.PurchaseProcessingStatus{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`SELECT a.source_item_id,(a.quote->>'fee')::float8,a.expected_units,a.input_grams,a.purchased_units-a.processed_units,
 coalesce(w.qualified,0),coalesce(w.billed,0)::float8,coalesce(w.paid,0)::float8
 FROM %[1]s.order_purchase_processing a LEFT JOIN LATERAL (
   SELECT sum(j.qualified_units) AS qualified,sum(b.billed) AS billed,sum(b.paid) AS paid
   FROM %[1]s.order_purchase_processing_jobs j LEFT JOIN LATERAL (
    SELECT sum(l.amount) AS billed,sum(l.amount) FILTER(WHERE r.status='paid') AS paid
    FROM %[1]s.processing_billing_line_snapshots l JOIN %[1]s.processing_billing_runs r ON r.id=l.billing_run_id WHERE l.work_order_id=j.work_order_id
   ) b ON true WHERE j.source_item_id=a.source_item_id
 ) w ON true WHERE a.source_item_id=ANY($1)`, r.schema), ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var s app.PurchaseProcessingStatus
		if err := rows.Scan(&id, &s.Estimate, &s.Expected, &s.InputGrams, &s.Whole, &s.Qualified, &s.Billed, &s.Paid); err != nil {
			return nil, err
		}
		out[id] = &s
	}
	return out, rows.Err()
}
