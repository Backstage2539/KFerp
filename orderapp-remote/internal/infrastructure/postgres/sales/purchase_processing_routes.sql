WITH binding AS (
 SELECT b.output_type,b.output_id,b.bom_id,v.id AS version_id,v.main_input_material_id,
        v.output_qty,v.output_unit,v.yield_rate,v.material_loss_rate,v.process_route_id
 FROM %[1]s.production_bom_output_bindings b
 JOIN %[1]s.production_boms bom ON bom.id=b.bom_id AND bom.status='active' AND bom.output_type=b.output_type
 AND b.output_id=CASE b.output_type WHEN 'product' THEN bom.output_product_id ELSE bom.output_material_id END
 JOIN %[1]s.production_bom_versions v ON v.id=b.bom_version_id AND v.bom_id=b.bom_id AND v.status='published'
 WHERE b.is_default AND v.output_qty>0 AND v.yield_rate>0 AND v.yield_rate<=1
), variant AS (
 SELECT b.*,v.id AS variant_id,v.bom_spec_id,v.spec_name_snapshot,v.inventory_unit,
        v.process_route_id AS route_id,
        v.material_loss_rate AS variant_loss
 FROM binding b
 JOIN %[1]s.production_bom_version_variants v ON v.version_id=b.version_id
 JOIN %[1]s.production_bom_specs s ON s.id=v.bom_spec_id AND s.bom_id=b.bom_id
 WHERE b.output_type='product' AND v.inventory_unit='袋'
), source AS (
 SELECT v.*,net.parts[1]::numeric * CASE lower(net.parts[2]) WHEN 'kg' THEN 1000 WHEN '千克' THEN 1000 WHEN '公斤' THEN 1000 ELSE 1 END AS net_grams
 FROM variant v JOIN %[1]s.products p ON p.id=v.output_id AND p.active AND coalesce(p.customer_id,0)=0 AND p.visibility='public'
 JOIN %[1]s.materials m ON m.id=v.main_input_material_id AND m.is_semi_finished AND coalesce(m.owner_customer_id,0)=0 AND m.deprecated_at IS NULL
 CROSS JOIN LATERAL regexp_matches(v.spec_name_snapshot,'^\s*([0-9]+(?:\.[0-9]+)?)\s*(kg|g|克|千克|公斤)\s*(?:装|袋装|装袋|/袋|袋)?\s*$','i') net(parts)
 WHERE p.id=ANY($1::bigint[]) AND ($2::bigint=0 OR v.bom_spec_id=$2) AND ($3::bigint=0 OR v.variant_id=$3)
 AND NOT EXISTS(SELECT 1 FROM %[1]s.production_bom_version_items extra LEFT JOIN %[1]s.materials em ON em.id=extra.material_id
 WHERE extra.version_id=v.version_id AND extra.variant_id=v.variant_id AND (em.id IS NULL OR coalesce(em.owner_customer_id,0)<>0 OR em.deprecated_at IS NOT NULL OR (em.id<>m.id AND NOT (em.kind IN ('pack','packaging') OR (em.kind='other' AND NOT em.is_semi_finished AND lower(extra.consume_unit) IN ('pic','pcs','个','袋','只','枚','张','件'))))))
 AND EXISTS (SELECT 1 FROM %[1]s.production_bom_version_items i WHERE i.version_id=v.version_id AND i.variant_id=v.variant_id AND i.material_id=m.id AND i.qty_per_unit>0)
), grind AS (
 SELECT g.*,coalesce(nullif(g.material_loss_rate,0),i.material_loss_rate,0) AS grind_loss,i.material_id AS bean,i.qty_per_unit * CASE lower(i.consume_unit) WHEN 'kg' THEN 1000 WHEN '千克' THEN 1000 WHEN '公斤' THEN 1000 ELSE 1 END AS bean_grams,
        g.output_qty * CASE lower(g.output_unit) WHEN 'kg' THEN 1000 WHEN '千克' THEN 1000 WHEN '公斤' THEN 1000 ELSE 1 END AS powder_grams
 FROM binding g JOIN %[1]s.materials m ON m.id=g.output_id AND coalesce(m.owner_customer_id,0)=0 AND m.is_semi_finished AND m.deprecated_at IS NULL
 JOIN %[1]s.production_bom_version_items i ON i.version_id=g.version_id AND i.variant_id=0 AND i.qty_per_unit>0
 WHERE g.output_type='material' AND coalesce(nullif(g.main_input_material_id,0),i.material_id)=i.material_id AND lower(i.consume_unit) IN ('g','kg','克','千克','公斤') AND lower(g.output_unit) IN ('g','kg','克','千克','公斤')
 AND NOT EXISTS(SELECT 1 FROM %[1]s.production_bom_version_items extra WHERE extra.version_id=g.version_id AND extra.id<>i.id)
 AND EXISTS(SELECT 1 FROM %[1]s.process_route_operations op JOIN %[1]s.manufacturing_operations mo ON mo.id=op.operation_id AND mo.status='active'
 JOIN %[1]s.process_routes rt ON rt.id=op.route_id AND rt.status='active' WHERE rt.id=g.process_route_id AND lower(mo.code)='grind')
), drip AS (
 SELECT d.*,coalesce(nullif(d.variant_loss,0),i.material_loss_rate,0) AS drip_loss,p.name,op.operation_id,op.id AS step_id,mo.name AS operation_name,i.qty_per_unit * CASE lower(i.consume_unit) WHEN 'kg' THEN 1000 WHEN '千克' THEN 1000 WHEN '公斤' THEN 1000 ELSE 1 END AS fill_grams
 FROM variant d JOIN %[1]s.products p ON p.id=d.output_id AND p.active AND coalesce(p.customer_id,0)=0 AND p.visibility='public'
 JOIN %[1]s.production_bom_version_items i ON i.version_id=d.version_id AND i.variant_id=d.variant_id AND i.material_id=d.main_input_material_id AND i.qty_per_unit>0
 JOIN %[1]s.process_routes rt ON rt.id=d.route_id AND rt.status='active'
 JOIN %[1]s.process_route_operations op ON op.route_id=rt.id
 JOIN %[1]s.manufacturing_operations mo ON mo.id=op.operation_id AND mo.status='active' AND lower(mo.code)='drip'
 WHERE lower(i.consume_unit) IN ('g','kg','克','千克','公斤') AND d.output_unit='袋'
 AND NOT EXISTS(SELECT 1 FROM %[1]s.production_bom_version_items extra
 LEFT JOIN %[1]s.materials m ON m.id=extra.material_id WHERE extra.version_id=d.version_id AND extra.variant_id=d.variant_id
 AND (m.id IS NULL OR coalesce(m.owner_customer_id,0)<>0 OR m.deprecated_at IS NOT NULL OR (extra.id<>i.id AND NOT (m.kind IN ('pack','packaging') OR (m.kind='other' AND NOT m.is_semi_finished AND lower(extra.consume_unit) IN ('pic','pcs','个','袋','只','枚','张','件'))))))
), matched AS (
 SELECT s.output_id AS source_product,s.bom_spec_id AS source_spec,s.variant_id AS source_variant,s.version_id AS source_version,
        s.net_grams,s.main_input_material_id AS bean,g.version_id AS grind_version,g.output_id AS powder,
        g.powder_grams*g.yield_rate*(1-g.grind_loss)/g.bean_grams AS grind_rate,
        d.output_id,d.name,d.version_id,d.bom_spec_id,d.variant_id,d.fill_grams/d.output_qty AS bag_grams,
        d.fill_grams/d.output_qty/NULLIF(d.yield_rate*(1-d.drip_loss),0) AS powder_per_bag,d.route_id,d.operation_id,d.step_id,d.operation_name
 FROM source s JOIN grind g ON g.bean=s.main_input_material_id JOIN drip d ON d.main_input_material_id=g.output_id
)
SELECT source_product,source_spec,source_variant,source_version,net_grams::bigint,bean,grind_version,powder,grind_rate::float8,
 output_id,name,version_id,bom_spec_id,variant_id,bag_grams::bigint,powder_per_bag::float8,route_id,operation_id,step_id,operation_name,
 count(*) OVER(PARTITION BY source_variant,bag_grams)>1 AS ambiguous
FROM matched WHERE net_grams=trunc(net_grams) AND net_grams>0 AND bag_grams=trunc(bag_grams) AND bag_grams>0 AND powder_per_bag>0 AND grind_rate>0 AND grind_rate<=1
ORDER BY source_variant,bag_grams,variant_id,grind_version
