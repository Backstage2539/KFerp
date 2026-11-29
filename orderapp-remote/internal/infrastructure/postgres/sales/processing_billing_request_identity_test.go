package sales

import (
	"context"
	"fmt"
	"testing"
)

func TestProcessingBillingFindsFinishedParentAndIntermediateByFrozenRequestItem(t *testing.T) {
	pool, s := newSalesPostgresTestDB(t)
	ctx := context.Background()
	defer func() { _, _ = pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+s+" CASCADE"); pool.Close() }()
	_, err := pool.Exec(ctx, fmt.Sprintf(`
 CREATE TABLE %[1]s.customers(id bigint,name text);
 CREATE TABLE %[1]s.work_orders(id bigint,work_order_no text,product_id bigint,product_name text,spec_g bigint,status text,completed_at timestamptz,customer_id bigint,sales_spec_snapshot_json jsonb);
 CREATE TABLE %[1]s.processing_billing_work_orders(id bigint,work_order_id bigint,run_kind text,billing_run_id bigint);
 CREATE TABLE %[1]s.customer_processing_production_demands(id bigint,customer_id bigint,request_no text,linked_work_order_id bigint,request_item_id bigint,request_id bigint);
 CREATE TABLE %[1]s.processing_job_requests(id bigint,customer_id bigint,pricing_quote jsonb);
 INSERT INTO %[1]s.customers VALUES(310,'马'),(311,'其他');
 INSERT INTO %[1]s.work_orders VALUES (78,'WO78',10,'挂耳',0,'completed',now(),310,'{"processing_request_item_id":21}'),(79,'WO79',0,'研磨',0,'completed',now(),310,'{"processing_consumer_request_item_id":21}'),(80,'WO80',10,'其他客户',0,'completed',now(),311,'{"processing_request_item_id":21}'),(81,'WO81',10,'未冻结旧工单',0,'completed',now(),0,'{}');
 INSERT INTO %[1]s.customer_processing_production_demands VALUES(8,310,'PJ8',79,21,8),(9,311,'PJ9',78,22,9),(10,310,'PJ0',81,0,0);
 INSERT INTO %[1]s.processing_job_requests VALUES(8,310,'{"template_version_id":2,"template_name":"V","version_no":2}'),(9,311,'{"template_version_id":1}');`, s))
	if err != nil {
		t.Fatal(err)
	}
	r := NewRepository(pool, s)
	rows, err := r.ListProcessingBillingCandidates(ctx, 310)
	if err != nil {
		t.Fatal(err)
	}
	got := map[int64]int64{}
	for _, v := range rows {
		got[v.WorkOrderID] = v.LockedTemplateVersionID
	}
	if fmt.Sprint(got) != "map[78:2 79:2 81:0]" {
		t.Fatalf("same-customer frozen parent, intermediate and legacy candidates: %v", got)
	}
	wrong, err := r.ListProcessingBillingCandidates(ctx, 311)
	if err != nil || len(wrong) != 0 {
		t.Fatalf("foreign overwritten pointer cannot grant access: %+v %v", wrong, err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	for _, id := range []int64{78, 79} {
		v, err := r.frozenProcessingBillingVersionTx(ctx, tx, 310, []int64{id})
		if err != nil || v != 2 {
			t.Fatalf("WO%d version=%d error=%v", id, v, err)
		}
	}
}
