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
