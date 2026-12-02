package customerportal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	fulfillmentapp "orderapp/internal/application/customerfulfillment"
	portalapp "orderapp/internal/application/customerportal"

	"github.com/labstack/echo/v4"
)

type miniInventoryDispatchFake struct {
	miniCustomerFulfillmentFake
	customer int64
	items    []fulfillmentapp.MiniDirectShipItemCommand
}

func (f *miniInventoryDispatchFake) ListInventoryDispatchAvailable(_ context.Context, customer int64, items []fulfillmentapp.MiniDirectShipItemCommand) ([]int64, error) {
	f.customer, f.items = customer, items
	return []int64{34}, nil
}

func TestMiniInventoryDispatchAvailabilityBindsCurrentCustomerAndExactSpec(t *testing.T) {
	fulfillment := &miniInventoryDispatchFake{}
	for _, allowed := range []bool{false, true} {
		e := echo.New()
		RegisterRoutes(e, Dependencies{
			CustomerPortal: fakeService{me: portalapp.CurrentContext{
				MiniUserID: 21, CurrentCustomerID: 88,
				Capabilities: []portalapp.Capability{{Code: portalapp.CapabilityDirectShip, Enabled: allowed}},
			}},
			CustomerFulfillment: fulfillment,
		})
		req := httptest.NewRequest(http.MethodGet, "/api/mini/direct-ship/physical-availability?customer_id=99&product_id=13&bom_spec_id=43", nil)
		req.Header.Set(echo.HeaderAuthorization, "Bearer token")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if !allowed {
			if rec.Code != http.StatusForbidden || fulfillment.customer != 0 {
				t.Fatalf("unprivileged inventory request was read: %d %s", rec.Code, rec.Body.String())
			}
			continue
		}
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"available_qty":34`) {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		if fulfillment.customer != 88 || len(fulfillment.items) != 1 || fulfillment.items[0].ProductID != 13 || fulfillment.items[0].BomSpecID != 43 {
			t.Fatalf("availability scope=%d specs=%+v", fulfillment.customer, fulfillment.items)
		}
	}
}
