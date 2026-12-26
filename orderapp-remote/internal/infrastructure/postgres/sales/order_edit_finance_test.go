package sales

import (
	"context"
	"fmt"
	salesapp "orderapp/internal/application/sales"
	"strings"
	"testing"
)

func TestFinanceEditableRegistrationDoesNotInferCash(t *testing.T) {
	pool, schema := newSalesPostgresTestDB(t)
	defer pool.Close()
	ctx := context.Background()
	defer pool.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, fmt.Sprintf(`
 CREATE TABLE %[1]s.pay_statuses(id bigint,name text);
 INSERT INTO %[1]s.pay_statuses VALUES (1,'已付款'),(2,'预付款（付款未完成）'),(3,'未付款');
 CREATE TABLE %[1]s.orders(id bigint primary key,is_void boolean default false,shipping_amount numeric default 6,payment_goods_amount numeric default 0,payment_shipping_amount numeric default 0,prepayment_amount numeric default 0,payment_voucher_asset_id bigint default 7,pay_status_id bigint default 1,grand_total numeric default 106,total_amount numeric default 100,discount_amount numeric DEFAULT 0,rounding_amount numeric DEFAULT 0,fulfillment_mode text,confirmation_required boolean);
 INSERT INTO %[1]s.orders(id,fulfillment_mode,confirmation_required) VALUES(1,'',false),(2,'stock',false),(3,'',true);
 CREATE TABLE %[1]s.order_finance_reviews(order_id bigint);
 CREATE TABLE %[1]s.sales_order_assets(id bigint,kind text,created_by text);
 INSERT INTO %[1]s.sales_order_assets VALUES (7,'payment_voucher','prior'),(8,'payment_voucher','editor'),(9,'seal','editor');
 `, schema))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{1, 2, 3} {
		allowed, e := standardReviewOrder(ctx, tx, schema, id)
		if e != nil || allowed != (id == 1) {
			t.Fatalf("order %d eligibility=%t: %v", id, allowed, e)
		}
	}
	for _, total := range []float64{100, 80, 120} {
		c := salesapp.SaveOrderCommand{EditID: 1, Actor: "editor", FinanceEditable: true, PayStatusID: 1, PaymentVoucherAssetID: 7}
		if e := protectFreightReceiptsTx(ctx, tx, schema, 1, &c, 0, total); e != nil {
			t.Fatalf("unreconciled total %v: %v", total, e)
		}
		if c.PrepaymentAmount != nil || c.PaymentGoodsAmount != 0 || c.PaymentShippingAmount != 0 || c.PayStatusID != 1 || c.PaymentVoucherAssetID != 7 {
			t.Fatal("fabricated payment from order total", c)
		}
	}
	pre := float64(30)
	change := salesapp.SaveOrderCommand{EditID: 1, Actor: "editor", FinanceEditable: true, PayStatusID: 2, PaymentVoucherAssetID: 8, PrepaymentAmount: &pre}
	if e := protectFreightReceiptsTx(ctx, tx, schema, 1, &change, 0, 80); e != nil {
		t.Fatal(e)
	}
	change.PaymentVoucherAssetID = 9
	if e := protectFreightReceiptsTx(ctx, tx, schema, 1, &change, 0, 80); e == nil {
		t.Fatal("non-payment attachment accepted")
	}
	if _, e := tx.Exec(ctx, "UPDATE "+schema+".orders SET payment_goods_amount=100,payment_shipping_amount=6 WHERE id=1"); e != nil {
		t.Fatal(e)
	}
	recorded := salesapp.SaveOrderCommand{EditID: 1, FinanceEditable: true, PayStatusID: 1, PaymentVoucherAssetID: 7, PaymentGoodsAmount: 100, PaymentShippingAmount: 6}
	if e := protectFreightReceiptsTx(ctx, tx, schema, 1, &recorded, 0, 100); e != nil || recorded.PaymentShippingAmount != 6 {
		t.Fatalf("recorded split was not preserved for later reconciliation: %v", e)
	}
}

func TestReviewableEditFollowupOnlyAffectedWork(t *testing.T) {
	state := salesapp.OrderEditState{HasWorkOrder: true, HasStockDeduction: true, HasShipment: true}
	before := `{"customer_id":1,"shipping_amount":6,"receiver_address":"a","order_items":[{"product_id":1,"qty":1,"unit_price":100,"bom_spec_id":11,"bom_variant_id":12}]}`
	amountOnly := `{"customer_id":1,"shipping_amount":0,"receiver_address":"a","order_items":[{"product_id":1,"qty":1,"unit_price":90,"bom_spec_id":11,"bom_variant_id":12}]}`
	if summary, e := editFollowupSummary(state, before, amountOnly, false, false); e != nil || summary != "" {
		t.Fatalf("amount-only edit disturbed fulfillment: %s %v", summary, e)
	}
	changed := strings.Replace(amountOnly, `"qty":1`, `"qty":2`, 1)
	if summary, e := editFollowupSummary(state, before, changed, false, false); e != nil || !strings.Contains(summary, "库存") || !strings.Contains(summary, "生产") || !strings.Contains(summary, "发货") {
		t.Fatalf("quantity change: %s %v", summary, e)
	}
	if summary, e := editFollowupSummary(state, before, amountOnly, true, true); e != nil || !strings.Contains(summary, "账单") || !strings.Contains(summary, "运费") {
		t.Fatalf("billing impact: %s %v", summary, e)
	}
	if _, e := editFollowupSummary(state, before, "not-json", false, false); e == nil {
		t.Fatal("invalid new order snapshot accepted")
	}
}

func TestFinanceEditableKeepsPhysicalLineReferences(t *testing.T) {
	pool, schema := newSalesPostgresTestDB(t)
	defer pool.Close()
	ctx := context.Background()
	defer pool.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	_, err := pool.Exec(ctx, fmt.Sprintf(`
 CREATE TABLE %[1]s.orders(id bigint PRIMARY KEY);
 INSERT INTO %[1]s.orders VALUES(1);
 CREATE TABLE %[1]s.order_items(id bigint PRIMARY KEY,order_id bigint,line_no int,qty numeric, line_total numeric, line_total_before_discount numeric,discount_amount numeric,matched_price_qty numeric, material_item_weight_g numeric, logistics_item_weight_g numeric,weight_snapshot_json jsonb default '{}',UNIQUE(order_id,line_no));
 INSERT INTO %[1]s.order_items(id,order_id,line_no,qty,line_total) VALUES(101,1,1,1,100),(102,1,2,2,200),(103,2,1,1,100);
 CREATE TABLE %[1]s.stock_history(item_id bigint REFERENCES %[1]s.order_items(id),qty numeric);
 INSERT INTO %[1]s.stock_history VALUES(101,1),(102,2);
 `, schema))
	if err != nil {
		t.Fatal(err)
	}
	if err = ensureOrderEditFollowups(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err = retireSalesOrderLinesTx(ctx, tx, schema, 1, []int64{101}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %[1]s.order_items i LEFT JOIN %[1]s.stock_history h ON h.item_id=i.id WHERE
   (i.id=101 AND i.qty=1 AND h.qty=1 AND i.line_no=1 AND i.line_total=100) OR
   (i.id=102 AND i.qty=0 AND h.qty=2 AND i.line_no<0 AND i.line_total=0) OR
   (i.id=103 AND i.qty=1 AND i.line_no=1 AND i.line_total=100)`, schema)).Scan(&n); err != nil || n != 3 {
		t.Fatalf("lines=%d: %v", n, err)
	}
	// A later edit removes a replacement that reused the same active line number.
	if _, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.order_items(id,order_id,line_no,qty,line_total) VALUES(104,1,2,3,300)`, schema)); err != nil {
		t.Fatal(err)
	}
	if err = retireSalesOrderLinesTx(ctx, tx, schema, 1, []int64{101}); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT count(DISTINCT line_no) FROM %s.order_items WHERE order_id=1 AND line_no<0 AND qty=0`, schema)).Scan(&n); err != nil || n != 2 {
		t.Fatalf("historical rows=%d: %v", n, err)
	}
	repo := Repository{schema: schema}
	if err = repo.recordEditFollowupTx(ctx, tx, 1, salesapp.OrderEditState{HasStockDeduction: true}, "tester", `{"order_items":[{"qty":3}]}`, `{"order_items":[{"qty":1}]}`); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %s.order_edit_followups WHERE order_id=1 AND resolved_at IS NULL AND summary LIKE '%%库存%%' AND actor='tester' AND after_order->'order_items'->0->>'qty'='1'`, schema)).Scan(&n); err != nil || n != 1 {
		t.Fatalf("followup count=%d: %v", n, err)
	}
}
