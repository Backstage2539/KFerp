package sales

import "testing"

func TestOnDemandBulkGrams(t *testing.T) {
	for _, tc := range []struct {
		qty, unit string
		want      int64
	}{
		{"3", "kg", 3000}, {"0.375", "公斤", 375}, {"70", "克", 70}, {"1", "袋", 0},
		{"0.01", "g", 0}, {"-1", "kg", 0}, {"9223372036854776", "kg", 0},
	} {
		got, err := onDemandBulkGrams(tc.qty, tc.unit)
		if got != tc.want || (err != nil) != (tc.want == 0) {
			t.Errorf("%s %s: got %d, %v; want %d", tc.qty, tc.unit, got, err, tc.want)
		}
	}
}
