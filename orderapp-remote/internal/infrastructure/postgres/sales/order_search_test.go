package sales

import (
	"context"
	"fmt"
	"slices"
	"testing"

	app "orderapp/internal/application/sales"
	"orderapp/internal/infrastructure/postgres/core"
	"orderapp/internal/infrastructure/postgres/orderreview"
)

func seedOrderSearch(t *testing.T) Repository {
	t.Helper()
	ctx := context.Background()
	p, s := newSalesPostgresTestDB(t)
	t.Cleanup(func() { p.Exec(ctx, "DROP SCHEMA IF EXISTS "+s+" CASCADE"); p.Close() })
	if err := core.EnsureSchema(ctx, p, s); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Exec(ctx, fmt.Sprintf(`
        ALTER TABLE %[1]s.orders ADD COLUMN IF NOT EXISTS resolution_credit_cents bigint DEFAULT 0;
        CREATE TABLE IF NOT EXISTS %[1]s.company_employees(id bigint primary key, name text);
        CREATE TABLE IF NOT EXISTS %[1]s.order_audit_logs(id bigserial,order_id bigint,actor text);
        CREATE TABLE IF NOT EXISTS %[1]s.product_categories(id bigint,parent_id bigint,name text);
        CREATE TABLE IF NOT EXISTS %[1]s.finance_monthly_reports(month text primary key,status text);
        CREATE TABLE IF NOT EXISTS %[1]s.customer_settlement_lines(id bigint,source_type text,source_id bigint);
        CREATE TABLE IF NOT EXISTS %[1]s.customer_settlement_payment_line_allocations(payment_id bigint,line_id bigint,amount_cents bigint);
    `, s)); err != nil {
		t.Fatal(err)
	}
	if err := EnsureSchema(ctx, p, s); err != nil {
		t.Fatal(err)
	}
	if err := orderreview.EnsureSchema(ctx, p, s); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Exec(ctx, fmt.Sprintf(`
        INSERT INTO %[1]s.customers(id,name,contact,address) VALUES(501,'客户甲','默认收件人','默认路口');
        INSERT INTO %[1]s.orders(id,order_no,document_date,order_date,customer_id,responsible_party_type,responsible_party_id,
            receiver_name,receiver_address,portal_service_code,grand_total,prepayment_amount,payment_goods_amount,payment_shipping_amount,finance_actual_cents,is_void)
        VALUES
        (41,'SO-A','2026-12-22','2026-12-22',501,'employee',7,'小李','昆明市朝阳路','','106.19',18.6,40,6,10012,false),
        (42,'SO-B','2026-12-23','2026-12-23',501,'employee',7,'','','','1245.6',0,0,0,NULL,false),
        (43,'SO-C','2026-12-24','2026-12-24',501,'employee',7,'','','direct_ship',1061.9,0,0,0,NULL,false),
        (44,'SO-D','2026-12-25','2026-12-25',501,'employee',9,'小李','昆明市朝阳路','','106.19',0,0,0,NULL,true),
        (45,'SO-E','2026-12-26','2026-12-26',501,'employee',9,'其他','无权查看','','98.65',0,0,0,NULL,false);
        INSERT INTO %[1]s.cash_receipts(customer_id,source_type,source_id,actual_cents,receivable_cents,payment_method,actor,allocations,reversed_at) VALUES
        (501,'combined_payment',1,3980,3980,'微信','收款','[{"order_id":42,"amount_cents":3120},{"order_id":45,"amount_cents":860}]',NULL),
        (501,'billing_payment',2,1600,1600,'微信','收款','[{"line_id":11,"amount_cents":1500},{"line_id":12,"amount_cents":100}]',NULL),
        (501,'single_payment',3,615,615,'微信','收款','[{"order_id":42,"amount_cents":615}]',now());
        INSERT INTO %[1]s.customer_settlement_lines(id,source_type,source_id) VALUES(11,'order',42),(12,'order',42);
        INSERT INTO %[1]s.customer_settlement_payment_line_allocations(payment_id,line_id,amount_cents) VALUES(2,11,1500),(2,12,100);
    `, s)); err != nil {
		t.Fatal(err)
	}
	return NewRepository(p, s)
}

func TestOrderSearchAcrossERPEmployeeAndFinancePostgres(t *testing.T) {
	r := seedOrderSearch(t)
	ctx := context.Background()
	for _, tc := range []struct {
		q  string
		id int64
	}{
		{"小李", 41}, {"朝阳路", 41}, {"默认收件人", 42}, {"默认路口", 42},
		{"106.19", 41}, {"¥1,245.60", 42}, {"18.6", 41}, {"46元", 41}, {"￥100.12", 41}, {"100.1", 0},
		{"31.20", 42}, {"16.00", 42}, {"47.20", 42}, {"6.15", 0}, {"39.80", 0}, {"SO-B", 42},
	} {
		t.Run(tc.q, func(t *testing.T) {
			n := 1
			if tc.id == 0 {
				n = 0
			}
			erp, err := r.ListOrders(ctx, app.OrderListQuery{Q: tc.q, Scope: "mine", EmployeeID: 7, Limit: 2})
			if err != nil || len(erp.Rows) != n || erp.Summary.Orders != n || n > 0 && erp.Rows[0].ID != tc.id {
				t.Errorf("ERP rows=%v summary=%+v err=%v", erp.Rows, erp.Summary, err)
			}
			mini, err := r.ListEmployeeOrderCards(ctx, app.EmployeeOrderCardsQuery{Q: tc.q, Scope: "mine", EmployeeID: 7, Limit: 2})
			if err != nil || len(mini.Rows) != n || n > 0 && mini.Rows[0].ID != tc.id {
				t.Errorf("mini rows=%v err=%v", mini.Rows, err)
			}
			finance, err := r.ListOrderFinanceReviews(ctx, app.OrderFinanceFilter{Month: "2026-12", Q: tc.q, Page: 1, PageSize: 10})
			if err != nil || finance.Total != n || len(finance.Items) != n {
				t.Errorf("finance total=%d err=%v", finance.Total, err)
			}
		})
	}
}

func TestEmployeeOrderStatusFiltersBeforeCursorPostgres(t *testing.T) {
	r := seedOrderSearch(t)
	ctx := context.Background()
	_, err := r.pool.Exec(ctx, fmt.Sprintf(`
        ALTER TABLE %[1]s.orders ADD COLUMN IF NOT EXISTS delivery_mode text DEFAULT 'ship';
        INSERT INTO %[1]s.order_process_statuses(name,sort,active) VALUES('自定义生产',12,true),('旧生产',13,false);
        UPDATE %[1]s.orders SET pay_status_id=(SELECT min(id) FROM %[1]s.pay_statuses WHERE name='已付款'),
          ship_status_id=(SELECT min(id) FROM %[1]s.ship_statuses WHERE name='未发货')
          WHERE id IN (42,43,45);
        INSERT INTO %[1]s.order_items(order_id,qty,product_id,product_kind) VALUES(42,1,1,'roasted'),(45,1,1,'roasted');
        UPDATE %[1]s.orders SET confirmation_status='pending',confirmation_pending='{"order":{"receiver_name":"拟改单"},"items":[{"order_id":43,"qty":1,"product_id":1,"product_kind":"roasted"}]}' WHERE id=43;
        INSERT INTO %[1]s.orders(id,order_no,document_date,customer_id,responsible_party_type,responsible_party_id,
          pay_status_id,ship_status_id,settlement_reason,confirmation_status,delivery_mode,process_status_id)
          SELECT 46,'SO-F','2026-12-28',customer_id,responsible_party_type,responsible_party_id,
          pay_status_id,ship_status_id,'free_sample','pending','customer_stock',(SELECT id FROM %[1]s.order_process_statuses WHERE name='自定义生产')
          FROM %[1]s.orders WHERE id=42;
    `, r.schema))
	if err != nil {
		t.Fatal(err)
	}
	q := app.EmployeeOrderCardsQuery{Q: "客户甲", Scope: "mine", EmployeeID: 7, PayStatus: "已付款", ShipStatus: "未发货", ProcessStatus: "待计划", Limit: 1}
	first, err := r.ListEmployeeOrderCards(ctx, q)
	if err != nil || len(first.Rows) != 1 || first.Rows[0].ID != 43 || first.Next == nil {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	opts := first.FilterOptions
	if opts == nil || !slices.Contains(opts.PayStatuses, "无需收款") || !slices.Contains(opts.ShipStatuses, "无需发货") || !slices.Contains(opts.ProcessStatuses, "待计划") || !slices.Contains(opts.ProcessStatuses, "自定义生产") || slices.Contains(opts.ProcessStatuses, "旧生产") {
		t.Fatalf("invalid filters %+v", opts)
	}
	q.After = first.Next
	second, err := r.ListEmployeeOrderCards(ctx, q)
	if err != nil || len(second.Rows) != 1 || second.Rows[0].ID != 42 || second.Next != nil || second.FilterOptions != nil {
		t.Fatalf("second=%+v err=%v", second, err)
	}
	q.After = nil
	q.Q = "拟改单"
	proposed, err := r.ListEmployeeOrderCards(ctx, q)
	if err != nil || len(proposed.Rows) != 1 || proposed.Rows[0].ID != 43 || proposed.Next != nil {
		t.Fatalf("proposed=%+v err=%v", proposed, err)
	}
	q.Q = "SO-F"
	q.ProcessStatus = "自定义生产"
	for _, pair := range [][2]string{{"已付款", "无需发货"}, {"无需收款", "未发货"}, {"无需收款", "无需发货"}} {
		q.PayStatus, q.ShipStatus = pair[0], pair[1]
		p, err := r.ListEmployeeOrderCards(ctx, q)
		want := 0
		if pair[0] == "无需收款" && pair[1] == "无需发货" {
			want = 1
		}
		if err != nil || len(p.Rows) != want || want == 1 && p.Rows[0].ID != 46 {
			t.Fatalf("filter=%v got=%+v err=%v", pair, p, err)
		}
	}
}

func TestOrderSearchCustomerViewExcludesInternalPayments(t *testing.T) {
	r := seedOrderSearch(t)
	for _, q := range []string{"￥100.12", "￥31.20", "￥46", "￥18.60", "￥106.19"} {
		res, err := r.ListOrders(context.Background(), app.OrderListQuery{CustomerView: true, CustomerID: 501, Q: q, Limit: 4})
		want := 0
		if q == "￥106.19" {
			want = 1
		}
		if err != nil || len(res.Rows) != want || res.Summary.Orders != want {
			t.Fatalf("q=%q rows=%v, total=%d err=%v", q, res.Rows, res.Summary.Orders, err)
		}
	}
}

func TestOrderSearchCents(t *testing.T) {
	for q, want := range map[string]int64{"100": 10000, "100.0": 10000, "100.00": 10000, "0": 0, "0.01": 1, "  ￥1,024.09元 ": 102409, "¥ 2,518.6": 251860, "90071992547409.91": 9007199254740991} {
		if got, ok := orderSearchCents(q); !ok || got != want {
			t.Errorf("%q cents = %d ok=%v, want %d", q, got, ok, want)
		}
	}
	for _, q := range []string{"", "1e3", "1.000", "-18", "100.1.2", "10,0", "订单100", "abc", "999999999999999999999"} {
		if _, ok := orderSearchCents(q); ok {
			t.Errorf("unexpected amount %q", q)
		}
	}
}
