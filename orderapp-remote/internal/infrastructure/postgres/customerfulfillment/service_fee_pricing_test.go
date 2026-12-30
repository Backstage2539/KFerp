package customerfulfillment

import (
	"context"
	"fmt"
	app "orderapp/internal/application/customerfulfillment"
	"testing"
)

func TestPendingServiceFeeFollowsSettingsUntilBilled(t *testing.T) {
	f := newFulfillmentEditFixture(t)
	ctx := context.Background()
	order := f.request.OrderID
	get := func() app.FulfillmentFeeQuote {
		t.Helper()
		q, err := f.repo.GetFulfillmentOrderFees(ctx, 501, order)
		if err != nil {
			t.Fatal(err)
		}
		return q
	}
	before := get()
	if before.ServiceFeeCents != 300 || before.Freight == nil {
		t.Fatalf("seed fee=%d", before.ServiceFeeCents)
	}
	var frozen bool
	if err := f.pool.QueryRow(ctx, fmt.Sprintf("SELECT quote_json ?| ARRAY['fixed_fee_cents','per_package_fee_cents','service_fee_cents','calculated_service_fee_cents','settings_revision'] FROM %s.fulfillment_order_fee_snapshots WHERE order_id=$1", f.schema), order).Scan(&frozen); err != nil || frozen {
		t.Errorf("service pricing frozen before issue: %v %v", frozen, err)
	}
	save := func(rate int64, inherit bool) {
		t.Helper()
		s, err := f.repo.LoadFulfillmentSettings(ctx, 501)
		if err != nil {
			t.Fatal(err)
		}
		m := s.Modes[0]
		m.FixedFeeCents = rate
		if inherit {
			m.InheritedFields = []string{"fixed_fee_cents"}
		}
		rev := m.ShippingPolicy.Revision
		m.ShippingPolicy.ExpectedRevision = &rev
		s.Modes = []app.FulfillmentModeSettings{m}
		if _, err = f.repo.SaveFulfillmentSettings(ctx, app.SaveFulfillmentSettingsCommand{Actor: "rate-test", ExpectedRevision: s.Revision, Settings: s}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want int64) {
		t.Helper()
		var amt int64
		if err := f.pool.QueryRow(ctx, fmt.Sprintf("SELECT round(amount*100)::bigint FROM %s.customer_fee_items WHERE source_type='order' AND source_id=$1 AND fee_type='direct_ship_service'", f.schema), order).Scan(&amt); err != nil {
			t.Fatal(err)
		}
		q := get()
		if amt != want || q.ServiceFeeCents != want || q.Freight.Token != before.Freight.Token || q.FeeQuoteToken != app.FulfillmentFeeQuoteToken(q) {
			t.Fatalf("want %d, ledger=%d order=%d, freight unchanged=%t", want, amt, q.ServiceFeeCents, q.Freight.Token == before.Freight.Token)
		}
	}
	save(0, false)
	check(0)
	adjust := func(token string) error {
		_, err := f.repo.AdjustFulfillmentOrderFees(ctx, app.AdjustFulfillmentOrderFeesCommand{CustomerID: 501, OrderID: order, ServiceFeeCents: 0, Actor: "staff", Reason: "本单免收", ExpectedQuoteToken: token})
		return err
	}
	if adjust(before.FeeQuoteToken) == nil {
		t.Fatal("stale adjustment accepted")
	}
	defaults := func(rate int64) {
		d, err := f.repo.LoadFulfillmentDefaults(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for i := range d.Modes {
			d.Modes[i].FeeConfigured = true
			d.Modes[i].FixedFeeCents = rate
		}
		if _, err = f.repo.SaveFulfillmentDefaults(ctx, app.SaveFulfillmentDefaultsCommand{Actor: "rate-test", Defaults: d, ExpectedRevision: d.Revision}); err != nil {
			t.Fatal(err)
		}
	}
	defaults(75)
	check(0)
	save(0, true)
	check(75)
	defaults(105)
	check(105)
	if err := adjust(get().FeeQuoteToken); err != nil {
		t.Fatal(err)
	}
	defaults(180)
	check(0)
	v, err := f.svc.FulfillmentOrderEdit(ctx, order)
	if err != nil {
		t.Fatal(err)
	}
	c := editCommand(v)
	c.Items[0].Qty = 5
	preview, err := f.svc.PreviewFulfillmentOrderEdit(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	c.PreviewToken = preview.PreviewToken
	before.Freight = preview.Fees.Freight
	if _, err = f.svc.UpdateFulfillmentOrder(ctx, c); err != nil {
		t.Fatal(err)
	}
	check(0)
}

func TestLegacyServiceFeeBecomesProvisional(t *testing.T) {
	r := seedBillingOrderDates(t)
	ctx := context.Background()
	exec := func(stmt string) {
		t.Helper()
		if _, err := r.pool.Exec(ctx, fmt.Sprintf(stmt, r.schema)); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO %[1]s.customer_fulfillment_settings(customer_id,revision,modes_json) VALUES (840,4,'[{"mode":"on_demand","enabled":true,"fee_configured":true,"fixed_fee_cents":0}]');
 UPDATE %[1]s.customer_fee_items SET amount=0.50 WHERE id=102;
 INSERT INTO %[1]s.fulfillment_order_fee_snapshots(order_id,customer_id,mode,quote_json) VALUES
 (360,840,'on_demand','{"customer_id":840,"fulfillment_mode":"on_demand","settings_revision":3,"package_qty":1,"fixed_fee_cents":0,"per_package_fee_cents":50,"calculated_service_fee_cents":50,"service_fee_cents":50}')`)
	for n := 0; n < 2; n++ {
		if err := r.RefreshLegacyServiceFees(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var amount, other, logs int
	if err := r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT round(sum(amount) FILTER(WHERE id=102)*100),round(sum(amount) FILTER(WHERE id=103)*100),(SELECT count(*) FROM %[1]s.audit_logs WHERE entity_type='fulfillment_order_fees' AND action='reprice') FROM %[1]s.customer_fee_items`, r.schema)).Scan(&amount, &other, &logs); err != nil || amount != 0 || other != 300 || logs != 1 {
		t.Fatalf("target=%d unrelated=%d logs=%d: %v", amount, other, logs, err)
	}
	page, err := r.ListUnbilledCharges(ctx, app.BillingQuery{CustomerID: 840, FeeType: "direct_ship_service"})
	if err != nil || page.Total != 1 || page.Rows[0].SourceID != 103 {
		t.Fatalf("zero remained due %v: %+v", err, page)
	}
}

func TestLegacyServiceFeeProtectionAndDraft(t *testing.T) {
	ctx := context.Background()
	r := seedBillingOrderDates(t)
	exec := func(stmt string) {
		t.Helper()
		if _, err := r.pool.Exec(ctx, fmt.Sprintf(stmt, r.schema)); err != nil {
			t.Fatal(err)
		}
	}
	exec(`
 ALTER TABLE %[1]s.orders ADD COLUMN IF NOT EXISTS resolution_status text NOT NULL DEFAULT 'open';
 ALTER TABLE %[1]s.customer_fee_items ADD COLUMN IF NOT EXISTS resolution_credit_cents bigint NOT NULL DEFAULT 0;
 CREATE TABLE IF NOT EXISTS %[1]s.finance_settings(id bigint,closing_mode text);
 CREATE TABLE IF NOT EXISTS %[1]s.finance_monthly_reports(month text,status text);
 CREATE TABLE IF NOT EXISTS %[1]s.order_resolution_fee_events(source_id bigint);
 INSERT INTO %[1]s.customer_fulfillment_settings(customer_id,revision,modes_json) VALUES (840,4,'[{"mode":"on_demand","enabled":true,"fee_configured":true,"fixed_fee_cents":0}]');
 INSERT INTO %[1]s.fulfillment_order_fee_snapshots(order_id,customer_id,mode,quote_json) VALUES
 (360,840,'on_demand','{"customer_id":840,"fulfillment_mode":"on_demand","settings_revision":3,"package_qty":1,"fixed_fee_cents":200,"per_package_fee_cents":0,"calculated_service_fee_cents":200,"service_fee_cents":200}')`)
	for _, tc := range []struct{ name, protect, restore string }{
		{"manual", "UPDATE %[1]s.fulfillment_order_fee_snapshots SET quote_json=quote_json || '{\"adjustment_reason\":\"原单约定\"}'::jsonb", "UPDATE %[1]s.fulfillment_order_fee_snapshots SET quote_json=quote_json-'adjustment_reason'"},
		{"closed period", "INSERT INTO %[1]s.finance_monthly_reports VALUES('2026-12','closed')", "DELETE FROM %[1]s.finance_monthly_reports"},
		{"credit", "UPDATE %[1]s.customer_fee_items SET resolution_credit_cents=30 WHERE id=102", "UPDATE %[1]s.customer_fee_items SET resolution_credit_cents=0 WHERE id=102"},
		{"resolution", "INSERT INTO %[1]s.order_resolution_fee_events VALUES(102)", "DELETE FROM %[1]s.order_resolution_fee_events"},
		{"cancelled", "UPDATE %[1]s.orders SET is_void=true WHERE id=360", "UPDATE %[1]s.orders SET is_void=false WHERE id=360"},
		{"closed order", "UPDATE %[1]s.orders SET resolution_status='closed' WHERE id=360", "UPDATE %[1]s.orders SET resolution_status='open' WHERE id=360"},
	} {
		exec(tc.protect)
		if err := r.RefreshLegacyServiceFees(ctx); err != nil {
			t.Fatal(err)
		}
		var cents int
		if err := r.pool.QueryRow(ctx, fmt.Sprintf("SELECT round(amount*100)::bigint FROM %s.customer_fee_items WHERE id=102", r.schema)).Scan(&cents); err != nil || cents != 200 {
			t.Fatalf("%s lost original fee %d %v", tc.name, cents, err)
		}
		exec(tc.restore)
	}
	exec(`INSERT INTO %[1]s.customer_settlement_batches(id,customer_id,settlement_no,period_from,period_to,status,total_amount) VALUES(710,840,'SET-DRAFT','2026-12-01','2026-12-31','draft',2);
 UPDATE %[1]s.customer_fee_items SET status='settled',settlement_batch_id=710 WHERE id=102`)
	if err := r.RefreshLegacyServiceFees(ctx); err != nil {
		t.Fatal(err)
	}
	var cents int
	if err := r.pool.QueryRow(ctx, fmt.Sprintf("SELECT round(amount*100)::bigint FROM %s.customer_fee_items WHERE id=102", r.schema)).Scan(&cents); err != nil || cents != 0 {
		t.Fatalf("draft fee %d %v", cents, err)
	}
}
