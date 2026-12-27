package sales

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/sales"
	pg "orderapp/internal/infrastructure/postgres"
	review "orderapp/internal/infrastructure/postgres/orderreview"
	"strconv"
	"strings"
)

const financeStatusSQL = `CASE WHEN m.status IN ('closed','adjusted') THEN 'closed' WHEN o.finance_actual_cents IS NOT NULL THEN 'confirmed' ELSE 'pending' END`
const reviewJoins = `
 LEFT JOIN %[1]s.finance_monthly_reports m ON m.month=to_char(o.order_date,'YYYY-MM')
 LEFT JOIN %[1]s.order_finance_corrections corr ON corr.order_id=o.id AND corr.status='pending'
 LEFT JOIN LATERAL (SELECT actor,confirmed_at FROM %[1]s.order_finance_reviews f WHERE f.order_id=o.id ORDER BY f.id DESC LIMIT 1) chk ON true`
const reviewJSON = `jsonb_build_object('status',` + financeStatusSQL + `,'actual_cents',o.finance_actual_cents,
 'confirmed_by',coalesce(chk.actor,''),'confirmed_at',coalesce(to_char(chk.confirmed_at,'YYYY-MM-DD HH24:MI:SS'),''),
 'correction_id',coalesce(corr.id,0),'adjusted',EXISTS(SELECT 1 FROM %[1]s.order_finance_corrections ac WHERE ac.order_id=o.id AND ac.status='adjusted'),
 'edit_followup_count',(SELECT count(*) FROM %[1]s.order_edit_followups t WHERE t.order_id=o.id AND t.resolved_at IS NULL))`

func (r Repository) financeStates(ctx context.Context, ids []int64) (map[int64]*app.OrderFinanceState, error) {
	out := make(map[int64]*app.OrderFinanceState)
	if len(ids) == 0 {
		return out, nil
	}
	if ok, err := review.Enabled(ctx, r.pool, r.schema); !ok || err != nil {
		return out, err
	}
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`SELECT o.id,`+reviewJSON+` FROM %[1]s.orders o `+reviewJoins+` WHERE o.id=ANY($1)`, r.schema), ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var v app.OrderFinanceState
		if err = rows.Scan(&id, &v); err != nil {
			return nil, err
		}
		out[id] = &v
	}
	return out, rows.Err()
}
func financeDisplay(f *app.OrderFinanceState, total string, paid, due *string) {
	if f == nil {
		return
	}
	if f.ActualCents == nil {
		*paid = ""
		*due = ""
		return
	}
	v, _ := strconv.ParseFloat(total, 64)
	*paid = fmt.Sprintf("%.2f", float64(*f.ActualCents)/100)
	*due = fmt.Sprintf("%.2f", max(0, v-float64(*f.ActualCents)/100))
}

func (r Repository) loadOrderReview(ctx context.Context, d *app.OrderEditData) error {
	states, err := r.financeStates(ctx, []int64{d.ID})
	if err != nil {
		return err
	}
	f := states[d.ID]
	if f == nil {
		return nil
	}
	d.FinanceReview = f
	state, err := loadOrderEditState(ctx, r.pool, r.schema, d.ID, false)
	if err != nil {
		return err
	}
	f.FulfillmentStarted = state.HasProductionPlan || state.HasProduceBatch || state.HasWorkOrder || state.HasShipment || state.HasStockAllocation || state.HasStockDeduction || hasRecordedShipment(state)
	if f.EditFollowupCount == 0 {
		return nil
	}
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`SELECT id,summary,actor,to_char(created_at,'YYYY-MM-DD HH24:MI:SS') FROM %s.order_edit_followups WHERE order_id=$1 AND resolved_at IS NULL ORDER BY id DESC`, r.schema), d.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var v app.OrderEditFollowup
		if err = rows.Scan(&v.ID, &v.Summary, &v.Actor, &v.CreatedAt); err != nil {
			return err
		}
		d.EditFollowups = append(d.EditFollowups, v)
	}
	return rows.Err()
}
func (r Repository) ResolveEditFollowup(ctx context.Context, orderID, id int64, resolution, actor string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	result, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.order_edit_followups SET resolved_by=$3,resolution=$4,resolved_at=now() WHERE order_id=$1 AND id=$2 AND resolved_at IS NULL`, r.schema), orderID, id, actor, resolution)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return fmt.Errorf("待办不存在或已处理")
	}
	if err = pg.AuditInsertTx(ctx, tx, r.schema, actor, "order_edit_followup", &id, "resolve", nil, nil, &resolution, pg.AuditMeta{"order_id": orderID}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// The review token also covers receipt allocations. A newly posted or reversed
// receipt invalidates the finance screen even if the order itself did not change.
const financeJoins = `
 LEFT JOIN %[1]s.customers c ON c.id=o.customer_id
 LEFT JOIN %[1]s.pay_statuses ps ON ps.id=o.pay_status_id
 LEFT JOIN %[1]s.sales_order_assets v ON v.id=o.payment_voucher_asset_id AND v.kind='payment_voucher'
 LEFT JOIN LATERAL (
   SELECT jsonb_agg(to_jsonb(i) ORDER BY i.id) AS raw,
     jsonb_agg(jsonb_build_object('name',i.item_name,'spec',i.spec,'unit',i.unit,'qty',i.qty,'unit_price_cents',round(i.unit_price*100)::bigint) ORDER BY i.id) FILTER(WHERE coalesce((to_jsonb(i)->>'line_no')::int,1)>=0) AS items
   FROM %[1]s.order_items i WHERE i.order_id=o.id
 ) lines ON true
 LEFT JOIN LATERAL (
   SELECT count(*) as n, sum(link.amount) AS amount,
    jsonb_agg(jsonb_build_object('id',rr.id,'receipt_no',rr.receipt_no,'receipt_date',rr.receipt_date,'payment_method',rr.payment_method,'amount_cents',link.amount,
        'payment_voucher_url',CASE WHEN COALESCE(rv.object_key,'')<>'' THEN '/assets/'||rv.object_key ELSE '' END) ORDER BY rr.id) AS details
   FROM (
     SELECT cr.id, sum((a->>'amount_cents')::bigint) AS amount
     FROM %[1]s.cash_receipts cr CROSS JOIN LATERAL jsonb_array_elements(cr.allocations) a
     WHERE cr.reversed_at IS NULL AND cr.allocations @> jsonb_build_array(jsonb_build_object('order_id',o.id)) AND a->>'order_id'=o.id::text GROUP BY cr.id
     UNION ALL
     SELECT cr.id,sum(pa.amount_cents)
     FROM %[1]s.customer_settlement_lines l JOIN %[1]s.customer_settlement_payment_line_allocations pa ON pa.line_id=l.id
     JOIN %[1]s.cash_receipts cr ON cr.source_type='billing_payment' AND cr.source_id=pa.payment_id AND cr.reversed_at IS NULL
     WHERE l.source_type='order' AND l.source_id=o.id GROUP BY cr.id
   ) link JOIN %[1]s.cash_receipts rr ON rr.id=link.id
   LEFT JOIN %[1]s.sales_order_assets rv ON rv.id=(to_jsonb(rr)->>'voucher_asset_id')::bigint AND rv.kind='payment_voucher'
 ) rc ON true`
const financeToken = `md5(to_jsonb(o)::text||'|'||coalesce(lines.raw::text,'[]')||'|'||coalesce(rc.details::text,'[]')||'|'||coalesce(chk.confirmed_at::text,'')||'|'||coalesce(corr.id,0)::text||'|'||` + financeStatusSQL + `)`
const financeAmount = `(round(100*CASE WHEN coalesce(o.grand_total,0)<>0 OR coalesce(o.discount_amount,0)<>0 OR coalesce(o.shipping_amount,0)<>0 OR coalesce(o.rounding_amount,0)<>0 THEN coalesce(o.grand_total,0) ELSE coalesce(o.total_amount,0) END)::bigint-coalesce(o.resolution_credit_cents,0))`
const reviewItem = `jsonb_build_object('order_id',o.id,'order_no',o.order_no,'order_date',to_char(o.order_date,'YYYY-MM-DD'),'customer',coalesce(c.name,''),
 'edit_revision',` + financeToken + `,'receivable_cents',` + financeAmount + `,'pay_status',ps.name,'payment_method',o.payment_method,
 'voucher_url',CASE WHEN coalesce(v.object_key,'')<>'' THEN '/assets/'||v.object_key ELSE '' END,
 'receipt_cents',rc.amount,'receipt_count',rc.n,'receipts',coalesce(rc.details,'[]'::jsonb),'finance_review',` + reviewJSON + `,'items',coalesce(lines.items,'[]'::jsonb),
 'shipping_cents',round(o.shipping_amount*100)::bigint,'discount_cents',round(o.discount_amount*100)::bigint,'other_fee_cents',round(o.other_fee*100)::bigint,'notes',o.notes,
 'fulfillment_notice',coalesce((select string_agg(t.summary,'；' ORDER BY t.id) from %[1]s.order_edit_followups t where t.order_id=o.id and t.resolved_at is null),''),
 'correction',CASE WHEN corr.id IS NULL THEN NULL ELSE jsonb_build_object('id',corr.id,'actor',corr.actor,'created_at',to_char(corr.created_at,'YYYY-MM-DD HH24:MI:SS'),'changes',corr.changes,'proposed_cents',corr.proposed_cents,'proposed_voucher_url',coalesce(corr.proposed_snapshot->>'凭证链接','')) END)`

func (r Repository) ListOrderFinanceReviews(ctx context.Context, f app.OrderFinanceFilter) (app.OrderFinancePage, error) {
	out := app.OrderFinancePage{Page: f.Page, PageSize: f.PageSize, Items: []json.RawMessage{}}
	args := []any{f.Month, f.Status, f.PageSize, (f.Page - 1) * f.PageSize}
	keyword, args := orderKeywordSQL(r.schema, strings.TrimSpace(f.Q), financeOrders, args)
	// Materialize only the page before expanding line detail or looking up credentials.
	sql := fmt.Sprintf(`WITH scope AS MATERIALIZED (
  SELECT o.id,o.order_date,`+financeStatusSQL+` AS stage, corr.id IS NOT NULL AS applying
  FROM %[1]s.orders o LEFT JOIN %[1]s.customers c ON c.id=o.customer_id
  LEFT JOIN %[1]s.finance_monthly_reports m ON m.month=to_char(o.order_date,'YYYY-MM')
  LEFT JOIN %[1]s.order_finance_corrections corr ON corr.order_id=o.id AND corr.status='pending'
  WHERE `+review.Eligible+` AND ($1='' OR to_char(o.order_date,'YYYY-MM')=$1)
  AND %[2]s
 ), filtered AS MATERIALIZED(SELECT * FROM scope WHERE $2 IN ('','all') OR stage=$2 OR ($2 IN ('correction','pending') AND applying)),
 page AS (SELECT id FROM filtered ORDER BY applying DESC,order_date DESC,id DESC LIMIT $3 OFFSET $4)
 SELECT (SELECT count(*) FROM filtered),(SELECT count(*) FROM scope WHERE stage='pending' OR applying),
 coalesce(jsonb_agg(`+reviewItem+` ORDER BY corr.id IS NOT NULL DESC,o.order_date DESC,o.id DESC),'[]'::jsonb)
 FROM page JOIN %[1]s.orders o ON o.id=page.id `+reviewJoins+financeJoins, r.schema, keyword)
	err := r.pool.QueryRow(ctx, sql, args...).Scan(&out.Total, &out.PendingCount, &out.Items)
	return out, err
}
func (r Repository) lockedFinanceRow(ctx context.Context, tx pgx.Tx, id int64) (string, int64, app.OrderFinanceState, error) {
	var token string
	var amount int64
	var state app.OrderFinanceState
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT `+financeToken+`,`+financeAmount+`,`+reviewJSON+` FROM %[1]s.orders o `+reviewJoins+financeJoins+` WHERE o.id=$1 AND `+review.Eligible+` FOR UPDATE OF o`, r.schema), id).Scan(&token, &amount, &state)
	return token, amount, state, err
}
