package sales

import (
	"encoding/json"
	"testing"
)

func TestProcessingRepriceValidation(t *testing.T) {
	zero := int64(0)
	valid := RepriceProcessingCommand{CustomerID: 1, WorkOrderID: 2, Mode: "manual", Lines: []ProcessingRepriceLine{{RuleID: 1, AmountCents: &zero}}, PreviewHash: "fresh", Reason: "免收"}
	if err := valid.Validate(true); err != nil {
		t.Fatal(err)
	}
	for _, modify := range []func(*RepriceProcessingCommand){
		func(c *RepriceProcessingCommand) { c.Mode = "latest" },
		func(c *RepriceProcessingCommand) { c.PreviewHash = "" },
		func(c *RepriceProcessingCommand) { c.Reason = " " },
		func(c *RepriceProcessingCommand) { c.Lines = nil },
		func(c *RepriceProcessingCommand) { c.Lines = append(c.Lines, c.Lines[0]) },
		func(c *RepriceProcessingCommand) { c.Lines = []ProcessingRepriceLine{{RuleID: 1}} },
	} {
		bad := valid
		modify(&bad)
		if bad.Validate(true) == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}

func TestProcessingRepriceSingleProductUsesOriginalTierQuantity(t *testing.T) {
	estimate := []ProcessingBillingLine{{RuleID: 1, OperationID: 10, FeeType: "processing", Basis: BillingBasisActualUnits, BillingUnit: "袋", BaseQuantity: 100}}
	rules := []OutsourceTemplateRule{{ID: 2, FeeType: "processing", Basis: BillingBasisActualUnits, ProcessingRulePricing: ProcessingRulePricing{OperationID: 10, BillingUnit: "袋", Tiers: []ProcessingTier{{MinQuantity: 0, UnitPrice: 1.5}, {MinQuantity: 100, UnitPrice: 1.1}}}}}
	line := ProcessingBillingLine{RuleID: 2, OperationID: 10, FeeType: "processing", Basis: BillingBasisActualUnits, BillingUnit: "袋", BaseQuantity: 88, UnitPrice: 1.5, Amount: 132}
	actual := []ProcessingBillingLine{line}
	total := ApplyUpdatedProcessingTiers(actual, estimate, rules)
	if total != 96.8 || actual[0].UnitPrice != 1.1 || actual[0].TierMinQuantity != 100 || estimate[0].RuleID != 1 {
		t.Fatal(total, actual, estimate)
	}
	estimate[0].FeeType = "packaging"
	actual[0] = line
	if total = ApplyUpdatedProcessingTiers(actual, estimate, rules); total != 96.8 {
		t.Error("same per-piece operation lost its tier when the label changed")
	}
	estimate[0].OperationID = 11
	actual[0] = line
	if total = ApplyUpdatedProcessingTiers(actual, estimate, rules); total != 132 {
		t.Fatal("used a different operation's quote")
	}
}

func TestProcessingRepriceCoverageComboAndSeparateFees(t *testing.T) {
	combined := OutsourceTemplate{Rules: []OutsourceTemplateRule{{ID: 1, ProcessingRulePricing: ProcessingRulePricing{CombinedOperationID: 4}}}}
	group := []ProcessingBillingLine{{RuleID: 1, OperationID: 5, FeeType: "processing", Basis: BillingBasisActualUnits, Amount: 10}}
	separate := []ProcessingBillingLine{{RuleID: 2, OperationID: 5, FeeType: "packaging", Basis: BillingBasisActualUnits, Amount: 4}, {RuleID: 3, OperationID: 4, FeeType: "processing", Basis: BillingBasisActualUnits, Amount: 6}}
	if err := ValidateProcessingCoverage(combined, group, OutsourceTemplate{}, separate); err != nil {
		t.Fatal(err)
	}
	if err := ValidateProcessingCoverage(OutsourceTemplate{}, separate, combined, group); err != nil {
		t.Fatal(err)
	}
	if err := ValidateProcessingCoverage(combined, group, OutsourceTemplate{}, separate[:1]); err == nil {
		t.Fatal("accepted missing operation")
	}
}

func TestProcessingRepriceChecksEachBasisOnTheSameOperation(t *testing.T) {
	before := []ProcessingBillingLine{
		{OperationID: 5, FeeType: "processing", Basis: BillingBasisActualUnits, Amount: 10},
		{OperationID: 5, FeeType: "processing", Basis: BillingBasisActualInputKG, Amount: 8},
	}
	if err := ValidateProcessingCoverage(OutsourceTemplate{}, before, OutsourceTemplate{}, before[:1]); err == nil {
		t.Error("per-piece rule cannot replace a second charge on input weight")
	}
}

func TestLegacyFlowRepriceRequiresExactWorkAndRule(t *testing.T) {
	var c RepriceProcessingCommand
	err := json.Unmarshal([]byte(`{"customer_id":19,"work_order_id":188,"work_order_ids":[188,192],"mode":"latest","reason":"协商价","preview_hash":"token","lines":[{"work_order_id":188,"rule_id":20,"amount_cents":0},{"work_order_id":192,"rule_id":20,"amount_cents":300}]}`), &c)
	if err != nil {
		t.Fatal(err)
	}
	if err = c.Validate(true); err != nil {
		t.Fatalf("two different work orders can override the same rule: %v", err)
	}
	for _, raw := range []string{
		`{"work_order_ids":[188,188]}`, `{"work_order_ids":[192,193]}`, `{"work_order_ids":[188]}`, `{"work_order_ids":[188,-1]}`,
		`{"lines":[{"rule_id":20,"amount_cents":1}]}`,
		`{"lines":[{"work_order_id":193,"rule_id":20,"amount_cents":1}]}`,
		`{"lines":[{"work_order_id":188,"rule_id":20,"amount_cents":0},{"work_order_id":188,"rule_id":20,"amount_cents":1}]}`,
	} {
		bad := c
		bad.Lines = nil
		if err = json.Unmarshal([]byte(raw), &bad); err != nil {
			t.Fatal(err)
		}
		if bad.Validate(true) == nil {
			t.Errorf("invalid scope accepted %s", raw)
		}
	}
}
