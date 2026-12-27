package sales

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pa "orderapp/internal/application/production"
	app "orderapp/internal/application/sales"
	infra "orderapp/internal/infrastructure/postgres"
	freightpg "orderapp/internal/infrastructure/postgres/freight"
	prod "orderapp/internal/infrastructure/postgres/production"
	"slices"
)

func appendPurchaseDeliveryWeights(items []freightpg.WeightItem, source freightpg.WeightItem, q *app.PurchaseProcessingQuote) []freightpg.WeightItem {
	if q == nil {
		return append(items, source)
	}
	if q.WholeUnits > 0 {
		source.Qty = q.WholeUnits
		items = append(items, source)
	}
	return append(items, freightpg.WeightItem{ProductID: q.Route.ProductID, BomSpecID: q.Route.SpecID, BomVariantID: q.Route.VariantID, Qty: q.Bags})
}
func ensurePurchaseProcessingOrders(ctx context.Context, pool *pgxpool.Pool, schema string) error {
	_, err := pool.Exec(ctx, fmt.Sprintf(`
 ALTER TABLE %[1]s.order_items ADD COLUMN IF NOT EXISTS purchased_units bigint,
 ADD COLUMN IF NOT EXISTS processing_source_item_id bigint,
 ADD COLUMN IF NOT EXISTS processing_planned_units bigint;
 CREATE TABLE IF NOT EXISTS %[1]s.order_purchase_processing (
  source_item_id bigint PRIMARY KEY REFERENCES %[1]s.order_items(id) ON DELETE CASCADE,
  delivery_item_id bigint NOT NULL UNIQUE REFERENCES %[1]s.order_items(id) ON DELETE CASCADE,
  order_id bigint NOT NULL REFERENCES %[1]s.orders(id) ON DELETE CASCADE,
  customer_id bigint NOT NULL,
  purchased_units bigint NOT NULL, processed_units bigint NOT NULL CHECK(processed_units>0 AND processed_units<=purchased_units),
  input_grams bigint NOT NULL CHECK(input_grams>0), expected_units bigint NOT NULL CHECK(expected_units>0),
  quote jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
 );
 CREATE TABLE IF NOT EXISTS %[1]s.order_purchase_processing_jobs(
  work_order_id bigint PRIMARY KEY, source_item_id bigint NOT NULL REFERENCES %[1]s.order_purchase_processing(source_item_id),
  planned_units bigint NOT NULL CHECK(planned_units>0), qualified_units bigint NOT NULL DEFAULT 0 CHECK(qualified_units>=0),
  completed boolean NOT NULL DEFAULT false
 );
 CREATE INDEX IF NOT EXISTS purchase_processing_jobs_source ON %[1]s.order_purchase_processing_jobs(source_item_id);
 CREATE INDEX IF NOT EXISTS order_purchase_processing_order ON %[1]s.order_purchase_processing(order_id);
 `, schema))
	return err
}

type storedPurchaseLine struct {
	Source    int64
	Delivery  int64
	Customer  int64
	Product   int64
	Spec      int64
	Variant   int64
	Purchased int64
	Processed int64
	Quote     app.PurchaseProcessingQuote
}

// Only a plan dedicated to this purchase can be withdrawn as part of an order edit.
func (r Repository) unstartedPurchasePlans(ctx context.Context, q orderEditabilityQueryer, order int64) ([]int64, error) {
	var available bool
	if err := q.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", r.schema+".order_purchase_processing").Scan(&available); err != nil || !available {
		return nil, err
	}
	var purchased bool
	if err := q.QueryRow(ctx, fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %s.order_purchase_processing WHERE order_id=$1)", r.schema), order).Scan(&purchased); err != nil || !purchased {
		return nil, err
	}
	var plans []int64
	err := q.QueryRow(ctx, fmt.Sprintf(`WITH ours AS (SELECT source_item_id FROM %[1]s.order_purchase_processing WHERE order_id=$1),
 related AS (SELECT DISTINCT pi.production_plan_id FROM %[1]s.production_plan_items pi JOIN %[1]s.production_plans pp ON pp.id=pi.production_plan_id JOIN ours ON ours.source_item_id=(pi.sales_spec_snapshot_json->>'purchase_source_item_id')::bigint WHERE pp.status IN('draft','submitted'))
 SELECT CASE WHEN EXISTS(SELECT 1 FROM %[1]s.production_plan_items i JOIN related r USING(production_plan_id)
 WHERE NOT EXISTS(SELECT 1 FROM ours WHERE source_item_id=(i.sales_spec_snapshot_json->>'purchase_source_item_id')::bigint)
 AND trim(i.order_nos) IS DISTINCT FROM (SELECT order_no FROM %[1]s.orders WHERE id=$1))
 OR EXISTS(SELECT 1 FROM %[1]s.work_orders w JOIN related r USING(production_plan_id) WHERE w.status NOT IN('cancelled','released') OR COALESCE(w.running_item_id,0)>0 OR coalesce(to_jsonb(w)->>'started_at','')<>'')
 OR EXISTS(SELECT 1 FROM %[1]s.production_plan_items i JOIN %[1]s.production_plans p ON p.id=i.production_plan_id WHERE p.status<>'cancelled' AND (SELECT order_no FROM %[1]s.orders WHERE id=$1)=ANY(string_to_array(replace(i.order_nos,' ',''),',')) AND NOT EXISTS(SELECT 1 FROM related WHERE production_plan_id=p.id))
 OR EXISTS(SELECT 1 FROM %[1]s.work_orders w WHERE w.status<>'cancelled' AND (SELECT order_no FROM %[1]s.orders WHERE id=$1)=ANY(string_to_array(replace(w.order_nos,' ',''),',')) AND NOT EXISTS(SELECT 1 FROM related WHERE production_plan_id=w.production_plan_id))
 THEN ARRAY[]::bigint[] ELSE ARRAY(SELECT production_plan_id FROM related ORDER BY production_plan_id) END`, r.schema), order).Scan(&plans)
	return plans, err
}
func (r Repository) withdrawPurchasePlansTx(ctx context.Context, tx pgx.Tx, order int64, actor string) error {
	plans, err := r.unstartedPurchasePlans(ctx, tx, order)
	if err != nil {
		return err
	}
	if len(plans) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, fmt.Sprintf("SELECT id FROM %s.production_plans WHERE id=ANY($1) ORDER BY id FOR UPDATE", r.schema), plans)
	if err != nil {
		return err
	}
	locked, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	eligible, err := r.unstartedPurchasePlans(ctx, tx, order)
	if err != nil {
		return err
	}
	if !slices.Equal(locked, plans) || !slices.Equal(eligible, plans) {
		return app.NewOrderEditConflictError("排产已变化，请重新打开订单后核对")
	}
	for _, id := range plans {
		if _, err := prod.NewRepository(r.pool, r.schema).CancelProductionPlanTx(ctx, tx, pa.CancelProductionPlanCommand{ID: id, Operator: actor, Note: "销售单重新确认购豆加工要求，按新需求排产"}); err != nil {
			return err
		}
	}
	if len(plans) > 0 {
		_, err = tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %[1]s.order_purchase_processing_jobs j USING %[1]s.work_orders w,%[1]s.order_purchase_processing a WHERE j.work_order_id=w.id AND j.source_item_id=a.source_item_id AND a.order_id=$1 AND w.status='cancelled' AND w.production_plan_id=ANY($2)`, r.schema), order, plans)
	}
	return err
}

func (r Repository) editablePurchasedLinesTx(ctx context.Context, tx pgx.Tx, order int64, keepPlanned bool) (map[int64]storedPurchaseLine, error) {
	out := map[int64]storedPurchaseLine{}
	if order <= 0 || !relationExistsTx(ctx, tx, r.schema+".order_purchase_processing") {
		return out, nil
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT a.source_item_id,a.delivery_item_id,a.customer_id,i.product_id,i.bom_spec_id,i.bom_variant_id,a.purchased_units,a.processed_units,a.quote FROM %[1]s.order_purchase_processing a JOIN %[1]s.order_items i ON i.id=a.source_item_id WHERE a.order_id=$1 ORDER BY a.source_item_id FOR UPDATE OF a`, r.schema), order)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var v storedPurchaseLine
		if err = rows.Scan(&v.Source, &v.Delivery, &v.Customer, &v.Product, &v.Spec, &v.Variant, &v.Purchased, &v.Processed, &v.Quote); err != nil {
			return nil, err
		}
		out[v.Source] = v
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if len(out) > 0 && !keepPlanned {
		var locked bool
		err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %[1]s.production_plan_items pi JOIN %[1]s.production_plans p ON p.id=pi.production_plan_id JOIN %[1]s.order_purchase_processing a ON a.source_item_id=(pi.sales_spec_snapshot_json->>'purchase_source_item_id')::bigint WHERE a.order_id=$1 AND p.status NOT IN('cancelled','archived'))`, r.schema), order).Scan(&locked)
		if err != nil {
			return nil, err
		}
		if locked {
			return nil, fmt.Errorf("此购豆加工订单已进入排产，请先在生产计划核对后再修改")
		}
	}
	return out, nil
}

// Link each factory batch to the exact commercial line before deduction.
// Historical variants need this evidence for both shipment and return.
func (r Repository) recordFactoryShipmentAllocationTx(ctx context.Context, tx pgx.Tx, order int64, warehouse, actor string, a orderStockDeductionAllocation) error {
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT i.id,
		GREATEST(0,i.qty-COALESCE((to_jsonb(i)->>'resolution_closed_qty')::numeric,0)
			-COALESCE((SELECT sum(x.allocated_units) FROM %[1]s.order_stock_batch_allocations x
				WHERE x.order_id=i.order_id AND x.order_item_id=i.id),0))::bigint
		FROM %[1]s.order_items i
		WHERE i.order_id=$1 AND i.product_id=$2 AND i.bom_spec_id=$3 AND i.bom_variant_id=$4
		  AND to_jsonb(i)->>'processing_source_item_id' IS NULL
		ORDER BY i.id FOR UPDATE OF i`, r.schema), order, a.ProductID, a.BomSpecID, a.BomVariantID)
	if err != nil {
		return err
	}
	type line struct{ id, need int64 }
	lines, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (line, error) { var l line; err := row.Scan(&l.id, &l.need); return l, err })
	if err != nil {
		return err
	}
	left := a.AllocatedUnits
	for _, l := range lines {
		n := min(left, l.need)
		if n <= 0 {
			continue
		}
		_, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.order_stock_batch_allocations(order_id,order_item_id,product_id,bom_spec_id,bom_variant_id,batch_id,batch_code,need_units,allocated_units,warehouse,operator)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$8,$9,$10)`, r.schema), order, l.id, a.ProductID, a.BomSpecID, a.BomVariantID, a.BatchID, a.BatchCode, n, warehouse, actor)
		if err != nil {
			return err
		}
		left -= n
	}
	if left != 0 {
		return fmt.Errorf("整豆发货批次与销售行剩余交付数量不符")
	}
	return nil
}

// Commercial value stays on the purchased line. The linked line has zero sale value.
func (r Repository) SavePurchaseProcessingTx(ctx context.Context, tx pgx.Tx, order, source, customer, purchased, processed int64, sequence int, sourceName, actor string, q app.PurchaseProcessingQuote) error {
	_, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.order_items SET purchased_units=$3,qty=$4,price_source_json=jsonb_set(coalesce(price_source_json,'{}'),'{purchase_processing}',$5::jsonb) WHERE id=$1 AND order_id=$2`, r.schema), source, order, purchased, q.WholeUnits, q)
	if err != nil {
		return err
	}
	var delivery int64
	rt := q.Route
	notes := []app.OrderOperationNote{}
	if q.Label != "" {
		notes = append(notes, app.OrderOperationNote{OutputType: "product", OutputID: rt.ProductID, BomSpecID: rt.SpecID, BomVariantID: rt.VariantID, RouteID: rt.DripRouteID, StepID: rt.DripStepID, OperationID: rt.DripOperationID, OperationName: rt.DripOperationName, Note: q.Label})
	}
	err = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.order_items(order_id,line_no,processing_source_item_id,processing_planned_units,product_id,bom_spec_id,bom_variant_id,
   item_name,item_note,spec,unit,sales_unit,unit_bean_g,product_kind,qty,price_source_json,operation_notes_json)
 VALUES($1,$2,$3,$4,$5,$6,$7,COALESCE(NULLIF($8,''),(SELECT name FROM %[1]s.products WHERE id=$13))||'挂耳',$9,$10,'袋','袋',$11,'drip_bag',0,
 jsonb_build_object('source','purchase_processing','inventory_unit','袋','sales_unit','袋','inventory_qty_per_sales_unit',1),
 $12) RETURNING id`, r.schema), order, sequence, source, q.Bags, rt.ProductID, rt.SpecID, rt.VariantID, sourceName, q.Label, fmt.Sprintf("%dg", rt.DripGrams), rt.DripGrams, notes, rt.SourceProductID).Scan(&delivery)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.order_purchase_processing(source_item_id,delivery_item_id,order_id,customer_id,purchased_units,processed_units,input_grams,expected_units,quote)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, r.schema), source, delivery, order, customer, purchased, processed, q.InputGrams, q.Bags, q)
	if err != nil {
		return err
	}
	return infra.AuditInsertTx(ctx, tx, r.schema, actor, "order", &order, "add_purchase_processing", nil, nil, nil, infra.AuditMeta{"source_item_id": source, "delivery_item_id": delivery, "input_grams": q.InputGrams, "expected_units": q.Bags, "template_version_id": q.TemplateVersionID, "bom_version_id": rt.VersionID})
}
