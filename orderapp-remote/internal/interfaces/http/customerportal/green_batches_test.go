package customerportal

import (
	"github.com/labstack/echo/v4"
	"net/http/httptest"
	"testing"
)

func TestGreenBatchRoutesRequireEmployeeGrant(t *testing.T) {
	for _, item := range []struct {
		path, method, kind string
		grants             []string
		want               int
	}{
		{"/batches", "GET", "employee", []string{"orders.read"}, 403},
		{"/photos/abc", "GET", "customer", []string{"green_batches.write"}, 403},
		{"/config", "PUT", "employee", []string{"green_batches.write"}, 403},
		{"/batches", "POST", "preview", []string{"green_batches.write"}, 403},
	} {
		portal := employeePortalService()
		portal.me.AccountType = item.kind
		portal.me.Permissions = item.grants
		e := echo.New()
		registerGreenBatches(e, portal, nil)
		req := httptest.NewRequest(item.method, "/api/mini/employee/green"+item.path, nil)
		req.Header.Set("Authorization", "Bearer token")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != item.want {
			t.Errorf("%s %s got %d", item.method, item.path, rec.Code)
		}
	}
}

func TestExternalLedgerSessionBoundary(t *testing.T) {
	e := echo.New()
	e.Use(adminPreviewReadOnlyMiddleware(nil))
	for _, path := range []string{"/api/mini/me", "/api/mini/employee/green/config", "/api/mini/products", "/api/company/employees"} {
		e.GET(path, func(c echo.Context) error { return c.NoContent(204) })
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Authorization", "Bearer gx_test-session")
		w := httptest.NewRecorder()
		e.ServeHTTP(w, req)
		want := 403
		if path == "/api/mini/me" || path == "/api/mini/employee/green/config" {
			want = 204
		}
		if w.Code != want {
			t.Errorf("%s: %d want %d", path, w.Code, want)
		}
	}
}
