package production

import (
	"context"
	"fmt"

	app "orderapp/internal/application/production"
)

// Keep the unassigned part of a processing order separate from selectable
// production demands. Released batches have their own demand and plan status.
func (r Repository) pendingProcessingRequests(ctx context.Context, query app.PlanSummaryQuery) ([]app.PendingProcessingRequest, error) {
	out := []app.PendingProcessingRequest{}
	if status := normalizeProductionDemandStatusFilter(query.DemandStatus); status != "" && status != "unplanned" {
		return out, nil
	}
	// Customer processing is optional in older production schemas.
	enabled, err := productionDemandColumnExists(ctx, r.pool, r.schema, "processing_job_requests", "dynamic_plan")
	if err != nil || !enabled {
		return out, err
	}
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT r.id, r.request_no, r.customer_id, c.name, i.product_name,
		       remaining.qty::float8,
		       COALESCE(NULLIF(r.dynamic_plan #>> '{plan,unit}', ''), i.inventory_unit),
		       to_char(r.created_at AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM-DD HH24:MI'),
		       jsonb_path_query_array(r.dynamic_plan, '$.plan.nodes[*] ? (@.shortage > 0)')
		FROM %[1]s.processing_job_requests r
		JOIN %[1]s.processing_job_request_items i ON i.request_id=r.id AND i.line_no=1
		JOIN %[1]s.customers c ON c.id=r.customer_id
		-- Match refreshDynamicProgress. A completed batch contributes only its
		-- accepted receipts. A batch in progress still covers its assigned qty.
		CROSS JOIN LATERAL (SELECT r.dynamic_plan->'plan' AS plan) state
		CROSS JOIN LATERAL (
		  SELECT CASE
		    WHEN jsonb_typeof(plan->'target_qty')='number' AND plan @? 'strict $.batches[0].id' THEN
		      round((plan->>'target_qty')::numeric - coalesce((plan->>'closed_qty')::numeric,0) - (
		        SELECT coalesce(sum(CASE WHEN wo.status='completed' THEN coalesce(receipt.actual_inbound_qty,0)
		                                 ELSE (b->>'qty')::numeric END),0)
		        FROM jsonb_array_elements(plan->'batches') b
		        LEFT JOIN %[1]s.processing_job_request_items i ON i.request_id=(b->>'id')::bigint AND i.line_no=1
		        LEFT JOIN %[1]s.work_orders wo ON wo.id=i.linked_work_order_id AND wo.status='completed'
		        %[2]s
		      ), CASE WHEN lower(plan->>'unit') IN ('kg','千克','公斤') THEN 3 ELSE 0 END)
		    WHEN r.status IN ('awaiting_materials','awaiting_schedule') AND jsonb_typeof(plan->'pending_qty')='number'
		      THEN (plan->>'pending_qty')::numeric
		  END AS qty
		) remaining
		WHERE r.status<>'cancelled' AND r.dynamic_parent_id=0 AND r.dynamic_plan->'plan' IS NOT NULL AND remaining.qty>0
		  AND ($1::bigint=0 OR r.customer_id=$1)
		  AND ($2::text='' OR r.created_at >= (NULLIF($2,'')::date::timestamp AT TIME ZONE 'Asia/Shanghai'))
		  AND ($3::text='' OR r.created_at < ((NULLIF($3,'')::date+1)::timestamp AT TIME ZONE 'Asia/Shanghai'))
		ORDER BY r.created_at DESC, r.id DESC
	`, r.schema, ProcessingReceiptJoinSQL(r.schema)), query.CustomerID, query.From, query.To)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var row app.PendingProcessingRequest
		if err = rows.Scan(&row.RequestID, &row.RequestNo, &row.CustomerID, &row.CustomerName,
			&row.ProductName, &row.PendingQty, &row.Unit, &row.CreatedAt, &row.Shortages); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// ProcessingReceiptJoinSQL uses the same owner, warehouse, specification,
// quality and posted-entry rules in the production list and order details.
// The caller provides request alias r and request-item alias i.
func ProcessingReceiptJoinSQL(schema string) string {
	return fmt.Sprintf(`
		LEFT JOIN LATERAL (
			SELECT SUM(CASE WHEN si.qty_units<>0 THEN si.qty_units::numeric
			                    WHEN lower(i.inventory_unit) IN ('kg','千克','公斤') THEN si.qty_g::numeric/1000
                                WHEN lower(i.inventory_unit) IN ('g','克') THEN si.qty_g
                                WHEN si.spec_g>0 THEN si.qty_g::numeric/si.spec_g ELSE 0 END) AS actual_inbound_qty,
			       MAX(COALESCE(se.submitted_at,se.created_at)) AS completed_at
			FROM %[1]s.stock_entries se
			JOIN %[1]s.stock_entry_items si ON si.stock_entry_id=se.id
			WHERE se.work_order_id=i.linked_work_order_id AND se.status='submitted'
			  AND (se.purpose='manufacture' OR (se.entry_type='finished_receipt' AND se.source_type='work_order_complete') OR (se.entry_type='finished_receipt' AND se.source_type IN('operation_completion','operation_correction')))
			  AND COALESCE(se.is_return,false)=false
			  AND si.item_type='finished_product'
			  AND si.product_id=i.product_id AND si.owner_customer_id=r.customer_id
			  AND (i.target_warehouse='' OR si.to_warehouse=i.target_warehouse)
			  AND ((i.bom_spec_id>0 AND si.bom_spec_id=i.bom_spec_id) OR (i.bom_spec_id=0 AND si.spec_g=i.spec_g))
			  AND EXISTS (
			    SELECT 1 FROM %[1]s.stock_batches finished_batch
			    WHERE finished_batch.item_type='finished_product' AND finished_batch.item_id=si.product_id
			      AND finished_batch.owner_customer_id=si.owner_customer_id AND finished_batch.batch_code=si.batch_code
			      AND COALESCE(finished_batch.quality_status,'unchecked') NOT IN ('hold','reject')
			  )
		) receipt ON true`, schema)
}
