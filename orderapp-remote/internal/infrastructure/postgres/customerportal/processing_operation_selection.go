package customerportal

import (
	"fmt"
	salesapp "orderapp/internal/application/sales"
	"sort"
)

// Return selections in route order even if the client selected steps in another order.
func selectProcessingOperations(options []salesapp.OrderOperationOption, ids []int64, required bool) ([]salesapp.OrderOperationOption, error) {
	if len(ids) == 0 {
		if required {
			return nil, fmt.Errorf("请选择代加工工序")
		}
		return nil, nil
	}
	wanted := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if id <= 0 || wanted[id] {
			return nil, fmt.Errorf("工序选择无效或重复")
		}
		wanted[id] = true
	}
	selected := make([]salesapp.OrderOperationOption, 0, len(ids))
	for _, option := range options {
		if wanted[option.StepID] {
			selected = append(selected, option)
			delete(wanted, option.StepID)
		}
	}
	if len(wanted) > 0 {
		return nil, fmt.Errorf("所选工序与当前商品和规格不匹配")
	}
	sortProcessingOperations(selected)
	return selected, nil
}

// A forecast of a different material requires the published route which actually
// makes that intermediate. Already-received powder can be packed immediately.
func selectProcessingOperationsWithIntermediates(options []salesapp.OrderOperationOption, ids []int64, required bool, intermediate map[int64]bool) ([]salesapp.OrderOperationOption, error) {
	selected, err := selectProcessingOperations(options, ids, required)
	if err != nil || len(intermediate) == 0 {
		return selected, err
	}
	want := make(map[int64]bool, len(selected))
	for _, op := range selected {
		want[op.StepID] = true
	}
	found := make(map[int64]bool)
	for _, op := range options {
		if op.OutputType == "material" && intermediate[op.OutputID] {
			want[op.StepID] = true
			found[op.OutputID] = true
		}
	}
	if len(found) != len(intermediate) {
		return nil, fmt.Errorf("预计半成品缺少已配置的生产工序")
	}
	selected = nil
	for _, op := range options {
		if want[op.StepID] {
			selected = append(selected, op)
			delete(want, op.StepID)
		}
	}
	sortProcessingOperations(selected)
	return selected, nil
}

// New snapshots preserve the complete published dependency order. For older
// snapshots retain route order within each output, with intermediate materials first.
func sortProcessingOperations(steps []salesapp.OrderOperationOption) {
	hasOrder := true
	for _, step := range steps {
		if step.ProductionOrder == 0 {
			hasOrder = false
			break
		}
	}
	sort.SliceStable(steps, func(i, j int) bool {
		if hasOrder {
			return steps[i].ProductionOrder < steps[j].ProductionOrder
		}
		return steps[i].OutputType == "material" && steps[j].OutputType != "material"
	})
}
