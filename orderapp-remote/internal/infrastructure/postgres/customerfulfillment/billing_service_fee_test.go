package customerfulfillment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerfulfillment"
	fulfillmenthttp "orderapp/internal/interfaces/http/customerfulfillment"
)

func TestBillingServiceFeePreviewIncludesPricingBasis(t *testing.T) {
	version := func(source string, revision, defaults int) string {
		t.Helper()
		var detail app.BillingLineDetail
		if err := json.Unmarshal([]byte(fmt.Sprintf(`{"order_id":1,"charge_type":"direct_ship_service","service_fee":{"pricing_source":%q,"settings_revision":%d,"defaults_revision":%d,"service_fee_cents":200}}`, source, revision, defaults)), &detail); err != nil {
			t.Fatal(err)
		}
		return billingPreviewDetailVersion(&detail)
	}
	current := version("current", 3, 4)
	if current == version("manual", 3, 4) || current == version("current", 4, 4) || current == version("current", 3, 5) {
		t.Fatal("same-price change in service fee basis did not invalidate preview")
	}
}

func TestBillingServiceFeeFrozenAtIssueHTTP(t *testing.T) {
	r := seedBillingOrderDates(t)
	ctx := context.Background()
	exec := func(sql string) {
		t.Helper()
		if _, err := r.pool.Exec(ctx, strings.ReplaceAll(sql, "@.", r.schema+".")); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO @.customer_fulfillment_settings(customer_id,revision,modes_json) VALUES
	 (840,3,'[{"mode":"on_demand","enabled":true,"fee_configured":true,"fixed_fee_cents":200,"inherited_fields":[]}]');
	 INSERT INTO @.fulfillment_order_fee_snapshots(order_id,customer_id,mode,quote_json) VALUES
	 (360,840,'on_demand','{"customer_id":840,"fulfillment_mode":"on_demand","settings_revision":3,"package_qty":1,"fixed_fee_cents":200,"per_package_fee_cents":0,"calculated_service_fee_cents":200,"service_fee_cents":200,"fee_quote_token":"private"}')`)
	if err := r.RefreshLegacyServiceFees(ctx); err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	fulfillmenthttp.RegisterRoutes(e, fulfillmenthttp.Dependencies{CustomerFulfillment: app.NewService(r)})
	request := func(path string, data any, status int, result any) {
		t.Helper()
		method := http.MethodGet
		if data != nil {
			method = http.MethodPost
		}
		body, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, "/api/customer-fulfillment/840/"+path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != status || strings.Contains(rec.Body.String(), "private") {
			t.Fatalf("%s status=%d, unexpected response: %.180q", path, rec.Code, rec.Body.String())
		}
		if result != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), result); err != nil {
				t.Fatal(err)
			}
		}
	}
	cmd := app.BillingPreviewCommand{Sources: []app.BillingSource{
		{ChargeType: "direct_ship_service", SourceType: "customer_fee_item", SourceID: 102},
		{ChargeType: "shipping", SourceType: "customer_fee_item", SourceID: 101},
	}}
	type result struct {
		app.BillingPreview
		BatchID int64 `json:"batch_id"`
	}
	check := func(path string, body any, revision int64) result {
		t.Helper()
		var res result
		request(path, body, 200, &res)
		if res.TotalAmountCents != 1830 || len(res.Lines) != 2 {
			t.Fatalf("%s unexpected total or lines %+v", path, res)
		}
		for _, l := range res.Lines {
			if l.Detail == nil {
				t.Fatalf("%s missing detail on fee %d", path, l.SourceID)
			}
			fee := l.Detail.ServiceFee
			if l.SourceID == 102 && revision > 0 {
				if fee == nil || fee.PricingSource != "current" || fee.SettingsRevision != revision || fee.ServiceFeeCents != 200 {
					t.Fatalf("%s expected service fee revision %d, got %+v", path, revision, fee)
				}
			} else if fee != nil {
				t.Fatalf("%s leaked pricing onto freight or historic line %+v", path, fee)
			}
		}
		return res
	}
	first := check("settlements/preview", cmd, 3)
	exec("UPDATE @.customer_fulfillment_settings SET revision=4 WHERE customer_id=840")
	issue := app.IssueBillingCommand{BillingPreviewCommand: cmd, PreviewVersion: first.PreviewVersion, IdempotencyKey: "service-fee-840"}
	request("settlements/issue", issue, 409, nil)
	var count int
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM "+r.schema+".customer_settlement_lines").Scan(&count); err != nil || count != 0 {
		t.Fatalf("preview or stale issue persisted %d lines, err %v", count, err)
	}
	issue.PreviewVersion = check("settlements/preview", cmd, 4).PreviewVersion
	bill := check("settlements/issue", issue, 4)
	path := fmt.Sprintf("billing/bills/%d", bill.BatchID)
	exec(`UPDATE @.customer_fulfillment_settings SET revision=5,modes_json=jsonb_set(modes_json,'{0,fixed_fee_cents}','0') WHERE customer_id=840`)
	check(path, nil, 4)
	check("settlements/issue", issue, 4)
	exec("UPDATE @.customer_settlement_lines SET detail_snapshot=detail_snapshot-'service_fee' WHERE source_id=102")
	check(path, nil, 0)
	exec("UPDATE @.customer_settlement_lines SET detail_snapshot=NULL WHERE source_id=102")
	check(path, nil, 0)
}

func TestBillingServiceFeeIssuedLineProtectsInconsistentSource(t *testing.T) {
	r := seedBillingOrderDates(t)
	ctx := context.Background()
	cmd := app.BillingPreviewCommand{CustomerID: 840, Sources: []app.BillingSource{{ChargeType: "direct_ship_service", SourceType: "customer_fee_item", SourceID: 102}}}
	p, err := r.PreviewBilling(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	issue := app.IssueBillingCommand{BillingPreviewCommand: cmd, PreviewVersion: p.PreviewVersion, IdempotencyKey: "protected-service-fee"}
	original, err := r.IssueBilling(ctx, issue)
	if err != nil {
		t.Fatal(err)
	}
	// An old import can leave the fee's status or batch reference out of
	// sync. Neither is grounds to release a confirmed settlement line.
	for _, batch := range []int64{original.BatchID, 0} {
		if _, err := r.pool.Exec(ctx, fmt.Sprintf("UPDATE %s.customer_fee_items SET status='unsettled',settlement_batch_id=$1 WHERE id=102", r.schema), batch); err != nil {
			t.Fatal(err)
		}
		if _, err := r.PreviewBilling(ctx, cmd); err == nil {
			t.Errorf("issued service charge returned to preview with batch %d", batch)
		}
		issue.IdempotencyKey = fmt.Sprintf("changed-service-%d", batch)
		if _, err := r.IssueBilling(ctx, issue); err == nil {
			t.Fatal("issued the same service charge twice")
		}
	}
	got, err := r.GetIssuedBill(ctx, 840, original.BatchID)
	if err != nil || len(got.Lines) != 1 || got.Lines[0].SourceID != 102 || got.TotalAmountCents != 200 {
		t.Fatalf("original service charge lost: %+v err=%v", got, err)
	}
}
