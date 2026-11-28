package production

import (
	sales "orderapp/internal/application/sales"
	"testing"
)

func TestProcessingSelectedRouteRetainsStepIdentityEvenForRepeatedOperation(t *testing.T) {
	route := processTemplateSnapshot{RouteID: 3, Operations: []processSnapshotOperation{{Seq: 1, StepID: 10, OperationID: 5}, {Seq: 2, StepID: 11, OperationID: 5}}}
	chosen := []sales.OrderOperationOption{{OutputType: "product", OutputID: 8, BomSpecID: 7, RouteID: 3, StepID: 11, OperationID: 5}, {OutputType: "material", OutputID: 9, RouteID: 4, StepID: 16, OperationID: 1}}
	if err := filterCustomerProcessingRoute(&route, chosen, "product", 8, 7); err != nil || len(route.Operations) != 1 || route.Operations[0].Seq != 2 {
		t.Fatal(route, err)
	}
	route.Operations[0].OperationID = 88
	if err := filterCustomerProcessingRoute(&route, chosen, "product", 8, 7); err == nil {
		t.Fatal("changed selected operation accepted")
	}
}
