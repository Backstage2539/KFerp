package inventory

import "strings"

func DispatchQualityAvailable(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "hold", "held", "frozen", "blocked", "rejected", "reject", "failed", "冻结", "冻结批次", "不合格", "拒收":
		return false
	default:
		return true
	}
}
