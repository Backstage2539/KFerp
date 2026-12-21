package greenbatch

import "testing"

func TestCardConfiguration(t *testing.T) {
	cfg := Initial()
	rack, _ := cfg.Active("rack")
	if rack.Kind != "range" || rack.Min != 1 || rack.Max != 100 || rack.Code == "" || rack.Color == "" {
		t.Fatal(rack)
	}
	if err := cfg.Apply(Change{Version: cfg.Version, Action: "rename_group", ID: rack.Group, Name: "加工记录"}, ""); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Apply(Change{Version: cfg.Version, Action: "rule", Rule: []RulePart{{Field: "rack", Kind: "range"}, {Field: "quantity", Kind: "number"}, {Field: "fruit_date", Kind: "date", Format: "MD"}}}, ""); err != nil {
		t.Fatal(err)
	}
	if cfg.Rule[0].Code != rack.Code || cfg.Rule[1].Code != "Q" || cfg.Rule[2].Code != "D" {
		t.Fatal(cfg.Rule)
	}
}

func TestConfigureRangeAndMove(t *testing.T) {
	cfg := Initial()
	lo, hi := 3, 12
	err := cfg.Apply(Change{Version: cfg.Version, Action: "add", Name: "储格", Group: "入库记录", Kind: "range", Code: "s2", Min: &lo, Max: &hi}, "new-range")
	if err != nil {
		t.Fatal(err)
	}
	err = cfg.Apply(Change{Version: cfg.Version, Action: "field", ID: "new-range", Group: "鲜果信息", Color: "#f6f3ff"}, "")
	if err != nil {
		t.Fatal(err)
	}
	f, _ := cfg.Active("new-range")
	if f.Code != "S2" || f.Color != "#F6F3FF" || f.Group != "鲜果信息" || f.Min != lo || f.Max != hi || !f.Regular("3") || f.Regular("03") || !f.ValidChoice("2f") || f.ValidChoice("13") {
		t.Fatal(f)
	}
	if err := cfg.Apply(Change{Version: cfg.Version, Action: "field", ID: f.ID, Min: &hi, Max: &lo}, ""); err == nil {
		t.Fatal("accepted inverted bounds")
	}
}
