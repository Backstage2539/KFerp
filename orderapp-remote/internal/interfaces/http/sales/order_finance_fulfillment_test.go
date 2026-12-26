package sales

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	freightdomain "orderapp/internal/domain/freight"
	freightpg "orderapp/internal/infrastructure/postgres/freight"
	"orderapp/internal/infrastructure/postgres/orderreview"
	postgressales "orderapp/internal/infrastructure/postgres/sales"
)

// An employee registered a payment voucher and forgot to choose free delivery.
// Production, shipping, and the carrier bill have already been recorded. Only
// the commercial order and affected follow-ups should change before review.
func TestUnreconciledOrderEditPreservesFulfillmentHistory(t *testing.T) {
	pool, schema := newOrderAPITestDB(t)
	ctx := context.Background()

	seedOrderAPITestData(t, ctx, pool, schema)
	seedOrderAPIBOMSpecIdentity(t, ctx, pool, schema)
	mustExecOrderAPITestSQL(t, ctx, pool, fmt.Sprintf(`CREATE TABLE %s.customer_order_production_demands(id bigserial PRIMARY KEY,order_id bigint,line_no int,customer_id bigint,product_id bigint,bom_spec_id bigint,bom_variant_id bigint,target_qty numeric,material_source_mode text,status text,migrated_at timestamptz,migration_note text DEFAULT '',created_at timestamptz DEFAULT now(),updated_at timestamptz DEFAULT now(),UNIQUE(order_id,line_no))`, schema))
	if err := postgressales.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	mustExecOrderAPITestSQL(t, ctx, pool, fmt.Sprintf(`
CREATE TABLE %[1]s.shipping_fee_templates(id bigint,name text,active boolean,revision bigint,packaging_weight_g bigint,rules_json jsonb);
CREATE TABLE %[1]s.customer_fulfillment_settings(customer_id bigint,modes_json jsonb);
CREATE TABLE %[1]s.customer_fee_items(source_type text,source_id bigint);
INSERT INTO %[1]s.pay_statuses(id,name) VALUES(71001,'预付款（付款未完成）');
`, schema))
	fr := freightpg.NewRepository(pool, schema)
	if err := fr.EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}

	mustExecOrderAPITestSQL(t, ctx, pool, fmt.Sprintf(`
 ALTER TABLE %[1]s.order_resolution_stock_returns ADD COLUMN IF NOT EXISTS source_id bigint, ADD COLUMN IF NOT EXISTS quantity bigint, ADD COLUMN IF NOT EXISTS status text;
 CREATE TABLE IF NOT EXISTS %[1]s.finance_monthly_reports(month text PRIMARY KEY,status text);
 INSERT INTO %[1]s.sales_order_assets(id,kind,created_by) VALUES(1211,'payment_voucher','tester');
 INSERT INTO %[1]s.customers(id,name,customer_type,contact,phone,address,active,default_source_id,default_order_type_id,responsible_employee_id) VALUES (4,'客户改正','wholesale','收件人','13800000001','测试路',true,1,2,5);
 `, schema))
	if err := orderreview.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	e := newOrderAPITestEcho(pool, schema)
	request := func(t *testing.T, payload map[string]any) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/order", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}
	quote := func(t *testing.T, id, cid, qty int64, previous string, amount, spec int64) freightdomain.Snapshot {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		override := &freightdomain.Override{ManualAmountCents: &amount}
		if amount == 0 {
			free := true
			override = &freightdomain.Override{FreeShipping: &free}
		}
		q, err := fr.QuoteOrderTx(ctx, tx, cid, id, previous, freightdomain.Destination{}, []freightpg.WeightItem{{ProductID: 7, BomSpecID: spec, BomVariantID: spec + 100, Qty: qty}}, override)
		if err != nil {
			t.Fatal(err)
		}
		return q
	}
	q := quote(t, 0, 3, 2, "", 600, 9001)
	payload := map[string]any{
		"order_date": "2026-10-22", "customer_id": 3, "pay_status_id": 2, "payment_method": "现金", "prepayment_amount": "0", "discount_amount": "0", "ship_status_id": 1,
		"product_id": []string{"7"}, "parent_product_id": []string{"7"}, "bom_spec_id": []string{"9001"}, "bom_variant_id": []string{"9101"}, "item_name": []string{"付款回归测试"}, "tier_id": []string{"manual"}, "unit_price": []string{"50"}, "qty": []string{"2"},
		"freight_protocol": freightdomain.OrderProtocol, "freight_quote_token": q.Token, "freight_override": map[string]any{"manual_amount_cents": 600}, "shipping_amount": "6",
		"payment_voucher_asset_id": 1211,
	}
	rec := request(t, payload)
	if rec.Code != http.StatusOK {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var result struct {
		ID int64 `json:"order_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.ID <= 0 {
		t.Fatal(rec.Body.String(), err)
	}

	var item int64
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT id FROM %s.order_items WHERE order_id=$1", schema), result.ID).Scan(&item); err != nil {
		t.Fatal(err)
	}
	mustExecOrderAPITestSQL(t, ctx, pool, fmt.Sprintf(`
 ALTER TABLE %[1]s.stock_batches ADD COLUMN IF NOT EXISTS owner_customer_id bigint NOT NULL DEFAULT 0;
 ALTER TABLE %[1]s.stock_ledger_entries ADD COLUMN IF NOT EXISTS owner_customer_id bigint NOT NULL DEFAULT 0;
 CREATE TABLE IF NOT EXISTS %[1]s.customer_direct_ship_request_allocations(id bigint PRIMARY KEY,order_id bigint,order_item_id bigint,request_id bigint,request_order_id bigint,status text,allocated_units bigint,batch_id bigint,bom_variant_id bigint,bom_spec_id bigint,product_id bigint,spec_g bigint,warehouse_code text,batch_code text,allocated_g bigint);
 ALTER TABLE %[1]s.order_stock_batch_allocations ADD COLUMN IF NOT EXISTS order_item_id bigint REFERENCES %[1]s.order_items(id);
 INSERT INTO %[1]s.order_shipments(id,shipment_no) VALUES(433,'TEST-SHIP-01');
 INSERT INTO %[1]s.order_shipment_orders(shipment_id,order_id,tracking_no,shipped_at) VALUES(433,%[2]d,'EXP-1',now());
 INSERT INTO %[1]s.order_stock_batch_allocations(order_id,order_item_id,product_id,bom_spec_id,bom_variant_id,allocated_units) VALUES(%[2]d,%[3]d,7,9001,9101,2);
 INSERT INTO %[1]s.order_stock_deductions(order_id,product_id,bom_spec_id,bom_variant_id,batch_code,deducted_units,operator) VALUES(%[2]d,7,9001,9101,'S1',2,'测试');
 INSERT INTO %[1]s.freight_actual_shipments(carrier_id,tracking_no,order_id,customer_id,actual_cents,billed_cents,revision) VALUES(7,'EXP-1',%[2]d,3,720,600,1);
 `, schema, result.ID, item))
	seedConfirmationExecutionFixtures(t, ctx, pool, schema)
	mustExecOrderAPITestSQL(t, ctx, pool, fmt.Sprintf(`
  INSERT INTO %[1]s.production_plans VALUES(444,'active');
 INSERT INTO %[1]s.production_plan_items SELECT 444,order_no FROM %[1]s.orders WHERE id=%[2]d;
 INSERT INTO %[1]s.work_orders SELECT 444,order_no,'started' FROM %[1]s.orders WHERE id=%[2]d;
`, schema, result.ID))
	payload["item_id"] = []string{fmt.Sprint(item)}
	payload["edit_id"] = result.ID
	payload["stock_batch_decision"] = "produce"
	for _, tc := range []struct {
		cid, qty, price, wantTotal, tasks, deposit, spec int64
		notes                                            string
	}{
		{3, 2, 50, 100, 1, 0, 9001, "修正包邮"},
		{3, 2, 45, 90, 1, 0, 9001, "调整价格"},
		{3, 3, 45, 135, 2, 0, 9001, "调整数量"},
		{4, 3, 45, 135, 3, 0, 9001, "更正客户"},
		{4, 3, 45, 135, 3, 100, 9001, "登记部分预付款"},
		{4, 3, 30, 90, 3, 100, 9001, "降价后保留原预付款"},
		{4, 3, 30, 90, 4, 100, 9002, "更换规格"},
	} {
		var rev, token string
		if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT md5((to_jsonb(o)-'finance_actual_cents')::text||'|'|| (SELECT jsonb_agg(to_jsonb(i) ORDER BY id)::text FROM %[1]s.order_items i WHERE i.order_id=o.id)),s.snapshot_json->>'token' FROM %[1]s.orders o JOIN %[1]s.order_freight_snapshots s ON s.order_id=o.id WHERE o.id=$1`, schema), result.ID).Scan(&rev, &token); err != nil {
			t.Fatal(err)
		}
		q = quote(t, result.ID, tc.cid, tc.qty, token, 0, tc.spec)
		paymentStatus := 2
		if tc.deposit > 0 {
			paymentStatus = 71001
		}
		payload["pay_status_id"] = paymentStatus
		payload["prepayment_amount"] = fmt.Sprint(tc.deposit)
		payload["bom_spec_id"] = []string{fmt.Sprint(tc.spec)}
		payload["bom_variant_id"] = []string{fmt.Sprint(tc.spec + 100)}
		payload["edit_revision"] = rev
		payload["order_date"] = "2026-10-23"
		payload["expected_freight_token"] = token
		payload["freight_quote_token"] = q.Token
		payload["freight_override"] = map[string]any{"free_shipping": true}
		payload["shipping_amount"] = "0"
		payload["notes"] = tc.notes
		payload["customer_id"] = tc.cid
		payload["unit_price"] = []string{fmt.Sprint(tc.price)}
		payload["qty"] = []string{fmt.Sprint(tc.qty)}
		rec = request(t, payload)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", tc.notes, rec.Code, rec.Body.String())
		}
		var total, goods, shipping, voucher, tasks, customer, fcid, stock, actual int64
		if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT o.grand_total,o.payment_goods_amount,o.payment_shipping_amount,o.payment_voucher_asset_id,(SELECT count(*) FROM %[1]s.order_edit_followups f WHERE f.order_id=o.id),o.customer_id,s.customer_id,d.deducted_units,a.actual_cents
 FROM %[1]s.orders o JOIN %[1]s.order_items i ON i.order_id=o.id JOIN %[1]s.order_freight_snapshots s ON s.order_id=o.id
 JOIN %[1]s.order_stock_deductions d ON d.order_id=o.id JOIN %[1]s.freight_actual_shipments a ON a.order_id=o.id
 JOIN %[1]s.order_stock_batch_allocations b ON b.order_id=o.id AND b.order_item_id=i.id AND b.allocated_units=2
 JOIN %[1]s.order_shipment_orders h ON h.order_id=o.id AND h.shipment_id=433 AND h.tracking_no='EXP-1'
 JOIN %[1]s.production_plans pp ON pp.id=444 AND pp.status='active'
 JOIN %[1]s.work_orders w ON w.order_nos=o.order_no AND w.status='started' WHERE o.id=$1 AND i.id=$2 AND o.order_date='2026-10-23' AND o.pay_status_id=$3 AND o.prepayment_amount=$4 AND o.shipping_amount=0 AND o.finance_actual_cents IS NULL
 AND (i.line_no>=0 AND $5=9001 OR i.line_no<0 AND $5<>9001 AND i.qty=0 AND i.line_total=0)
 AND EXISTS(SELECT 1 FROM %[1]s.order_items active WHERE active.order_id=o.id AND active.bom_spec_id=$5 AND active.qty=$6 AND active.line_total=o.grand_total)
 AND a.customer_id=3 AND a.billed_cents=600 AND a.revision=1 AND s.snapshot_json->'policy'->>'free_shipping'='true' `, schema), result.ID, item, paymentStatus, tc.deposit, tc.spec, tc.qty).Scan(&total, &goods, &shipping, &voucher, &tasks, &customer, &fcid, &stock, &actual); err != nil {
			t.Fatal(err)
		}
		if total != tc.wantTotal || goods != 0 || shipping != 0 || voucher != 1211 || tasks != tc.tasks || customer != tc.cid || fcid != tc.cid || stock != 2 || actual != 720 {
			t.Fatalf("%s: total %d pay %d/%d voucher %d tasks %d cid %d/%d stock %d actual %d", tc.notes, total, goods, shipping, voucher, tasks, customer, fcid, stock, actual)
		}
	}

	// An archived line should not be converted into a second ownership entitlement.
	mustExecOrderAPITestSQL(t, ctx, pool, fmt.Sprintf(`
 CREATE TABLE IF NOT EXISTS %[1]s.warehouses(code text PRIMARY KEY,customer_id bigint,active boolean,kind text);
 INSERT INTO %[1]s.warehouses(code,customer_id,active,kind) VALUES('test-hold',4,true,'customer_finished');`, schema))
	var activeID int64
	var current string
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT i.id,md5((to_jsonb(o)-'finance_actual_cents')::text||'|'|| (SELECT jsonb_agg(to_jsonb(line) ORDER BY id)::text FROM %[1]s.order_items line WHERE line.order_id=o.id))
 FROM %[1]s.orders o JOIN %[1]s.order_items i ON i.order_id=o.id WHERE o.id=$1 AND i.qty>0`, schema), result.ID).Scan(&activeID, &current); err != nil {
		t.Fatal(err)
	}
	payload["item_id"] = []string{fmt.Sprint(activeID)}
	payload["edit_revision"] = current
	payload["delivery_mode"] = "customer_stock"
	payload["delivery_warehouse_code"] = "test-hold"
	for _, key := range []string{"expected_freight_token", "freight_quote_token", "freight_protocol", "freight_override"} {
		delete(payload, key)
	}
	rec = request(t, payload)
	if rec.Code != http.StatusOK {
		t.Fatalf("switch to customer warehouse: %d %s", rec.Code, rec.Body.String())
	}
	var valid bool
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT (SELECT count(*) FROM %[1]s.customer_stock_entitlements WHERE source_order_id=$1 AND status='active' AND source_order_item_id=$2 AND promised_qty=3)=1
 AND NOT EXISTS(SELECT 1 FROM %[1]s.order_freight_snapshots WHERE order_id=$1)
 AND EXISTS(SELECT 1 FROM %[1]s.freight_actual_shipments WHERE order_id=$1 AND actual_cents=720 AND billed_cents=600)`, schema), result.ID, activeID).Scan(&valid); err != nil || !valid {
		t.Fatalf("wrong customer warehouse ownership or freight facts: %t %v", valid, err)
	}
}
