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
	testProcessingHTTP(t, 0)
}
func TestFulfillmentPlanningHTTP(t *testing.T) {
	testProcessingHTTP(t, 1250)
}
func testProcessingHTTP(t *testing.T, beans int64) {
	pool, schema, c := seedDynamicBox(t, 0, beans)
	for _, q := range []string{"UPDATE %[1]s.customer_portal_profiles SET enabled=true WHERE customer_id=%[2]d", "INSERT INTO %[1]s.mini_users(id,openid) VALUES(850,'mini-box')", "INSERT INTO %[1]s.customer_portal_user_bindings(mini_user_id,customer_id,role,status) VALUES(850,%[2]d,'owner','approved')", "INSERT INTO %[1]s.mini_sessions(token,mini_user_id,current_customer_id,expire_at) VALUES('customer',850,%[2]d,now()+interval '1 day')"} {
		if _, err := pool.Exec(context.Background(), fmt.Sprintf(q, schema, c.CustomerID)); err != nil {
			t.Fatal(err)
		}
	}
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("employee_id", int64(9))
			c.Set("basic_auth_admin", true)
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
	if a.PricingQuote != nil || b.PricingQuote == nil || a.ProcessingPlan == nil || b.ProcessingPlan == nil || !a.CanSubmit || !b.CanSubmit || b.ProcessingPlan.Revision == "" {
		t.Fatalf("inconsistent plan/permissions mini=%+v web=%+v", a.ProcessingPlan, b.ProcessingPlan)
	}
	var created app.ProcessingRequest
	if beans > 0 {
		post(internal, input(b.ProcessingPlan.Revision), &created)
		if created.ProcessingPlan == nil || len(created.ProcessingPlan.Batches) != 0 || created.ProcessingPlan.PendingQty != 10 || created.Status != "awaiting_schedule" {
			t.Fatalf("齐料履约下单应全量待安排，得到 %s %v", created.Status, created.ProcessingPlan != nil && len(created.ProcessingPlan.Batches) > 0)
		}
		count := func(table string) int {
			var n int
			if e := pool.QueryRow(context.Background(), "SELECT count(*) FROM "+schema+"."+table).Scan(&n); e != nil {
				t.Fatal(e)
			}
			return n
		}
		for _, table := range []string{"customer_processing_material_reservations", "customer_processing_production_demands", "production_plans", "work_orders"} {
			if n := count(table); n != 0 {
				t.Fatalf("unexpected %s = %d", table, n)
			}
		}
		pending := fmt.Sprintf(`{"pending_request_id":%d,"manage_batches":true,"production_planning":true}`, created.ID)
		post(internal+"/preview", pending, nil)
		endpoint := fmt.Sprintf("/api/production/processing-requests/%d", created.ID)
		var check app.ProcessingRequestPreview
		post(endpoint+"/preview", "{}", &check)
		if !check.CanSubmit || check.ProcessingPlan == nil || check.ProcessingPlan.ReadyQty != 10 || check.PricingQuote != nil {
			t.Fatal("planner did not get a safe material check")
		}
		confirm := fmt.Sprintf(`{"qty":6,"plan_revision":%q,"idempotency_key":"plan-6"}`, check.ProcessingPlan.Revision)
		post(internal, strings.Replace(pending, "}", ","+confirm[1:], 1), nil)
		if count("customer_processing_material_reservations") != 0 {
			t.Fatal("preview or forged submit held stock")
		}
		var res app.ProcessingRequest
		post(endpoint+"/arrange", confirm, &res)
		post(endpoint+"/arrange", confirm, &res)
		if res.ProcessingPlan == nil || len(res.ProcessingPlan.Batches) != 1 || res.ProcessingPlan.PendingQty != 4 || count("customer_processing_production_demands") != 1 {
			t.Fatal("partial allocation or idempotency failed")
		}
		post(endpoint+"/arrange", strings.Replace(confirm, "plan-6", "retry-6", 1), nil)
		return
	}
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
