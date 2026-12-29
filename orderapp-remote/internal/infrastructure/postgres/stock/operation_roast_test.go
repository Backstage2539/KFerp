package stock

import (
	"context"
	"fmt"
	"testing"
)

func TestRoastBatchRestrictsOnlyBoundUpstream(t *testing.T) {
	pool, s := newStockTestDB(t)
	ctx := context.Background()
	defer func() { _, _ = pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+s+" CASCADE"); pool.Close() }()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, fmt.Sprintf(`CREATE TABLE %[1]s.work_orders(id bigint,sales_spec_snapshot_json jsonb);
 CREATE TABLE %[1]s.work_order_dependencies(work_order_id bigint,component_type text,component_id bigint);
 CREATE TABLE %[1]s.work_order_material_reservation_batches(work_order_id bigint,component_type text,component_id bigint,material_batch_id bigint,stock_batch_id bigint,warehouse text,owner_customer_id bigint,reserved_g bigint,consumed_g bigint,returned_g bigint,reserved_units bigint,consumed_units bigint,returned_units bigint,status text);
 INSERT INTO %[1]s.work_orders VALUES (23,'{"roast_request_id":5}'),(24,'{}');
 INSERT INTO %[1]s.work_order_dependencies VALUES(23,'material',15),(24,'material',15);
 INSERT INTO %[1]s.work_order_material_reservation_batches VALUES(23,'material',15,11,0,'wip',7,500,31,9,0,0,0,'reserved');`, s))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct {
		work, item int64
		restrict   bool
	}{{23, 15, true}, {23, 16, false}, {24, 15, false}} {
		caps, e := RoastBatchLimitsTx(ctx, tx, s, v.work, "material", v.item, 7, "wip")
		if e != nil || (caps != nil) != v.restrict {
			t.Fatal(caps, e)
		}
		if v.restrict && (caps[11].G != 460 || caps[9].G != 0) {
			t.Fatal(caps)
		}
	}
}

func TestRecursiveProcessingClaimsRestrictFinishedLots(t *testing.T) {
	pool, s := newStockTestDB(t)
	ctx := context.Background()
	defer func() { _, _ = pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+s+" CASCADE"); pool.Close() }()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, fmt.Sprintf(`CREATE TABLE %[1]s.work_orders(id bigint,sales_spec_snapshot_json jsonb);
 CREATE TABLE %[1]s.work_order_material_reservation_batches(work_order_id bigint,component_type text,component_id bigint,material_batch_id bigint,stock_batch_id bigint,warehouse text,owner_customer_id bigint,reserved_g bigint,consumed_g bigint,returned_g bigint,reserved_units bigint,consumed_units bigint,returned_units bigint,status text);
 INSERT INTO %[1]s.work_orders VALUES(26,'{"processing_recursive_request_id":7}');
 INSERT INTO %[1]s.work_order_material_reservation_batches VALUES(26,'product',17,0,111,'wip',8,0,0,0,30,2,0,'reserved'),(26,'product',17,0,112,'wip',8,0,0,0,70,0,0,'reserved'),(26,'product',17,0,113,'wip',9,0,0,0,100,0,0,'reserved');`, s))
	if err != nil {
		t.Fatal(err)
	}
	caps, err := RoastBatchLimitsTx(ctx, tx, s, 26, "product", 17, 8, "wip")
	if err != nil || len(caps) != 2 || caps[111].Units != 28 || caps[112].Units != 70 {
		t.Fatalf("expected exact stocked + manufactured lots, got %+v err=%v", caps, err)
	}
}
