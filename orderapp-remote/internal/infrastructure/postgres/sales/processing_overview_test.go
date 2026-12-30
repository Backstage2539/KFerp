package sales

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/sales"
	saleshttp "orderapp/internal/interfaces/http/sales"
)

func TestProcessingOverviewAndRunsHTTP(t *testing.T) {
	pool, s, tpl := dynamicProcessingBillingFixture(t)
	ctx := context.Background()
	repo := NewRepository(pool, s)
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(sql, s, tpl.ID, tpl.CurrentVersionID)); err != nil {
			t.Fatal(err)
		}
	}
	exec(`
 ALTER TABLE %[1]s.processing_job_requests ADD COLUMN request_no text DEFAULT 'PJ-1', ADD COLUMN status text DEFAULT 'completed', ADD COLUMN created_at timestamptz DEFAULT now(), ADD COLUMN replaced_by_request_id bigint DEFAULT 0, ADD COLUMN dynamic_parent_id bigint DEFAULT 0;
 ALTER TABLE %[1]s.stock_entry_items ADD COLUMN material_id bigint;
 CREATE TABLE %[1]s.orders(id bigint, customer_id bigint, is_void boolean);
 CREATE TABLE %[1]s.order_items(id bigint,order_id bigint);
 CREATE TABLE %[1]s.order_purchase_processing(source_item_id bigint,customer_id bigint,order_id bigint,quote jsonb);
 CREATE TABLE %[1]s.order_purchase_processing_jobs(source_item_id bigint,work_order_id bigint,qualified_units bigint,completed boolean);
 UPDATE %[1]s.customers SET name='Coffee历史' WHERE id=20;
 INSERT INTO %[1]s.customers VALUES(21,'购豆客户'),(22,'无加工客户');
 INSERT INTO %[1]s.work_orders(id,work_order_no,product_name,status,completed_at,customer_id) VALUES
 (105,'WO105','挂耳','completed',now(),21),(106,'WO106','挂耳','running',null,21),(107,'WO107','未定价','completed',now(),19);
 INSERT INTO %[1]s.customer_processing_production_demands(customer_id,request_no,linked_work_order_id) VALUES(19,'PJ-OLD',107);
 INSERT INTO %[1]s.orders VALUES(301,21,false);
 INSERT INTO %[1]s.order_items VALUES(501,301);
 INSERT INTO %[1]s.order_purchase_processing VALUES(501,21,301,'{"template_version_id":%[3]d,"fee":9999,"route":{"operation_id":10,"drip_grams":10}}');
 INSERT INTO %[1]s.order_purchase_processing_jobs VALUES(501,105,5,true),(501,106,999,false);
 INSERT INTO %[1]s.customer_settlement_batches(id,customer_id,settlement_no,status) VALUES
 (201,20,'CP-1','paid'),(202,20,'CP-2','confirmed'),(203,20,'CPA-3','confirmed'),(204,20,'CP-4','reversed'),(205,20,'CPR-5','confirmed'),(206,20,'CPA-6','paid');
 INSERT INTO %[1]s.processing_billing_runs(id,customer_id,template_id,template_version_id,settlement_batch_id,run_kind,source_billing_run_id,status,total_amount) VALUES
 (301,20,%[2]d,%[3]d,201,'standard',0,'paid',100.05),(302,20,%[2]d,%[3]d,202,'standard',0,'confirmed',28.79),
 (303,20,%[2]d,%[3]d,203,'adjustment',302,'confirmed',-5),(304,20,%[2]d,%[3]d,204,'standard',0,'reversed',39),
 (305,20,%[2]d,%[3]d,205,'reversal',304,'confirmed',-39),(306,20,%[2]d,%[3]d,206,'adjustment',301,'paid',2.50);`)
	e := echo.New()
	saleshttp.RegisterRoutes(e, saleshttp.Dependencies{Sales: app.NewService(repo)})
	get := func(t *testing.T, path string, out any) {
		t.Helper()
		rr := httptest.NewRecorder()
		e.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/finance/customer-processing-billing/"+path, nil))
		if rr.Code != http.StatusOK || json.Unmarshal(rr.Body.Bytes(), out) != nil {
			t.Fatalf("%s: %d %s", path, rr.Code, rr.Body)
		}
	}
	t.Run("customers", func(t *testing.T) {
		type row struct {
			ID           int64  `json:"customer_id"`
			Name         string `json:"customer_name"`
			Pending      int64  `json:"pending_cents"`
			PendingCount int    `json:"pending_count"`
			ReviewCount  int    `json:"review_count"`
			Unpaid       int64  `json:"unpaid_cents"`
			UnpaidCount  int    `json:"unpaid_count"`
			Paid         int64  `json:"paid_cents"`
			PaidCount    int    `json:"paid_count"`
		}
		type page struct {
			Rows               []row
			Total, Page, Limit int
		}
		var p page
		get(t, "overview", &p)
		if p.Total != 3 || p.Page != 1 || p.Limit != 20 || len(p.Rows) != 3 {
			t.Fatalf("all customers: %+v", p)
		}
		want := map[int64]row{
			19: {ID: 19, Name: "加工客户", Pending: 8175, PendingCount: 1, ReviewCount: 1},
			20: {ID: 20, Name: "Coffee历史", Unpaid: 2379, UnpaidCount: 2, Paid: 10255, PaidCount: 2},
			21: {ID: 21, Name: "购豆客户", Pending: 600, PendingCount: 1},
		}
		for _, r := range p.Rows {
			if want[r.ID] != r {
				t.Errorf("wrong customer fee: %+v, want %+v", r, want[r.ID])
			}
		}
		get(t, "overview?keyword="+url.QueryEscape(" coffee "), &p)
		if p.Total != 1 || len(p.Rows) != 1 || p.Rows[0].ID != 20 {
			t.Fatalf("historical search %+v", p)
		}
		get(t, "overview?page=2&limit=1", &p)
		if p.Total != 3 || p.Page != 2 || p.Limit != 1 || len(p.Rows) != 1 {
			t.Fatalf("page %+v", p)
		}
		get(t, "overview?page=9&limit=1", &p)
		if p.Total != 3 || p.Rows == nil || len(p.Rows) != 0 {
			t.Fatalf("empty page %+v", p)
		}
	})
	t.Run("history", func(t *testing.T) {
		var p struct {
			Rows               []app.ProcessingBillingRun
			Total, Page, Limit int
		}
		get(t, "runs?customer_id=20&page=2&limit=2", &p)
		if p.Total != 6 || p.Limit != 2 || p.Page != 2 || len(p.Rows) != 2 || p.Rows[0].ID != 304 || p.Rows[1].ID != 303 {
			t.Fatalf("history page %+v", p)
		}
		get(t, "runs?customer_id=20&page=8&limit=2", &p)
		if p.Total != 6 || p.Rows == nil || len(p.Rows) != 0 {
			t.Fatalf("empty history page %+v", p)
		}
		get(t, "runs?customer_id=19&page=1", &p)
		if p.Total != 0 || len(p.Rows) != 0 {
			t.Fatalf("customer isolation %+v", p)
		}
	})
	t.Run("reprice, issue, pay and reverse", func(t *testing.T) {
		svc := app.NewService(repo)
		check := func(want app.ProcessingCustomerTotals) {
			t.Helper()
			var p app.ProcessingBillingPage[app.ProcessingCustomerTotals]
			get(t, "overview?keyword=19", &p)
			want.CustomerID, want.CustomerName = 19, "加工客户"
			want.ReviewCount = 1 // WO107 remains unpriced throughout the other job’s lifecycle.
			if p.Total != 1 || len(p.Rows) != 1 || p.Rows[0] != want {
				t.Fatalf("overview %+v, want %+v", p, want)
			}
		}
		cmd := app.RepriceProcessingCommand{CustomerID: 19, WorkOrderID: 100, Actor: "tester", Mode: "latest", Reason: "重新议价"}
		preview, err := svc.RepriceProcessing(ctx, cmd, false)
		if err != nil {
			t.Fatal(err)
		}
		check(app.ProcessingCustomerTotals{PendingCount: 1, PendingCents: 8175})
		cmd.PreviewHash = preview.PreviewHash
		if _, err = svc.RepriceProcessing(ctx, cmd, true); err != nil {
			t.Fatal(err)
		}
		check(app.ProcessingCustomerTotals{PendingCount: 1, PendingCents: 13125})
		bill, err := repo.PreviewProcessingBilling(ctx, app.PreviewProcessingBillingCommand{CustomerID: 19, TemplateID: tpl.ID, WorkOrderIDs: []int64{100}})
		if err != nil {
			t.Fatal(err)
		}
		confirmed, err := repo.ConfirmProcessingBilling(ctx, app.ConfirmProcessingBillingCommand{CustomerID: 19, WorkOrderIDs: []int64{100}, TemplateVersionID: bill.TemplateVersionID, Actor: "tester", PreviewHash: bill.PreviewHash})
		if err != nil {
			t.Fatal(err)
		}
		check(app.ProcessingCustomerTotals{UnpaidCount: 1, UnpaidCents: 13125})
		if _, err = repo.PayProcessingBilling(ctx, app.PayProcessingBillingCommand{BillingRunID: confirmed.BillingRunID, Actor: "tester"}); err != nil {
			t.Fatal(err)
		}
		check(app.ProcessingCustomerTotals{PaidCount: 1, PaidCents: 13125})
		if _, err = repo.ReverseProcessingBilling(ctx, app.ReverseProcessingBillingCommand{BillingRunID: confirmed.BillingRunID, Actor: "tester", Reason: "冲销"}); err != nil {
			t.Fatal(err)
		}
		check(app.ProcessingCustomerTotals{})
	})
}
