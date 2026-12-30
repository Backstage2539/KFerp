package customerfulfillment

import (
	"context"
	"fmt"
	"testing"

	app "orderapp/internal/application/customerfulfillment"
	domain "orderapp/internal/domain/orderresolution"
	resolution "orderapp/internal/infrastructure/postgres/orderresolution"
)

// A mis-entered delivery must be corrected with an audited credit. Inventory
// shipments are not purchases. Neither is reason to edit an issued snapshot.
func TestStockShipBillGoodsOnlyCredit(t *testing.T) {
	ctx := context.Background()
	pool, s := newMiniDirectShipTestDB(t)
	seedMiniDirectShipStock(t, pool, s)
	_, err := pool.Exec(ctx, fmt.Sprintf(`
 INSERT INTO %[1]s.customer_service_capabilities(customer_id,capability_code,enabled)VALUES(501,'settlement',true) ON CONFLICT(customer_id,capability_code) DO UPDATE SET enabled=true;
 INSERT INTO %[1]s.orders(id,order_no,customer_id,order_date,portal_service_code,fulfillment_mode,delivery_mode,delivery_warehouse_code,total_amount,shipping_amount,grand_total) VALUES
 (78001,'TEST-DELIVERY',501,'2026-12-27','product_order','','ship','',1032,27.10,1059.10),
 (78002,'TEST-RETAINED',501,'2026-11-29','product_order','','customer_stock','DEV-E2E-A1',1128,0,1128),
 (78003,'TEST-STOCK',501,'2026-12-03','direct_ship','stock','ship','',1032,0,1032),
 (78004,'TEST-ON-DEMAND',501,'2026-12-04','direct_ship','on_demand','ship','',31,0,31);
 INSERT INTO %[1]s.order_items(id,order_id,line_no,product_id,item_name,spec,qty,unit,unit_price,line_total)VALUES
 (78001,78001,1,911,'测试甲','454g',24,'袋',43,1032),
 (78002,78002,1,911,'测试乙','454g',24,'袋',47,1128);
 INSERT INTO %[1]s.customer_fee_items(id,customer_id,source_type,source_id,fee_type,amount,occurred_at,status)VALUES(78005,501,'order',78003,'direct_ship_service',76.1,'2026-12-03','unsettled');
 `, s))
	if err != nil {
		t.Fatal(err)
	}
	b := NewRepository(pool, s)
	cmd := app.BillingPreviewCommand{CustomerID: 501, Sources: []app.BillingSource{
		{ChargeType: "order_goods", SourceType: "order", SourceID: 78001},
		{ChargeType: "order_goods", SourceType: "order", SourceID: 78002},
		{ChargeType: "direct_ship_service", SourceType: "customer_fee_item", SourceID: 78005},
	}}
	preview, err := b.PreviewBilling(ctx, cmd)
	if err != nil || preview.TotalAmountCents != 223610 {
		t.Fatalf("preview %d %v", preview.TotalAmountCents, err)
	}
	bill, err := b.IssueBilling(ctx, app.IssueBillingCommand{BillingPreviewCommand: cmd, PreviewVersion: preview.PreviewVersion, IdempotencyKey: "goods-credit-test"})
	if err != nil {
		t.Fatal(err)
	}
	r := resolution.NewRepository(pool, s)
	c, err := r.Context(ctx, 78001)
	if err != nil {
		t.Fatal(err)
	}
	change := domain.Command{Action: "credit", Reason: "entry_error", Scope: "selected", Lines: []domain.Selection{{ItemID: 78001, Quantity: 24}}, Timing: "settle_first", ExternalStatus: "none", PostingMode: "open_period", PostingDate: "2026-12-30", Dispositions: []domain.Disposition{{Kind: "fee", ID: -1, Choice: "keep"}}, Version: c.Version, IdempotencyKey: "test-credit-only"}
	plan, version, err := r.Preview(ctx, 78001, change)
	if err != nil || plan.CreditCents != 103200 || plan.RefundCents != 0 || len(plan.Tasks) != 2 || plan.Lines[0].ClosedDelta != 0 || plan.Lines[0].ReturnDelta != 0 {
		t.Fatalf("plan %+v %v", plan, err)
	}
	change.Version = version
	result, err := r.Submit(ctx, 78001, change, "test")
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range result.Steps {
		if step.Kind != "fee" && step.Kind != "billing" {
			t.Fatal(step.Kind)
		}
		result, err = r.CompleteStep(ctx, 78001, result.ID, step.ID, resolution.StepCommand{Choice: step.Choice, Note: "核对货款，保留运费", Reference: "TEST-DELIVERY", IdempotencyKey: "test-" + step.Kind}, "test")
		if err != nil {
			t.Fatal(err)
		}
	}
	c, err = r.Context(ctx, 78001)
	if err != nil || !result.Applied || c.Paused || c.Status != "open" || c.TotalCents-c.CreditCents != 2710 || c.Lines[0].Closed != 0 || c.Lines[0].Returned != 0 {
		t.Fatalf("order state %+v, %v", c, err)
	}
	updated, err := b.GetIssuedBill(ctx, 501, bill.BatchID)
	if err != nil || updated.AdjustmentCents != 103200 || updated.ReceivedCents != 0 || updated.DueAmountCents != 120410 || updated.TotalAmountCents != 223610 {
		t.Fatalf("issued amounts %+v, %v", updated, err)
	}
	page, err := b.ListUnbilledCharges(ctx, app.BillingQuery{CustomerID: 501, FeeType: "order_goods", Page: 1, Limit: 50})
	if err != nil || len(page.Rows) != 1 || page.Rows[0].SourceID != 78004 {
		t.Fatalf("unbilled goods %+v %v", page.Rows, err)
	}
}

func TestIssuedOrderShippingPaymentAndReversal(t *testing.T) {
	ctx := context.Background()
	pool, s := newMiniDirectShipTestDB(t)
	seedMiniDirectShipStock(t, pool, s)
	repo := NewRepository(pool, s)
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(sql, s)); err != nil {
			t.Fatal(err)
		}
	}
	// This historical order has a fully credited goods line. The corrected
	// bill references its original shipping charge, never a second fee.
	exec(`
 ALTER TABLE %[1]s.orders ADD COLUMN IF NOT EXISTS finance_actual_cents bigint;
 INSERT INTO %[1]s.orders(id,order_no,customer_id,order_date,portal_service_code,fulfillment_mode,total_amount,shipping_amount,grand_total,resolution_credit_cents,resolution_payment_tracked,pay_status_id) VALUES
 (78001,'TEST-SHIP',501,'2026-12-27','direct_ship','stock',1032,27.10,1059.10,103200,true,(SELECT id FROM %[1]s.pay_statuses WHERE name='未付款' LIMIT 1));
 INSERT INTO %[1]s.customer_settlement_batches(id,customer_id,settlement_no,period_from,period_to,status,total_amount,confirmed_at) VALUES
 (87001,501,'TEST-CB','2026-12-01','2026-12-31','confirmed',2263.20,now());
 INSERT INTO %[1]s.customer_settlement_lines(id,customer_id,settlement_batch_id,charge_type,source_type,source_id,occurred_at,receivable_cents,amount_cents,due_cents,settlement_status) VALUES
 (81001,501,87001,'order_goods','order',78001,'2026-12-27',103200,103200,103200,'confirmed'),
 (81002,501,87001,'shipping','order',78001,'2026-12-27',2710,2710,2710,'confirmed'),
 (81003,501,87001,'direct_ship_service','customer_fee_item',78002,'2026-12-26',120410,120410,120410,'confirmed');
 `)
	exec(`INSERT INTO %[1]s.order_resolution_requests(id,order_id,idempotency_key,status,applied,request_hash,command_json,plan_json,actor) VALUES(82001,78001,'test-shipping-credit','completed',true,'test','{}','{}','test');
 INSERT INTO %[1]s.order_resolution_billing_adjustments(request_id,line_id,credit_cents,posting_date,actor) VALUES(82001,81001,103200,'2026-12-30','test')`)
	check := func(wantDue, wantShip int64) app.BillingBill {
		t.Helper()
		b, err := repo.GetIssuedBill(ctx, 501, 87001)
		if err != nil || b.DueAmountCents != wantDue || b.ReceivedCents != 123120-wantDue {
			t.Fatalf("bill due=%d received=%d, expected due=%d err=%v", b.DueAmountCents, b.ReceivedCents, wantDue, err)
		}
		for _, line := range b.Lines {
			if (line.ID == 81001 && (line.ReceivedCents != 0 || line.DueCents != 0)) || (line.ID == 81002 && (line.ReceivedCents != wantShip || line.DueCents != 2710-wantShip)) {
				t.Fatalf("bad line %d received=%d due=%d", line.ID, line.ReceivedCents, line.DueCents)
			}
		}
		return b
	}
	pay := func(b app.BillingBill, key string) app.BillingPaymentCommand {
		return app.BillingPaymentCommand{CustomerID: 501, BatchID: 87001, Action: "pay", Actor: "test", IdempotencyKey: key, ExpectedDueAmountCents: &b.DueAmountCents, ExpectedPaymentRevision: &b.PaymentRevision, PaymentMethod: "微信", ReceiptDate: "2026-11-10"}
	}
	order := func(want int64) {
		t.Helper()
		var total, goods, shipping int64
		if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT round(prepayment_amount*100)::bigint,round(payment_goods_amount*100)::bigint,round(payment_shipping_amount*100)::bigint FROM %s.orders WHERE id=78001", s)).Scan(&total, &goods, &shipping); err != nil || goods != 0 || total != want || shipping != want {
			t.Fatalf("order got total=%d goods=%d shipping=%d, want shipping=%d err=%v", total, goods, shipping, want, err)
		}
	}
	receipt := func(wantTotal, wantShipping int64) {
		t.Helper()
		var count int
		var actual, receivable, shipping int64
		err := pool.QueryRow(ctx, fmt.Sprintf(`
			SELECT count(*),coalesce(sum(r.actual_cents),0),coalesce(sum(r.receivable_cents),0),coalesce(sum(a.amount_cents),0)
			FROM %[1]s.cash_receipts r
			LEFT JOIN %[1]s.customer_settlement_payment_line_allocations a ON a.payment_id=r.source_id AND a.line_id=81002
			WHERE r.source_type='billing_payment' AND r.reversed_at IS NULL AND r.customer_id=501`, s)).
			Scan(&count, &actual, &receivable, &shipping)
		if err != nil || count != 1 || actual != wantTotal || receivable != 123120 || shipping != wantShipping {
			t.Fatalf("receipt count=%d actual=%d receivable=%d shipping=%d err=%v", count, actual, receivable, shipping, err)
		}
	}
	initial := check(123120, 0)
	cmd := pay(initial, "original")
	if _, err := repo.ChangeBillingPayment(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	order(2710)
	paid := check(0, 2710)
	if _, err := repo.ChangeBillingPayment(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ChangeBillingPayment(ctx, pay(initial, "stale")); err == nil {
		t.Fatal("accepted stale payment")
	}
	receipt(123120, 2710)
	reverse := app.BillingPaymentCommand{CustomerID: 501, BatchID: 87001, Action: "reverse", Actor: "test", IdempotencyKey: "reverse", ExpectedDueAmountCents: &paid.DueAmountCents, ExpectedPaymentRevision: &paid.PaymentRevision}
	if _, err := repo.ChangeBillingPayment(ctx, reverse); err != nil {
		t.Fatal(err)
	}
	order(0)
	restored := check(123120, 0)
	exec(`UPDATE %[1]s.orders SET payment_shipping_amount=10,prepayment_amount=10 WHERE id=78001`)
	partial := check(122120, 1000)
	if _, err := repo.ChangeBillingPayment(ctx, pay(restored, "stale2")); err == nil {
		t.Fatal("double charged order-level receipt")
	}
	if _, err := repo.ChangeBillingPayment(ctx, pay(partial, "remainder")); err != nil {
		t.Fatal(err)
	}
	order(2710)
	paid = check(0, 2710)
	receipt(122120, 1710)
	reverse.ExpectedPaymentRevision = &paid.PaymentRevision
	reverse.IdempotencyKey = "restore-partial"
	if _, err := repo.ChangeBillingPayment(ctx, reverse); err != nil {
		t.Fatal(err)
	}
	order(1000)
	check(122120, 1000)
	exec(`UPDATE %[1]s.orders SET finance_actual_cents=2710 WHERE id=78001`)
	check(120410, 2710)
}
