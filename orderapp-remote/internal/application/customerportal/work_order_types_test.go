package customerportal

import (
	creator "orderapp/internal/application/productcreator"
	"testing"
)

func TestWorkOrderTypeCreatorGraph(t *testing.T) {
	for _, cfg := range []ProcessingWorkOrderType{
		{Name: "咖啡代烘焙", InputKind: "green", OutputKind: "bulk_roasted", OutputUnit: "kg", OutputGrams: 1000, RouteID: 10, OperationStepID: 11, YieldRate: .85, SpecTemplateVersionID: 4, SpecTemplateVariantID: 5},
		{Name: "做挂耳", InputKind: "roasted_or_powder", OutputKind: "drip", OutputUnit: "袋", OutputGrams: 10, RouteID: 20, OperationStepID: 21, YieldRate: 1, SpecTemplateVersionID: 2, SpecTemplateVariantID: 3, GrindRouteID: 30, GrindStepID: 31, GrindYieldRate: .98},
	} {
		if err := cfg.ValidatePublication(); err != nil {
			t.Fatal(err)
		}
		w := cfg.CreatorWorkflow()
		if issues := creator.ValidateWorkflow(w); len(issues) > 0 {
			t.Fatalf("invalid generated %s template: %+v", cfg.Name, issues)
		}
		found := false
		for _, n := range w.Nodes {
			if n.ID == "output" {
				found = n.Kind == creator.ModuleProduct
			}
		}
		if !found {
			t.Fatal("missing precise output node")
		}
		cfg.OperationStepID = 0
		if cfg.ValidatePublication() == nil {
			t.Fatal("missing primary step published")
		}
	}
}
