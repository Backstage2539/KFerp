package support

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	authzapp "orderapp/internal/application/authz"
)

func TestBOMMaterialWarehousePermissions(t *testing.T) {
	for _, tc := range []struct {
		name, account string
		permissions   []string
		want          int
	}{
		{"employee", AccountTypeInternalEmployee, []string{"bom.read", "stock.read"}, http.StatusNoContent},
		{"no stock", AccountTypeInternalEmployee, []string{"bom.read"}, http.StatusForbidden},
		{"no bom", AccountTypeInternalEmployee, []string{"stock.read"}, http.StatusForbidden},
		{"channel", AccountTypeChannelCustomer, []string{"bom.read", "stock.read"}, http.StatusForbidden},
		{"anonymous", "", nil, http.StatusUnauthorized},
		{"admin", "", nil, http.StatusNoContent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := echo.New()
			e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
				return func(c echo.Context) error {
					if tc.account != "" {
						c.Set("employee_id", int64(4))
					}
					if tc.name == "admin" {
						c.Set("basic_auth_admin", true)
					}
					return next(c)
				}
			})
			e.Use(AuthorizationMiddleware(&fakeAuthzService{actor: authzapp.Actor{AccountType: tc.account, Permissions: tc.permissions}}))
			e.GET("/*", func(c echo.Context) error { return c.NoContent(http.StatusNoContent) })
			for _, prefix := range []string{"", "/app"} {
				rec := httptest.NewRecorder()
				e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, prefix+"/api/bom/material-warehouses?owner_customer_id=41", nil))
				if rec.Code != tc.want {
					t.Errorf("prefix %q: status=%d want=%d", prefix, rec.Code, tc.want)
				}
			}
			if tc.name == "no stock" {
				rec := httptest.NewRecorder()
				e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/bom/materials", nil))
				if rec.Code != http.StatusNoContent {
					t.Errorf("BOM material catalog should stay accessible: %d", rec.Code)
				}
			}
		})
	}
}
