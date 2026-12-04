package inventory

import "strings"

// BulkWeightUnitGrams converts an integral inventory unit to its stored gram quantity.
func BulkWeightUnitGrams(unit string) int64 {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "kg", "千克", "公斤":
		return 1000
	case "g", "克":
		return 1
	}
	return 0
}

// Loose roasted beans are an intermediate material until a packed specification is received.
func IsLooseRoastedStock(productKind, unit string) bool {
	if BulkWeightUnitGrams(unit) == 0 {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(productKind)) {
	case "roasted", "roasted_bean", "熟豆":
		return true
	}
	return false
}
