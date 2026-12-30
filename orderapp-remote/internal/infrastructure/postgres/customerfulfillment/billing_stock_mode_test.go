package customerfulfillment

import (
	"context"
	"fmt"
	app "orderapp/internal/application/customerfulfillment"
	"testing"
)

func TestStockDispatchBillMode(t *testing.T) {
	ctx := context.Background()
	pool, s := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, s)
	var cid, oid, bid, lid int64
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	_, err := pool.Exec(ctx, fmt.Sprintf("ALTER TABLE %s.orders ADD COLUMN IF NOT EXISTS fulfillment_mode text, ADD COLUMN IF NOT EXISTS portal_service_code text", s))
	must(err)
	must(pool.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s.customers(name) VALUES('示例客户') RETURNING id", s)).Scan(&cid))
	must(pool.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s.orders(order_no,customer_id,order_date,grand_total,portal_service_code,fulfillment_mode) VALUES('SO-X',$1,'2026-12-20',27.10,'direct_ship','stock') RETURNING id", s), cid).Scan(&oid))
	must(pool.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s.customer_settlement_batches(customer_id,settlement_no,status,period_from,period_to,total_amount) VALUES($1,'BILL-X','confirmed','2026-12-20','2026-12-20',27.10) RETURNING id", s), cid).Scan(&bid))
	must(pool.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s.customer_settlement_lines(customer_id,settlement_batch_id,source_type,source_id,charge_type,amount_cents,receivable_cents,due_cents,occurred_at,detail_snapshot) VALUES($1,$2,'order',$3,'order_goods',2710,2710,2710,'2026-12-20',jsonb_build_object('order_id',$3::bigint,'order_no','SO-X','delivery_mode','ship','receiver_address','快照门店')) RETURNING id", s), cid, bid, oid).Scan(&lid))
	l := app.SettlementLineSummary{ID: lid, SourceType: "order", SourceID: oid, ChargeType: "order_goods"}
	lines := []app.SettlementLineSummary{l}
	must(repo.hydrateBillingLineDetails(ctx, pool, cid, lines))
	if d := lines[0].Detail; d == nil || d.FulfillmentMode != "stock" || d.ReceiverAddress != "快照门店" {
		t.Errorf("historic stock was not recognized: %+v", d)
	}
	fresh, err := repo.billingLineDetail(ctx, pool, cid, l, "出账快照")
	must(err)
	if fresh.FulfillmentMode != "stock" {
		t.Error("missing current stock mode")
	}
	_, err = pool.Exec(ctx, fmt.Sprintf("UPDATE %s.customer_settlement_lines SET detail_snapshot=detail_snapshot || '{\"order_no\":\"SO-OTHER\"}'::jsonb WHERE id=$1", s), lid)
	must(err)
	must(repo.hydrateBillingLineDetails(ctx, pool, cid, lines))
	if lines[0].Detail.FulfillmentMode != "" {
		t.Fatal("trusted mismatched snapshot")
	}
}
