package customerportal

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"math"
	app "orderapp/internal/application/customerportal"
	pgm "orderapp/internal/infrastructure/postgres/manufacturing"
	prod "orderapp/internal/infrastructure/postgres/production"
	"slices"
)

// A catalogue edge comes from an exact, currently published variant. A carton
// refers to a specific single-bag product AND specification, never its label.
type roastEdge struct {
	Config                               app.ProcessingWorkOrderType
	MaterialID, GroundID, ParentID, Bags int64
	Kind                                 string
}

// Match a single processing step on the current published recipe. A route
// can also contain sorting or other operations before or after roasting.
// Use the same resolution for the catalogue and for the frozen plan.
const roastRouteSteps = `WITH matching_steps AS (
 SELECT p.route_id,o.id operation_id,coalesce(o.status='active',false) active,
 CASE WHEN coalesce(nullif(trim(o.name),''),p.operation) ~ '烘焙|烘烤' OR lower(trim(o.code)) IN ('roast','roasting') THEN 'roast'
      WHEN coalesce(nullif(trim(o.name),''),p.operation) ~ '研磨|磨粉' OR lower(trim(o.code)) IN ('grind','grinding') THEN 'grind'
 END step
 FROM %[1]s.process_route_operations p
 JOIN %[1]s.process_routes route ON route.id=p.route_id AND route.status='active'
 LEFT JOIN %[1]s.manufacturing_operations o ON o.id=p.operation_id
 ), route_steps AS (
 SELECT route_id, min(operation_id) FILTER (WHERE step IS NOT NULL) operation_id, min(step) step
 FROM matching_steps GROUP BY route_id HAVING bool_and(active) AND count(step)=1
 )`

func (r Repository) roastCatalogTx(ctx context.Context, tx pgx.Tx, customer int64) (map[int64]roastEdge, error) {
	const query = roastRouteSteps + `, available AS (
 SELECT t.id,v.config,c.id product,variant.id variant,variant.bom_spec_id spec,variant.inventory_unit unit,c.product_kind
 FROM %[1]s.processing_work_order_types t
 JOIN %[1]s.processing_work_order_type_versions v ON v.id=t.published_version_id AND v.type_id=t.id
 JOIN %[1]s.products c ON c.id=(v.config->>'product_id')::bigint AND c.active AND c.is_processing_product AND c.customer_id=$1
 JOIN %[1]s.production_bom_output_bindings b ON b.output_type='product' AND b.output_id=c.id AND b.is_default
 JOIN %[1]s.production_boms bom ON bom.id=b.bom_id AND bom.status='active' AND bom.output_type='product' AND bom.output_product_id=c.id
 JOIN %[1]s.production_bom_versions ver ON ver.id=b.bom_version_id AND ver.bom_id=bom.id AND ver.status='published'
 JOIN %[1]s.production_bom_version_variants variant ON variant.version_id=ver.id AND variant.id=(v.config->>'bom_variant_id')::bigint AND variant.bom_spec_id=(v.config->>'bom_spec_id')::bigint
 WHERE t.active AND v.config->'customer_ids' @> to_jsonb(ARRAY[$1::bigint])
 ), semi AS (
 SELECT m.id,ver.id version,rs.step FROM %[1]s.materials m
 JOIN %[1]s.production_bom_output_bindings b ON b.output_type='material' AND b.output_id=m.id AND b.is_default
 JOIN %[1]s.production_boms bom ON bom.id=b.bom_id AND bom.status='active' AND bom.output_type='material' AND bom.output_material_id=m.id
 JOIN %[1]s.production_bom_versions ver ON ver.id=b.bom_version_id AND ver.bom_id=bom.id AND ver.status='published'
 JOIN route_steps rs ON rs.route_id=ver.process_route_id
 WHERE m.deprecated_at IS NULL AND m.is_semi_finished AND m.owner_customer_id=$1
 ), roasted AS (
 SELECT DISTINCT s.id FROM semi s JOIN %[1]s.production_bom_version_items i ON i.version_id=s.version AND COALESCE(i.variant_id,0)=0
 JOIN %[1]s.materials m ON m.id=i.material_id AND NOT m.is_semi_finished
 WHERE s.step='roast' AND m.deprecated_at IS NULL AND coalesce(m.owner_customer_id,0) IN (0,$1)
 AND coalesce(i.component_type,'material')='material'
 ), source AS (
 SELECT id roasted_id,id material_id,0::bigint grind_id FROM roasted
 UNION ALL SELECT r.id,s.id,s.id FROM semi s JOIN %[1]s.production_bom_version_items i ON i.version_id=s.version AND COALESCE(i.variant_id,0)=0 JOIN roasted r ON r.id=i.material_id
 WHERE s.step='grind' AND s.id<>r.id AND coalesce(i.component_type,'material')='material'
 ), bags AS (
 SELECT a.*,s.*,CASE WHEN s.grind_id>0 OR a.product_kind='drip_bag' THEN 'filter' ELSE 'bean' END kind FROM available a
 JOIN %[1]s.production_bom_version_items i ON i.variant_id=a.variant AND COALESCE(i.component_type,'material') NOT IN ('product','finished_product')
 JOIN source s ON s.material_id=i.material_id WHERE a.unit IN ('袋','包','条')
 )
 SELECT config,roasted_id,grind_id,0::bigint,0::bigint,kind FROM bags
 UNION ALL SELECT a.config,b.roasted_id,b.grind_id,b.id,i.qty_per_unit::bigint,'carton' FROM available a
 JOIN %[1]s.production_bom_version_items i ON i.variant_id=a.variant AND i.component_type IN ('product','finished_product')
 JOIN bags b ON b.product=i.component_product_id AND b.spec=i.component_bom_spec_id AND b.kind='filter'
 WHERE a.unit='盒' AND i.qty_per_unit>0 AND i.qty_per_unit=trunc(i.qty_per_unit)`
	rows, err := tx.Query(ctx, fmt.Sprintf(query, r.schema), customer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[int64]roastEdge{}
	for rows.Next() {
		var e roastEdge
		if err = rows.Scan(&e.Config, &e.MaterialID, &e.GroundID, &e.ParentID, &e.Bags, &e.Kind); err != nil {
			return nil, err
		}
		if _, dup := result[e.Config.ID]; dup {
			e.Kind = "ambiguous"
		}
		result[e.Config.ID] = e
	}
	return result, rows.Err()
}

type roastMaterial struct {
	ID, VersionID, OperationID int64
	Unit                       string
	Inputs                     []portalProcessingMaterialSnapshotRow
	Rate                       float64 // input grams per output gram
}

func (r Repository) roastMaterialTx(ctx context.Context, tx pgx.Tx, customer, id, source int64) (roastMaterial, error) {
	m := roastMaterial{ID: id}
	rows, err := tx.Query(ctx, fmt.Sprintf(roastRouteSteps+` SELECT v.id,m.unit,rs.operation_id,
 i.material_id,x.name,x.unit,coalesce(nullif(i.consume_unit,''),'ratio_pct'),i.qty_per_unit::float8,i.ratio_pct::float8,coalesce(nullif(i.material_loss_rate,0),v.material_loss_rate,0)::float8,coalesce(x.owner_customer_id,0)
 FROM %[1]s.production_bom_output_bindings b
 JOIN %[1]s.production_bom_versions v ON v.id=b.bom_version_id AND v.status='published' AND v.bom_id=b.bom_id
 JOIN %[1]s.production_boms bom ON bom.id=b.bom_id AND bom.output_type='material' AND bom.output_material_id=b.output_id AND bom.status='active'
 JOIN route_steps rs ON rs.route_id=v.process_route_id AND rs.step=CASE WHEN $3::bigint=0 THEN 'roast' ELSE 'grind' END
 JOIN %[1]s.materials m ON m.id=b.output_id AND m.owner_customer_id=$2 AND m.is_semi_finished AND m.deprecated_at IS NULL
 JOIN %[1]s.production_bom_version_items i ON i.version_id=v.id AND coalesce(i.variant_id,0)=0
 JOIN %[1]s.materials x ON x.id=i.material_id AND x.deprecated_at IS NULL
 WHERE b.output_type='material' AND b.output_id=$1 AND b.is_default ORDER BY i.id FOR SHARE OF b,bom,v,m,x`, r.schema), id, customer, source)
	if err != nil {
		return m, err
	}
	defer rows.Close()
	for rows.Next() {
		l := portalProcessingMaterialSnapshotRow{ComponentType: "material", Source: "bom", OutputQty: 1, LossCalculationMode: "yield_denominator"}
		var owner int64
		if err = rows.Scan(&m.VersionID, &m.Unit, &m.OperationID, &l.MaterialID, &l.MaterialName, &l.Unit, &l.ConsumeUnit, &l.QtyPerUnit, &l.RatioPct, &l.MaterialLossRate, &owner); err != nil {
			return m, err
		}
		if owner != 0 && owner != customer || source != 0 && l.MaterialID != source {
			return m, app.ErrWorkOrderTypeUnavailable
		}
		l.OutputUnit = m.Unit
		l.OwnerType = "customer"
		if owner == 0 {
			l.OwnerType = "factory"
		}
		l.InputIncludesMaterialLoss = l.ConsumeUnit == "ratio_pct" && l.MaterialLossRate > 0
		g, _, err := processingMaterialRates(l)
		if err != nil || g <= 0 || portalProcessingWeightUnitGrams(m.Unit) == 0 {
			return m, app.ProcessingQuantityError("请核对烘焙或研磨配方的重量和损耗")
		}
		m.Rate += g / portalProcessingWeightUnitGrams(m.Unit)
		m.Inputs = append(m.Inputs, l)
	}
	if err = rows.Err(); err != nil {
		return m, err
	}
	if m.OperationID == 0 || m.Rate < 1-1e-8 || source != 0 && len(m.Inputs) != 1 {
		return m, app.ProcessingQuantityError("请核对熟豆或研磨配方和生产工序")
	}
	return m, nil
}

type roastProduct struct {
	Edge     roastEdge
	Identity portalProcessingOutputIdentity
	Option   app.RoastOption
	Grind    roastMaterial
	Minimums []pgm.ProcessingMinimum
	DirectG  float64
}
type roastWork struct {
	Batch    *app.RoastPreview
	Plan     prod.RoastBatchPlan
	Raw      roastMaterial
	Products map[int64]roastProduct
	Ordered  []roastProduct
}

func (r Repository) roastOptionsTx(ctx context.Context, tx pgx.Tx, cmd app.CreateProcessingRequestCommand, edges map[int64]roastEdge) (*roastWork, error) {
	root := edges[cmd.WorkOrderTypeID]
	if root.Kind != "bean" || cmd.RoastBatch == nil {
		return nil, app.ProcessingQuantityError("请从咖啡烘焙选择包装规格和烘焙数量")
	}
	raw, err := r.roastMaterialTx(ctx, tx, cmd.CustomerID, root.MaterialID, 0)
	if err != nil {
		return nil, err
	}
	caps, err := pgm.RoastCapacityGrams(ctx, tx, r.schema, raw.OperationID)
	if err != nil {
		return nil, err
	}
	b := &app.RoastPreview{InputG: cmd.RoastBatch.InputG, Custom: cmd.RoastBatch.Custom, CapacityG: caps, Lines: []app.RoastLine{}, Options: []app.RoastOption{}}
	// Both modes use one gram quantity. Legacy orders are always presets, so
	// retiring a preset cannot silently reclassify it as a custom batch.
	switch {
	case len(caps) == 0:
		b.Error = "暂无可用的烘焙档位，请联系工厂"
	case b.Custom && b.InputG <= caps[0]:
		return nil, app.ProcessingQuantityError(fmt.Sprintf("自定义烘焙数量必须大于最低产能 %g kg", float64(caps[0])/1000))
	case b.InputG > 1<<53-1:
		return nil, app.ProcessingQuantityError("请核对烘焙数量")
	case !b.Custom && b.InputG != 0 && !slices.Contains(caps, b.InputG):
		return nil, app.ProcessingQuantityError("烘焙档位已变更，请重新选择")
	case b.InputG > 0:
		b.OutputG = int64(math.Floor(float64(b.InputG)/raw.Rate + 1e-8))
	}
	w := &roastWork{Batch: b, Raw: raw, Products: map[int64]roastProduct{}, Plan: prod.RoastBatchPlan{
		CustomerID: cmd.CustomerID, InputG: b.InputG, Custom: b.Custom, RoastedG: b.OutputG,
		RoastMaterialID: raw.ID, RoastOperationID: raw.OperationID,
	}}
	ids := []int64{}
	for id, e := range edges {
		if e.MaterialID == raw.ID && e.Kind != "ambiguous" {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	for _, kind := range []string{"bean", "filter", "carton"} {
		for _, id := range ids {
			e := edges[id]
			if e.Kind != kind {
				continue
			}
			identity, err := r.privateProcessingOutputTx(ctx, tx, cmd.CustomerID, e.Config)
			if err != nil {
				return nil, err
			}
			row, err := r.resolveProcessingBOMSpecTargetTx(ctx, tx, identity, 1)
			if err != nil {
				return nil, err
			}
			o := app.RoastOption{TypeID: id, ProductID: identity.ProductID, BomSpecID: identity.BomSpecID, ProductName: identity.ProductName, SpecName: identity.SpecName, Kind: kind, WeightG: int64(math.Round(identity.OutputGrams)), BagsPerBox: e.Bags, ParentTypeID: e.ParentID}
			p := roastProduct{Identity: identity, Edge: e}
			if kind == "carton" {
				o.WeightG = w.Products[e.ParentID].Option.WeightG
			} else {
				mat := raw.ID
				if e.GroundID != 0 {
					mat = e.GroundID
					p.Grind, err = r.roastMaterialTx(ctx, tx, cmd.CustomerID, mat, raw.ID)
					if err != nil {
						return nil, err
					}
				}
				for _, n := range row.Materials {
					if n.ComponentType == "material" && n.MaterialID == mat {
						p.DirectG += n.GramsPerOutput
					}
				}
				if p.DirectG <= 0 {
					continue
				}
				if o.WeightG == 0 {
					o.WeightG = int64(math.Round(p.DirectG))
				}
				o.ConsumptionG = p.DirectG
				if e.GroundID != 0 {
					o.ConsumptionG *= p.Grind.Rate
				}
			}
			var op int64
			err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT coalesce((SELECT pro.operation_id FROM %[1]s.production_bom_version_variants vr JOIN %[1]s.production_bom_versions v ON v.id=vr.version_id
 JOIN %[1]s.process_route_operations pro ON pro.route_id=coalesce(nullif(vr.process_route_id,0),v.process_route_id)
 JOIN %[1]s.process_routes route ON route.id=pro.route_id AND route.status='active'
 WHERE vr.id=$1 AND pro.operation_id>0 ORDER BY pro.seq DESC,pro.id DESC LIMIT 1),0)`, r.schema), identity.BomVariantID).Scan(&op)
			if err != nil {
				return nil, err
			}
			if op > 0 && o.WeightG > 0 {
				p.Minimums, err = pgm.ProcessingMinimums(ctx, tx, r.schema, op, pgm.ProcessingSpec{Kind: kind, WeightG: o.WeightG, Unit: identity.InventoryUnit, BagsPerBox: e.Bags, BomSpecID: identity.BomSpecID})
				if err != nil {
					return nil, err
				}
				if len(p.Minimums) > 0 {
					o.MinimumQty = p.Minimums[0].MinimumQty
				}
			}
			p.Option = o
			w.Products[id] = p
			b.Options = append(b.Options, o)
		}
	}
	allocateRoast(b, cmd.WorkOrderTypeID, cmd.RoastBatch.Lines)
	return w, nil
}
