package customerfulfillment

import (
	"context"
	"github.com/labstack/echo/v4"
	"net/http"
	"net/http/httptest"
	app "orderapp/internal/application/customerfulfillment"
	portal "orderapp/internal/application/customerportal"
	salesapp "orderapp/internal/application/sales"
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

func TestPurchaseProcessingWorkbenchBoundHistoryAndFees(t *testing.T) {
	svc := &fakeCustomerFulfillmentService{customerOverviewResult: app.CustomerPortalOverview{CustomerID: 149},
		purchaseHistory: []salesapp.PurchaseProcessingHistoryLine{{OrderNo: "SO-TEST", PurchaseProcessingStatus: salesapp.PurchaseProcessingStatus{Estimate: 108}, Bills: []salesapp.PurchaseProcessingBill{{Number: "TEST-BILL"}}}}}
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error { c.Set("employee_id", int64(23)); return next(c) }
	})
	RegisterRoutes(e, Dependencies{CustomerFulfillment: svc, Sales: testSalesSaver})
	for _, tc := range []struct {
		url       string
		want      int
		financial bool
	}{
		{"?customer_id=999", 200, false}, {"?fees=1", 403, false}, {"?before=invalid", 400, false}, {"?fees=1&customer_id=999", 200, true},
	} {
		if tc.financial {
			svc.customerOverviewResult.Capabilities = []string{"settlement"}
		}
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest("GET", "/api/customer-processing/portal/fulfillment/purchase-processing"+tc.url, nil))
		body := rec.Body.String()
		if rec.Code != tc.want || tc.want == 200 && (svc.purchaseCustomer != 149 || !strings.Contains(body, "SO-TEST") || strings.Contains(body, "TEST-BILL") != tc.financial || strings.Contains(body, `"estimate":108`) != tc.financial) {
			t.Fatalf("%s: %d %s", tc.url, rec.Code, body)
		}
	}
}

func TestUnbilledDripRowsRequireFinancialAccessAndBoundCustomer(t *testing.T) {
	for _, tc := range []struct {
		path                string
		permissions         []string
		settlement, include bool
		status              int
	}{
		{"/api/customer-fulfillment/149/billing/unbilled", []string{"stock.read"}, true, false, 200},
		{"/api/customer-fulfillment/149/billing/unbilled", []string{"finance.read"}, true, true, 200},
		{"/api/customer-fulfillment/149/billing/unbilled?group_orders=1", []string{"finance.read"}, true, true, 200},
		{"/api/customer-processing/portal/fulfillment/billing/unbilled?customer_id=999&group_orders=1", nil, true, true, 200},
		{"/api/customer-processing/portal/fulfillment/billing/unbilled", nil, false, false, 403},
	} {
		svc := &fakeCustomerFulfillmentService{customerOverviewResult: app.CustomerPortalOverview{CustomerID: 149}}
		if tc.settlement {
			svc.customerOverviewResult.Capabilities = []string{"settlement"}
		}
		e := echo.New()
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c echo.Context) error { c.Set("employee_id", int64(23)); return next(c) }
		})
		RegisterRoutes(e, Dependencies{CustomerFulfillment: svc, Authz: historyEmployeePermissions{codes: tc.permissions}})
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest("GET", tc.path, nil))
		if svc.unbilledQuery.IncludeStockSources != (tc.path == "/api/customer-fulfillment/149/billing/unbilled?group_orders=1") {
			t.Fatalf("unexpected internal shipment trace access for %s", tc.path)
		}
		if rec.Code != tc.status || svc.unbilledQuery.IncludePurchaseProcessing != tc.include || tc.status == 200 && svc.unbilledQuery.CustomerID != 149 {
			t.Fatalf("%s: status=%d query=%+v", tc.path, rec.Code, svc.unbilledQuery)
		}
	}
}

type inventoryLedgerTestService struct {
	fakeCustomerFulfillmentService
	query app.CustomerAssetInventoryLedgerQuery
}

func (s *inventoryLedgerTestService) ListCustomerAssetInventoryLedger(_ context.Context, query app.CustomerAssetInventoryLedgerQuery) ([]app.CustomerAssetInventoryLedgerEntry, error) {
	s.query = query
	return []app.CustomerAssetInventoryLedgerEntry{{SourceNo: "SE-WAREHOUSE", QuantityDelta: 2}}, nil
}

func TestInventoryLedgerScopedWebAndPortalRoutes(t *testing.T) {
	svc := &inventoryLedgerTestService{}
	svc.customerOverviewResult = app.CustomerPortalOverview{CustomerID: 149, Capabilities: []string{"inventory_custody"}}
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error { c.Set("employee_id", int64(23)); return next(c) }
	})
	RegisterRoutes(e, Dependencies{CustomerFulfillment: svc})
	const query = "?customer_id=999&inventory_type=green_bean&item_id=11&bom_spec_id=98&limit=5"
	for _, tc := range []struct {
		path string
		id   int64
	}{
		{"/api/customer-fulfillment/181/inventory/ledger", 181},
		{"/api/customer-processing/portal/inventory/ledger", 149},
	} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest("GET", tc.path+query, nil))
		if rec.Code != http.StatusOK || svc.query.CustomerID != tc.id || svc.query.ItemID != 11 || svc.query.BomSpecID != 98 || svc.query.Limit != 5 || svc.query.InventoryType != "green_bean" || !strings.Contains(rec.Body.String(), "SE-WAREHOUSE") {
			t.Fatalf("%s: %d %+v %s", tc.path, rec.Code, svc.query, rec.Body.String())
		}
	}
	svc.customerOverviewResult.Capabilities = nil
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest("GET", "/api/customer-processing/portal/inventory/ledger"+query, nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("portal without inventory permission: %d", rec.Code)
	}
}
