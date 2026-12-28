package support

import (
	"github.com/labstack/echo/v4"
	"net/http"
	"net/http/httptest"
	authzapp "orderapp/internal/application/authz"
	"strings"
	"testing"
)

func TestShippingReturnPermissions(t *testing.T) {
	for _, c := range []struct{ method, path, want string }{{http.MethodPost, "/api/orders/shipping-return-batches/6/confirm", "orders.write"}, {http.MethodPost, "/api/orders/shipping-return-rematch", "orders.write"}, {http.MethodGet, "/api/orders/shipping-return-candidates", "orders.read"}, {http.MethodPost, "/api/orders/1/shipping-return-selection", "orders.write"}, {http.MethodGet, "/api/orders/1/shipping-correction", "orders.read"}, {http.MethodPost, "/api/orders/1/shipping-correction", "orders.write"}, {http.MethodPut, "/api/settings/logistics/shipping-return-templates", "settings.write"}} {
		if got := requiredPermissionForRequest(c.method, c.path); got != c.want {
			t.Fatalf("%+v got %s", c, got)
		}
	}
}

func TestShippingReturnRejectsCustomerEvenWithOrderPermissions(t *testing.T) {
	for _, customer := range []bool{true, false} {
		account := "internal_employee"
		if customer {
			account = AccountTypeChannelCustomer
		}
		e := echo.New()
		authz := &fakeAuthzService{actor: authzapp.Actor{AccountType: account, Permissions: []string{"orders.read", "orders.write", "settings.write"}}}
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c echo.Context) error { c.Set("employee_id", int64(7)); return next(c) }
		})
		e.Use(AuthorizationMiddleware(authz))
		for _, item := range []struct{ method, path string }{{"GET", "/api/orders/shipping-return-batches/6"}, {"GET", "/api/orders?shipping_return_batch_id=6"}, {"POST", "/api/orders/shipping-return-batches/6/confirm"}, {"POST", "/api/orders/shipping-return-rematch"}, {"GET", "/api/orders/shipping-return-candidates"}, {"GET", "/api/orders/shipping-return-templates"}, {"POST", "/api/orders/1/shipping-return-selection"}, {"GET", "/api/orders/1/shipping-correction"}, {"POST", "/api/orders/1/shipping-correction"}, {"POST", "/api/orders/shipping-tracking-excel"}, {"PUT", "/api/settings/logistics/shipping-return-templates"}} {
			e.Add(item.method, strings.SplitN(item.path, "?", 2)[0], func(c echo.Context) error { return c.NoContent(200) })
			out := httptest.NewRecorder()
			e.ServeHTTP(out, httptest.NewRequest(item.method, item.path, nil))
			want := 200
			if customer {
				want = 403
			}
			if out.Code != want {
				t.Fatalf("customer=%v %s status=%d want=%d", customer, item.path, out.Code, want)
			}
		}
	}
}

func TestShippingReturnConfirmDeniesReadOnlyStaff(t *testing.T) {
	const path = "/api/orders/shipping-return-batches/6/confirm"
	e := echo.New()
	authz := &fakeAuthzService{actor: authzapp.Actor{AccountType: "internal_employee", Permissions: []string{"orders.read"}}}
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error { c.Set("employee_id", int64(7)); return next(c) }
	})
	e.Use(AuthorizationMiddleware(authz))
	e.POST(path, func(c echo.Context) error { return c.NoContent(http.StatusOK) })
	out := httptest.NewRecorder()
	e.ServeHTTP(out, httptest.NewRequest(http.MethodPost, path, nil))
	if out.Code != http.StatusForbidden {
		t.Fatalf("read-only employee got %d", out.Code)
	}
}
