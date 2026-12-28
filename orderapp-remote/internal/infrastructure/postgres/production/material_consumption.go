package production

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	app "orderapp/internal/application/production"
	bomdomain "orderapp/internal/domain/bom"
	stockdomain "orderapp/internal/domain/stock"
	postgresinfra "orderapp/internal/infrastructure/postgres"
	"strings"

	"github.com/jackc/pgx/v5"
)

type materialConsumptionNeed struct {
	MaterialID            int64
	MaterialName          string
	Unit                  string
	OwnerCustomerID       int64
	Warehouse             string
	Qty                   int64
	QtyDecimal            float64
	DeductG               int64
	DeductUnits           int64
	RatioPct              float64
	MaterialLossRate      float64
	Source                string
	ComponentType         string
	ComponentProductID    int64
	ComponentBomSpecID    int64
	ComponentBomVariantID int64
	ComponentSpecG        int64
	ConsumeUnit           string
	QtyPerUnit            float64
	OutputQty             float64
	OutputUnit            string
}

type materialConsumptionSummaryItem struct {
	MaterialID   int64  `json:"material_id"`
	MaterialName string `json:"material_name"`
	Unit         string `json:"unit"`
	DeductG      int64  `json:"deduct_g"`
	DeductUnits  int64  `json:"deduct_units"`
	BatchCode    string `json:"batch_code,omitempty"`
}

type materialSnapshotRow struct {
	MaterialID                int64   `json:"material_id"`
	MaterialName              string  `json:"material_name"`
	Unit                      string  `json:"unit"`
	RatioPct                  float64 `json:"ratio_pct,omitempty"`
	MaterialLossRate          float64 `json:"material_loss_rate,omitempty"`
	LossCalculationMode       string  `json:"loss_calculation_mode,omitempty"`
	InputIncludesMaterialLoss bool    `json:"input_includes_material_loss,omitempty"`
	RatioAllocationMode       string  `json:"ratio_allocation_mode,omitempty"`
	Source                    string  `json:"source"`
	ComponentType             string  `json:"component_type,omitempty"`
	ComponentProductID        int64   `json:"component_product_id,omitempty"`
	ComponentBomSpecID        int64   `json:"component_bom_spec_id,omitempty"`
	ComponentBomVariantID     int64   `json:"component_bom_variant_id,omitempty"`
	ComponentSpecG            int64   `json:"component_spec_g,omitempty"`
	ConsumeUnit               string  `json:"consume_unit,omitempty"`
	QtyPerUnit                float64 `json:"qty_per_unit,omitempty"`
	OutputQty                 float64 `json:"output_qty,omitempty"`
	OutputUnit                string  `json:"output_unit,omitempty"`
}

const (
	yieldDenominatorMaterialLossCalculationMode = "yield_denominator"
	additiveMaterialLossCalculationMode         = "additive"
	legacyMaterialLossCalculationMode           = "legacy_fraction"
	grossLargestRemainderRatioAllocationMode    = "gross_largest_remainder_v1"
)

func isWeightMaterialUnit(unit string) bool {
	return productionWeightUnitGrams(unit) > 0
}

func materialNeedToDeduct(unit string, qty int64) (deductG int64, deductUnits int64) {
	if qty <= 0 {
		return 0, 0
	}
	if factor := productionWeightUnitGrams(unit); factor > 0 {
		return int64(math.Ceil(float64(qty) * factor)), 0
	}
	return 0, qty
}

func scaleMaterialNeedsForTask(needs []materialConsumptionNeed, numerator, denominator int64) []materialConsumptionNeed {
	if numerator <= 0 || denominator <= 0 || numerator >= denominator {
		return append([]materialConsumptionNeed(nil), needs...)
	}
	out := make([]materialConsumptionNeed, 0, len(needs))
	for _, source := range needs {
		row := source
		row.DeductG = int64(math.Ceil(float64(source.DeductG) * float64(numerator) / float64(denominator)))
		row.DeductUnits = int64(math.Ceil(float64(source.DeductUnits) * float64(numerator) / float64(denominator)))
		row.Qty = int64(math.Ceil(float64(source.Qty) * float64(numerator) / float64(denominator)))
		row.QtyDecimal = source.QtyDecimal * float64(numerator) / float64(denominator)
		out = append(out, row)
	}
	return out
}

func componentConsumptionQty(consumeUnit string, qtyPerUnit float64, ratioPct float64, unit string, rawG int64, packedUnits int64, boxUnits int64) int64 {
	return componentConsumptionQtyWithOutputBasis(consumeUnit, qtyPerUnit, ratioPct, unit, rawG, 0, packedUnits, boxUnits, 0, "")
}

func componentConsumptionQtyWithMaterialLoss(consumeUnit string, qtyPerUnit float64, ratioPct float64, unit string, rawG int64, outputG int64, packedUnits int64, boxUnits int64, outputQty float64, outputUnit string, materialLossRate float64) int64 {
	return componentConsumptionQtyWithMaterialLossMode(
		consumeUnit, qtyPerUnit, ratioPct, unit, rawG, outputG, packedUnits, boxUnits,
		outputQty, outputUnit, materialLossRate, yieldDenominatorMaterialLossCalculationMode,
	)
}

func componentConsumptionQtyWithMaterialLossMode(consumeUnit string, qtyPerUnit float64, ratioPct float64, unit string, rawG int64, outputG int64, packedUnits int64, boxUnits int64, outputQty float64, outputUnit string, materialLossRate float64, lossCalculationMode string) int64 {
	if normalizeBomConsumeUnit(consumeUnit) != "ratio_pct" {
		return componentConsumptionQtyWithOutputBasis(consumeUnit, qtyPerUnit, ratioPct, unit, rawG, outputG, packedUnits, boxUnits, outputQty, outputUnit)
	}
	if factor := materialLossFactor(materialLossRate, lossCalculationMode); factor > 1 {
		rawG = int64(math.Ceil(float64(rawG) * factor))
		outputG = int64(math.Ceil(float64(outputG) * factor))
		packedUnits = int64(math.Ceil(float64(packedUnits) * factor))
	}
	return componentConsumptionQtyWithOutputBasis(consumeUnit, qtyPerUnit, ratioPct, unit, rawG, outputG, packedUnits, boxUnits, outputQty, outputUnit)
}

func componentConsumptionWeightGramsWithMaterialLoss(consumeUnit string, qtyPerUnit, ratioPct float64, materialUnit string, rawG, outputG, packedUnits, boxUnits int64, outputQty float64, outputUnit string, materialLossRate float64) int64 {
	return componentConsumptionWeightGramsWithMaterialLossMode(
		consumeUnit, qtyPerUnit, ratioPct, materialUnit, rawG, outputG, packedUnits, boxUnits,
		outputQty, outputUnit, materialLossRate, yieldDenominatorMaterialLossCalculationMode,
	)
}

func componentMaterialConsumptionQuantitiesWithLoss(consumeUnit string, qtyPerUnit, ratioPct float64, materialUnit string, rawG, outputG, packedUnits, boxUnits int64, outputQty float64, outputUnit string, materialLossRate float64) (qty int64, qtyDecimal float64, deductG int64, deductUnits int64) {
	qty = componentConsumptionQtyWithMaterialLoss(
		consumeUnit, qtyPerUnit, ratioPct, materialUnit, rawG, outputG,
		packedUnits, boxUnits, outputQty, outputUnit, materialLossRate,
	)
	if !isWeightMaterialUnit(materialUnit) {
		deductG, deductUnits = materialNeedToDeduct(materialUnit, qty)
		return
	}
	// Stock movements use canonical grams. Keep the fractional master-unit
	// quantity for display, but never round it before calculating inventory.
	deductG = componentConsumptionWeightGramsWithMaterialLoss(
		consumeUnit, qtyPerUnit, ratioPct, materialUnit, rawG, outputG,
		packedUnits, boxUnits, outputQty, outputUnit, materialLossRate,
	)
	qtyDecimal = float64(deductG) / productionWeightUnitGrams(materialUnit)
	qty = int64(math.Ceil(qtyDecimal))
	return
}

// BOM decimals cross multiple float multiplications before conversion to whole
// inventory units. Remove only machine rounding noise at a positive integer.
func ceilInventoryRequirement(qty float64) int64 {
	nearest := math.Round(qty)
	if nearest > 0 && math.Abs(qty-nearest) <= math.Min(1e-8, 2*(math.Nextafter(qty, math.Inf(1))-qty)) {
		return int64(nearest)
	}
	return int64(math.Ceil(qty))
}

func componentConsumptionWeightGramsWithMaterialLossMode(consumeUnit string, qtyPerUnit, ratioPct float64, materialUnit string, rawG, outputG, packedUnits, boxUnits int64, outputQty float64, outputUnit string, materialLossRate float64, lossCalculationMode string) int64 {
	normalized := normalizeBomConsumeUnit(consumeUnit)
	if normalized == "ratio_pct" {
		ratio := bomdomain.NormalizeRatioPct(ratioPct)
		if ratio <= 0 {
			return 0
		}
		factor := materialLossFactor(materialLossRate, lossCalculationMode)
		return ceilInventoryRequirement(float64(rawG) * ratio / 100 * factor)
	}
	outputFactor := bomOutputBasisFactor(outputG, packedUnits, outputQty, outputUnit)
	var grams float64
	switch normalized {
	case "g", "gram", "grams", "克", "kg", "kilogram", "kilograms", "千克", "公斤", "lb", "lbs", "pound", "pounds", "磅", "oz", "ounce", "ounces", "盎司":
		grams = qtyPerUnit * outputFactor * productionWeightUnitGrams(normalized)
	case "g_per_bag":
		grams = float64(packedUnits) * qtyPerUnit
	case "unit_per_bag":
		grams = float64(packedUnits) * qtyPerUnit * productionWeightUnitGrams(materialUnit)
	case "unit_per_box":
		grams = float64(boxUnits) * qtyPerUnit * productionWeightUnitGrams(materialUnit)
	default:
		grams = qtyPerUnit * outputFactor * productionWeightUnitGrams(materialUnit)
	}
	if grams <= 0 {
		return 0
	}
	return ceilInventoryRequirement(grams)
}

func productionWeightUnitGrams(unit string) float64 {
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

func normalizeMaterialLossRate(rate float64) float64 {
	if math.IsNaN(rate) || math.IsInf(rate, 0) || rate < 0 || rate >= 1 {
		return 0
	}
	return rate
}

func materialLossFactor(rate float64, mode string) float64 {
	rate = normalizeMaterialLossRate(rate)
	if rate <= 0 {
		return 1
	}
	if strings.TrimSpace(mode) == additiveMaterialLossCalculationMode {
		return 1 + rate
	}
	return 1 / (1 - rate)
}

func materialSnapshotUsesCurrentBomLoss(raw []byte) bool {
	var rows []materialSnapshotRow
	if json.Unmarshal(raw, &rows) != nil {
		return false
	}
	for _, row := range rows {
		mode := strings.TrimSpace(row.LossCalculationMode)
		if mode == additiveMaterialLossCalculationMode || mode == yieldDenominatorMaterialLossCalculationMode {
			return true
		}
	}
	return false
}

func componentConsumptionQtyWithOutputBasis(consumeUnit string, qtyPerUnit float64, ratioPct float64, unit string, rawG int64, outputG int64, packedUnits int64, boxUnits int64, outputQty float64, outputUnit string) int64 {
	switch normalizeBomConsumeUnit(consumeUnit) {
	case "g_per_bag", "unit_per_bag":
		return ceilInventoryRequirement(float64(packedUnits) * qtyPerUnit)
	case "unit_per_box":
		return ceilInventoryRequirement(float64(boxUnits) * qtyPerUnit)
	case "g", "kg", "fixed_qty", "unit", "length", "area":
		return fixedOutputBasisConsumptionQty(consumeUnit, qtyPerUnit, unit, outputG, packedUnits, outputQty, outputUnit)
	case "ratio_pct":
		ratio := bomdomain.NormalizeRatioPct(ratioPct)
		if ratio <= 0 {
			return 0
		}
		if isWeightMaterialUnit(unit) {
			return ceilInventoryRequirement((float64(rawG) * ratio / 100.0) / productionWeightUnitGrams(unit))
		}
		return ceilInventoryRequirement(float64(packedUnits) * ratio / 100.0)
	default:
		return fixedOutputBasisConsumptionQty(consumeUnit, qtyPerUnit, unit, outputG, packedUnits, outputQty, outputUnit)
	}
}

func fixedOutputBasisConsumptionQty(consumeUnit string, qtyPerUnit float64, unit string, outputG int64, packedUnits int64, outputQty float64, outputUnit string) int64 {
	if qtyPerUnit <= 0 {
		return 0
	}
	factor := bomOutputBasisFactor(outputG, packedUnits, outputQty, outputUnit)
	qty := qtyPerUnit * factor
	if consumeFactor := productionWeightUnitGrams(normalizeBomConsumeUnit(consumeUnit)); consumeFactor > 0 {
		if materialFactor := productionWeightUnitGrams(unit); materialFactor > 0 {
			qty = qty * consumeFactor / materialFactor
		}
	}
	return ceilInventoryRequirement(qty)
}

func bomOutputBasisFactor(outputG int64, packedUnits int64, outputQty float64, outputUnit string) float64 {
	if outputQty <= 0 {
		outputQty = 1
	}
	if factor := productionWeightUnitGrams(outputUnit); factor > 0 && outputG > 0 {
		return float64(outputG) / (outputQty * factor)
	}
	if packedUnits > 0 {
		return float64(packedUnits) / outputQty
	}
	return 1
}

func calcRunningItemMaterialNeedsTx(ctx context.Context, tx pgx.Tx, schema string, r ProduceRunRow, finished InvQty) ([]materialConsumptionNeed, error) {
	if needs, ok, err := materialSnapshotNeedsTx(r, finished); ok || err != nil {
		if err != nil || r.BomSpecID <= 0 {
			return needs, err
		}
		// A BOM-spec run can receive several batches. Round the cumulative
		// frozen recipe once, then deduct only this receipt's increment. Rounding
		// each batch independently can exceed the originally reserved material.
		var previous InvQty
		var previousInputG, previousOutputG int64
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT COALESCE(SUM(finished_units),0)::bigint,
			       COALESCE(SUM(finished_loose_g),0)::bigint,
			       COALESCE(SUM(input_g),0)::bigint,
			       COALESCE(SUM(finished_total_g),0)::bigint
			FROM %s.production_logs WHERE running_item_id=$1
		`, schema), r.ID).Scan(&previous.Units, &previous.LooseG, &previousInputG, &previousOutputG); err != nil {
			return nil, err
		}
		if previous.Units == 0 && previous.LooseG == 0 {
			return needs, nil
		}
		previousRun := r
		previousRun.InputG, previousRun.NeedG = previousInputG, previousOutputG
		previousNeeds, _, err := materialSnapshotNeedsTx(previousRun, previous)
		if err != nil {
			return nil, err
		}
		r.InputG += previousInputG
		r.NeedG += previousOutputG
		finished.Units += previous.Units
		finished.LooseG += previous.LooseG
		cumulativeNeeds, _, err := materialSnapshotNeedsTx(r, finished)
		if err != nil {
			return nil, err
		}
		return incrementalMaterialReceiptNeeds(cumulativeNeeds, previousNeeds), nil
	}
	return currentMaterialNeedsTx(ctx, tx, schema, r, finished)
}

func incrementalMaterialReceiptNeeds(cumulative, previous []materialConsumptionNeed) []materialConsumptionNeed {
	key := func(n materialConsumptionNeed) string {
		return fmt.Sprintf("%s:%d:%d:%d", normalizeBomComponentType(n.ComponentType), n.MaterialID, n.ComponentBomSpecID, n.ComponentSpecG)
	}
	byPrevious := map[string]materialConsumptionNeed{}
	for _, n := range aggregateMaterialConsumptionNeeds(previous) {
		byPrevious[key(n)] = n
	}
	out := make([]materialConsumptionNeed, 0, len(cumulative))
	for _, n := range aggregateMaterialConsumptionNeeds(cumulative) {
		old := byPrevious[key(n)]
		n.DeductG -= old.DeductG
		n.DeductUnits -= old.DeductUnits
		if n.DeductG <= 0 && n.DeductUnits <= 0 {
			continue
		}
		if factor := productionWeightUnitGrams(n.Unit); factor > 0 && n.DeductG > 0 {
			n.QtyDecimal = float64(n.DeductG) / factor
			n.Qty = int64(math.Ceil(n.QtyDecimal))
		} else {
			n.Qty, n.QtyDecimal = n.DeductUnits, float64(n.DeductUnits)
		}
		out = append(out, n)
	}
	return out
}

func currentMaterialNeedsTx(ctx context.Context, tx pgx.Tx, schema string, r ProduceRunRow, finished InvQty) ([]materialConsumptionNeed, error) {
	if r.ProductID <= 0 || r.SpecG <= 0 || r.NeedG <= 0 {
		return nil, nil
	}
	q := fmt.Sprintf(`
		SELECT bi.material_id,
		       COALESCE(m.name,''),
		       COALESCE(NULLIF(m.unit,''),'g'),
		       COALESCE(bi.ratio_pct,0),
		       COALESCE(bi.material_loss_rate,0),
		       COALESCE(NULLIF(bi.component_type,''),'material'),
		       COALESCE(bi.component_product_id,0),
		       COALESCE(cp.name,''),
		       COALESCE(bi.component_spec_g,0),
		       COALESCE(NULLIF(bi.consume_unit,''),'ratio_pct'),
		       COALESCE(bi.qty_per_unit,0),
		       COALESCE(pbv.output_qty,1)::float8,
		       COALESCE(NULLIF(pbv.output_unit,''),'unit'),
		       COALESCE(NULLIF(p.drip_box_bag_count,0),10)
		FROM %s.products p
		LEFT JOIN %s.product_bom_sources bs ON bs.product_id=p.id
		LEFT JOIN %s.product_production_configs ppc ON ppc.product_id=p.id
		LEFT JOIN %s.product_production_bom_bindings pbb ON pbb.product_id=p.id
		LEFT JOIN LATERAL (
			SELECT latest.id AS bom_version_id
			FROM %s.production_boms pb
			JOIN LATERAL (
				SELECT v.id, v.published_at, v.created_at
				FROM %s.production_bom_versions v
				WHERE v.bom_id=pb.id
				  AND v.status='published'
				  AND EXISTS (SELECT 1 FROM %s.production_bom_version_items item WHERE item.version_id=v.id)
				ORDER BY v.published_at DESC NULLS LAST, v.created_at DESC, v.id DESC
				LIMIT 1
			) latest ON true
			WHERE pb.output_product_id=p.id
			  AND COALESCE(NULLIF(pb.status,''),'active')='active'
			ORDER BY CASE WHEN pb.id=COALESCE(NULLIF(ppc.production_bom_id,0), pbb.bom_id, 0) THEN 0 ELSE 1 END,
			         latest.published_at DESC NULLS LAST, latest.created_at DESC, latest.id DESC, pb.id DESC
			LIMIT 1
		) output_bom ON true
		LEFT JOIN %s.production_bom_versions pbv ON pbv.id=output_bom.bom_version_id
		JOIN LATERAL (
			SELECT pbi.id, pbi.material_id, pbi.ratio_pct, pbi.material_loss_rate, pbi.component_type, pbi.component_product_id, pbi.component_spec_g, pbi.consume_unit, pbi.qty_per_unit
			FROM %s.production_bom_version_items pbi
			WHERE COALESCE(output_bom.bom_version_id,0)>0
			  AND pbi.version_id=output_bom.bom_version_id
			UNION ALL
			SELECT lbi.id, lbi.material_id, lbi.ratio_pct, 0 AS material_loss_rate, lbi.component_type, lbi.component_product_id, lbi.component_spec_g, lbi.consume_unit, lbi.qty_per_unit
			FROM %s.product_bom_items lbi
			WHERE COALESCE(output_bom.bom_version_id,0)=0 AND lbi.product_id=CASE
				WHEN COALESCE(NULLIF(bs.source_type,''),'') IN ('inherit_current','inherit_version') AND COALESCE(bs.source_product_id,0)>0 THEN bs.source_product_id
				ELSE p.id
			END
		) bi ON true
		LEFT JOIN %s.product_bom pb ON pb.product_id=CASE
			WHEN COALESCE(NULLIF(bs.source_type,''),'') IN ('inherit_current','inherit_version') AND COALESCE(bs.source_product_id,0)>0 THEN bs.source_product_id
			ELSE p.id
		END
		LEFT JOIN %s.materials m ON m.id=bi.material_id
		LEFT JOIN %s.products cp ON cp.id=bi.component_product_id
		WHERE p.id=$1
		ORDER BY bi.id
	`, schema, schema, schema, schema, schema, schema, schema, schema, schema, schema, schema, schema, schema)
	rows, err := tx.Query(ctx, q, r.ProductID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type bomRow struct {
		materialID           int64
		name                 string
		unit                 string
		ratio                float64
		materialLossRate     float64
		componentType        string
		componentProductID   int64
		componentProductName string
		componentSpecG       int64
		consumeUnit          string
		qtyPerUnit           float64
		outputQty            float64
		outputUnit           string
		dripBoxBagCount      int64
	}
	bomRows := make([]bomRow, 0)
	for rows.Next() {
		var x bomRow
		if err := rows.Scan(
			&x.materialID, &x.name, &x.unit, &x.ratio, &x.materialLossRate,
			&x.componentType, &x.componentProductID, &x.componentProductName, &x.componentSpecG,
			&x.consumeUnit, &x.qtyPerUnit, &x.outputQty, &x.outputUnit, &x.dripBoxBagCount,
		); err != nil {
			return nil, err
		}
		x.componentType = normalizeBomComponentType(x.componentType)
		x.consumeUnit = normalizeBomConsumeUnit(x.consumeUnit)
		x.ratio = bomdomain.NormalizeRatioPct(x.ratio)
		x.materialLossRate = normalizeMaterialLossRate(x.materialLossRate)
		if x.componentType == "finished_product" {
			if x.componentProductID <= 0 || x.qtyPerUnit <= 0 {
				continue
			}
			x.materialID = x.componentProductID
			x.name = strings.TrimSpace(x.componentProductName)
			if x.name == "" {
				x.name = fmt.Sprintf("finished product %d", x.componentProductID)
			}
			x.unit = "g"
		} else if x.materialID <= 0 || strings.TrimSpace(x.name) == "" || (x.ratio <= 0 && x.qtyPerUnit <= 0) {
			continue
		}
		bomRows = append(bomRows, x)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(bomRows) == 0 {
		return nil, fmt.Errorf("product BOM not configured: %s", r.Product)
	}

	rawG := r.InputG
	if rawG <= 0 {
		rawG = defaultProductionInputG(r.NeedG, r.BomYieldRate)
	}
	packedUnits := finished.Units
	if packedUnits < 0 {
		packedUnits = 0
	}
	boxUnits := int64(0)

	needs := make([]materialConsumptionNeed, 0, len(bomRows)+1)
	for _, bi := range bomRows {
		unit := strings.TrimSpace(bi.unit)
		if unit == "" {
			unit = "g"
		}
		if bi.consumeUnit == "unit_per_box" && boxUnits <= 0 {
			boxUnits = ceilDiv64(packedUnits, bi.dripBoxBagCount)
		}
		outputG := finishedTotalG(r.SpecG, packedUnits, finished.LooseG)
		if r.OutputType == "material" {
			outputG = finished.LooseG
		}
		if outputG <= 0 {
			outputG = r.NeedG
		}
		qty, qtyDecimal, deductG, deductUnits := int64(0), float64(0), int64(0), int64(0)
		source := "bom"
		componentType := bi.componentType
		if componentType == "finished_product" {
			qty = componentConsumptionQtyWithMaterialLoss(bi.consumeUnit, bi.qtyPerUnit, bi.ratio, unit, rawG, outputG, packedUnits, boxUnits, bi.outputQty, bi.outputUnit, bi.materialLossRate)
			source = "finished_product"
			deductG = qty
			deductUnits = 0
		} else {
			qty, qtyDecimal, deductG, deductUnits = componentMaterialConsumptionQuantitiesWithLoss(
				bi.consumeUnit, bi.qtyPerUnit, bi.ratio, unit, rawG, outputG,
				packedUnits, boxUnits, bi.outputQty, bi.outputUnit, bi.materialLossRate,
			)
		}
		needs = append(needs, materialConsumptionNeed{
			MaterialID:         bi.materialID,
			MaterialName:       strings.TrimSpace(bi.name),
			Unit:               unit,
			Qty:                qty,
			QtyDecimal:         qtyDecimal,
			DeductG:            deductG,
			DeductUnits:        deductUnits,
			RatioPct:           bi.ratio,
			MaterialLossRate:   bi.materialLossRate,
			Source:             source,
			ComponentType:      componentType,
			ComponentProductID: bi.componentProductID,
			ComponentSpecG:     bi.componentSpecG,
			ConsumeUnit:        bi.consumeUnit,
			QtyPerUnit:         bi.qtyPerUnit,
			OutputQty:          bi.outputQty,
			OutputUnit:         bi.outputUnit,
		})
	}

	var bagID int64
	var bagName, bagUnit string
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT m.material_id, COALESCE(mat.name,''), COALESCE(NULLIF(mat.unit,''),'个')
		FROM %s.packaging_spec_material_map m
		LEFT JOIN %s.materials mat ON mat.id=m.material_id
		WHERE m.spec_g=$1
	`, schema, schema), r.SpecG).Scan(&bagID, &bagName, &bagUnit)
	if err == nil && bagID > 0 && strings.TrimSpace(bagName) != "" {
		deductG, deductUnits := materialNeedToDeduct(bagUnit, packedUnits)
		needs = append(needs, materialConsumptionNeed{
			MaterialID:   bagID,
			MaterialName: strings.TrimSpace(bagName),
			Unit:         strings.TrimSpace(bagUnit),
			Qty:          packedUnits,
			DeductG:      deductG,
			DeductUnits:  deductUnits,
			Source:       "packaging",
		})
	} else if err != nil && err != pgx.ErrNoRows {
		return nil, err
	}

	return needs, nil
}

func materialNeedsForRunOutputsTx(ctx context.Context, tx pgx.Tx, schema string, r ProduceRunRow, outputs []ProduceRunOutputRow) ([]materialConsumptionNeed, error) {
	if r.ProductID <= 0 || r.NeedG <= 0 {
		return nil, nil
	}
	q := fmt.Sprintf(`
		SELECT bi.material_id,
		       COALESCE(m.name,''),
		       COALESCE(NULLIF(m.unit,''),'g'),
		       COALESCE(bi.ratio_pct,0),
		       COALESCE(bi.material_loss_rate,0),
		       COALESCE(NULLIF(bi.component_type,''),'material'),
		       COALESCE(bi.component_product_id,0),
		       COALESCE(cp.name,''),
		       COALESCE(bi.component_spec_g,0),
		       COALESCE(NULLIF(bi.consume_unit,''),'ratio_pct'),
		       COALESCE(bi.qty_per_unit,0),
		       COALESCE(pbv.output_qty,1)::float8,
		       COALESCE(NULLIF(pbv.output_unit,''),'unit'),
		       COALESCE(NULLIF(p.drip_box_bag_count,0),10)
		FROM %s.products p
		LEFT JOIN %s.product_bom_sources bs ON bs.product_id=p.id
		LEFT JOIN %s.product_production_configs ppc ON ppc.product_id=p.id
		LEFT JOIN %s.product_production_bom_bindings pbb ON pbb.product_id=p.id
		LEFT JOIN LATERAL (
			SELECT latest.id AS bom_version_id
			FROM %s.production_boms pb
			JOIN LATERAL (
				SELECT v.id, v.published_at, v.created_at
				FROM %s.production_bom_versions v
				WHERE v.bom_id=pb.id
				  AND v.status='published'
				  AND EXISTS (SELECT 1 FROM %s.production_bom_version_items item WHERE item.version_id=v.id)
				ORDER BY v.published_at DESC NULLS LAST, v.created_at DESC, v.id DESC
				LIMIT 1
			) latest ON true
			WHERE pb.output_product_id=p.id
			  AND COALESCE(NULLIF(pb.status,''),'active')='active'
			ORDER BY CASE WHEN pb.id=COALESCE(NULLIF(ppc.production_bom_id,0), pbb.bom_id, 0) THEN 0 ELSE 1 END,
			         latest.published_at DESC NULLS LAST, latest.created_at DESC, latest.id DESC, pb.id DESC
			LIMIT 1
		) output_bom ON true
		LEFT JOIN %s.production_bom_versions pbv ON pbv.id=output_bom.bom_version_id
		JOIN LATERAL (
			SELECT pbi.id, pbi.material_id, pbi.ratio_pct, pbi.material_loss_rate, pbi.component_type, pbi.component_product_id, pbi.component_spec_g, pbi.consume_unit, pbi.qty_per_unit
			FROM %s.production_bom_version_items pbi
			WHERE COALESCE(output_bom.bom_version_id,0)>0
			  AND pbi.version_id=output_bom.bom_version_id
			UNION ALL
			SELECT lbi.id, lbi.material_id, lbi.ratio_pct, 0 AS material_loss_rate, lbi.component_type, lbi.component_product_id, lbi.component_spec_g, lbi.consume_unit, lbi.qty_per_unit
			FROM %s.product_bom_items lbi
			WHERE COALESCE(output_bom.bom_version_id,0)=0 AND lbi.product_id=CASE
				WHEN COALESCE(NULLIF(bs.source_type,''),'') IN ('inherit_current','inherit_version') AND COALESCE(bs.source_product_id,0)>0 THEN bs.source_product_id
				ELSE p.id
			END
		) bi ON true
		LEFT JOIN %s.product_bom pb ON pb.product_id=CASE
			WHEN COALESCE(NULLIF(bs.source_type,''),'') IN ('inherit_current','inherit_version') AND COALESCE(bs.source_product_id,0)>0 THEN bs.source_product_id
			ELSE p.id
		END
		LEFT JOIN %s.materials m ON m.id=bi.material_id
		LEFT JOIN %s.products cp ON cp.id=bi.component_product_id
		WHERE p.id=$1
		ORDER BY bi.id
	`, schema, schema, schema, schema, schema, schema, schema, schema, schema, schema, schema, schema, schema)
	rows, err := tx.Query(ctx, q, r.ProductID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type bomRow struct {
		materialID           int64
		name                 string
		unit                 string
		ratio                float64
		materialLossRate     float64
		componentType        string
		componentProductID   int64
		componentProductName string
		componentSpecG       int64
		consumeUnit          string
		qtyPerUnit           float64
		outputQty            float64
		outputUnit           string
		dripBoxBagCount      int64
	}
	bomRows := make([]bomRow, 0)
	for rows.Next() {
		var x bomRow
		if err := rows.Scan(
			&x.materialID, &x.name, &x.unit, &x.ratio, &x.materialLossRate,
			&x.componentType, &x.componentProductID, &x.componentProductName, &x.componentSpecG,
			&x.consumeUnit, &x.qtyPerUnit, &x.outputQty, &x.outputUnit, &x.dripBoxBagCount,
		); err != nil {
			return nil, err
		}
		x.componentType = normalizeBomComponentType(x.componentType)
		x.consumeUnit = normalizeBomConsumeUnit(x.consumeUnit)
		x.ratio = bomdomain.NormalizeRatioPct(x.ratio)
		x.materialLossRate = normalizeMaterialLossRate(x.materialLossRate)
		if x.componentType == "finished_product" {
			if x.componentProductID <= 0 || x.qtyPerUnit <= 0 {
				continue
			}
			x.materialID = x.componentProductID
			x.name = strings.TrimSpace(x.componentProductName)
			if x.name == "" {
				x.name = fmt.Sprintf("finished product %d", x.componentProductID)
			}
			x.unit = "g"
		} else if x.materialID <= 0 || strings.TrimSpace(x.name) == "" || (x.ratio <= 0 && x.qtyPerUnit <= 0) {
			continue
		}
		bomRows = append(bomRows, x)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(bomRows) == 0 {
		return nil, fmt.Errorf("product BOM not configured: %s", r.Product)
	}

	rawG := r.InputG
	if rawG <= 0 {
		rawG = defaultProductionInputG(r.NeedG, r.BomYieldRate)
	}
	totalPackedUnits := int64(0)
	totalOutputG := int64(0)
	for _, output := range outputs {
		totalPackedUnits += outputPackedUnits(output)
		totalOutputG += outputTotalG(output)
	}
	if totalOutputG <= 0 {
		totalOutputG = r.NeedG
	}

	needs := make([]materialConsumptionNeed, 0, len(bomRows)+len(outputs))
	for _, bi := range bomRows {
		unit := strings.TrimSpace(bi.unit)
		if unit == "" {
			unit = "g"
		}
		boxUnits := int64(0)
		if bi.consumeUnit == "unit_per_box" {
			boxUnits = ceilDiv64(totalPackedUnits, bi.dripBoxBagCount)
		}
		qty, qtyDecimal, deductG, deductUnits := int64(0), float64(0), int64(0), int64(0)
		source := "bom"
		componentType := bi.componentType
		if componentType == "finished_product" {
			qty = componentConsumptionQtyWithMaterialLoss(bi.consumeUnit, bi.qtyPerUnit, bi.ratio, unit, rawG, totalOutputG, totalPackedUnits, boxUnits, bi.outputQty, bi.outputUnit, bi.materialLossRate)
			source = "finished_product"
			deductG = qty
			deductUnits = 0
		} else {
			qty, qtyDecimal, deductG, deductUnits = componentMaterialConsumptionQuantitiesWithLoss(
				bi.consumeUnit, bi.qtyPerUnit, bi.ratio, unit, rawG, totalOutputG,
				totalPackedUnits, boxUnits, bi.outputQty, bi.outputUnit, bi.materialLossRate,
			)
		}
		needs = append(needs, materialConsumptionNeed{
			MaterialID:         bi.materialID,
			MaterialName:       strings.TrimSpace(bi.name),
			Unit:               unit,
			Qty:                qty,
			QtyDecimal:         qtyDecimal,
			DeductG:            deductG,
			DeductUnits:        deductUnits,
			RatioPct:           bi.ratio,
			MaterialLossRate:   bi.materialLossRate,
			Source:             source,
			ComponentType:      componentType,
			ComponentProductID: bi.componentProductID,
			ComponentSpecG:     bi.componentSpecG,
			ConsumeUnit:        bi.consumeUnit,
			QtyPerUnit:         bi.qtyPerUnit,
			OutputQty:          bi.outputQty,
			OutputUnit:         bi.outputUnit,
		})
	}

	for _, output := range outputs {
		packedUnits := outputPackedUnits(output)
		if output.SpecG <= 0 || packedUnits <= 0 {
			continue
		}
		var bagID int64
		var bagName, bagUnit string
		err = tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT m.material_id, COALESCE(mat.name,''), COALESCE(NULLIF(mat.unit,''),'个')
			FROM %s.packaging_spec_material_map m
			LEFT JOIN %s.materials mat ON mat.id=m.material_id
			WHERE m.spec_g=$1
		`, schema, schema), output.SpecG).Scan(&bagID, &bagName, &bagUnit)
		if err == nil && bagID > 0 && strings.TrimSpace(bagName) != "" {
			deductG, deductUnits := materialNeedToDeduct(bagUnit, packedUnits)
			needs = append(needs, materialConsumptionNeed{
				MaterialID:   bagID,
				MaterialName: strings.TrimSpace(bagName),
				Unit:         strings.TrimSpace(bagUnit),
				Qty:          packedUnits,
				DeductG:      deductG,
				DeductUnits:  deductUnits,
				Source:       "packaging",
			})
		} else if err != nil && err != pgx.ErrNoRows {
			return nil, err
		}
	}
	return aggregateMaterialConsumptionNeeds(needs), nil
}

func outputPackedUnits(output ProduceRunOutputRow) int64 {
	if output.FinishedUnits > 0 {
		return output.FinishedUnits
	}
	if output.PlanUnits > 0 {
		return output.PlanUnits
	}
	return 0
}

func outputTotalG(output ProduceRunOutputRow) int64 {
	if got := finishedTotalG(output.SpecG, output.FinishedUnits, output.FinishedLooseG); got > 0 {
		return got
	}
	if got := finishedTotalG(output.SpecG, output.PlanUnits, output.PlanLooseG); got > 0 {
		return got
	}
	return output.NeedG
}

func buildMaterialSnapshotForRunningItemTx(ctx context.Context, tx pgx.Tx, schema string, r ProduceRunRow) ([]byte, error) {
	needs, err := currentMaterialNeedsTx(ctx, tx, schema, r, InvQty{Units: r.PlanUnits, LooseG: r.PlanLooseG})
	if err != nil {
		return nil, err
	}
	rows := make([]materialSnapshotRow, 0, len(needs))
	for _, need := range needs {
		source := strings.TrimSpace(need.Source)
		if source == "" {
			source = "bom"
		}
		rows = append(rows, materialSnapshotRow{
			MaterialID:            need.MaterialID,
			MaterialName:          need.MaterialName,
			Unit:                  need.Unit,
			RatioPct:              need.RatioPct,
			MaterialLossRate:      need.MaterialLossRate,
			LossCalculationMode:   yieldDenominatorMaterialLossCalculationMode,
			Source:                source,
			ComponentType:         need.ComponentType,
			ComponentProductID:    need.ComponentProductID,
			ComponentBomSpecID:    need.ComponentBomSpecID,
			ComponentBomVariantID: need.ComponentBomVariantID,
			ComponentSpecG:        need.ComponentSpecG,
			ConsumeUnit:           need.ConsumeUnit,
			QtyPerUnit:            need.QtyPerUnit,
			OutputQty:             need.OutputQty,
			OutputUnit:            need.OutputUnit,
		})
	}
	if len(rows) == 0 {
		return []byte("[]"), nil
	}
	return json.Marshal(rows)
}

func buildMaterialSnapshotForBomVersionTx(ctx context.Context, tx pgx.Tx, schema string, r ProduceRunRow, bomVersionID int64, inputIncludesMaterialLoss bool) ([]byte, error) {
	return buildMaterialSnapshotForBomVersionVariantTx(ctx, tx, schema, r, bomVersionID, 0, inputIncludesMaterialLoss)
}

func buildMaterialSnapshotForBomVersionVariantTx(ctx context.Context, tx pgx.Tx, schema string, r ProduceRunRow, bomVersionID, bomVariantID int64, inputIncludesMaterialLoss bool) ([]byte, error) {
	if bomVersionID <= 0 {
		return nil, fmt.Errorf("production BOM version required: %s", r.Product)
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT
			i.material_id,
			COALESCE(m.name,''),
			COALESCE(NULLIF(m.unit,''),'g'),
			COALESCE(i.ratio_pct,0)::float8,
			COALESCE(i.material_loss_rate,0)::float8,
			COALESCE(NULLIF(i.component_type,''),'material'),
			COALESCE(i.component_product_id,0),
			COALESCE(cp.name,''),
			COALESCE(NULLIF(cp.unit_rule_override_json->>'inventory_unit',''),''),
			COALESCE(i.component_bom_spec_id,0),
			COALESCE(component_identity.bom_variant_id,0),
			COALESCE(component_identity.spec_name,''),
			COALESCE(component_identity.inventory_unit,''),
			COALESCE(i.component_spec_g,0),
			COALESCE(NULLIF(i.consume_unit,''),'ratio_pct'),
			COALESCE(i.qty_per_unit,0)::float8,
			CASE WHEN $2::bigint>0 THEN 1::float8 ELSE COALESCE(NULLIF(v.output_qty,0),1)::float8 END,
			CASE WHEN $2::bigint>0 THEN COALESCE(NULLIF(variant.inventory_unit,''),'unit') ELSE COALESCE(NULLIF(v.output_unit,''),'unit') END
		FROM %s.production_bom_version_items i
		JOIN %s.production_bom_versions v ON v.id=i.version_id
		LEFT JOIN %s.production_bom_version_variants variant ON variant.id=i.variant_id AND variant.version_id=i.version_id
		LEFT JOIN %s.materials m ON m.id=i.material_id
		LEFT JOIN %s.products cp ON cp.id=i.component_product_id
		LEFT JOIN LATERAL (
			SELECT spec.id AS bom_spec_id,component_variant.id AS bom_variant_id,
			       COALESCE(NULLIF(component_variant.spec_name_snapshot,''),spec.name) AS spec_name,
			       COALESCE(NULLIF(component_variant.inventory_unit,''),spec.inventory_unit) AS inventory_unit
			FROM %s.production_bom_specs spec
			JOIN %s.production_bom_output_bindings component_binding
			  ON component_binding.output_type='product' AND component_binding.output_id=i.component_product_id
			 AND component_binding.is_default=true AND component_binding.bom_id=spec.bom_id
			JOIN %s.production_bom_versions component_version
			  ON component_version.id=component_binding.bom_version_id AND component_version.status='published'
			JOIN %s.production_bom_version_variants component_variant
			  ON component_variant.version_id=component_version.id AND component_variant.bom_spec_id=spec.id
			WHERE spec.id=i.component_bom_spec_id
			LIMIT 1
		) component_identity ON COALESCE(i.component_bom_spec_id,0)>0
		WHERE i.version_id=$1 AND ($2::bigint=0 OR i.variant_id=$2)
		ORDER BY i.id
	`, schema, schema, schema, schema, schema, schema, schema, schema, schema), bomVersionID, bomVariantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	snapshot := make([]materialSnapshotRow, 0)
	for rows.Next() {
		var row materialSnapshotRow
		var componentProductName, componentProductInventoryUnit, componentSpecName, componentInventoryUnit string
		if err := rows.Scan(
			&row.MaterialID, &row.MaterialName, &row.Unit, &row.RatioPct, &row.MaterialLossRate,
			&row.ComponentType, &row.ComponentProductID, &componentProductName, &componentProductInventoryUnit,
			&row.ComponentBomSpecID, &row.ComponentBomVariantID, &componentSpecName, &componentInventoryUnit, &row.ComponentSpecG,
			&row.ConsumeUnit, &row.QtyPerUnit, &row.OutputQty, &row.OutputUnit,
		); err != nil {
			return nil, err
		}
		row.ComponentType = normalizeBomComponentType(row.ComponentType)
		row.ConsumeUnit = normalizeBomConsumeUnit(row.ConsumeUnit)
		row.RatioPct = bomdomain.NormalizeRatioPct(row.RatioPct)
		row.MaterialLossRate = normalizeMaterialLossRate(row.MaterialLossRate)
		row.LossCalculationMode = yieldDenominatorMaterialLossCalculationMode
		row.InputIncludesMaterialLoss = inputIncludesMaterialLoss && row.MaterialLossRate > 0
		row.Source = "bom"
		if row.ComponentType == "finished_product" {
			if row.ComponentProductID <= 0 || row.QtyPerUnit <= 0 {
				return nil, fmt.Errorf("production BOM version has invalid finished-product component: %s", r.Product)
			}
			if row.ComponentBomSpecID > 0 && (row.ComponentBomVariantID <= 0 || strings.TrimSpace(componentInventoryUnit) == "") {
				return nil, fmt.Errorf("production BOM version has unavailable finished-product BOM specification component: %s", r.Product)
			}
			row.MaterialID = row.ComponentProductID
			row.MaterialName = firstNonEmpty(strings.TrimSpace(componentProductName+" "+componentSpecName), componentProductName, fmt.Sprintf("finished product %d", row.ComponentProductID))
			if row.ComponentBomSpecID > 0 {
				row.Unit = componentInventoryUnit
			} else {
				row.Unit = firstNonEmpty(componentProductInventoryUnit, "g")
			}
			row.Source = "finished_product"
		} else if row.MaterialID <= 0 || strings.TrimSpace(row.MaterialName) == "" || (row.RatioPct <= 0 && row.QtyPerUnit <= 0) {
			return nil, fmt.Errorf("production BOM version has invalid material line: %s", r.Product)
		}
		snapshot = append(snapshot, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(snapshot) == 0 {
		return nil, fmt.Errorf("production BOM version has no material lines: %s", r.Product)
	}
	return json.Marshal(snapshot)
}

// frozenRecipeGrossAllocations applies only to snapshots that explicitly
// record the newer gross-input allocation policy. Unmarked historical
// snapshots retain their original independently rounded material quantities.
func frozenRecipeGrossAllocations(rows []materialSnapshotRow, rawG int64) (map[int]int64, error) {
	marked := false
	for _, row := range rows {
		if row.RatioAllocationMode != "" {
			marked = true
			break
		}
	}
	if !marked {
		return nil, nil
	}
	indices := []int{}
	weights := []float64{}
	var ratioSum, lossRate float64
	var lossMode string
	for i, row := range rows {
		if row.Source == "packaging" && row.RatioAllocationMode == "" {
			continue
		}
		if normalizeBomConsumeUnit(row.ConsumeUnit) != "ratio_pct" {
			if row.RatioAllocationMode != "" {
				return nil, fmt.Errorf("冻结配方比例分摊标记无效")
			}
			continue
		}
		ratio := bomdomain.NormalizeRatioPct(row.RatioPct)
		if row.RatioAllocationMode != grossLargestRemainderRatioAllocationMode || !row.InputIncludesMaterialLoss || row.MaterialID <= 0 || strings.TrimSpace(row.MaterialName) == "" || !isWeightMaterialUnit(row.Unit) || row.Source == "packaging" || row.Source == "finished_product" || ratio <= 0 {
			return nil, fmt.Errorf("冻结配方比例分摊资料不完整")
		}
		currentLoss := normalizeMaterialLossRate(row.MaterialLossRate)
		currentMode := strings.TrimSpace(row.LossCalculationMode)
		if currentMode == "" {
			currentMode = legacyMaterialLossCalculationMode
		}
		if currentLoss <= 0 || (len(indices) > 0 && (math.Abs(currentLoss-lossRate) > 1e-9 || currentMode != lossMode)) {
			return nil, fmt.Errorf("冻结配方比例分摊损耗不一致")
		}
		lossRate, lossMode = currentLoss, currentMode
		indices = append(indices, i)
		weights = append(weights, ratio)
		ratioSum += ratio
	}
	if len(indices) == 0 || math.Abs(ratioSum-100) > 0.001 {
		return nil, fmt.Errorf("冻结配方比例分摊合计不是 100%%")
	}
	values, err := app.AllocateIncomingQuantities(rawG, weights)
	if err != nil {
		return nil, err
	}
	out := make(map[int]int64, len(indices))
	for i, index := range indices {
		out[index] = values[i]
	}
	return out, nil
}

func materialSnapshotNeedsTx(r ProduceRunRow, finished InvQty) ([]materialConsumptionNeed, bool, error) {
	raw := strings.TrimSpace(r.MaterialSnapshot)
	if raw == "" || raw == "[]" || raw == "null" {
		return nil, false, nil
	}
	var rows []materialSnapshotRow
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return nil, true, err
	}
	if len(rows) == 0 {
		return nil, false, nil
	}
	rawG := r.InputG
	if rawG <= 0 {
		rawG = r.NeedG
	}
	packedUnits := finished.Units
	if packedUnits < 0 {
		packedUnits = 0
	}
	outputG := finishedTotalG(r.SpecG, packedUnits, finished.LooseG)
	if r.OutputType == "material" {
		outputG = finished.LooseG
	}
	if outputG <= 0 {
		outputG = r.NeedG
	}
	allocations, err := frozenRecipeGrossAllocations(rows, rawG)
	if err != nil {
		return nil, true, err
	}
	needs := make([]materialConsumptionNeed, 0, len(rows))
	for rowIndex, row := range rows {
		if row.MaterialID <= 0 || strings.TrimSpace(row.MaterialName) == "" {
			continue
		}
		unit := strings.TrimSpace(row.Unit)
		if unit == "" {
			unit = "g"
		}
		source := strings.TrimSpace(row.Source)
		if source == "" {
			source = "bom"
		}
		qty := int64(0)
		qtyDecimal := float64(0)
		deductG, deductUnits := int64(0), int64(0)
		ratioPct := row.RatioPct
		if normalizeBomConsumeUnit(row.ConsumeUnit) == "ratio_pct" && !isWeightMaterialUnit(unit) && ratioPct <= 0 {
			ratioPct = 100
		}
		materialLossRate := normalizeMaterialLossRate(row.MaterialLossRate)
		lossCalculationMode := strings.TrimSpace(row.LossCalculationMode)
		if lossCalculationMode == "" {
			lossCalculationMode = legacyMaterialLossCalculationMode
		}
		if row.InputIncludesMaterialLoss {
			materialLossRate = 0
		}
		// A published BOM can identify a loose finished coffee unit in kg or g.
		// Keep measured grams all the way through planning and batch reservation.
		bulkFinished := source == "finished_product" && row.ComponentBomSpecID > 0 && isWeightMaterialUnit(unit)
		if source == "packaging" {
			qty = packedUnits
		} else if source == "finished_product" && !bulkFinished {
			qty = componentConsumptionQtyWithMaterialLossMode(row.ConsumeUnit, row.QtyPerUnit, ratioPct, unit, rawG, outputG, packedUnits, 0, row.OutputQty, row.OutputUnit, 0, lossCalculationMode)
		} else if isWeightMaterialUnit(unit) {
			if allocation, ok := allocations[rowIndex]; ok {
				deductG = allocation
			} else {
				deductG = componentConsumptionWeightGramsWithMaterialLossMode(
					row.ConsumeUnit, row.QtyPerUnit, ratioPct, unit, rawG, outputG,
					packedUnits, 0, row.OutputQty, row.OutputUnit, materialLossRate, lossCalculationMode,
				)
			}
			if productionWeightUnitGrams(unit) > 1 {
				qtyDecimal = float64(deductG) / productionWeightUnitGrams(unit)
			} else {
				qtyDecimal = float64(deductG)
			}
			qty = int64(math.Ceil(qtyDecimal))
		} else {
			qty = componentConsumptionQtyWithMaterialLossMode(row.ConsumeUnit, row.QtyPerUnit, ratioPct, unit, rawG, outputG, packedUnits, 0, row.OutputQty, row.OutputUnit, materialLossRate, lossCalculationMode)
		}
		if qty <= 0 && deductG <= 0 {
			continue
		}
		if deductG <= 0 {
			deductG, deductUnits = materialNeedToDeduct(unit, qty)
		}
		if source == "finished_product" && !bulkFinished {
			if row.ComponentBomSpecID > 0 || !isWeightMaterialUnit(unit) {
				deductG = 0
				deductUnits = qty
			} else {
				deductG = qty
				deductUnits = 0
			}
		}
		needs = append(needs, materialConsumptionNeed{
			MaterialID:            row.MaterialID,
			MaterialName:          strings.TrimSpace(row.MaterialName),
			Unit:                  unit,
			Warehouse:             stockdomain.WarehouseWIP,
			Qty:                   qty,
			QtyDecimal:            qtyDecimal,
			DeductG:               deductG,
			DeductUnits:           deductUnits,
			RatioPct:              row.RatioPct,
			MaterialLossRate:      materialLossRate,
			Source:                source,
			ComponentType:         row.ComponentType,
			ComponentProductID:    row.ComponentProductID,
			ComponentBomSpecID:    row.ComponentBomSpecID,
			ComponentBomVariantID: row.ComponentBomVariantID,
			ComponentSpecG:        row.ComponentSpecG,
			ConsumeUnit:           row.ConsumeUnit,
			QtyPerUnit:            row.QtyPerUnit,
			OutputQty:             row.OutputQty,
			OutputUnit:            row.OutputUnit,
		})
	}
	return needs, true, nil
}

func ensureWIPStockForRunningItemTx(ctx context.Context, tx pgx.Tx, schema string, r ProduceRunRow, materialSnapshot []byte) error {
	return ensureWIPStockForRunningItemWorkOrderTx(ctx, tx, schema, 0, r, materialSnapshot)
}

func runningItemWorkOrderMaterialNeedsTx(ctx context.Context, tx pgx.Tx, schema string, workOrderID int64, r ProduceRunRow, materialSnapshot []byte) ([]materialConsumptionNeed, error) {
	r.MaterialSnapshot = strings.TrimSpace(string(materialSnapshot))
	needs, ok, err := materialSnapshotNeedsTx(r, InvQty{Units: r.PlanUnits, LooseG: r.PlanLooseG})
	if err != nil {
		return nil, err
	}
	if ok && len(needs) > 0 {
		return needs, nil
	}
	if workOrderID > 0 {
		needs, err = workOrderReservationNeedsTx(ctx, tx, schema, workOrderID)
		if err != nil {
			return nil, err
		}
		if len(needs) == 0 {
			return nil, fmt.Errorf("WIP资料待完善: work order %d has no frozen material snapshot or reservation requirements", workOrderID)
		}
		return needs, nil
	}
	return currentMaterialNeedsTx(ctx, tx, schema, r, InvQty{Units: r.PlanUnits, LooseG: r.PlanLooseG})
}

func ensureWIPStockForRunningItemWorkOrderTx(ctx context.Context, tx pgx.Tx, schema string, workOrderID int64, r ProduceRunRow, materialSnapshot []byte) error {
	needs, err := runningItemWorkOrderMaterialNeedsTx(ctx, tx, schema, workOrderID, r, materialSnapshot)
	if err != nil {
		return err
	}
	return ensureWIPStockForWorkOrderNeedsTx(ctx, tx, schema, workOrderID, needs)
}

type workOrderWIPNeedCoverage struct {
	Need                 materialConsumptionNeed
	WIPG                 int64
	WIPUnits             int64
	CurrentConsumedG     int64
	CurrentConsumedUnits int64
	OtherReservedG       int64
	OtherReservedUnits   int64
	AvailableG           int64
	AvailableUnits       int64
	ShortageG            int64
	ShortageUnits        int64
}

func workOrderWIPCoverageForNeedsTx(ctx context.Context, tx pgx.Tx, schema string, workOrderID int64, needs []materialConsumptionNeed) ([]workOrderWIPNeedCoverage, error) {
	hasLocationUnits, err := schemaColumnExistsTx(ctx, tx, schema, "material_batch_locations", "qty_units")
	if err != nil {
		return nil, err
	}
	hasReservationUnits, err := schemaColumnExistsTx(ctx, tx, schema, "work_order_material_reservations", "reserved_units")
	if err != nil {
		return nil, err
	}
	hasReservationWorkOrder, err := schemaColumnExistsTx(ctx, tx, schema, "work_order_material_reservations", "work_order_id")
	if err != nil {
		return nil, err
	}
	hasBatchRemainingUnits, err := schemaColumnExistsTx(ctx, tx, schema, "material_batches", "remaining_units")
	if err != nil {
		return nil, err
	}
	hasWorkOrderStatus, err := schemaColumnExistsTx(ctx, tx, schema, "work_orders", "status")
	if err != nil {
		return nil, err
	}
	hasCustomerProcessingReservations, err := schemaColumnExistsTx(ctx, tx, schema, "customer_processing_material_reservations", "id")
	if err != nil {
		return nil, err
	}
	rows := make([]workOrderWIPNeedCoverage, 0)
	type sharedStockBudget struct {
		wipG, wipUnits, availableG, availableUnits int64
	}
	var checkCustomerBatches = hasWorkOrderStatus && hasCustomerProcessingReservations && workOrderID > 0
	var boundCustomerBatches bool
	stockBudgets := map[string]sharedStockBudget{}
	for _, need := range aggregateMaterialConsumptionNeeds(needs) {
		if need.Source == "finished_product" || need.ComponentType == "finished_product" {
			continue
		}
		if need.MaterialID <= 0 || (need.DeductG <= 0 && need.DeductUnits <= 0) {
			continue
		}
		warehouse := strings.TrimSpace(need.Warehouse)
		if warehouse == "" {
			warehouse = stockdomain.WarehouseWIP
		}
		var wipG, wipUnits int64
		if hasLocationUnits && hasBatchRemainingUnits {
			err = tx.QueryRow(ctx, fmt.Sprintf(`
				SELECT COALESCE(SUM(l.qty_g),0)::bigint,COALESCE(SUM(l.qty_units),0)::bigint
				FROM %s.material_batch_locations l
				JOIN %s.material_batches b ON b.id=l.material_batch_id
				WHERE l.material_id=$1
				  AND l.warehouse=$2
				  AND COALESCE(b.owner_customer_id,0)=$3
				  AND (l.qty_g > 0 OR l.qty_units > 0)
				  AND b.status='active'
				  AND (b.remaining_g > 0 OR b.remaining_units > 0)
				  AND COALESCE(b.quality_status,'unchecked') NOT IN ('hold','reject')
			`, schema, schema), need.MaterialID, warehouse, need.OwnerCustomerID).Scan(&wipG, &wipUnits)
		} else {
			err = tx.QueryRow(ctx, fmt.Sprintf(`
				SELECT COALESCE(SUM(l.qty_g),0)::bigint
				FROM %s.material_batch_locations l
				JOIN %s.material_batches b ON b.id=l.material_batch_id
				WHERE l.material_id=$1 AND l.warehouse=$2 AND COALESCE(b.owner_customer_id,0)=$3 AND l.qty_g>0
				  AND b.status='active' AND b.remaining_g>0
				  AND COALESCE(b.quality_status,'unchecked') NOT IN ('hold','reject')
			`, schema, schema), need.MaterialID, warehouse, need.OwnerCustomerID).Scan(&wipG)
			wipUnits = 0
		}
		if err != nil {
			return nil, err
		}
		var otherReservedG, otherReservedUnits int64
		if hasReservationUnits && hasReservationWorkOrder {
			if hasWorkOrderStatus {
				err = tx.QueryRow(ctx, fmt.Sprintf(`
					SELECT COALESCE(SUM(GREATEST(0,r.reserved_g-r.consumed_g-r.returned_g)),0)::bigint,
					       COALESCE(SUM(GREATEST(0,r.reserved_units-r.consumed_units-r.returned_units)),0)::bigint
					FROM %s.work_order_material_reservations r
					JOIN %s.work_orders wo ON wo.id=r.work_order_id
					WHERE r.material_id=$1 AND r.status='reserved'
					  AND COALESCE(NULLIF(r.source_warehouse,''),$3)=$3
					  AND COALESCE(r.source_owner_customer_id,0)=$4
					  AND wo.status IN ('released','running','partially_completed','paused')
					  AND ($2::bigint=0 OR r.work_order_id<>$2)
				`, schema, schema), need.MaterialID, workOrderID, warehouse, need.OwnerCustomerID).Scan(&otherReservedG, &otherReservedUnits)
			} else {
				err = tx.QueryRow(ctx, fmt.Sprintf(`
					SELECT COALESCE(SUM(GREATEST(0,reserved_g-consumed_g-returned_g)),0)::bigint,
					       COALESCE(SUM(GREATEST(0,reserved_units-consumed_units-returned_units)),0)::bigint
					FROM %s.work_order_material_reservations
					WHERE material_id=$1 AND status='reserved'
					  AND COALESCE(NULLIF(source_warehouse,''),$3)=$3
					  AND COALESCE(source_owner_customer_id,0)=$4
					  AND ($2::bigint=0 OR work_order_id<>$2)
				`, schema), need.MaterialID, workOrderID, warehouse, need.OwnerCustomerID).Scan(&otherReservedG, &otherReservedUnits)
			}
		} else {
			err = tx.QueryRow(ctx, fmt.Sprintf(`
				SELECT COALESCE(SUM(GREATEST(0,reserved_g-consumed_g-returned_g)),0)::bigint
				FROM %s.work_order_material_reservations
				WHERE material_id=$1 AND status='reserved'
				  AND COALESCE(NULLIF(source_warehouse,''),$2)=$2
				  AND COALESCE(source_owner_customer_id,0)=$3
			`, schema), need.MaterialID, warehouse, need.OwnerCustomerID).Scan(&otherReservedG)
			otherReservedUnits = 0
		}
		if err != nil {
			return nil, err
		}
		if hasCustomerProcessingReservations {
			var customerReservedG, customerReservedUnits int64
			if hasReservationWorkOrder {
				err = tx.QueryRow(ctx, fmt.Sprintf(`
					SELECT COALESCE(SUM(GREATEST(0,r.reserved_g-r.consumed_g-r.returned_g)),0)::bigint,
					       COALESCE(SUM(GREATEST(0,r.reserved_units-r.consumed_units-r.returned_units)),0)::bigint
					FROM %s.customer_processing_material_reservations r
					WHERE r.material_id=$1 AND r.component_type<>'finished_product' AND r.status='reserved'
					  AND ($2::bigint=0 OR r.work_order_id<>$2)
					  AND r.source_warehouse_code=$3
					  AND NOT EXISTS (
						SELECT 1 FROM %s.work_order_material_reservations wr
						WHERE wr.work_order_id=r.work_order_id AND wr.material_id=r.material_id AND wr.status='reserved'
					  )
				`, schema, schema), need.MaterialID, workOrderID, warehouse).Scan(&customerReservedG, &customerReservedUnits)
			} else {
				err = tx.QueryRow(ctx, fmt.Sprintf(`
					SELECT COALESCE(SUM(GREATEST(0,reserved_g-consumed_g-returned_g)),0)::bigint,
					       COALESCE(SUM(GREATEST(0,reserved_units-consumed_units-returned_units)),0)::bigint
					FROM %s.customer_processing_material_reservations
					WHERE material_id=$1 AND component_type<>'finished_product' AND status='reserved'
					  AND ($2::bigint=0 OR work_order_id<>$2)
					  AND source_warehouse_code=$3
				`, schema), need.MaterialID, workOrderID, warehouse).Scan(&customerReservedG, &customerReservedUnits)
			}
			if err != nil {
				return nil, err
			}
			otherReservedG += customerReservedG
			otherReservedUnits += customerReservedUnits
		}
		var currentConsumedG, currentConsumedUnits int64
		if workOrderID > 0 && hasReservationWorkOrder {
			if hasReservationUnits {
				err = tx.QueryRow(ctx, fmt.Sprintf(`
					SELECT COALESCE(SUM(consumed_g),0)::bigint,COALESCE(SUM(consumed_units),0)::bigint
					FROM %s.work_order_material_reservations
					WHERE work_order_id=$1 AND material_id=$2 AND component_bom_spec_id=$3 AND component_bom_variant_id=$4 AND component_spec_g=$5
				`, schema), workOrderID, need.MaterialID, need.ComponentBomSpecID, need.ComponentBomVariantID, need.ComponentSpecG).Scan(&currentConsumedG, &currentConsumedUnits)
			} else {
				err = tx.QueryRow(ctx, fmt.Sprintf(`
					SELECT COALESCE(SUM(consumed_g),0)::bigint
					FROM %s.work_order_material_reservations
					WHERE work_order_id=$1 AND material_id=$2 AND component_bom_spec_id=$3 AND component_bom_variant_id=$4 AND component_spec_g=$5
				`, schema), workOrderID, need.MaterialID, need.ComponentBomSpecID, need.ComponentBomVariantID, need.ComponentSpecG).Scan(&currentConsumedG)
			}
			if err != nil {
				return nil, err
			}
		}
		availableG := maxInt64(0, wipG-otherReservedG)
		availableUnits := maxInt64(0, wipUnits-otherReservedUnits)
		// The upstream order may have been released before its own stock reached
		// WIP. Show only batches eligible for this order at the actual start.
		if need.OwnerCustomerID > 0 && checkCustomerBatches {
			err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.work_orders w WHERE w.id=$1 AND to_jsonb(w)->'sales_spec_snapshot_json'?'processing_upstream_reserved')`, schema), workOrderID).Scan(&boundCustomerBatches)
			if err != nil {
				return nil, err
			}
			checkCustomerBatches = false
		}
		if need.OwnerCustomerID > 0 && boundCustomerBatches {
			use := app.OperationMaterialUse{MaterialID: need.MaterialID, OwnerCustomerID: need.OwnerCustomerID, Warehouse: warehouse, Unit: need.Unit}
			if need.DeductG > 0 {
				use.Unit = "g"
			}
			batches, e := startedMaterialBatchesTx(ctx, tx, schema, workOrderID, use)
			if e != nil {
				return nil, e
			}
			var qty int64
			for _, batch := range batches {
				qty += int64(batch.AvailableQty)
			}
			if need.DeductG > 0 {
				wipG, availableG = qty, qty
			} else {
				wipUnits, availableUnits = qty, qty
			}
		}
		stockKey := fmt.Sprintf("%s:%d:%d:%s:%s", normalizeBomComponentType(need.ComponentType), need.MaterialID, need.OwnerCustomerID, warehouse, strings.ToLower(strings.TrimSpace(need.Unit)))
		budget, hasBudget := stockBudgets[stockKey]
		if !hasBudget {
			budget = sharedStockBudget{wipG: wipG, wipUnits: wipUnits, availableG: availableG, availableUnits: availableUnits}
		}
		allocatedWIPG := minInt64(need.DeductG, budget.wipG)
		allocatedWIPUnits := minInt64(need.DeductUnits, budget.wipUnits)
		remainingNeedG := maxInt64(0, need.DeductG-currentConsumedG)
		remainingNeedUnits := maxInt64(0, need.DeductUnits-currentConsumedUnits)
		allocatedAvailableG := minInt64(remainingNeedG, budget.availableG)
		allocatedAvailableUnits := minInt64(remainingNeedUnits, budget.availableUnits)
		budget.wipG -= allocatedWIPG
		budget.wipUnits -= allocatedWIPUnits
		budget.availableG -= allocatedAvailableG
		budget.availableUnits -= allocatedAvailableUnits
		stockBudgets[stockKey] = budget
		row := workOrderWIPNeedCoverage{
			Need: need, WIPG: allocatedWIPG, WIPUnits: allocatedWIPUnits,
			CurrentConsumedG: currentConsumedG, CurrentConsumedUnits: currentConsumedUnits,
			OtherReservedG: otherReservedG, OtherReservedUnits: otherReservedUnits,
			AvailableG: allocatedAvailableG, AvailableUnits: allocatedAvailableUnits,
		}
		row.ShortageG = workOrderRemainingWIPShortage(need.DeductG, currentConsumedG, allocatedAvailableG)
		row.ShortageUnits = workOrderRemainingWIPShortage(need.DeductUnits, currentConsumedUnits, allocatedAvailableUnits)
		rows = append(rows, row)
	}
	return rows, nil
}

func schemaColumnExistsTx(ctx context.Context, tx pgx.Tx, schema, table, column string) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM information_schema.columns
			WHERE table_schema=$1 AND table_name=$2 AND column_name=$3
		)
	`, schema, table, column).Scan(&exists)
	return exists, err
}

func nonnegativeQuantity(value int64) int64 {
	if value < 0 {
		return 0
	}
	return value
}

func workOrderRemainingWIPShortage(required, consumed, available int64) int64 {
	return nonnegativeQuantity(required - consumed - available)
}

func ensureWIPStockForNeedsTx(ctx context.Context, tx pgx.Tx, schema string, needs []materialConsumptionNeed) error {
	return ensureWIPStockForWorkOrderNeedsTx(ctx, tx, schema, 0, needs)
}

func ensureWIPStockForWorkOrderNeedsTx(ctx context.Context, tx pgx.Tx, schema string, workOrderID int64, needs []materialConsumptionNeed) error {
	if workOrderID > 0 {
		usesFrozenSources, err := workOrderUsesFrozenComponentSourcesTx(ctx, tx, schema, workOrderID)
		if err != nil {
			return err
		}
		if usesFrozenSources {
			return ensureWorkOrderFrozenSourceBatchesTx(ctx, tx, schema, workOrderID)
		}
	}
	hasMaterials, err := schemaColumnExistsTx(ctx, tx, schema, "materials", "id")
	if err != nil {
		return err
	}
	if hasMaterials {
		materialIDs := make([]int64, 0)
		seen := map[int64]bool{}
		for _, need := range aggregateMaterialConsumptionNeeds(needs) {
			if need.MaterialID > 0 && !seen[need.MaterialID] {
				seen[need.MaterialID] = true
				materialIDs = append(materialIDs, need.MaterialID)
			}
		}
		if len(materialIDs) > 0 {
			rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT id FROM %s.materials WHERE id=ANY($1::bigint[]) ORDER BY id FOR UPDATE`, schema), materialIDs)
			if err != nil {
				return err
			}
			for rows.Next() {
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return err
			}
			rows.Close()
		}
	}
	coverage, err := workOrderWIPCoverageForNeedsTx(ctx, tx, schema, workOrderID, needs)
	if err != nil {
		if strings.Contains(err.Error(), "material_batches") || strings.Contains(err.Error(), "material_batch_locations") || strings.Contains(err.Error(), "quality_status") {
			return nil
		}
		return err
	}
	shortages := make([]string, 0)
	for _, row := range coverage {
		if row.ShortageG > 0 || row.ShortageUnits > 0 {
			name := strings.TrimSpace(row.Need.MaterialName)
			if name == "" {
				name = fmt.Sprintf("material %d", row.Need.MaterialID)
			}
			if row.Need.DeductG > 0 {
				shortages = append(shortages, fmt.Sprintf("%s need %dg, available %dg, reserved %dg", name, row.Need.DeductG, row.WIPG, row.OtherReservedG))
			} else {
				shortages = append(shortages, fmt.Sprintf("%s need %d%s, available %d%s, reserved %d%s", name, row.Need.DeductUnits, row.Need.Unit, row.WIPUnits, row.Need.Unit, row.OtherReservedUnits, row.Need.Unit))
			}
		}
	}
	if len(shortages) > 0 {
		return fmt.Errorf("WIP stock insufficient: %s; transfer raw material to WIP before starting production", strings.Join(shortages, "; "))
	}
	return nil
}

func deductMaterialsForRunningItemTx(ctx context.Context, tx pgx.Tx, schema string, r ProduceRunRow, finished InvQty, operator string) error {
	needs, err := calcRunningItemMaterialNeedsTx(ctx, tx, schema, r, finished)
	if err != nil {
		return err
	}
	return deductMaterialNeedsForRunningItemTx(ctx, tx, schema, r, needs, operator)
}

func deductMaterialsForRunOutputsTx(ctx context.Context, tx pgx.Tx, schema string, r ProduceRunRow, outputs []ProduceRunOutputRow, operator string) error {
	needs, err := materialNeedsForRunOutputsTx(ctx, tx, schema, r, outputs)
	if err != nil {
		return err
	}
	return deductMaterialNeedsForRunningItemTx(ctx, tx, schema, r, needs, operator)
}

func deductMaterialNeedsForRunningItemTx(ctx context.Context, tx pgx.Tx, schema string, r ProduceRunRow, needs []materialConsumptionNeed, operator string) error {
	for _, need := range needs {
		if need.DeductG <= 0 && need.DeductUnits <= 0 {
			continue
		}
		if need.Source == "finished_product" || need.ComponentType == "finished_product" {
			if err := deductFinishedProductComponentForRunningItemTx(ctx, tx, schema, r, need, operator); err != nil {
				return err
			}
			continue
		}
		var beforeG, beforeUnits int64
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT onhand_g,onhand_units FROM %s.materials WHERE id=$1 FOR UPDATE`, schema), need.MaterialID).Scan(&beforeG, &beforeUnits); err != nil {
			return err
		}
		allocations, err := materialBatchConsumptionsForRunningItemTx(ctx, tx, schema, r.ID, need.MaterialID, need.DeductG, need.DeductUnits)
		if err != nil {
			return err
		}
		if len(allocations) == 0 {
			allocations = []customerProcessingBatchAllocation{{Warehouse: stockdomain.WarehouseWIP, QtyG: need.DeductG, QtyUnits: need.DeductUnits}}
		}
		factoryDeductG, factoryDeductUnits := int64(0), int64(0)
		for _, alloc := range allocations {
			if alloc.OwnerCustomerID == 0 {
				factoryDeductG += alloc.QtyG
				factoryDeductUnits += alloc.QtyUnits
			}
		}
		afterG := beforeG - factoryDeductG
		afterUnits := beforeUnits - factoryDeductUnits
		if afterG < 0 || afterUnits < 0 {
			return fmt.Errorf("material stock insufficient: %s", need.MaterialName)
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.materials SET onhand_g=$2,onhand_units=$3,updated_at=now() WHERE id=$1`, schema), need.MaterialID, afterG, afterUnits); err != nil {
			return err
		}
		for _, alloc := range allocations {
			logDeductG := alloc.QtyG
			logDeductUnits := alloc.QtyUnits
			if _, err := tx.Exec(ctx, fmt.Sprintf(`
				INSERT INTO %s.material_consumption_logs(
					running_item_id,batch_id,product_id,product_name,spec_g,
					material_id,material_name,unit,deduct_g,deduct_units,
					before_g,after_g,before_units,after_units,operator,
					material_batch_id,material_batch_code
				) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
			`, schema),
				r.ID, r.BatchID, r.ProductID, r.Product, r.SpecG,
				need.MaterialID, need.MaterialName, need.Unit, logDeductG, logDeductUnits,
				beforeG, afterG, beforeUnits, afterUnits, operator,
				alloc.BatchID, alloc.BatchCode,
			); err != nil {
				return err
			}
			qty := stockLedgerQty{
				BeforeG:     beforeG,
				ChangeG:     -logDeductG,
				AfterG:      afterG,
				BeforeUnits: beforeUnits,
				ChangeUnits: -logDeductUnits,
				AfterUnits:  afterUnits,
			}
			warehouse := strings.TrimSpace(alloc.Warehouse)
			if warehouse == "" {
				warehouse = stockdomain.WarehouseWIP
			}
			if err := insertStockLedgerEntryOwnedTx(ctx, tx, schema,
				stockItemTypeMaterial, need.MaterialID, need.MaterialName, alloc.OwnerCustomerID, 0, warehouse,
				stockSourceProductionRun, r.ID, alloc.BatchCode, r.BatchID,
				qty, operator,
			); err != nil {
				return err
			}
		}
		if err := updateMaterialReservationConsumedTx(ctx, tx, schema, r.ID, need.MaterialID, need.DeductG, need.DeductUnits); err != nil {
			return err
		}
	}
	return nil
}

func deductFinishedProductComponentForRunningItemTx(ctx context.Context, tx pgx.Tx, schema string, r ProduceRunRow, need materialConsumptionNeed, operator string) error {
	productID := need.ComponentProductID
	if productID <= 0 {
		productID = need.MaterialID
	}
	need.DeductG, need.DeductUnits = normalizeCustomerProcessingFinishedQuantity(need.ComponentSpecG, need.DeductG, need.DeductUnits)
	if productID <= 0 || (need.DeductG <= 0 && need.DeductUnits <= 0) {
		return nil
	}
	specG := need.ComponentSpecG
	batchAllocations, err := finishedBatchConsumptionsForRunningItemTx(
		ctx, tx, schema, r.ID, productID, need.ComponentBomSpecID, need.ComponentBomVariantID,
		specG, need.DeductG, need.DeductUnits,
	)
	if err != nil {
		return err
	}
	if len(batchAllocations) == 0 {
		batchAllocations = []customerProcessingFinishedBatchAllocation{{
			Warehouse: stockdomain.WarehouseFinishedGoods,
			QtyG:      need.DeductG, QtyUnits: need.DeductUnits,
		}}
	}
	type warehouseBalance struct {
		beforeG, afterG         int64
		beforeUnits, afterUnits int64
	}
	balances := map[string]*warehouseBalance{}
	warehouseOrder := make([]string, 0)
	for index := range batchAllocations {
		allocation := &batchAllocations[index]
		warehouse := finishedProductAllocationWarehouse(*allocation)
		allocation.Warehouse = warehouse
		allocation.QtyG, allocation.QtyUnits = normalizeCustomerProcessingFinishedQuantity(specG, allocation.QtyG, allocation.QtyUnits)

		beforeUnits, beforeLooseG, loadErr := finishedInventoryQtyIdentityOwnedTx(ctx, tx, schema, productID, need.ComponentBomSpecID, specG, warehouse, allocation.OwnerCustomerID)
		if loadErr != nil {
			return loadErr
		}
		beforeG := finishedComponentTotalG(specG, beforeUnits, beforeLooseG)
		if beforeG < allocation.QtyG || beforeUnits < allocation.QtyUnits {
			return fmt.Errorf("finished product stock insufficient: %s", need.MaterialName)
		}
		afterUnits, afterLooseG := beforeUnits, beforeLooseG
		if specG <= 0 {
			afterUnits -= allocation.QtyUnits
			afterLooseG -= allocation.QtyG
		} else {
			afterUnits, afterLooseG, err = deductFinishedComponentQty(specG, beforeUnits, beforeLooseG, allocation.QtyG)
			if err != nil {
				return err
			}
		}
		afterG := finishedComponentTotalG(specG, afterUnits, afterLooseG)
		if err := upsertFinishedInventoryIdentityOwnedTx(
			ctx, tx, schema, productID, need.ComponentBomSpecID, need.ComponentBomVariantID,
			specG, warehouse, afterUnits, afterLooseG, allocation.OwnerCustomerID,
		); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.material_consumption_logs(
				running_item_id,batch_id,product_id,product_name,spec_g,
				material_id,material_name,unit,deduct_g,deduct_units,
				before_g,after_g,before_units,after_units,operator,
				material_batch_id,material_batch_code
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,0,$16)
		`, schema),
			r.ID, r.BatchID, r.ProductID, r.Product, r.SpecG,
			productID, need.MaterialName, "g", allocation.QtyG, allocation.QtyUnits,
			beforeG, afterG, beforeUnits, afterUnits, operator, allocation.BatchCode,
		); err != nil {
			return err
		}
		if err := insertStockLedgerEntryWithBomSpecOwnedTx(ctx, tx, schema,
			stockItemTypeFinishedProduct, productID, need.MaterialName,
			need.ComponentBomSpecID, need.ComponentBomVariantID, allocation.OwnerCustomerID, specG, warehouse,
			stockSourceProductionRun, r.ID, allocation.BatchCode, r.BatchID,
			stockLedgerQty{
				BeforeG:     beforeG,
				ChangeG:     -allocation.QtyG,
				AfterG:      afterG,
				BeforeUnits: beforeUnits,
				ChangeUnits: afterUnits - beforeUnits,
				AfterUnits:  afterUnits,
			}, operator,
		); err != nil {
			return err
		}
		balance, exists := balances[warehouse]
		if !exists {
			balance = &warehouseBalance{beforeG: beforeG, beforeUnits: beforeUnits}
			balances[warehouse] = balance
			warehouseOrder = append(warehouseOrder, warehouse)
		}
		balance.afterG = afterG
		balance.afterUnits = afterUnits
	}
	var beforeG, afterG, beforeUnits, afterUnits int64
	for _, warehouse := range warehouseOrder {
		balance := balances[warehouse]
		beforeG += balance.beforeG
		afterG += balance.afterG
		beforeUnits += balance.beforeUnits
		afterUnits += balance.afterUnits
	}
	return postgresinfra.AuditInsertTx(ctx, tx, schema, operator, "produce_running", &r.ID, "consume_finished_product_component", postgresinfra.StrPtr("finished_product_component_consumption"), postgresinfra.StrPtr(fmt.Sprintf("%d", beforeG)), postgresinfra.StrPtr(fmt.Sprintf("%d", afterG)), postgresinfra.AuditMeta{
		"running_item_id":                           r.ID,
		"batch_id":                                  r.BatchID,
		"drip_demand":                               true,
		"drip_product_id":                           r.ProductID,
		"drip_product_name":                         r.Product,
		"drip_spec_g":                               r.SpecG,
		"drip_need_g":                               r.NeedG,
		"upstream_roast_demand_g":                   need.DeductG,
		"upstream_product_id":                       productID,
		"upstream_product_name":                     need.MaterialName,
		"finished_product_component_consumption":    true,
		"finished_product_component_before_g":       beforeG,
		"finished_product_component_after_g":        afterG,
		"finished_product_component_change_g":       -need.DeductG,
		"finished_product_component_component_spec": specG,
		"finished_product_component_warehouse":      strings.Join(warehouseOrder, ","),
	})
}

func finishedProductAllocationWarehouse(allocation customerProcessingFinishedBatchAllocation) string {
	if warehouse := strings.TrimSpace(allocation.Warehouse); warehouse != "" {
		return warehouse
	}
	if allocation.ReservationID > 0 {
		return stockdomain.WarehouseWIP
	}
	return stockdomain.WarehouseFinishedGoods
}

func finishedComponentConsumptionWarehouse(allocations []customerProcessingFinishedBatchAllocation) (string, error) {
	warehouses := map[string]bool{}
	for _, allocation := range allocations {
		warehouses[finishedProductAllocationWarehouse(allocation)] = true
	}
	if len(warehouses) > 1 {
		return "", fmt.Errorf("finished-product consumption mixes customer processing WIP and unreserved stock")
	}
	for warehouse := range warehouses {
		return warehouse, nil
	}
	return stockdomain.WarehouseFinishedGoods, nil
}

func finishedComponentTotalG(specG, units, looseG int64) int64 {
	if specG <= 0 {
		return looseG
	}
	return units*specG + looseG
}

func deductFinishedComponentQty(specG, units, looseG, deductG int64) (int64, int64, error) {
	if deductG <= 0 {
		return units, looseG, nil
	}
	if specG <= 0 {
		if looseG < deductG {
			return 0, 0, fmt.Errorf("finished product stock insufficient")
		}
		return units, looseG - deductG, nil
	}
	after, deductedG, gapG, err := invDeduct(specG, InvQty{Units: units, LooseG: looseG}, deductG)
	if err != nil {
		return 0, 0, err
	}
	if gapG > 0 || deductedG != deductG {
		return 0, 0, fmt.Errorf("finished product stock insufficient")
	}
	return after.Units, after.LooseG, nil
}

func aggregateMaterialConsumptionNeeds(needs []materialConsumptionNeed) []materialConsumptionNeed {
	byMaterial := map[string]materialConsumptionNeed{}
	order := make([]string, 0, len(needs))
	for _, need := range needs {
		if need.MaterialID <= 0 {
			continue
		}
		warehouse := strings.TrimSpace(need.Warehouse)
		if warehouse == "" {
			warehouse = stockdomain.WarehouseWIP
		}
		key := fmt.Sprintf("%s:%d:%d:%d:%d:%d:%s:%s", normalizeBomComponentType(need.ComponentType), need.MaterialID, need.ComponentBomSpecID, need.ComponentBomVariantID, need.ComponentSpecG, need.OwnerCustomerID, warehouse, strings.ToLower(strings.TrimSpace(need.Unit)))
		row, ok := byMaterial[key]
		if !ok {
			row = materialConsumptionNeed{
				MaterialID:            need.MaterialID,
				MaterialName:          need.MaterialName,
				Unit:                  need.Unit,
				OwnerCustomerID:       need.OwnerCustomerID,
				Warehouse:             warehouse,
				RatioPct:              need.RatioPct,
				Source:                need.Source,
				ComponentType:         need.ComponentType,
				ComponentProductID:    need.ComponentProductID,
				ComponentBomSpecID:    need.ComponentBomSpecID,
				ComponentBomVariantID: need.ComponentBomVariantID,
				ComponentSpecG:        need.ComponentSpecG,
				ConsumeUnit:           need.ConsumeUnit,
				QtyPerUnit:            need.QtyPerUnit,
			}
			order = append(order, key)
		}
		if row.MaterialName == "" {
			row.MaterialName = need.MaterialName
		}
		if row.Unit == "" {
			row.Unit = need.Unit
		}
		row.Qty += need.Qty
		row.QtyDecimal += need.QtyDecimal
		row.DeductG += need.DeductG
		row.DeductUnits += need.DeductUnits
		byMaterial[key] = row
	}
	out := make([]materialConsumptionNeed, 0, len(order))
	for _, key := range order {
		out = append(out, byMaterial[key])
	}
	return out
}

func reservedWIPGForMaterialTx(ctx context.Context, tx pgx.Tx, schema string, materialID int64) (int64, error) {
	hasCustomerReservations, err := schemaColumnExistsTx(ctx, tx, schema, "customer_processing_material_reservations", "id")
	if err != nil {
		return 0, err
	}
	var reservedG int64
	query := fmt.Sprintf(`
		SELECT COALESCE(SUM(GREATEST(0,wr.reserved_g-wr.consumed_g-wr.returned_g)),0)::bigint
		FROM %s.work_order_material_reservations wr
		WHERE wr.material_id=$1 AND wr.status='reserved'
	`, schema)
	if hasCustomerReservations {
		query += fmt.Sprintf(`
		  AND NOT EXISTS (
			SELECT 1 FROM %s.customer_processing_material_reservations cpr
			WHERE cpr.work_order_id=wr.work_order_id AND cpr.material_id=wr.material_id AND cpr.status='reserved'
		  )
		`, schema)
	}
	err = tx.QueryRow(ctx, query, materialID).Scan(&reservedG)
	if err != nil {
		if strings.Contains(err.Error(), "work_order_material_reservations") {
			return 0, nil
		}
		return 0, err
	}
	if !hasCustomerReservations {
		return reservedG, nil
	}
	var customerReservedG int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(SUM(GREATEST(0,r.reserved_g-r.consumed_g-r.returned_g)),0)::bigint
		FROM %s.customer_processing_material_reservations r
		LEFT JOIN %s.warehouses w ON w.code=r.source_warehouse_code AND w.active=true
		WHERE r.material_id=$1 AND r.component_type<>'finished_product' AND r.status='reserved'
		  AND (r.material_batch_id>0 OR w.kind='wip')
	`, schema, schema), materialID).Scan(&customerReservedG)
	if err != nil {
		if strings.Contains(err.Error(), "customer_processing_material_reservations") {
			return reservedG, nil
		}
		return 0, err
	}
	reservedG += customerReservedG
	return reservedG, nil
}

func createMaterialReservationsForRunningItemTx(ctx context.Context, tx pgx.Tx, schema string, workOrderID, runningItemID int64, needs []materialConsumptionNeed) error {
	for _, need := range aggregateManufacturingConsumptionNeeds(needs) {
		if need.Source == "finished_product" || need.ComponentType == "finished_product" {
			componentType, componentID, componentSpecG := manufacturingNeedIdentity(need)
			bomSpecID, bomVariantID := manufacturingNeedBOMSpecIdentity(need)
			requiredG, requiredUnits := manufacturingNeedCanonicalQuantities(need)
			if componentID <= 0 || (requiredG <= 0 && requiredUnits <= 0) {
				continue
			}
			var existing bool
			if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.work_order_material_reservations WHERE work_order_id=$1 AND component_type=$2 AND component_id=$3 AND component_bom_spec_id=$4 AND component_spec_g=$5 AND status='reserved')`, schema), workOrderID, componentType, componentID, bomSpecID, componentSpecG).Scan(&existing); err != nil {
				return err
			}
			if existing {
				continue
			}
			if _, err := tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.work_order_material_reservations(work_order_id,running_item_id,material_id,material_name,unit,component_type,component_id,component_bom_spec_id,component_bom_variant_id,component_spec_g,required_g,required_units,reserved_g,reserved_units,status,created_at,updated_at) VALUES($1,$2,0,$3,$4,$5,$6,$7,$8,$9,$10,$11,$10,$11,'reserved',now(),now())`, schema), workOrderID, runningItemID, need.MaterialName, need.Unit, componentType, componentID, bomSpecID, bomVariantID, componentSpecG, requiredG, requiredUnits); err != nil {
				return err
			}
			continue
		}
		if need.MaterialID <= 0 || (need.DeductG <= 0 && need.DeductUnits <= 0) {
			continue
		}
		tag, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.work_order_material_reservations
			SET running_item_id=$2,updated_at=now()
			WHERE work_order_id=$1
			  AND material_id=$3
			  AND status='reserved'
			  AND running_item_id IN (0,$2)
		`, schema), workOrderID, runningItemID, need.MaterialID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() > 0 {
			continue
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.work_order_material_reservations(
				work_order_id,running_item_id,material_id,material_name,unit,
				required_g,required_units,reserved_g,reserved_units,status,created_at,updated_at
			) VALUES($1,$2,$3,$4,$5,$6,$7,$6,$7,'reserved',now(),now())
		`, schema), workOrderID, runningItemID, need.MaterialID, need.MaterialName, need.Unit, need.DeductG, need.DeductUnits); err != nil {
			return err
		}
	}
	return nil
}

func updateMaterialReservationConsumedTx(ctx context.Context, tx pgx.Tx, schema string, runningItemID, materialID, consumedG, consumedUnits int64) error {
	if runningItemID <= 0 || materialID <= 0 || (consumedG <= 0 && consumedUnits <= 0) {
		return nil
	}
	_, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.work_order_material_reservations
		SET consumed_g=LEAST(reserved_g, consumed_g+$3),
		    consumed_units=LEAST(reserved_units, consumed_units+$4),
		    updated_at=now()
		WHERE running_item_id=$1 AND material_id=$2 AND status='reserved'
	`, schema), runningItemID, materialID, consumedG, consumedUnits)
	if err != nil && strings.Contains(err.Error(), "work_order_material_reservations") {
		return nil
	}
	return err
}

func releaseMaterialReservationsForRunningItemTx(ctx context.Context, tx pgx.Tx, schema string, runningItemID int64) error {
	_, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.work_order_material_reservations
		SET status='released',
		    returned_g=GREATEST(0,reserved_g-consumed_g),
		    returned_units=GREATEST(0,reserved_units-consumed_units),
		    updated_at=now()
		WHERE running_item_id=$1 AND status='reserved'
	`, schema), runningItemID)
	if err != nil && strings.Contains(err.Error(), "work_order_material_reservations") {
		return nil
	}
	if err != nil {
		return err
	}
	hasBindings, err := schemaColumnExistsTx(ctx, tx, schema, "work_order_material_reservation_batches", "id")
	if err != nil || !hasBindings {
		return err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.work_order_material_reservation_batches binding
		SET status='released',
		    returned_g=GREATEST(0,reserved_g-consumed_g),
		    returned_units=GREATEST(0,reserved_units-consumed_units),
		    updated_at=now()
		WHERE binding.status='reserved' AND binding.work_order_id IN (
			SELECT id FROM %s.work_orders WHERE running_item_id=$1
		)
	`, schema, schema), runningItemID)
	return err
}

func releaseMaterialReservationsForWorkOrderTx(ctx context.Context, tx pgx.Tx, schema string, workOrderID int64) error {
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_supply_allocations SET status='released' WHERE work_order_id=$1`, schema), workOrderID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.work_order_material_reservations
		SET status='released',
		    returned_g=GREATEST(0,reserved_g-consumed_g),
		    returned_units=GREATEST(0,reserved_units-consumed_units),
		    updated_at=now()
		WHERE work_order_id=$1 AND status='reserved'
	`, schema), workOrderID)
	if err != nil && strings.Contains(err.Error(), "work_order_material_reservations") {
		return nil
	}
	if err != nil {
		return err
	}
	hasBindings, err := schemaColumnExistsTx(ctx, tx, schema, "work_order_material_reservation_batches", "id")
	if err != nil || !hasBindings {
		return err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.work_order_material_reservation_batches
		SET status='released',
		    returned_g=GREATEST(0,reserved_g-consumed_g),
		    returned_units=GREATEST(0,reserved_units-consumed_units),
		    updated_at=now()
		WHERE work_order_id=$1 AND status='reserved'
	`, schema), workOrderID)
	return err
}

func completeMaterialReservationsForRunningItemTx(ctx context.Context, tx pgx.Tx, schema string, runningItemID int64) error {
	_, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.work_order_material_reservations
		SET status='consumed',
		    returned_g=GREATEST(0,reserved_g-consumed_g),
		    returned_units=GREATEST(0,reserved_units-consumed_units),
		    updated_at=now()
		WHERE running_item_id=$1 AND status='reserved'
	`, schema), runningItemID)
	if err != nil && strings.Contains(err.Error(), "work_order_material_reservations") {
		return nil
	}
	if err != nil {
		return err
	}
	hasBindings, err := schemaColumnExistsTx(ctx, tx, schema, "work_order_material_reservation_batches", "id")
	if err != nil || !hasBindings {
		return err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.work_order_material_reservation_batches binding
		SET status='consumed',
		    returned_g=GREATEST(0,reserved_g-consumed_g),
		    returned_units=GREATEST(0,reserved_units-consumed_units),
		    updated_at=now()
		WHERE binding.status='reserved' AND binding.work_order_id IN (
			SELECT id FROM %s.work_orders WHERE running_item_id=$1
		)
	`, schema, schema), runningItemID)
	return err
}

func materialBatchAllocationsTx(ctx context.Context, tx pgx.Tx, schema string, materialID int64, deductG int64) ([]stockdomain.BatchAllocation, error) {
	if deductG <= 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT b.id,b.batch_code,l.qty_g,COALESCE(b.quality_status,'unchecked')
		FROM %s.material_batch_locations l
		JOIN %s.material_batches b ON b.id=l.material_batch_id
		WHERE l.material_id=$1
		  AND l.warehouse=$2
		  AND l.qty_g > 0
		  AND b.status='active'
		  AND b.remaining_g > 0
		ORDER BY b.received_at, b.id
		FOR UPDATE OF l,b
	`, schema, schema), materialID, stockdomain.WarehouseWIP)
	if err != nil {
		if strings.Contains(err.Error(), "material_batches") || strings.Contains(err.Error(), "material_batch_locations") || strings.Contains(err.Error(), "quality_status") {
			return nil, nil
		}
		return nil, err
	}
	defer rows.Close()
	available := make([]stockdomain.BatchAvailability, 0)
	var frozenG int64
	for rows.Next() {
		var batch stockdomain.BatchAvailability
		var qualityStatus string
		if err := rows.Scan(&batch.BatchID, &batch.BatchCode, &batch.AvailableG, &qualityStatus); err != nil {
			return nil, err
		}
		if qualityStatus == "hold" || qualityStatus == "reject" {
			frozenG += batch.AvailableG
			continue
		}
		available = append(available, batch)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(available) == 0 {
		if frozenG > 0 {
			return nil, fmt.Errorf("WIP stock blocked by quality status for material %d", materialID)
		}
		return nil, fmt.Errorf("WIP stock insufficient for material %d", materialID)
	}
	allocations, err := stockdomain.AllocateFIFO(available, deductG)
	if err != nil {
		if frozenG > 0 {
			return nil, fmt.Errorf("WIP stock blocked by quality status for material %d", materialID)
		}
		return nil, err
	}
	for _, alloc := range allocations {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.material_batch_locations
			SET qty_g=qty_g-$2,
			    updated_at=now()
			WHERE material_batch_id=$1 AND warehouse=$3
		`, schema), alloc.BatchID, alloc.QtyG, stockdomain.WarehouseWIP); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.material_batches
			SET remaining_g=remaining_g-$2,
			    status=CASE WHEN remaining_g-$2 <= 0 THEN 'consumed' ELSE status END
			WHERE id=$1
		`, schema), alloc.BatchID, alloc.QtyG); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.stock_batches
			SET remaining_g=GREATEST(0, remaining_g-$2)
			WHERE batch_code=$1
		`, schema), alloc.BatchCode, alloc.QtyG); err != nil {
			return nil, err
		}
	}
	return allocations, nil
}

func listMaterialConsumptionSummaryTx(ctx context.Context, tx pgx.Tx, schema string, runningItemID int64) ([]materialConsumptionSummaryItem, error) {
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT material_id,
		       COALESCE(material_name,''),
		       COALESCE(unit,''),
		       SUM(deduct_g)::bigint,
		       SUM(deduct_units)::bigint,
		       COALESCE(NULLIF(material_batch_code,''),'')
		FROM %s.material_consumption_logs
		WHERE running_item_id=$1
		GROUP BY material_id, material_name, unit, COALESCE(NULLIF(material_batch_code,''),'')
		ORDER BY material_name, material_id, COALESCE(NULLIF(material_batch_code,''),'')
	`, schema), runningItemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]materialConsumptionSummaryItem, 0)
	for rows.Next() {
		var item materialConsumptionSummaryItem
		if err := rows.Scan(&item.MaterialID, &item.MaterialName, &item.Unit, &item.DeductG, &item.DeductUnits, &item.BatchCode); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func marshalMaterialConsumptionSummary(items []materialConsumptionSummaryItem) ([]byte, error) {
	if len(items) == 0 {
		return []byte("[]"), nil
	}
	return json.Marshal(items)
}
