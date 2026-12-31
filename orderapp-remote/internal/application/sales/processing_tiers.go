package sales

import (
	"fmt"
	"math"
	"strings"

	"orderapp/internal/domain/inventory"
)

type ProcessingTier struct {
	MinQuantity float64 `json:"min_quantity"`
	UnitPrice   float64 `json:"unit_price"`
}

// Tiers are inclusive lower bounds. The final tier has no upper bound.
type ProcessingRulePricing struct {
	// SpecGroup links multi-select rows within one version for editing only.
	// Pricing and tier locks always use the individual product/spec and rule ID.
	SpecGroup             int              `json:"spec_group,omitempty"`
	DynamicProcessing     bool             `json:"dynamic_processing,omitempty"`
	ProductID             int64            `json:"product_id,omitempty"`
	BomSpecID             int64            `json:"bom_spec_id,omitempty"`
	ProductName           string           `json:"product_name,omitempty"`
	SpecName              string           `json:"spec_name,omitempty"`
	CombinedOperationID   int64            `json:"combined_operation_id,omitempty"`
	CombinedOperationName string           `json:"combined_operation_name,omitempty"`
	OperationID           int64            `json:"operation_id,omitempty"`
	OperationName         string           `json:"operation_name,omitempty"`
	BillingUnit           string           `json:"billing_unit,omitempty"`
	Tiers                 []ProcessingTier `json:"tiers,omitempty"`
	MaterialID            int64            `json:"material_id,omitempty"`
	MaterialName          string           `json:"material_name,omitempty"`
}

type ProcessingMaterialMeasure struct {
	Grams int64
	Units int64
}

func (m ProcessingMaterialMeasure) Quantity(unit string) (float64, error) {
	if m.Grams < 0 || m.Units < 0 {
		return 0, fmt.Errorf("厂供物料净用量小于零，请核对领退料")
	}
	if factor := inventory.BulkWeightUnitGrams(unit); factor > 0 {
		if m.Units != 0 {
			return 0, fmt.Errorf("厂供物料计量记录与锁定的重量单位不符")
		}
		return float64(m.Grams) / float64(factor), nil
	}
	if m.Grams != 0 || strings.TrimSpace(unit) == "" {
		return 0, fmt.Errorf("厂供物料计量记录与锁定的计件单位不符")
	}
	return float64(m.Units), nil
}

type ProcessingOperationMeasure struct {
	ProductID  int64 `json:"product_id,omitempty"`
	BomSpecID  int64 `json:"bom_spec_id,omitempty"`
	InputKG    float64
	OutputKG   float64
	OutputQty  float64
	OutputUnit string
	Minutes    float64
}

type ProcessingQuoteItem struct {
	Dynamic       *DynamicProcessingItem `json:"dynamic,omitempty"`
	OperationIDs  []int64                `json:"operation_ids,omitempty"`
	GramsPerUnit  float64                `json:"grams_per_unit,omitempty"`
	LineNo        int                    `json:"line_no"`
	BagsPerBox    float64                `json:"bags_per_box,omitempty"`
	InventoryUnit string                 `json:"inventory_unit"`
}
type ProcessingQuote struct {
	DynamicProcessing bool                    `json:"dynamic_processing,omitempty"`
	TemplateID        int64                   `json:"template_id"`
	TemplateName      string                  `json:"template_name"`
	TemplateVersionID int64                   `json:"template_version_id"`
	VersionNo         int                     `json:"version_no"`
	TotalAmount       float64                 `json:"total_amount"`
	Lines             []ProcessingBillingLine `json:"lines"`
	Pending           []string                `json:"pending,omitempty"`
	Items             []ProcessingQuoteItem   `json:"items,omitempty"`
}

func (r ProcessingRulePricing) Validate(basis string) error {
	if r.OperationID < 0 {
		return fmt.Errorf("请选择有效工序")
	}
	if basis == BillingBasisFactoryMaterialConsumed {
		if r.MaterialID <= 0 || r.OperationID != 0 || r.BillingUnit == "" || len(r.Tiers) != 0 {
			return fmt.Errorf("按净用量收费请选择厂供物料和计价单位，并填写固定单价")
		}
	} else if r.MaterialID != 0 {
		return fmt.Errorf("此计费依据不能指定厂供物料")
	}
	if r.BillingUnit != "" {
		valid := false
		switch basis {
		case BillingBasisActualInputKG, BillingBasisActualOutputKG:
			valid = r.BillingUnit == "kg"
		case BillingBasisActualUnits:
			valid = r.BillingUnit == "袋" || r.BillingUnit == "盒" || r.BillingUnit == "件"
		case BillingBasisActualMinutes:
			valid = r.BillingUnit == "分钟"
		case BillingBasisFixedPerWorkOrder:
			valid = r.BillingUnit == "工单"
		case BillingBasisFactoryMaterialActualCost:
			valid = r.BillingUnit == "元"
		case BillingBasisFactoryMaterialConsumed:
			valid = true // The settings repository validates it against this material.
		}
		if !valid {
			return fmt.Errorf("计价单位与计费来源不匹配")
		}
	}
	for i, t := range r.Tiers {
		if math.IsNaN(t.MinQuantity) || math.IsInf(t.MinQuantity, 0) || math.IsNaN(t.UnitPrice) || math.IsInf(t.UnitPrice, 0) || t.UnitPrice < 0 || t.MinQuantity < 0 || i == 0 && t.MinQuantity != 0 || i > 0 && t.MinQuantity <= r.Tiers[i-1].MinQuantity {
			return fmt.Errorf("首档从0起，阶梯门槛须递增，单价须非负")
		}
		if basis == BillingBasisActualUnits && t.MinQuantity != math.Trunc(t.MinQuantity) {
			return fmt.Errorf("按件数收费的门槛须为整数")
		}
	}
	return nil
}
func (r OutsourceTemplateRule) EffectiveUnit() string {
	if r.BillingUnit != "" {
		return r.BillingUnit
	}
	switch r.Basis {
	case BillingBasisActualInputKG, BillingBasisActualOutputKG:
		return "kg"
	case BillingBasisActualUnits:
		return "件"
	case BillingBasisActualMinutes:
		return "分钟"
	case BillingBasisFactoryMaterialActualCost:
		return "元"
	default:
		return "工单"
	}
}
func (r OutsourceTemplateRule) priceFor(qty float64) ProcessingTier {
	t := ProcessingTier{UnitPrice: r.UnitPrice}
	for _, candidate := range r.Tiers {
		if qty < candidate.MinQuantity {
			break
		}
		t = candidate
	}
	return t
}

func (r OutsourceTemplateRule) billingQuantity(m ProcessingBillingMetrics, op ProcessingOperationMeasure, base float64) (float64, error) {
	if r.OperationID > 0 {
		switch r.Basis {
		case BillingBasisActualInputKG:
			return op.InputKG, nil
		case BillingBasisActualOutputKG:
			return op.OutputKG, nil
		case BillingBasisActualMinutes:
			return op.Minutes, nil
		case BillingBasisActualUnits:
			base = op.OutputQty
		default:
			return base, nil
		}
	}
	if r.Basis != BillingBasisActualUnits {
		return base, nil
	}
	source := m.InventoryUnit
	if r.OperationID > 0 {
		source = op.OutputUnit
	}
	target := r.EffectiveUnit()
	if source == "g" || source == "kg" || source == "克" || source == "公斤" || source == "千克" {
		grams := op.OutputKG * 1000
		if r.OperationID == 0 {
			grams = m.ActualOutputKG * 1000
		}
		if grams <= 0 || m.GramsPerUnit <= 0 || m.InventoryUnit == "kg" || m.InventoryUnit == "g" {
			return 0, fmt.Errorf("%s缺少重量到包装件的规格换算", r.Name)
		}
		source = m.InventoryUnit
		base = grams / m.GramsPerUnit
	}
	if source == target || target == "件" && source != "" {
		return base, nil
	}
	if m.BagsPerBox > 0 {
		if source == "盒" && target == "袋" {
			return base * m.BagsPerBox, nil
		}
		if source == "袋" && target == "盒" {
			return base / m.BagsPerBox, nil
		}
	}
	if source == "盒" && target == "袋" {
		return 0, fmt.Errorf("%s缺少从盒到袋的规格换算，请在代加工费用模板中设置制袋装盒组合价和仅装盒单价，再为客户绑定已发布版本", r.Name)
	}
	return 0, fmt.Errorf("%s缺少从%s到%s的规格换算", r.Name, source, target)
}
