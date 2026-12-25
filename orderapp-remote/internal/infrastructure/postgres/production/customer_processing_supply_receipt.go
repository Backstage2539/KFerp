package production

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"orderapp/internal/domain/inventory"
	infra "orderapp/internal/infrastructure/postgres"
	"orderapp/internal/infrastructure/postgres/customerstock"
)

// RecordCustomerProcessingSupplyBatchTx moves only actually received upstream
// stock to the customer commitment. Milling still requires a separate receipt.
func RecordCustomerProcessingSupplyBatchTx(ctx context.Context, tx pgx.Tx, schema string, workID, batchID, ownerID int64, warehouse string) error {
	return recordCustomerProcessingSupplyBeforeTx(ctx, tx, schema, workID, batchID, ownerID, warehouse, nil)
}

func recordCustomerProcessingSupplyBeforeTx(ctx context.Context, tx pgx.Tx, schema string, workID, batchID, ownerID int64, warehouse string, cutoff *time.Time) error {
	if ownerID <= 0 || workID <= 0 {
		return nil
	}
	has, err := schemaColumnExistsTx(ctx, tx, schema, "customer_processing_supply_reservations", "source_received_qty")
	if err != nil || !has {
		return err
	}
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", fmt.Sprintf("mini-direct-ship:%d", ownerID)); err != nil {
		return err
	}
	var supplier, grams, units int64
	var unit string
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT i.id,i.inventory_unit,
 greatest(0,b.qty_g-coalesce(used.g,0)-coalesce(sales.g,0)),greatest(0,b.qty_units-coalesce(used.n,0)-coalesce(sales.n,0))
 FROM %[1]s.processing_job_request_items i JOIN %[1]s.processing_job_requests r ON r.id=i.request_id AND r.customer_id=$3
 JOIN %[1]s.stock_batches b ON b.id=$2 AND b.item_type='finished_product' AND b.item_id=i.product_id AND b.bom_spec_id=i.bom_spec_id AND b.owner_customer_id=r.customer_id
 AND (COALESCE((to_jsonb(i)->>'bom_variant_id')::bigint,0)=0 OR (to_jsonb(b)->>'bom_variant_id')::bigint=(to_jsonb(i)->>'bom_variant_id')::bigint)
 LEFT JOIN LATERAL(SELECT sum(source_g)g,sum(source_units)n FROM %[1]s.customer_processing_supply_batch_holds h WHERE h.stock_batch_id=b.id)used ON true
 LEFT JOIN LATERAL(SELECT sum(allocated_g)g,sum(allocated_units)n FROM %[1]s.order_stock_batch_allocations a WHERE a.batch_id=b.id)sales ON true
 WHERE i.linked_work_order_id=$1 AND i.target_warehouse=$4 AND i.status<>'cancelled' AND COALESCE(b.quality_status,'unchecked') NOT IN ('hold','reject') FOR UPDATE OF i,b`, schema), workID, batchID, ownerID, warehouse).Scan(&supplier, &unit, &grams, &units)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT id,component_type,(`+customerstock.ProcessingSourceQuantitySQL("s", "required", "$4::text")+`-source_received_qty)::float8 FROM %s.customer_processing_supply_reservations s WHERE supplier_request_item_id=$1 AND customer_id=$2 AND status IN ('reserved','partially_converted') AND ($3::timestamptz IS NULL OR created_at<=$3) ORDER BY created_at,id FOR UPDATE`, schema), supplier, ownerID, cutoff, unit)
	if err != nil {
		return err
	}
	type claim struct {
		id   int64
		kind string
		need float64
	}
	claims, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (claim, error) {
		var c claim
		e := row.Scan(&c.id, &c.kind, &c.need)
		return c, e
	})
	if err != nil {
		return err
	}
	sourceFactor := float64(inventory.BulkWeightUnitGrams(unit))
	for _, c := range claims {
		need := math.Max(0, c.need)
		var addG, addN int64
		var qty float64
		if sourceFactor > 0 {
			addG = minInt64(grams, int64(math.Ceil(need*sourceFactor-1e-8)))
			qty = float64(addG) / sourceFactor
		} else {
			addN = minInt64(units, int64(math.Ceil(need-1e-8)))
			qty = float64(addN)
		}
		if addG <= 0 && addN <= 0 {
			continue
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s.customer_processing_supply_batch_holds(reservation_id,stock_batch_id,warehouse,source_g,source_units)VALUES($1,$2,$3,$4,$5)
     ON CONFLICT(reservation_id,stock_batch_id) DO UPDATE SET source_g=customer_processing_supply_batch_holds.source_g+EXCLUDED.source_g,source_units=customer_processing_supply_batch_holds.source_units+EXCLUDED.source_units`, schema), c.id, batchID, warehouse, addG, addN); err != nil {
			return err
		}
		convertedG, convertedN := int64(0), int64(0)
		if c.kind == "finished_product" {
			convertedG = addG
			convertedN = addN
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_processing_supply_reservations SET source_received_qty=source_received_qty+$2,converted_g=least(required_g,converted_g+$3),converted_units=least(required_units,converted_units+$4),status=CASE WHEN component_type='finished_product' AND converted_g+$3>=required_g AND converted_units+$4>=required_units THEN 'converted' ELSE 'partially_converted' END WHERE id=$1`, schema), c.id, qty, convertedG, convertedN); err != nil {
			return err
		}
		grams -= addG
		units -= addN
	}
	return nil
}

// A material becomes real only after the manufacturing receipt and the
// corresponding dependency have delivered a measured batch to the consumer.
func refreshCustomerProcessingMaterialSupplyTx(ctx context.Context, tx pgx.Tx, schema string, workID int64, closed bool) error {
	has, err := schemaColumnExistsTx(ctx, tx, schema, "customer_processing_supply_reservations", "source_received_qty")
	if err != nil || !has {
		return err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`WITH actual AS (
 SELECT i.id consumer,d.component_id,sum(d.delivered_g) g,sum(d.delivered_units)n
 FROM %[1]s.work_order_dependencies d JOIN %[1]s.processing_job_request_items i ON i.linked_work_order_id=d.work_order_id
 JOIN %[1]s.processing_job_requests request ON request.id=i.request_id JOIN %[1]s.work_orders w ON w.id=d.depends_on_work_order_id AND w.customer_id=request.customer_id AND w.output_type='material' AND w.output_material_id=d.component_id
 WHERE d.component_type='material' AND EXISTS(SELECT 1 FROM %[1]s.work_order_dependencies same WHERE same.depends_on_work_order_id=$1 AND same.work_order_id=i.linked_work_order_id AND same.component_id=d.component_id)
 GROUP BY i.id,d.component_id
 ), credits AS (
 SELECT s.id, s.required_g,s.required_units,
 least(s.required_g,greatest(0,a.g-coalesce(sum(s.required_g) OVER (PARTITION BY a.consumer,a.component_id ORDER BY s.created_at,s.id ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING),0)))::bigint g,
 least(s.required_units,greatest(0,a.n-coalesce(sum(s.required_units) OVER (PARTITION BY a.consumer,a.component_id ORDER BY s.created_at,s.id ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING),0)))::bigint n
 FROM actual a JOIN %[1]s.customer_processing_supply_reservations s ON s.consumer_request_item_id=a.consumer AND s.component_type='material' AND s.component_id=a.component_id AND s.status<>'released'
 ),settled AS (SELECT c.*, $2::boolean AND NOT EXISTS(SELECT 1 FROM %[1]s.customer_processing_supply_reservations s JOIN %[1]s.processing_job_request_items i ON i.id=s.consumer_request_item_id JOIN %[1]s.work_order_dependencies d ON d.work_order_id=i.linked_work_order_id AND d.component_type='material' AND d.component_id=s.component_id JOIN %[1]s.work_orders w ON w.id=d.depends_on_work_order_id WHERE s.id=c.id AND w.id<>$1 AND w.status NOT IN ('completed','cancelled','stopped')) final FROM credits c)
 UPDATE %[1]s.customer_processing_supply_reservations s SET converted_g=c.g,converted_units=c.n,shortfall_g=CASE WHEN c.final OR s.shortfall_g>0 THEN c.required_g-c.g ELSE s.shortfall_g END,shortfall_units=CASE WHEN c.final OR s.shortfall_units>0 THEN c.required_units-c.n ELSE s.shortfall_units END,
 status=CASE WHEN c.g=c.required_g AND c.n=c.required_units THEN 'converted' WHEN c.final THEN 'shortfall' WHEN c.g>0 OR c.n>0 THEN 'partially_converted' ELSE s.status END FROM settled c WHERE s.id=c.id`, schema), workID, closed)
	return err
}
func closeCustomerProcessingSupplyTx(ctx context.Context, tx pgx.Tx, schema string, workID int64, operators ...string) error {
	has, err := schemaColumnExistsTx(ctx, tx, schema, "customer_processing_supply_reservations", "source_received_qty")
	if err != nil || !has {
		return err
	}
	if err = refreshRoastActualsTx(ctx, tx, schema, workID, true); err != nil {
		return err
	}
	if err = refreshCustomerProcessingMaterialSupplyTx(ctx, tx, schema, workID, true); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.customer_processing_supply_reservations s
 SET shortfall_g=greatest(0,required_g-floor(source_received_qty*supplier_unit_factor)::bigint),shortfall_units=greatest(0,required_units-floor(source_received_qty)::bigint),
 status=CASE WHEN component_type='finished_product' OR source_received_qty=0 THEN 'shortfall' ELSE 'partially_converted' END
 FROM %[1]s.processing_job_request_items i WHERE i.id=s.supplier_request_item_id AND i.linked_work_order_id=$1 AND s.status IN('reserved','partially_converted') AND source_received_qty<`+customerstock.ProcessingSourceQuantitySQL("s", "required", "to_jsonb(i)->>'inventory_unit'")+``, schema), workID)
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`UPDATE %[1]s.customer_processing_supply_reservations s SET reported_shortfall_g=s.shortfall_g,reported_shortfall_units=s.shortfall_units
 FROM %[1]s.processing_job_request_items i WHERE i.id=s.consumer_request_item_id AND (s.reported_shortfall_g<>s.shortfall_g OR s.reported_shortfall_units<>s.shortfall_units)
 AND (EXISTS(SELECT 1 FROM %[1]s.work_order_dependencies d WHERE d.work_order_id=i.linked_work_order_id AND d.depends_on_work_order_id=$1 AND d.component_id=s.component_id)
 OR EXISTS(SELECT 1 FROM %[1]s.processing_job_request_items source WHERE source.id=s.supplier_request_item_id AND source.linked_work_order_id=$1))
 RETURNING s.id,s.customer_id,i.request_id,i.id,s.shortfall_g,s.shortfall_units`, schema), workID)
	if err != nil {
		return err
	}
	type gap struct{ id, customer, request, item, g, n int64 }
	gaps, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (gap, error) {
		var v gap
		e := row.Scan(&v.id, &v.customer, &v.request, &v.item, &v.g, &v.n)
		return v, e
	})
	if err != nil {
		return err
	}
	actor := ""
	if len(operators) > 0 {
		actor = operators[0]
	}
	for _, v := range gaps {
		if err = infra.AuditInsertTx(ctx, tx, schema, actor, "customer_processing_supply_reservation", &v.id, "processing_supply_shortfall", nil, nil, nil, infra.AuditMeta{"work_order_id": workID, "customer_id": v.customer, "processing_request_id": v.request, "affected_request_item_id": v.item, "shortfall_g": v.g, "shortfall_units": v.n}); err != nil {
			return err
		}
	}
	return nil
}
