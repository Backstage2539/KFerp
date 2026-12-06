package customerstock

import "fmt"

// OpenProcessingBatchHoldsSQL returns customer product quantities earmarked for
// a processing request but not yet handed to its production reservation. The
// handoff transfers the hold so both systems never count the same stock twice.
func OpenProcessingBatchHoldsSQL(schema string) string {
	return fmt.Sprintf(`WITH holds AS (
 SELECT h.stock_batch_id,h.warehouse,s.customer_id,s.supplier_product_id product_id,s.supplier_bom_spec_id bom_spec_id,
 sum(h.source_g)g,sum(h.source_units)n,array_agg(i.linked_work_order_id) consumer_works,array_agg(i.production_plan_id) consumer_plans
 FROM %[1]s.customer_processing_supply_batch_holds h JOIN %[1]s.customer_processing_supply_reservations s ON s.id=h.reservation_id AND s.status<>'released'
 JOIN %[1]s.processing_job_request_items i ON i.id=s.consumer_request_item_id AND i.status<>'cancelled'
 WHERE s.customer_id=$1 GROUP BY h.stock_batch_id,h.warehouse,s.customer_id,s.supplier_product_id,s.supplier_bom_spec_id)
 SELECT h.customer_id,h.product_id,h.bom_spec_id,h.stock_batch_id,h.warehouse,
 greatest(0,h.g-coalesce(assigned.g,0))::bigint held_g,greatest(0,h.n-coalesce(assigned.n,0))::bigint held_units
 FROM holds h LEFT JOIN LATERAL (SELECT SUM(b.reserved_g-b.returned_g)g,SUM(b.reserved_units-b.returned_units)n
 FROM %[1]s.work_order_material_reservation_batches b JOIN %[1]s.work_orders w ON w.id=b.work_order_id
 WHERE b.component_type='product' AND b.component_id=h.product_id AND b.component_bom_spec_id=h.bom_spec_id AND b.warehouse=h.warehouse AND b.owner_customer_id=h.customer_id
 AND (b.stock_batch_id=h.stock_batch_id OR h.stock_batch_id=0) AND (w.id=ANY(h.consumer_works) OR (w.production_plan_id>0 AND w.production_plan_id=ANY(h.consumer_plans))) AND b.status<>'released')assigned ON true`, schema)
}

// ProcessingSourceQuantitySQL converts one consumer reservation to the upstream
// inventory unit. Round each commitment to a weighable gram or a whole piece
// before combining orders or comparing it with measured receipts.
func ProcessingSourceQuantitySQL(alias, prefix, unitSQL string) string {
	// The caller supplies fixed SQL identifiers and a trusted inventory-unit expression.
	precision := "(CASE WHEN lower(trim(" + unitSQL + ")) IN ('kg','公斤','千克') THEN 1000::numeric ELSE 1::numeric END)"
	return fmt.Sprintf("(ceil(%[1]s.%[2]s_g * %[3]s / %[1]s.supplier_unit_factor) / %[3]s + %[1]s.%[2]s_units)", alias, prefix, precision)
}
