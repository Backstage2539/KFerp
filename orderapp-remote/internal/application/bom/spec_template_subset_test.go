package bom

import "testing"

func TestMergeSelectedTemplateSpecsKeepsSelectedRange(t *testing.T) {
	variant := func(key string, def bool) TemplateRolloutSpec {
		return TemplateRolloutSpec{Key: key, Variant: ProductionBomDraftVariant{Name: key, InventoryUnit: "袋", IsDefault: def}}
	}
	old := []TemplateRolloutSpec{variant("250", true), variant("500", false)}
	next := []TemplateRolloutSpec{variant("250", false), variant("500", false), variant("1000", true)}
	current := []TemplateRolloutSpec{variant("500", true)}
	result := MergeSelectedTemplateRollout(old, next, current)
	if len(result.Conflicts) != 0 || len(result.Specs) != 1 || result.Specs[0].Key != "500" || !result.Specs[0].Variant.IsDefault {
		t.Fatalf("selected scope or default changed: %+v", result)
	}
	result = MergeSelectedTemplateRollout(old, next[:1], current)
	if len(result.Conflicts) == 0 {
		t.Fatal("deletion of selected specification must require confirmation")
	}
}
