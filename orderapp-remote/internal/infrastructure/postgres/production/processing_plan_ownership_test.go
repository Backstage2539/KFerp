package production

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/production"
)

func TestProcessingPlanOwnership(t *testing.T) {
	ctx := context.Background()
	pool, s := newProductionTestDB(t)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+s+" CASCADE"); pool.Close() })
	mustExecProductionSQL(t, ctx, pool, fmt.Sprintf(`
 CREATE TABLE %[1]s.production_plans(id bigint PRIMARY KEY,plan_no text,status text);
 CREATE TABLE %[1]s.production_plan_items(id bigint PRIMARY KEY,production_plan_id bigint,processing_request_item_id bigint,customer_id bigint,replan_status text DEFAULT 'active');
 CREATE TABLE %[1]s.work_orders(id bigint PRIMARY KEY,production_plan_id bigint,production_plan_item_id bigint,processing_request_item_id bigint,work_order_no text,status text,replan_status text DEFAULT 'active');
 CREATE TABLE %[1]s.processing_job_requests(id bigint PRIMARY KEY,customer_id bigint);
 CREATE TABLE %[1]s.processing_job_request_items(id bigint PRIMARY KEY, request_id bigint,production_plan_id bigint,production_plan_item_id bigint,linked_work_order_id bigint,status text,updated_at timestamptz);
 CREATE TABLE %[1]s.customer_processing_production_demands(request_item_id bigint,customer_id bigint,production_plan_id bigint,production_plan_item_id bigint,linked_work_order_id bigint,status text DEFAULT 'planned',updated_at timestamptz);
 CREATE TABLE %[1]s.customer_processing_material_reservations(request_item_id bigint,customer_id bigint,production_plan_id bigint,production_plan_item_id bigint,work_order_id bigint,status text DEFAULT 'reserved',updated_at timestamptz);
 INSERT INTO %[1]s.production_plans VALUES(41,'P41','submitted'),(42,'P42','draft');
 INSERT INTO %[1]s.production_plan_items VALUES(264,41,2,251),(266,42,2,251),(267,42,1,251);
 INSERT INTO %[1]s.work_orders VALUES(186,41,264,2,'W186','released');
 INSERT INTO %[1]s.processing_job_requests VALUES(1,251),(2,251);
 INSERT INTO %[1]s.processing_job_request_items VALUES(1,1,42,267,0,'planned'),(2,2,41,264,186,'released');
 INSERT INTO %[1]s.customer_processing_production_demands VALUES(1,251,42,267,0),(2,251,41,264,186);
 INSERT INTO %[1]s.customer_processing_material_reservations VALUES(1,251,42,267,0),(2,251,41,264,186);
 `, s))
	dest := app.ProductionPlanItem{ID: 266, PlanID: 42, CustomerID: 251, ProcessingRequestItemID: 2}
	test := func(name string, f func(*testing.T, pgx.Tx)) {
		t.Run(name, func(t *testing.T) {
			tx, e := pool.Begin(ctx)
			if e != nil {
				t.Fatal(e)
			}
			defer tx.Rollback(ctx)
			f(t, tx)
		})
	}
	checkConflict := func(t *testing.T, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "代加工") {
			t.Fatalf("expected processing assignment conflict, got %v", err)
		}
	}
	// This reproduces a draft whose pointers had already been overwritten,
	// leaving the original released work order on another plan.
	mixed := func(t *testing.T, tx pgx.Tx) {
		t.Helper()
		_, err := tx.Exec(ctx, fmt.Sprintf(`
   UPDATE %[1]s.processing_job_request_items SET production_plan_id=42,production_plan_item_id=266,status='planned' WHERE id=2;
   UPDATE %[1]s.customer_processing_production_demands SET production_plan_id=42,production_plan_item_id=266 WHERE request_item_id=2;
   UPDATE %[1]s.customer_processing_material_reservations SET production_plan_id=42,production_plan_item_id=266 WHERE request_item_id=2;`, s))
		if err != nil {
			t.Fatal(err)
		}
	}
	test("stale claim", func(t *testing.T, tx pgx.Tx) {
		checkConflict(t, linkProcessingRequestItemToPlanTx(ctx, tx, s, dest))
	})
	test("conflicting draft cancellation", func(t *testing.T, tx pgx.Tx) {
		mixed(t, tx)
		checkConflict(t, unlinkProcessingRequestItemsFromCancelledPlanTx(ctx, tx, s, 42))
	})
	test("conflicting draft submit", func(t *testing.T, tx pgx.Tx) {
		mixed(t, tx)
		_, err := (Repository{schema: s}).releaseProductionPlanTx(ctx, tx, app.SubmitProductionPlanCommand{ID: 42}, false)
		checkConflict(t, err)
	})
	test("stale release cannot overwrite other work order", func(t *testing.T, tx pgx.Tx) {
		checkConflict(t, linkProcessingRequestItemToWorkOrderTx(ctx, tx, s, dest, 190))
	})
	test("recursive stage cannot take a foreign hold", func(t *testing.T, tx pgx.Tx) {
		stage := app.ProductionPlanItem{ID: 264, PlanID: 42, SalesSpecSnapshotJSON: `{"processing_recursive_request_id": 2}`}
		if err := linkProcessingRequestItemToWorkOrderTx(ctx, tx, s, stage, 190); err != nil {
			t.Fatal(err)
		}
		var work int64
		if err := tx.QueryRow(ctx, "SELECT work_order_id FROM "+s+".customer_processing_material_reservations WHERE request_item_id=2").Scan(&work); err != nil || work != 186 {
			t.Fatalf("foreign hold changed to work %d: %v", work, err)
		}
	})
	test("only reassign a withdrawn line after cancelling its own work", func(t *testing.T, tx pgx.Tx) {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %[1]s.production_plan_items WHERE id=266;
			UPDATE %[1]s.work_orders SET status='cancelled' WHERE id=186`, s)); err != nil {
			t.Fatal(err)
		}
		if err := unlinkProcessingPlanItemsTx(ctx, tx, s, 41, []int64{264}); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.production_plan_items SET replan_status='withdrawn' WHERE id=264;
			INSERT INTO %[1]s.production_plan_items VALUES(266,42,2,251)`, s)); err != nil {
			t.Fatal(err)
		}
		if err := linkProcessingRequestItemToPlanTx(ctx, tx, s, dest); err != nil {
			t.Fatal(err)
		}
		var count int
		err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %[1]s.processing_job_request_items i
			JOIN %[1]s.customer_processing_production_demands d ON d.request_item_id=i.id
			JOIN %[1]s.customer_processing_material_reservations r ON r.request_item_id=i.id
			WHERE i.status='planned' AND i.production_plan_id=42 AND i.linked_work_order_id=0
			AND (i.id,i.production_plan_item_id) IN ((1,267),(2,266))
			AND (d.production_plan_id,d.production_plan_item_id,d.linked_work_order_id)=(42,i.production_plan_item_id,0)
			AND (r.production_plan_id,r.production_plan_item_id,r.work_order_id)=(42,i.production_plan_item_id,0)`, s)).Scan(&count)
		if err != nil || count != 2 {
			t.Fatalf("wrong links after replan: %d %v", count, err)
		}
	})
	test("unbound request with foreign reservation", func(t *testing.T, tx pgx.Tx) {
		_, err := tx.Exec(ctx, fmt.Sprintf(`
  DELETE FROM %[1]s.production_plan_items WHERE id=264;
  DELETE FROM %[1]s.work_orders;
  UPDATE %[1]s.processing_job_request_items SET production_plan_id=0,production_plan_item_id=0,linked_work_order_id=0,status='awaiting_schedule' WHERE id=2;
  UPDATE %[1]s.customer_processing_production_demands SET production_plan_id=0,production_plan_item_id=0,linked_work_order_id=0 WHERE request_item_id=2;`, s))
		if err != nil {
			t.Fatal(err)
		}
		checkConflict(t, linkProcessingRequestItemToPlanTx(ctx, tx, s, dest))
	})
	test("legitimate cancellation preserves unrelated request", func(t *testing.T, tx pgx.Tx) {
		if _, err := tx.Exec(ctx, fmt.Sprintf("DELETE FROM %s.production_plan_items WHERE id=266", s)); err != nil {
			t.Fatal(err)
		}
		if err := unlinkProcessingRequestItemsFromCancelledPlanTx(ctx, tx, s, 42); err != nil {
			t.Fatal(err)
		}
		var count int
		err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %[1]s.processing_job_request_items i
  JOIN %[1]s.customer_processing_production_demands d ON d.request_item_id=i.id
  JOIN %[1]s.customer_processing_material_reservations r ON r.request_item_id=i.id
  WHERE (i.id=1 AND i.status='awaiting_schedule' AND i.production_plan_id=0 AND d.production_plan_id=0 AND r.production_plan_id=0)
     OR (i.id=2 AND i.production_plan_id=41 AND i.linked_work_order_id=186 AND d.linked_work_order_id=186 AND r.work_order_id=186)`, s)).Scan(&count)
		if err != nil || count != 2 {
			t.Fatalf("wrong links after cancel: %d %v", count, err)
		}
	})
}
