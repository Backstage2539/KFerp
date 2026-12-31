package sales

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	"orderapp/internal/application/authz"
	app "orderapp/internal/application/sales"
	saleshttp "orderapp/internal/interfaces/http/sales"
	"orderapp/internal/interfaces/http/support"
)

type processingListAuth struct {
	support.AuthzService
}

func (processingListAuth) ActorByEmployeeID(_ context.Context, id int64) (authz.Actor, error) {
	a := authz.Actor{EmployeeID: id, AccountType: "internal_employee", Permissions: []string{"orders.read", "stock.read"}}
	switch id {
	case 8:
		a.Permissions = []string{"orders.read"}
	case 9:
		a.Permissions = []string{"stock.read"}
	case 10:
		a.AccountType = support.AccountTypeChannelCustomer
	}
	return a, nil
}

func TestProcessingOrderListHTTP(t *testing.T) {
	r := seedOrderSearch(t)
	exec := func(sql string) {
		t.Helper()
		if _, err := r.pool.Exec(context.Background(), fmt.Sprintf(sql, r.schema)); err != nil {
			t.Fatal(err)
		}
	}
	exec(`
 UPDATE %[1]s.customers SET responsible_employee_id=7 WHERE id=501;
 INSERT INTO %[1]s.customers(id,name,responsible_employee_id,active) VALUES(502,'客户乙',8,true);
 INSERT INTO %[1]s.company_employees(id,name) VALUES(7,'一号同事'),(8,'二号同事');
 CREATE TABLE %[1]s.customer_portal_profiles(customer_id bigint PRIMARY KEY, enabled bool, capability_template_key text);
 CREATE TABLE %[1]s.customer_capability_templates(template_key text PRIMARY KEY, active bool, erp_permissions jsonb, erp_view_keys jsonb);
 INSERT INTO %[1]s.customer_portal_profiles VALUES(501,true,'processing_fulfillment'),(502,true,'custom');
 INSERT INTO %[1]s.customer_capability_templates VALUES('custom',true,'[]','["customerFulfillment"]');
 CREATE TABLE IF NOT EXISTS %[1]s.work_orders (id bigint primary key, customer_id bigint, status text);
 CREATE TABLE %[1]s.processing_job_requests(
 id bigint PRIMARY KEY,customer_id bigint,request_no text,created_at timestamptz,status text DEFAULT 'submitted',note text DEFAULT '避光',
 expected_completion_date date DEFAULT '2026-12-29',dynamic_parent_id bigint DEFAULT 0,replaced_by_request_id bigint DEFAULT 0,
 dynamic_plan jsonb,roast_batch jsonb,input_material_id bigint DEFAULT 0,input_qty_g bigint DEFAULT 0,target_product_id bigint DEFAULT 0,target_spec_g bigint DEFAULT 0,target_qty numeric DEFAULT 0,work_order_type_name text DEFAULT '');
 CREATE TABLE %[1]s.processing_job_request_items(
 id bigserial PRIMARY KEY,request_id bigint,line_no int DEFAULT 1,product_name text,spec_name text,inventory_unit text,spec_g bigint DEFAULT 0,target_qty numeric,
 status text DEFAULT 'submitted',linked_work_order_id bigint DEFAULT 0,material_snapshot_json jsonb DEFAULT '[]',operation_selection jsonb DEFAULT '[]');
 INSERT INTO %[1]s.processing_job_requests(id,customer_id,request_no,created_at) VALUES
 (41,501,'PJ-41','2026-12-24 19:00+00'),(42,502,'PJ-42','2026-12-27 09:00+08'),(43,501,'PJ-child','2026-12-28 09:00+08'),
 (44,501,'PJ-cancel','2026-12-29 09:00+08'),(45,501,'PJ-replaced','2026-12-30 09:00+08');
 UPDATE %[1]s.processing_job_requests SET dynamic_parent_id=41 WHERE id=43;
 UPDATE %[1]s.processing_job_requests SET replaced_by_request_id=41 WHERE id=45;
 UPDATE %[1]s.processing_job_requests SET status='cancelled' WHERE id=44;
 INSERT INTO %[1]s.processing_job_request_items(request_id,product_name,spec_name,inventory_unit,target_qty)
 VALUES(41,'卡蒂姆日晒','227g袋装','袋',20),(42,'深烘','1kg袋装','袋',9),(43,'中间物料','2kg','包',1),
 (44,'已取消商品','200g','袋',3),(45,'已替换商品','400g','袋',4);
 `)
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("employee_id", map[string]int64{"admin": 7, "staff": 7, "portal": 7, "limited": 7, "sales": 8, "stock": 9, "channel": 10}[c.Request().Header.Get("Test-Actor")])
			if c.Request().Header.Get("Test-Actor") == "limited" {
				c.Set("customer_fulfillment_order_scope_limited", true)
			}
			if c.Request().Header.Get("Test-Actor") == "admin" {
				c.Set("basic_auth_admin", true)
			}
			if c.Request().Header.Get("Test-Actor") == "portal" {
				c.Set("portal_customer_id", int64(501))
			}
			return next(c)
		}
	})
	saleshttp.RegisterRoutes(e, saleshttp.Dependencies{Sales: app.NewService(r), Authz: processingListAuth{}})
	type row struct {
		ID      int64  `json:"id"`
		Request int64  `json:"processing_request_id"`
		No      string `json:"order_no"`
		Kind    string `json:"order_type"`
		Summary string `json:"processing_product_summary"`
		Status  string `json:"processing_status"`
		Text    string `json:"production_text"`
		Void    bool   `json:"is_void"`
	}
	type page struct {
		Rows    []row
		Total   int
		Summary app.OrdersSummary
		HasNext bool `json:"has_next"`
	}
	get := func(actor, q string, code int) page {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/orders?"+q, nil)
		req.Header.Set("Test-Actor", actor)
		w := httptest.NewRecorder()
		e.ServeHTTP(w, req)
		var p page
		if w.Code != code || json.Unmarshal(w.Body.Bytes(), &p) != nil {
			t.Fatalf("%s %s: %d %.240s", actor, q, w.Code, w.Body.String())
		}
		return p
	}
	old := get("admin", "", 200)
	if old.Total != 4 {
		t.Fatalf("legacy sales: %+v", old.Summary)
	}
	mix := get("admin", "order_kind=all&limit=2&page=1", 200)
	if mix.Total != 6 || mix.Summary.Orders != 6 || mix.Summary.Customers != 2 || !mix.HasNext || len(mix.Rows) != 2 || mix.Rows[0].No != "PJ-42" || mix.Rows[1].No != "SO-E" {
		t.Fatalf("mixed page: %+v", mix)
	}
	if mix.Summary.TotalAmount != old.Summary.TotalAmount || mix.Summary.PaidAmount != old.Summary.PaidAmount || mix.Summary.PendingSettlementAmount != old.Summary.PendingSettlementAmount {
		t.Fatalf("changed sales totals: %+v", mix.Summary)
	}
	second := get("admin", "order_kind=all&limit=2&page=2", 200)
	if len(second.Rows) != 2 || second.Rows[0].No != "PJ-41" || second.Rows[1].No != "SO-C" {
		t.Fatalf("page 2: %+v", second)
	}
	pj := second.Rows[0]
	if pj.ID != 0 || pj.Request != 41 || pj.Kind != "代加工" || pj.Text != "" || pj.Status == "" || !strings.Contains(pj.Summary, "227g袋装") {
		t.Fatalf("processing row: %+v", pj)
	}
	for query, want := range map[string]int{
		"order_kind=processing": 2, "order_kind=sales": 4, "order_kind=processing&void=void": 2, "order_kind=processing&void=all": 4,
		"order_kind=processing&scope=mine": 1, "order_kind=processing&scope=fulfillment": 2, "order_kind=all&customer_id=501": 5,
		"order_kind=processing&from=2026-12-25&to=2026-12-25": 1, "order_kind=processing&q=PJ-41": 1,
		"order_kind=all&q=" + url.QueryEscape("卡蒂姆"): 1, "order_kind=processing&q=227g": 1, "order_kind=processing&q=" + url.QueryEscape("一号同事"): 1,
		"order_kind=all&order_id=41": 1, "order_kind=processing&ship_status_id=1": 0, "order_kind=processing&pay_status_id=1": 0,
		"order_kind=processing&processing_request_id=41&customer_id=502": 0,
		"order_kind=processing&processing_request_id=42&scope=mine":      0,
		"order_kind=processing&q=%25":                                    0,
	} {
		if p := get("admin", query, 200); p.Total != want || len(p.Rows) != want {
			t.Errorf("%s: %d/%d want %d", query, len(p.Rows), p.Total, want)
		}
	}
	if p := get("admin", "order_kind=processing&limit=2&page=9", 200); len(p.Rows) != 0 || p.Total != 2 || p.Summary.TotalAmount != "0.00" {
		t.Fatalf("empty page: %+v", p)
	}
	read := "order_kind=processing&customer_id=501&processing_request_id=41&void=all"
	detail := get("admin", read, 200)
	if len(detail.Rows) != 1 {
		t.Fatalf("read: %+v", detail)
	}
	text := detail.Rows[0].Text
	for _, field := range []string{"PJ-41", "客户甲", "2026-12-25", "2026-12-29", "卡蒂姆日晒", "227g袋装", "20", "袋", "避光"} {
		if !strings.Contains(text, field) {
			t.Errorf("production text missing %s: %q", field, text)
		}
	}
	if strings.Contains(text, "¥") || strings.Contains(text, "收件人") {
		t.Fatalf("sales data in production copy: %s", text)
	}
	exec(`UPDATE %[1]s.processing_job_requests SET note='更改后备注' WHERE id=41`)
	fresh := get("admin", read, 200)
	if !strings.Contains(fresh.Rows[0].Text, "更改后备注") {
		t.Fatalf("stale text: %+v", fresh)
	}
	for _, id := range []int{44, 45} {
		p := get("admin", fmt.Sprintf("order_kind=processing&processing_request_id=%d&void=all", id), 200)
		if len(p.Rows) != 1 || !p.Rows[0].Void || p.Rows[0].Text != "" {
			t.Fatalf("obsolete copy: %+v", p)
		}
	}
	if p := get("staff", read+"&scope=mine", 200); len(p.Rows) != 1 || p.Rows[0].Text == "" {
		t.Fatal("staff cannot copy assigned customer's order")
	}
	for _, actor := range []string{"portal", "no-access", "sales", "stock", "channel", "limited"} {
		if p := get(actor, "order_kind=all", 200); p.Total != 4 {
			t.Fatalf("scope leak %+v", p)
		}
		get(actor, read, 403)
	}
	for _, q := range []string{"order_kind=processing&processing_request_id=x", "order_kind=processing&processing_request_id=0", "order_kind=all&processing_request_id=41", "order_kind=bogus"} {
		get("admin", q, 400)
	}
	exec(`UPDATE %[1]s.customers SET responsible_employee_id=8 WHERE id=501`)
	if p := get("staff", read+"&scope=mine", 200); len(p.Rows) != 0 {
		t.Fatal("stale employee scope after reassignment")
	}
	exec(`UPDATE %[1]s.customer_capability_templates SET active=false WHERE template_key='custom';
	UPDATE %[1]s.customer_portal_profiles SET enabled=false WHERE customer_id=501`)
	if p := get("staff", "order_kind=processing&void=all", 200); p.Total != 0 {
		t.Fatal("disabled profiles or templates still visible")
	}
}
