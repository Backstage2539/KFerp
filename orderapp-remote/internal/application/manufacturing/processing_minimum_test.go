package manufacturing

import "testing"

func TestProcessingMinimumPriorityAndIdentity(t *testing.T) {
	base := ProcessingSpec{Kind: "filter", Unit: "袋", WeightG: 10}
	override := base
	override.BomSpecID = 912
	rules := []MinimumRule{
		{OperationID: 3, ProcessingSpec: ProcessingSpec{Unit: "袋"}, MinimumQty: 100},
		{OperationID: 3, ProcessingSpec: base, MinimumQty: 120},
		{OperationID: 3, ProcessingSpec: override, MinimumQty: 130},
	}
	for _, x := range []struct {
		spec ProcessingSpec
		want int64
	}{
		{override, 130}, {base, 120}, {ProcessingSpec{Kind: "filter", Unit: "袋", WeightG: 12}, 100}, {ProcessingSpec{Kind: "bean", Unit: "袋", WeightG: 10}, 100},
		{ProcessingSpec{Kind: "carton", Unit: "盒", WeightG: 10, BagsPerBox: 5}, 0},
	} {
		if n := ResolveMinimum(rules, 3, x.spec); n != x.want {
			t.Fatalf("%+v got %d want %d", x.spec, n, x.want)
		}
	}
	if ResolveMinimum(rules, 4, override) != 0 {
		t.Error("cross-operation leak")
	}
	for _, rows := range [][]MinimumRule{append(rules, rules[0]), {{OperationID: 3, ProcessingSpec: base, MinimumQty: 0}}, {{OperationID: 4, ProcessingSpec: base, MinimumQty: 1}}} {
		if err := ValidateMinimumRules(rows, []int64{3}); err == nil {
			t.Fatalf("accepted %+v", rows)
		}
	}
}
