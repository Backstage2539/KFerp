package customerportal

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/labstack/echo/v4"
	"net/http"
	"net/http/httptest"
	fulfillment "orderapp/internal/application/customerfulfillment"
	app "orderapp/internal/application/customerportal"
	httpfulfillment "orderapp/internal/interfaces/http/customerfulfillment"
	portalhttp "orderapp/internal/interfaces/http/customerportal"
	"strings"
	"testing"
)

type batchCustomerScope struct{ upstreamCustomerScope }

func (s batchCustomerScope) InternalCustomerPortalOverview(ctx context.Context, id int64) (fulfillment.CustomerPortalOverview, error) {
	return s.CustomerPortalOverview(ctx, id)
}
func TestDynamicProcessingAcrossHTTPClients(t *testing.T) {
	pool, schema, c := seedDynamicBox(t, 0, 0)
	for _, q := range []string{"UPDATE %[1]s.customer_portal_profiles SET enabled=true WHERE customer_id=%[2]d", "INSERT INTO %[1]s.mini_users(id,openid) VALUES(850,'mini-box')", "INSERT INTO %[1]s.customer_portal_user_bindings(mini_user_id,customer_id,role,status) VALUES(850,%[2]d,'owner','approved')", "INSERT INTO %[1]s.mini_sessions(token,mini_user_id,current_customer_id,expire_at) VALUES('customer',850,%[2]d,now()+interval '1 day')"} {
		if _, err := pool.Exec(context.Background(), fmt.Sprintf(q, schema, c.CustomerID)); err != nil {
			t.Fatal(err)
		}
	}
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("employee_id", int64(9))
			c.Set("operator_employee", "test856")
			return next(c)
		}
	})
	svc := app.NewService(NewRepository(pool, schema), nil)
	portalhttp.RegisterRoutes(e, portalhttp.Dependencies{CustomerPortal: svc})
	httpfulfillment.RegisterRoutes(e, httpfulfillment.Dependencies{CustomerFulfillment: batchCustomerScope{upstreamCustomerScope{customer: c.CustomerID}}, SharedProcessing: svc})
	post := func(url, body string, dest any) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, url, strings.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.Header.Set(echo.HeaderAuthorization, "Bearer customer")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if dest == nil {
			if rec.Code < 400 || rec.Code >= 500 {
				t.Fatalf("%s unexpected permission result %d %s", url, rec.Code, rec.Body.String())
			}
			return
		}
		if rec.Code != 200 {
			t.Fatalf("%s %d %s", url, rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), dest); err != nil {
			t.Fatal(err)
		}
	}
	const mini = "/api/mini/processing-requests"
	const web = "/api/customer-processing/portal/processing-requests"
	internal := fmt.Sprintf("/api/customer-processing/internal/%d/processing-requests", c.CustomerID)
	var a, b app.ProcessingRequestPreview
	input := func(rev string) string {
		return fmt.Sprintf(`{"dynamic_processing":true,"work_order_type_id":%d,"type_version_id":%d,"product_id":%d,"bom_spec_id":%d,"qty":10,"idempotency_key":"dynamic-http","plan_revision":%q}`, c.WorkOrderTypeID, c.TypeVersionID, c.ProductID, c.BomSpecID, rev)
	}
	post(mini+"/preview", input(""), &a)
	post(web+"/preview", input(""), &b)
	if a.PricingQuote != nil || b.PricingQuote == nil || a.ProcessingPlan == nil || b.ProcessingPlan == nil || !a.CanSubmit || a.ProcessingPlan.PendingQty != 10 || a.ProcessingPlan.Revision != b.ProcessingPlan.Revision {
		t.Fatalf("inconsistent plan/permissions mini=%+v web=%+v", a.ProcessingPlan, b.ProcessingPlan)
	}
	var created app.ProcessingRequest
	post(mini, input(a.ProcessingPlan.Revision), &created)
	if created.ProcessingPlan == nil || created.PricingQuote != nil || created.Status != "awaiting_materials" || len(created.ProcessingPlan.Batches) != 0 {
		t.Fatal("missing or invalid waiting record")
	}
	closeBody := fmt.Sprintf(`{"pending_request_id":%d,"idempotency_key":"finish-http","close_pending":true,"manage_batches":true,"plan_revision":%q}`, created.ID, created.ProcessingPlan.Revision)
	post(mini, closeBody, nil)
	post(web, closeBody, nil)
	var closed app.ProcessingRequest
	post(internal, closeBody, &closed)
	if closed.Status != "cancelled" || closed.ProcessingPlan == nil || closed.ProcessingPlan.ClosedQty != 10 {
		t.Fatalf("employee close failed %+v", closed.ProcessingPlan)
	}
}
