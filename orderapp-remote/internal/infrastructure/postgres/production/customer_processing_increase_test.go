package production

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestProcessingIncreaseRefreshesFrozenProductionPlan(t *testing.T) {
	ctx := context.Background()
	pool, schema := newProductionTestDB(t)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); pool.Close() })
	for _, setup := range []func(context.Context, *pgxpool.Pool, string) error{ensureStockLedgerTables, ensureProductionRunTable, ensureProductionLogTable, ensureWorkOrderTables, ensureMultilevelProductionTables, ensurePlanningSupplyTables, ensureOperationCompletionSchema} {
		if err := setup(ctx, pool, schema); err != nil {
			t.Fatal(err)
		}
	}
	mustExecProductionSQL(t, ctx, pool, fmt.Sprintf(`
 CREATE TABLE %[1]s.customer_processing_material_reservations(id int PRIMARY KEY,request_item_id int,status text,work_order_id int,production_plan_id int,production_plan_item_id int,material_batch_id int,reserved_g int,updated_at timestamptz);
 INSERT INTO %[1]s.production_plans(id,plan_no,status) VALUES(1,'P','submitted');
 INSERT INTO %[1]s.production_plan_items(id,production_plan_id,processing_request_item_id,spec_g,sales_spec_count,planned_inventory_qty,output_qty,planned_g,planned_output_g,gap_g)
 VALUES(2,1,3,40,10,20,20,1000,800,800);
 INSERT INTO %[1]s.produce_running_items(id,batch_id,product_id,spec_g,need_g,input_g,planned_units,output_qty) VALUES(7,'B',1,40,800,1000,20,20);
 INSERT INTO %[1]s.produce_running_outputs(running_item_id,product_id,spec_g,need_g,planned_units) VALUES(7,1,40,800,20);
 INSERT INTO %[1]s.work_orders(id,work_order_no,production_plan_id,production_plan_item_id,processing_request_item_id,running_item_id,spec_g,sales_spec_count,planned_inventory_qty,output_qty,planned_g,planned_output_g) VALUES(4,'W',1,2,3,7,40,10,20,20,1000,800);
 INSERT INTO %[1]s.production_plan_operation_splits(production_plan_id,production_plan_item_id,operation_seq,operation,batch_size_qty,batch_size_unit,planned_qty,planned_qty_g,standard_minutes,planned_batch_count,planned_minutes) VALUES(1,2,1,'烘焙',600,'g',1000,1000,15,2,30);
 INSERT INTO %[1]s.job_cards(id,work_order_id,sequence_no,operation,batch_size_qty,batch_size_unit,planned_input_qty,planned_batch_count,planned_minutes) VALUES(5,4,1,'烘焙',600,'g',1000,2,30);
 INSERT INTO %[1]s.job_cards(id,work_order_id,sequence_no,operation,batch_size_qty,batch_size_unit,planned_input_qty,planned_batch_count,planned_minutes) VALUES(6,4,2,'研磨',300,'g',1000,4,20);
 INSERT INTO %[1]s.production_execution_batches(id,job_card_id,batch_no,planned_input_qty,input_unit,planned_output_qty,output_unit,planned_minutes,init_request_id) VALUES(90,5,1,600,'g',480,'g',15,'automatic'),(91,5,2,400,'g',320,'g',15,'automatic');
 INSERT INTO %[1]s.customer_processing_material_reservations VALUES(8,3,'reserved',4,1,2,41,1000,now()),(9,3,'reserved',0,0,0,0,600,now());
 INSERT INTO %[1]s.work_order_material_reservations(work_order_id,running_item_id,material_id,required_g,reserved_g) VALUES(4,7,1,1000,700);
 `, schema))
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err = IncreaseProcessingWorkOrderPlanTx(ctx, tx, schema, 2, 4, 3, 10, 16); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ sql, want string }{
		{"SELECT concat_ws('/',planned_inventory_qty::int,output_qty::int,sales_spec_count::int,planned_g,planned_output_g,gap_g,(sales_spec_snapshot_json->>'planned_inventory_qty')::numeric::int) FROM %s.production_plan_items", "32/32/16/1600/1280/1280/32"},
		{"SELECT concat_ws('/',planned_inventory_qty::int,output_qty::int,sales_spec_count::int,planned_g,planned_output_g) FROM %s.work_orders", "32/32/16/1600/1280"},
		{"SELECT concat_ws('/',planned_input_qty::int,planned_batch_count,planned_minutes) FROM %s.job_cards WHERE id=5", "1600/3/45"},
		{"SELECT concat_ws('/',planned_input_qty::int,planned_batch_count,planned_minutes) FROM %s.job_cards WHERE id=6", "1600/6/30"},
		{"SELECT string_agg(id::text,',' ORDER BY batch_no) FROM %s.production_execution_batches WHERE batch_no<=2", "90,91"},
		{"SELECT concat_ws('/',planned_qty::int,planned_batch_count,planned_minutes) FROM %s.production_plan_operation_splits", "1600/3/45"},
		{"SELECT string_agg(concat_ws('/',batch_no,planned_input_qty::int,planned_output_qty::int,planned_minutes,init_request_id),',' ORDER BY batch_no) FROM %s.production_execution_batches", "1/600/480/15/automatic,2/600/480/15/automatic,3/400/320/15/automatic"},
		{"SELECT concat_ws('/',count(*),sum(reserved_g),min(material_batch_id) FILTER(WHERE id=8),max(work_order_id) FILTER(WHERE id=9)) FROM %s.customer_processing_material_reservations", "2/1600/41/4"},
		{"SELECT concat_ws('/',required_g,reserved_g,consumed_g) FROM %s.work_order_material_reservations", "1600/700/0"},
		{"SELECT concat_ws('/',need_g,input_g,planned_units,output_qty::int) FROM %s.produce_running_items", "1280/1600/32/32"},
		{"SELECT concat_ws('/',need_g,planned_units,finished_units) FROM %s.produce_running_outputs", "1280/32/0"},
		{"SELECT revision::text FROM %s.production_plans", "2"},
	} {
		var got string
		if err := pool.QueryRow(ctx, fmt.Sprintf(test.sql, schema)).Scan(&got); err != nil || got != test.want {
			t.Errorf("%s => %q, want %q (%v)", test.sql, got, test.want, err)
		}
	}
	// Hold the normal first-operation lock while the customer's transaction is in flight.
	// Inspect PostgreSQL's lock wait to guarantee that both requests actually overlap.
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	station, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer station.Rollback(ctx)
	if err = lockReceiptWorkOrderTx(ctx, station, schema, 4); err != nil {
		t.Fatal(err)
	}
	if _, err = station.Exec(ctx, fmt.Sprintf("UPDATE %s.job_cards SET status='running',started_at=now() WHERE id=5", schema)); err != nil {
		t.Fatal(err)
	}
	edit, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer edit.Rollback(ctx)
	var pid int
	if err = edit.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&pid); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- IncreaseProcessingWorkOrderPlanTx(ctx, edit, schema, 2, 4, 3, 16, 17) }()
	for {
		var waiting bool
		if err = pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_locks WHERE pid=$1 AND locktype='advisory' AND NOT granted)", pid).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		select {
		case e := <-done:
			t.Fatalf("edit bypassed first-start lock: %v", e)
		case <-time.After(5 * time.Millisecond):
		}
	}
	if err = station.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err = <-done; err == nil || !strings.Contains(err.Error(), "已锁定") {
		t.Fatalf("increase after committed start: %v", err)
	}
	var revision int
	if err = edit.QueryRow(ctx, fmt.Sprintf("SELECT revision FROM %s.production_plans WHERE id=1", schema)).Scan(&revision); err != nil || revision != 2 {
		t.Fatalf("first start must leave plan unchanged: %d %v", revision, err)
	}
}
