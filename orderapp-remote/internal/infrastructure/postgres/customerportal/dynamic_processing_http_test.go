package customerportal

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"net/http"
	"net/http/httptest"
	fulfillment "orderapp/internal/application/customerfulfillment"
	app "orderapp/internal/application/customerportal"
	salesapp "orderapp/internal/application/sales"
	salespg "orderapp/internal/infrastructure/postgres/sales"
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
func processingHTTPPost(t *testing.T, pool *pgxpool.Pool, schema string, customer int64) func(*testing.T, string, string, any) {
	t.Helper()
	for _, q := range []string{"UPDATE %[1]s.customer_portal_profiles SET enabled=true WHERE customer_id=%[2]d", "INSERT INTO %[1]s.mini_users(id,openid) VALUES(850,'mini-box')", "INSERT INTO %[1]s.customer_portal_user_bindings(mini_user_id,customer_id,role,status) VALUES(850,%[2]d,'owner','approved')", "INSERT INTO %[1]s.mini_sessions(token,mini_user_id,current_customer_id,expire_at) VALUES('customer',850,%[2]d,now()+interval '1 day')"} {
		if _, err := pool.Exec(context.Background(), fmt.Sprintf(q, schema, customer)); err != nil {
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
	httpfulfillment.RegisterRoutes(e, httpfulfillment.Dependencies{CustomerFulfillment: batchCustomerScope{upstreamCustomerScope{customer: customer}}, SharedProcessing: svc})
	return func(t *testing.T, url, body string, dest any) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, url, strings.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.Header.Set(echo.HeaderAuthorization, "Bearer customer")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if dest == nil {
			if rec.Code < 400 || rec.Code >= 500 {
				t.Fatalf("%s expected client error, got %d %s", url, rec.Code, rec.Body.String())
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
}

func testProcessingHTTP(t *testing.T, beans int64) {
	pool, schema, c := seedDynamicBox(t, 0, beans)
	post := processingHTTPPost(t, pool, schema, c.CustomerID)
	const mini = "/api/mini/processing-requests"
	const web = "/api/customer-processing/portal/processing-requests"
	internal := fmt.Sprintf("/api/customer-processing/internal/%d/processing-requests", c.CustomerID)
	var a, b app.ProcessingRequestPreview
	input := func(rev string) string {
		return fmt.Sprintf(`{"dynamic_processing":true,"work_order_type_id":%d,"type_version_id":%d,"product_id":%d,"bom_spec_id":%d,"qty":10,"idempotency_key":"dynamic-http","plan_revision":%q}`, c.WorkOrderTypeID, c.TypeVersionID, c.ProductID, c.BomSpecID, rev)
	}
	post(t, mini+"/preview", input(""), &a)
	post(t, web+"/preview", input(""), &b)
	if a.PricingQuote != nil || b.PricingQuote == nil || a.ProcessingPlan == nil || b.ProcessingPlan == nil || !a.CanSubmit || !b.CanSubmit || b.ProcessingPlan.Revision == "" {
		t.Fatalf("inconsistent plan/permissions mini=%+v web=%+v", a.ProcessingPlan, b.ProcessingPlan)
	}
	var created app.ProcessingRequest
	if beans > 0 {
		post(t, internal, input(b.ProcessingPlan.Revision), &created)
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
		post(t, internal+"/preview", pending, nil)
		endpoint := fmt.Sprintf("/api/production/processing-requests/%d", created.ID)
		var check app.ProcessingRequestPreview
		post(t, endpoint+"/preview", "{}", &check)
		if !check.CanSubmit || check.ProcessingPlan == nil || check.ProcessingPlan.ReadyQty != 10 || check.PricingQuote != nil {
			t.Fatal("planner did not get a safe material check")
		}
		confirm := fmt.Sprintf(`{"qty":6,"plan_revision":%q,"idempotency_key":"plan-6"}`, check.ProcessingPlan.Revision)
		post(t, internal, strings.Replace(pending, "}", ","+confirm[1:], 1), nil)
		if count("customer_processing_material_reservations") != 0 {
			t.Fatal("preview or forged submit held stock")
		}
		var res app.ProcessingRequest
		post(t, endpoint+"/arrange", confirm, &res)
		post(t, endpoint+"/arrange", confirm, &res)
		if res.ProcessingPlan == nil || len(res.ProcessingPlan.Batches) != 1 || res.ProcessingPlan.PendingQty != 4 || count("customer_processing_production_demands") != 1 {
			t.Fatal("partial allocation or idempotency failed")
		}
		post(t, endpoint+"/arrange", strings.Replace(confirm, "plan-6", "retry-6", 1), nil)
		return
	}
	post(t, mini, input(a.ProcessingPlan.Revision), &created)
	if created.ProcessingPlan == nil || created.PricingQuote != nil || created.Status != "awaiting_materials" || len(created.ProcessingPlan.Batches) != 0 {
		t.Fatal("missing or invalid waiting record")
	}
	closeBody := fmt.Sprintf(`{"pending_request_id":%d,"idempotency_key":"finish-http","close_pending":true,"manage_batches":true,"plan_revision":%q}`, created.ID, created.ProcessingPlan.Revision)
	post(t, mini, closeBody, nil)
	post(t, web, closeBody, nil)
	var closed app.ProcessingRequest
	post(t, internal, closeBody, &closed)
	if closed.Status != "cancelled" || closed.ProcessingPlan == nil || closed.ProcessingPlan.ClosedQty != 10 {
		t.Fatalf("employee close failed %+v", closed.ProcessingPlan)
	}
}

func TestFulfillmentRoastedBagsWithBoxPricingHTTP(t *testing.T) {
	pool, schema, c := seedDynamicBox(t, 0, 10000)
	ctx := context.Background()
	// The same packaging operation is used for roasted bean bags and drip cartons.
	_, err := pool.Exec(ctx, fmt.Sprintf(`
 UPDATE %[1]s.customer_portal_profiles SET capability_template_key='processing_fulfillment';
 WITH op AS (INSERT INTO %[1]s.manufacturing_operations(name,code) VALUES('色选','SORT') RETURNING id)
 INSERT INTO %[1]s.process_route_operations(route_id,operation,operation_id,seq)
 SELECT r.id,'色选',op.id,2 FROM %[1]s.process_routes r CROSS JOIN op WHERE r.name='咖啡烘焙';
 UPDATE %[1]s.outsource_template_rules SET pricing_json=jsonb_set(pricing_json,'{operation_id}',
 (SELECT to_jsonb(id) FROM %[1]s.manufacturing_operations WHERE name='熟豆分装')),fee_type='packaging'
 WHERE version_id=819 AND name IN ('仅装盒','组合');
 UPDATE %[1]s.production_bom_version_items i SET qty_per_unit=0.230
 FROM %[1]s.production_bom_version_variants v, %[1]s.materials m
 WHERE v.id=i.variant_id AND i.material_id=m.id AND m.is_semi_finished AND v.bom_spec_id=(SELECT id FROM %[1]s.production_bom_specs WHERE spec_key='bag-227');
 UPDATE %[1]s.production_bom_version_items SET material_loss_rate=.2 WHERE version_id IN
 (SELECT bom_version_id FROM %[1]s.production_bom_output_bindings b JOIN %[1]s.materials m ON b.output_id=m.id WHERE b.output_type='material' AND m.name='咖啡烘焙');`, schema))
	if err != nil {
		t.Fatal(err)
	}
	var product app.ProcessingWorkOrderType
	if err = pool.QueryRow(ctx, "SELECT draft FROM "+schema+".processing_work_order_types WHERE draft->>'spec_name'='227g'").Scan(&product); err != nil {
		t.Fatal(err)
	}
	post := processingHTTPPost(t, pool, schema, c.CustomerID)
	path := fmt.Sprintf("/api/customer-processing/internal/%d/processing-requests", c.CustomerID)
	input := func(extra string) string {
		return fmt.Sprintf(`{"product_id":%d,"bom_spec_id":%d,"work_order_type_id":%d,"type_version_id":%d,%s}`, product.ProductID, product.BomSpecID, product.ID, product.VersionID, extra)
	}
	check := func(t *testing.T, p app.ProcessingRequestPreview, kg float64) {
		t.Helper()
		q := p.PricingQuote
		if !p.CanSubmit || len(p.Items) != 1 || p.Items[0].BomSpecID != product.BomSpecID || p.Items[0].Qty != 20 || p.Items[0].InventoryUnit != "袋" || q == nil || len(q.Lines) != 1 || q.Lines[0].FeeName != "烘焙" || q.Lines[0].BaseQuantity != kg || q.TotalAmount != kg*15 {
			t.Fatalf("can_submit=%v quote=%+v", p.CanSubmit, q)
		}
	}
	// Read the exact request snapshot back through the employee order list.
	checkList := func(t *testing.T, order app.ProcessingRequest, green string) {
		t.Helper()
		res, err := salespg.NewRepository(pool, schema).ListOrders(ctx, salesapp.OrderListQuery{
			OrderKind: "processing", ProcessingRequestID: order.ID, CustomerID: c.CustomerID, Limit: 1,
		})
		if err != nil || len(res.Rows) != 1 {
			t.Fatalf("processing list: rows=%d err=%v", len(res.Rows), err)
		}
		row := res.Rows[0]
		t.Log(row.ProductionText)
		if row.ID != 0 || row.ProcessingRequestID != order.ID || row.OrderNo != order.RequestNo || row.OrderType != "代加工" {
			t.Fatal(row)
		}
		for _, want := range []string{order.RequestNo, "227g", "20袋", green, "烘焙", "分装"} {
			if !strings.Contains(row.ProductionText, want) {
				t.Errorf("missing %q in %s", want, row.ProductionText)
			}
		}
	}
	t.Run("target", func(t *testing.T) {
		var p app.ProcessingRequestPreview
		post(t, path+"/preview", input(`"qty":20`), nil)
		post(t, path+"/preview", input(`"qty":20,"dynamic_processing":true`), &p)
		check(t, p, 5.75)
		if p.ProcessingPlan == nil || p.ProcessingPlan.Revision == "" {
			t.Fatal("missing target revision")
		}
		var order app.ProcessingRequest
		post(t, path, input(fmt.Sprintf(`"qty":20,"dynamic_processing":true,"plan_revision":%q,"idempotency_key":"target-bags"`, p.ProcessingPlan.Revision)), &order)
		if order.ID == 0 || order.ProcessingPlan == nil || order.ProcessingPlan.PendingQty != 20 || order.ProcessingPlan.FixedBatch {
			t.Fatalf("expected 20 pending bags, got %+v", order.ProcessingPlan)
		}
		checkList(t, order, "5.75kg")
	})
	t.Run("batch", func(t *testing.T) {
		var menu, p app.ProcessingRequestPreview
		post(t, path+"/preview", input(`"roast_batch":{}`), &menu)
		if menu.RoastBatch == nil || len(menu.RoastBatch.CapacityG) == 0 || menu.CanSubmit {
			t.Fatalf("missing batch options: %+v", menu.RoastBatch)
		}
		batch := func(rev string) string {
			return input(fmt.Sprintf(`"roast_batch":{"custom":true,"input_g":6000,"lines":[{"work_order_type_id":%d,"qty":20}],"revision":%q},"idempotency_key":"roast-bags"`, product.ID, rev))
		}
		post(t, path+"/preview", batch(""), &p)
		check(t, p, 6)
		if p.RoastBatch == nil || p.RoastBatch.Revision == "" || p.PricingQuote.DynamicProcessing {
			t.Fatal("missing fixed batch revision or wrong quote type")
		}
		// A real price publication between preview and submit must invalidate this batch.
		_, err := pool.Exec(ctx, fmt.Sprintf(`
 INSERT INTO %[1]s.outsource_template_versions(id,template_id,version_no,status) VALUES(820,819,2,'published');
 INSERT INTO %[1]s.outsource_template_rules(version_id,fee_type,name,basis,unit_price,pricing_json,sort_order)
 SELECT 820,fee_type,name,basis,unit_price,pricing_json,sort_order FROM %[1]s.outsource_template_rules WHERE version_id=819`, schema))
		if err != nil {
			t.Fatal(err)
		}
		post(t, path, batch(p.RoastBatch.Revision), nil)
		var fresh app.ProcessingRequestPreview
		post(t, path+"/preview", batch(""), &fresh)
		check(t, fresh, 6)
		if fresh.PricingQuote.TemplateVersionID != 820 || fresh.RoastBatch == nil || fresh.RoastBatch.Revision == p.RoastBatch.Revision {
			t.Fatal("new price version did not refresh the batch revision")
		}
		var order app.ProcessingRequest
		post(t, path, batch(fresh.RoastBatch.Revision), &order)
		if order.ID == 0 || order.ProcessingPlan == nil || !order.ProcessingPlan.FixedBatch {
			t.Fatalf("expected fixed batch, got %+v", order.ProcessingPlan)
		}
		checkList(t, order, "6kg")
	})
}
