package customerportal

import (
	"context"
	"encoding/json"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"
	bom "orderapp/internal/application/bom"
	app "orderapp/internal/application/customerportal"
	"orderapp/internal/application/sales"
	prod "orderapp/internal/infrastructure/postgres/production"
)

type workOrderRecipe struct {
	config                             app.ProcessingWorkOrderType
	source                             app.ProcessingStockSource
	sourceKind, sourceName, sourceUnit string
	specKey, specName                  string
	packaging                          []bom.ProductionBomDraftItem
	logistics                          *float64
}

func (p workOrderRecipe) needsGrinding() bool {
	return p.config.OutputKind == "drip" && p.sourceKind == "roasted"
}
func (p workOrderRecipe) inputRate() float64 {
	rate := float64(p.config.OutputGrams) / p.config.YieldRate
	if p.config.OutputKind == "bulk_roasted" {
		return rate
	}
	// Canonical BOM fixed quantities are stored to six decimals of their consumption unit.
	grams := 1.0
	if !p.needsGrinding() && isWorkOrderProductSource(p.source) {
		grams = portalProcessingWeightUnitGrams(p.sourceUnit)
	}
	return math.Round(rate/grams*1e6) * grams / 1e6
}
func (p workOrderRecipe) sourceRate() float64 {
	if p.needsGrinding() {
		return p.inputRate() / p.config.GrindYieldRate
	}
	return p.inputRate()
}

func (r Repository) loadTypeRecipeTx(ctx context.Context, tx pgx.Tx, cmd app.CreateProcessingRequestCommand) (workOrderRecipe, error) {
	cfg, err := r.processingWorkOrderTypeTx(ctx, tx, cmd.CustomerID, cmd.WorkOrderTypeID, cmd.TypeVersionID)
	if err != nil {
		return workOrderRecipe{}, err
	}
	if err = cfg.ValidatePublication(); err != nil {
		return workOrderRecipe{}, err
	}
	if err = validateProcessingQuantity(cmd.Qty, cfg.OutputUnit); err != nil {
		return workOrderRecipe{}, err
	}
	if cmd.StockSource == nil {
		return workOrderRecipe{}, app.ErrProcessingStockRouteUnavailable
	}
	p := workOrderRecipe{config: cfg, source: *cmd.StockSource, specName: "散装熟豆"}
	p.sourceKind, err = r.workOrderTypeSourceTx(ctx, tx, cmd.CustomerID, cfg.InputKind, p.source, cmd.FulfillmentOrder || cmd.ProductionPlanning)
	if err != nil {
		return p, err
	}
	if isWorkOrderProductSource(p.source) {
		err = tx.QueryRow(ctx, fmt.Sprintf("SELECT p.name,COALESCE(NULLIF(v.inventory_unit,''),s.inventory_unit) FROM %[1]s.products p JOIN %[1]s.production_bom_version_variants v ON v.id=$2 JOIN %[1]s.production_bom_specs s ON s.id=v.bom_spec_id WHERE p.id=$1", r.schema), p.source.ItemID, p.source.BomVariantID).Scan(&p.sourceName, &p.sourceUnit)
	} else {
		err = tx.QueryRow(ctx, fmt.Sprintf("SELECT name,unit FROM %s.materials WHERE id=$1", r.schema), p.source.ItemID).Scan(&p.sourceName, &p.sourceUnit)
	}
	if err != nil {
		return p, err
	}
	if portalProcessingWeightUnitGrams(p.sourceUnit) == 0 {
		return p, app.ErrProcessingStockRouteUnavailable
	}
	if cfg.SpecTemplateVariantID > 0 {
		if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT spec_key,name,logistics_weight_g::float8 FROM %s.production_bom_spec_template_variants WHERE id=$1 AND version_id=$2", r.schema), cfg.SpecTemplateVariantID, cfg.SpecTemplateVersionID).Scan(&p.specKey, &p.specName, &p.logistics); err != nil {
			return p, err
		}
		rows, e := tx.Query(ctx, fmt.Sprintf(`SELECT i.material_id,i.component_type,i.consume_unit,i.qty_per_unit::float8,i.ratio_pct::float8,i.material_loss_rate::float8,
     coalesce(lower(trim(m.kind)) IN ('pack','packaging','packaging_material','package','packing','包材','包装材料') AND m.owner_customer_id IN(0,$2) AND m.deprecated_at IS NULL,false)
     FROM %[1]s.production_bom_spec_template_variant_items i LEFT JOIN %[1]s.materials m ON m.id=i.material_id
     WHERE i.variant_id=$1 AND NOT i.is_main_input ORDER BY i.sort_order,i.id`, r.schema), cfg.SpecTemplateVariantID, cmd.CustomerID)
		if e != nil {
			return p, e
		}
		p.packaging, e = pgx.CollectRows(rows, func(row pgx.CollectableRow) (bom.ProductionBomDraftItem, error) {
			var it bom.ProductionBomDraftItem
			var allowed bool
			e := row.Scan(&it.MaterialID, &it.ComponentType, &it.ConsumeUnit, &it.QtyPerUnit, &it.RatioPct, &it.MaterialLossRate, &allowed)
			if e == nil && (!allowed || it.ComponentType != "material") {
				e = fmt.Errorf("规格与包材模板含非包材或不属于当前客户的用料，请核对代加工配置")
			}
			return it, e
		})
		if e != nil {
			return p, e
		}
	}
	return p, nil
}

func (r Repository) previewNewTypeRecipeTx(ctx context.Context, tx pgx.Tx, cmd app.CreateProcessingRequestCommand, p workOrderRecipe) (preparedProcessingRequest, error) {
	warehouse, err := r.processingWarehouseForCustomerTx(ctx, tx, cmd.CustomerID)
	if err != nil {
		return preparedProcessingRequest{}, err
	}
	c := p.config
	item := app.ProcessingRequestItem{LineNo: 1, ProductName: p.sourceName + " · " + c.Name, SpecName: p.specName, InventoryUnit: c.OutputUnit, Qty: cmd.Qty, TargetWarehouse: warehouse, MaxProducibleQty: math.MaxFloat64}
	preview := app.ProcessingRequestPreview{ConfigurationValid: true, MaterialsReady: true, CanSubmit: true}
	full := prod.CustomerProcessingResolvedItem{LineNo: 1, Qty: cmd.Qty, NeedG: int64(math.Ceil(cmd.Qty*float64(c.OutputGrams) - 1e-9))}
	addNeed := func(id int64, name, kind, unit string, spec int64, g, n float64, selected bool) error {
		requiredG, requiredN, e := processingMaterialNeedFromRates(g, n, cmd.Qty)
		if e != nil {
			return e
		}
		need := prod.CustomerProcessingNeed{MaterialID: id, MaterialName: name, ComponentType: kind, ComponentBOMSpecID: spec, Unit: unit, RequiredG: requiredG, RequiredUnits: requiredN, GramsPerOutput: g, UnitsPerOutput: n}
		var available app.ProcessingMaterialPreview
		if selected {
			_, available, e = r.processingStockSupplyTx(ctx, tx, cmd.CustomerID, need, processingStockBinding{Source: p.source, Factor: 1}, false)
			preview.StockInput = &app.ProcessingStockInputPreview{RequiredG: requiredG, AvailableG: available.AvailableG}
			if p.needsGrinding() {
				powderG, _, rateErr := processingMaterialNeedFromRates(p.inputRate(), 0, cmd.Qty)
				if rateErr != nil {
					return rateErr
				}
				requiredG = int64(math.Ceil(float64(powderG)/c.GrindYieldRate - 1e-8))
				need.RequiredG = requiredG
				preview.StockInput.RequiredG = requiredG
			}
		} else {
			_, available, e = r.processingScopedSupplyTx(ctx, tx, cmd.CustomerID, id, kind, spec, 0, false)
		}
		if e != nil {
			return e
		}
		available.MaterialID, available.MaterialName, available.ComponentType, available.Unit = id, name, kind, unit
		available.RequiredG, available.RequiredUnits = requiredG, requiredN
		available.ShortageG = nonnegativeInt64(requiredG - available.AvailableG)
		available.ShortageUnits = nonnegativeInt64(requiredN - available.AvailableUnits)
		if available.ShortageG+available.ShortageUnits > 0 {
			preview.MaterialsReady = false
			preview.CanSubmit = cmd.FulfillmentOrder
		}
		if g > 0 {
			item.MaxProducibleQty = math.Min(item.MaxProducibleQty, maxProcessingQuantity(available.AvailableG, cmd.Qty, requiredG, c.OutputUnit, g))
		}
		if n > 0 {
			item.MaxProducibleQty = math.Min(item.MaxProducibleQty, maxProcessingQuantity(available.AvailableUnits, cmd.Qty, requiredN, c.OutputUnit, n))
		}
		preview.Materials = append(preview.Materials, available)
		full.Materials = append(full.Materials, need)
		return nil
	}
	kind := "material"
	if isWorkOrderProductSource(p.source) {
		kind = "finished_product"
	}
	if err = addNeed(p.source.ItemID, p.sourceName, kind, p.sourceUnit, p.source.BomSpecID, p.sourceRate(), 0, true); err != nil {
		return preparedProcessingRequest{}, err
	}
	for _, pack := range p.packaging {
		var name, unit string
		if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT name,unit FROM %s.materials WHERE id=$1", r.schema), pack.MaterialID).Scan(&name, &unit); err != nil {
			return preparedProcessingRequest{}, err
		}
		g, n, e := processingMaterialRates(portalProcessingMaterialSnapshotRow{MaterialID: pack.MaterialID, ConsumeUnit: pack.ConsumeUnit, QtyPerUnit: pack.QtyPerUnit, RatioPct: pack.RatioPct, MaterialLossRate: pack.MaterialLossRate, OutputUnit: c.OutputUnit, OutputGrams: float64(c.OutputGrams), Unit: unit})
		if e != nil {
			return preparedProcessingRequest{}, e
		}
		if e = addNeed(pack.MaterialID, name, "material", unit, 0, g, n, false); e != nil {
			return preparedProcessingRequest{}, e
		}
	}
	addStep := func(route, step int64, out string) error {
		op := sales.OrderOperationOption{StepID: step, RouteID: route, OutputType: out, ProductionOrder: len(item.Operations) + 1}
		e := tx.QueryRow(ctx, fmt.Sprintf(`SELECT operation_id,operation FROM %s.process_route_operations WHERE route_id=$1 AND id=$2`, r.schema), route, step).Scan(&op.OperationID, &op.OperationName)
		if e == nil {
			item.Operations = append(item.Operations, op)
			item.OperationStepIDs = append(item.OperationStepIDs, step)
		}
		return e
	}
	if p.needsGrinding() {
		if err = addStep(c.GrindRouteID, c.GrindStepID, "material"); err != nil {
			return preparedProcessingRequest{}, err
		}
	}
	if err = addStep(c.RouteID, c.OperationStepID, "product"); err != nil {
		return preparedProcessingRequest{}, err
	}
	item.Materials = preview.Materials
	item.NeedG = full.NeedG
	preview.Items = []app.ProcessingRequestItem{item}
	return r.pricePreparedProcessingRequestTx(ctx, tx, cmd, preparedProcessingRequest{TypeMeasure: p.measure(), Warehouse: warehouse, Preview: preview, Resolved: []prod.CustomerProcessingResolvedItem{full}, Identities: map[int]portalProcessingOutputIdentity{1: {OutputGrams: float64(c.OutputGrams)}}})
}

// typeRecipeMeasure freezes the quantities used to price each selected process during an increase.
type typeRecipeMeasure struct {
	NetGrams   float64 `json:"net_grams"`
	InputGrams float64 `json:"input_grams"`
	GrindYield float64 `json:"grind_yield,omitempty"`
}

func (p workOrderRecipe) measure() *typeRecipeMeasure {
	m := &typeRecipeMeasure{NetGrams: float64(p.config.OutputGrams), InputGrams: p.inputRate()}
	if p.needsGrinding() {
		m.GrindYield = p.config.GrindYieldRate
	}
	return m
}
func (m typeRecipeMeasure) quantities(qty float64) (inputKG, roastedKG, outputKG float64) {
	inputG := math.Ceil(qty*m.InputGrams - 1e-9)
	rawG := inputG
	if m.GrindYield > 0 {
		rawG = math.Ceil(inputG/m.GrindYield - 1e-8)
	}
	return inputG / 1000, rawG / 1000, qty * m.NetGrams / 1000
}
func freezeTypeMeasures(item *prod.CustomerProcessingResolvedItem, measure *typeRecipeMeasure) error {
	var lines []portalProcessingMaterialSnapshotRow
	if err := json.Unmarshal([]byte(item.MaterialSnapshot), &lines); err != nil {
		return err
	}
	for i := range lines {
		if lines[i].StockSource != nil {
			lines[i].WorkOrderMeasure = measure
			break
		}
	}
	raw, err := json.Marshal(lines)
	item.MaterialSnapshot = string(raw)
	return err
}
