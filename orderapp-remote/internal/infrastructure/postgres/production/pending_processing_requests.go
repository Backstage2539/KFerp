package production

import (
	"context"
	"fmt"

	app "orderapp/internal/application/production"
)

// Keep the unassigned part of a dynamic request separate from selectable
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
		       (r.dynamic_plan #>> '{plan,pending_qty}')::float8,
		       COALESCE(NULLIF(r.dynamic_plan #>> '{plan,unit}', ''), i.inventory_unit),
		       to_char(r.created_at AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM-DD HH24:MI'),
		       jsonb_path_query_array(r.dynamic_plan, '$.plan.nodes[*] ? (@.shortage > 0)')
		FROM %[1]s.processing_job_requests r
		JOIN %[1]s.processing_job_request_items i ON i.request_id=r.id AND i.line_no=1
		JOIN %[1]s.customers c ON c.id=r.customer_id
		WHERE r.status='awaiting_materials' AND r.dynamic_parent_id=0
		  AND r.dynamic_plan @? 'strict $.plan.pending_qty ? (@ > 0)'
		  AND ($1::bigint=0 OR r.customer_id=$1)
		  AND ($2::text='' OR r.created_at >= (NULLIF($2,'')::date::timestamp AT TIME ZONE 'Asia/Shanghai'))
		  AND ($3::text='' OR r.created_at < ((NULLIF($3,'')::date+1)::timestamp AT TIME ZONE 'Asia/Shanghai'))
		ORDER BY r.created_at DESC, r.id DESC
	`, r.schema), query.CustomerID, query.From, query.To)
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
