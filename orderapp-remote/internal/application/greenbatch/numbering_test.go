package greenbatch

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestShortNumberRuleUsesTaggedTextAndDistinctDimensions(t *testing.T) {
	cfg := Initial()
	if len(cfg.TagFields) != 11 || slices.Contains(cfg.TagFields, "fruit_date") {
		t.Fatal(cfg.TagFields)
	}
	for _, parts := range [][]RulePart{{{Field: "photo", Code: "I"}}, {{Field: "plot", Code: "D"}, {Field: "plot", Code: "P"}}, {{Field: "plot", Code: "-"}}, {{Field: "plot", Code: "D"}, {Field: "process", Code: "D"}}} {
		if cfg.Apply(Change{Version: cfg.Version, Action: "rule", Rule: parts}, "") == nil {
			t.Fatalf("accepted invalid rule %+v", parts)
		}
	}
	if err := cfg.Apply(Change{Version: cfg.Version, Action: "rule", Rule: []RulePart{{Field: "plot", Code: "d"}, {Field: "process", Code: "P"}}}, ""); err != nil {
		t.Fatal(err)
	}
	if cfg.Rule[0].Code != "D" {
		t.Fatal(cfg)
	}
	if err := cfg.Apply(Change{Version: cfg.Version, Action: "tagging", ID: "plot", Enabled: false}, ""); err == nil {
		t.Fatal("disabled required field")
	}
}

func TestMixedNumberRuleKeepsOrderAndRequiresOnlyTheDefinitions(t *testing.T) {
	cfg := Initial()
	var parts []RulePart
	err := json.Unmarshal([]byte(`[{"field":"variety","code":"v"},{"kind":"text","field":"text_serial","name":"编号"},{"kind":"date","field":"fruit_date","format":"MD"}]`), &parts)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Apply(Change{Version: cfg.Version, Action: "rule", Rule: parts}, ""); err != nil {
		t.Fatalf("cannot save tag / named input / fruit date rule: %v", err)
	}
	actual, err := json.Marshal(cfg.Rule)
	if err != nil {
		t.Fatal(err)
	}
	var got []map[string]string
	if err := json.Unmarshal(actual, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0]["code"] != "V" || got[1]["name"] != "编号" || got[2]["format"] != "MD" {
		t.Fatalf("incomplete rule: %s", actual)
	}
}

func TestDateSegmentFormatsAndInputBoundaries(t *testing.T) {
	for format, want := range map[string]string{"Y": "24", "M": "02", "D": "29", "YM": "2402", "YD": "2429", "MD": "0229", "YMD": "240229"} {
		p := RulePart{Kind: "date", Field: "fruit_date", Format: format}
		got, err := p.InputSegment("2024-02-29")
		if err != nil || got != want {
			t.Errorf("%s: %q %v", format, got, err)
		}
		if _, err := p.InputSegment("2023-02-29"); err == nil {
			t.Fatal("accepted invalid date")
		}
	}
	p := RulePart{Kind: "text", Field: "text_serial", Name: "编号"}
	for _, raw := range []string{"", "  ", "编号/07", "A-07", "A 07", "１２", "试验%2F", strings.Repeat("字", 61)} {
		if _, err := p.InputSegment(raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
	for _, value := range []string{"试验aB007", "0007", strings.Repeat("字", 60)} {
		got, err := p.InputSegment("　" + value + " ")
		if err != nil || got != value {
			t.Errorf("%q: %q %v", value, got, err)
		}
	}
}
func TestMixedRuleRejectsAmbiguousOrUnknownParts(t *testing.T) {
	cfg := Initial()
	text := RulePart{Kind: "text", Field: "text_serial", Name: "编号"}
	for _, parts := range [][]RulePart{
		{{Kind: "text", Field: "plot", Name: "编号"}}, {text, text}, {{Kind: "text", Field: "text_x"}},
		{{Kind: "date", Field: "plot", Format: "YMD"}}, {{Kind: "date", Field: "fruit_date", Format: "MY"}},
		{{Kind: "date", Field: "fruit_date"}}, {{Kind: "other", Field: "plot"}},
	} {
		if _, err := cfg.validateRule(parts); err == nil {
			t.Errorf("accepted %+v", parts)
		}
	}
}
