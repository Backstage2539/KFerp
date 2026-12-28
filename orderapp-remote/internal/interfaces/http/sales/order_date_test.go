package sales

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	authzapp "orderapp/internal/application/authz"
	app "orderapp/internal/application/sales"
	"orderapp/internal/infrastructure/postgres/orderreview"
	salespg "orderapp/internal/infrastructure/postgres/sales"
	"orderapp/internal/interfaces/http/support"
)

func TestOrderDateOnlyAfterShipping(t *testing.T) {
	ctx := context.Background()
	pool, schema := newOrderAPITestDB(t)
	seedOrderAPITestData(t, ctx, pool, schema)
	seedOrderAPIBOMSpecIdentity(t, ctx, pool, schema)
	exec := func(sql string) {
		t.Helper()
		mustExecOrderAPITestSQL(t, ctx, pool, fmt.Sprintf(sql, schema))
	}
	exec(`
 ALTER TABLE %[1]s.orders ADD COLUMN fulfillment_mode text DEFAULT '', ADD COLUMN confirmation_required boolean DEFAULT false,
 ADD COLUMN confirmation_status text DEFAULT 'accepted', ADD COLUMN confirmation_pending jsonb,
 ADD COLUMN resolution_status text DEFAULT 'open', ADD COLUMN fulfillment_paused boolean DEFAULT false;
 ALTER TABLE %[1]s.order_items ADD COLUMN IF NOT EXISTS material_source_mode text DEFAULT 'factory', ADD COLUMN IF NOT EXISTS customer_product_reference_id bigint DEFAULT 0;
 CREATE TABLE IF NOT EXISTS %[1]s.production_plan_items(production_plan_id bigint,order_nos text);
 CREATE TABLE IF NOT EXISTS %[1]s.production_plans(id bigint,status text);
 CREATE TABLE IF NOT EXISTS %[1]s.work_orders(order_nos text,status text);
 CREATE TABLE IF NOT EXISTS %[1]s.produce_running_items(order_nos text);
 CREATE TABLE IF NOT EXISTS %[1]s.produce_batch_order_items(batch_id bigint,order_id bigint);
 CREATE TABLE IF NOT EXISTS %[1]s.produce_batches(batch_id bigint,status text);
 CREATE TABLE %[1]s.order_edit_followups(id bigint,order_id bigint,summary text,actor text,created_at timestamptz,resolved_at timestamptz);
 CREATE TABLE %[1]s.finance_monthly_reports(month text PRIMARY KEY,status text);
 CREATE TABLE %[1]s.shipping_return_rows(selected_order_id bigint,status text,payload jsonb);
 CREATE TABLE %[1]s.sales_order_documents(order_id bigint,is_latest bool);
 CREATE TABLE %[1]s.combined_delivery_note_documents(order_ids jsonb,is_latest bool);
 INSERT INTO %[1]s.ship_statuses(id,name) VALUES(3,'已发货');
 INSERT INTO %[1]s.orders(id,customer_id,order_no,document_date,order_date,portal_service_code,fulfillment_mode,ship_status_id,ship_tracking_no,receiver_address,payment_method,payment_shipping_amount,payment_goods_amount,grand_total)
 VALUES(31,3,'SO-TEST-31','2026-12-28','2026-11-29','direct_ship','stock',3,'EXP1','原地址','现金',2,80,82);
 INSERT INTO %[1]s.orders(id,customer_id,order_no,order_date) VALUES(32,3,'SO-OLD-32','2026-11-03');
 INSERT INTO %[1]s.order_items(order_id,line_no,product_id,bom_spec_id,bom_variant_id,item_name,qty,unit,spec,line_total) VALUES(31,1,7,9002,9102,'历史库存',9,'件','454g',80);
 INSERT INTO %[1]s.order_stock_deductions(order_id,product_id,bom_spec_id,bom_variant_id,batch_code,deducted_units) VALUES(31,7,9002,9102,'STOCK-A',9);
 INSERT INTO %[1]s.order_shipping_trackings(order_id,tracking_no,source) VALUES(31,'EXP1','shipping_return');
 INSERT INTO %[1]s.shipping_return_rows VALUES(31,'applied','{"tracking_no":"EXP1","time":"2026-11-30 17:30:00","pickup_time":"2026-12-03","actual_cents":1130}'),(31,'pending','{"time":"2026-08-02"}');
 INSERT INTO %[1]s.sales_order_documents VALUES(31,true),(32,true);
 INSERT INTO %[1]s.combined_delivery_note_documents VALUES('[31,32]',true),('[32]',true);
 `)
	if err := orderreview.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	revision := func(id int64) string {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		v, err := salespg.CurrentOrderEditRevisionTx(ctx, tx, schema, id)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	auth := &orderAPIAuthzService{actor: authzapp.Actor{Permissions: []string{"orders.write"}}}
	employeeID := int64(5)
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("employee_id", employeeID)
			c.Set("operator_employee", "测试员")
			return next(c)
		}
	})
	e.Use(support.OperationLogMiddleware(pool, schema))
	registerOrderAPI(e, app.NewService(salespg.NewRepository(pool, schema)), nil, auth)
	request := func(id int64, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/orders/%d/order-date", id), strings.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		e.ServeHTTP(rec, req)
		return rec
	}
	post := func(id int64, body string, want int, msg string) string {
		t.Helper()
		rec := request(id, body)
		if rec.Code != want || !strings.Contains(rec.Body.String(), msg) {
			t.Fatalf("want %d %q got %d %s", want, msg, rec.Code, rec.Body.String())
		}
		var result struct {
			EditRevision string `json:"edit_revision"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.EditRevision
	}
	body := func(date, rev string) string {
		return fmt.Sprintf(`{"order_date":%q,"edit_revision":%q}`, date, rev)
	}
	readDetail := func(date string) string {
		t.Helper()
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/orders/31/detail?lightweight=1", nil))
		var detail struct {
			EditData struct {
				Revision     string `json:"edit_revision"`
				OrderDate    string `json:"order_date"`
				DocumentDate string `json:"document_date"`
				Mode         string `json:"fulfillment_mode"`
				ShipStatus   string `json:"ship_status_id"`
				Tracking     string `json:"ship_tracking_no"`
			} `json:"edit_data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil || rec.Code != 200 {
			t.Fatalf("lightweight detail %d: %s %v", rec.Code, rec.Body.String(), err)
		}
		d := detail.EditData
		if d.Revision == "" || d.OrderDate != date || d.DocumentDate != "2026-12-28" || d.Mode != "stock" || d.ShipStatus != "3" || d.Tracking != "EXP1" {
			t.Fatalf("unexpected detail: %+v", d)
		}
		return d.Revision
	}
	old := readDetail("2026-11-29")
	valid := body("2026-11-26", old)
	next := post(31, valid, 200, `"order_date":"2026-11-26"`)
	if next == old || next != readDetail("2026-11-26") {
		t.Fatalf("new revision %q", next)
	}
	post(31, valid, 409, "已被其他操作修改")
	post(31, body("2026-12-01", next), 409, "晚于快递下单日")
	post(31, body("2026-11-26", next), 409, "未变化")
	for _, bad := range []string{body("2026-02-29", next), body("0000-01-01", next), body("2026-11-27", ""), valid + "{}", `{"order_date":"2026-11-27","edit_revision":"x","document_date":"2026-11-27"}`} {
		post(31, bad, 400, "error")
	}
	auth.actor.Permissions = []string{"orders.read"}
	post(31, valid, 403, "error")
	auth.actor.Permissions = []string{"orders.write"}
	auth.actor.AccountType = support.AccountTypeChannelCustomer
	post(31, valid, 403, "error")
	auth.actor.AccountType = ""
	employeeID = 0
	post(31, valid, 403, "error")
	employeeID = 5
	exec(`INSERT INTO %[1]s.finance_monthly_reports VALUES ('2026-10','adjusted')`)
	post(31, body("2026-10-01", next), 409, "结账")
	exec(`INSERT INTO %[1]s.finance_monthly_reports VALUES ('2026-11','closed')`)
	post(31, body("2026-11-27", next), 409, "结账")
	exec(`DELETE FROM %[1]s.finance_monthly_reports WHERE month='2026-11';
 INSERT INTO %[1]s.order_finance_corrections(order_id,revision,actor,command,changes,before_snapshot,proposed_snapshot,proposed_cents)
 VALUES(31,'initial','tester','{}','{}','{}','{}',0)`)
	post(31, body("2026-11-27", next), 409, "更正")
	exec(`UPDATE %[1]s.order_finance_corrections SET status='rejected';
 UPDATE %[1]s.orders SET finance_actual_cents=0 WHERE id=31`)
	post(31, body("2026-11-27", next), 409, "对账")
	var ok bool
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT o.order_no='SO-TEST-31' AND o.order_date='2026-11-26' AND o.document_date='2026-12-28' AND o.ship_status_id=3
 AND o.ship_tracking_no='EXP1' AND o.receiver_address='原地址' AND o.payment_method='现金' AND o.payment_shipping_amount=2 AND o.payment_goods_amount=80 AND o.grand_total=82
 AND (SELECT sum(deducted_units) FROM %[1]s.order_stock_deductions WHERE order_id=31)=9
 AND (SELECT sum(qty) FROM %[1]s.order_items WHERE order_id=31)=9
 AND (SELECT tracking_no FROM %[1]s.order_shipping_trackings WHERE order_id=31)='EXP1'
 AND (SELECT payload->>'actual_cents' FROM %[1]s.shipping_return_rows WHERE selected_order_id=31 AND status='applied')='1130'
 AND (SELECT count(*) FROM %[1]s.operation_logs WHERE path='/api/orders/31/order-date' AND status=200 AND method='POST' AND actor='测试员' AND employee_id=5)=1
 AND (SELECT count(*) FROM %[1]s.audit_logs WHERE entity_type='order' AND entity_id=31 AND field='order_date' AND actor='测试员' AND old_value='2026-11-29' AND new_value='2026-11-26')=1
 AND (SELECT count(*) FROM %[1]s.order_audit_logs WHERE order_id=31 AND field='order_date' AND actor='测试员' AND old_value='2026-11-29' AND new_value='2026-11-26')=1
 AND (SELECT bool_and(is_latest=(order_id=32)) FROM %[1]s.sales_order_documents)
 AND (SELECT bool_and(is_latest=(order_ids='[32]')) FROM %[1]s.combined_delivery_note_documents)
 FROM %[1]s.orders o WHERE o.id=31`, schema)).Scan(&ok); err != nil || !ok {
		t.Fatalf("order history, audit or document versions mismatch: %v", err)
	}
	for _, state := range []string{"is_void=true", "confirmation_required=true", "confirmation_status='pending'", "confirmation_status='rejected'", "confirmation_pending='{}'", "resolution_status='closed'", "fulfillment_paused=true"} {
		exec(`UPDATE %[1]s.orders SET ` + state + ` WHERE id=32`)
		post(32, body("2026-09-01", revision(32)), 409, "error")
		exec(`UPDATE %[1]s.orders SET is_void=false,confirmation_required=false,confirmation_status='accepted',confirmation_pending=NULL,resolution_status='open',fulfillment_paused=false WHERE id=32`)
	}
	exec(`UPDATE %[1]s.orders SET confirmation_status=NULL WHERE id=32`)
	post(32, body("2026-09-01", revision(32)), 200, `"ok":true`)
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT order_date='2026-09-01' AND document_date='2026-11-03' FROM %s.orders WHERE id=32`, schema)).Scan(&ok); err != nil || !ok {
		t.Fatalf("legacy effective document date changed: %v", err)
	}
	// Concurrent submissions from the same detail version can only commit once.
	shared := revision(32)
	statuses := make(chan int, 2)
	for _, date := range []string{"2026-09-02", "2026-09-03"} {
		go func(day string) { statuses <- request(32, body(day, shared)).Code }(date)
	}
	a, b := <-statuses, <-statuses
	if !(a == 200 && b == 409 || a == 409 && b == 200) {
		t.Fatalf("concurrent status=%d,%d", a, b)
	}
}
