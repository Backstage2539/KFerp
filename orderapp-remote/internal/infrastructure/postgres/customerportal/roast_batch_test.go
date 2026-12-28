package customerportal

import (
	app "orderapp/internal/application/customerportal"
	"testing"
)

func TestRoastAllocation(t *testing.T) {
	options := []app.RoastOption{
		{TypeID: 1, Kind: "bean", WeightG: 500, ConsumptionG: 500},
		{TypeID: 2, Kind: "bean", WeightG: 227, ConsumptionG: 227},
		{TypeID: 3, Kind: "filter", WeightG: 10, ConsumptionG: 10},
		{TypeID: 4, Kind: "carton", ParentTypeID: 3, BagsPerBox: 10},
		{TypeID: 5, Kind: "carton", ParentTypeID: 3, BagsPerBox: 10, Unavailable: true},
	}
	run := func(g int64, lines ...app.RoastChoice) app.RoastPreview {
		b := app.RoastPreview{OutputG: g, Options: append([]app.RoastOption(nil), options...)}
		allocateRoast(&b, 1, lines)
		return b
	}
	a := app.RoastChoice{TypeID: 1, Qty: 2}
	f := app.RoastChoice{TypeID: 3, Qty: 173, BoxTypeID: 4}
	b := run(3200, a, app.RoastChoice{TypeID: 2, Qty: 2}, f)
	if b.Error != "" || b.RemainingG != 16 || b.Lines[2].BoxQty != 17 || b.Lines[2].LooseQty != 3 {
		t.Fatalf("split: %+v", b)
	}
	b = run(3200, app.RoastChoice{TypeID: 1, Fill: true})
	if b.RemainingG != 200 || b.Lines[0].Qty != 6 {
		t.Fatal(b)
	}
	b = run(2400, app.RoastChoice{TypeID: 1, Qty: 3})
	if b.RemainingG != 900 || b.Options[2].MaximumQty != 90 || b.Options[1].MaximumQty != 3 || b.Error != "" {
		t.Fatal(b)
	}
	for _, q := range []int64{9, 10, 99, 100, 101} {
		f.Qty = q
		if b = run(2000, a, f); (b.Error == "") != (q >= 10 && q <= 100) {
			t.Fatal(b)
		}
	}
	b = run(510, app.RoastChoice{TypeID: 1, Qty: 1}, app.RoastChoice{TypeID: 3, Qty: 1})
	if b.Error != "" || b.RemainingG != 0 || b.Lines[1].LooseQty != 1 {
		t.Fatal("single bag allocation", b)
	}
	for _, line := range []app.RoastChoice{a, {TypeID: 99}, {TypeID: 4, Qty: 1}, {TypeID: 2, Qty: 1, BoxTypeID: 4}, {TypeID: 3, Qty: -1}, {TypeID: 3, Qty: 10, BoxTypeID: 5}} {
		if b = run(3200, a, line); b.Error == "" {
			t.Fatal(b)
		}
	}
}

func TestRoastSameGrindAcrossTwoSpecifications(t *testing.T) {
	w := roastWork{Batch: &app.RoastPreview{OutputG: 3200, Lines: []app.RoastLine{
		{RoastChoice: app.RoastChoice{TypeID: 1, Qty: 100}},
		{RoastChoice: app.RoastChoice{TypeID: 2, Qty: 100}},
	}}, Raw: roastMaterial{ID: 10, Unit: "kg"}, Products: map[int64]roastProduct{
		1: {Grind: roastMaterial{ID: 12, Unit: "kg"}, DirectG: 10},
		2: {Grind: roastMaterial{ID: 12, Unit: "kg"}, DirectG: 12},
	}}
	w.build()
	if len(w.Plan.Nodes) != 4 || w.Plan.Nodes[1].Qty != 2.2 {
		t.Fatalf("shared grind duplicated %+v", w.Plan.Nodes)
	}
}
