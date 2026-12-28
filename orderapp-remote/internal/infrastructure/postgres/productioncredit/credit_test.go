package productioncredit

import "testing"

func TestCreditSharedCompletions(t *testing.T) {
	k := item{7, 9, 11}
	for _, tc := range []struct {
		name           string
		qty, allocated int64
		force          bool
		logs           []completion
		wantA, wantB   int64
		redistributed  bool
	}{
		{"independent then shared", 12, 0, false, []completion{{k, "A", 12, 1, nil}, {k, "A,B", 12, 2, nil}}, 12, 12, true},
		{"later independent cannot change earlier split", 12, 0, false, []completion{{k, "A,B", 12, 2, nil}, {k, "A", 12, 1, nil}}, 12, 6, false},
		{"reserved peer", 12, 12, false, []completion{{k, "A,B", 12, 1, nil}}, 0, 12, true},
		{"forced production ignores reservation", 12, 12, true, []completion{{k, "A,B", 12, 1, nil}}, 6, 6, false},
		{"partial completion changes weights", 12, 0, false, []completion{{k, "A", 6, 1, nil}, {k, "A,B", 9, 2, nil}}, 9, 6, false},
		{"duplicate references do not duplicate demand", 12, 0, false, []completion{{k, "A, A , B, B1", 12, 1, nil}}, 6, 6, false},
		{"wrong version, product or spec never fills earlier demand", 12, 0, false, []completion{{item{7, 9, 12}, "A", 12, 1, nil}, {item{7, 8, 11}, "A", 12, 1, nil}, {item{8, 9, 11}, "A", 12, 1, nil}, {k, "A,B", 12, 2, nil}}, 6, 6, false},
		{"discard surplus from another order", 12, 0, false, []completion{{k, "A", 99, 1, nil}, {k, "B1", 12, 2, nil}}, 12, 0, false},
		{"net correction only against its own earlier run", 12, 0, false, []completion{{k, "A", 12, 1, nil}, {k, "A,B", 12, 2, nil}, {k, "A", -12, 1, nil}}, 6, 6, false},
		{"remainder alone is not historical evidence", 1, 0, false, []completion{{k, "A,B", 1, 1, nil}}, 0, 1, false},
		{"remaining weights change between logs", 1, 0, false, []completion{{k, "A,B", 1, 1, nil}, {k, "B,A", 1, 2, nil}}, 1, 1, false},
		{"large quantity multiplication", 10000000000, 0, false, []completion{{k, "A,B", 15000000001, 1, nil}}, 7500000000, 7500000001, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			needs := []*need{
				{item: k, id: 2, number: "A", qty: tc.qty, allocated: tc.allocated, force: tc.force},
				{item: k, id: 1, number: "B", qty: tc.qty},
			}
			got := evaluate([]int64{1, 2}, needs, tc.logs)
			if got[2].ProducedUnits != tc.wantA || got[1].ProducedUnits != tc.wantB || got[1].Redistributed != tc.redistributed {
				t.Fatalf("A=%+v B=%+v, want A=%d B=%d redistributed B=%t", got[2], got[1], tc.wantA, tc.wantB, tc.redistributed)
			}
		})
	}
}

func TestCreditRepeatedRoundingIsNotRedistribution(t *testing.T) {
	k := item{7, 9, 11}
	needs := []*need{
		{item: k, id: 1, number: "A", qty: 1},
		{item: k, id: 2, number: "B", qty: 2},
	}
	got := evaluate([]int64{1, 2}, needs, []completion{{k, "A,B", 1, 1, nil}, {k, "B,A", 1, 2, nil}})
	if got[1].Redistributed || !got[1].Complete || got[2].Complete || got[2].ProducedUnits != 1 {
		t.Fatalf("two identical shared references cannot prove a historical misassignment: %+v", got)
	}
}
