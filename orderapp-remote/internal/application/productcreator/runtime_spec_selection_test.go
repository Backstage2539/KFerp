package productcreator

import "testing"

func TestProductBOMRuntimeSpecSelection(t *testing.T) {
	workflow := Workflow{Version: 8, Nodes: []Node{
		{ID: "bom", Kind: ModuleBOM, Config: map[string]any{"output_type": "product"}},
	}}
	if hasValidationCode(ValidateWorkflow(workflow), "spec_template_required") {
		t.Fatal("template design must allow choosing a specification at run time")
	}
	if !hasValidationCode(validateBOMRunInputs(workflow, nil), "spec_template_required") {
		t.Fatal("the active product BOM must require a runtime specification")
	}
	inputs := map[string]map[string]any{"bom": {"spec_template_version_id": 42}}
	if hasValidationCode(validateBOMRunInputs(workflow, inputs), "spec_template_required") {
		t.Fatal("runtime specification was not accepted")
	}
	workflow.Nodes[0].Config["spec_template_version_id"] = 53
	if got := ResolveProductBOMSpecTemplateVersion(workflow.Nodes[0], inputs["bom"]); got != 53 {
		t.Fatalf("fixed template must take precedence, got %d", got)
	}
}
