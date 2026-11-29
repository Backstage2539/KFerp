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
