package sales

import (
	"context"
	"fmt"
	"math"
)

// The binding IDs identify the published recipes actually selected for this sale.
type PurchaseProcessingRoute struct {
	SourceProductID   int64   `json:"source_product_id"`
	SourceSpecID      int64   `json:"source_spec_id"`
	SourceVariantID   int64   `json:"source_variant_id"`
	SourceVersionID   int64   `json:"source_version_id"`
	SourceGrams       int64   `json:"source_grams"`
	BeanMaterialID    int64   `json:"bean_material_id"`
	GrindVersionID    int64   `json:"grind_version_id"`
	PowderMaterialID  int64   `json:"powder_material_id"`
	GroundPerBean     float64 `json:"ground_per_bean"`
	ProductID         int64   `json:"product_id"`
	ProductName       string  `json:"product_name"`
	VersionID         int64   `json:"version_id"`
	SpecID            int64   `json:"bom_spec_id"`
	VariantID         int64   `json:"bom_variant_id"`
	DripGrams         int64   `json:"drip_grams"`
	PowderPerBag      float64 `json:"powder_per_bag"`
	DripRouteID       int64   `json:"process_route_id"`
	DripOperationID   int64   `json:"operation_id"`
	DripStepID        int64   `json:"step_id"`
	DripOperationName string  `json:"operation_name"`
	Ambiguous         bool    `json:"ambiguous"`
}

type PurchaseProcessingJob struct {
	ID        int64  `json:"id"`
	Number    string `json:"number"`
	Stage     string `json:"stage"`
	Status    string `json:"status"`
	Qualified int64  `json:"qualified"`
}

type PurchaseProcessingBill struct {
	Number string  `json:"number"`
	Amount float64 `json:"amount"`
	Paid   float64 `json:"paid"`
}

type PurchaseProcessingHistoryLine struct {
	UnbilledActual *float64 `json:"unbilled_actual,omitempty"`
	PurchaseProcessingStatus
	OrderID      int64                    `json:"order_id"`
	OrderNo      string                   `json:"order_no"`
	SourceItemID int64                    `json:"source_item_id"`
	ProductName  string                   `json:"product_name"`
	Jobs         []PurchaseProcessingJob  `json:"jobs"`
	Bills        []PurchaseProcessingBill `json:"bills,omitempty"`
}

type PurchaseProcessingStatus struct {
	Purchased  int64   `json:"purchased"`
	Processed  int64   `json:"processed"`
	Grams      int64   `json:"grams"`
	UnitPrice  float64 `json:"unit_price"`
	Goods      float64 `json:"goods"`
	Estimate   float64 `json:"estimate"`
	Expected   int64   `json:"expected"`
	InputGrams int64   `json:"input_grams"`
	Whole      int64   `json:"whole"`
	Qualified  int64   `json:"qualified"`
	Billed     float64 `json:"billed"`
	Paid       float64 `json:"paid"`
}

type PurchaseProcessingEstimate struct {
	WholeUnits int64 `json:"whole_units"`
	InputGrams int64 `json:"input_grams"`
	Bags       int64 `json:"bags"`
}

func (r PurchaseProcessingRoute) Estimate(purchased, processed int64) (PurchaseProcessingEstimate, error) {
	var out PurchaseProcessingEstimate
	if purchased <= 0 || processed <= 0 || processed > purchased || purchased > 1_000_000 {
		return out, fmt.Errorf("加工数量须在购买数量以内")
	}
	if r.Ambiguous {
		return out, fmt.Errorf("同一挂耳规格有多条生产路线，请在商品档案核对")
	}
	if r.SourceGrams <= 0 || processed > math.MaxInt64/r.SourceGrams || r.DripGrams <= 0 || !(r.PowderPerBag > 0) || !(r.GroundPerBean > 0 && r.GroundPerBean <= 1) {
		return out, fmt.Errorf("请核对已发布配方的投入重量与产出")
	}
	input := processed * r.SourceGrams
	bags := math.Floor(float64(input)*r.GroundPerBean/r.PowderPerBag + 1e-9)
	if bags < 1 || bags >= math.MaxInt64 {
		return out, fmt.Errorf("加工投入量无法生产有效数量的挂耳")
	}
	return PurchaseProcessingEstimate{WholeUnits: purchased - processed, InputGrams: input, Bags: int64(bags)}, nil
}

// Qualified is cumulative for one work order, including all partial reports.
func (r PurchaseProcessingRoute) ProcessingCharges(qualified int64, rules []OutsourceTemplateRule, materials map[int64]ProcessingMaterialMeasure) ([]ProcessingBillingLine, float64, error) {
	if qualified < 0 || r.DripOperationID <= 0 {
		return nil, 0, fmt.Errorf("请核对挂耳工序及合格袋数")
	}
	metrics := ProcessingBillingMetrics{InventoryUnit: "袋", ActualUnits: float64(qualified), Operations: map[int64]ProcessingOperationMeasure{r.DripOperationID: {OutputQty: float64(qualified), OutputUnit: "袋"}}, FactoryMaterialNet: materials}
	dynamic := DynamicProcessingEnabled(rules)
	rules, err := SingleProductProcessingRules(r.ProductID, r.SpecID, metrics.Operations, rules)
	if err != nil {
		return nil, 0, err
	}
	var selected []OutsourceTemplateRule
	bagRules := 0
	for _, rule := range rules {
		switch {
		case rule.OperationID == r.DripOperationID && rule.Basis == BillingBasisActualUnits && (rule.EffectiveUnit() == "袋" || rule.EffectiveUnit() == "件"):
			if !dynamic || dynamicCore(rule.FeeType) {
				bagRules++
			}
			selected = append(selected, rule)
		case rule.Basis == BillingBasisFactoryMaterialConsumed && rule.MaterialID > 0 && rule.MaterialID != r.BeanMaterialID && rule.MaterialID != r.PowderMaterialID:
			selected = append(selected, rule)
		}
	}
	if bagRules != 1 {
		return nil, 0, fmt.Errorf("费用模板须为挂耳工序设置一条按合格袋数计费的规则")
	}
	return CalculateProcessingBillingLines(metrics, selected)
}

type PurchaseProcessingOption struct {
	TargetVariantID int64 `json:"target_variant_id"`
	Grams           int64 `json:"grams"`
}
type PurchaseProcessingOptions struct {
	DefaultGrams int64                      `json:"default_grams"`
	Label        string                     `json:"label"`
	Options      []PurchaseProcessingOption `json:"options"`
}
type PurchaseProcessingRepository interface {
	PopulatePurchaseProcessingOptions(context.Context, int64, []ProductBOMSpecOption) error
	FactoryProcessingRoutes(context.Context, int64, int64, int64) ([]PurchaseProcessingRoute, error)
	QuotePurchaseProcessing(context.Context, PurchaseProcessingRequest) (PurchaseProcessingQuote, error)
}

type PurchaseProcessingSelection struct {
	Cancel          bool   `json:"cancel,omitempty"`
	Processed       int64  `json:"processed_units"`
	TargetVariantID int64  `json:"target_variant_id"`
	QuoteToken      string `json:"quote_token,omitempty"`
}
type PurchaseProcessingRequest struct {
	CustomerID      int64 `json:"customer_id"`
	ProductID       int64 `json:"product_id"`
	SpecID          int64 `json:"bom_spec_id"`
	VariantID       int64 `json:"bom_variant_id"`
	Purchased       int64 `json:"purchased_units"`
	Processed       int64 `json:"processed_units"`
	TargetVariantID int64 `json:"target_variant_id"`
}
type PurchaseProcessingQuote struct {
	Token string `json:"token"`
	PurchaseProcessingEstimate
	Route             PurchaseProcessingRoute `json:"route"`
	TemplateID        int64                   `json:"template_id"`
	TemplateVersionID int64                   `json:"template_version_id"`
	Label             string                  `json:"label"`
	FeeLines          []ProcessingBillingLine `json:"fee_lines"`
	Fee               float64                 `json:"fee"`
}

func (s *Service) PopulatePurchaseProcessingOptions(ctx context.Context, customer int64, specs []ProductBOMSpecOption) error {
	repo, ok := s.repo.(PurchaseProcessingRepository)
	if !ok {
		return nil
	}
	return repo.PopulatePurchaseProcessingOptions(ctx, customer, specs)
}
func (s *Service) FactoryProcessingRoutes(ctx context.Context, product, spec, variant int64) ([]PurchaseProcessingRoute, error) {
	repo, ok := s.repo.(PurchaseProcessingRepository)
	if !ok {
		return nil, fmt.Errorf("购豆加工服务不可用")
	}
	return repo.FactoryProcessingRoutes(ctx, product, spec, variant)
}
func (s *Service) QuotePurchaseProcessing(ctx context.Context, request PurchaseProcessingRequest) (PurchaseProcessingQuote, error) {
	repo, ok := s.repo.(PurchaseProcessingRepository)
	if !ok {
		return PurchaseProcessingQuote{}, fmt.Errorf("购豆加工服务不可用")
	}
	return repo.QuotePurchaseProcessing(ctx, request)
}
