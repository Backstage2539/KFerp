package customerportal

import (
	"context"
	"fmt"
	app "orderapp/internal/application/customerportal"
	sales "orderapp/internal/application/sales"

	"github.com/jackc/pgx/v5"
)

func forecastFactoryMaterials(materials []app.ProcessingMaterialPreview) map[int64]sales.ProcessingMaterialMeasure {
	measures := make(map[int64]sales.ProcessingMaterialMeasure)
	for _, m := range materials {
		if m.OwnerType != "factory" || m.ComponentType != "material" {
			continue
		}
		measure := measures[m.MaterialID]
		measure.Grams += m.RequiredG
		measure.Units += m.RequiredUnits
		measures[m.MaterialID] = measure
	}
	return measures
}

func (r Repository) validatePrivateProductMaterialPricesTx(ctx context.Context, tx pgx.Tx, materials []app.ProcessingMaterialPreview, rules []sales.OutsourceTemplateRule) error {
	billedMaterial := map[int64]bool{}
	for _, rule := range rules {
		if rule.Basis == sales.BillingBasisFactoryMaterialConsumed {
			billedMaterial[rule.MaterialID] = true
		}
	}
	var unpriced []int64
	for id := range forecastFactoryMaterials(materials) {
		if !billedMaterial[id] {
			unpriced = append(unpriced, id)
		}
	}
	if len(unpriced) == 0 {
		return nil
	}
	var name string
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT name FROM %s.materials WHERE id=ANY($1)
 AND lower(trim(kind)) NOT IN ('pack','packaging','packaging_material','package','packing','包材','包装材料') ORDER BY id LIMIT 1`, r.schema), unpriced).Scan(&name)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	return app.ProcessingPricingConfigurationError{Reason: fmt.Sprintf("厂供原料「%s」尚未设置材料单价，请联系工厂", name)}
}
