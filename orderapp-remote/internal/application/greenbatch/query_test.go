package greenbatch

import "testing"

func TestQueryLegacyMilestonesAndDates(t *testing.T) {
	cfg := Config{
		Groups: []string{"收果", "发酵"},
		Fields: []Field{
			{ID: "fruit_date", Kind: "text", Active: true, Group: "收果"},
			{ID: "old", Kind: "number", Active: false, Group: "发酵"},
			{ID: "readings", Kind: "table", Active: true, Group: "发酵"},
			{ID: "rack", Kind: "range", Active: true, Group: "旧晒架分类"},
		},
	}
	q := BatchQuery{DateRanges: map[string]DateRange{"fruit_date": {From: "2026-12-31", To: "2027-01-01"}}}
	if err := q.ValidateDates(cfg); err != nil {
		t.Fatal("legacy built-in date must remain filterable", err)
	}
	ranks, err := cfg.StageRanks("旧晒架分类")
	if err != nil || ranks.Values["fruit_date"] >= ranks.Tables["readings"] || ranks.Selected != ranks.Values["rack"] || ranks.Selected <= ranks.Tables["readings"] {
		t.Fatal("expected current milestone order with legacy group appended", ranks, err)
	}
	for _, id := range []string{"old", "readings"} {
		if _, ok := ranks.Values[id]; ok {
			t.Fatal("retired and table dimensions must not advance a batch via scalar values", id)
		}
	}
}
