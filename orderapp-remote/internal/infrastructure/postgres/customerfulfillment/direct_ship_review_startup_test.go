package customerfulfillment

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"orderapp/internal/infrastructure/postgres/orderreview"
)

func TestDirectShipReviewStartupPreservesProtectedSales(t *testing.T) {
	ctx := context.Background()
	pool, s := newCustomerFulfillmentTestDB(t)
	exec := func(stmt string) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(stmt, s)); err != nil {
			t.Fatal(err)
		}
	}
	// Seed pre-existing orders before installing the review trigger. The stale
	// imports differ from the saved recipient and have no frozen item weights.
	exec(`
 CREATE TABLE IF NOT EXISTS %[1]s.finance_monthly_reports(month text PRIMARY KEY,status text);
 INSERT INTO %[1]s.customers(id,name,customer_type) VALUES(82400,'历史代发客户','wholesale');
 INSERT INTO %[1]s.products(id,name,default_price,active,visibility,product_kind)
 VALUES (82400,'历史商品',58,true,'public','roasted_bean');
 INSERT INTO %[1]s.orders(id,order_no,customer_id,order_date,portal_service_code,total_amount,grand_total,receiver_name,receiver_phone,receiver_address,receiver_company)
 SELECT 82400+i,'CDS-'||i,82400,make_date(2026,i,1),'direct_ship',58,58,'新收件人','13800000000','云南昆明','新单位'
 FROM generate_series(1,5) i;
 INSERT INTO %[1]s.order_items(id,order_id,product_id,line_no,item_name,qty,unit,spec,unit_price,line_total,weight_snapshot_json)
 SELECT id,id,82400,1,'历史商品',1,'件','500g',58,58,CASE WHEN id=82405 THEN '{"qty":1}'::jsonb ELSE '{}'::jsonb END
 FROM %[1]s.orders WHERE customer_id=82400;
 INSERT INTO %[1]s.customer_direct_ship_import_orders(batch_id,customer_id,external_order_no,order_date,receiver_address,status,order_id,payload)
 SELECT 0,customer_id,order_no,order_date,'云南大理','submitted',id,
 '{"receiver_name":"原收件人","receiver_phone":"13900000000","receiver_address":"云南大理","receiver_company":"原单位"}'::jsonb
 FROM %[1]s.orders WHERE customer_id=82400;
 INSERT INTO %[1]s.customer_direct_ship_import_orders(batch_id,customer_id,external_order_no,order_date,status)
 VALUES (0,82400,'CDS-MISSING','2026-01-10','submitted');
 UPDATE %[1]s.orders SET receiver_name='',receiver_address='',receiver_phone='',receiver_company='' WHERE id=82405;
 INSERT INTO %[1]s.finance_monthly_reports(month,status) VALUES('2026-01','closed'),('2026-02','adjusted');
 ALTER TABLE %[1]s.orders ADD COLUMN IF NOT EXISTS finance_actual_cents bigint;
 UPDATE %[1]s.orders SET finance_actual_cents=0 WHERE id=82403;
 `)
	if err := orderreview.EnsureSchema(ctx, pool, s); err != nil {
		t.Fatal(err)
	}
	exec(`
 INSERT INTO %[1]s.order_finance_corrections(order_id,revision,actor,command,changes,before_snapshot,proposed_snapshot,proposed_cents)
 VALUES(82404,'r1','员工','{}','[]','{}','{}',5800);
 `)
	snapshot := func() string {
		t.Helper()
		var raw string
		if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT jsonb_agg(jsonb_build_array(to_jsonb(o),to_jsonb(i)) ORDER BY o.id,i.id)::text
 FROM %[1]s.orders o LEFT JOIN %[1]s.order_items i ON i.order_id=o.id WHERE o.id BETWEEN 82401 AND 82404`, s)).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		return raw
	}
	before := snapshot()
	if err := backfillSubmittedDirectShipERPOrders(ctx, pool, s); err != nil {
		t.Errorf("backfill: %v", err)
	}
	// Check each path separately so a receiver failure cannot hide DELETE errors.
	if err := repairSubmittedDirectShipERPOrderDiscounts(ctx, pool, s); err != nil {
		t.Errorf("discount repair: %v", err)
	}
	if err := repairSubmittedDirectShipERPOrderReceivers(ctx, pool, s); err != nil {
		t.Errorf("receiver repair: %v", err)
	}
	for run := 1; run <= 2; run++ {
		if err := EnsureSchema(ctx, pool, s); err != nil {
			t.Fatalf("startup %d: %v", run, err)
		}
		if snapshot() != before {
			t.Fatalf("startup %d rewrote a closed, adjusted, reviewed or pending-correction order", run)
		}
		var linked int
		if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT order_id FROM %s.customer_direct_ship_import_orders WHERE external_order_no='CDS-MISSING'", s)).Scan(&linked); err != nil || linked != 0 {
			t.Fatalf("startup %d backfilled closed order: id=%d err=%v", run, linked, err)
		}
		var ok bool
		if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT receiver_name='原收件人' AND receiver_address='云南大理' AND receiver_phone='13900000000' AND receiver_company='原单位' FROM %s.orders WHERE id=82405`, s)).Scan(&ok); err != nil || !ok {
			t.Fatalf("startup %d skipped an open order: %v", run, err)
		}
	}
	for _, stmt := range []string{
		"DELETE FROM " + s + ".order_items WHERE order_id=82401",
		"UPDATE " + s + ".orders SET receiver_name='改写' WHERE id=82403",
	} {
		var pgErr *pgconn.PgError
		if _, err := pool.Exec(ctx, stmt); !errors.As(err, &pgErr) || pgErr.Code != "P0001" {
			t.Fatalf("expected finance guard to reject %s, got %v", stmt, err)
		}
	}
}
