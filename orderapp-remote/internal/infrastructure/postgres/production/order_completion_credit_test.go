package production

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"orderapp/internal/infrastructure/postgres/productioncredit"
)

func newOrderCompletionCreditDB(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	pool, schema := newProductionTestDB(t)
	ctx := context.Background()
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
		pool.Close()
	})
	mustExecProductionSQL(t, ctx, pool, fmt.Sprintf(`
 CREATE TABLE %[1]s.orders(id bigint,order_no text,is_void boolean,process_status_id bigint);
 CREATE TABLE %[1]s.order_process_statuses(id bigint,name text);
 CREATE TABLE %[1]s.order_items(order_id bigint,product_id bigint,bom_spec_id bigint,bom_variant_id bigint,spec text,qty numeric);
 CREATE TABLE %[1]s.work_orders(order_nos text,status text);
 CREATE TABLE %[1]s.produce_running_items(order_nos text,status text);
 CREATE TABLE %[1]s.order_stock_decisions(order_id bigint,decision text);
 CREATE TABLE %[1]s.production_logs(id bigint,finished_at timestamptz,order_nos text,product_id bigint,bom_spec_id bigint,bom_variant_id bigint,spec_g bigint,finished_units bigint,finished_total_g bigint);
 CREATE TABLE %[1]s.order_stock_batch_allocations(order_id bigint,product_id bigint,bom_spec_id bigint,bom_variant_id bigint,spec_g bigint,batch_code text,allocated_units bigint,allocated_g bigint);
 CREATE TABLE %[1]s.order_stock_deductions(order_id bigint,product_id bigint,spec_g bigint,batch_code text);
 CREATE TABLE %[1]s.finished_inventory(product_id bigint,bom_spec_id bigint,spec_g bigint,warehouse text,onhand_units bigint,onhand_loose_g bigint);
 INSERT INTO %[1]s.orders VALUES(1,'OCT',false,2),(2,'NOV',false,1);
 INSERT INTO %[1]s.order_process_statuses VALUES(1,'生产中'),(2,'生产完成');
 INSERT INTO %[1]s.order_items VALUES(1,7,9,11,'袋',12),(2,7,9,11,'袋',12);
 INSERT INTO %[1]s.work_orders VALUES('OCT','completed'),('OCT, NOV','completed');
 INSERT INTO %[1]s.production_logs VALUES(1,'2026-11-02','OCT, NOV',7,9,11,0,12,0),(2,'2026-10-22','OCT',7,9,11,0,12,0);
 `, schema))
	return pool, schema
}

func TestOrderCompletionCreditsEarlierIndependentOutputPostgres(t *testing.T) {
	pool, schema := newOrderCompletionCreditDB(t)
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, changed, err := completeOrderIfAllRunningDone(ctx, tx, schema, "NOV"); err != nil || !changed {
		t.Fatalf("the earlier order already received all 12 units; remaining order must receive all 12 shared units: changed=%v err=%v", changed, err)
	}
}

func TestLoadProductionCreditGraphPostgres(t *testing.T) {
	pool, schema := newOrderCompletionCreditDB(t)
	ctx := context.Background()
	exec := func(sql string) {
		t.Helper()
		mustExecProductionSQL(t, ctx, pool, fmt.Sprintf(sql, schema))
	}
	exec(`
    ALTER TABLE %[1]s.orders ADD COLUMN resolution_status text, ADD COLUMN fulfillment_paused bool;
    ALTER TABLE %[1]s.order_items ADD COLUMN resolution_closed_qty numeric;
    INSERT INTO %[1]s.orders (id,order_no,is_void,resolution_status,fulfillment_paused) VALUES
    (3,'NEXT',false,'open',false),(4,'VOID',true,null,false),(5,'CLOSED',false,'closed',false),
    (6,'PAUSED',false,'open',true),(7,'CANCEL',false,'cancelled',false),(8,'OTHER',false,null,false);
    INSERT INTO %[1]s.order_items VALUES
    (3,7,9,11,'袋',5,0),(3,7,9,11,'袋',9,2),(3,8,9,11,'袋',3,0),
    (4,7,9,11,'袋',12,0),(5,7,9,11,'袋',12,0),(6,7,9,11,'袋',12,0),
    (7,7,9,11,'袋',12,0),(8,7,9,11,'袋',12,0);
    INSERT INTO %[1]s.production_logs VALUES
    (3,'2026-11-03','NOV, NEXT, NEXT, VOID, CLOSED, PAUSED, CANCEL',7,9,11,0,12,0),
    (4,'2026-11-03','NEXT',8,9,12,0,3,0),
    (5,NULL,'NEXT',8,9,11,0,3,0),
    (6,'2026-11-03','OTHER',7,9,11,0,36,0);
    INSERT INTO %[1]s.order_stock_batch_allocations VALUES (3,8,9,12,0,'invalid',3,0);
    `)
	load := func() productioncredit.Result {
		t.Helper()
		alone, err := productioncredit.Load(ctx, pool, schema, []int64{3})
		if err != nil {
			t.Fatal(err)
		}
		batch, err := productioncredit.Load(ctx, pool, schema, []int64{1, 2, 3, 4, 5, 6, 7, 8, 3})
		if err != nil {
			t.Fatal(err)
		}
		if len(alone) != 1 || len(batch) != 4 || alone[3] != batch[3] {
			t.Fatalf("single and batch should agree and omit ineligible orders: alone=%+v batch=%+v", alone, batch)
		}
		return alone[3]
	}
	if r := load(); r.NeedUnits != 15 || r.ProducedUnits != 12 || !r.HasGap || r.Complete || r.Redistributed {
		t.Fatalf("wrong version, unfinished or unrelated output filled gap: %+v", r)
	}
	exec(`INSERT INTO %[1]s.production_logs VALUES (7,'2026-11-04','NEXT',8,9,11,0,3,0);
          INSERT INTO %[1]s.produce_running_items VALUES ('OTHER,NEXT','running');`)
	if r := load(); !r.Running || r.HasGap || r.Complete || r.Redistributed {
		t.Fatalf("active production must block completion: %+v", r)
	}
	exec(`UPDATE %[1]s.produce_running_items SET status='done';`)
	if r := load(); !r.Complete || !r.PriorGap || !r.Redistributed || r.ProducedUnits != 15 {
		t.Fatalf("expected complete chain from the independent October log: %+v", r)
	}
	exec(`DELETE FROM %[1]s.production_logs WHERE id=2;
          INSERT INTO %[1]s.order_stock_batch_allocations VALUES (1,7,9,11,0,'reserved',12,0);`)
	if r := load(); !r.Redistributed || r.ProducedUnits != 15 {
		t.Fatalf("peer reservation outside requested orders ignored: %+v", r)
	}
	exec(`INSERT INTO %[1]s.order_stock_decisions VALUES (1,'produce');`)
	if r := load(); !r.HasGap || r.Redistributed || r.ProducedUnits != 11 {
		t.Fatalf("forced production of peer must not count reservation: %+v", r)
	}
	exec(`INSERT INTO %[1]s.order_items VALUES(3,1,0,0,'100g',1,0);
          DELETE FROM %[1]s.order_stock_decisions;`)
	if r := load(); !r.HasLegacy || r.HasGap || r.Complete || r.Redistributed {
		t.Fatalf("legacy portion of mixed order still requires separate gram checks: %+v", r)
	}
}

func TestLoadProductionCreditOnlyCountsReservationsAlreadyMadePostgres(t *testing.T) {
	pool, schema := newOrderCompletionCreditDB(t)
	ctx := context.Background()
	exec := func(sql string) {
		t.Helper()
		mustExecProductionSQL(t, ctx, pool, fmt.Sprintf(sql, schema))
	}
	exec(`
    DELETE FROM %[1]s.production_logs WHERE id=2;
    ALTER TABLE %[1]s.order_stock_batch_allocations ADD COLUMN created_at timestamptz;
    INSERT INTO %[1]s.order_stock_batch_allocations VALUES
      (1,7,9,11,0,'early',4,0,'2026-10-23'),
      (1,7,9,11,0,'at-shipping',8,0,'2026-11-07');
    INSERT INTO %[1]s.order_stock_deductions VALUES (1,7,0,'at-shipping');
    `)
	lookup := func() productioncredit.Result {
		t.Helper()
		credits, err := productioncredit.Load(ctx, pool, schema, []int64{2})
		if err != nil {
			t.Fatal(err)
		}
		return credits[2]
	}
	if r := lookup(); r.ProducedUnits != 6 || !r.HasGap || r.Redistributed {
		t.Fatalf("later shipment created a false historical allocation: %+v", r)
	}
	exec(`DELETE FROM %[1]s.order_stock_deductions;
          UPDATE %[1]s.order_stock_batch_allocations SET created_at='2026-11-01' WHERE batch_code='at-shipping';`)
	if r := lookup(); r.ProducedUnits != 12 || !r.Redistributed {
		t.Fatalf("two earlier reservations should cover all 12 pieces: %+v", r)
	}
}
