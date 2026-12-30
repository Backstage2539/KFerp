package customerfulfillment

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/labstack/echo/v4"
	auth "orderapp/internal/application/authz"
	app "orderapp/internal/application/customerfulfillment"
	portal "orderapp/internal/application/customerportal"
	"orderapp/internal/interfaces/http/support"
)

type historyEmployeePermissions struct {
	support.AuthzService
	codes []string
}

func (a historyEmployeePermissions) ActorByEmployeeID(context.Context, int64) (auth.Actor, error) {
	return auth.Actor{EmployeeID: 23, Permissions: a.codes}, nil
}

type historyDocumentSpy struct {
	fakeSharedProcessingService
	portal.ProcessingHistoryReader
	exported []string
}

func (s *historyDocumentSpy) ProcessingHistory(_ context.Context, _ int64, q portal.ProcessingHistoryQuery) (portal.ProcessingHistoryPage, error) {
	return portal.ProcessingHistoryPage{Key: q.Section}, nil
}
func (s *historyDocumentSpy) ProcessingHistoryExport(_ context.Context, _ int64, q portal.ProcessingHistoryQuery, sections []string) ([]portal.ProcessingHistoryPage, error) {
	s.exported = slices.Clone(sections)
	return []portal.ProcessingHistoryPage{{Key: "production", Title: "工单", Columns: []string{"单号"}}}, nil
}
func TestEmployeeProcessingReportPreservesOperationalExportAndScopesFeeSheets(t *testing.T) {
	for _, allowed := range []bool{false, true} {
		permissions := []string{"stock.read"}
		if allowed {
			permissions = append(permissions, "finance.read")
		}
		src := &historyDocumentSpy{}
		svc := &fakeCustomerFulfillmentService{customerOverviewResult: app.CustomerPortalOverview{CustomerID: 149, CustomerName: "测试客户", Capabilities: []string{"processing", "direct_ship", "settlement"}}}
		e := echo.New()
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c echo.Context) error { c.Set("employee_id", int64(23)); return next(c) }
		})
		RegisterRoutes(e, Dependencies{CustomerFulfillment: svc, SharedProcessing: src, Authz: historyEmployeePermissions{codes: permissions}})
		get := func(path string) *httptest.ResponseRecorder {
			r := httptest.NewRecorder()
			e.ServeHTTP(r, httptest.NewRequest("GET", "/api/customer-fulfillment/149/processing-history/"+path, nil))
			return r
		}
		for _, key := range []string{"production", "inventory", "shipping"} {
			r := get(key)
			if r.Code != 200 {
				t.Fatalf("%s: %d: %s", key, r.Code, r.Body.String())
			}
			var page portal.ProcessingHistoryPage
			if err := json.Unmarshal(r.Body.Bytes(), &page); err != nil || slices.Contains(page.Sections, "bills") != allowed {
				t.Fatalf("fees=%v sections=%v", allowed, page.Sections)
			}
		}
		r := get("report.xlsx")
		if r.Code != 200 || !slices.Contains(src.exported, "production") || slices.Contains(src.exported, "fees") != allowed || slices.Contains(src.exported, "bills") != allowed {
			t.Fatalf("fees=%v exported=%v status=%d", allowed, src.exported, r.Code)
		}
		if !allowed {
			for _, path := range []string{"charges", "fees", "bills", "bill/75.pdf", "bill/75.xlsx"} {
				if got := get(path).Code; got != 403 {
					t.Fatalf("read-only employee %s=%d", path, got)
				}
			}
		}
	}
}

func (s *historyDocumentSpy) GetProcessingBillForCustomer(_ context.Context, customerID, billID int64) (portal.CustomerBillDetail, error) {
	if customerID == 149 && billID == 75 {
		return portal.CustomerBillDetail{}, nil
	}
	return portal.CustomerBillDetail{}, portal.ErrCustomerBillNotFound
}

func TestFinanceHistoricalProcessingBillBoundToCustomer(t *testing.T) {
	for _, tc := range []struct {
		permission string
		path       string
		want       int
	}{
		{"finance.read", "149/processing-history/bill/75", 200},
		{"finance.read", "150/processing-history/bill/75", 404},
		{"stock.read", "149/processing-history/bill/75", 403},
	} {
		svc := &fakeCustomerFulfillmentService{customerOverviewResult: app.CustomerPortalOverview{CustomerName: "历史客户"}}
		e := echo.New()
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c echo.Context) error { c.Set("employee_id", int64(23)); return next(c) }
		})
		RegisterRoutes(e, Dependencies{CustomerFulfillment: svc, SharedProcessing: &historyDocumentSpy{}, Authz: historyEmployeePermissions{codes: []string{tc.permission}}})
		r := httptest.NewRecorder()
		e.ServeHTTP(r, httptest.NewRequest("GET", "/api/customer-fulfillment/"+tc.path, nil))
		if r.Code != tc.want {
			t.Errorf("%s %s: status %d want %d", tc.permission, tc.path, r.Code, tc.want)
		}
	}
}
