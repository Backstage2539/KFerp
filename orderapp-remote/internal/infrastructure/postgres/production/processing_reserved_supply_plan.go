package production

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"math"
	app "orderapp/internal/application/production"
	domain "orderapp/internal/domain/production"
	"orderapp/internal/infrastructure/postgres/customerstock"
)

// Quantities g and n are in the consumer component's units. The source
// conversion is frozen when the customer books the output.
type processingPlanClaim struct {
	id, consumer, customer, component, componentSpec, product, spec, variant, rawMaterial, supplier, supplierPlan, supplierWork, g, n int64
	kind, unit, warehouse, workNo                                                                                                     string
	factor, received, needed                                                                                                          float64
}

// Planning receives a claim already measured in whole grams or pieces. Restore
// those integers after converting from the upstream unit without rounding twice.
func measuredProcessingSource(qty float64, unit string) (int64, int64) {
	if scale := productionWeightUnitGrams(unit); scale > 0 {
		return int64(math.Round(qty * scale)), 0
	}
	return 0, int64(math.Round(qty))
}

func loadProcessingPlanClaimsTx(ctx context.Context, tx pgx.Tx, schema string, roots []app.ProductionPlanItem) ([]processingPlanClaim, error) {
	ids := []int64{}
	for _, r := range roots {
		if r.ProcessingRequestItemID > 0 {
			ids = append(ids, r.ProcessingRequestItemID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	present, err := schemaColumnExistsTx(ctx, tx, schema, "customer_processing_supply_reservations", "source_received_qty")
	if err != nil || !present {
		return nil, err
	}
	unit := "COALESCE(i.inventory_unit,'g')"
	requiredSource := customerstock.ProcessingSourceQuantitySQL("s", "required", unit)
	convertedSource := customerstock.ProcessingSourceQuantitySQL("s", "converted", unit)
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT s.id,s.consumer_request_item_id,s.customer_id,s.component_type,s.component_id,s.component_bom_spec_id,s.supplier_product_id,s.supplier_bom_spec_id,COALESCE((to_jsonb(s)->>'supplier_bom_variant_id')::bigint,0),COALESCE((to_jsonb(s)->>'supplier_material_id')::bigint,0),COALESCE(s.supplier_request_item_id,0),COALESCE(i.production_plan_item_id,0),COALESCE(w.id,0),COALESCE(w.work_order_no,''),COALESCE(NULLIF(s.source_warehouse,''),i.target_warehouse,''),COALESCE(i.inventory_unit,'g'),s.supplier_unit_factor::float8,GREATEST(0,s.source_received_qty-%[2]s)::float8,(%[3]s-%[2]s)::float8,(s.required_g-s.converted_g),(s.required_units-s.converted_units)
 FROM %[1]s.customer_processing_supply_reservations s LEFT JOIN %[1]s.processing_job_request_items i ON i.id=s.supplier_request_item_id AND i.product_id=s.supplier_product_id AND i.bom_spec_id=s.supplier_bom_spec_id AND EXISTS(SELECT 1 FROM %[1]s.processing_job_requests p WHERE p.id=i.request_id AND p.customer_id=s.customer_id)
 LEFT JOIN %[1]s.work_orders w ON w.id=i.linked_work_order_id AND w.processing_request_item_id=i.id AND w.customer_id=s.customer_id AND w.status NOT IN ('cancelled','stopped','completed')
 WHERE s.consumer_request_item_id=ANY($1) AND s.status IN ('reserved','partially_converted','shortfall') ORDER BY s.created_at,s.id`, schema, convertedSource, requiredSource), ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (processingPlanClaim, error) {
		var c processingPlanClaim
		err := row.Scan(&c.id, &c.consumer, &c.customer, &c.kind, &c.component, &c.componentSpec, &c.product, &c.spec, &c.variant, &c.rawMaterial, &c.supplier, &c.supplierPlan, &c.supplierWork, &c.workNo, &c.warehouse, &c.unit, &c.factor, &c.received, &c.needed, &c.g, &c.n)
		return c, err
	})
}

func processingScopedItemKey(item app.ProductionPlanItem) string {
	var frozen struct {
		Key string `json:"processing_graph_key"`
	}
	_ = json.Unmarshal([]byte(item.SalesSpecSnapshotJSON), &frozen)
	if frozen.Key != "" {
		return frozen.Key
	}
	typ, id := item.OutputType, item.OutputProductID
	if typ == "material" {
		id = item.OutputMaterialID
	}
	return manufacturingItemIdentityKey(typ, id, item.BomSpecID)
}

func applyProcessingPlanClaims(e *manufacturingExpansion, boms []domain.ManufacturingBOM, claims []processingPlanClaim, available, inflight map[string]float64) ([]domain.ManufacturingBOM, error) {
	if len(claims) == 0 {
		return boms, nil
	}
	result := append([]domain.ManufacturingBOM{}, boms...)
	recipeIndex := map[string]int{}
	sourceRoots := map[int64]app.ProductionPlanItem{}
	for i, b := range boms {
		recipeIndex[b.Output.Key()] = i
	}
	for _, r := range e.Roots {
		if r.ProcessingRequestItemID > 0 {
			sourceRoots[r.ProcessingRequestItemID] = r
		}
	}
	for i, b := range boms {
		r, ok := e.Roots[b.Output.Key()]
		if !ok || r.ProcessingRequestItemID == 0 {
			continue
		}
		result[i].Components = append([]domain.ManufacturingBOMComponent{}, b.Components...)
		for j, component := range b.Components {
			match := []processingPlanClaim{}
			kind := component.Item.Type
			if kind == "product" {
				kind = "finished_product"
			}
			for _, c := range claims {
				if c.consumer == r.ProcessingRequestItemID && c.customer == r.CustomerID && c.kind == kind && c.component == component.Item.ID && c.componentSpec == component.Item.BomSpecID {
					match = append(match, c)
				}
			}
			if len(match) == 0 {
				continue
			}
			original := component.Item.Key()
			component.Item.Scope = fmt.Sprintf("processing:%d:%s:%d", r.ProcessingRequestItemID, kind, component.Item.ID)
			var ground, inTransit float64
			var totalG, totalN, stockVariant int64
			raw := component.Item
			var recipe domain.ManufacturingBOM
			scopedIndex, hasFrozenRecipe := recipeIndex[component.Item.Key()]
			if kind == "material" {
				index, ok := recipeIndex[original]
				if hasFrozenRecipe {
					index, ok = scopedIndex, true
				}
				if ok {
					recipe = boms[index]
				}
				if !ok || len(recipe.Components) != 1 {
					return nil, fmt.Errorf("预约的%s缺少单一来源的加工配方", component.Item.Name)
				}
				raw = recipe.Components[0].Item
				raw.Scope = component.Item.Scope + ":input"
			}
			e.Specs[component.Item.Key()] = e.Specs[original]
			e.Owners[component.Item.Key()] = r.CustomerID
			e.Owners[raw.Key()] = r.CustomerID
			e.Specs[raw.Key()] = e.Specs[manufacturingItemIdentityKey(raw.Type, raw.ID, raw.BomSpecID)]
			for _, c := range match {
				matches := raw.Type == "product" && raw.ID == c.product && raw.BomSpecID == c.spec && c.rawMaterial == 0
				if raw.Type == "material" {
					matches = c.rawMaterial > 0 && raw.ID == c.rawMaterial && c.product == 0
				}
				if !matches || c.factor <= 0 {
					return nil, fmt.Errorf("预约的上游成品规格与冻结配方不一致")
				}
				if c.variant > 0 {
					if stockVariant > 0 && stockVariant != c.variant {
						return nil, fmt.Errorf("同一道研磨工序的预约熟豆版本不一致")
					}
					stockVariant = c.variant
				}
				totalG += c.g
				totalN += c.n
				units := c.needed
				// The physical-stock booking records its raw input in grams, while an
				// order-linked booking records the original supplier's inventory unit.
				factor := productionWeightUnitGrams(c.unit)
				toRaw := func(q float64) float64 {
					if f := productionWeightUnitGrams(raw.Unit); f > 0 {
						return q * factor / f
					}
					return q
				}
				received := math.Min(c.received, units)
				if kind == "finished_product" {
					received = 0
				} // converted stock has already been subtracted from c.g and c.n.
				ground += toRaw(received)
				pending := toRaw(units - received)
				if pending <= 0 {
					continue
				}
				supplier := pendingMaterialSupply{ID: c.supplierWork, PlanItemID: c.supplierPlan, No: c.workNo, OwnerID: r.CustomerID, Warehouse: c.warehouse, ProcessingSupplier: c.supplier}
				if sr, ok := sourceRoots[c.supplier]; ok {
					if sr.CustomerID != r.CustomerID {
						return nil, fmt.Errorf("预约上游客户不符")
					}
					supplier.PlanItemID = sr.ID
				}
				if supplier.ID == 0 {
					if _, same := sourceRoots[c.supplier]; !same {
						return nil, fmt.Errorf("请先排产并发布已预约的上游加工单明细 %d，或将它与下游放入同一计划", c.supplier)
					}
				}
				supplier.G, supplier.Units = measuredProcessingSource(pending, raw.Unit)
				options := e.Supplies[raw.Key()]
				merged := false
				for k := range options {
					if options[k].ProcessingSupplier == supplier.ProcessingSupplier {
						options[k].G += supplier.G
						options[k].Units += supplier.Units
						merged = true
						break
					}
				}
				if !merged {
					options = append(options, supplier)
				}
				e.Supplies[raw.Key()] = options
				inTransit += pending
			}
			projected := manufacturingQtyFromCanonical(totalG, totalN, component.Item.Unit)
			if kind == "material" {
				recipe.Output = component.Item
				// The booked projection fixes the input required from each source even if a
				// newer default process changes. The executable child retains its frozen BOM.
				recipe.OutputQty = projected
				recipe.GrossRatioGrams = false
				if stockVariant > 0 {
					raw.BomVariantID = stockVariant
				}
				recipe.Components = []domain.ManufacturingBOMComponent{{Item: raw, Qty: ground + inTransit}}
				if projected <= 0 || ground+inTransit <= 0 {
					return nil, fmt.Errorf("预约加工数量无效")
				}
				if hasFrozenRecipe {
					result[scopedIndex] = recipe
				} else {
					result = append(result, recipe)
					e.Bases[component.Item.Key()] = e.Bases[original]
				}
				if stockVariant > 0 {
					basis := e.Bases[component.Item.Key()]
					var rows []materialSnapshotRow
					if err := json.Unmarshal([]byte(basis.Snapshot), &rows); err != nil {
						return nil, err
					}
					found := false
					for i := range rows {
						line := &rows[i]
						if line.ComponentProductID == raw.ID && line.ComponentBomSpecID == raw.BomSpecID {
							line.ComponentBomVariantID = stockVariant
							found = true
						}
					}
					if !found {
						return nil, fmt.Errorf("冻结的研磨配方缺少预约熟豆规格")
					}
					snapshot, err := json.Marshal(rows)
					if err != nil {
						return nil, err
					}
					basis.Snapshot = string(snapshot)
					e.Bases[component.Item.Key()] = basis
				}
				available[component.Item.Key()] = math.Max(0, component.Qty-projected)
				available[raw.Key()] = ground
			} else {
				available[raw.Key()] = math.Max(0, component.Qty-inTransit)
			}
			inflight[raw.Key()] = inTransit
			result[i].Components[j] = component
		}
	}
	return result, nil
}

func restrictProcessingPickedSourceTx(ctx context.Context, tx pgx.Tx, schema string, s *app.ProductionPlanComponentSource) error {
	var consumer, material int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE((sales_spec_snapshot_json->>'processing_consumer_request_item_id')::bigint,0),output_material_id FROM %s.production_plan_items WHERE id=$1`, schema), s.ProductionPlanItemID).Scan(&consumer, &material); err != nil {
		return err
	}
	if consumer == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT h.warehouse,sum(h.source_g)::bigint,COALESCE(MAX((to_jsonb(b)->>'supplier_bom_variant_id')::bigint),0) FROM %[1]s.customer_processing_supply_reservations b JOIN %[1]s.customer_processing_supply_batch_holds h ON h.reservation_id=b.id WHERE b.consumer_request_item_id=$1 AND b.customer_id=$2 AND b.component_id=$3 AND (CASE WHEN $6='material' THEN COALESCE((to_jsonb(b)->>'supplier_material_id')::bigint,0) ELSE b.supplier_product_id END)=$4 AND b.supplier_bom_spec_id=$5 AND b.status<>'released' GROUP BY h.warehouse`, schema), consumer, s.SourceOwnerCustomerID, material, s.ComponentID, s.ComponentBOMSpecID, s.ComponentType)
	if err != nil {
		return err
	}
	defer rows.Close()
	warehouses := map[string]int64{}
	for rows.Next() {
		var wh string
		var g, variant int64
		if err = rows.Scan(&wh, &g, &variant); err != nil {
			return err
		}
		if variant > 0 && variant != s.ComponentBOMVariantID {
			return fmt.Errorf("已预约的熟豆版本与研磨工序不符")
		}
		warehouses[wh] = g
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if len(warehouses) == 0 {
		if s.ComponentType == "material" {
			return fmt.Errorf("前道原料「%s」缺少客户预约来源", s.ComponentName)
		}
		return nil
	}
	allowed := []app.ProductionPlanComponentSourceOption{}
	for _, o := range s.Options {
		if o.OwnerCustomerID != s.SourceOwnerCustomerID {
			continue
		}
		if g, ok := warehouses[o.Warehouse]; ok {
			o.AvailableG = min(o.AvailableG, g)
			allowed = append(allowed, o)
		} else if o.Warehouse == "wip" && s.ComponentType != "material" {
			allowed = append(allowed, o)
		}
	}
	s.Options = allowed
	return nil
}
