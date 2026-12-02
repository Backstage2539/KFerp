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
