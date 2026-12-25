package customerfulfillment

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	app "orderapp/internal/application/customerfulfillment"
	portal "orderapp/internal/application/customerportal"

	"github.com/labstack/echo/v4"
)

type roastReviewService struct {
	*fakeSharedProcessingService
	request portal.ProcessingRequest
}

func (s roastReviewService) GetProcessingRequestForCustomer(context.Context, int64, int64) (portal.ProcessingRequest, error) {
	return s.request, nil
}
func (s roastReviewService) ListProcessingRequestsForCustomer(context.Context, int64, int) ([]portal.ProcessingRequest, error) {
	return []portal.ProcessingRequest{s.request}, nil
}

func TestRoastFillReviewOnlyVisibleInternally(t *testing.T) {
	svc := &fakeCustomerFulfillmentService{customerOverviewResult: app.CustomerPortalOverview{CustomerID: 149, Capabilities: []string{"processing", "settlement"}}}
	g := int64(3500)
	shared := roastReviewService{fakeSharedProcessingService: &fakeSharedProcessingService{}, request: portal.ProcessingRequest{ID: 91, RoastBatch: &portal.RoastPreview{ActualOutputG: &g, Lines: []portal.RoastLine{{FillReview: &portal.RoastFillReview{MaxQty: 7, Message: "检查包材"}}}}}}
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error { c.Set("employee_id", int64(23)); return next(c) }
	})
	RegisterRoutes(e, Dependencies{CustomerFulfillment: svc, SharedProcessing: shared})
	for _, scope := range []string{"portal", "internal/149"} {
		for _, detail := range []string{"", "/91"} {
			path := "/api/customer-processing/" + scope + "/processing-requests" + detail + "?customer_id=149"
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"actual_output_g":3500`) || strings.Contains(rec.Body.String(), `"fill_review"`) != (scope == "internal/149") {
				t.Errorf("%s %d %s", path, rec.Code, rec.Body.String())
			}
		}
	}
}
