package support

import (
	"net/http"
	"testing"
)

func TestManualFreightStaffAndOperationLog(t *testing.T) {
	for _, tc := range []struct{ route, label string }{
		{"preview", "预览实际运费"},
		{"confirm", "手工确认实际运费"},
	} {
		path := "/api/settings/logistics/manual-freight/" + tc.route
		if !isInternalCustomerStockRequest(path) || requiredPermissionForRequest(http.MethodPost, path) != "settings.write" {
			t.Fatal("must use the same staff guard as freight import", path)
		}
		if menu, action := operationMenuFeature(nil, "POST "+path); menu != "订单销售 / 订单列表" || action != tc.label {
			t.Errorf("%s: %s / %s", path, menu, action)
		}
	}
}

func TestFreightAuthorizationSeparatesPortalAndInternalPolicies(t *testing.T) {
	for _, path := range []string{"/api/customer-processing/portal/freight/preview", "/api/mini/employee/freight-preview", "/api/mini/shipping-regions"} {
		if isInternalCustomerStockRequest(path) {
			t.Fatalf("customer or token route misclassified internal: %s", path)
		}
	}
	for _, path := range []string{"/api/customer-fulfillment/501/shipping-policies", "/api/customer-fulfillment/501/freight/preview", "/api/settings/logistics/freight-imports/preview"} {
		if !isInternalCustomerStockRequest(path) {
			t.Fatalf("internal route missing guard: %s", path)
		}
	}
	if p := requiredPermissionForRequest(http.MethodPut, "/api/customer-fulfillment/501/shipping-policies/sale"); p != "customers.write" {
		t.Fatal(p)
	}
	if p := requiredPermissionForRequest(http.MethodPost, "/api/customer-fulfillment/501/freight/preview"); p != "customers.read" {
		t.Fatal(p)
	}
}

func TestOrderFreightUsesOrderWritePermission(t *testing.T) {
	for _, path := range []string{"/api/order/freight/preview", "/api/order/freight/regions", "/api/order/freight/templates", "/api/order/shipping-destination/resolve"} {
		if requiredPermissionForRequest(http.MethodPost, path) != "orders.write" {
			t.Fatal(path)
		}
	}
}

func TestSystemFreightDefaultRequiresSettingsPermission(t *testing.T) {
	path := "/api/settings/logistics/default-shipping-policy"
	if !isInternalCustomerStockRequest(path) {
		t.Fatal("customer portal must not access system defaults")
	}
	if requiredPermissionForRequest(http.MethodPut, path) != "settings.write" {
		t.Fatal("system default must require settings.write")
	}
}

func TestDirectShipRegionCatalogUsesStockNotOrderPermission(t *testing.T) {
	path := "/api/customer-fulfillment/74/direct-ship/shipping-regions"
	if !isInternalCustomerStockRequest(path) || requiredPermissionForRequest(http.MethodGet, path) != "stock.write" {
		t.Fatalf("direct-ship region catalog guard: %s", requiredPermissionForRequest(http.MethodGet, path))
	}
	if requiredPermissionForRequest(http.MethodGet, "/api/order/freight/regions") != "orders.write" {
		t.Fatal("order region permission was weakened")
	}
}
