package customerfulfillment

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"

	app "orderapp/internal/application/customerfulfillment"
	"orderapp/internal/infrastructure/postgres/authz"
	"orderapp/internal/infrastructure/postgres/bom"
	"orderapp/internal/infrastructure/postgres/catalog"
	"orderapp/internal/infrastructure/postgres/company"
	"orderapp/internal/infrastructure/postgres/core"
	"orderapp/internal/infrastructure/postgres/costing"
	pg "orderapp/internal/infrastructure/postgres/customerfulfillment"
	"orderapp/internal/infrastructure/postgres/customerportal"
	"orderapp/internal/infrastructure/postgres/materials"
)

func TestDirectShipServiceFeeAtBillingHTTP(t *testing.T) {
	dsn := os.Getenv("ORDERAPP_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set ORDERAPP_TEST_DATABASE_URL for the isolated billing API test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	schema := fmt.Sprintf("test_billing_service_fee_%d", time.Now().UnixNano())
	if _, err = pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE") })
	for _, setup := range []func(context.Context, *pgxpool.Pool, string) error{
		core.EnsureSchema, company.EnsureSchema, authz.EnsureSchema, customerportal.EnsureSchema,
		materials.EnsureSchema, bom.EnsureSchema, catalog.EnsureSchema, costing.EnsureSchema, pg.EnsureSchema,
	} {
		if err = setup(ctx, pool, schema); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = pool.Exec(ctx, fmt.Sprintf(`
 CREATE TABLE %[1]s.audit_logs(id bigserial PRIMARY KEY,ts timestamptz DEFAULT now(),actor text,entity_type text,entity_id bigint,action text,field text,old_value text,new_value text,meta jsonb);
 INSERT INTO %[1]s.customers(id,name,active) VALUES(871,'服务费出账测试',true);
 INSERT INTO %[1]s.customer_service_capabilities(customer_id,capability_code,enabled) VALUES(871,'settlement',true);
 INSERT INTO %[1]s.orders(id,order_no,customer_id,portal_service_code,order_date,grand_total) VALUES(11,'SO-FEE-11',871,'direct_ship','2026-12-29',0);
`, schema)); err != nil {
		t.Fatal(err)
	}
	repo := pg.NewRepository(pool, schema)
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("operator_employee", "service-fee-tester")
			return next(c)
		}
	})
	RegisterRoutes(e, Dependencies{CustomerFulfillment: app.NewService(repo)})
	call := func(method, path, body string, want int, dst any) {
		t.Helper()
		req := httptest.NewRequest(method, "/api/customer-fulfillment/871/"+path, strings.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		w := httptest.NewRecorder()
		e.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		if dst != nil {
			if err := json.Unmarshal(w.Body.Bytes(), dst); err != nil {
				t.Fatal(err)
			}
		}
	}
	setFee := func(revision, cents int) {
		t.Helper()
		call("PUT", "settings", fmt.Sprintf(`{"expected_revision":%d,"modes":[{"mode":"on_demand","enabled":true,"fee_configured":true,"fixed_fee_cents":%d,"shipping_free":true}]}`, revision, cents), 200, nil)
	}
	setFee(0, 50)
	q := app.FulfillmentFeeQuote{CustomerID: 871, FulfillmentMode: "on_demand", SettingsRevision: 1, PackageQty: 1, FixedFeeCents: 50, CalculatedServiceFeeCents: 50, ServiceFeeCents: 50}
	q.FeeQuoteToken = app.FulfillmentFeeQuoteToken(q)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err = repo.SaveFulfillmentOrderFeesTx(ctx, tx, 871, 11, 0, "on_demand", q, "tester"); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	const unbilled = "billing/unbilled?fee_type=direct_ship_service"
	var page app.BillingPage
	call("GET", unbilled, "", 200, &page)
	if len(page.Rows) != 1 || page.Rows[0].DueCents != 50 || page.Rows[0].ServiceFee == nil {
		t.Fatalf("initial service fee: %+v", page)
	}
	checkBasis := func(fee *app.BillingServiceFee, revision int64) {
		t.Helper()
		if fee == nil || fee.Mode != "on_demand" || fee.PricingSource != "current" || fee.SettingsRevision != revision || fee.ServiceFeeCents != 50 {
			t.Fatalf("wrong pricing basis for revision %d: %+v", revision, fee)
		}
	}
	checkBasis(page.Rows[0].ServiceFee, 1)
	sources := fmt.Sprintf(`[{"charge_type":"direct_ship_service","source_type":"customer_fee_item","source_id":%d}]`, page.Rows[0].SourceID)
	preview := func(revision int64) app.BillingPreview {
		t.Helper()
		var p app.BillingPreview
		call("POST", "settlements/preview", `{"sources":`+sources+`}`, 200, &p)
		if p.TotalAmountCents != 50 || len(p.Lines) != 1 || p.PreviewVersion == "" || p.Lines[0].Detail == nil {
			t.Fatalf("preview: %+v", p)
		}
		checkBasis(p.Lines[0].Detail.ServiceFee, revision)
		return p
	}
	issue := func(version string, want int) app.BillingBill {
		t.Helper()
		var bill app.BillingBill
		call("POST", "settlements/issue", fmt.Sprintf(`{"sources":%s,"preview_version":%q,"idempotency_key":"service-issue-871"}`, sources, version), want, &bill)
		return bill
	}
	checkBalances := func(open, issued int64) {
		t.Helper()
		var balance app.BillingTotals
		call("GET", "billing/summary", "", 200, &balance)
		var order app.FulfillmentFeeQuote
		call("GET", "orders/11/fees", "", 200, &order)
		if balance.UnbilledCents != open || balance.IssuedCents != issued || balance.TotalUnpaidCents != open+issued || order.ServiceFeeCents != open+issued {
			t.Fatalf("inconsistent fee: order=%d summary=%+v, want open=%d issued=%d", order.ServiceFeeCents, balance, open, issued)
		}
	}
	checkBalances(50, 0)
	before := preview(1)
	setFee(1, 0)
	var free app.BillingPage
	call("GET", unbilled, "", 200, &free)
	if free.Total != 0 || free.FulfillmentCents != 0 || len(free.Rows) != 0 {
		t.Fatalf("waived service fee still billable: %+v", free)
	}
	checkBalances(0, 0)
	issue(before.PreviewVersion, 409)

	// The amount is back to 50 cents but the reviewed pricing revision has changed.
	setFee(2, 50)
	after := preview(3)
	if after.PreviewVersion == before.PreviewVersion {
		t.Fatal("preview ignored service fee revision")
	}
	issue(before.PreviewVersion, 409)
	bill := issue(after.PreviewVersion, 200)
	setFee(3, 0)
	checkBalances(0, 50)
	var saved app.BillingBill
	call("GET", fmt.Sprintf("billing/bills/%d", bill.BatchID), "", 200, &saved)
	if saved.TotalAmountCents != 50 || len(saved.Lines) != 1 || saved.Lines[0].DueCents != 50 || saved.Lines[0].Detail == nil {
		t.Fatalf("issued service fee changed: %+v", saved)
	}
	checkBasis(saved.Lines[0].Detail.ServiceFee, 3)
	var changes, repriced, issues int
	err = pool.QueryRow(ctx, fmt.Sprintf(`
 SELECT count(*) FILTER (WHERE entity_type='customer_fulfillment_settings' AND entity_id=871 AND action='save'),
        count(*) FILTER (WHERE entity_type='fulfillment_order_fees' AND entity_id=11 AND action='reprice' AND field='service_fee_cents'),
        count(*) FILTER (WHERE entity_type='customer_fulfillment_settlement' AND action='issue')
 FROM %s.audit_logs WHERE actor='service-fee-tester'`, schema)).Scan(&changes, &repriced, &issues)
	if err != nil || changes != 4 || repriced != 2 || issues != 1 {
		t.Fatalf("audit settings=%d repriced=%d issues=%d error=%v", changes, repriced, issues, err)
	}
}
