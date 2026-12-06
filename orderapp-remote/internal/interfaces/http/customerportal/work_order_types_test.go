package customerportal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerportal"
)

type typeScopeFake struct {
	fakeService
	customer int64
}

func (f *typeScopeFake) ListProcessingWorkOrderTypesForCustomer(_ context.Context, c int64) ([]app.ProcessingWorkOrderType, error) {
	f.customer = c
	return []app.ProcessingWorkOrderType{}, nil
}
func TestWorkOrderTypeHTTPUsesAuthenticatedCustomer(t *testing.T) {
	f := &typeScopeFake{fakeService: fakeService{me: app.CurrentContext{CurrentCustomerID: 8, Capabilities: []app.Capability{{Code: app.CapabilityProcessing, Enabled: true}}}}}
	e := echo.New()
	registerWorkOrderTypeRoutes(e, Dependencies{CustomerPortal: f})
	send := func(path string, token bool) int {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		if token {
			r.Header.Set(echo.HeaderAuthorization, "Bearer test")
		}
		w := httptest.NewRecorder()
		e.ServeHTTP(w, r)
		return w.Code
	}
	if code := send("/api/mini/processing/work-order-types?customer_id=999", true); code != 200 || f.customer != 8 {
		t.Fatalf("status %d, scoped id %d", code, f.customer)
	}
	if code := send("/api/mini/processing/work-order-types", false); code != http.StatusUnauthorized {
		t.Fatal(code)
	}
	f.me.Capabilities = nil
	f.customer = 0
	if code := send("/api/mini/processing/work-order-types", true); code != http.StatusForbidden || f.customer != 0 {
		t.Fatalf("status %d, denied customer %d", code, f.customer)
	}
	if code := send("/api/outsource/work-order-types", false); code != http.StatusForbidden {
		t.Fatal(code)
	}
}
