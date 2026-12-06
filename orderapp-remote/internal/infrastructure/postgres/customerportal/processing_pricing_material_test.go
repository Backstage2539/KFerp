package customerportal

import (
	"testing"

	app "orderapp/internal/application/customerportal"
	sales "orderapp/internal/application/sales"
)

func TestPrivateProductFactoryIngredientPreviewPricing(t *testing.T) {
	materials := []app.ProcessingMaterialPreview{
		{MaterialID: 1, OwnerType: "customer", ComponentType: "material", RequiredG: 12500},
		{MaterialID: 2, OwnerType: "customer", ComponentType: "material", RequiredG: 7500},
		{MaterialID: 3, OwnerType: "factory", ComponentType: "material", RequiredG: 3500},
		{MaterialID: 3, OwnerType: "factory", ComponentType: "material", RequiredG: 1500},
		{MaterialID: 3, OwnerType: "factory", ComponentType: "finished_product", RequiredUnits: 50},
	}
	rules := []sales.OutsourceTemplateRule{
		{Basis: sales.BillingBasisFactoryMaterialConsumed, FeeType: "material", ProcessingRulePricing: sales.ProcessingRulePricing{MaterialID: 3, BillingUnit: "kg"}, UnitPrice: 18.5},
		{Basis: sales.BillingBasisActualUnits, FeeType: "processing", UnitPrice: 0.45},
	}
	metrics := sales.ProcessingBillingMetrics{ActualUnits: 50, FactoryMaterialNet: forecastFactoryMaterials(materials)}
	lines, total, err := sales.CalculateProcessingBillingLines(metrics, rules)
	if err != nil || len(lines) != 2 || total != 115 || lines[0].BaseQuantity != 5 || lines[0].Amount != 92.5 {
		t.Fatalf("50件厂供报价 lines=%+v total=%v err=%v", lines, total, err)
	}
}
