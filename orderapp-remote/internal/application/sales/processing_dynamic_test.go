package sales

import (
	"strings"
	"testing"
)

func dynamicRule(id, op int64, name, unit string, price float64) OutsourceTemplateRule {
	return OutsourceTemplateRule{ID: id, VersionID: 77, Name: name, FeeType: "processing", Basis: BillingBasisActualUnits, UnitPrice: price, ProcessingRulePricing: ProcessingRulePricing{OperationID: op, BillingUnit: unit, DynamicProcessing: true}}
}
func dynamicBoxRules() []OutsourceTemplateRule {
	combo := dynamicRule(1, 20, "制袋装盒", "盒", 12)
	combo.CombinedOperationID = 10
	pure := dynamicRule(2, 20, "仅装盒", "盒", 2)
	bag := dynamicRule(3, 10, "普通", "袋", 1.2)
	grind := dynamicRule(4, 30, "磨粉", "kg", 5)
	grind.Basis = BillingBasisActualOutputKG
	roast := dynamicRule(5, 40, "烘焙", "kg", 15)
	roast.Basis = BillingBasisActualInputKG
	return []OutsourceTemplateRule{combo, pure, bag, grind, roast}
}
func dynamicBoxItem(qty, stock float64) DynamicProcessingItem {
	item := DynamicProcessingItem{LineNo: 1, ProductID: 90, BomSpecID: 91, BomVariantID: 92, Qty: qty, InventoryUnit: "盒", BagsPerBox: 10, StockBags: stock, BagOperationID: 10, BoxOperationID: 20,
		Operations: map[int64]ProcessingOperationMeasure{20: {OutputUnit: "盒", OutputQty: qty}}}
	if qty*10 > stock {
		item.Operations[10] = ProcessingOperationMeasure{ProductID: 80, BomSpecID: 81, OutputQty: qty*10 - stock, OutputUnit: "袋"}
	}
	return item
}
func TestDynamicProcessingBoxStockAndServices(t *testing.T) {
	rules := dynamicBoxRules()
	template := ProcessingQuote{TemplateID: 2, TemplateVersionID: 77}
	check := func(item DynamicProcessingItem, n int, expected float64, locked *ProcessingQuote) ProcessingQuote {
		t.Helper()
		q, e := CalculateDynamicProcessingQuote(template, rules, []DynamicProcessingItem{item}, locked)
		if e != nil || len(q.Lines) != n || q.TotalAmount != expected || len(q.Items) != 1 || q.Items[0].Dynamic == nil {
			t.Fatalf("got %+v err=%v want %.2f", q, e, expected)
		}
		return q
	}
	partial := check(dynamicBoxItem(10, 35), 2, 85, nil)
	if partial.Lines[0].BaseQuantity != 6.5 || partial.Lines[1].BaseQuantity != 3.5 {
		t.Fatal(partial)
	}
	check(dynamicBoxItem(10, 100), 1, 20, nil)
	full := dynamicBoxItem(10, 0)
	full.Operations[30] = ProcessingOperationMeasure{OutputKG: 1}
	full.Operations[40] = ProcessingOperationMeasure{InputKG: 1.25}
	check(full, 3, 143.75, nil)
	full.Operations[30] = ProcessingOperationMeasure{OutputKG: .75}
	full.Operations[40] = ProcessingOperationMeasure{InputKG: .5}
	check(full, 3, 131.25, nil)
	rules[0].Tiers = []ProcessingTier{{0, 12}, {100, 10.5}}
	all := check(dynamicBoxItem(100, 0), 1, 1050, nil)
	check(dynamicBoxItem(15, 0), 1, 157.5, &all)
	check(dynamicBoxItem(15, 150), 1, 30, &all)
	// The quote was entirely covered by existing stock. A later batch now needs production.
	all = check(dynamicBoxItem(100, 1000), 1, 200, nil)
	check(dynamicBoxItem(15, 0), 1, 157.5, &all)
	rules = rules[1:]
	check(dynamicBoxItem(10, 35), 2, 98, nil)
}
func TestDynamicProcessingTemplateScopeAndTierLock(t *testing.T) {
	rules := dynamicBoxRules()
	rules[2].Tiers = []ProcessingTier{{0, 1.2}, {1000, 1}}
	hand := dynamicRule(6, 10, "手封", "袋", .75)
	hand.ProductID = 80
	hand.BomSpecID = 82
	rules = append(rules, hand)
	template := ProcessingQuote{TemplateID: 2, TemplateVersionID: 77}
	bag := func(line int, spec int64, qty float64) DynamicProcessingItem {
		return DynamicProcessingItem{LineNo: line, ProductID: 80, BomSpecID: spec, Qty: qty, InventoryUnit: "袋", Operations: map[int64]ProcessingOperationMeasure{10: {OutputUnit: "袋", OutputQty: qty}}}
	}
	all, err := CalculateDynamicProcessingQuote(template, rules, []DynamicProcessingItem{bag(1, 81, 1000), bag(2, 82, 500)}, nil)
	if err != nil || len(all.Lines) != 2 || all.TotalAmount != 1375 {
		t.Fatal(all, err)
	}
	batch, err := CalculateDynamicProcessingQuote(template, rules, []DynamicProcessingItem{bag(1, 81, 100)}, &all)
	if err != nil || batch.TotalAmount != 100 || batch.Lines[0].TierMinQuantity != 1000 {
		t.Fatal(batch, err)
	}
	if _, err = CalculateDynamicProcessingQuote(template, rules, []DynamicProcessingItem{bag(1, 82, 100)}, &all); err == nil {
		t.Error("accepted wrong product spec under old quote")
	}
	if _, err = CalculateDynamicProcessingQuote(ProcessingQuote{TemplateVersionID: 88}, rules, []DynamicProcessingItem{bag(1, 81, 100)}, &all); err == nil {
		t.Error("accepted different template version")
	}
}
func TestDynamicProcessingSpecGroupPricesEachSpecSeparately(t *testing.T) {
	general := dynamicRule(1, 10, "通用", "袋", 3)
	first := dynamicRule(2, 10, "包装", "袋", 2)
	first.SpecGroup, first.ProductID, first.BomSpecID = 2, 80, 81
	first.Tiers = []ProcessingTier{{0, 2}, {100, 1}}
	second := first
	second.ID, second.BomSpecID = 3, 82
	rules := []OutsourceTemplateRule{general, first, second}
	item := func(line int, spec int64, quantity float64) DynamicProcessingItem {
		return DynamicProcessingItem{LineNo: line, ProductID: 80, BomSpecID: spec, Qty: quantity, InventoryUnit: "袋",
			Operations: map[int64]ProcessingOperationMeasure{10: {OutputUnit: "袋", OutputQty: quantity}}}
	}
	tpl := ProcessingQuote{TemplateVersionID: 77}
	quote, err := CalculateDynamicProcessingQuote(tpl, rules, []DynamicProcessingItem{item(1, 81, 60), item(2, 82, 100), item(3, 83, 10)}, nil)
	if err != nil || len(quote.Lines) != 3 || quote.TotalAmount != 250 ||
		quote.Lines[0].RuleID != first.ID || quote.Lines[0].UnitPrice != 2 ||
		quote.Lines[1].RuleID != second.ID || quote.Lines[1].UnitPrice != 1 ||
		quote.Lines[2].RuleID != general.ID || quote.Lines[2].UnitPrice != 3 {
		t.Fatalf("independent tiers and general fallback: %+v, %v", quote, err)
	}
	batch, err := CalculateDynamicProcessingQuote(tpl, rules, []DynamicProcessingItem{item(2, 82, 20)}, &quote)
	if err != nil || len(batch.Lines) != 1 || batch.Lines[0].RuleID != second.ID || batch.TotalAmount != 20 {
		t.Fatalf("second spec lost its locked tier: %+v, %v", batch, err)
	}
}

func TestDynamicProcessingNeverGuessesMissingPrice(t *testing.T) {
	rules := dynamicBoxRules()
	template := ProcessingQuote{TemplateVersionID: 77}
	for _, tc := range []struct {
		rules   []OutsourceTemplateRule
		message string
	}{
		{rules[:1], "装盒"},
		{append(rules[1:], dynamicRule(9, 10, "手封", "袋", .75)), "重复"},
		{rules[2:], "装盒"},
	} {
		if _, err := CalculateDynamicProcessingQuote(template, tc.rules, []DynamicProcessingItem{dynamicBoxItem(10, 35)}, nil); err == nil || !strings.Contains(err.Error(), tc.message) {
			t.Errorf("expected %s got %v", tc.message, err)
		}
	}
}
func TestDynamicProcessingSeparateLabourAndFactoryMaterial(t *testing.T) {
	item := dynamicBoxItem(10, 35)
	item.FactoryMaterialNet = map[int64]ProcessingMaterialMeasure{900: {Units: 65}}
	bagLabour := dynamicRule(6, 10, "制袋人工", "袋", .1)
	bagLabour.FeeType = "labor"
	packLabour := dynamicRule(7, 20, "装盒人工", "盒", .2)
	packLabour.FeeType = "labor"
	supplies := dynamicRule(8, 0, "滤纸", "个", .08)
	supplies.FeeType = "material"
	supplies.Basis = BillingBasisFactoryMaterialConsumed
	supplies.MaterialID = 900
	rules := append(dynamicBoxRules(), bagLabour, packLabour, supplies)
	q, err := CalculateDynamicProcessingQuote(ProcessingQuote{TemplateVersionID: 77}, rules, []DynamicProcessingItem{item}, nil)
	if err != nil || len(q.Lines) != 5 || q.TotalAmount != 98.7 {
		t.Fatal(q, err)
	}
}

func TestDynamicProcessingNoFreeBagsWithWrongScope(t *testing.T) {
	rules := dynamicBoxRules()[2:]
	rules[0].ProductID, rules[0].BomSpecID = 80, 82
	item := DynamicProcessingItem{LineNo: 1, ProductID: 80, BomSpecID: 81, Qty: 100, InventoryUnit: "袋", Operations: map[int64]ProcessingOperationMeasure{10: {OutputUnit: "袋", OutputQty: 100}, 30: {OutputKG: 1}}}
	_, err := CalculateDynamicProcessingQuote(ProcessingQuote{TemplateVersionID: 77}, rules, []DynamicProcessingItem{item}, nil)
	if err == nil || !strings.Contains(err.Error(), "规格") {
		t.Fatal("missing price for bags", err)
	}
}
func TestDynamicProcessingRequiresWeightWhenBilledByKG(t *testing.T) {
	item := dynamicBoxItem(10, 0)
	item.Operations[40] = ProcessingOperationMeasure{OutputKG: 1}
	_, err := CalculateDynamicProcessingQuote(ProcessingQuote{TemplateVersionID: 77}, dynamicBoxRules(), []DynamicProcessingItem{item}, nil)
	if err == nil || !strings.Contains(err.Error(), "投入") {
		t.Fatal("missing roast input", err)
	}
}
func TestDynamicProcessingPurchaseSingleSpecAndLabour(t *testing.T) {
	base := dynamicRule(3, 10, "普通", "袋", 1.2)
	hand := dynamicRule(6, 10, "手封", "袋", .75)
	hand.ProductID, hand.BomSpecID = 80, 82
	labour := dynamicRule(7, 10, "人工", "袋", .1)
	labour.FeeType = "labor"
	route := PurchaseProcessingRoute{ProductID: 80, SpecID: 82, DripOperationID: 10}
	lines, total, e := route.ProcessingCharges(100, []OutsourceTemplateRule{base, hand, labour}, nil)
	if e != nil || len(lines) != 2 || total != 85 {
		t.Fatal(lines, total, e)
	}
}

func TestDynamicProcessingSingleProductLockedTier(t *testing.T) {
	base := dynamicRule(3, 10, "普通", "袋", 1.2)
	base.Tiers = []ProcessingTier{{0, 1.2}, {1000, 1}}
	rules := []OutsourceTemplateRule{base}
	route := PurchaseProcessingRoute{ProductID: 80, SpecID: 82, DripOperationID: 10}
	lines, _, e := route.ProcessingCharges(1000, rules, nil)
	if e != nil || len(lines) != 1 {
		t.Fatal(lines, e)
	}
	actual, _, e := route.ProcessingCharges(900, rules, nil)
	total := ApplyProcessingLocks(actual, lines)
	if e != nil || total != 900 {
		t.Fatal(total, e)
	}
}

func TestDynamicRoastedBagsExcludeGenericBoxCharge(t *testing.T) {
	rules := dynamicBoxRules()
	rules[1].FeeType = "packaging"
	otherBox := dynamicRule(6, 20, "其他规格装盒", "盒", 3)
	otherBox.ProductID, otherBox.BomSpecID = 70, 72
	rules = append(rules, otherBox)
	item := DynamicProcessingItem{LineNo: 1, ProductID: 70, BomSpecID: 71, Qty: 20, InventoryUnit: "袋", GramsPerUnit: 230,
		Operations: map[int64]ProcessingOperationMeasure{
			20: {ProductID: 70, BomSpecID: 71, OutputUnit: "袋", OutputQty: 20},
			40: {OutputUnit: "kg", InputKG: 5.75, OutputKG: 4.6},
		}}
	template := ProcessingQuote{TemplateID: 2, TemplateVersionID: 77}
	quote, err := CalculateDynamicProcessingQuote(template, rules, []DynamicProcessingItem{item}, nil)
	if err != nil || len(quote.Lines) != 1 || quote.Lines[0].OperationID != 40 || quote.TotalAmount != 86.25 {
		t.Fatalf("20 bags should only incur roasting: %+v, %v", quote.Lines, err)
	}
	item.Operations[40] = ProcessingOperationMeasure{OutputUnit: "kg", InputKG: 6}
	settled, err := SettleDynamicProcessingItem(quote, rules, item, ProcessingBillingMetrics{})
	if err != nil || len(settled.Lines) != 1 || settled.TotalAmount != 90 {
		t.Fatalf("actual roasting: %+v, %v", settled.Lines, err)
	}
	// A missing service must still block, as must incompatible pricing explicitly bound to this spec.
	if _, err = CalculateDynamicProcessingQuote(template, rules[1:2], []DynamicProcessingItem{item}, nil); err == nil || !strings.Contains(err.Error(), "加工费") {
		t.Fatalf("expected missing service, got %v", err)
	}
	rules[1].ProductID, rules[1].BomSpecID = item.ProductID, item.BomSpecID
	if _, err = CalculateDynamicProcessingQuote(template, rules, []DynamicProcessingItem{item}, nil); err == nil || !strings.Contains(err.Error(), "袋到盒") {
		t.Fatalf("expected explicit unit mismatch, got %v", err)
	}
	rules[1].ProductID, rules[1].BomSpecID = 0, 0
	item.BagsPerBox = 10
	converted, err := CalculateDynamicProcessingQuote(template, rules, []DynamicProcessingItem{item}, nil)
	if err != nil || len(converted.Lines) != 2 || converted.TotalAmount != 94 {
		t.Fatalf("explicit conversion lost: %+v, %v", converted.Lines, err)
	}
}
