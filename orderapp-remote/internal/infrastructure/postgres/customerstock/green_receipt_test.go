package customerstock

import "testing"

func TestRetainedRawReceiptUsesActualWeightAndOutstandingEntitlement(t *testing.T) {
	grams, units, err := retainedRawQuantity(20000, 0, 12000, 1000)
	if err != nil || grams != 12000 || units != 0 {
		t.Fatalf("bulk: %d %d %v", grams, units, err)
	}
	grams, units, err = retainedRawQuantity(0, 4, 750, 250)
	if err != nil || grams != 750 || units != 3 {
		t.Fatalf("packed: %d %d %v", grams, units, err)
	}
	if _, _, err = retainedRawQuantity(0, 2, 500, 0); err == nil {
		t.Fatal("unknown net weight accepted")
	}
}
