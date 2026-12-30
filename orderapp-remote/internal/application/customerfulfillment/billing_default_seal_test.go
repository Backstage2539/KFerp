package customerfulfillment

import "testing"

func TestBillingSealDefaultOnlyWithoutSavedSettings(t *testing.T) {
	initial := ApplyBillingSealDefault(BillingPDFSettings{SealAssetID: 3}, false)
	if len(initial.Placements) != 1 || initial.Placements[0].PageNumber != 1 || initial.Placements[0].X != 452 || initial.Placements[0].Y != 18 || initial.Placements[0].Width != 108 {
		t.Fatalf("missing default placement: %+v", initial)
	}
	saved := ApplyBillingSealDefault(BillingPDFSettings{SealAssetID: 3, Placements: []BillingPDFPlacement{}}, true)
	if len(saved.Placements) != 0 {
		t.Fatalf("saved empty selection changed: %+v", saved)
	}
}

func TestBillingPortraitPreservesSelectedPagesAndSavedPosition(t *testing.T) {
	legacy := BillingPDFSettings{SealAssetID: 7, Placements: []BillingPDFPlacement{{PageNumber: 3, X: 679, Y: 105, Width: 120, Height: 120}}}
	adapted := ApplyBillingSealDefault(legacy, true)
	if adapted.LayoutNotice == "" || adapted.Placements[0].X != 452 || adapted.Placements[0].PageNumber != 3 || legacy.Placements[0].X != 679 {
		t.Fatalf("legacy: %+v", adapted)
	}
	if one := adapted.ForBillPages(1); len(one.Placements) != 1 || one.Placements[0].PageNumber != 1 || adapted.Placements[0].PageNumber != 3 {
		t.Fatalf("one page: %+v", one)
	}
	saved := BillingPDFSettings{SealAssetID: 7, Placements: []BillingPDFPlacement{{PageNumber: 1, X: 16, Y: 700, Width: 95, Height: 95, LayoutVersion: 2}, {PageNumber: 3, LayoutVersion: 2}}}
	if got := ApplyBillingSealDefault(saved, true).ForBillPages(2); len(got.Placements) != 1 || got.Placements[0] != saved.Placements[0] || got.LayoutNotice == "" {
		t.Fatalf("custom: %+v", got)
	}
}
