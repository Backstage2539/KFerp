package stock

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/stock"
)

// Follow actual posted lot allocations, including split batches and partial reports.
func (r Repository) customerOperationLineage(ctx context.Context, code string) ([]app.OperationBatchOrigin, error) {
	var enabled bool
	if err := r.pool.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL AND to_regclass($2) IS NOT NULL", r.schema+".customer_green_receipts", r.schema+".production_started_input_component_allocations").Scan(&enabled); err != nil || !enabled {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`WITH RECURSIVE lots(parent,code) AS (
 SELECT ''::text,b.batch_code FROM %[1]s.stock_batches b WHERE b.batch_code=$1 AND b.owner_customer_id>0 AND b.source_doc_type IN('production_operation_event','operation_completion','retained_green_sale','stock_entry_item')
 UNION
 SELECT parent.code,coalesce(m.batch_code,product.batch_code) FROM lots parent
 JOIN %[1]s.stock_batches produced ON produced.batch_code=parent.code AND produced.source_doc_type IN('production_operation_event','operation_completion')
 JOIN %[1]s.production_started_input_component_allocations used ON used.event_id=produced.source_doc_id AND used.qty>0
 JOIN %[1]s.production_started_input_components c ON c.id=used.component_id
 LEFT JOIN %[1]s.material_batches m ON m.id=c.material_batch_id AND m.owner_customer_id=c.owner_customer_id
 LEFT JOIN %[1]s.stock_batches product ON product.id=c.stock_batch_id AND product.owner_customer_id=c.owner_customer_id
 WHERE coalesce(m.batch_code,product.batch_code) IS NOT NULL
 )
 SELECT l.parent,l.code,coalesce(nullif(b.item_name,''),nullif(mb.material_name,''),m.name,''),coalesce(cust.name,'工厂'),CASE WHEN evt.id IS NOT NULL THEN '生产工单' WHEN gr.id IS NOT NULL THEN '留厂购豆' WHEN doc.purpose='customer_receipt' THEN '客户来料' WHEN doc.id IS NOT NULL THEN '库存单' ELSE '库存批次' END,
 coalesce(wo.work_order_no,o.order_no,doc.entry_no,'')
 FROM lots l LEFT JOIN %[1]s.stock_batches b ON b.batch_code=l.code
 LEFT JOIN %[1]s.material_batches mb ON mb.batch_code=l.code
 LEFT JOIN %[1]s.materials m ON m.id=mb.material_id
 LEFT JOIN %[1]s.customers cust ON cust.id=coalesce(b.owner_customer_id,mb.owner_customer_id)
 LEFT JOIN %[1]s.production_operation_events evt ON evt.id=b.source_doc_id AND b.source_doc_type IN('production_operation_event','operation_completion')
 LEFT JOIN %[1]s.work_orders wo ON wo.id=evt.work_order_id
 LEFT JOIN %[1]s.customer_green_receipts gr ON gr.id=b.source_doc_id AND b.source_doc_type='retained_green_sale'
 LEFT JOIN %[1]s.customer_stock_entitlements e ON e.id=gr.entitlement_id
 LEFT JOIN %[1]s.orders o ON o.id=e.source_order_id
 LEFT JOIN %[1]s.stock_entry_items si ON si.id=b.source_doc_id AND b.source_doc_type='stock_entry_item'
 LEFT JOIN %[1]s.stock_entries doc ON doc.id=si.stock_entry_id ORDER BY l.parent,l.code`, r.schema), code)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[app.OperationBatchOrigin])
}
