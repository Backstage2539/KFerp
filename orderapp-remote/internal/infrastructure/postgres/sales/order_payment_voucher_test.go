package sales

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	app "orderapp/internal/application/sales"
)

func TestOrderVoucherListAndReceiptLinks(t *testing.T) {
	r := seedOrderSearch(t)
	ctx := context.Background()
	_, err := r.pool.Exec(ctx, fmt.Sprintf(`
 INSERT INTO %[1]s.sales_order_assets(id,kind,object_key) VALUES(91,'payment_voucher','sales_order_assets/payment_voucher/订单.jpg'),(92,'payment_voucher','sales_order_assets/payment_voucher/收款.pdf'),(93,'seal','sales_order_assets/seal/private.jpg');
 UPDATE %[1]s.orders SET payment_voucher_asset_id=91 WHERE id=42;
 UPDATE %[1]s.cash_receipts SET voucher_asset_id=92 WHERE source_type='combined_payment';
 INSERT INTO %[1]s.cash_receipts(customer_id,source_type,source_id,actual_cents,receivable_cents,payment_method,actor,allocations,voucher_asset_id) VALUES
 (501,'single_payment',11,200,200,'微信','张','[{"order_id":42,"amount_cents":200}]',92),
 (501,'single_payment',12,300,300,'微信','张','[{"order_id":42,"amount_cents":300}]',93);
 INSERT INTO %[1]s.order_combined_payments(id,idempotency_key,request_hash,customer_id,actual_cents,due_cents,unallocated_cents,payment_method,payment_voucher_asset_id,actor,result_json)
 VALUES (1,'a','b',501,3980,3980,0,'微信',92,'张','{"payment_voucher_asset_id":92}');
 INSERT INTO %[1]s.order_combined_payment_allocations VALUES(1,42,'SO-B',3120,0,3120);
 `, r.schema))
	if err != nil {
		t.Fatal(err)
	}
	check := func(label string, value any, expected string) {
		t.Helper()
		raw, err := json.Marshal(value)
		text := string(raw)
		if err != nil || !strings.Contains(text, expected) || strings.Contains(text, "private.jpg") {
			t.Errorf("%s missing %s or wrong kind; %v", label, expected, err)
		}
	}
	erp, err := r.ListOrders(ctx, app.OrderListQuery{Q: "SO-B", Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	mini, err := r.ListEmployeeOrderCards(ctx, app.EmployeeOrderCardsQuery{Q: "SO-B", Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	check("ERP", erp.Rows, `"has_payment_voucher":true`)
	check("mini", mini.Rows, `"has_payment_voucher":true`)
	history, err := r.OrderReceipts(ctx, 42)
	if err != nil {
		t.Fatal(err)
	}
	combined, err := r.OrderCombinedPayments(ctx, 42)
	if err != nil {
		t.Fatal(err)
	}
	finance, err := r.ListOrderFinanceReviews(ctx, app.OrderFinanceFilter{Month: "2026-12", Q: "SO-B", Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	const receipt = `"payment_voucher_url":"/assets/sales_order_assets/payment_voucher/收款.pdf"`
	check("single", history, receipt)
	check("combined", combined, receipt)
	check("finance receipt", finance.Items, receipt)
	check("finance order", finance.Items, `"voucher_url":"/assets/sales_order_assets/payment_voucher/订单.jpg"`)
}
