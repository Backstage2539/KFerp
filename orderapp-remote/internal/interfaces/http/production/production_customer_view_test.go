package production

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/production"
	pg "orderapp/internal/infrastructure/postgres/production"
)

func TestProductionCustomerViewDetails(t *testing.T) {
	repo := &workOrderAPIRepo{
		productionPlan: app.ProductionPlanDetail{ID: 1, Status: "draft", DraftToken: "global", Items: []app.ProductionPlanItem{
			{ID: 1, CustomerID: 51, ProductName: "mine"},
			{ID: 2, CustomerID: 52, ProductName: "foreign"},
		}, MaterialSummary: []app.MaterialNeed{{Name: "foreign material"}}},
		rows: []app.WorkOrderRow{{ID: 2, CustomerID: 52, ProductName: "foreign", RelatedOrders: []app.ProductionDemandOrder{{CustomerID: 51, OrderNo: "other-order"}, {CustomerID: 52, OrderNo: "customer-order"}}}},
	}
	e := echo.New()
	svc := app.NewService(repo)
	registerProductionPlanAPI(e, svc)
	registerWorkOrderAPI(e, svc)
	for _, tc := range []struct {
		path string
		code int
		want string
	}{
		{"/api/production-plans/1?customer_id=51", 200, "mine"},
		{"/api/production-plans/1?customer_id=53", 404, ""},
		{"/api/production-plans/1", 200, "foreign"},
		{"/api/produce/work-orders/2?customer_id=51", 404, ""},
		{"/api/produce/work-orders/2?customer_id=52", 200, "foreign"},
		{"/api/produce/work-orders?customer_id=0", 400, ""},
		{"/api/produce/job-cards?customer_id=bad", 400, ""},
	} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		body := rec.Body.String()
		if strings.Contains(body, "other-order") || rec.Code != tc.code || !strings.Contains(body, tc.want) || (tc.want != "foreign" && (strings.Contains(body, "foreign") || strings.Contains(body, "global"))) {
			t.Errorf("%s: status %d, body %.250s", tc.path, rec.Code, body)
		}
	}
}

func TestProductionCustomerViewAPI(t *testing.T) {
	pool, schema := newProductionFlowTestDB(t)
	ctx := context.Background()
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf(`
 INSERT INTO %[1]s.production_plans(id,plan_no) VALUES(1,'mine'),(2,'mixed'),(3,'foreign');
 INSERT INTO %[1]s.production_plan_items(production_plan_id,customer_id,product_name) VALUES(1,51,'mine'),(2,51,'mine'),(2,52,'foreign'),(3,52,'foreign');
 INSERT INTO %[1]s.work_orders(id,work_order_no,customer_id,running_item_id,product_id,product_name,status,production_plan_id) VALUES(1,'WO-mine',51,11,10,'mine','released',1),(2,'WO-foreign',52,12,20,'foreign','released',2),(3,'WO-factory',0,13,30,'factory','released',2);
 UPDATE %[1]s.work_orders SET batch_id='shared',related_orders_snapshot_json='[{"customer_id":51,"order_no":"mine"},{"customer_id":52,"order_no":"foreign"}]' WHERE id=1;
 INSERT INTO %[1]s.produce_running_items(id,batch_id,product_id,product_name,spec_g,need_g)
 SELECT running_item_id,work_order_no,product_id,product_name,227,1000 FROM %[1]s.work_orders;
 INSERT INTO %[1]s.job_cards(work_order_id,operation,workstation,status) SELECT id,'包装','包装台','pending' FROM %[1]s.work_orders;
 INSERT INTO %[1]s.quality_inspections(work_order_id,scope,reference_type,reference_no,item_name) SELECT id,'work_order','work_order',work_order_no,product_name FROM %[1]s.work_orders;
 INSERT INTO %[1]s.material_batches(batch_code,material_id,owner_customer_id) VALUES('M-mine',1,51),('M-foreign',2,52);
 INSERT INTO %[1]s.stock_batches(batch_code,item_type,owner_customer_id) VALUES('F-mine','finished_product',51),('F-foreign','finished_product',52);
 INSERT INTO %[1]s.quality_inspections(scope,reference_no) VALUES('finished_batch','F-mine'),('finished_batch','F-foreign'),('raw_material','M-mine'),('raw_material','M-foreign');
 INSERT INTO %[1]s.production_logs(running_item_id,product_id,product_name) SELECT running_item_id,product_id,product_name FROM %[1]s.work_orders;
 INSERT INTO %[1]s.production_batch_costs(running_item_id,product_name) SELECT running_item_id,product_name FROM %[1]s.work_orders;
 UPDATE %[1]s.production_batch_costs SET batch_id='shared',total_cost=999888 WHERE running_item_id=12;
 `, schema))
	e := newProductionFlowTestEcho(pool, schema)
	svc := app.NewService(pg.NewRepository(pool, schema))
	registerProductionWorkstationAPI(e, svc)
	registerProductionLogPages(e, svc)
	registerProductionScheduleAPI(e, svc)
	for _, tc := range []struct{ path, want string }{
		{"/api/production-plans?customer_id=51&limit=1", `"partial_view":true`},
		{"/api/production-trace/analytics?customer_id=51&batch_id=shared", "WO-mine"},
		{"/api/produce/quality-inspections?customer_id=51&scope=raw_material", "M-mine"},
		{"/api/produce/quality-inspections?customer_id=51&scope=finished_batch", "F-mine"},
		{"/api/produce/work-orders?customer_id=51&production_plan_id=2", `"rows":[]`},
	} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		body := rec.Body.String()
		if rec.Code != 200 || !strings.Contains(body, tc.want) || strings.Contains(body, "foreign") || strings.Contains(body, "999888") {
			t.Errorf("%s: status %d, body %.500s", tc.path, rec.Code, body)
		}
	}
	for _, path := range []string{"/api/produce/running", "/api/production-plans", "/api/produce/work-orders", "/api/produce/job-cards", "/api/produce/quality-inspections", "/api/produce/logs", "/api/production/workstation-overview", "/api/produce/costs", "/api/production-trace/analytics"} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+"?customer_id=51&limit=1", nil))
			body := rec.Body.String()
			if rec.Code != 200 || (!strings.Contains(body, "mine") && !strings.Contains(body, "mixed")) || strings.Contains(body, "foreign") || strings.Contains(body, "WO-factory") || (path == "/api/produce/logs" && !strings.Contains(body, `"total":1`)) {
				t.Errorf("status %d, body %.380s", rec.Code, body)
			}
		})
	}
}
