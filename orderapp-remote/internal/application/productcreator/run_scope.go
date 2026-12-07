package productcreator

type productionStage struct {
	BOM    Node
	Output Node
}

func productionStages(workflow Workflow, inputs map[string]map[string]any) []productionStage {
	if workflowVersion(workflow) < 2 {
		return nil
	}
	nodes := make(map[string]Node, len(workflow.Nodes))
	for _, node := range workflow.Nodes {
		nodes[node.ID] = node
	}
	plan := BuildExecutionPlan(workflow, inputs)
	var stages []productionStage
	for _, edge := range workflow.Edges {
		bom, output := nodes[edge.Source], nodes[edge.Target]
		if edge.Kind == EdgeData && edge.SourceHandle == "assembly" && edge.TargetHandle == "from_bom" &&
			bom.Kind == ModuleBOM && (output.Kind == ModuleMaterial || output.Kind == ModuleProduct) &&
			plan.Active(bom.ID) && plan.Active(output.ID) && stringValue(inputs[bom.ID]["action"]) != "reuse" &&
			stringValue(inputs[output.ID]["action"]) != "reuse" && !IsReusedOutput(workflow, output, inputs) {
			stages = append(stages, productionStage{BOM: bom, Output: output})
		}
	}
	return stages
}

type stageClassification struct{ groupID, itemID, customerNodeID float64 }

func draftClassification(values map[string]any) stageClassification {
	return stageClassification{
		groupID: positiveNumber(values["classification_group_id"]), itemID: positiveNumber(values["classification_item_id"]),
		customerNodeID: positiveNumber(values["classification_customer_node_id"]),
	}
}

func (selection stageClassification) set(values map[string]any) {
	values["classification_group_id"], values["classification_item_id"] = selection.groupID, selection.itemID
	if selection.customerNodeID > 0 {
		values["classification_customer_node_id"] = selection.customerNodeID
	}
}

func (selection stageClassification) conflicts(other stageClassification) bool {
	if selection.groupID == 0 || other.groupID == 0 {
		return false
	}
	return selection.groupID != other.groupID || selection.itemID != other.itemID ||
		(selection.customerNodeID > 0 && other.customerNodeID > 0 && selection.customerNodeID != other.customerNodeID)
}

func applyRunScopeDefaults(workflow Workflow, inputs map[string]map[string]any) {
	settings, explicit := inputs["__run_settings"]
	if !explicit {
		return // Preserve the idempotency hash of already committed earlier runs.
	}
	defaultClient := positiveNumber(settings["default_customer_id"])
	for _, node := range workflow.Nodes {
		values := inputs[node.ID]
		if values == nil || stringValue(values["action"]) == "reuse" {
			continue
		}
		switch node.Kind {
		case ModuleMaterial:
			if stringValue(node.Config["data_role"]) == "output" {
				applyRunOwner(values, "owner_type", "owner_customer_id", defaultClient)
			} else {
				for _, row := range rowValues(values["rows"]) {
					if stringValue(row["action"]) != "reuse" {
						applyRunOwner(row, "owner_type", "owner_customer_id", defaultClient)
					}
				}
			}
		case ModuleProduct:
			if workflowVersion(workflow) < 2 || stringValue(node.Config["data_role"]) == "output" {
				applyRunOwner(values, "owner", "customer_id", defaultClient)
			}
		}
	}
	for _, stage := range productionStages(workflow, inputs) {
		bom, output := inputs[stage.BOM.ID], inputs[stage.Output.ID]
		if bom == nil || output == nil {
			continue
		}
		ownerKey := "owner_customer_id"
		if stage.Output.Kind == ModuleProduct {
			ownerKey = "customer_id"
		}
		bom["owner_customer_id"] = positiveNumber(output[ownerKey])
		if workflowVersion(workflow) < 6 {
			continue
		}
		left, right := draftClassification(bom), draftClassification(output)
		if left.conflicts(right) || (left.groupID == 0 && right.groupID == 0) {
			continue
		}
		if left.groupID == 0 || (left.customerNodeID == 0 && right.customerNodeID > 0) {
			left = right
		}
		left.set(bom)
		left.set(output)
	}
}

func applyRunOwner(values map[string]any, ownerKey, customerKey string, defaultClient float64) {
	if (boolValue(values["owner_override"]) && stringValue(values[ownerKey]) == "factory") || defaultClient == 0 {
		values[ownerKey], values[customerKey] = "factory", 0
		return
	}
	values[ownerKey], values[customerKey] = "customer", defaultClient
}

func validateStageClassifications(workflow Workflow, inputs map[string]map[string]any) []ValidationIssue {
	if workflowVersion(workflow) < 6 {
		return nil
	}
	var issues []ValidationIssue
	for _, stage := range productionStages(workflow, inputs) {
		left, right := draftClassification(inputs[stage.BOM.ID]), draftClassification(inputs[stage.Output.ID])
		if left.conflicts(right) {
			issues = append(issues, ValidationIssue{NodeID: stage.BOM.ID, Field: "classification_group_id", Code: "stage_classification_conflict", Message: "BOM 和产出档案已有不同分类，请为这一段重新选择一次"})
		}
	}
	return issues
}
