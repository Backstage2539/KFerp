package manufacturing

import (
	"fmt"
	"slices"
)

// ProcessingSpec describes one produced unit, not a product, price tier or batch size.
// WeightG is the weight of a single bag even for a carton.
type ProcessingSpec struct {
	Kind       string `json:"kind,omitempty"`
	WeightG    int64  `json:"weight_g,omitempty"`
	Unit       string `json:"unit"`
	BagsPerBox int64  `json:"bags_per_box,omitempty"`
	BomSpecID  int64  `json:"bom_spec_id,omitempty"`
}
type MinimumRule struct {
	OperationID int64 `json:"operation_id"`
	ProcessingSpec
	MinimumQty int64 `json:"minimum_qty"`
}
type ProcessingMinimum struct {
	WorkstationID int64  `json:"workstation_id"`
	OperationID   int64  `json:"operation_id"`
	MinimumQty    int64  `json:"minimum_qty"`
	Unit          string `json:"unit,omitempty"`
}

func (s ProcessingSpec) Valid() bool {
	if s.BomSpecID < 0 || s.WeightG <= 0 {
		return false
	}
	switch s.Kind {
	case "bean", "filter":
		return (s.Unit == "袋" || s.Unit == "包" || s.Unit == "条") && s.BagsPerBox == 0
	case "carton":
		return s.Unit == "盒" && s.BagsPerBox > 0
	}
	return false
}
func ValidateMinimumRules(rules []MinimumRule, operations []int64) error {
	type key struct {
		id   int64
		spec ProcessingSpec
	}
	seen := map[key]bool{}
	for _, r := range rules {
		if r.OperationID <= 0 || !slices.Contains(operations, r.OperationID) {
			return fmt.Errorf("最低生产量必须关联本工位适用工序")
		}
		if r.MinimumQty <= 0 || r.MinimumQty > 999999999 {
			return fmt.Errorf("最低生产量须为正整数，最多九位")
		}
		if !r.ProcessingSpec.Valid() {
			if r.ProcessingSpec != (ProcessingSpec{Unit: r.Unit}) || !slices.Contains([]string{"袋", "包", "条", "盒"}, r.Unit) {
				return fmt.Errorf("最低生产量的加工规格或计量单位无效")
			}
		}
		k := key{r.OperationID, r.ProcessingSpec}
		if seen[k] {
			return fmt.Errorf("同一工序和规格不能重复设置最低生产量")
		}
		seen[k] = true
	}
	return nil
}
func ResolveMinimum(rules []MinimumRule, operationID int64, s ProcessingSpec) int64 {
	if !s.Valid() {
		return 0
	}
	generic := s
	generic.BomSpecID = 0
	var base, over int64
	for _, r := range rules {
		if r.OperationID != operationID || r.Unit != s.Unit {
			continue
		}
		switch {
		case r.ProcessingSpec == s:
			return r.MinimumQty
		case r.ProcessingSpec == generic:
			over = r.MinimumQty
		case r.Kind == "":
			base = r.MinimumQty
		}
	}
	if over > 0 {
		return over
	}
	return base
}
