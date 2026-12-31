package sales

import (
	"fmt"
	"math"
	"slices"
	"sort"
)

// A dynamic quote freezes a complete pricing input per ordered product. The
// quantities in a later batch may change, but the original tier stays locked.
type DynamicProcessingItem struct {
	LineNo             int                                  `json:"line_no"`
	ProductID          int64                                `json:"product_id"`
	BomSpecID          int64                                `json:"bom_spec_id"`
	BomVariantID       int64                                `json:"bom_variant_id"`
	InventoryUnit      string                               `json:"inventory_unit"`
	Qty                float64                              `json:"qty"`
	OrderedQty         float64                              `json:"ordered_qty"`
	GramsPerUnit       float64                              `json:"grams_per_unit,omitempty"`
	BagsPerBox         float64                              `json:"bags_per_box,omitempty"`
	StockBags          float64                              `json:"stock_bags,omitempty"`
	BagProductID       int64                                `json:"bag_product_id,omitempty"`
	BagBomSpecID       int64                                `json:"bag_bom_spec_id,omitempty"`
	BagOperationID     int64                                `json:"bag_operation_id,omitempty"`
	BoxOperationID     int64                                `json:"box_operation_id,omitempty"`
	Operations         map[int64]ProcessingOperationMeasure `json:"operations"`
	FactoryMaterialNet map[int64]ProcessingMaterialMeasure  `json:"factory_material_net,omitempty"`
}

func DynamicProcessingEnabled(rules []OutsourceTemplateRule) bool {
	for _, r := range rules {
		if r.DynamicProcessing {
			return true
		}
	}
	return false
}

func sameSpecGroupPricing(a, b OutsourceTemplateRuleInput) bool {
	return a.Name == b.Name && a.FeeType == b.FeeType && a.Basis == b.Basis &&
		a.OperationID == b.OperationID && a.CombinedOperationID == b.CombinedOperationID &&
		a.BillingUnit == b.BillingUnit && a.UnitPrice == b.UnitPrice && slices.Equal(a.Tiers, b.Tiers)
}

func validateDynamicTemplate(input []OutsourceTemplateRuleInput) error {
	active := false
	for _, r := range input {
		active = active || r.DynamicProcessing
	}
	seen := map[dynamicSlot]string{}
	groups := map[int]int{}
	for i, r := range input {
		if r.SpecGroup != 0 {
			if r.SpecGroup < 0 || !active || r.ProductID <= 0 || r.BomSpecID <= 0 || r.MaterialID != 0 {
				return fmt.Errorf("%s 多选分组仅适用于按下单量锁价的指定商品规格", r.Name)
			}
			if first, ok := groups[r.SpecGroup]; !ok {
				groups[r.SpecGroup] = i
			} else if !sameSpecGroupPricing(input[first], r) {
				return fmt.Errorf("%s 同组商品规格的计费规则和阶梯单价须一致", r.Name)
			}
		}
		if !active {
			if r.CombinedOperationID != 0 || r.ProductID != 0 || r.BomSpecID != 0 {
				return fmt.Errorf("请启用按下单量锁价后再设置商品规格及组合工序")
			}
			continue
		}
		if r.ProductID < 0 || r.BomSpecID < 0 || (r.ProductID == 0) != (r.BomSpecID == 0) {
			return fmt.Errorf("请选择完整的商品及 BOM 规格")
		}
		if r.CombinedOperationID != 0 && (r.CombinedOperationID < 0 || r.OperationID <= 0 || r.OperationID == r.CombinedOperationID || r.BillingUnit != "盒" || r.Basis != BillingBasisActualUnits || !dynamicCore(r.FeeType)) {
			return fmt.Errorf("组合价须选择不同的制袋和装盒工序，按实际成品件数以盒计价")
		}
		if (r.Basis == BillingBasisActualUnits || r.Basis == BillingBasisActualInputKG) && r.OperationID == 0 {
			return fmt.Errorf("%s 请选择实际计费工序，按件或投入重量收费不能使用整工单通用", r.Name)
		}
		if r.MaterialID > 0 && r.ProductID > 0 {
			return fmt.Errorf("厂供物料按实际净用量计费，无需指定商品规格")
		}
		key := dynamicKey(r.ProcessingRulePricing, r.FeeType, r.Basis)
		if _, duplicate := seen[key]; duplicate {
			return fmt.Errorf("%s 在同一规格上有重复计费规则，请分别指定适用商品规格", r.Name)
		}
		seen[key] = r.BillingUnit
		input[i].DynamicProcessing = true
	}
	for _, r := range input {
		if r.CombinedOperationID == 0 {
			continue
		}
		single := dynamicKey(r.ProcessingRulePricing, r.FeeType, r.Basis)
		single.combined = 0
		general := single
		general.product, general.spec = 0, 0
		if seen[single] != "盒" && seen[general] != "盒" {
			return fmt.Errorf("%s 请增加同一装盒工序的单独装盒规则，填写约定单价", r.Name)
		}
	}
	return nil
}

type dynamicSlot struct {
	product, spec, op, combined, material int64
	fee, basis                            string
}

func dynamicCore(fee string) bool { return fee == "processing" || fee == "packaging" }
func dynamicKey(p ProcessingRulePricing, fee, basis string) dynamicSlot {
	if dynamicCore(fee) && basis == BillingBasisActualUnits {
		fee = "processing"
	}
	return dynamicSlot{p.ProductID, p.BomSpecID, p.OperationID, p.CombinedOperationID, p.MaterialID, fee, basis}
}

// Match a pricing rule to the operation's own product, never its display name.
// An exact product/spec binding overrides the general rule for the same service.
func dynamicRulesFor(item DynamicProcessingItem, rules []OutsourceTemplateRule) ([]OutsourceTemplateRule, error) {
	var out []OutsourceTemplateRule
	selected := map[dynamicSlot]int{}
	needsPrice := map[int64]bool{}
	for _, r := range rules {
		op, exists := item.Operations[r.OperationID]
		if r.OperationID > 0 && !exists {
			continue
		}
		if r.CombinedOperationID != 0 && (item.BagsPerBox <= 0 || item.BoxOperationID != r.OperationID || item.BagOperationID != r.CombinedOperationID) {
			continue
		}
		product, spec := item.ProductID, item.BomSpecID
		if op.ProductID > 0 {
			product, spec = op.ProductID, op.BomSpecID
		}
		exact := r.ProductID > 0 && product == r.ProductID && spec == r.BomSpecID
		// A shared packaging operation does not make standalone bags a carton.
		// Only an explicit binding to these bags should require a conversion.
		if !exact && r.Basis == BillingBasisActualUnits && dynamicCore(r.FeeType) && r.BillingUnit == "盒" &&
			item.InventoryUnit == "袋" && op.OutputUnit == "袋" && item.BagsPerBox == 0 {
			continue
		}
		if r.ProductID > 0 && dynamicCore(r.FeeType) && r.Basis == BillingBasisActualUnits && r.CombinedOperationID == 0 && r.OperationID > 0 {
			needsPrice[r.OperationID] = true
		}
		if r.ProductID > 0 && !exact {
			continue
		}
		key := dynamicKey(r.ProcessingRulePricing, r.FeeType, r.Basis)
		key.product, key.spec = 0, 0
		if prev, ok := selected[key]; ok {
			if (r.ProductID > 0) == (out[prev].ProductID > 0) {
				return nil, fmt.Errorf("%s 与 %s 重复计费，请核对适用商品规格", r.Name, out[prev].Name)
			}
			if r.ProductID > 0 {
				out[prev] = r
			}
			continue
		}
		selected[key] = len(out)
		out = append(out, r)
	}
	for _, r := range out {
		if dynamicCore(r.FeeType) && r.Basis == BillingBasisActualUnits {
			delete(needsPrice, r.OperationID)
			delete(needsPrice, r.CombinedOperationID)
		}
	}
	if len(needsPrice) > 0 {
		return nil, fmt.Errorf("该工序未找到与商品规格匹配的计件单价，请核对计费模板")
	}
	return out, nil
}

// A single-product order has no recursive processing plan. Only the price
// for its actual operation and product can apply, never a bundled price.
func SingleProductProcessingRules(product, spec int64, metrics ProcessingBillingMetrics, rules []OutsourceTemplateRule) ([]OutsourceTemplateRule, error) {
	if !DynamicProcessingEnabled(rules) {
		return rules, nil
	}
	if product <= 0 || spec <= 0 {
		for _, r := range rules {
			_, present := metrics.Operations[r.OperationID]
			if r.ProductID > 0 && r.CombinedOperationID == 0 && (present || r.OperationID == 0) && (product <= 0 || r.ProductID == product) {
				return nil, fmt.Errorf("工单缺少商品规格，无法区分适用单价，请核对计费模板")
			}
		}
	}
	return dynamicRulesFor(DynamicProcessingItem{
		ProductID: product, BomSpecID: spec, Operations: metrics.Operations,
		InventoryUnit: metrics.InventoryUnit, BagsPerBox: metrics.BagsPerBox,
	}, rules)
}

func lockedDynamicItem(item DynamicProcessingItem, locked *ProcessingQuote) (*DynamicProcessingItem, error) {
	if locked == nil {
		return nil, nil
	}
	for _, row := range locked.Items {
		if row.LineNo != item.LineNo {
			continue
		}
		d := row.Dynamic
		if d == nil || d.ProductID != item.ProductID || d.BomSpecID != item.BomSpecID || d.BomVariantID != item.BomVariantID || d.InventoryUnit != item.InventoryUnit || d.BagsPerBox != item.BagsPerBox {
			return nil, fmt.Errorf("第%d行商品或规格与原锁价不一致", item.LineNo)
		}
		return d, nil
	}
	return nil, fmt.Errorf("第%d行未找到原锁价", item.LineNo)
}

func CalculateDynamicProcessingQuote(template ProcessingQuote, rules []OutsourceTemplateRule, items []DynamicProcessingItem, locked *ProcessingQuote) (ProcessingQuote, error) {
	return dynamicQuote(template, rules, items, locked, nil)
}

// SettleDynamicProcessingItem uses posted receipts and completed operation
// measures. It never changes a published rule or a saved customer quote.
func SettleDynamicProcessingItem(locked ProcessingQuote, rules []OutsourceTemplateRule, item DynamicProcessingItem, actual ProcessingBillingMetrics) (ProcessingQuote, error) {
	return dynamicQuote(locked, rules, []DynamicProcessingItem{item}, &locked, &actual)
}

func dynamicQuote(template ProcessingQuote, rules []OutsourceTemplateRule, items []DynamicProcessingItem, locked *ProcessingQuote, actual *ProcessingBillingMetrics) (ProcessingQuote, error) {
	var empty ProcessingQuote
	if !DynamicProcessingEnabled(rules) || len(items) == 0 {
		return empty, fmt.Errorf("请选择已启用按下单量锁价的加工模板和有效商品")
	}
	if locked != nil && (!locked.DynamicProcessing || locked.TemplateID != template.TemplateID || locked.TemplateVersionID != template.TemplateVersionID) {
		return empty, fmt.Errorf("锁价模板版本不一致")
	}
	q := ProcessingQuote{TemplateID: template.TemplateID, TemplateVersionID: template.TemplateVersionID, TemplateName: template.TemplateName, VersionNo: template.VersionNo, DynamicProcessing: true, Lines: []ProcessingBillingLine{}}
	seen := map[int]bool{}
	for _, item := range items {
		if item.LineNo <= 0 || seen[item.LineNo] || item.Qty <= 0 || item.ProductID <= 0 || item.InventoryUnit == "" {
			return empty, fmt.Errorf("请核对加工商品、数量和行号")
		}
		seen[item.LineNo] = true
		orig, err := lockedDynamicItem(item, locked)
		if err != nil {
			return empty, err
		}
		item.OrderedQty = item.Qty
		if orig != nil {
			item.OrderedQty = orig.OrderedQty
		}
		row := ProcessingQuoteItem{LineNo: item.LineNo, InventoryUnit: item.InventoryUnit, BagsPerBox: item.BagsPerBox, GramsPerUnit: item.GramsPerUnit, Dynamic: &item}
		for id := range item.Operations {
			row.OperationIDs = append(row.OperationIDs, id)
		}
		sort.Slice(row.OperationIDs, func(i, j int) bool { return row.OperationIDs[i] < row.OperationIDs[j] })
		q.Items = append(q.Items, row)
		selected, e := dynamicRulesFor(item, rules)
		if e != nil {
			return empty, e
		}
		if err = q.priceDynamicItem(item, selected, locked, actual); err != nil {
			return empty, err
		}
	}
	return q, nil
}

func (q *ProcessingQuote) priceDynamicItem(item DynamicProcessingItem, rules []OutsourceTemplateRule, locked *ProcessingQuote, actual *ProcessingBillingMetrics) error {
	boxed := item.BoxOperationID > 0
	bagCount := item.Qty*item.BagsPerBox - item.StockBags
	if boxed && (item.BagOperationID <= 0 || item.BagOperationID == item.BoxOperationID || item.BagsPerBox <= 0 || math.Trunc(item.BagsPerBox) != item.BagsPerBox || item.StockBags < 0 || bagCount < 0 || math.Trunc(item.StockBags) != item.StockBags || math.Trunc(item.Qty) != item.Qty || item.InventoryUnit != "盒") {
		return fmt.Errorf("请核对装盒规格、每盒袋数及现货袋数")
	}
	m := ProcessingBillingMetrics{InventoryUnit: item.InventoryUnit, BagsPerBox: item.BagsPerBox, GramsPerUnit: item.GramsPerUnit, ActualUnits: item.Qty, ActualOutputKG: item.Qty * item.GramsPerUnit / 1000, Operations: item.Operations, FactoryMaterialNet: item.FactoryMaterialNet}
	if actual != nil {
		m = *actual
		m.ActualUnits = item.Qty
		m.InventoryUnit = item.InventoryUnit
		m.BagsPerBox = item.BagsPerBox
		m.GramsPerUnit = item.GramsPerUnit
		m.Operations = item.Operations
		m.FactoryMaterialNet = item.FactoryMaterialNet
	}
	combo, pure, bag, hasService := false, false, false, false
	for _, r := range rules {
		if r.Basis != BillingBasisActualUnits || !dynamicCore(r.FeeType) {
			continue
		}
		switch {
		case r.CombinedOperationID > 0:
			combo = true
		case r.OperationID == item.BoxOperationID && r.BillingUnit == "盒":
			pure = true
		case r.OperationID == item.BagOperationID && r.BillingUnit == "袋":
			bag = true
		}
	}
	if boxed {
		if !pure && (!combo || item.StockBags > 0) {
			return fmt.Errorf("缺少仅装盒单价，请在代加工费用模板为装盒工序增加独立的元/盒规则")
		}
		if !combo && !bag && bagCount > 0 {
			return fmt.Errorf("缺少制袋单价，请配置制袋工序或制袋装盒组合价")
		}
	}
	for _, r := range rules {
		if r.VersionID > 0 && r.VersionID != q.TemplateVersionID {
			return fmt.Errorf("加工规则版本不一致")
		}
		if r.FeeType != "material" {
			hasService = true
		}
		if actual == nil && (r.Basis == BillingBasisActualMinutes || r.Basis == BillingBasisFactoryMaterialActualCost) {
			q.Pending = append(q.Pending, r.Name+"待实际确认")
			continue
		}
		measure := m
		if boxed && r.Basis == BillingBasisActualUnits {
			var n float64
			var unit string
			switch {
			case r.OperationID == item.BoxOperationID:
				n, unit = item.Qty, "盒"
				if combo && dynamicCore(r.FeeType) {
					if r.CombinedOperationID > 0 {
						n = bagCount / item.BagsPerBox
					} else {
						n = item.StockBags / item.BagsPerBox
					}
				}
			case r.OperationID == item.BagOperationID:
				if combo && dynamicCore(r.FeeType) {
					continue
				}
				n, unit = bagCount, "袋"
			}
			if unit != "" {
				if n == 0 {
					continue
				}
				measure.Operations = map[int64]ProcessingOperationMeasure{r.OperationID: {OutputQty: n, OutputUnit: unit}}
			}
		}
		// Resolve the quantity before applying the locked tier. This also validates
		// unit compatibility and net material consumption through the shared engine.
		rows, _, err := CalculateProcessingBillingLines(measure, []OutsourceTemplateRule{r})
		if err != nil {
			return err
		}
		for _, line := range rows {
			if line.BaseQuantity == 0 {
				if r.Basis == BillingBasisActualInputKG {
					return fmt.Errorf("%s 缺少可核对的工序投入重量，请核对配方或实绩", r.Name)
				}
				if r.Basis == BillingBasisActualOutputKG {
					return fmt.Errorf("%s 缺少可核对的工序产出重量，请核对配方或实绩", r.Name)
				}
				continue
			}
			tierQty := line.BaseQuantity
			if boxed && r.OperationID == item.BoxOperationID && r.Basis == BillingBasisActualUnits {
				tierQty = item.OrderedQty
			} else if locked != nil && r.Basis != BillingBasisFixedPerWorkOrder {
				tierQty = roundProcessingBillingQuantity(line.BaseQuantity * item.OrderedQty / item.Qty)
			}
			tier := r.priceFor(tierQty)
			if locked != nil {
				for _, old := range locked.Lines {
					if old.LineNo == item.LineNo && old.RuleID == r.ID && (r.ID > 0 || old.OperationID == r.OperationID && old.FeeName == r.Name) {
						tier = ProcessingTier{MinQuantity: old.TierMinQuantity, UnitPrice: old.UnitPrice}
						break
					}
				}
			}
			line.TierMinQuantity = tier.MinQuantity
			line.UnitPrice = tier.UnitPrice
			line.Amount = roundProcessingMoney(line.BaseQuantity * line.UnitPrice)
			line.LineNo = item.LineNo
			q.Lines = append(q.Lines, line)
			q.TotalAmount = roundProcessingMoney(q.TotalAmount + line.Amount)
		}
	}
	if !hasService {
		return fmt.Errorf("第%d行缺少与商品规格匹配的加工费，请核对计费模板", item.LineNo)
	}
	return nil
}

// ApplyProcessingLocks preserves the original price break on single-product
// orders when the actual number of qualified units differs from the estimate.
func ApplyProcessingLocks(actual, estimated []ProcessingBillingLine) float64 {
	var total float64
	for i := range actual {
		line := &actual[i]
		for _, old := range estimated {
			if old.RuleID == line.RuleID && old.RuleID > 0 {
				line.TierMinQuantity, line.UnitPrice = old.TierMinQuantity, old.UnitPrice
				line.Amount = roundProcessingMoney(line.BaseQuantity * line.UnitPrice)
				break
			}
		}
		total = roundProcessingMoney(total + line.Amount)
	}
	return total
}
