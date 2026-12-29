package customerportal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	customerportalapp "orderapp/internal/application/customerportal"
	"orderapp/internal/infrastructure/postgres/orderweight"
	postgresproduction "orderapp/internal/infrastructure/postgres/production"

	"github.com/jackc/pgx/v5"
)

type portalProcessingOutputIdentity struct {
	Canonical     bool
	ProductID     int64
	BomID         int64
	BomVersionID  int64
	BomVersionNo  string
	BomSpecID     int64
	BomVariantID  int64
	ProductName   string
	SpecName      string
	InventoryUnit string
	OutputGrams   float64
	BOMLoss       float64
	IsDefault     bool
	SortOrder     int
}

type portalProcessingMaterialSnapshotRow struct {
	IsSemiFinished            bool                                     `json:"is_semi_finished,omitempty"`
	BatchInputG               int64                                    `json:"batch_input_g,omitempty"`
	DisplayRatioPct           float64                                  `json:"display_ratio_pct,omitempty"`
	OwnerType                 string                                   `json:"owner_type,omitempty"`
	WorkOrderMeasure          *typeRecipeMeasure                       `json:"work_order_measure,omitempty"`
	StockSource               *customerportalapp.ProcessingStockSource `json:"stock_source,omitempty"`
	StockGrounded             bool                                     `json:"stock_grounded,omitempty"`
	MaterialID                int64                                    `json:"material_id"`
	MaterialName              string                                   `json:"material_name"`
	Unit                      string                                   `json:"unit"`
	RatioPct                  float64                                  `json:"ratio_pct,omitempty"`
	MaterialLossRate          float64                                  `json:"material_loss_rate,omitempty"`
	LossCalculationMode       string                                   `json:"loss_calculation_mode,omitempty"`
	OutputGrams               float64                                  `json:"output_grams,omitempty"`
	InputIncludesMaterialLoss bool                                     `json:"input_includes_material_loss,omitempty"`
	Source                    string                                   `json:"source"`
	ComponentType             string                                   `json:"component_type,omitempty"`
	ComponentProductID        int64                                    `json:"component_product_id,omitempty"`
	ComponentBomSpecID        int64                                    `json:"component_bom_spec_id,omitempty"`
	ComponentBomVariantID     int64                                    `json:"component_bom_variant_id,omitempty"`
	ComponentSpecG            int64                                    `json:"component_spec_g,omitempty"`
	ConsumeUnit               string                                   `json:"consume_unit,omitempty"`
	QtyPerUnit                float64                                  `json:"qty_per_unit,omitempty"`
	OutputQty                 float64                                  `json:"output_qty,omitempty"`
	OutputUnit                string                                   `json:"output_unit,omitempty"`
}

func (r Repository) resolveProcessingOutputIdentityTx(ctx context.Context, tx pgx.Tx, customerID int64, item customerportalapp.ProcessingRequestItemCommand) (portalProcessingOutputIdentity, error) {
	if err := r.ensureProcessingTargetProductTx(ctx, tx, customerID, item.ProductID); err != nil {
		return portalProcessingOutputIdentity{}, err
	}
	return r.processingComponentIdentityTx(ctx, tx, customerID, item)
}

// A customer-owned component can be produced within the finished item's BOM
// even when it is not enabled as a standalone catalogue entry.
func (r Repository) processingComponentIdentityTx(ctx context.Context, tx pgx.Tx, customerID int64, item customerportalapp.ProcessingRequestItemCommand) (portalProcessingOutputIdentity, error) {
	if item.BomSpecID <= 0 {
		return portalProcessingOutputIdentity{}, fmt.Errorf("product_bom_spec_not_configured")
	}
	identity := portalProcessingOutputIdentity{Canonical: true}
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT binding.output_id,binding.bom_id,version.id,COALESCE(version.version_no,''),
		       spec.id,variant.id,COALESCE(p.name,''),
		       COALESCE(NULLIF(variant.spec_name_snapshot,''),spec.name),
		       COALESCE(NULLIF(variant.inventory_unit,''),spec.inventory_unit),
		       variant.is_default,variant.sort_order,COALESCE(NULLIF(variant.material_loss_rate,0),version.material_loss_rate,0)::float8
		FROM %[1]s.production_bom_output_bindings binding
		JOIN %[1]s.production_boms bom ON bom.id=binding.bom_id AND bom.status='active'
		JOIN %[1]s.production_bom_versions version
		  ON version.id=binding.bom_version_id AND version.bom_id=binding.bom_id AND version.status='published'
		JOIN %[1]s.production_bom_specs spec ON spec.id=$2 AND spec.bom_id=binding.bom_id
		JOIN %[1]s.production_bom_version_variants variant
		  ON variant.version_id=version.id AND variant.bom_spec_id=spec.id
		JOIN %[1]s.products p ON p.id=binding.output_id AND p.active=true
		WHERE binding.output_type='product' AND binding.output_id=$1 AND binding.is_default=true AND p.customer_id=$4
		  AND ($3::bigint=0 OR variant.id=$3)
		ORDER BY variant.id
		LIMIT 1
	`, r.schema), item.ProductID, item.BomSpecID, item.BomVariantID, customerID).Scan(
		&identity.ProductID, &identity.BomID, &identity.BomVersionID, &identity.BomVersionNo,
		&identity.BomSpecID, &identity.BomVariantID, &identity.ProductName,
		&identity.SpecName, &identity.InventoryUnit, &identity.IsDefault, &identity.SortOrder, &identity.BOMLoss,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return portalProcessingOutputIdentity{}, fmt.Errorf("BOM spec is not published for product")
	}
	if err != nil {
		return identity, err
	}
	if portalProcessingWeightUnitGrams(identity.InventoryUnit) == 0 {
		weight, e := orderweight.Resolve(ctx, tx, r.schema, orderweight.Item{ProductID: identity.ProductID, BomSpecID: identity.BomSpecID, BomVariantID: identity.BomVariantID, Unit: identity.InventoryUnit, Qty: 1})
		if e != nil {
			return identity, e
		}
		if weight.MaterialUnitWeightG != nil {
			identity.OutputGrams = *weight.MaterialUnitWeightG
		}
	}
	return identity, nil
}

func (r Repository) resolveProcessingBOMSpecTargetTx(ctx context.Context, tx pgx.Tx, identity portalProcessingOutputIdentity, qty float64) (postgresproduction.CustomerProcessingResolvedItem, error) {
	if !identity.Canonical || qty <= 0 {
		return postgresproduction.CustomerProcessingResolvedItem{}, fmt.Errorf("invalid BOM spec processing target")
	}
	if err := validateProcessingQuantity(qty, identity.InventoryUnit); err != nil {
		return postgresproduction.CustomerProcessingResolvedItem{}, err
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
        SELECT item.material_id,COALESCE(component.name,material.name,''),COALESCE(NULLIF(component_variant.inventory_unit,''),spec.inventory_unit,NULLIF(material.unit,''),'g'),
		       COALESCE(NULLIF(item.component_type,''),'material'),COALESCE(item.component_product_id,0),
		       COALESCE(item.component_bom_spec_id,0),COALESCE(component_variant.id,0),COALESCE(item.component_spec_g,0),
		       COALESCE(NULLIF(item.consume_unit,''),'ratio_pct'),COALESCE(item.qty_per_unit,0)::float8,
		       COALESCE(item.ratio_pct,0)::float8,COALESCE(item.material_loss_rate,0)::float8
		FROM %s.production_bom_version_items item
		LEFT JOIN %s.materials material ON material.id=item.material_id
        LEFT JOIN %s.products component ON component.id=item.component_product_id AND item.component_type IN ('product','finished_product')
        LEFT JOIN %s.production_bom_specs spec ON spec.id=item.component_bom_spec_id
		LEFT JOIN %s.production_bom_output_bindings binding ON binding.output_type='product' AND binding.output_id=item.component_product_id AND binding.bom_id=spec.bom_id AND binding.is_default
		LEFT JOIN %s.production_bom_versions version ON version.id=binding.bom_version_id AND version.status='published'
		LEFT JOIN %s.production_bom_version_variants component_variant ON component_variant.version_id=version.id AND component_variant.bom_spec_id=spec.id
		WHERE item.version_id=$1 AND COALESCE(item.variant_id,0)=$2
		ORDER BY item.id
	`, r.schema, r.schema, r.schema, r.schema, r.schema, r.schema, r.schema), identity.BomVersionID, identity.BomVariantID)
	if err != nil {
		return postgresproduction.CustomerProcessingResolvedItem{}, err
	}
	defer rows.Close()

	needs := make([]postgresproduction.CustomerProcessingNeed, 0)
	snapshot := make([]portalProcessingMaterialSnapshotRow, 0)
	for rows.Next() {
		var row portalProcessingMaterialSnapshotRow
		if err := rows.Scan(
			&row.MaterialID, &row.MaterialName, &row.Unit, &row.ComponentType, &row.ComponentProductID,
			&row.ComponentBomSpecID, &row.ComponentBomVariantID, &row.ComponentSpecG, &row.ConsumeUnit, &row.QtyPerUnit,
			&row.RatioPct, &row.MaterialLossRate,
		); err != nil {
			return postgresproduction.CustomerProcessingResolvedItem{}, err
		}
		row.ComponentType = normalizePortalProcessingComponentType(row.ComponentType)
		row.ConsumeUnit = strings.TrimSpace(row.ConsumeUnit)
		row.Source = "bom"
		row.OutputQty = 1
		row.OutputUnit = identity.InventoryUnit
		row.OutputGrams = identity.OutputGrams
		if row.ConsumeUnit == "ratio_pct" && row.MaterialLossRate == 0 {
			row.MaterialLossRate = identity.BOMLoss
		}
		row.LossCalculationMode = "yield_denominator"
		row.InputIncludesMaterialLoss = row.MaterialLossRate > 0 && row.ConsumeUnit == "ratio_pct"
		if row.ComponentType == "finished_product" {
			if row.ComponentProductID <= 0 || row.ComponentBomSpecID <= 0 || row.ComponentBomVariantID <= 0 {
				return postgresproduction.CustomerProcessingResolvedItem{}, fmt.Errorf("请为半成品组件配置商品和 BOM 规格")
			}
			row.MaterialID = row.ComponentProductID
		}
		if row.MaterialID <= 0 || strings.TrimSpace(row.MaterialName) == "" {
			return postgresproduction.CustomerProcessingResolvedItem{}, fmt.Errorf("production BOM version has invalid material line: %s", identity.ProductName)
		}
		gramsPerOutput, unitsPerOutput, err := processingMaterialRates(row)
		if err != nil {
			return postgresproduction.CustomerProcessingResolvedItem{}, err
		}
		requiredG, requiredUnits, err := processingMaterialNeedFromRates(gramsPerOutput, unitsPerOutput, qty)
		if err != nil {
			return postgresproduction.CustomerProcessingResolvedItem{}, err
		}
		if requiredG <= 0 && requiredUnits <= 0 {
			return postgresproduction.CustomerProcessingResolvedItem{}, fmt.Errorf("production BOM version has invalid material line: %s", identity.ProductName)
		}
		needs = append(needs, postgresproduction.CustomerProcessingNeed{
			MaterialID: row.MaterialID, MaterialName: strings.TrimSpace(row.MaterialName), Unit: strings.TrimSpace(row.Unit),
			RequiredG: requiredG, RequiredUnits: requiredUnits, GramsPerOutput: gramsPerOutput, UnitsPerOutput: unitsPerOutput, ComponentType: row.ComponentType, ComponentProductID: row.ComponentProductID, ComponentBOMSpecID: row.ComponentBomSpecID, ComponentBOMVariantID: row.ComponentBomVariantID, ComponentSpecG: row.ComponentSpecG,
		})
		snapshot = append(snapshot, row)
	}
	if err := rows.Err(); err != nil {
		return postgresproduction.CustomerProcessingResolvedItem{}, err
	}
	if len(needs) == 0 {
		return postgresproduction.CustomerProcessingResolvedItem{}, fmt.Errorf("production BOM version has no material lines: %s", identity.ProductName)
	}
	sort.SliceStable(needs, func(i, j int) bool { return needs[i].MaterialID < needs[j].MaterialID })
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return postgresproduction.CustomerProcessingResolvedItem{}, err
	}
	return postgresproduction.CustomerProcessingResolvedItem{
		ProductID: identity.ProductID, ParentProductID: identity.ProductID, ProductName: identity.ProductName,
		Qty: qty, BomVersionID: identity.BomVersionID, BomVersionNo: identity.BomVersionNo,
		BomSourceProductID: identity.ProductID, MaterialSnapshot: string(raw), Materials: needs, NeedG: int64(math.Ceil(qty*portalProcessingWeightUnitGrams(identity.InventoryUnit) - 1e-8)),
	}, nil
}

func portalProcessingFixedMaterialNeed(row portalProcessingMaterialSnapshotRow, outputQty float64) (int64, int64, error) {
	grams, units, err := processingMaterialRates(row)
	if err != nil {
		return 0, 0, err
	}
	return processingMaterialNeedFromRates(grams, units, outputQty)
}

func processingMaterialNeedFromRates(grams, units, qty float64) (int64, int64, error) {
	g := math.Ceil(grams*qty - 1e-9)
	n := math.Ceil(units*qty - 1e-9)
	if g >= math.MaxInt64 || n >= math.MaxInt64 || math.IsNaN(g) || math.IsNaN(n) {
		return 0, 0, customerportalapp.ProcessingQuantityError("加工数量超出范围")
	}
	return int64(g), int64(n), nil
}

func processingMaterialRates(row portalProcessingMaterialSnapshotRow) (float64, float64, error) {
	consume := strings.ToLower(strings.TrimSpace(row.ConsumeUnit))
	if consume == "ratio_pct" {
		weight := portalProcessingWeightUnitGrams(row.OutputUnit)
		if weight == 0 {
			weight = row.OutputGrams
		}
		if weight <= 0 || row.MaterialLossRate < 0 || row.MaterialLossRate >= 1 || row.RatioPct <= 0 || row.RatioPct > 100 {
			return 0, 0, fmt.Errorf("比例配方缺少有效的产出重量或损耗配置")
		}
		return weight * row.RatioPct / 100 / (1 - row.MaterialLossRate), 0, nil
	}
	if row.QtyPerUnit <= 0 {
		return 0, 0, nil
	}
	if factor := portalProcessingWeightUnitGrams(row.Unit); factor > 0 {
		if consume == "g_per_bag" {
			factor = 1
		} else if from := portalProcessingWeightUnitGrams(consume); from > 0 {
			factor = from
		}
		return row.QtyPerUnit * factor, 0, nil
	}
	return 0, row.QtyPerUnit, nil
}

func portalProcessingWeightUnitGrams(unit string) float64 {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "g", "gram", "grams", "克":
		return 1
	case "kg", "kilogram", "kilograms", "千克", "公斤":
		return 1000
	case "lb", "lbs", "pound", "pounds", "磅":
		return 453.59237
	case "oz", "ounce", "ounces", "盎司":
		return 28.349523125
	default:
		return 0
	}
}

func normalizePortalProcessingComponentType(value string) string {
	switch strings.TrimSpace(value) {
	case "product", "finished_product":
		return "finished_product"
	default:
		return "material"
	}
}

func (r Repository) ListProcessingCatalogTargets(ctx context.Context, customerID int64, productIDs []int64) ([]customerportalapp.ProcessingCatalogTarget, error) {
	if customerID <= 0 || len(productIDs) == 0 {
		return []customerportalapp.ProcessingCatalogTarget{}, nil
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	out := make([]customerportalapp.ProcessingCatalogTarget, 0)
	for _, productID := range productIDs {
		if productID <= 0 {
			continue
		}
		if err := r.ensureProcessingTargetProductTx(ctx, tx, customerID, productID); err != nil {
			if strings.Contains(err.Error(), "target product unavailable") {
				continue
			}
			return nil, err
		}
		{
			rows, err := tx.Query(ctx, fmt.Sprintf(`
				SELECT binding.output_id,spec.id,variant.id,
				       COALESCE(NULLIF(variant.spec_name_snapshot,''),spec.name),
				       COALESCE(NULLIF(variant.inventory_unit,''),spec.inventory_unit),variant.is_default,variant.sort_order
				FROM %[1]s.production_bom_output_bindings binding
				JOIN %[1]s.production_boms bom ON bom.id=binding.bom_id AND bom.status='active'
				JOIN %[1]s.production_bom_versions version
				  ON version.id=binding.bom_version_id AND version.bom_id=binding.bom_id AND version.status='published'
				JOIN %[1]s.production_bom_specs spec ON spec.bom_id=binding.bom_id
				JOIN %[1]s.production_bom_version_variants variant
				  ON variant.version_id=version.id AND variant.bom_spec_id=spec.id
				WHERE binding.output_type='product' AND binding.output_id=$1 AND binding.is_default=true
				  AND EXISTS (SELECT 1 FROM %[1]s.production_bom_version_items item WHERE item.version_id=version.id AND item.variant_id=variant.id)
				ORDER BY variant.is_default DESC,variant.sort_order,spec.spec_key,spec.id
			`, r.schema), productID)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var row customerportalapp.ProcessingCatalogTarget
				if err := rows.Scan(&row.ProductID, &row.BomSpecID, &row.BomVariantID, &row.SpecName, &row.InventoryUnit, &row.IsDefault, &row.SortOrder); err != nil {
					rows.Close()
					return nil, err
				}
				out = append(out, row)
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return nil, err
			}
			rows.Close()
			continue
		}
	}
	enabled, err := r.customerHasProcessingTemplateTx(ctx, tx, customerID)
	if err != nil {
		return nil, err
	}
	if enabled {
		for i := range out {
			target := &out[i]
			target.Operations, err = postgresproduction.OrderOperationOptionsTx(ctx, tx, r.schema, target.ProductID, target.BomSpecID, target.BomVariantID)
			if err != nil {
				return nil, err
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}
