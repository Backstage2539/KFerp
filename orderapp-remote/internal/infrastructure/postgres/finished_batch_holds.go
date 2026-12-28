package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// FinishedBatchProductionHolds appends live production reservations to the
// sales-order reservations for batch b. Both planning and frozen-variant FIFO
// must subtract the same unconsumed, unreturned quantities before allocation.
// Older schemas may not yet have the optional reservation tables.
func FinishedBatchProductionHolds(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, schema string) (string, error) {
	rows, err := q.Query(ctx, `
 SELECT EXISTS (SELECT 1 FROM pg_catalog.pg_attribute
                 WHERE attrelid=to_regclass($1) AND attname='finished_stock_batch_id' AND NOT attisdropped),
        EXISTS (SELECT 1 FROM pg_catalog.pg_attribute
                 WHERE attrelid=to_regclass($2) AND attname='stock_batch_id' AND NOT attisdropped)
 `, schema+".customer_processing_material_reservations", schema+".work_order_material_reservation_batches")
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var hasCustomer, hasWork bool
	if rows.Next() {
		if err = rows.Scan(&hasCustomer, &hasWork); err != nil {
			return "", err
		}
	}
	if err = rows.Err(); err != nil {
		return "", err
	}
	schema = pgx.Identifier{schema}.Sanitize()
	var holds string
	if hasCustomer {
		holds += fmt.Sprintf(`
       UNION ALL
       SELECT GREATEST(0,r.reserved_units-r.consumed_units-r.returned_units),
              GREATEST(0,r.reserved_g-r.consumed_g-r.returned_g)
       FROM %s.customer_processing_material_reservations r
       WHERE r.finished_stock_batch_id=b.id AND r.status='reserved'`, schema)
	}
	if hasWork {
		holds += fmt.Sprintf(`
       UNION ALL
       SELECT GREATEST(0,rb.reserved_units-rb.consumed_units-rb.returned_units),
              GREATEST(0,rb.reserved_g-rb.consumed_g-rb.returned_g)
       FROM %[1]s.work_order_material_reservation_batches rb
       JOIN %[1]s.work_order_material_reservations r ON r.id=rb.reservation_id AND r.status='reserved'
       WHERE rb.stock_batch_id=b.id AND rb.status='reserved' AND rb.component_type='product'`, schema)
	}
	return holds, nil
}
