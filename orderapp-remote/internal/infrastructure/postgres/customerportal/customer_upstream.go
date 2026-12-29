package customerportal

import (
	"context"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/customerportal"
)

const customerMaterialInput = "customer_material"

func (r Repository) markPrivateIntermediatesTx(ctx context.Context, tx pgx.Tx, customerID int64, types []app.ProcessingWorkOrderType) error {
	var variants []int64
	byVariant := make(map[int64][]int)
	for i, p := range types {
		if p.ProductID > 0 && p.BomVariantID > 0 && len(p.BOMComponents) > 0 {
			variants = append(variants, p.BomVariantID)
			byVariant[p.BomVariantID] = append(byVariant[p.BomVariantID], i)
		}
	}
	if len(variants) == 0 {
		return nil
	}
	// Published components preserve BOM line order. A finished product can
	// have the same numeric ID as an unrelated manufactured material.
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT i.variant_id,i.material_id,
 row_number() OVER(PARTITION BY i.variant_id ORDER BY i.id)-1,
 COALESCE(m.is_semi_finished AND NOT m.is_customer_supplied,false)
 FROM %[1]s.production_bom_version_items i
 LEFT JOIN %[1]s.materials m ON i.component_type='material' AND m.id=i.material_id AND m.owner_customer_id=$1 AND m.deprecated_at IS NULL
 WHERE i.variant_id=ANY($2)`, r.schema), customerID, variants)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var variant, id int64
		var line int
		var made bool
		if err := rows.Scan(&variant, &id, &line, &made); err != nil {
			return err
		}
		for _, index := range byVariant[variant] {
			parts := types[index].BOMComponents
			if line < len(parts) && parts[line].MaterialID == id && parts[line].OwnerType == "customer" {
				parts[line].IsSemiFinished = made
			}
		}
	}
	return rows.Err()
}

// Only physical customer inputs can be converted here. Passing a variant
// explicitly stops the supply resolver from following forecast chains.
func (r Repository) processingCustomerInputSourcesTx(ctx context.Context, tx pgx.Tx, customer int64, recipe processingIntermediateRecipe, lock bool, refs *processingReservationRefs) ([]processingAvailabilitySource, int64, error) {
	sources, raw, err := r.processingOwnerSupplyWithRefsTx(ctx, tx, customer, recipe.material, "material", 0, 0, lock, "customer", refs, 0)
	if err != nil {
		return nil, 0, err
	}
	var out []processingAvailabilitySource
	for _, s := range sources {
		if s.SourceCustomerID != customer || s.AvailableG <= 0 {
			continue
		}
		s.OwnerType, s.Grounded, s.StockInputType = "virtual", true, customerMaterialInput
		s.SupplierMaterialID, s.SupplierUnitFactor = recipe.material, recipe.factor
		s.RawAvailableG, s.AvailableUnits = s.AvailableG, 0
		s.AvailableG = int64(math.Floor(float64(s.RawAvailableG)*recipe.factor + 1e-8))
		out = append(out, s)
	}
	return out, raw.ReservedG, nil
}

func processingUpstreamPreview(recipe processingIntermediateRecipe, sources []processingAvailabilitySource, required, reservedRawG int64) *app.ProcessingUpstreamPreview {
	if recipe.material <= 0 || recipe.factor <= 0 {
		return nil
	}
	up := app.ProcessingUpstreamPreview{MaterialID: recipe.material, MaterialName: recipe.inputName, OutputG: required, ReservedG: reservedRawG}
	for _, s := range sources {
		if s.StockInputType == customerMaterialInput {
			up.AvailableG += s.RawAvailableG
		} else {
			up.OutputG -= s.AvailableG
		}
	}
	if up.OutputG <= 0 {
		return nil
	}
	// Respect whole-gram rounding at each warehouse, just like the reservations.
	left := up.OutputG
	for _, s := range sources {
		if s.StockInputType != customerMaterialInput {
			continue
		}
		g := minInt64(s.AvailableG, left)
		up.RequiredG += int64(math.Ceil(float64(g)/recipe.factor - 1e-8))
		left -= g
	}
	up.ShortageG = int64(math.Ceil(float64(left)/recipe.factor - 1e-8))
	up.RequiredG += up.ShortageG
	return &up
}
