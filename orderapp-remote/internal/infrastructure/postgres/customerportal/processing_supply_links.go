package customerportal

import (
	"context"
	"fmt"
	app "orderapp/internal/application/customerportal"
	"orderapp/internal/infrastructure/postgres/customerstock"
)

// Both sides of a customer commitment see the same named orders and measured
// quantities. A warehouse-backed projection may have no supplier request.
func (r Repository) attachProcessingSupplyLinks(ctx context.Context, customerID int64, requestIDs []int64, items map[int64][]app.ProcessingRequestItem) error {
	if !portalRelationExists(ctx, r.pool, r.schema+".customer_processing_supply_reservations") {
		return nil
	}
	planRefs := "'[]'::jsonb"
	if portalRelationExists(ctx, r.pool, r.schema+".production_replenishment_plan_links") {
		planRefs = fmt.Sprintf(`(SELECT COALESCE(jsonb_agg(jsonb_build_object('plan_no',plan.plan_no,'status',plan.status) ORDER BY plan.id),'[]'::jsonb)
		 FROM %[1]s.production_replenishment_plan_links link JOIN %[1]s.production_plans plan ON plan.id=link.production_plan_id
		 WHERE v.component_type='material' AND link.material_id=v.component_id AND link.consumer_work_order_id=ci.linked_work_order_id
		   AND link.owner_customer_id=$1 AND plan.customer_id=$1 AND (v.shortfall_g>0 OR v.shortfall_units>0))`, r.schema)
	}
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`SELECT v.id,coalesce(si.id,0),ci.id,coalesce(sr.request_no,''),cr.request_no,v.source_warehouse,coalesce(nullif(wh.name,v.source_warehouse),''),
 coalesce(m.name,p.name,''),CASE WHEN v.required_g>0 THEN 'kg' ELSE coalesce(s.inventory_unit,m.unit,'件') END,
 CASE WHEN v.required_g>0 THEN v.required_g/1000.0 ELSE v.required_units END::float8,
 CASE WHEN v.required_g>0 THEN v.converted_g/1000.0 ELSE v.converted_units END::float8,
 CASE WHEN v.required_g>0 THEN v.shortfall_g/1000.0 ELSE v.shortfall_units END::float8,
 CASE WHEN v.status IN ('reserved','partially_converted') AND coalesce(sw.status,'') NOT IN ('completed','stopped','cancelled') THEN greatest(0,`+customerstock.ProcessingSourceQuantitySQL("v", "required", "si.inventory_unit")+`-v.source_received_qty) ELSE 0 END::float8,v.status,%[2]s
 FROM %[1]s.customer_processing_supply_reservations v
 LEFT JOIN %[1]s.warehouses wh ON wh.code=v.source_warehouse AND wh.customer_id=$1 AND wh.active
 JOIN %[1]s.processing_job_request_items ci ON ci.id=v.consumer_request_item_id JOIN %[1]s.processing_job_requests cr ON cr.id=ci.request_id AND cr.customer_id=$1
 LEFT JOIN %[1]s.processing_job_request_items si ON si.id=v.supplier_request_item_id LEFT JOIN %[1]s.processing_job_requests sr ON sr.id=si.request_id AND sr.customer_id=$1
 LEFT JOIN %[1]s.work_orders sw ON sw.id=si.linked_work_order_id
 LEFT JOIN %[1]s.materials m ON v.component_type='material' AND m.id=v.component_id
 LEFT JOIN %[1]s.products p ON v.component_type='finished_product' AND p.id=v.component_id
 LEFT JOIN %[1]s.production_bom_specs s ON s.id=v.component_bom_spec_id
 WHERE v.customer_id=$1 AND (si.id IS NULL OR sr.id IS NOT NULL) AND (ci.request_id=ANY($2::bigint[]) OR si.request_id=ANY($2::bigint[]))
 ORDER BY v.id`, r.schema, planRefs), customerID, requestIDs)
	if err != nil {
		return err
	}
	defer rows.Close()
	byID := map[int64]*app.ProcessingRequestItem{}
	for _, group := range items {
		for i := range group {
			byID[group[i].ID] = &group[i]
		}
	}
	for rows.Next() {
		var r app.ProcessingSupplyLink
		var supply, consumer int64
		var outstanding float64
		if err = rows.Scan(&r.ID, &supply, &consumer, &r.SourceRequestNo, &r.ConsumerRequestNo, &r.SourceWarehouse, &r.SourceWarehouseName, &r.ComponentName, &r.Unit, &r.Required, &r.Converted, &r.Shortfall, &outstanding, &r.Status, &r.ReplenishmentPlans); err != nil {
			return err
		}
		if row := byID[supply]; row != nil {
			row.SupplyReservedQty += outstanding
			row.SupplyLinks = append(row.SupplyLinks, r)
		}
		if row := byID[consumer]; row != nil {
			row.SupplyLinks = append(row.SupplyLinks, r)
		}
	}
	return rows.Err()
}
