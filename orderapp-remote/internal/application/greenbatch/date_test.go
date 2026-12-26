package greenbatch

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestDateFields(t *testing.T) {
	cfg := Initial()
	if fruit, _ := cfg.Active("fruit_date"); fruit.Kind != "date" {
		t.Errorf("new ledger fruit date kind %q", fruit.Kind)
	}
	const id = "fermentation_start"
	if err := cfg.Apply(Change{Action: "add", Kind: "date", Name: "开始发酵时间", Code: "FD", Version: cfg.Version}, id); err != nil {
		t.Fatal(err)
	}
	field, _ := cfg.Active(id)
	if slices.Contains(cfg.TagFields, id) {
		t.Fatal("date dimension was made a tag")
	}
	// Older ledgers store the built-in date dimension with kind=text.
	for i := range cfg.Fields {
		if cfg.Fields[i].ID == "fruit_date" {
			cfg.Fields[i].Kind = "text"
		}
	}
	legacy, _ := cfg.Active("fruit_date")
	for _, f := range []Field{field, legacy} {
		for _, raw := range []string{`"2024-02-29"`, `"2026-12-26"`} {
			if _, err := f.Validate(json.RawMessage(raw)); err != nil {
				t.Error(f.ID, raw, err)
			}
		}
		for _, raw := range []string{`"2026-02-29"`, `"2026-2-01"`, `"2026-12-26T00:00:00Z"`, `"2026-12-26 "`, `[]`, `null`, `42`, `""`} {
			if _, err := f.Validate(json.RawMessage(raw)); err == nil {
				t.Error("accepted invalid date", f.ID, raw)
			}
		}
	}
	if err := cfg.Apply(Change{Action: "quick_filters", Version: cfg.Version, QuickFiltersVersion: cfg.QuickFiltersVersion, Fields: []string{id, "fruit_date"}}, ""); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Apply(Change{Action: "rule", Version: cfg.Version, Rule: []RulePart{{Kind: "date", Field: id, Format: "MD"}, {Kind: "date", Field: "fruit_date", Format: "YMD"}}}, ""); err != nil || cfg.Rule[0].Code != "FD" || cfg.Rule[1].Code != "D" {
		t.Fatal("expected date codes from selected dimensions", cfg.Rule, err)
	}
}
