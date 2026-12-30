package freight

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	domain "orderapp/internal/domain/freight"
	"orderapp/internal/domain/shippingreturn"
)

func TestStockConversionKeepsOriginalFreight(t *testing.T) {
	dsn := os.Getenv("ORDERAPP_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("ORDERAPP_TEST_DATABASE_URL required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s := fmt.Sprintf("test_stock_freight_%d", time.Now().UnixNano())
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, strings.ReplaceAll(sql, "@", s), args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE SCHEMA @")
	defer exec("DROP SCHEMA @ CASCADE")
	exec(`
CREATE TABLE @.customers(id bigint PRIMARY KEY,name text);
CREATE TABLE @.orders(id bigint PRIMARY KEY,order_no text,customer_id bigint,ship_tracking_no text,logistics_company_id bigint,is_void bool DEFAULT false,
 portal_service_code text DEFAULT 'direct_ship',fulfillment_mode text DEFAULT 'stock',pay_status_id bigint,payment_shipping_amount numeric,payment_goods_amount numeric,
 shipping_amount numeric DEFAULT 27.10,grand_total numeric DEFAULT 1059.10,resolution_credit_cents bigint DEFAULT 103200,resolution_shipping_credit_cents bigint DEFAULT 0);
CREATE TABLE @.order_shipping_trackings(order_id bigint,tracking_no text);
CREATE TABLE @.pay_statuses(id bigint,name text);
CREATE TABLE @.shipping_fee_templates(id bigint, revision bigint, name text,active bool,packaging_weight_g bigint,rules_json jsonb);
CREATE TABLE @.customer_fulfillment_settings(customer_id bigint,modes_json jsonb);
CREATE TABLE @.fulfillment_order_fee_snapshots(order_id bigint PRIMARY KEY,customer_id bigint,mode text,quote_json jsonb);
CREATE TABLE @.customer_settlement_batches(id bigint,customer_id bigint,status text,paid_at timestamptz);
CREATE TABLE @.customer_fee_items(id bigserial,customer_id bigint,source_type text,source_id bigint,fee_type text,amount numeric,note text,status text DEFAULT 'unsettled',settlement_batch_id bigint DEFAULT 0);
CREATE TABLE @.audit_logs(actor text,entity_type text,entity_id bigint,action text,field text,old_value text,new_value text,meta jsonb);
INSERT INTO @.customers VALUES(8,'test');
INSERT INTO @.orders(id,order_no,customer_id,ship_tracking_no,logistics_company_id) VALUES (1,'A',8,'TRACK',7),(2,'B',8,'',7);
`)
	r := NewRepository(pool, s)
	if err := r.EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	q := domain.Snapshot{Protocol: domain.OrderProtocol, Policy: domain.Policy{CustomerID: 8, Scene: "sale"}, ChargeMode: "auto_current", SurchargeCents: 120, CurrentReceivableCents: 2710}
	q.Token = domain.Token(q)
	raw, _ := json.Marshal(q)
	exec(`INSERT INTO @.order_freight_snapshots(order_id,customer_id,snapshot_json,created_by) SELECT id,customer_id,$1::jsonb,'test' FROM @.orders`, raw)
	exec(`INSERT INTO @.fulfillment_order_fee_snapshots SELECT id,customer_id,'stock',jsonb_build_object('customer_id',customer_id,'fulfillment_mode','stock','shipping_fee_cents',2710,'freight',$1::jsonb) FROM @.orders`, raw)

	for _, tc := range []struct{ name, change string }{
		{"ordinary sale", "UPDATE @.orders SET portal_service_code='product_order'"},
		{"on demand", "UPDATE @.orders SET fulfillment_mode='on_demand'"},
		{"partial credit", "UPDATE @.orders SET resolution_credit_cents=103199"},
		{"freight also credited", "UPDATE @.orders SET resolution_shipping_credit_cents=100"},
		{"different customer", "UPDATE @.fulfillment_order_fee_snapshots SET customer_id=9"},
		{"different order", "UPDATE @.order_freight_snapshots SET snapshot_json=jsonb_set(snapshot_json,'{order_id}','7')"},
		{"different sale scene", "UPDATE @.order_freight_snapshots SET snapshot_json=jsonb_set(snapshot_json,'{policy,scene}','\"stock\"')"},
		{"different freight", "UPDATE @.fulfillment_order_fee_snapshots SET quote_json=jsonb_set(quote_json,'{freight,token}','\"other\"')"},
		{"different nested charge", "UPDATE @.fulfillment_order_fee_snapshots SET quote_json=jsonb_set(quote_json,'{freight,current_receivable_cents}','2700')"},
		{"different amount", "UPDATE @.fulfillment_order_fee_snapshots SET quote_json=jsonb_set(quote_json,'{shipping_fee_cents}','2700')"},
		{"no service snapshot", "DELETE FROM @.fulfillment_order_fee_snapshots"},
		{"legacy schema", "ALTER TABLE @.fulfillment_order_fee_snapshots RENAME TO old_snapshots"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			if _, err = tx.Exec(ctx, strings.ReplaceAll(tc.change, "@", s)); err != nil {
				t.Fatal(err)
			}
			reason, err := r.ConfirmActualCostTx(ctx, tx, 1, 7, "TRACK", 3500, "single", "test")
			if err != nil || !strings.Contains(reason, "实际成本") {
				t.Fatalf("ordinary adjustment %q, %v", reason, err)
			}
			var delta int64
			if err = tx.QueryRow(ctx, "SELECT delta_cents FROM "+s+".freight_actual_entries").Scan(&delta); err != nil || delta != 910 {
				t.Fatalf("delta=%d, err=%v", delta, err)
			}
		})
	}

	b, err := r.PreviewImport(ctx, 7, "test", "test.xlsx", []ImportRow{{RowNo: 1, TrackingNo: "TRACK", ActualCents: 3500}}, "test")
	if err != nil || len(b.Rows) != 1 || b.Rows[0].Error != "" || b.Rows[0].DeltaCents != 0 || b.Rows[0].FinalReceivableCents != 2710 || b.Rows[0].FreeShipping || !strings.Contains(b.Rows[0].ConfirmationReason, "保留原运费") {
		t.Fatalf("preview %+v, %v", b, err)
	}
	if _, err = r.ConfirmImport(ctx, b.ID, "test"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			_, e := r.ConfirmShippingReturnCostsTx(ctx, tx, 2, 7, []shippingreturn.Row{{ID: 8, TrackingNo: "X", ActualCents: 300}, {ID: 9, TrackingNo: "Y", ActualCents: 700}}, "test")
			return e
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	views, err := r.OrderViews(ctx, pool, []int64{1, 2})
	if err != nil {
		t.Fatal(err)
	}
	for id, cost := range map[int64]int64{1: 3500, 2: 1000} {
		v := views[id]
		if v == nil || v.ActualCostCents == nil || *v.ActualCostCents != cost || v.FinalReceivableCents == nil || *v.FinalReceivableCents != 2710 || v.ReceivedFreightCents != 0 || v.DueFreightCents != 2710 || !strings.Contains(v.ActualConfirmationReason, "保留原运费") {
			t.Fatalf("order %d: %+v", id, v)
		}
	}
	var entries, fees int
	if err = pool.QueryRow(ctx, fmt.Sprintf("SELECT count(*),(SELECT count(*) FROM %[1]s.customer_fee_items) FROM %[1]s.freight_actual_entries WHERE delta_cents=0", s)).Scan(&entries, &fees); err != nil || entries != 3 || fees != 0 {
		t.Fatalf("entries=%d, fees=%d, err=%v", entries, fees, err)
	}
}
