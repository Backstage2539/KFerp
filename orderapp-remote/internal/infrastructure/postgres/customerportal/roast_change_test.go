package customerportal

import (
	"context"
	"fmt"
	"testing"

	app "orderapp/internal/application/customerportal"
	prod "orderapp/internal/application/production"
	dbprod "orderapp/internal/infrastructure/postgres/production"
)

func TestRoastReplaceIsolatedDraft(t *testing.T) {
	pool, schema, c := seedRoastExample(t)
	r := NewRepository(pool, schema)
	ctx := context.Background()
	submit := func() app.ProcessingRequest {
		t.Helper()
		p, e := r.PreviewProcessingRequest(ctx, c)
		if e != nil || !p.CanSubmit {
			t.Fatalf("preview %v %v", e, p.RoastBatch)
		}
		c.RoastBatch.Revision = p.RoastBatch.Revision
		j, e := r.CreateProcessingRequest(ctx, c)
		if e != nil {
			t.Fatal("submit", e)
		}
		return j
	}
	j := submit()
	plan := prod.CreateProductionPlanCommand{SourceType: "customer_processing", CustomerID: c.CustomerID, From: "2020-01-01", To: "2099-01-01", Selected: map[string]bool{}, Operator: "测试", RequestID: "roast-draft"}
	for _, line := range j.Items {
		plan.Selected[fmt.Sprintf("product:%d:bom_spec:%d::customer:%d::target:%s", line.ProductID, line.BomSpecID, c.CustomerID, line.TargetWarehouse)] = true
	}
	draft, e := dbprod.NewRepository(pool, schema).CreateProductionPlan(ctx, plan)
	if e != nil {
		t.Fatal(e)
	}
	c.IdempotencyKey = "change-draft"
	c.ReplacesRequestID = j.ID
	c.RoastBatch.Lines = []app.RoastChoice{{TypeID: c.WorkOrderTypeID, Fill: true}}
	newJob := submit()
	var status string
	if e = pool.QueryRow(ctx, fmt.Sprintf("SELECT status FROM %s.production_plans WHERE id=$1", schema), draft.ID).Scan(&status); e != nil || status != "cancelled" || newJob.ReplacesRequestID != j.ID {
		t.Fatal(e, status)
	}
}
