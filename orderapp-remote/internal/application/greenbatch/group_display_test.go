package greenbatch

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
)

func TestGroupDisplayChangesRespectSelectionAndVersion(t *testing.T) {
	cfg := Initial()
	group := cfg.Groups[0]
	set := func(id string, fields []string) error {
		return cfg.Apply(Change{Version: cfg.Version, Action: "group_display", ID: id, Fields: fields}, "")
	}
	for _, tc := range []struct {
		id     string
		fields []string
		want   error
	}{
		{"不存在", []string{"farmer"}, ErrMissing},
		{group, nil, ErrInvalid},
		{group, []string{"unknown"}, ErrInvalid},
		{group, []string{"farmer", "farmer"}, ErrInvalid},
		{group, []string{"farmer", "plot", "variety", "fruit_date", "quantity", "ripeness", "process", "special", "secondary", "drying", "rack"}, ErrInvalid},
	} {
		if err := set(tc.id, tc.fields); !errors.Is(err, tc.want) || cfg.Version != 1 {
			t.Fatalf("bad option %+v: %v, version %d", tc, err, cfg.Version)
		}
	}
	fields := []string{"farmer", "plot", "variety", "fruit_date", "quantity", "ripeness", "process", "special", "secondary", "drying"}
	if err := set(group, fields); err != nil {
		t.Fatal(err)
	}
	fields[0] = "changed"
	if err := cfg.Apply(Change{Action: "reset_group_display", ID: group, Version: 1}, ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale reset: %v", err)
	}
	if len(cfg.GroupDisplays[group]) != 10 || cfg.GroupDisplays[group][0] != "farmer" || !slices.Equal(cfg.Defaults, Initial().Defaults) {
		t.Fatal(cfg.GroupDisplays, cfg.Defaults)
	}
	if err := cfg.Apply(Change{Action: "remove", ID: "ripeness", Version: cfg.Version}, ""); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(cfg.GroupDisplays[group], "ripeness") || !errors.Is(set(group, []string{"ripeness"}), ErrInvalid) {
		t.Fatal("retired field still selectable")
	}
}

func TestGroupDisplayFollowsRenamesAndRoundTripsExplicitEmpty(t *testing.T) {
	cfg := Initial()
	apply := func(ch Change) {
		ch.Version = cfg.Version
		if err := cfg.Apply(ch, ""); err != nil {
			t.Fatal(ch, err)
		}
	}
	first, second := cfg.Groups[0], cfg.Groups[1]
	apply(Change{Action: "group_display", ID: first, Fields: []string{}})
	apply(Change{Action: "group_display", ID: second, Fields: []string{"farmer", "process"}})
	apply(Change{Action: "move_group", ID: first, Delta: 1})
	apply(Change{Action: "rename_group", ID: first, Name: "收果"})
	body, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var saved Config
	if err = json.Unmarshal(body, &saved); err != nil {
		t.Fatal(err)
	}
	if ids := saved.GroupDisplays["收果"]; ids == nil || len(ids) != 0 {
		t.Fatalf("empty override lost: %s", body)
	}
	if _, ok := saved.GroupDisplays[first]; ok || !slices.Equal(saved.GroupDisplays[second], []string{"farmer", "process"}) {
		t.Fatal(saved.GroupDisplays)
	}
	apply(Change{Action: "reset_group_display", ID: "收果"})
	if _, ok := cfg.GroupDisplays["收果"]; ok || len(cfg.GroupDisplays) != 1 {
		t.Fatal(cfg.GroupDisplays)
	}
}
