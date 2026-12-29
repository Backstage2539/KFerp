package pricepublication

import (
	"slices"
	"testing"
)

func TestCurrentTables(t *testing.T) {
	full := []Table{
		{ID: 3, ReleaseID: "v2", TableKey: "b"},
		{ID: 2, ReleaseID: "v2", TableKey: "a", IsDefaultTable: true},
		{ID: 1, ReleaseID: "v1", TableKey: "removed", IsDefaultTable: true},
	}
	update := Table{ID: 4, ReleaseID: "v3", TableKey: "a", SingleTable: true, DefaultTableKey: "b"}
	for _, tc := range []struct {
		name string
		rows []Table
		ids  []int64
		def  int64
	}{
		{"legacy", []Table{{ID: 7}, {ID: 6}}, []int64{7}, 7},
		{"full", full, []int64{3, 2}, 2},
		{"initial non-default", []Table{update}, []int64{4}, 4},
		{"change default without publishing sibling", append([]Table{update}, full...), []int64{4, 3}, 3},
		{"preserve previous choice", append([]Table{{ID: 5, ReleaseID: "v4", TableKey: "b", SingleTable: true, DefaultTableKey: "draft"}, update}, full...), []int64{5, 4}, 5},
		{"preserve previous default key", append([]Table{{ID: 5, ReleaseID: "v4", TableKey: "a", SingleTable: true, DefaultTableKey: "draft"}}, full...), []int64{5, 3}, 5},
		{"legacy named overlay", []Table{{ID: 2, SingleTable: true, TableKey: "legacy:1", DefaultTableKey: "legacy:1"}, {ID: 1}}, []int64{2}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ids, def := CurrentTables(tc.rows)
			if !slices.Equal(ids, tc.ids) || def != tc.def {
				t.Fatalf("ids=%v default=%d", ids, def)
			}
		})
	}
}
