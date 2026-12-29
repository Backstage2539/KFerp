package customerfulfillment

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"orderapp/internal/application/authz"
	app "orderapp/internal/application/customerfulfillment"
	portal "orderapp/internal/application/customerportal"
	"orderapp/internal/application/sales"
	"orderapp/internal/interfaces/http/support"

	"github.com/labstack/echo/v4"
)

type planningAuth struct {
	support.AuthzService
	actor authz.Actor
}

func (a *planningAuth) ActorByEmployeeID(context.Context, int64) (authz.Actor, error) {
	return a.actor, nil
}

type planningService struct {
	fakeSharedProcessingService
	lookupID  int64
	actionErr error
}

func (p *planningService) ProcessingPlanningCustomerID(_ context.Context, id int64) (int64, error) {
	p.lookupID = id
	if id != 88 {
		return 0, portal.ErrWorkOrderTypeUnavailable
	}
	return 149, nil
}

func (p *planningService) PreviewProcessingRequestForCustomer(ctx context.Context, cmd portal.CreateProcessingRequestCommand) (portal.ProcessingRequestPreview, error) {
	result, _ := p.fakeSharedProcessingService.PreviewProcessingRequestForCustomer(ctx, cmd)
	result.ProcessingPlan = &portal.ProcessingPlan{Revision: "checked", ReadyQty: 80, PendingQty: 100}
	result.Items[0].ProductName = "挂耳"
	result.Items[0].InventoryUnit = "盒"
	result.Items[0].SpecName = "十袋装"
	result.Items[0].MaterialSnapshot = "private"
	return result, p.actionErr
}

func (p *planningService) CreateProcessingRequestForCustomer(ctx context.Context, cmd portal.CreateProcessingRequestCommand) (portal.ProcessingRequest, error) {
	result, _ := p.fakeSharedProcessingService.CreateProcessingRequestForCustomer(ctx, cmd)
	result.PricingQuote = &sales.ProcessingQuote{TotalAmount: 117}
	result.Note = "private"
	result.ProcessingPlan = &portal.ProcessingPlan{PendingQty: 20}
	return result, p.actionErr
}

func planningRoutes(t *testing.T) (*planningAuth, *planningService, func(string, string, int) string) {
	t.Helper()
	a := &planningAuth{}
	s := &planningService{}
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("employee_id", int64(23))
			c.Set("operator_employee", "排产员")
			return next(c)
		}
	}, support.AuthorizationMiddleware(a))
	RegisterRoutes(e, Dependencies{Authz: a, CustomerFulfillment: &fakeCustomerFulfillmentService{customerOverviewResult: app.CustomerPortalOverview{CustomerID: 149, Capabilities: []string{"processing"}}}, SharedProcessing: s})
	return a, s, func(path, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		w := httptest.NewRecorder()
		e.ServeHTTP(w, req)
		if w.Code != want {
			t.Errorf("%s status=%d want %d: %s", path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
}

func TestProcessingOrderOnlyAtFulfillment(t *testing.T) {
	a, s, post := planningRoutes(t)
	a.actor.Permissions = []string{"customer_processing.submit", "stock.write"}
	for _, base := range []string{"/api/customer-processing/internal/149/processing-requests", "/api/customer-processing/portal/processing-requests"} {
		const body = `{"items":[{"product_id":943,"qty":80}],"customer_id":999,"production_planning":true,"manage_batches":true,"fulfillment_order":false}`
		post(base+"/preview", body, 200)
		post(base, body, 200)
		for _, cmd := range []portal.CreateProcessingRequestCommand{s.previewCmd, s.createCmd} {
			if cmd.CustomerID != 149 || !cmd.FulfillmentOrder || cmd.ProductionPlanning || cmd.ManageBatches {
				t.Fatalf("unexpected order command: %+v", cmd)
			}
		}
	}
}

func TestProcessingOrderCannotArrangeAtFulfillment(t *testing.T) {
	a, s, post := planningRoutes(t)
	a.actor.Permissions = []string{"customer_processing.submit", "stock.write", "production.run"}
	for _, base := range []string{"/api/customer-processing/internal/149/processing-requests", "/api/customer-processing/portal/processing-requests"} {
		post(base+"/preview", `{"pending_request_id":88}`, 403)
		post(base, `{"pending_request_id":88,"qty":80,"plan_revision":"checked","idempotency_key":"key","production_planning":true}`, 403)
	}
	if s.createCmd.CustomerID != 0 || s.previewCmd.CustomerID != 0 {
		t.Fatal("fulfillment sent schedule commands")
	}
	const closeBody = `{"pending_request_id":88,"close_pending":true,"plan_revision":"checked","idempotency_key":"close"}`
	post("/api/customer-processing/portal/processing-requests", closeBody, 403)
	post("/api/customer-processing/internal/149/processing-requests", closeBody, 200)
	if !s.createCmd.ClosePending || !s.createCmd.ManageBatches || s.createCmd.CustomerID != 149 {
		t.Fatalf("close command: %+v", s.createCmd)
	}
}

func TestProductionProcessingAuthorizesBeforeLookingUpOrder(t *testing.T) {
	a, s, post := planningRoutes(t)
	for _, actor := range []authz.Actor{
		{Permissions: []string{"stock.write", "orders.write", "production.read"}},
		{AccountType: support.AccountTypeChannelCustomer, Permissions: []string{"production.run"}},
	} {
		a.actor = actor
		post("/api/production/processing-requests/88/preview", "{}", 403)
		post("/api/production/processing-requests/88/arrange", "{}", 403)
	}
	if s.lookupID != 0 || s.previewCmd.CustomerID != 0 || s.createCmd.CustomerID != 0 {
		t.Fatal("queried private order before authorizing")
	}
}

func TestProductionProcessingUsesOrderIdentityAndSanitizesResponses(t *testing.T) {
	a, s, post := planningRoutes(t)
	a.actor.Permissions = []string{"production.run"}
	const base = "/api/production/processing-requests/88"
	post("/api/production/processing-requests/no-id/preview", "{}", 400)
	post("/api/production/processing-requests/999/preview", "{}", 404)
	post(base+"/preview?customer_id=200", "{}", 404)
	post(base+"/arrange", `{"qty":80,"idempotency_key":"key"}`, 400)
	post(base+"/arrange", `{"qty":80,"plan_revision":"checked"}`, 400)
	post(base+"/arrange", `{"qty":0,"plan_revision":"checked","idempotency_key":"key"}`, 400)
	if s.previewCmd.CustomerID != 0 || s.createCmd.CustomerID != 0 {
		t.Fatal("invalid action reached order processing")
	}
	check := func(cmd portal.CreateProcessingRequestCommand, body string) {
		t.Helper()
		if s.lookupID != 88 || cmd.CustomerID != 149 || cmd.PendingRequestID != 88 || !cmd.ManageBatches || cmd.ClosePending || !cmd.ProductionPlanning || cmd.FulfillmentOrder || cmd.CreatedBy != "排产员" {
			t.Fatalf("planning command: %+v", cmd)
		}
		if strings.Contains(body, "private") || strings.Contains(body, "pricing_quote") || !strings.Contains(body, "processing_plan") {
			t.Fatalf("planning payload: %s", body)
		}
	}
	preview := post(base+"/preview?customer_id=149", `{"pending_request_id":9,"customer_id":999,"qty":1}`, 200)
	check(s.previewCmd, preview)
	if s.previewCmd.Qty != 0 || !strings.Contains(preview, "挂耳") || !strings.Contains(preview, "十袋装") || !strings.Contains(preview, "checked") {
		t.Fatalf("preview=%s cmd=%+v", preview, s.previewCmd)
	}
	const arrange = `{"customer_id":999,"pending_request_id":9,"close_pending":true,"qty":80,"plan_revision":"checked","idempotency_key":"key"}`
	result := post(base+"/arrange", arrange, 200)
	check(s.createCmd, result)
	if s.createCmd.Qty != 80 || s.createCmd.PlanRevision != "checked" || s.createCmd.IdempotencyKey != "key" || !strings.Contains(result, "PJ-88") {
		t.Fatalf("arrange=%s cmd=%+v", result, s.createCmd)
	}
	s.actionErr = portal.ProcessingPricingConfigurationError{Reason: "private quote"}
	if strings.Contains(post(base+"/preview", "{}", 409), "private") {
		t.Fatal("pricing detail exposed")
	}
	s.actionErr = &portal.ProcessingMaterialsUnavailableError{}
	post(base+"/arrange", arrange, 409)
	s.actionErr = portal.ErrProcessingRequestIdempotency
	post(base+"/arrange", arrange, 409)
	s.actionErr = portal.ProcessingQuantityError("库存已变化，请重新核料")
	if !strings.Contains(post(base+"/arrange", arrange, 400), "库存已变化") {
		t.Fatal("operator cannot see how to resolve a changed quantity")
	}
	s.actionErr = errors.New("private internal data")
	if strings.Contains(post(base+"/preview", "{}", 400), "private") {
		t.Fatal("operator can read internal errors")
	}
}
