package customerfulfillment

import (
	"github.com/labstack/echo/v4"
	"net/http"
	"net/http/httptest"
	app "orderapp/internal/application/customerfulfillment"
	portal "orderapp/internal/application/customerportal"
	"strings"
	"testing"
)

func TestSharedWorkbenchUsesBoundCustomerAndChecksCapability(t *testing.T) {
	svc := &fakeCustomerFulfillmentService{customerOverviewResult: app.CustomerPortalOverview{CustomerID: 149, CustomerName: "A", Capabilities: []string{"settlement"}}}
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error { c.Set("employee_id", int64(23)); return next(c) }
	})
	RegisterRoutes(e, Dependencies{CustomerFulfillment: svc, Sales: testSalesSaver})
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/api/customer-processing/portal/fulfillment/overview?customer_id=999", 200},
		{"/api/customer-processing/portal/fulfillment/billing/unbilled?customer_id=999", 200},
	} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != tc.want {
			t.Fatalf("%s: %d %s", tc.path, rec.Code, rec.Body.String())
		}
	}
	if svc.overviewQuery.CustomerID != 149 || svc.unbilledQuery.CustomerID != 149 {
		t.Fatalf("scope leaked: overview=%+v billing=%+v", svc.overviewQuery, svc.unbilledQuery)
	}
	svc.customerOverviewResult.Capabilities = nil
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest("GET", "/api/customer-processing/portal/fulfillment/billing/unbilled", nil))
	if rec.Code != 403 {
		t.Fatalf("missing capability: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSharedWorkbenchTwoCustomersRemainIsolated(t *testing.T) {
	svc := &fakeCustomerFulfillmentService{}
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error { c.Set("employee_id", int64(23)); return next(c) }
	})
	RegisterRoutes(e, Dependencies{CustomerFulfillment: svc, Sales: testSalesSaver})
	for _, id := range []int64{149, 150} {
		svc.customerOverviewResult = app.CustomerPortalOverview{CustomerID: id, Capabilities: []string{"settlement"}}
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest("GET", "/api/customer-processing/portal/fulfillment/billing/unbilled?customer_id=999", nil))
		if rec.Code != 200 || svc.unbilledQuery.CustomerID != id {
			t.Fatalf("customer %d: %d scope=%d", id, rec.Code, svc.unbilledQuery.CustomerID)
		}
	}
}

func TestDisabledProcessingRetainsBoundWorkOrderHistory(t *testing.T) {
	svc := &fakeCustomerFulfillmentService{customerOverviewResult: app.CustomerPortalOverview{CustomerID: 149}}
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error { c.Set("employee_id", int64(23)); return next(c) }
	})
	RegisterRoutes(e, Dependencies{CustomerFulfillment: svc, SharedProcessing: &fakeSharedProcessingService{}})
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{"GET", "/api/customer-processing/portal/processing-requests/921?customer_id=200", 200},
		{"GET", "/api/customer-processing/portal/processing-requests/923", 404},
		{"POST", "/api/customer-processing/portal/processing-requests", 403},
	} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != tc.want {
			t.Errorf("%s %s got %d, want %d", tc.method, tc.path, rec.Code, tc.want)
		}
	}
}

func TestWebExpiredProcessingTypeRefreshesSelection(t *testing.T) {
	r := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodPost, "/", nil), r)
	if err := customerPortalError(c, portal.ErrWorkOrderTypeUnavailable); err != nil || r.Code != http.StatusConflict || !strings.Contains(r.Body.String(), "重新选择") {
		t.Fatalf("stale type response = %d %s (%v)", r.Code, r.Body.String(), err)
	}
}
