package customerportal

import (
	"context"
	"fmt"
	app "orderapp/internal/application/customerportal"
	"testing"
)

func TestFulfillmentRoastOnlyHoldsWhenArranged(t *testing.T) {
	pool, s, c := seedRoastExample(t)
	r := NewRepository(pool, s)
	ctx := context.Background()
	exec := func(query string) {
		t.Helper()
		if _, e := pool.Exec(ctx, fmt.Sprintf(query, s)); e != nil {
			t.Fatal(e)
		}
	}
	count := func(table string, n int) {
		t.Helper()
		var v int
		if e := pool.QueryRow(ctx, "SELECT count(*) FROM "+s+"."+table).Scan(&v); e != nil || n != v {
			t.Fatalf("%s=%d want %d, %v", table, v, n, e)
		}
	}
	c.FulfillmentOrder = true
	check, e := r.PreviewProcessingRequest(ctx, c)
	if e != nil || !check.CanSubmit {
		t.Fatal("roast invalid", e)
	}
	c.RoastBatch.Revision = check.RoastBatch.Revision
	exec("UPDATE %s.material_batch_locations SET qty_units=1 WHERE qty_units>0")
	o, e := r.CreateProcessingRequest(ctx, c)
	if e != nil || len(o.Items) != 4 || o.ProcessingPlan == nil || !o.ProcessingPlan.FixedBatch || o.ProcessingPlan.ReadyQty != 0 || o.ProcessingPlan.Unit != "批" {
		t.Fatal("下单时库存变化应保留整批", e)
	}
	count("customer_processing_supply_reservations", 0)
	count("customer_processing_material_reservations", 0)
	count("customer_processing_production_demands", 0)
	a := app.CreateProcessingRequestCommand{ProductionPlanning: true, ManageBatches: true, CustomerID: c.CustomerID, CreatedBy: "生产", IdempotencyKey: "confirm", ProcessingWorkOrderInput: app.ProcessingWorkOrderInput{PendingRequestID: o.ID}}
	q, e := r.PreviewProcessingRequest(ctx, a)
	if e != nil || q.CanSubmit || q.ProcessingPlan.ReadyQty > 0 {
		t.Fatal("不可放行缺料", e)
	}
	exec("UPDATE %s.material_batch_locations SET qty_units=1000 WHERE qty_units>0")
	q, e = r.PreviewProcessingRequest(ctx, a)
	if e != nil || !q.CanSubmit || q.ProcessingPlan.ReadyQty != 1 {
		t.Fatal("应可安排", e)
	}
	a.Qty, a.PlanRevision = 1, q.ProcessingPlan.Revision
	for i := 0; i < 2; i++ {
		got, e := r.CreateProcessingRequest(ctx, a)
		if e != nil || got.ID != o.ID || got.ProcessingPlan != nil || got.RoastBatch == nil {
			t.Fatal("整批安排需幂等", e)
		}
	}
	count("customer_processing_production_demands", 4)
	count("customer_processing_supply_reservations", 1)
	a.IdempotencyKey = "repeat"
	if _, e := r.CreateProcessingRequest(ctx, a); e == nil {
		t.Fatal("duplicate")
	}
}

func TestFulfillmentStockChangeAtOrderAndPlan(t *testing.T) {
	pool, s, c := seedDynamicBox(t, 0, 1250)
	r := NewRepository(pool, s)
	ctx := context.Background()
	c.FulfillmentOrder = true
	stock := func(g int) {
		if _, err := pool.Exec(ctx, fmt.Sprintf("UPDATE %[1]s.material_batch_locations SET qty_g=$1 WHERE material_id=(SELECT id FROM %[1]s.materials WHERE name='普咖一号生豆')", s), g); err != nil {
			t.Fatal(err)
		}
	}
	pre, e := r.PreviewProcessingRequest(ctx, c)
	if e != nil {
		t.Fatal(e)
	}
	c.PlanRevision = pre.ProcessingPlan.Revision
	stock(0)
	out, e := r.CreateProcessingRequest(ctx, c)
	if e != nil || out.Status != "awaiting_materials" || out.ProcessingPlan.PendingQty != 10 || len(out.ProcessingPlan.Batches) != 0 {
		t.Fatal("库存跌为零仍可下单", e)
	}
	a := app.CreateProcessingRequestCommand{CustomerID: c.CustomerID, ManageBatches: true, ProductionPlanning: true, CreatedBy: "生产", IdempotencyKey: "first", ProcessingWorkOrderInput: app.ProcessingWorkOrderInput{PendingRequestID: out.ID}}
	q, e := r.PreviewProcessingRequest(ctx, a)
	if e != nil || q.CanSubmit {
		t.Fatal(e)
	}
	stock(750)
	q, e = r.PreviewProcessingRequest(ctx, a)
	if e != nil || !q.CanSubmit || q.ProcessingPlan.ReadyQty != 6 {
		t.Fatal(e)
	}
	a.Qty, a.PlanRevision = 6, q.ProcessingPlan.Revision
	stock(500)
	if _, e = r.CreateProcessingRequest(ctx, a); e == nil {
		t.Fatal("生产确认必须校验最新库存")
	}
	stock(750)
	a.Qty = 3
	got, e := r.CreateProcessingRequest(ctx, a)
	if e != nil || got.ProcessingPlan.PendingQty != 7 {
		t.Fatal("可按可做量分批安排", e)
	}
	var n int
	if e = pool.QueryRow(ctx, fmt.Sprintf("SELECT count(*) FROM %s.customer_processing_material_reservations WHERE request_id=$1 AND status='reserved'", s), got.ID).Scan(&n); e != nil || n > 0 {
		t.Fatal("未确认的余量不占库存", e)
	}
}

func TestFulfillmentReplacesPendingRoast(t *testing.T) {
	pool, s, c := seedRoastExample(t)
	r := NewRepository(pool, s)
	ctx := context.Background()
	c.FulfillmentOrder = true
	order := func() app.ProcessingRequest {
		q, e := r.PreviewProcessingRequest(ctx, c)
		if e != nil || !q.CanSubmit {
			t.Fatal("preview replacement", e)
		}
		c.RoastBatch.Revision = q.RoastBatch.Revision
		o, e := r.CreateProcessingRequest(ctx, c)
		if e != nil {
			t.Fatal("submit replacement", e)
		}
		return o
	}
	original := order()
	c.ReplacesRequestID = original.ID
	c.IdempotencyKey = "replace"
	c.RoastBatch.Lines = []app.RoastChoice{{TypeID: c.WorkOrderTypeID, Fill: true}}
	updated := order()
	before, e := r.GetProcessingRequest(ctx, c.CustomerID, original.ID)
	if e != nil || before.Status != "cancelled" || before.ReplacedByRequestID != updated.ID || updated.ProcessingPlan == nil {
		t.Fatal("replacement not in pending state", before.Status, e)
	}
	a := app.CreateProcessingRequestCommand{ManageBatches: true, ProductionPlanning: true, CustomerID: c.CustomerID, ProcessingWorkOrderInput: app.ProcessingWorkOrderInput{PendingRequestID: original.ID}}
	if _, e = r.PreviewProcessingRequest(ctx, a); e == nil {
		t.Fatal("replaced order still actionable")
	}
	a.PendingRequestID = updated.ID
	q, e := r.PreviewProcessingRequest(ctx, a)
	if e != nil || !q.CanSubmit {
		t.Fatal("cannot recheck new order", e)
	}
	a.ProductionPlanning = false
	a.ClosePending = true
	a.PlanRevision = updated.ProcessingPlan.Revision
	a.IdempotencyKey = "close"
	closed, e := r.CreateProcessingRequest(ctx, a)
	if e != nil || closed.Status != "cancelled" || closed.CanReplaceRoast {
		t.Fatal("cannot close new order", e)
	}
}

func TestFulfillmentConcurrentOrdersCompeteOnlyInProduction(t *testing.T) {
	pool, s, c := seedDynamicBox(t, 100, 0)
	r := NewRepository(pool, s)
	ctx := context.Background()
	c.FulfillmentOrder = true
	q, err := r.PreviewProcessingRequest(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	c.PlanRevision = q.ProcessingPlan.Revision
	var checks []app.CreateProcessingRequestCommand
	for i := 0; i < 2; i++ {
		c.IdempotencyKey = fmt.Sprintf("order-%d", i)
		order, e := r.CreateProcessingRequest(ctx, c)
		if e != nil || order.ProcessingPlan.PendingQty != 10 {
			t.Fatal("订单应完整登记", e)
		}
		a := app.CreateProcessingRequestCommand{ProductionPlanning: true, ManageBatches: true, CustomerID: c.CustomerID, CreatedBy: "排产", IdempotencyKey: fmt.Sprintf("produce-%d", i), ProcessingWorkOrderInput: app.ProcessingWorkOrderInput{PendingRequestID: order.ID}}
		p, e := r.PreviewProcessingRequest(ctx, a)
		if e != nil || !p.CanSubmit || p.ProcessingPlan.ReadyQty != 10 {
			t.Fatal("仅核料不得预订", e)
		}
		a.PlanRevision, a.Qty = p.ProcessingPlan.Revision, 10
		checks = append(checks, a)
	}
	results := make(chan error, 2)
	for _, cmd := range checks {
		go func(cmd app.CreateProcessingRequestCommand) {
			_, e := r.CreateProcessingRequest(ctx, cmd)
			results <- e
		}(cmd)
	}
	first, second := <-results, <-results
	if (first == nil) == (second == nil) {
		t.Fatalf("应仅一单安排成功, %v %v", first, second)
	}
	var n int
	if e := pool.QueryRow(ctx, fmt.Sprintf("SELECT count(*) FROM %s.customer_processing_production_demands", s)).Scan(&n); e != nil || n != 1 {
		t.Fatal("重复安排", e, n)
	}
}
