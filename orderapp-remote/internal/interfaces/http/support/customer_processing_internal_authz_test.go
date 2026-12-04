package support

import (
	"github.com/labstack/echo/v4"
	"net/http"
	"net/http/httptest"
	authzapp "orderapp/internal/application/authz"
	"testing"
)

// Every employee processing endpoint uses the existing internal-fulfillment
// actor policy. Customer-facing endpoints keep their identity-bound portal policy.
func TestEmployeeProcessingRoutesUseInternalFulfillmentPolicy(t *testing.T) {
	routes := []struct{ method, path, permission string }{
		{http.MethodGet, "overview", "stock.read"},
		{http.MethodGet, "options", "stock.read"},
		{http.MethodGet, "processing-catalog", "stock.read"},
		{http.MethodGet, "processing-requests", "stock.read"},
		{http.MethodGet, "processing-requests/4", "stock.read"},
		{http.MethodGet, "work-orders/2/processing-request", "stock.read"},
		{http.MethodPost, "processing-requests/preview", "stock.write"},
		{http.MethodPost, "processing-requests", "stock.write"},
		{http.MethodPost, "processing-requests/4/increase", "stock.write"},
	}
	for _, prefix := range []string{"/api/customer-processing/internal/9/", "/app/api/customer-processing/internal/9/"} {
		for _, route := range routes {
			path := prefix + route.path
			if !isInternalCustomerStockRequest(path) {
				t.Errorf("missing employee-only actor policy on %s", path)
			}
			if got := requiredPermissionForRequest(route.method, path); got != route.permission {
				t.Errorf("%s %s permission %q, want %q", route.method, path, got, route.permission)
			}
		}
	}
	for _, suffix := range []string{"processing-requests", "processing-requests/4"} {
		path := "/api/customer-processing/portal/" + suffix
		if isInternalCustomerStockRequest(path) || requiredPermissionForRequest(http.MethodGet, path) != "customer_processing.read" {
			t.Fatalf("customer portal scope changed on %s", path)
		}
	}
}

func TestEmployeeProcessingActorAndPermissionMatrix(t *testing.T) {
	for _, tc := range []struct {
		name, role, method string
		signedIn           bool
		rights             []string
		status             int
	}{
		{"unbound", "", "GET", false, nil, 401},
		{"customer uses its own portal", AccountTypeChannelCustomer, "GET", true, []string{"stock.read"}, 403},
		{"employee read", "internal_employee", "GET", true, []string{"stock.read"}, 204},
		{"employee cannot submit with read only", "internal_employee", "POST", true, []string{"stock.read"}, 403},
		{"employee submission", "internal_employee", "POST", true, []string{"stock.write"}, 204},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := echo.New()
			ctx := e.NewContext(httptest.NewRequest(tc.method, "/api/customer-processing/internal/9/processing-requests", nil), httptest.NewRecorder())
			if tc.signedIn {
				ctx.Set("employee_id", int64(7))
			}
			auth := &fakeAuthzService{actor: authzapp.Actor{AccountType: tc.role, Permissions: tc.rights}}
			_ = AuthorizationMiddleware(auth)(func(c echo.Context) error { return c.NoContent(204) })(ctx)
			if got := ctx.Response().Status; got != tc.status {
				t.Fatalf("status = %d; want %d", got, tc.status)
			}
		})
	}
}
