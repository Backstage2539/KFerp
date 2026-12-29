package bom

import (
	"context"
	"fmt"

	bomapp "orderapp/internal/application/bom"
)

// MaterialWarehouses filters the template picker by physical stock. A quality hold
// or reservation changes availability for production, not which materials are here.
func (r Repository) MaterialWarehouses(ctx context.Context, ownerID int64) ([]bomapp.MaterialWarehouse, error) {
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		WITH visible AS (
			SELECT code,name,customer_id,is_virtual,kind,sort_order
			FROM %[1]s.warehouses
			WHERE active AND kind IN ('packaging','raw','raw_materials')
				AND ((customer_id=0 AND NOT is_virtual) OR ($1::bigint>0 AND customer_id=$1))
		), stocked AS (
			SELECT l.warehouse,l.material_id
			FROM visible w
			JOIN %[1]s.material_batch_locations l ON l.warehouse=w.code
			JOIN %[1]s.materials m ON m.id=l.material_id AND m.deprecated_at IS NULL
			JOIN %[1]s.material_batches b ON b.id=l.material_batch_id AND b.material_id=m.id
				AND b.owner_customer_id=m.owner_customer_id
			WHERE m.owner_customer_id IN (0,$1)
				AND (w.customer_id=0 OR m.owner_customer_id=w.customer_id)
			GROUP BY l.warehouse,l.material_id
			HAVING SUM(l.qty_g)>0 OR SUM(l.qty_units)>0
		)
		SELECT w.code,w.name,w.customer_id,w.is_virtual,w.kind,
			COALESCE(array_agg(s.material_id ORDER BY s.material_id) FILTER (WHERE s.material_id IS NOT NULL), ARRAY[]::bigint[])
		FROM visible w
		LEFT JOIN stocked s ON s.warehouse=w.code
		GROUP BY w.code,w.name,w.customer_id,w.is_virtual,w.kind,w.sort_order
		ORDER BY w.customer_id DESC,w.sort_order,w.code
	`, r.schema), ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]bomapp.MaterialWarehouse, 0)
	for rows.Next() {
		var row bomapp.MaterialWarehouse
		if err := rows.Scan(&row.Code, &row.Name, &row.CustomerID, &row.IsVirtual, &row.Kind, &row.MaterialIDs); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
