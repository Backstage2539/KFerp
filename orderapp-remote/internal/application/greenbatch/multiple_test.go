package greenbatch

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestMultipleValuesAndStableNumberOrder(t *testing.T) {
	f := Field{ID: "rack", Kind: "range", Multiple: true}
	v, err := f.SelectionValues(json.RawMessage(`["10","2","1"]`))
	if err != nil || !slices.Equal(v, []string{"1", "2", "10"}) {
		t.Fatalf("values=%v err=%v", v, err)
	}
	if _, err = f.Validate(json.RawMessage(`["1","1"]`)); err == nil {
		t.Fatal("duplicate")
	}
	if _, err = f.Validate(json.RawMessage(`"2"`)); err != nil {
		t.Fatal("legacy scalar", err)
	}
}
