package sales

import (
	"context"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/sales"
)

// Keep the page, paid status and unbilled work on the same snapshot. Otherwise
// a simultaneous confirmation could remove a job before its bill is counted.
func (r Repository) ProcessingBillingOverview(ctx context.Context, keyword string, page, limit int) (app.ProcessingBillingPage[app.ProcessingCustomerTotals], error) {
	result := app.ProcessingBillingPage[app.ProcessingCustomerTotals]{Rows: []app.ProcessingCustomerTotals{}, Page: page, Limit: limit}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return result, err
	}
	defer tx.Rollback(ctx)

	// Include customers whose only remaining records are historical bills.
	// Both a reversed original and its offsetting record stay in history,
	// while active adjustments retain their sign and individual payment status.
	rows, err := tx.Query(ctx, fmt.Sprintf(`
 WITH sources AS (
   SELECT customer_id, true AS independent, false AS purchased FROM %[1]s.customer_processing_production_demands
   UNION ALL
   SELECT a.customer_id,false,true FROM %[1]s.order_purchase_processing a
   JOIN %[1]s.orders o ON o.id=a.order_id AND o.customer_id=a.customer_id AND NOT o.is_void
   UNION ALL
   SELECT customer_id,false,false FROM %[1]s.processing_billing_runs
 ), customers AS (
   SELECT c.id,c.name,bool_or(s.independent) AS independent,bool_or(s.purchased) AS purchased
   FROM sources s JOIN %[1]s.customers c ON c.id=s.customer_id
   WHERE c.id>0 AND ($1='' OR strpos(lower(c.name),lower($1))>0 OR c.id::text=$1)
   GROUP BY c.id,c.name
 ), selected AS (
   SELECT * FROM customers ORDER BY name,id LIMIT $2 OFFSET $3
 )
 SELECT n.total,coalesce(c.id,0),coalesce(c.name,''),coalesce(c.independent,false),coalesce(c.purchased,false),
        coalesce(sum(b.total_amount) FILTER (WHERE b.status='confirmed')*100,0)::bigint,
        count(*) FILTER (WHERE b.status='confirmed'),
        coalesce(sum(b.total_amount) FILTER (WHERE b.status='paid')*100,0)::bigint,
        count(*) FILTER (WHERE b.status='paid')
 FROM (SELECT count(*) AS total FROM customers) n
 LEFT JOIN selected c ON true
 LEFT JOIN (
   SELECT r.customer_id,r.total_amount,r.status FROM %[1]s.processing_billing_runs r
   JOIN %[1]s.customer_settlement_batches s ON s.id=r.settlement_batch_id AND s.customer_id=r.customer_id
   WHERE r.run_kind<>'reversal' AND r.status IN ('confirmed','paid')
 ) b ON b.customer_id=c.id
 GROUP BY n.total,c.id,c.name,c.independent,c.purchased
 ORDER BY c.name,c.id`, r.schema), keyword, limit, (page-1)*limit)
	if err != nil {
		return result, err
	}
	type customer struct {
		app.ProcessingCustomerTotals
		independent, purchased bool
	}
	customers, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (customer, error) {
		var c customer
		err := row.Scan(&result.Total, &c.CustomerID, &c.CustomerName, &c.independent, &c.purchased, &c.UnpaidCents, &c.UnpaidCount, &c.PaidCents, &c.PaidCount)
		return c, err
	})
	if err != nil {
		return result, err
	}
	for _, c := range customers {
		if c.CustomerID == 0 {
			continue
		}
		if c.independent {
			items, err := r.UnbilledProcessingWork(ctx, tx, c.CustomerID, "", "")
			if err != nil {
				return result, err
			}
			addPendingProcessing(&c.ProcessingCustomerTotals, items)
		}
		if c.purchased {
			if err := r.addPurchasedWork(ctx, tx, &c.ProcessingCustomerTotals); err != nil {
				return result, err
			}
		}
		result.Rows = append(result.Rows, c.ProcessingCustomerTotals)
	}
	return result, nil
}

func addPendingProcessing(c *app.ProcessingCustomerTotals, items []UnbilledProcessingItem) {
	for _, item := range items {
		if item.NeedsReview {
			c.ReviewCount++
			continue
		}
		if len(item.Lines) == 0 {
			continue
		}
		c.PendingCount++
		for _, line := range item.Lines {
			c.PendingCents += int64(math.Round(line.Amount * 100))
		}
	}
}

// Only completed, unbilled production jobs count. Estimates on their parent
// sales lines are not charges, even if a different job is already completed.
func (r Repository) addPurchasedWork(ctx context.Context, tx pgx.Tx, c *app.ProcessingCustomerTotals) error {
	rows, err := tx.Query(ctx, fmt.Sprintf(`
 SELECT (a.quote->>'template_version_id')::bigint AS version,array_agg(DISTINCT w.id ORDER BY w.id)
 FROM %[1]s.order_purchase_processing a
 JOIN %[1]s.orders o ON o.id=a.order_id AND o.customer_id=a.customer_id AND NOT o.is_void
 JOIN %[1]s.order_items i ON i.id=a.source_item_id AND i.order_id=o.id
 JOIN %[1]s.order_purchase_processing_jobs j ON j.source_item_id=i.id AND j.completed
 JOIN %[1]s.work_orders w ON w.id=j.work_order_id AND w.status='completed'
 WHERE a.customer_id=$1 AND (a.quote->>'template_version_id')::bigint>0
 AND NOT EXISTS (SELECT 1 FROM %[1]s.processing_billing_work_orders b WHERE b.work_order_id=w.id AND b.run_kind='standard')
 GROUP BY 1`, r.schema), c.CustomerID)
	if err != nil {
		return err
	}
	type batch struct {
		version int64
		works   []int64
	}
	batches, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (batch, error) {
		var b batch
		err := row.Scan(&b.version, &b.works)
		return b, err
	})
	if err != nil {
		return err
	}
	for _, b := range batches {
		items, err := r.UnbilledPurchaseProcessingWork(ctx, tx, c.CustomerID, b.version, b.works)
		if err != nil {
			return err
		}
		addPendingProcessing(c, items)
	}
	return nil
}

func (r Repository) ProcessingBillingRunsPage(ctx context.Context, customerID int64, page, limit int) (app.ProcessingBillingPage[app.ProcessingBillingRun], error) {
	result := app.ProcessingBillingPage[app.ProcessingBillingRun]{Page: page, Limit: limit}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return result, err
	}
	defer tx.Rollback(ctx)
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %[1]s.processing_billing_runs r
 JOIN %[1]s.customer_settlement_batches s ON s.id=r.settlement_batch_id AND s.customer_id=r.customer_id
 WHERE r.customer_id=$1`, r.schema), customerID).Scan(&result.Total)
	if err != nil {
		return result, err
	}
	result.Rows, err = r.listProcessingBillingRuns(ctx, tx, app.ProcessingBillingRunsQuery{CustomerID: customerID, Limit: limit}, (page-1)*limit)
	return result, err
}
