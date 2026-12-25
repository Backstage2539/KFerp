package greenbatch

import (
	"errors"
	"slices"
	"testing"
)

func TestQuickFilters(t *testing.T) {
	cfg := Initial()
	cmd := func(ids []string, version int) Change {
		return Change{Action: "quick_filters", Version: cfg.Version, QuickFiltersVersion: version, Fields: ids}
	}
	check := func(version int, ids ...string) {
		t.Helper()
		if cfg.QuickFilters == nil || cfg.QuickFiltersVersion != version || !slices.Equal(cfg.QuickFilters, ids) {
			t.Fatalf("got version %d fields %v, want version %d fields %v", cfg.QuickFiltersVersion, cfg.QuickFilters, version, ids)
		}
	}
	check(1, "variety", "process", "rack")
	display := slices.Clone(cfg.Defaults)
	for _, invalid := range [][]string{nil, {"rack", "rack"}, {"photo"}, {"quantity"}, {"fruit_date"}, {"unknown"}, {"variety", "process", "rack", "farmer"}} {
		if err := cfg.Apply(cmd(invalid, 1), ""); !errors.Is(err, ErrInvalid) {
			t.Fatalf("accepted invalid selection %v: %v", invalid, err)
		}
	}
	first := cmd([]string{"rack", "farmer", "variety"}, 1)
	if err := cfg.Apply(first, ""); err != nil {
		t.Fatal(err)
	}
	first.Fields[0] = "photo"
	check(2, "rack", "farmer", "variety")
	if cfg.Version != 1 || !slices.Equal(cfg.Defaults, display) {
		t.Fatal("changed batch version or display fields")
	}
	if err := cfg.Apply(cmd([]string{"process"}, 1), ""); !errors.Is(err, ErrConflict) {
		t.Fatal("stale shortcut revision", err)
	}
	stale := cmd([]string{"process"}, 2)
	if err := cfg.Apply(Change{Action: "field", Version: cfg.Version, ID: "farmer", Name: "种植户", Group: "入库记录"}, ""); err != nil {
		t.Fatal(err)
	}
	check(2, "rack", "farmer", "variety")
	if err := cfg.Apply(stale, ""); !errors.Is(err, ErrConflict) {
		t.Fatal("stale config revision", err)
	}
	if err := cfg.Apply(Change{Action: "tagging", Version: cfg.Version, ID: "farmer", Enabled: false}, ""); err != nil {
		t.Fatal(err)
	}
	check(3, "rack", "variety")
	if err := cfg.Apply(cmd([]string{"farmer"}, 3), ""); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted disabled tagging", err)
	}
	if err := cfg.Apply(Change{Action: "remove", Version: cfg.Version, ID: "rack"}, ""); err != nil {
		t.Fatal(err)
	}
	check(4, "variety")
	if err := cfg.Apply(cmd([]string{"rack"}, 4), ""); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted inactive field", err)
	}
	if err := cfg.Apply(cmd([]string{}, 4), ""); err != nil {
		t.Fatal(err)
	}
	check(5)
}
