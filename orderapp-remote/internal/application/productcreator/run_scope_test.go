package productcreator

import "testing"

func TestRunScopeDefaultsAndSharedClassification(t *testing.T) {
	workflow := Workflow{Version: 6, Nodes: []Node{
		{ID: "raw", Kind: ModuleMaterial, Config: map[string]any{"data_role": "input"}},
		{ID: "roast", Kind: ModuleBOM, Config: map[string]any{"output_type": "material"}},
		{ID: "loose", Kind: ModuleMaterial, Config: map[string]any{"data_role": "output"}},
		{ID: "pack", Kind: ModuleBOM, Config: map[string]any{"output_type": "product"}},
		{ID: "bag", Kind: ModuleProduct, Config: map[string]any{"data_role": "output"}},
	}, Edges: []Edge{
		{Source: "roast", SourceHandle: "assembly", Target: "loose", TargetHandle: "from_bom", Kind: EdgeData},
		{Source: "pack", SourceHandle: "assembly", Target: "bag", TargetHandle: "from_bom", Kind: EdgeData},
	}}
	inputs := map[string]map[string]any{
		"__run_settings": {"default_customer_id": 41},
		"raw": {"rows": []map[string]any{
			{"row_id": "bean", "action": "create", "owner_type": "factory"},
			{"row_id": "factory", "action": "create", "owner_type": "factory", "owner_override": true},
			{"row_id": "reused", "action": "reuse", "owner_type": "factory"},
		}},
		"roast": {"classification_group_id": 15, "classification_item_id": 16, "classification_customer_node_id": 17},
		"bag":   {"classification_group_id": 25, "classification_item_id": 26, "classification_customer_node_id": 27},
	}
	out := ResolveWorkflowInputDefaults(workflow, inputs)
	raw := rowValues(out["raw"]["rows"])
	if number := positiveNumber(raw[0]["owner_customer_id"]); number != 41 {
		t.Fatalf("new raw customer ID = %v", number)
	}
	for _, row := range raw[1:] {
		if stringValue(row["owner_type"]) != "factory" || positiveNumber(row["owner_customer_id"]) != 0 {
			t.Fatalf("factory/reference owner was overwritten: %#v", row)
		}
	}
	for _, id := range []string{"loose", "roast", "pack"} {
		if number := positiveNumber(out[id]["owner_customer_id"]); number != 41 {
			t.Fatalf("%s customer ID = %v", id, number)
		}
	}
	if positiveNumber(out["bag"]["customer_id"]) != 41 {
		t.Fatalf("product owner = %#v", out["bag"])
	}
	if positiveNumber(out["loose"]["classification_customer_node_id"]) != 17 || positiveNumber(out["pack"]["classification_customer_node_id"]) != 27 {
		t.Fatalf("category selections did not follow the actual BOM output links: %#v", out)
	}
}

func TestLegacyStageClassificationConflictRequiresSelection(t *testing.T) {
	workflow := Workflow{Version: 6, Nodes: []Node{
		{ID: "bom", Kind: ModuleBOM},
		{ID: "output", Kind: ModuleMaterial, Config: map[string]any{"data_role": "output"}},
	}, Edges: []Edge{{Source: "bom", SourceHandle: "assembly", Target: "output", TargetHandle: "from_bom", Kind: EdgeData}}}
	inputs := map[string]map[string]any{
		"bom":    {"classification_group_id": 10, "classification_item_id": 11},
		"output": {"classification_group_id": 10, "classification_item_id": 12},
	}
	for _, issue := range ValidateRunInputs(workflow, ResolveWorkflowInputDefaults(workflow, inputs)) {
		if issue.NodeID == "bom" && issue.Code == "stage_classification_conflict" {
			return
		}
	}
	t.Fatal("expected an actionable stage classification conflict")
}
