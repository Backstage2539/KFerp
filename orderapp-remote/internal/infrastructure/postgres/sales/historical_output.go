package sales

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	d "orderapp/internal/domain/orderprogress"
	progresspg "orderapp/internal/infrastructure/postgres/orderprogress"
	"orderapp/internal/infrastructure/postgres/productioncredit"
)

// historicalOutput is a read-only projection. Never infer production from
// inventory, overwrite a manual status or rewrite completed shipments.
// A nil scope is used only by the ready-to-ship filter before pagination.
func (r Repository) historicalOutput(ctx context.Context, q progresspg.Querier, scope []int64) (map[int64]bool, error) {
	if scope != nil && len(scope) == 0 {
		return nil, nil
	}
	var supported bool
	if err := q.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL AND to_regclass($2) IS NOT NULL AND to_regclass($3) IS NOT NULL`, r.schema+".production_logs", r.schema+".order_stock_deductions", r.schema+".order_shipping_trackings").Scan(&supported); err != nil || !supported {
		return nil, err
	}
	// Only orders sharing a completion can have lost a share under the old rule.
	// Use exact tokens; matching a prefix would conflate different sales orders.
	rows, err := q.Query(ctx, fmt.Sprintf(`WITH shared AS (
    SELECT DISTINCT unnest(string_to_array(replace(p.order_nos,' ',''),',')) AS order_no
    FROM %[1]s.production_logs p WHERE p.order_nos LIKE '%%,%%' AND p.finished_units>0
 )
 SELECT o.id FROM %[1]s.orders o JOIN shared s ON s.order_no=o.order_no
 LEFT JOIN %[1]s.ship_statuses ss ON ss.id=o.ship_status_id
 WHERE ($1::bigint[] IS NULL OR o.id=ANY($1)) AND o.process_status_id IS NULL AND NOT o.is_void
   AND COALESCE(ss.name,'') NOT IN ('已发货','部分发货','已出库','已收货','已完成','已签收')
   AND COALESCE(ss.name,'') NOT LIKE '%%已发货%%'
   AND COALESCE(o.ship_method,'') NOT IN ('pickup','self_pickup','local_delivery')
   AND COALESCE(to_jsonb(o)->>'confirmation_status','accepted')='accepted'
   AND COALESCE(to_jsonb(o)->>'resolution_status','open') NOT IN ('closed','cancelled','canceled')
   AND NOT COALESCE((to_jsonb(o)->>'fulfillment_paused')::boolean,false)
   AND COALESCE(o.ship_tracking_no,'')=''
   AND NOT EXISTS(SELECT 1 FROM %[1]s.order_shipping_trackings t WHERE t.order_id=o.id)
   AND `+ordinaryFactorySale+`
   AND NOT EXISTS(SELECT 1 FROM %[1]s.order_items i WHERE i.order_id=o.id
      AND (COALESCE(i.product_id,0)<=0 OR COALESCE(i.bom_spec_id,0)<=0 OR COALESCE(i.bom_variant_id,0)<=0
           OR i.qty<>trunc(i.qty) OR COALESCE((to_jsonb(i)->>'resolution_closed_qty')::numeric,0)>0))
   AND NOT EXISTS(SELECT 1 FROM %[1]s.order_stock_batch_allocations a WHERE a.order_id=o.id)
   AND NOT EXISTS(SELECT 1 FROM %[1]s.order_stock_deductions a WHERE a.order_id=o.id)`, r.schema), scope)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	credits, err := productioncredit.Load(ctx, q, r.schema, ids)
	if err != nil {
		return nil, err
	}
	corrected := ids[:0]
	for _, id := range ids {
		if credits[id].Redistributed {
			corrected = append(corrected, id)
		}
	}
	return r.factoryAvailability(ctx, q, corrected)
}

func loadSalesProgress(ctx context.Context, q progresspg.Querier, schema string, ids []int64) (map[int64]*d.Progress, error) {
	progress, err := progresspg.Load(ctx, q, schema, ids)
	if err != nil {
		return nil, err
	}
	unresolved := make([]int64, 0)
	for id, v := range progress {
		if !v.CanShip && v.Production == "" && v.BlockReason == d.BlockProductionPending {
			unresolved = append(unresolved, id)
		}
	}
	recovered, err := (Repository{schema: schema}).historicalOutput(ctx, q, unresolved)
	if err != nil {
		return nil, err
	}
	for id, available := range recovered {
		v := progress[id]
		v.Production = "生产完成"
		v.Label = "生产完成 · 未发货"
		v.CanShip = available
		v.BlockReason = ""
		if !available {
			v.Label = "生产完成 · 同版本库存不足"
			v.BlockReason = errFactoryVariantShortage.Error()
		}
	}
	return progress, nil
}

// A stock shortage blocks shipping but does not put production back into the queue.
// Filter before LIMIT and aggregation so order pages, totals and shipping
// exports agree on orders whose old process status was left unset.
func (r Repository) historicalOrderIDs(ctx context.Context, requireStock bool) ([]int64, error) {
	recovered, err := r.historicalOutput(ctx, r.pool, nil)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for id, ready := range recovered {
		if ready || !requireStock {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func shipReadyPredicate(schema string, param int, recovered []int64) (string, []any) {
	ready := fmt.Sprintf("EXISTS (SELECT 1 FROM %s.order_process_statuses ops WHERE ops.id=o.process_status_id AND ops.name IN ('生产完成','已生产完成','无需生产','库存待发货'))", schema)
	if len(recovered) == 0 {
		return ready, nil
	}
	return fmt.Sprintf("(%s OR (o.process_status_id IS NULL AND o.id=ANY($%d::bigint[])))", ready, param), []any{recovered}
}
