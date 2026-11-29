package production

import (
	"context"
	"fmt"
	app "orderapp/internal/application/production"
	"testing"
)

func TestProcessingChildCannotClaimRootDemandOnStart(t *testing.T) {
	p, s := newProductionTestDB(t)
	ctx := context.Background()
	t.Cleanup(func() { _, _ = p.Exec(ctx, "DROP SCHEMA IF EXISTS "+s+" CASCADE"); p.Close() })
	mustExecProductionSQL(t, ctx, p, fmt.Sprintf(`CREATE TABLE %s.customer_processing_production_demands(request_item_id bigint,request_no text,status text,linked_batch_id text,linked_running_item_id bigint,linked_work_order_id bigint,updated_at timestamptz)`, s))
	mustExecProductionSQL(t, ctx, p, "INSERT INTO "+s+".customer_processing_production_demands VALUES(21,'PJ-8','planned','',0,78,now())")
	tx, e := p.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	child := app.WorkOrderRow{ID: 79, ProductionPlanItemID: 130, OutputType: "material", OrderNos: "PJ-8", SalesSpecSnapshotJSON: `{"processing_consumer_request_item_id":21}`}
	if e = markProcessingWorkOrderRunningTx(ctx, tx, s, child, "grind", 100); e != nil {
		t.Fatal(e)
	}
	var work int64
	var status string
	if e = tx.QueryRow(ctx, "SELECT linked_work_order_id,status FROM "+s+".customer_processing_production_demands").Scan(&work, &status); e != nil || work != 78 || status != "planned" {
		t.Fatalf("child stole root demand: %d %s %v", work, status, e)
	}
}

func TestProcessingCompletionTouchesOnlyTheExactPrimaryDemand(t *testing.T) {
	p, s := newProductionTestDB(t)
	ctx := context.Background()
	t.Cleanup(func() { _, _ = p.Exec(ctx, "DROP SCHEMA IF EXISTS "+s+" CASCADE"); p.Close() })
	mustExecProductionSQL(t, ctx, p, fmt.Sprintf(`CREATE TABLE %[1]s.processing_job_request_items(id bigint,linked_work_order_id bigint,production_plan_item_id bigint,status text,updated_at timestamptz);
 CREATE TABLE %[1]s.customer_processing_production_demands(request_item_id bigint,linked_work_order_id bigint,linked_running_item_id bigint,production_plan_item_id bigint,status text,updated_at timestamptz);
 INSERT INTO %[1]s.processing_job_request_items VALUES(21,78,129,'running',now()),(22,80,131,'running',now());
 INSERT INTO %[1]s.customer_processing_production_demands VALUES(21,78,103,129,'running',now()),(22,80,103,131,'running',now());`, s))
	tx, e := p.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	child := app.WorkOrderRow{ID: 79, RunningItemID: 100, ProductionPlanItemID: 130, OutputType: "material"}
	root := app.WorkOrderRow{ID: 78, RunningItemID: 103, ProductionPlanItemID: 129, ProcessingRequestItemID: 21, OutputType: "product"}
	for _, w := range []app.WorkOrderRow{child, root} {
		if e = finishPrimaryProcessingDemandTx(ctx, tx, s, w); e != nil {
			t.Fatal(e)
		}
	}
	var primary, unrelated string
	if e = tx.QueryRow(ctx, fmt.Sprintf(`SELECT string_agg(d.status||'/'||i.status,',') FILTER(WHERE i.id=21),string_agg(d.status||'/'||i.status,',') FILTER(WHERE i.id=22) FROM %[1]s.processing_job_request_items i JOIN %[1]s.customer_processing_production_demands d ON d.request_item_id=i.id`, s)).Scan(&primary, &unrelated); e != nil || primary != "done/completed" || unrelated != "running/running" {
		t.Fatalf("primary=%q unrelated=%q err=%v", primary, unrelated, e)
	}
}

func TestProcessingOutputReconciliationCountsFractionalWeight(t *testing.T) {
	p, s := newProductionTestDB(t)
	ctx := context.Background()
	t.Cleanup(func() { _, _ = p.Exec(ctx, "DROP SCHEMA IF EXISTS "+s+" CASCADE"); p.Close() })
	mustExecProductionSQL(t, ctx, p, fmt.Sprintf(`CREATE TABLE %s.customer_processing_output_reservations(processing_request_item_id int,customer_id int,product_id int,bom_spec_id int,bom_variant_id int,spec_g int,reserved_qty int,released_qty int,converted_qty int,converted_native_qty numeric,status text)`, s))
	mustExecProductionSQL(t, ctx, p, "INSERT INTO "+s+".customer_processing_output_reservations VALUES(21,310,1158,467,568,0,2,0,0,0.75,'shortfall')")
	var done, remaining float64
	if e := p.QueryRow(ctx, processingReconciliationBalancesSQL(s), 21, 310, 1158, 467, 568, 0).Scan(&done, &remaining); e != nil || done != .75 || remaining != 1.25 {
		t.Fatalf("converted %.2f, open %.2f: %v", done, remaining, e)
	}
}
