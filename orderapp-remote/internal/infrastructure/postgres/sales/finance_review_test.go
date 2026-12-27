package sales

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	app "orderapp/internal/application/sales"
	review "orderapp/internal/infrastructure/postgres/orderreview"
	"strings"
	"testing"
)

func seedReview(t *testing.T) (Repository, *pgxpool.Pool, string) {
	t.Helper()
	p, s := newSalesPostgresTestDB(t)
	ctx := context.Background()
	t.Cleanup(func() { p.Exec(ctx, "DROP SCHEMA "+s+" CASCADE"); p.Close() })
	_, err := p.Exec(ctx, fmt.Sprintf(`
 CREATE TABLE %[1]s.orders(id bigint PRIMARY KEY,order_no text,order_date date,customer_id bigint,is_void boolean default false,confirmation_status text default 'accepted',pay_status_id bigint default 1,payment_method text default '微信支付',payment_voucher_asset_id bigint default 2,grand_total numeric default 106,total_amount numeric default 100,discount_amount numeric default 0,shipping_amount numeric default 6,rounding_amount numeric default 0,other_fee numeric default 0, notes text default '',resolution_credit_cents bigint default 0);
 INSERT INTO %[1]s.orders(id,order_no,order_date,customer_id) VALUES(1,'SO-A','2026-12-26',1),(2,'SO-B','2026-12-26',1);
 CREATE TABLE %[1]s.order_items(id bigint primary key,order_id bigint,item_name text,spec text,unit text,qty numeric,unit_price numeric);
 INSERT INTO %[1]s.order_items VALUES(1,1,'商品','500g','包',2,50);
 CREATE TABLE %[1]s.pay_statuses (id bigint primary key,name text);INSERT INTO %[1]s.pay_statuses VALUES (1,'已付款');
 ALTER TABLE %[1]s.orders ADD COLUMN receiver_name text, ADD COLUMN receiver_address text, ADD COLUMN portal_service_code text;
 CREATE TABLE %[1]s.customers (id bigint primary key,name text,contact text,address text);INSERT INTO %[1]s.customers(id,name) VALUES (1,'示例客户');
 CREATE TABLE %[1]s.sales_order_assets(id bigint,object_key text,kind text);INSERT INTO %[1]s.sales_order_assets VALUES(2,'a','payment_voucher');
  CREATE TABLE IF NOT EXISTS %[1]s.customer_settlement_lines(id bigint,source_type text,source_id bigint,reversed_at timestamptz,settlement_batch_id bigint);
 CREATE TABLE IF NOT EXISTS %[1]s.customer_settlement_payment_line_allocations(payment_id bigint,line_id bigint,amount_cents bigint);
 CREATE TABLE %[1]s.order_freight_snapshots(order_id bigint,snapshot_json jsonb);
 CREATE TABLE %[1]s.cash_receipts(id bigint,source_type text,source_id bigint,allocations jsonb,reversed_at timestamptz,receipt_no text,actual_cents bigint,receipt_date date,payment_method text);
 CREATE TABLE %[1]s.finance_monthly_reports(month text primary key,status text);
 CREATE TABLE %[1]s.order_edit_followups(id bigint,order_id bigint,summary text,actor text,created_at timestamptz,resolved_at timestamptz,resolved_by text,resolution text);
 CREATE TABLE %[1]s.audit_logs(id bigserial,actor text,entity_type text,entity_id bigint,action text,field text,old_value text,new_value text,meta jsonb);
 `, s))
	if err != nil {
		t.Fatal(err)
	}
	if err = review.EnsureSchema(ctx, p, s); err != nil {
		t.Fatal(err)
	}
	return NewRepository(p, s), p, s
}
func TestFinanceReviewPostgres(t *testing.T) {
	r, p, s := seedReview(t)
	ctx := context.Background()
	list := func() []app.OrderFinanceDecision {
		res, err := r.ListOrderFinanceReviews(ctx, app.OrderFinanceFilter{Month: "2026-12", Status: "pending", PageSize: 10, Page: 1})
		if err != nil {
			t.Fatal(err)
		}
		out := []app.OrderFinanceDecision{}
		for _, data := range res.Items {
			var d app.OrderFinanceDecision
			if json.Unmarshal(data, &d) != nil || d.EditRevision == "" || !strings.Contains(string(data), `"actual_cents": null`) {
				t.Fatal(string(data))
			}
			out = append(out, d)
		}
		return out
	}
	both := list()
	if len(both) != 2 {
		t.Fatal(both)
	}
	if _, err := p.Exec(ctx, "UPDATE "+s+".orders SET shipping_amount=0,grand_total=100 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	n := int64(10000)
	for i := range both {
		both[i].ActualCents = &n
	}
	cmd := app.OrderFinanceCommand{Action: "confirm", Actor: "财务", Items: both}
	if err := r.ReviewOrders(ctx, cmd); err == nil || len(list()) != 2 {
		t.Fatal("stale batch must roll back", err)
	}
	if err := review.CheckClosing(ctx, p, s, "2026-12"); err == nil {
		t.Fatal("unreviewed orders")
	}
	cmd.Items = list()
	for i := range cmd.Items {
		cmd.Items[i].ActualCents = &n
	}
	if err := r.ReviewOrders(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	if err := review.CheckClosing(ctx, p, s, "2026-12"); err != nil {
		t.Fatal(err)
	}
	if len(list()) != 0 {
		t.Fatal("already reviewed")
	}
	if err := r.ReviewOrders(ctx, cmd); err == nil {
		t.Fatal("duplicate confirmation")
	}
	for _, q := range []string{"UPDATE " + s + ".orders SET notes='overwrite' WHERE id=1", "UPDATE " + s + ".order_items SET qty=9 WHERE order_id=1"} {
		if _, err := p.Exec(ctx, q); err == nil {
			t.Fatal("unprotected: " + q)
		}
	}
	var cents int64
	if err := p.QueryRow(ctx, "SELECT finance_actual_cents FROM "+s+".orders WHERE id=1").Scan(&cents); err != nil || cents != n {
		t.Fatal(cents, err)
	}
}

func TestFinanceReviewBindsReceiptsAcrossOrderAndBill(t *testing.T) {
	ctx := context.Background()
	r, p, s := seedReview(t)
	_, err := p.Exec(ctx, fmt.Sprintf(`
 INSERT INTO %[1]s.cash_receipts(id,source_type,source_id,receipt_no,allocations) VALUES
 (1,'combined_payment',1,'RC1','[{"order_id":1,"amount_cents":3000},{"order_id":2,"amount_cents":4000}]'),
 (2,'billing_payment',12,'RC2','[{"line_id":51,"amount_cents":6000},{"line_id":52,"amount_cents":600}]');
 INSERT INTO %[1]s.customer_settlement_lines(id,source_type,source_id) VALUES(51,'order',1),(52,'order',1);
 INSERT INTO %[1]s.customer_settlement_payment_line_allocations VALUES(12,51,6000),(12,52,600);
 `, s))
	if err != nil {
		t.Fatal(err)
	}
	get := func(want int64) app.OrderFinanceDecision {
		t.Helper()
		page, err := r.ListOrderFinanceReviews(ctx, app.OrderFinanceFilter{Q: "SO-A", Page: 1, PageSize: 10})
		if err != nil || page.Total != 1 {
			t.Fatal(err, page.Total)
		}
		var item struct {
			app.OrderFinanceDecision
			Sum int64 `json:"receipt_cents"`
			N   int   `json:"receipt_count"`
		}
		if err = json.Unmarshal(page.Items[0], &item); err != nil || item.Sum != want || item.ActualCents != nil || item.N != map[int64]int{9600: 2, 3000: 1}[want] {
			t.Fatalf("unexpected allocation %s %v", page.Items[0], err)
		}
		return item.OrderFinanceDecision
	}
	v := get(9600)
	if _, err = p.Exec(ctx, "UPDATE "+s+".cash_receipts SET reversed_at=now() WHERE id=2"); err != nil {
		t.Fatal(err)
	}
	actual := int64(9600)
	v.ActualCents = &actual
	if err = r.ReviewOrders(ctx, app.OrderFinanceCommand{Action: "confirm", Actor: "财务", Items: []app.OrderFinanceDecision{v}}); err == nil {
		t.Fatal("reversed receipt must invalidate the review")
	}
	get(3000)
}
