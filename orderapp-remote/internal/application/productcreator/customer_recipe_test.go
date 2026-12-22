package productcreator

import "testing"

func TestCustomerRecipeUsesSourceWithoutExecutingFactoryUpstream(t *testing.T) {
	material := Node{ID: "powder", Kind: ModuleMaterial, Config: map[string]any{"data_role": "output"}}
	workflow := Workflow{Version: 8, Nodes: []Node{{ID: "grind", Kind: ModuleBOM}, material}, Edges: []Edge{{Source: "grind", Target: "powder"}}}
	inputs := map[string]map[string]any{"powder": {"action": "customer_recipe", "material_id": 71, "owner_customer_id": 52}}
	if got := BuildExecutionPlan(workflow, inputs)["grind"].Status; got != "skipped" {
		t.Fatalf("factory upstream status %s, want skipped", got)
	}
	material.Kind = ModuleProduct
	if IsReusedOutput(workflow, material, inputs) {
		t.Fatal("material recipe action accepted on product")
	}
}
