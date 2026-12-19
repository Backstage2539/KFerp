package production

import (
	app "orderapp/internal/application/production"
	"testing"
)

func TestActualDripMaterialReport(t *testing.T) {
	p := app.OperationCompletionPreview{StartedInputs: []app.StartedInputDetail{{ID: 1, RemainingQty: 190, Unit: "袋", Components: []app.StartedComponentBalance{{ID: 8, Unit: "g", RemainingQty: 2000}, {ID: 9, Unit: "个", RemainingQty: 190}}}}}
	cmd := app.JobCardActionCommand{ComponentActuals: []app.ComponentActual{{ID: 8, Qty: 1920}, {ID: 9, Qty: 190}}, ActualOutputQty: 190}
	if _, err := planComponentReport(p, cmd, true); err == nil {
		t.Fatal("must confirm unused powder")
	}
	cmd.ReturnUnused = true
	got, err := planComponentReport(p, cmd, true)
	if err != nil || got.weightG != 1920 || got.returns[0].Qty != 80 || got.allocations[0].InputQty != 190 {
		t.Fatalf("%+v %v", got, err)
	}
	got, err = planComponentReport(p, cmd, false)
	if err != nil || len(got.returns) != 0 {
		t.Fatalf("partial report %+v %v", got, err)
	}
	cmd.ComponentActuals[0].Qty = 2001
	if _, err := planComponentReport(p, cmd, true); err == nil {
		t.Fatal("overdraw")
	}
	cmd.ComponentActuals = []app.ComponentActual{{ID: 8, Qty: 1900}, {ID: 8, Qty: 1}}
	if _, err := planComponentReport(p, cmd, true); err == nil {
		t.Fatal("duplicate source")
	}
}
