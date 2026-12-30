package customerfulfillment

import (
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

func TestIssuedBillingCargoHTTP(t *testing.T) {
	r := seedBillingOrderDates(t)
	ctx := context.Background()
	exec := func(sql string) {
		t.Helper()
		if _, err := r.pool.Exec(ctx, strings.ReplaceAll(sql, "@.", r.schema+".")); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO @.order_items(order_id,line_no,item_name,spec,qty,unit,unit_price,line_total) VALUES
        (360,1,'原商品','454g',2.000,'袋',516,1032),
        (360,2,'赠品','4g',1,'袋',0,0),
        (360,3,'非发货行','4g',0,'袋',0,0),
        (361,1,'异客商品','454g',4,'袋',40,160),
        (362,1,'另一单商品','227g',3,'盒',4,12);
        UPDATE @.orders SET receiver_address='出账时地址' WHERE id=360`)
	cmd := app.BillingPreviewCommand{CustomerID: 840, Sources: []app.BillingSource{
		{ChargeType: "shipping", SourceType: "customer_fee_item", SourceID: 101},
		{ChargeType: "direct_ship_service", SourceType: "customer_fee_item", SourceID: 102},
		{ChargeType: "direct_ship_service", SourceType: "customer_fee_item", SourceID: 103},
	}}
	issue := func(p app.BillingPreview) (app.BillingBill, error) {
		return r.IssueBilling(ctx, app.IssueBillingCommand{BillingPreviewCommand: cmd, PreviewVersion: p.PreviewVersion, IdempotencyKey: "cargo-once"})
	}
	preview := func() app.BillingPreview {
		t.Helper()
		p, err := r.PreviewBilling(ctx, cmd)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := preview()
	if s := strings.Join(app.BillingDetailText(*p.Lines[0].Detail), " "); !strings.Contains(s, "原商品 454g × 2袋、赠品 4g × 1袋") || strings.Contains(s, "单价") {
		t.Fatalf("freight preview missing non-priced cargo: %q", s)
	}
	exec("UPDATE @.order_items SET item_name='出账货物' WHERE order_id=360 AND line_no=1")
	if _, err := issue(p); err == nil || !strings.Contains(err.Error(), "preview changed") {
		t.Fatalf("accepted stale cargo preview: %v", err)
	}
	b, err := issue(preview())
	if err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE @.orders SET receiver_address='当前地址' WHERE id=360;
    UPDATE @.order_items SET item_name='当前货物' WHERE order_id=360 AND line_no=1`)
	e := echo.New()
	fulfillmenthttp.RegisterRoutes(e, fulfillmenthttp.Dependencies{CustomerFulfillment: app.NewService(r)})
	read := func() map[int64]*app.BillingLineDetail {
		t.Helper()
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/customer-fulfillment/840/billing/bills/%d", b.BatchID), nil))
		var got app.BillingBill
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 200 || got.TotalAmountCents != 2130 || got.DueAmountCents != 2130 || len(got.Lines) != 3 {
			t.Fatalf("issued bill HTTP %d: %+v %v", rec.Code, got, err)
		}
		for _, leak := range []string{"异客商品", "非发货行", "unit_price", "line_total", "discount_cents"} {
			if strings.Contains(rec.Body.String(), leak) {
				t.Fatalf("unexpected field %q in billing details", leak)
			}
		}
		out := map[int64]*app.BillingLineDetail{}
		for _, line := range got.Lines {
			if line.Detail == nil {
				t.Fatalf("missing detail on fee %d", line.SourceID)
			}
			out[line.SourceID] = line.Detail
		}
		return out
	}
	check := func(rows map[int64]*app.BillingLineDetail, name, source string) {
		t.Helper()
		for _, id := range []int64{101, 102, 103} {
			d := rows[id]
			cargo := d.Cargo
			if d.CargoSource != source || len(d.Items) != 0 {
				t.Fatalf("cargo source %d: %+v", id, d)
			}
			if id == 103 {
				if len(cargo) != 1 || cargo[0].Name != "另一单商品" {
					t.Fatalf("legacy direct order %+v", d)
				}
				continue
			}
			if len(cargo) != 2 || cargo[0].Name != name || cargo[1].Name != "赠品" || d.ReceiverAddress != "出账时地址" || d.InformationSource != "出账快照" {
				t.Fatalf("issued detail %d: %+v", id, d)
			}
		}
	}
	check(read(), "出账货物", "出账快照")
	// A recorded absence of cargo is distinct from an old snapshot lacking cargo support.
	exec("UPDATE @.customer_settlement_lines SET detail_snapshot=detail_snapshot-'cargo'")
	for _, d := range read() {
		if len(d.Cargo) > 0 {
			t.Fatalf("replaced recorded empty cargo %+v", d)
		}
	}
	exec("UPDATE @.customer_settlement_lines SET detail_snapshot=detail_snapshot-'cargo_source'")
	check(read(), "当前货物", "原单当前信息")
	var mutated bool
	if err := r.pool.QueryRow(ctx, fmt.Sprintf("SELECT bool_or(detail_snapshot ? 'cargo') FROM %s.customer_settlement_lines", r.schema)).Scan(&mutated); err != nil || mutated {
		t.Fatalf("persisted historical cargo: %t %v", mutated, err)
	}
	// A valid customer with a different order and a foreign order must both fail closed.
	exec(`UPDATE @.customer_settlement_lines SET detail_snapshot=detail_snapshot || '{"order_id":362,"order_no":"SO-NOV"}'::jsonb WHERE source_id=101;
    UPDATE @.customer_fee_items SET source_id=361 WHERE id=102;
    UPDATE @.customer_settlement_lines SET detail_snapshot=detail_snapshot || '{"order_id":361,"order_no":"SO-OTHER"}'::jsonb WHERE source_id=102;
    UPDATE @.customer_settlement_lines SET detail_snapshot=NULL WHERE source_id=103`)
	rows := read()
	if len(rows[101].Cargo) > 0 || len(rows[102].Cargo) > 0 || len(rows[103].Cargo) == 0 || rows[103].CargoSource != "原单当前信息" {
		t.Fatalf("invalid fallback %+v", rows)
	}
}
