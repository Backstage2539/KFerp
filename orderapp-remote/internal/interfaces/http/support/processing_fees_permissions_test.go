package support

import (
	"strings"
	"testing"
)

func TestProcessingFeesPermissions(t *testing.T) {
	for path, want := range map[string]string{
		"GET /api/finance/customer-processing-billing/unbilled/51":        "finance.read",
		"GET /api/customer-fulfillment/51/processing-history/bill/34.pdf": "finance.read",
		"GET /api/customer-fulfillment/51/processing-history/inventory":   "stock.read",
		"POST /api/finance/customer-processing-billing/reprice/preview":   "finance.read",
		"POST /api/finance/customer-processing-billing/reprice":           "finance.write",
		"POST /api/finance/customer-processing-billing/confirm":           "finance.write",
	} {
		method, route, _ := strings.Cut(path, " ")
		if p := requiredPermissionForRequest(method, route); p != want {
			t.Errorf("%s got %s want %s", path, p, want)
		}
	}
	if labelAction("reprice") != "更新加工费" || labelEntityType("customer_processing_bill") != "代加工账单" {
		t.Error("missing billing audit labels")
	}
}
