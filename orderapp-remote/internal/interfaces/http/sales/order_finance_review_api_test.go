package sales

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/labstack/echo/v4"
	"net/http"
	"net/http/httptest"
	"orderapp/internal/infrastructure/postgres/orderreview"
	"orderapp/internal/infrastructure/postgres/receipts"
	"testing"

	freightdomain "orderapp/internal/domain/freight"
	freightpg "orderapp/internal/infrastructure/postgres/freight"
	postgressales "orderapp/internal/infrastructure/postgres/sales"
)

// Exercise the full HTTP -> SaveOrder -> PostgreSQL path with freight-v2
// snapshots. Every order and receipt here belongs to the isolated test schema.
func TestOrderFinanceReviewAPI(t *testing.T) {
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
INSERT INTO %[1]s.pay_statuses(id,name) VALUES(71001,'预付款（付款未完成）'),(71002,'已收款');
`, schema))
	fr := freightpg.NewRepository(pool, schema)
	if err := fr.EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}

	mustExecOrderAPITestSQL(t, ctx, pool, fmt.Sprintf(`
 CREATE TABLE IF NOT EXISTS %[1]s.production_plan_items(production_plan_id bigint,order_nos text);
 CREATE TABLE IF NOT EXISTS %[1]s.production_plans(id bigint,status text);
 CREATE TABLE IF NOT EXISTS %[1]s.work_orders(order_nos text,status text);
 CREATE TABLE IF NOT EXISTS %[1]s.produce_running_items(order_nos text);
 CREATE TABLE IF NOT EXISTS %[1]s.produce_batch_order_items(batch_id bigint,order_id bigint);
 CREATE TABLE IF NOT EXISTS %[1]s.produce_batches(batch_id bigint,status text);
  CREATE TABLE IF NOT EXISTS %[1]s.customer_settlement_lines(id bigint,source_type text,source_id bigint,reversed_at timestamptz,settlement_batch_id bigint);
 CREATE TABLE IF NOT EXISTS %[1]s.customer_settlement_payment_line_allocations(payment_id bigint,line_id bigint,amount_cents bigint);
 CREATE TABLE IF NOT EXISTS %[1]s.finance_monthly_reports(month text primary key,status text,updated_at timestamptz);
 CREATE TABLE IF NOT EXISTS %[1]s.finance_adjustments(id bigserial primary key,month text,type text,amount numeric,reason text,note text,actor text);
 ALTER TABLE %[1]s.orders ADD COLUMN IF NOT EXISTS resolution_credit_cents bigint default 0;
 INSERT INTO %[1]s.sales_order_assets(id,kind,object_key,created_by) VALUES(99,'payment_voucher','sample','测试员');
 `, schema))
	if err := receipts.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	if err := orderreview.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	e := newOrderAPITestEcho(pool, schema)
	admin := false
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if admin {
				c.Set("basic_auth_admin", true)
			}
			return next(c)
		}
	})
	call := func(method, path string, body any, code int) map[string]any {
		t.Helper()
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != code {
			t.Fatalf("%s %s: want %d got %d %s", method, path, code, rec.Code, rec.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	const path = "/api/finance/order-reviews"
	const post = http.MethodPost
	call("GET", path, nil, 403)
	call(post, path, nil, 403)
	admin = true
	prior := ""
	var id int64
	amount := int64(600)
	yes := true
	payload := map[string]any{"order_date": "2026-12-26", "customer_id": 3, "pay_status_id": 2, "payment_method": "微信支付", "payment_voucher_asset_id": 99, "ship_status_id": 1,
		"product_id": []string{"7"}, "parent_product_id": []string{"7"}, "bom_spec_id": []string{"9001"}, "bom_variant_id": []string{"9101"}, "item_name": []string{"付款回归测试"}, "tier_id": []string{"manual"}, "unit_price": []string{"50"}, "qty": []string{"2"}, "freight_protocol": freightdomain.OrderProtocol}
	quote := func(override freightdomain.Override, shipping string) {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if id > 0 {
			var stored freightdomain.Snapshot
			if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT snapshot_json FROM %s.order_freight_snapshots WHERE order_id=$1", schema), id).Scan(&stored); err != nil {
				t.Fatal(err)
			}
			prior = stored.Token
		}
		q, err := fr.QuoteOrderTx(ctx, tx, 3, id, prior, freightdomain.Destination{}, []freightpg.WeightItem{{ProductID: 7, BomSpecID: 9001, BomVariantID: 9101, Qty: 2}}, &override)
		if err != nil {
			t.Fatal(err)
		}
		payload["freight_quote_token"], payload["expected_freight_token"], payload["freight_override"], payload["shipping_amount"] = q.Token, prior, override, shipping
		prior = q.Token
		if id > 0 {
			rev, err := postgressales.CurrentOrderEditRevisionTx(ctx, tx, schema, id)
			if err != nil {
				t.Fatal(err)
			}
			payload["edit_id"], payload["edit_revision"] = id, rev
		}
	}
	row := func(status string, cents float64, actual any) map[string]any {
		t.Helper()
		out := call("GET", path+"?month=2026-12&status="+status, nil, 200)
		if out["total"] != float64(1) {
			t.Fatalf("wrong count %v", out)
		}
		item := out["items"].([]any)[0].(map[string]any)
		review := item["finance_review"].(map[string]any)
		if item["receivable_cents"] != cents || review["actual_cents"] != actual || item["receipt_count"] != float64(0) || item["voucher_url"] != "/assets/sample" {
			t.Fatalf("wrong review %v", item)
		}
		return item
	}
	decide := func(item map[string]any, action string, code int) {
		t.Helper()
		v := map[string]any{"order_id": id, "edit_revision": item["edit_revision"], "actual_cents": 10000, "correction_id": item["finance_review"].(map[string]any)["correction_id"], "note": "已核对实际流水"}
		call(post, path, map[string]any{"action": action, "items": []any{v}}, code)
	}
	quote(freightdomain.Override{ManualAmountCents: &amount}, "6")
	id = int64(call(post, "/api/order", payload, 200)["order_id"].(float64))
	before := row("pending", 10600, nil)
	mustExecOrderAPITestSQL(t, ctx, pool, fmt.Sprintf("INSERT INTO %s.finance_monthly_reports(month,status) VALUES ('2026-11','closed')", schema))
	quote(freightdomain.Override{ManualAmountCents: &amount}, "6")
	payload["order_date"] = "2026-11-30"
	call(post, "/api/order", payload, 409)
	payload["order_date"] = "2026-12-26"
	free := freightdomain.Override{FreeShipping: &yes}
	quote(free, "0")
	call(post, "/api/order", payload, 200)
	decide(before, "confirm", 409)
	current := row("pending", 10000, nil)
	quote(free, "0")
	decide(current, "confirm", 200)
	payload["notes"] = "改备注"
	call(post, "/api/order", payload, 409)
	payload["submit_correction"] = true
	result := call(post, "/api/order", payload, 200)
	if result["correction_id"] == nil {
		t.Fatalf("missing correction %v", result)
	}
	pending := row("pending", 10000, float64(10000))
	if pending["notes"] == "改备注" {
		t.Fatal("premature approval")
	}
	if err := orderreview.CheckClosing(ctx, pool, schema, "2026-12"); err == nil {
		t.Fatal("pending correction must block closing")
	}
	decide(pending, "reject", 200)
	if item := row("confirmed", 10000, float64(10000)); item["notes"] == "改备注" {
		t.Fatal("rejected change was applied")
	}
	call(post, "/api/order", payload, 200)
	pending = row("pending", 10000, float64(10000))
	decide(pending, "approve", 200)
	approved := row("confirmed", 10000, float64(10000))
	if approved["notes"] != "改备注" {
		t.Fatal(approved)
	}
	decide(pending, "approve", 409)
	mustExecOrderAPITestSQL(t, ctx, pool, fmt.Sprintf("INSERT INTO %s.finance_monthly_reports(month,status) VALUES ('2026-12','closed')", schema))
	quote(free, "0")
	payload["discount_amount"] = "2"
	call(post, "/api/order", payload, 200)
	correction := row("correction", 10000, float64(10000))
	decide(correction, "adjust", 200)
	row("closed", 10000, float64(10000))
	var delta int
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT amount FROM %s.finance_adjustments WHERE month='2026-12'", schema)).Scan(&delta); err != nil || delta != -2 {
		t.Fatalf("closed adjustment amount=%d err=%v", delta, err)
	}
}
