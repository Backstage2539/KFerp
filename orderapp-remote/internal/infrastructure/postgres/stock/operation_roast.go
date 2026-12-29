package stock

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

type RoastBatchLimit struct{ G, Units int64 }

// A nil result permits normal FIFO. A non-nil, empty result means this order
// is waiting on its own transfer or output and no other lot is eligible.
func RoastBatchLimitsTx(ctx context.Context, tx pgx.Tx, schema string, work int64, kind string, item, owner int64, warehouse string) (map[int64]RoastBatchLimit, error) {
	if work <= 0 || owner <= 0 {
		return nil, nil
	}
	var roast, automatic, recursive bool
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(bool_or(to_jsonb(w)->'sales_spec_snapshot_json'?'roast_request_id'),false),
  COALESCE(bool_or(to_jsonb(w)->'sales_spec_snapshot_json'?'processing_upstream_reserved'),false),
  COALESCE(bool_or(to_jsonb(w)->'sales_spec_snapshot_json'?'processing_recursive_request_id'),false)
  FROM %s.work_orders w WHERE id=$1`, schema), work).Scan(&roast, &automatic, &recursive); err != nil {
		return nil, err
	}
	// Automatically scheduled upstream jobs bind every customer material,
	// including packaging, before transfer. Older roasts only bind outputs.
	if !recursive && (!automatic || kind != "material") {
		if !roast {
			return nil, nil
		}
		var bound bool
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.work_order_dependencies WHERE work_order_id=$1 AND component_type=$2 AND component_id=$3)`, schema), work, kind, item).Scan(&bound); err != nil || !bound {
			return nil, err
		}
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT CASE WHEN component_type='product' THEN stock_batch_id ELSE material_batch_id END,
 sum(greatest(0,reserved_g-consumed_g-returned_g))::bigint,sum(greatest(0,reserved_units-consumed_units-returned_units))::bigint
 FROM %s.work_order_material_reservation_batches WHERE work_order_id=$1 AND component_type=$2 AND component_id=$3 AND owner_customer_id=$4 AND warehouse=$5 AND status='reserved' GROUP BY 1`, schema), work, kind, item, owner, warehouse)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	limits := map[int64]RoastBatchLimit{}
	for rows.Next() {
		var id int64
		var v RoastBatchLimit
		if err = rows.Scan(&id, &v.G, &v.Units); err != nil {
			return nil, err
		}
		limits[id] = v
	}
	return limits, rows.Err()
}
