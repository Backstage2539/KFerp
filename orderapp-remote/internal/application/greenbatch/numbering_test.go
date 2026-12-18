package greenbatch

import (
	"slices"
	"testing"
)

func TestShortNumberRuleUsesTaggedTextAndDistinctDimensions(t *testing.T) {
	cfg := Initial()
	if len(cfg.TagFields) != 11 || slices.Contains(cfg.TagFields, "fruit_date") {
		t.Fatal(cfg.TagFields)
	}
	for _, parts := range [][]RulePart{{{"photo", "I"}}, {{"plot", "D"}, {"plot", "P"}}, {{"plot", "-"}}, {{"plot", "D"}, {"process", "D"}}} {
		if cfg.Apply(Change{Version: cfg.Version, Action: "rule", Rule: parts}, "") == nil {
			t.Fatalf("accepted invalid rule %+v", parts)
		}
	}
	if err := cfg.Apply(Change{Version: cfg.Version, Action: "rule", Rule: []RulePart{{"plot", "d"}, {"process", "P"}}}, ""); err != nil {
		t.Fatal(err)
	}
	if cfg.Rule[0].Code != "D" {
		t.Fatal(cfg)
	}
	if err := cfg.Apply(Change{Version: cfg.Version, Action: "tagging", ID: "plot", Enabled: false}, ""); err == nil {
		t.Fatal("disabled required field")
	}
}
