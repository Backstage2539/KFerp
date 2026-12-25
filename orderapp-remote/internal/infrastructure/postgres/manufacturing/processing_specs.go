package manufacturing

import (
	"context"
	"fmt"
	"math"

	app "orderapp/internal/application/manufacturing"
	"orderapp/internal/infrastructure/postgres/orderweight"
)

// Resolve the catalog once per editor load. Only the last operation of an active
// route produces the sale unit. Join cartons by the exact component specification.
const processingSpecSQL = `
WITH current_bom AS (
 SELECT b.output_type,b.output_id,b.bom_id,v.id version_id,v.process_route_id
 FROM %[1]s.production_bom_output_bindings b
 JOIN %[1]s.production_boms bom ON bom.id=b.bom_id AND bom.status='active' AND bom.output_type=b.output_type
   AND b.output_id=CASE b.output_type WHEN 'product' THEN bom.output_product_id ELSE bom.output_material_id END
 JOIN %[1]s.production_bom_versions v ON v.id=b.bom_version_id AND v.bom_id=b.bom_id AND v.status='published'
 WHERE b.is_default
), route_output AS (
 SELECT DISTINCT ON (r.id) r.id,op.operation_id,op.execution_json->>'reporting_type' AS reporting,
        op.execution_json->>'output_unit' AS unit
 FROM %[1]s.process_routes r
 JOIN %[1]s.process_route_operations op ON op.route_id=r.id
 WHERE r.status='active' AND op.operation_id>0 ORDER BY r.id,op.seq DESC,op.id DESC
), materials AS (
 SELECT DISTINCT b.output_id,m.id,m.kind,m.is_semi_finished
 FROM current_bom b JOIN %[1]s.production_bom_version_items i ON i.version_id=b.version_id AND coalesce(i.variant_id,0)=0
 JOIN %[1]s.materials m ON m.id=i.material_id AND m.deprecated_at IS NULL
 WHERE b.output_type='material'
), roasted AS (
 SELECT DISTINCT output_id FROM materials WHERE NOT is_semi_finished AND lower(trim(kind)) IN ('bean','raw_bean','raw-bean','green_bean','green-bean','生豆')
), upstream AS (
 SELECT output_id,false AS ground FROM roasted
 UNION SELECT m.output_id,true FROM materials m JOIN roasted r ON r.output_id=m.id WHERE m.id<>m.output_id
)
SELECT r.operation_id, v.inventory_unit, v.bom_spec_id,p.id,p.name, v.spec_name_snapshot,
       coalesce(p.product_kind,''),coalesce(upstream.ground,false),
       coalesce(i.component_product_id,0),coalesce(i.component_bom_spec_id,0),
       coalesce(i.qty_per_unit,0)::float8,coalesce(i.consume_unit,''),coalesce(m.unit,'')
 FROM current_bom b
 JOIN %[1]s.products p ON p.id=b.output_id AND p.active AND p.is_processing_product
 JOIN %[1]s.production_bom_version_variants v ON v.version_id=b.version_id
 JOIN %[1]s.production_bom_specs s ON s.id=v.bom_spec_id AND s.bom_id=b.bom_id
 JOIN route_output r ON r.id=coalesce(nullif(v.process_route_id,0),b.process_route_id)
 JOIN %[1]s.production_bom_version_items i ON i.version_id=v.version_id AND i.variant_id=v.id
 LEFT JOIN %[1]s.materials m ON m.id=i.material_id AND m.deprecated_at IS NULL
 LEFT JOIN upstream ON upstream.output_id=m.id
 WHERE b.output_type='product' AND v.inventory_unit IN ('袋','包','条','盒')
 AND r.operation_id>0 AND coalesce(r.reporting,'') IN ('','piece')
 AND ((m.is_semi_finished AND upstream.output_id IS NOT NULL) OR (i.component_type IN ('product','finished_product') AND i.component_bom_spec_id>0))
UNION ALL
 SELECT DISTINCT operation_id,unit,0,0,'','','',false,0,0,0,'','' FROM route_output
 WHERE reporting='piece' AND operation_id>0 AND unit IN ('袋','包','条','盒')
ORDER BY 1,2,3`

func (r Repository) ListProcessingSpecs(ctx context.Context) ([]app.OperationProcessingSpec, error) {
	rows, err := r.pool.Query(ctx, fmt.Sprintf(processingSpecSQL, r.schema))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type identity struct{ product, spec int64 }
	type carton struct {
		row app.OperationProcessingSpec
		bag identity
	}
	var cartons []carton
	bags := map[identity]int64{}
	out := []app.OperationProcessingSpec{}
	for rows.Next() {
		var row app.OperationProcessingSpec
		var id, bag identity
		var productKind, specName string
		var ground bool
		var part orderweight.Component
		if err := rows.Scan(&row.OperationID, &row.Unit, &id.spec, &id.product, &row.Label, &specName, &productKind, &ground, &bag.product, &bag.spec, &part.Quantity, &part.ConsumeUnit, &part.Unit); err != nil {
			return nil, err
		}
		if id.spec == 0 {
			out = append(out, row)
			continue
		}
		row.BomSpecID = id.spec
		row.Label += " · " + specName
		if row.Unit == "盒" {
			if bag.spec > 0 && part.Quantity > 0 && part.Quantity == math.Trunc(part.Quantity) {
				row.Kind = "carton"
				row.BagsPerBox = int64(part.Quantity)
				cartons = append(cartons, carton{row, bag})
			}
			continue
		}
		weight := orderweight.MaterialReference([]orderweight.Component{part}, 1, 0, row.Unit)
		if weight == nil || math.Round(*weight) <= 0 {
			continue
		}
		row.Kind = "bean"
		if ground || productKind == "drip_bag" {
			row.Kind = "filter"
		}
		row.WeightG = int64(math.Round(*weight))
		if row.Kind == "filter" {
			bags[id] = row.WeightG
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, box := range cartons {
		if weight := bags[box.bag]; weight > 0 {
			box.row.WeightG = weight
			out = append(out, box.row)
		}
	}
	return out, nil
}
