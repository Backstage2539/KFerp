package greenbatch

import (
	"errors"
	"strings"
	"testing"
)

func TestManualBatchNumberValidation(t *testing.T) {
	for _, raw := range []string{" 试验-2f+3_5.0 ", "00001", strings.Repeat("鲜", 100)} {
		got, err := (RenumberCommand{Mode: "manual", No: raw}).ManualNumber()
		if err != nil || got != strings.TrimSpace(raw) {
			t.Errorf("raw %q: got %q, %v", raw, got, err)
		}
	}
	for _, raw := range []string{"", "　", "..", "_.+-", "abc/1", "A 1", "A?1", "#A", "A\nB", "A%20", strings.Repeat("鲜", 101)} {
		if _, err := (RenumberCommand{Mode: "manual", No: raw}).ManualNumber(); !errors.Is(err, ErrInvalid) {
			t.Errorf("accepted %q: %v", raw, err)
		}
	}
}
