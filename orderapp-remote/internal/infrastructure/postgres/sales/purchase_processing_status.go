package sales

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/sales"
)

// Source IDs come from commercial order lines already loaded within the caller's scope.
func (r Repository) PurchaseProcessingStatuses(ctx context.Context, ids []int64) (map[int64]*app.PurchaseProcessingStatus, error) {
	return r.purchaseProcessingStatuses(ctx, r.pool, ids)
}

func (r Repository) purchaseProcessingStatuses(ctx context.Context, q processingRouteQuery, ids []int64) (map[int64]*app.PurchaseProcessingStatus, error) {
	out := map[int64]*app.PurchaseProcessingStatus{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, fmt.Sprintf(`SELECT a.source_item_id,(a.quote->>'fee')::float8,a.expected_units,a.input_grams,a.purchased_units-a.processed_units,
 a.purchased_units,a.processed_units,coalesce((a.quote->'route'->>'drip_grams')::bigint,0),coalesce(i.unit_price,0)::float8,coalesce(i.line_total,0)::float8,
 coalesce(w.qualified,0),coalesce(w.billed,0)::float8,coalesce(w.paid,0)::float8
 FROM %[1]s.order_purchase_processing a JOIN %[1]s.order_items i ON i.id=a.source_item_id LEFT JOIN LATERAL (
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
		if err := rows.Scan(&id, &s.Estimate, &s.Expected, &s.InputGrams, &s.Whole, &s.Purchased, &s.Processed, &s.Grams, &s.UnitPrice, &s.Goods, &s.Qualified, &s.Billed, &s.Paid); err != nil {
			return nil, err
		}
		out[id] = &s
	}
	return out, rows.Err()
}

// Customer and order ownership are checked before selecting any production or billing records.
func (r Repository) CustomerPurchaseProcessing(ctx context.Context, customer, before int64, limit int, fees bool) ([]app.PurchaseProcessingHistoryLine, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, fmt.Sprintf(`WITH selected AS (
	 SELECT a.source_item_id,a.order_id,a.customer_id,o.order_no,i.item_name,(a.quote->>'template_version_id')::bigint AS version
	 FROM %[1]s.order_purchase_processing a JOIN %[1]s.orders o ON o.id=a.order_id AND o.customer_id=a.customer_id
	 JOIN %[1]s.order_items i ON i.id=a.source_item_id AND i.order_id=o.id
	 WHERE a.customer_id=$1 AND NOT o.is_void AND ($2::bigint=0 OR a.source_item_id<$2)
	 ORDER BY a.source_item_id DESC LIMIT $3
	)
	SELECT s.source_item_id,s.order_id,s.order_no,s.item_name,s.version,
	 ARRAY(SELECT j.work_order_id FROM %[1]s.order_purchase_processing_jobs j JOIN %[1]s.work_orders w ON w.id=j.work_order_id
	  WHERE $4 AND j.source_item_id=s.source_item_id AND j.completed AND w.status='completed'
	  AND NOT EXISTS (SELECT 1 FROM %[1]s.processing_billing_work_orders bw WHERE bw.work_order_id=j.work_order_id AND bw.run_kind='standard')
	  ORDER BY j.work_order_id),
	 coalesce((SELECT jsonb_agg(jsonb_build_object('id',w.id,'number',w.work_order_no,'status',w.status,
	 'stage',CASE WHEN w.output_type='material' THEN '研磨' ELSE '制袋' END,'qualified',coalesce(j.qualified_units,0)) ORDER BY w.id)
	 FROM %[1]s.work_orders w LEFT JOIN %[1]s.order_purchase_processing_jobs j ON j.work_order_id=w.id AND j.source_item_id=s.source_item_id
	 WHERE w.sales_spec_snapshot_json->>'purchase_source_item_id'=s.source_item_id::text OR j.work_order_id IS NOT NULL),'[]'),
	 coalesce((SELECT jsonb_agg(to_jsonb(bill) ORDER BY bill.number) FROM (
	 SELECT b.settlement_no AS number,sum(l.amount) AS amount,coalesce(sum(l.amount) FILTER(WHERE r.status='paid'),0) AS paid
	 FROM %[1]s.order_purchase_processing_jobs j JOIN %[1]s.processing_billing_line_snapshots l ON l.work_order_id=j.work_order_id
	 JOIN %[1]s.processing_billing_runs r ON r.id=l.billing_run_id AND r.customer_id=s.customer_id
	 JOIN %[1]s.customer_settlement_batches b ON b.id=r.settlement_batch_id
	 WHERE $4 AND j.source_item_id=s.source_item_id GROUP BY b.id,b.settlement_no) bill),'[]')
	FROM selected s ORDER BY s.source_item_id DESC`, r.schema), customer, before, limit, fees)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	lines := make([]app.PurchaseProcessingHistoryLine, 0)
	var ids []int64
	type pendingBilling struct {
		version int64
		works   []int64
	}
	pending := map[int64]pendingBilling{}
	for rows.Next() {
		var l app.PurchaseProcessingHistoryLine
		var charge pendingBilling
		if err = rows.Scan(&l.SourceItemID, &l.OrderID, &l.OrderNo, &l.ProductName, &charge.version, &charge.works, &l.Jobs, &l.Bills); err != nil {
			return nil, err
		}
		if len(charge.works) > 0 {
			pending[l.SourceItemID] = charge
		}
		lines = append(lines, l)
		ids = append(ids, l.SourceItemID)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	statuses, err := r.purchaseProcessingStatuses(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	result := lines[:0]
	for _, line := range lines {
		if status := statuses[line.SourceItemID]; status != nil {
			line.PurchaseProcessingStatus = *status
			if charge, ok := pending[line.SourceItemID]; ok {
				total, e := r.UnbilledPurchaseProcessingAmount(ctx, tx, customer, charge.version, charge.works)
				if e != nil {
					return nil, e
				}
				line.UnbilledActual = &total
			}
			result = append(result, line)
		}
	}
	return result, nil
}

// UnbilledPurchaseProcessingWork keeps each completed work separately editable
// when different batches from the same purchase have different rates.
func (r Repository) UnbilledPurchaseProcessingWork(ctx context.Context, tx pgx.Tx, customer, version int64, works []int64) ([]UnbilledProcessingItem, error) {
	items := make([]UnbilledProcessingItem, 0, len(works))
	templates := map[int64]app.OutsourceTemplate{}
	for _, work := range works {
		item := UnbilledProcessingItem{WorkOrderID: work}
		if err := r.priceUnbilledProcessingWork(ctx, tx, customer, &item, templates); err != nil {
			return nil, err
		}
		if item.NeedsReview || (!item.Updated && item.VersionID != version) {
			return nil, fmt.Errorf("未找到加工工单 %d 的费用记录", work)
		}
		items = append(items, item)
	}
	return items, nil
}

func (r Repository) UnbilledPurchaseProcessingAmount(ctx context.Context, tx pgx.Tx, customer, version int64, works []int64) (float64, error) {
	items, err := r.UnbilledPurchaseProcessingWork(ctx, tx, customer, version, works)
	if err != nil {
		return 0, err
	}
	total := 0.0
	for _, item := range items {
		for _, line := range item.Lines {
			total = roundProcessingBillingMoney(total + line.Amount)
		}
	}
	return total, nil
}
