package sales

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/sales"
)

// A purchased ingredient already has a sales receivable. Only the contracted
// drip operation and separately priced factory consumables enter the bill.
func (r Repository) purchaseProcessingBillingTx(ctx context.Context, tx pgx.Tx, customer, work, version int64, rules []app.OutsourceTemplateRule, change processingOverride) (app.ProcessingBillingMetrics, []app.ProcessingBillingLine, float64, bool, error) {
	var m app.ProcessingBillingMetrics
	if !relationExistsTx(ctx, tx, r.schema+".order_purchase_processing_jobs") {
		return m, nil, 0, false, nil
	}
	var q app.PurchaseProcessingQuote
	var qualified int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT a.quote,j.qualified_units,w.work_order_no,w.product_name,to_char(w.completed_at,'YYYY-MM-DD HH24:MI')
 FROM %[1]s.order_purchase_processing_jobs j JOIN %[1]s.order_purchase_processing a USING(source_item_id) JOIN %[1]s.work_orders w ON w.id=j.work_order_id
 JOIN %[1]s.orders o ON o.id=a.order_id AND o.customer_id=a.customer_id AND NOT o.is_void
 WHERE w.id=$1 AND a.customer_id=$2 AND COALESCE((to_jsonb(w)->>'customer_id')::bigint,0) IN(0,$2) AND j.completed AND w.status='completed'`, r.schema), work, customer).Scan(&q, &qualified, &m.WorkOrderNo, &m.ProductName, &m.CompletedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, nil, 0, false, nil
	}
	if err != nil {
		return m, nil, 0, true, err
	}
	if version != q.TemplateVersionID && (change.SourceVersion != q.TemplateVersionID || change.Version != version) {
		return m, nil, 0, true, fmt.Errorf("请使用订单锁定的加工费用模板版本")
	}
	m.WorkOrderID = work
	m.InventoryUnit = "袋"
	m.GramsPerUnit = float64(q.Route.DripGrams)
	m.ActualUnits = float64(qualified)
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT i.material_id,sum(CASE WHEN e.is_return THEN -i.qty_g ELSE i.qty_g END)::bigint,sum(CASE WHEN e.is_return THEN -i.qty_units ELSE i.qty_units END)::bigint
 FROM %[1]s.stock_entries e JOIN %[1]s.stock_entry_items i ON i.stock_entry_id=e.id
 WHERE e.work_order_id=$1 AND e.status='submitted' AND e.purpose='material_consumption_for_manufacture' AND i.item_type='material' AND i.owner_customer_id=0 GROUP BY i.material_id`, r.schema), work)
	if err != nil {
		return m, nil, 0, true, err
	}
	defer rows.Close()
	m.FactoryMaterialNet = map[int64]app.ProcessingMaterialMeasure{}
	for rows.Next() {
		var id int64
		var n app.ProcessingMaterialMeasure
		if err = rows.Scan(&id, &n.Grams, &n.Units); err != nil {
			return m, nil, 0, true, err
		}
		m.FactoryMaterialNet[id] = n
	}
	if err = rows.Err(); err != nil {
		return m, nil, 0, true, err
	}
	lines, total, err := q.Route.ProcessingCharges(qualified, rules, m.FactoryMaterialNet)
	if err == nil && app.DynamicProcessingEnabled(rules) {
		if version != q.TemplateVersionID {
			q.FeeLines, _, err = q.Route.ProcessingCharges(q.Bags, rules, nil)
			if err != nil {
				return m, nil, 0, true, err
			}
		}
		total = app.ApplyProcessingLocks(lines, q.FeeLines)
	}
	for i := range lines {
		lines[i].WorkOrderID = work
		lines[i].WorkOrderNo = m.WorkOrderNo
	}
	return m, lines, total, true, err
}
