package greenbatch

import (
	"errors"
	"slices"
	"testing"
)

func TestMoveGroup(t *testing.T) {
	cfg := Initial()
	if err := cfg.Apply(Change{Version: cfg.Version, Action: "rule", Rule: []RulePart{{Field: "rack"}, {Field: "quantity"}}}, ""); err != nil {
		t.Fatal(err)
	}
	original := slices.Clone(cfg.Groups)
	fields, rule, defaults := slices.Clone(cfg.Fields), slices.Clone(cfg.Rule), slices.Clone(cfg.Defaults)
	move := func(id string, delta, version int) error {
		return cfg.Apply(Change{Action: "move_group", ID: id, Delta: delta, Version: version}, "")
	}
	version := cfg.Version
	last := original[len(original)-1]
	for _, test := range []struct {
		id    string
		delta int
		want  error
	}{{original[0], -1, ErrInvalid}, {last, 1, ErrInvalid}, {original[1], 0, ErrInvalid}, {original[0], 2, ErrInvalid}, {"不存在", -1, ErrMissing}} {
		if err := move(test.id, test.delta, version); !errors.Is(err, test.want) || cfg.Version != version || !slices.Equal(cfg.Groups, original) {
			t.Fatalf("accepted invalid move: %v %v", test, err)
		}
	}
	// An empty category can be moved into place before dragging a card into it.
	if err := move(last, -1, version); err != nil || cfg.Groups[len(original)-2] != last || cfg.Version != version+1 {
		t.Fatal(cfg.Groups, err)
	}
	if err := move(last, 1, version); !errors.Is(err, ErrConflict) {
		t.Fatal("stale move", err)
	}
	if err := move(last, 1, version+1); err != nil || !slices.Equal(cfg.Groups, original) || !slices.Equal(cfg.Fields, fields) {
		t.Fatal(cfg, err)
	}
	if err := cfg.Apply(Change{Version: cfg.Version, Action: "field", ID: "rack", Group: last}, ""); err != nil {
		t.Fatal(err)
	}
	for i, f := range fields {
		if f.ID == "rack" {
			fields[i].Group = last
		}
	}
	if !slices.Equal(cfg.Fields, fields) || !slices.Equal(cfg.Rule, rule) || !slices.Equal(cfg.Defaults, defaults) {
		t.Fatal("drag changed more than the group", cfg)
	}
}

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
