package bom

import (
	"context"
	"fmt"

	bomapp "orderapp/internal/application/bom"
)

// MaterialWarehouses filters the template picker by physical stock. A quality hold
// or reservation changes availability for production, not which components are here.
func (r Repository) MaterialWarehouses(ctx context.Context, ownerID int64) ([]bomapp.MaterialWarehouse, error) {
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		WITH visible AS (
			SELECT code,name,customer_id,is_virtual,kind,sort_order,
				kind IN ('packaging','raw','raw_materials') AS material_store
			FROM %[1]s.warehouses
			WHERE active AND kind IN ('packaging','raw','raw_materials','finished','finished_goods',
				'customer_finished','customer_processing','customer','shared_finished')
				AND ((customer_id=0 AND NOT is_virtual) OR ($1::bigint>0 AND customer_id=$1))
		), stocked AS (
			SELECT l.warehouse,l.material_id
			FROM visible w
			JOIN %[1]s.material_batch_locations l ON l.warehouse=w.code
			JOIN %[1]s.materials m ON m.id=l.material_id AND m.deprecated_at IS NULL
			JOIN %[1]s.material_batches b ON b.id=l.material_batch_id AND b.material_id=m.id
				AND b.owner_customer_id=m.owner_customer_id
			WHERE w.material_store AND m.owner_customer_id IN (0,$1)
				AND (w.customer_id=0 OR m.owner_customer_id=w.customer_id)
			GROUP BY l.warehouse,l.material_id
			HAVING SUM(l.qty_g)>0 OR SUM(l.qty_units)>0
		), lots AS (
			SELECT batch_code,item_id AS product_id,bom_spec_id,owner_customer_id,remaining_units,remaining_g
			FROM %[1]s.stock_batches
			WHERE item_type='finished_product' AND bom_spec_id>0 AND spec_g=0
				AND owner_customer_id IN (0,$1)
		), located AS (
			-- Resolve the last movement before filtering warehouse or ledger owner.
			SELECT DISTINCT ON (b.batch_code) b.*,l.warehouse,l.owner_customer_id AS ledger_owner
			FROM lots b
			JOIN %[1]s.stock_ledger_entries l ON l.item_type='finished_product'
				AND l.item_id=b.product_id AND l.bom_spec_id=b.bom_spec_id AND l.spec_g=0
				AND COALESCE(NULLIF(l.source_batch_code,''),l.source_batch_id)=b.batch_code
			WHERE b.batch_code<>'' AND (b.remaining_units<>0 OR b.remaining_g<>0)
			ORDER BY b.batch_code,l.id DESC
		), balances AS (
			SELECT warehouse,product_id,bom_spec_id,owner_customer_id
			FROM located WHERE ledger_owner=owner_customer_id
			GROUP BY warehouse,product_id,bom_spec_id,owner_customer_id
			HAVING SUM(remaining_units)>0 OR SUM(remaining_g)>0
			UNION ALL
			-- A summary can represent legacy unbatched stock. Do not resurrect a moved batch.
			SELECT f.warehouse,f.product_id,f.bom_spec_id,f.owner_customer_id
			FROM %[1]s.finished_inventory f
			WHERE f.bom_spec_id>0 AND f.spec_g=0 AND f.owner_customer_id IN (0,$1)
				AND (f.onhand_units>0 OR f.onhand_loose_g>0)
				AND NOT EXISTS (
					SELECT 1 FROM lots b WHERE b.product_id=f.product_id
						AND b.bom_spec_id=f.bom_spec_id AND b.owner_customer_id=f.owner_customer_id
				)
		), products AS (
			-- The product archive may remain factory-owned after a transfer to a customer.
			SELECT DISTINCT f.warehouse,p.id AS product_id,s.id AS bom_spec_id,
				COALESCE(NULLIF(v.spec_name_snapshot,''),s.name) AS bom_spec_name,s.inventory_unit
			FROM balances f
			JOIN visible w ON w.code=f.warehouse AND NOT w.material_store
				AND (w.customer_id=0 OR w.customer_id=f.owner_customer_id)
			JOIN %[1]s.products p ON p.id=f.product_id AND p.active AND COALESCE(p.parent_product_id,0)=0
				AND COALESCE(p.customer_id,0) IN (0,f.owner_customer_id)
				AND LOWER(BTRIM(COALESCE(p.product_kind,'')))<>'green_bean'
			JOIN %[1]s.production_bom_output_bindings binding ON binding.output_type='product'
				AND binding.output_id=p.id AND binding.is_default
			JOIN %[1]s.production_boms bom ON bom.id=binding.bom_id AND bom.output_type='product'
				AND bom.output_product_id=p.id AND bom.status='active'
			JOIN %[1]s.production_bom_versions ver ON ver.id=binding.bom_version_id
				AND ver.bom_id=bom.id AND ver.status='published'
			JOIN %[1]s.production_bom_specs s ON s.bom_id=bom.id AND s.id=f.bom_spec_id
			JOIN %[1]s.production_bom_version_variants v ON v.version_id=ver.id AND v.bom_spec_id=s.id
			WHERE BTRIM(s.inventory_unit)<>'' AND COALESCE(NULLIF(v.inventory_unit,''),s.inventory_unit)=s.inventory_unit
		)
		SELECT w.code,w.name,w.customer_id,w.is_virtual,w.kind,
			COALESCE(array_agg(s.material_id ORDER BY s.material_id) FILTER (WHERE s.material_id IS NOT NULL), ARRAY[]::bigint[]),
			COALESCE(jsonb_agg(to_jsonb(p)-'warehouse' ORDER BY p.product_id,p.bom_spec_id)
				FILTER (WHERE p.product_id IS NOT NULL), '[]'::jsonb)
		FROM visible w
		LEFT JOIN stocked s ON s.warehouse=w.code
		LEFT JOIN products p ON p.warehouse=w.code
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
		if err := rows.Scan(&row.Code, &row.Name, &row.CustomerID, &row.IsVirtual, &row.Kind, &row.MaterialIDs, &row.ProductSpecs); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
