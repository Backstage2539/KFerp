package customerstock

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
)

// A plan can contain several customers. Take their request-submission locks
// before taking the plan or stock-document lock, in a stable order.
func LockProcessingPlanCustomersTx(ctx context.Context, tx pgx.Tx, schema string, planID int64) error {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, schema+".production_plan_items").Scan(&exists); err != nil || !exists {
		return err
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT DISTINCT COALESCE((to_jsonb(p)->>'customer_id')::bigint,0) customer FROM %s.production_plan_items p
  WHERE production_plan_id=$1 AND COALESCE(NULLIF((to_jsonb(p)->>'processing_request_item_id')::bigint,0),(to_jsonb(p)->'sales_spec_snapshot_json'->>'processing_consumer_request_item_id')::bigint,0)>0 ORDER BY customer`, schema), planID)
	if err != nil {
		return err
	}
	customers, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	for _, customer := range customers {
		if customer > 0 {
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, fmt.Sprintf("mini-direct-ship:%d", customer)); err != nil {
				return err
			}
		}
	}
	return nil
}

// ProcessingWarehouseHold is the outstanding part of a customer commitment that
// does not already have a work-order batch reservation. A staged transfer carries
// the actual receiving batch; at the source warehouse an unpicked hold is unbound.
type ProcessingWarehouseHold struct{ RequestItemID, WorkOrderID, BatchID, G, Units int64 }

func ProcessingWarehouseHoldRowsTx(ctx context.Context, tx pgx.Tx, schema, kind string, component, spec, owner int64, warehouse string, excludeRequest, excludeWork int64, grindingOnly ...bool) ([]ProcessingWarehouseHold, error) {
	if kind == "product" {
		kind = "finished_product"
	}
	var reservations, transfer, generic, grinding bool
	err := tx.QueryRow(ctx, `SELECT to_regclass($1||'.customer_processing_material_reservations') IS NOT NULL,
 to_regclass($1||'.production_plan_material_transfer_links') IS NOT NULL AND to_regclass($1||'.production_plan_items') IS NOT NULL AND to_regclass($1||'.stock_entries') IS NOT NULL AND to_regclass($1||'.stock_entry_items') IS NOT NULL AND to_regclass($1||$2) IS NOT NULL,
 to_regclass($1||'.work_order_material_reservation_batches') IS NOT NULL,
 to_regclass($1||'.customer_processing_supply_batch_holds') IS NOT NULL AND to_regclass($1||'.production_plan_items') IS NOT NULL AND to_regclass($1||'.work_orders') IS NOT NULL`, schema, map[bool]string{true: ".stock_entry_finished_batch_moves", false: ".stock_entry_batch_allocations"}[kind == "finished_product"]).Scan(&reservations, &transfer, &generic, &grinding)
	if err != nil || !reservations {
		return nil, err
	}
	moves := `SELECT 0::bigint request,''::text origin,''::text destination,0::bigint batch,0::bigint g,0::bigint n WHERE false`
	bindings := `SELECT 0::bigint work,0::bigint batch,0::bigint g,0::bigint n,0::bigint origin_g,0::bigint origin_n WHERE false`
	if transfer {
		actual := fmt.Sprintf(`JOIN %s.stock_entry_batch_allocations a ON a.stock_entry_item_id=i.id`, schema)
		batch := "a.material_batch_id"
		identity := "i.material_id"
		if kind == "finished_product" {
			actual = fmt.Sprintf(`JOIN %s.stock_entry_finished_batch_moves a ON a.stock_entry_item_id=i.id`, schema)
			batch = "a.target_batch_id"
			identity = "i.product_id"
		}
		moves = fmt.Sprintf(`SELECT coalesce(nullif((to_jsonb(p)->>'processing_request_item_id')::bigint,0),(to_jsonb(p)->'sales_spec_snapshot_json'->>'processing_consumer_request_item_id')::bigint,0) request,
  i.from_warehouse origin,i.to_warehouse destination,%[2]s batch,sum(a.qty_g)::bigint g,sum(a.qty_units)::bigint n
  FROM %[1]s.production_plan_material_transfer_links l
  JOIN %[1]s.production_plan_items p ON p.id=l.production_plan_item_id AND p.production_plan_id=l.production_plan_id
  JOIN %[1]s.stock_entries e ON e.id=l.stock_entry_id AND e.source_type='production_plan_material_transfer' AND e.source_id=l.production_plan_id AND e.status='submitted' AND NOT e.is_return
  JOIN %[1]s.stock_entry_items i ON i.stock_entry_id=e.id AND i.id=l.stock_entry_item_id %[3]s
  WHERE i.owner_customer_id=$3 AND i.item_type=$7 AND %[4]s=$1 AND ($2::bigint<0 OR coalesce((to_jsonb(i)->>'bom_spec_id')::bigint,0)=$2) GROUP BY 1,2,3,4`, schema, batch, actual, identity)
	}
	if generic {
		batch := "COALESCE((to_jsonb(b)->>'material_batch_id')::bigint,0)"
		if kind == "finished_product" {
			batch = "COALESCE((to_jsonb(b)->>'stock_batch_id')::bigint,0)"
			if transfer {
				// Picking splits a finished lot into a new station batch. Follow the
				// posted pick for this work order back to its original WIP lot.
				batch = fmt.Sprintf(`COALESCE((SELECT m.source_batch_id FROM %[1]s.stock_entry_finished_batch_moves m
        JOIN %[1]s.stock_entry_items i ON i.id=m.stock_entry_item_id JOIN %[1]s.stock_entries e ON e.id=i.stock_entry_id
        WHERE m.target_batch_id=(to_jsonb(b)->>'stock_batch_id')::bigint AND COALESCE((to_jsonb(e)->>'work_order_id')::bigint,0)=b.work_order_id
        AND to_jsonb(e)->>'purpose'='material_transfer_for_manufacture' AND e.status='submitted' AND NOT e.is_return AND i.from_warehouse=$4
        AND i.to_warehouse=b.warehouse AND i.owner_customer_id=$3 AND i.product_id=$1 ORDER BY i.id DESC LIMIT 1),%[2]s)`, schema, batch)
			}
		}
		bindings = fmt.Sprintf(`SELECT work_order_id work,%[2]s batch,sum(greatest(0,reserved_g-returned_g))::bigint g,sum(greatest(0,reserved_units-returned_units))::bigint n,
  sum(greatest(0,reserved_g-returned_g)) FILTER(WHERE to_jsonb(b)->>'warehouse'=$4)::bigint origin_g,
  sum(greatest(0,reserved_units-returned_units)) FILTER(WHERE to_jsonb(b)->>'warehouse'=$4)::bigint origin_n
  FROM %[1]s.work_order_material_reservation_batches b
  WHERE COALESCE((to_jsonb(b)->>'component_id')::bigint,0)=$1 AND COALESCE(to_jsonb(b)->>'component_type','material')=CASE WHEN $7='finished_product' THEN 'product' ELSE 'material' END AND ($2<0 OR COALESCE((to_jsonb(b)->>'component_bom_spec_id')::bigint,0)=$2) AND owner_customer_id=$3 AND status IN('reserved','consumed') GROUP BY 1,2`, schema, batch)
	}
	// A grinding request can earmark loose roasted material before the child
	// work order exists. Follow it through the same transfer and pick as a
	// direct material hold, using the child that actually grinds this input.
	ground := ""
	if grinding && kind == "material" {
		ground = fmt.Sprintf(` UNION ALL SELECT r.consumer_request_item_id,COALESCE(child.id,0),h.warehouse,
           sum(h.source_g)::bigint,0::bigint,0::bigint,0::bigint
           FROM %[1]s.customer_processing_supply_reservations r
           JOIN %[1]s.customer_processing_supply_batch_holds h ON h.reservation_id=r.id
           JOIN %[1]s.processing_job_request_items i ON i.id=r.consumer_request_item_id AND i.status<>'cancelled'
           LEFT JOIN LATERAL (SELECT w.id FROM %[1]s.production_plan_items p JOIN %[1]s.work_orders w ON (to_jsonb(w)->>'production_plan_item_id')::bigint=p.id
             WHERE (to_jsonb(w)->>'customer_id')::bigint=r.customer_id AND (to_jsonb(w)->>'output_material_id')::bigint=r.component_id AND to_jsonb(w)->>'output_type'='material'
               AND (to_jsonb(p)->'sales_spec_snapshot_json'->>'processing_consumer_request_item_id')::bigint=r.consumer_request_item_id
               AND w.status NOT IN ('cancelled','stopped') ORDER BY w.id DESC LIMIT 1) child ON true
           WHERE r.customer_id=$3 AND COALESCE((to_jsonb(r)->>'supplier_material_id')::bigint,0)=$1 AND ($2<=0) AND r.status IN ('reserved','partially_converted')
             AND ($5<=0 OR r.consumer_request_item_id<>$5) AND ($6<=0 OR COALESCE(child.id,0)<>$6)
           GROUP BY r.consumer_request_item_id,child.id,h.warehouse`, schema)
	}
	// For legacy fixture schemas and rows the request and BOM identity may be
	// absent. Their warehouse reserve remains effective and cannot join a movement.
	query := fmt.Sprintf(`WITH holds AS (
 SELECT coalesce((to_jsonb(r)->>'request_item_id')::bigint,0) request,work_order_id work,source_warehouse_code origin,
 sum(CASE WHEN material_batch_id=0 AND finished_stock_batch_id=0 AND status='reserved' THEN greatest(0,reserved_g-consumed_g-returned_g) ELSE 0 END)::bigint g,
 sum(CASE WHEN material_batch_id=0 AND finished_stock_batch_id=0 AND status='reserved' THEN greatest(0,reserved_units-consumed_units-returned_units) ELSE 0 END)::bigint n,
 sum(CASE WHEN coalesce(to_jsonb(r)->>'consumption_warehouse_code','')<>'' THEN consumed_g ELSE 0 END)::bigint spent_g,
 sum(CASE WHEN coalesce(to_jsonb(r)->>'consumption_warehouse_code','')<>'' THEN consumed_units ELSE 0 END)::bigint spent_n
 FROM %[1]s.customer_processing_material_reservations r
 WHERE CASE WHEN $7='finished_product' THEN component_product_id ELSE material_id END=$1 AND COALESCE(to_jsonb(r)->>'component_type','material')=$7
 AND ($2::bigint<0 OR coalesce((to_jsonb(r)->>'component_bom_spec_id')::bigint,0)=$2) AND source_customer_id=$3 AND status IN ('reserved','consumed')
 AND NOT $8::boolean AND ($5::bigint<=0 OR coalesce((to_jsonb(r)->>'request_item_id')::bigint,0)<>$5) AND ($6::bigint<=0 OR work_order_id<>$6)
 GROUP BY 1,2,3 %[4]s), moves AS (%[2]s), bindings AS (%[3]s),
 transfers AS (SELECT request,origin,sum(g) g,sum(n) n FROM moves GROUP BY 1,2),
 balances AS (SELECT h.*,least(h.g,greatest(0,coalesce(t.g,0)-h.spent_g)) staged_g,least(h.n,greatest(0,coalesce(t.n,0)-h.spent_n)) staged_n FROM holds h LEFT JOIN transfers t USING(request,origin)),
 stages AS (
 SELECT h.request,h.work,h.origin,m.destination,m.batch,
 least(m.g,greatest(0,h.staged_g-(sum(m.g) OVER w-m.g))) g,least(m.n,greatest(0,h.staged_n-(sum(m.n) OVER w-m.n))) n
 FROM balances h JOIN moves m USING(request,origin) WHERE h.staged_g>0 OR h.staged_n>0
 WINDOW w AS(PARTITION BY h.request,h.work,h.origin ORDER BY m.batch,m.destination ROWS UNBOUNDED PRECEDING)),
 work_inputs AS (
 SELECT request,work,origin,batch,g,n FROM stages WHERE destination=$4
 UNION ALL SELECT request,work,origin,0::bigint,g-staged_g,n-staged_n FROM balances WHERE origin=$4 AND origin='wip'),
 grouped_inputs AS (SELECT request,work,batch,sum(g) g,sum(n) n FROM work_inputs GROUP BY request,work,batch),
 matched AS (SELECT s.*,least(s.g,coalesce(b.g,0)) bound_g,least(s.n,coalesce(b.n,0)) bound_n
  FROM grouped_inputs s LEFT JOIN bindings b ON b.work=s.work AND b.batch=s.batch AND s.batch>0 AND s.work>0),
 total_binding AS (SELECT work,sum(g) g,sum(n) n,sum(origin_g) origin_g,sum(origin_n) origin_n FROM bindings GROUP BY work),
 matched_binding AS (SELECT work,sum(bound_g) g,sum(bound_n) n FROM matched GROUP BY work),
 positions AS (
 -- A released processing order can already have a batch bound in the
 -- original warehouse. The physical binding owns this part of the hold.
 SELECT h.request,h.work,0::bigint batch,
   greatest(0,h.g-h.staged_g-coalesce(t.origin_g,0)) g,greatest(0,h.n-h.staged_n-coalesce(t.origin_n,0)) n
 FROM balances h LEFT JOIN total_binding t ON t.work=h.work AND h.work>0 WHERE h.origin=$4 AND h.origin<>'wip'
 UNION ALL SELECT s.request,s.work,s.batch,
  greatest(0,s.g-s.bound_g-CASE WHEN s.batch=0 THEN greatest(0,coalesce(t.g,0)-coalesce(m.g,0)) ELSE 0 END),
  greatest(0,s.n-s.bound_n-CASE WHEN s.batch=0 THEN greatest(0,coalesce(t.n,0)-coalesce(m.n,0)) ELSE 0 END)
 FROM matched s LEFT JOIN total_binding t ON t.work=s.work AND s.work>0 LEFT JOIN matched_binding m ON m.work=s.work)
 SELECT request,work,batch,sum(g)::bigint,sum(n)::bigint FROM positions GROUP BY 1,2,3 HAVING sum(g)>0 OR sum(n)>0 ORDER BY 1,2,3`, schema, moves, bindings, ground)
	rows, err := tx.Query(ctx, query, component, spec, owner, warehouse, excludeRequest, excludeWork, kind, len(grindingOnly) > 0 && grindingOnly[0])
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ProcessingWarehouseHold, error) {
		var hold ProcessingWarehouseHold
		err := r.Scan(&hold.RequestItemID, &hold.WorkOrderID, &hold.BatchID, &hold.G, &hold.Units)
		return hold, err
	})
}
