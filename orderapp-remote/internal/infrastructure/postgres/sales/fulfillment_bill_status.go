package sales

import (
	"context"
	"fmt"

	resolutionpg "orderapp/internal/infrastructure/postgres/orderresolution"
)

// Only the fulfillment list needs this projection. Look up all sources for the
// page together, without changing order payment, finance or shipment state.
func (r Repository) fulfillmentBillStatuses(ctx context.Context, ids []int64) (map[int64]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	// Sales can also run without customer billing or the logistics module.
	var enabled bool
	if err := r.pool.QueryRow(ctx, `SELECT bool_and(to_regclass($1 || '.' || rel) IS NOT NULL)
 FROM unnest(ARRAY['customer_settlement_lines','customer_settlement_batches','customer_fee_items',
 'freight_actual_entries','freight_actual_shipments','customer_settlement_payments',
 'customer_settlement_payment_line_allocations','cash_receipts']) rel`, r.schema).Scan(&enabled); err != nil || !enabled {
		return nil, err
	}

	// A line's stored due_cents is its issue-time snapshot. Only a paid bill
	// covers a fee. A later refund/transfer can still reopen it. For merchandise
	// awaiting finance review, count only allocations backed by live receipts.
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
 WITH target AS (
   SELECT o.id,o.customer_id,round((%[2]s)*100)::bigint AS receivable,
          round((%[3]s)*100)::bigint AS settled,
          (to_jsonb(o) ? 'finance_actual_cents' AND to_jsonb(o)->>'finance_actual_cents' IS NULL
           AND COALESCE((to_jsonb(o)->>'resolution_settled_out_cents')::bigint,0)=0
           AND COALESCE((to_jsonb(o)->>'resolution_credit_cents')::bigint,0)=0) AS pending_review
   FROM %[1]s.orders o LEFT JOIN %[1]s.pay_statuses ps ON ps.id=o.pay_status_id
   WHERE o.id=ANY($1) AND NOT o.is_void
     AND COALESCE(to_jsonb(o)->>'resolution_status','open') NOT IN ('closed','cancelled','canceled')
 ), fee_sources AS (
   SELECT t.id AS order_id,f.id AS fee_id
   FROM target t JOIN %[1]s.customer_fee_items f ON f.customer_id=t.customer_id
     AND f.source_type IN ('order','direct_ship_order') AND f.source_id=t.id AND f.fee_type='direct_ship_service'
   UNION ALL
   SELECT t.id,f.id
   FROM target t JOIN %[1]s.freight_actual_shipments s ON s.order_id=t.id AND s.customer_id=t.customer_id
   JOIN %[1]s.freight_actual_entries e ON e.shipment_id=s.id AND e.reverses_id IS NULL
   JOIN %[1]s.customer_fee_items f ON f.customer_id=t.customer_id AND f.fee_type='shipping'
     AND f.source_type='freight_actual' AND f.source_id=e.id
   WHERE NOT EXISTS (SELECT 1 FROM %[1]s.freight_actual_entries rev WHERE rev.reverses_id=e.id)
 ), fees AS (
   SELECT src.order_id,
     bool_or(f.status='unsettled' OR b.status='draft') AS unbilled,
     bool_and(l.id IS NOT NULL AND b.status IN ('confirmed','paid','settled')) AS issued,
     bool_and(b.status='paid' AND %[4]s-COALESCE((to_jsonb(f)->>'resolution_settled_out_cents')::bigint,0)
              >=round(f.amount*100)-COALESCE((to_jsonb(f)->>'resolution_credit_cents')::bigint,0)) AS paid
   FROM fee_sources src JOIN %[1]s.customer_fee_items f ON f.id=src.fee_id
   LEFT JOIN %[1]s.customer_settlement_batches b ON b.id=f.settlement_batch_id AND b.customer_id=f.customer_id
     AND COALESCE(b.processing_billing_run_id,0)=0
   LEFT JOIN %[1]s.customer_settlement_lines l ON l.customer_id=f.customer_id AND l.settlement_batch_id=b.id
     AND l.source_type='customer_fee_item' AND l.source_id=f.id AND l.charge_type=f.fee_type AND l.reversed_at IS NULL
   WHERE f.status IN ('unsettled','settled') AND round(f.amount*100)>COALESCE((to_jsonb(f)->>'resolution_credit_cents')::bigint,0)
   GROUP BY src.order_id
 ), goods AS (
   SELECT t.id AS order_id,b.status,l.received_cents,l.amount_cents,
     (SELECT COALESCE(sum(a.amount_cents),0) FROM %[1]s.customer_settlement_payment_line_allocations a
      JOIN %[1]s.customer_settlement_payments p ON p.id=a.payment_id AND p.customer_id=t.customer_id
        AND p.settlement_batch_id=b.id AND p.reversed_at IS NULL
      JOIN %[1]s.cash_receipts c ON c.customer_id=p.customer_id AND c.source_type='billing_payment'
        AND c.source_id=p.id AND c.actual_cents=p.actual_cents AND c.reversed_at IS NULL
      WHERE a.line_id=l.id) AS allocated
   FROM target t JOIN %[1]s.customer_settlement_lines l ON l.customer_id=t.customer_id AND l.source_type='order'
     AND l.charge_type='order_goods' AND l.source_id=t.id AND l.reversed_at IS NULL AND l.amount_cents>0
   JOIN %[1]s.customer_settlement_batches b ON b.id=l.settlement_batch_id AND b.customer_id=l.customer_id
     AND b.status IN ('confirmed','paid','settled') AND COALESCE(b.processing_billing_run_id,0)=0
 )
 SELECT t.id,CASE
   WHEN f.unbilled THEN 'unbilled'
   WHEN f.issued IS FALSE THEN ''
   WHEN (f.order_id IS NULL OR f.paid) AND (g.order_id IS NULL OR g.status='paid')
     AND (t.settled>=t.receivable OR (t.pending_review AND g.allocated>=g.amount_cents AND g.allocated+g.received_cents>=t.receivable))
     THEN 'settled'
   ELSE 'outstanding' END
 FROM target t LEFT JOIN fees f ON f.order_id=t.id LEFT JOIN goods g ON g.order_id=t.id
 WHERE f.order_id IS NOT NULL OR g.order_id IS NOT NULL`, r.schema, resolutionpg.ReceivableAmountSQL("o"),
		resolutionpg.SettledAmountSQL("o", "ps.name"), resolutionpg.FeeCashCentsSQL("f", "b.status")), ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64]string)
	for rows.Next() {
		var id int64
		var status string
		if err = rows.Scan(&id, &status); err != nil {
			return nil, err
		}
		out[id] = status
	}
	return out, rows.Err()
}
