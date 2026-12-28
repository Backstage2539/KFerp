package productioncredit

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

type Querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

// Load reads a single snapshot for all requested orders, including their
// peers' earlier completions. Filtering participants by the current page or
// only loading logs that mention a requested order would lose that history.
func Load(ctx context.Context, q Querier, schema string, orderIDs []int64) (map[int64]Result, error) {
	if len(orderIDs) == 0 {
		return map[int64]Result{}, nil
	}
	// Older read models may have no production tables. A missing source is
	// never evidence that an order is complete. Pre-version schemas use 0
	// on both sides, never a wildcard for a versioned order.
	var names []string
	tables := []string{"orders", "order_items", "order_stock_decisions", "order_stock_batch_allocations", "production_logs", "work_orders", "produce_running_items"}
	err := q.QueryRow(ctx, `SELECT ARRAY(
        SELECT c.relname||'.'||a.attname FROM pg_catalog.pg_attribute a
        JOIN pg_catalog.pg_class c ON c.oid=a.attrelid
        JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace
        WHERE n.nspname=$1 AND c.relname=ANY($2::text[]) AND a.attnum>0 AND NOT a.attisdropped
    )`, schema, tables).Scan(&names)
	if err != nil {
		return nil, err
	}
	has := make(map[string]bool, len(names))
	for _, name := range names {
		has[name] = true
	}
	for _, name := range []string{
		"orders.id", "orders.order_no", "orders.is_void",
		"order_items.order_id", "order_items.product_id", "order_items.bom_spec_id", "order_items.qty",
		"production_logs.product_id", "production_logs.bom_spec_id", "production_logs.finished_units", "production_logs.order_nos",
		"order_stock_batch_allocations.order_id", "order_stock_batch_allocations.product_id", "order_stock_batch_allocations.bom_spec_id", "order_stock_batch_allocations.allocated_units",
		"order_stock_decisions.order_id", "order_stock_decisions.decision",
		"work_orders.order_nos", "work_orders.status", "produce_running_items.order_nos", "produce_running_items.status",
	} {
		if !has[name] {
			return map[int64]Result{}, nil
		}
	}
	optional := func(name, expr, fallback string) string {
		if has[name] {
			return expr
		}
		return fallback
	}
	// Log and demand rows are returned by one statement, preventing a
	// concurrent completion from mixing two different snapshots. Seed by
	// product/spec/variant, then replay each event only for its own orders.
	sql := fmt.Sprintf(`
    WITH items AS NOT MATERIALIZED (
        SELECT i.order_id,coalesce(i.product_id,0) AS product,coalesce(i.bom_spec_id,0) AS spec,%[2]s AS variant,
            greatest(0,i.qty-%[3]s) AS units
        FROM %[1]s.order_items i
    ), target AS (
        SELECT * FROM items WHERE order_id=ANY($1::bigint[]) AND units>0
    ), keys AS (
        SELECT DISTINCT product,spec,variant FROM target WHERE product>0 AND spec>0
    ), logs AS (
        SELECT k.*,replace(p.order_nos,' ','') AS numbers,p.finished_units AS units,
               %[4]s AS run,%[5]s AS finished,%[6]s AS seq
        FROM %[1]s.production_logs p
        JOIN keys k ON k.product=p.product_id AND k.spec=p.bom_spec_id AND k.variant=%[7]s
        WHERE p.finished_units<>0 AND trim(p.order_nos)<>'' %[8]s
    ), peers AS (
        SELECT unnest($1::bigint[]) AS order_id
        UNION
        SELECT o.id FROM %[1]s.orders o JOIN (SELECT unnest(string_to_array(numbers,',')) AS number FROM logs) p
          ON o.order_no=p.number
    ), demand AS (
        SELECT i.order_id,o.order_no,i.product,i.spec,i.variant,ceil(sum(i.units))::bigint AS units
        FROM items i JOIN %[1]s.orders o ON o.id=i.order_id
        JOIN peers p ON p.order_id=i.order_id
        WHERE i.units>0 AND NOT o.is_void
            %[9]s %[10]s
        GROUP BY i.order_id,o.order_no,i.product,i.spec,i.variant
    ), allocations AS (
        SELECT d.*,a.allocated_units,%[12]s AS created,
            sum(a.allocated_units) OVER (PARTITION BY d.order_id,d.product,d.spec,d.variant ORDER BY %[12]s) AS cumulative
        FROM %[1]s.order_stock_batch_allocations a
        JOIN demand d ON d.order_id=a.order_id AND d.product=a.product_id AND d.spec=a.bom_spec_id AND d.variant=%[11]s
        WHERE d.spec>0
    ), reserved AS (
        SELECT order_id,product,spec,variant,sum(allocated_units)::bigint AS units,
            min(created) FILTER (WHERE cumulative>=units) AS reserved_at
        FROM allocations
        GROUP BY order_id,product,spec,variant
    ), running AS (
        SELECT unnest(string_to_array(replace(order_nos,' ',''),',')) AS number
        FROM %[1]s.work_orders WHERE status NOT IN ('completed','cancelled')
        UNION
        SELECT unnest(string_to_array(replace(order_nos,' ',''),','))
        FROM %[1]s.produce_running_items WHERE status NOT IN ('done','completed','cancelled')
    )
    SELECT d.product,d.spec,d.variant,d.order_no,d.units,d.order_id,coalesce(r.units,0),
        EXISTS(SELECT 1 FROM %[1]s.order_stock_decisions f WHERE f.order_id=d.order_id AND f.decision='produce'),
        w.number IS NOT NULL,0::bigint AS run,r.reserved_at AS finished,0::bigint AS seq
    FROM demand d LEFT JOIN reserved r USING(order_id,product,spec,variant)
    LEFT JOIN running w ON w.number=d.order_no
    UNION ALL
    SELECT product,spec,variant,numbers,units,0,0,false,false,run,finished,seq FROM logs
    ORDER BY finished NULLS FIRST,seq,4,5
    `, pgx.Identifier{schema}.Sanitize(),
		optional("order_items.bom_variant_id", "coalesce(i.bom_variant_id,0)", "0::bigint"),
		optional("order_items.resolution_closed_qty", "coalesce(i.resolution_closed_qty,0)", "0"),
		optional("production_logs.running_item_id", "coalesce(p.running_item_id,0)", "0::bigint"),
		optional("production_logs.finished_at", "p.finished_at", "NULL::timestamptz"),
		optional("production_logs.id", "p.id", "0::bigint"),
		optional("production_logs.bom_variant_id", "coalesce(p.bom_variant_id,0)", "0::bigint"),
		optional("production_logs.finished_at", "AND p.finished_at IS NOT NULL", ""),
		optional("orders.resolution_status", "AND coalesce(o.resolution_status,'open') NOT IN ('closed','cancelled','canceled')", ""),
		optional("orders.fulfillment_paused", "AND NOT coalesce(o.fulfillment_paused,false)", ""),
		optional("order_stock_batch_allocations.bom_variant_id", "coalesce(a.bom_variant_id,0)", "0::bigint"),
		optional("order_stock_batch_allocations.created_at", "a.created_at", "NULL::timestamptz"))
	rows, err := q.Query(ctx, sql, orderIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var needs []*need
	var logs []completion
	for rows.Next() {
		var d need
		var run int64
		if err = rows.Scan(&d.product, &d.spec, &d.variant, &d.number, &d.qty, &d.id, &d.allocated, &d.force, &d.running, &run, &d.reservedAt, nil); err != nil {
			return nil, err
		}
		if d.id == 0 {
			logs = append(logs, completion{d.item, d.number, d.qty, run, d.reservedAt})
		} else {
			needs = append(needs, &d)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return evaluate(orderIDs, needs, logs), nil
}
