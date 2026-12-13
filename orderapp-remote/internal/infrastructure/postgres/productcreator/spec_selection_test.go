package productcreator

import (
	bomapp "orderapp/internal/application/bom"
	"testing"
)

func TestCreatorSpecSelection(t *testing.T) {
	variants := []bomapp.ProductionBomSpecTemplateVariant{{SpecKey: "small", IsDefault: true}, {SpecKey: "large"}, {SpecKey: "bulk"}}
	cases := []struct {
		name   string
		values map[string]any
		keys   []string
		def    string
		issue  bool
	}{
		{name: "new selection required", values: map[string]any{"spec_selection_pending": true}, issue: true},
		{name: "legacy all", values: map[string]any{}, keys: []string{"small", "large", "bulk"}, def: "small"},
		{name: "empty rejected", values: map[string]any{"selected_spec_keys": []any{}}, issue: true},
		{name: "unknown rejected", values: map[string]any{"selected_spec_keys": []any{"missing"}}, issue: true},
		{name: "subset defaults", values: map[string]any{"selected_spec_keys": []any{"small", "bulk"}}, keys: []string{"small", "bulk"}, def: "small"},
		{name: "single default", values: map[string]any{"selected_spec_keys": []any{"large"}}, keys: []string{"large"}, def: "large"},
		{name: "explicit default", values: map[string]any{"selected_spec_keys": []any{"small", "large"}, "default_spec_key": "large"}, keys: []string{"small", "large"}, def: "large"},
		{name: "default not selected", values: map[string]any{"selected_spec_keys": []any{"small"}, "default_spec_key": "large"}, issue: true},
		{name: "first fallback", values: map[string]any{"selected_spec_keys": []any{"large", "bulk"}}, keys: []string{"large", "bulk"}, def: "large"},
		{name: "duplicate rejected", values: map[string]any{"selected_spec_keys": []any{"small", "small"}}, issue: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			selected, _, issues := selectCreatorTemplateVariants("bom", variants, tc.values)
			if (len(issues) > 0) != tc.issue {
				t.Fatalf("issues=%+v", issues)
			}
			if tc.issue {
				return
			}
			if len(selected) != len(tc.keys) {
				t.Fatalf("selected=%+v", selected)
			}
			for i, v := range selected {
				if v.SpecKey != tc.keys[i] || v.IsDefault != (v.SpecKey == tc.def) {
					t.Fatalf("selected=%+v", selected)
				}
			}
		})
	}
}
