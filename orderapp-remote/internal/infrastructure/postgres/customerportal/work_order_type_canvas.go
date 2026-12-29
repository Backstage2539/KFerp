package customerportal

import (
	"encoding/json"
	"fmt"

	creator "orderapp/internal/application/productcreator"
)

// Read back fields supported by the order form. Reject other business edits
// before regenerating the draft so customer-specific inputs cannot disappear.
func checkTypeCanvasEdits(original, edited creator.Workflow, bulk bool) error {
	invalid := fmt.Errorf("商品创建器的画布已更改。工单类型支持修改工艺、规格与包材模板、研磨损耗、名称及布局。新增用料请维护到规格与包材模板，其他节点、连线、条件和字段请在画布恢复后再发布")
	if original.Version != edited.Version || len(original.Nodes) != len(edited.Nodes) || len(original.Edges) != len(edited.Edges) {
		return invalid
	}
	nodes := map[string]creator.Node{}
	for _, n := range original.Nodes {
		nodes[n.ID] = n
	}
	for _, n := range edited.Nodes {
		old, ok := nodes[n.ID]
		if !ok || old.Kind != n.Kind || n.Condition != nil {
			return invalid
		}
		oldCfg := map[string]any{}
		for k, v := range old.Config {
			oldCfg[k] = v
		}
		nextCfg := map[string]any{}
		for k, v := range n.Config {
			nextCfg[k] = v
		}
		var editable string
		switch n.ID {
		case "route", "grind-route":
			editable = "route_id"
		case "bom":
			if !bulk {
				editable = "spec_template_version_id"
			}
		case "grinding":
			editable = "material_loss_rate"
		}
		delete(oldCfg, editable)
		delete(nextCfg, editable)
		before, _ := json.Marshal(oldCfg)
		after, _ := json.Marshal(nextCfg)
		if string(before) != string(after) {
			return invalid
		}
		delete(nodes, n.ID)
	}
	edges := map[[5]string]int{}
	for _, edge := range original.Edges {
		edges[[5]string{edge.Source, edge.SourceHandle, edge.Target, edge.TargetHandle, string(edge.Kind)}]++
	}
	for _, edge := range edited.Edges {
		key := [5]string{edge.Source, edge.SourceHandle, edge.Target, edge.TargetHandle, string(edge.Kind)}
		if edges[key] <= 0 {
			return invalid
		}
		edges[key]--
	}
	if len(edited.Variables) > 0 {
		return invalid
	}
	return nil
}
