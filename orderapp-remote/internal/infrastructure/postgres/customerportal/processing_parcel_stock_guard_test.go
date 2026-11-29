package customerportal

import (
	"context"
	"fmt"
	"strings"
	"testing"

	salesapp "orderapp/internal/application/sales"
	"orderapp/internal/infrastructure/postgres/customerstock"
	"orderapp/internal/infrastructure/postgres/sales"
)

func TestStockOrderGuardAcceptsOnlyActuallyDispatchedParcel(t *testing.T) {
	pool, s := newParcelTestDB(t)
	ctx := context.Background()
	exec := func(query string) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(query, s)); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE %[1]s.orders SET fulfillment_mode='stock' WHERE id=7430;
 UPDATE %[1]s.customer_direct_ship_request_allocations SET allocated_qty=300,allocated_units=300 WHERE order_id=7430;
 UPDATE %[1]s.order_stock_batch_allocations SET allocated_units=300 WHERE order_id=7430`)
	// A development or customer database may already have the earlier one-argument guard.
	exec(`CREATE OR REPLACE FUNCTION %[1]s.customer_stock_require_shippable(target bigint) RETURNS void LANGUAGE plpgsql AS $f$ BEGIN RAISE EXCEPTION 'old guard'; END $f$`)
	for i := 0; i < 2; i++ {
		if err := customerstock.EnsureSchema(ctx, pool, s); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf("SELECT %s.customer_stock_require_shippable(7430)", s)); err == nil || !strings.Contains(err.Error(), "尚未实际入库") {
		t.Fatalf("普通整单守卫: %v", err)
	}
	repo := sales.NewRepository(pool, s)
	send := func(tracking string, n int64) (salesapp.ProcessingParcelResult, error) {
		return repo.ShipProcessingParcel(ctx, salesapp.ProcessingParcelCommand{CustomerID: 7430, OrderID: 7430, TrackingNo: tracking, Actor: "仓库", Items: []salesapp.ProcessingParcelItem{{OrderItemID: 7431, Qty: n}}})
	}
	if _, err := send("UNBACKED", 301); err == nil {
		t.Fatal("超过实物占用也允许寄出")
	}
	first, err := send("FIRST-300", 300)
	if err != nil || first.Complete {
		t.Fatalf("已扣300仍被整单待发校验阻断: %+v %v", first, err)
	}
	if _, err = pool.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.orders SET ship_status_id=(SELECT id FROM %[1]s.ship_statuses WHERE name='已发货' LIMIT 1) WHERE id=7430`, s)); err == nil {
		t.Fatal("借用300袋提前标整单发完")
	}
	if _, err = pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s.order_shipment_orders(shipment_id,order_id,tracking_no) SELECT id,7430,'WRONG-TICKET' FROM %[1]s.order_shipments WHERE shipment_no=$1`, s), fmt.Sprintf("CP-SHIP-%d", first.ID)); err == nil {
		t.Fatal("其他运单借用已发包裹")
	}
	for _, mutation := range []string{
		"UPDATE %[1]s.customer_processing_parcel_items SET shipped_qty=500 WHERE parcel_id=$1",
		"UPDATE %[1]s.stock_ledger_entries SET bom_spec_id=999 WHERE source_doc_type='customer_processing_parcel' AND source_doc_id=$1",
	} {
		tx, e := pool.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = tx.Exec(ctx, fmt.Sprintf(mutation, s), first.ID); e != nil {
			t.Fatal(e)
		}
		var matched bool
		if e = tx.QueryRow(ctx, fmt.Sprintf("SELECT %s.customer_stock_posted_parcel(7430,'FIRST-300',NULL)", s)).Scan(&matched); e != nil || matched {
			t.Fatalf("缺少同规格实物扣仓凭证仍认作实发: %v %v", matched, e)
		}
		if e = tx.Rollback(ctx); e != nil {
			t.Fatal(e)
		}
	}
	for _, ticket := range []any{"", nil} {
		_, e := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s.order_shipment_orders(shipment_id,order_id,tracking_no) SELECT id,7430,$2 FROM %[1]s.order_shipments WHERE shipment_no=$1`, s), fmt.Sprintf("CP-SHIP-%d", first.ID), ticket)
		if e == nil || !strings.Contains(e.Error(), "运单与已扣库的分包发货记录不匹配") {
			t.Fatalf("空运单借用已过账分包: %v", e)
		}
	}
	exec(`UPDATE %[1]s.customer_direct_ship_request_allocations SET allocated_qty=200,allocated_units=200 WHERE order_id=7430;
 UPDATE %[1]s.order_stock_batch_allocations SET allocated_units=200 WHERE order_id=7430;`)
	last, err := send("SECOND-200", 200)
	if err != nil || !last.Complete {
		t.Fatalf("已全部实际扣仓的最后200袋: %+v %v", last, err)
	}
	var remaining, delta int64
	err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT (SELECT remaining_units FROM %[1]s.stock_batches WHERE id=7435),(SELECT sum(qty_change_units) FROM %[1]s.stock_ledger_entries WHERE source_doc_type='customer_processing_parcel' AND owner_customer_id=7430)`, s)).Scan(&remaining, &delta)
	if err != nil || remaining != 0 || delta != -500 {
		t.Fatalf("余量%d，扣仓%d，%v", remaining, delta, err)
	}
}
