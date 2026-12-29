package customerportal

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	app "orderapp/internal/application/customerportal"
	"testing"
)

func seedDynamicBox(t *testing.T, bags, green int64) (*pgxpool.Pool, string, app.CreateProcessingRequestCommand) {
	t.Helper()
	ctx := context.Background()
	pool, schema, cmd := seedRoastExample(t)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(sql, schema), args...); err != nil {
			t.Fatal(err)
		}
	}
	config := func(id int64) app.ProcessingWorkOrderType {
		var p app.ProcessingWorkOrderType
		if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT draft FROM %s.processing_work_order_types WHERE id=$1", schema), id).Scan(&p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	line := cmd.RoastBatch.Lines[2]
	bag, box := config(line.TypeID), config(line.BoxTypeID)
	exec("UPDATE %s.products SET is_processing_product=false WHERE id=$1", bag.ProductID)
	exec("UPDATE %s.products SET product_kind='generic' WHERE id=$1", box.ProductID)
	exec("UPDATE %s.production_bom_version_items SET component_type='product' WHERE variant_id=$1 AND component_product_id=$2", box.BomVariantID, bag.ProductID)
	exec(`DELETE FROM %[1]s.outsource_template_rules WHERE version_id=819;
 INSERT INTO %[1]s.outsource_template_rules(version_id,fee_type,name,basis,unit_price,pricing_json,sort_order)
 SELECT 819,'processing',r.fee,r.basis,r.price,jsonb_build_object('dynamic_processing',true,'operation_id',op.id,'billing_unit',r.unit,'combined_operation_id',case when n=3 then bags.id else 0 end),r.n
 FROM (VALUES('挂耳制袋','挂耳加工费','袋',1.2,1,'actual_units'),('挂耳装盒','仅装盒','盒',2,2,'actual_units'),('挂耳装盒','组合','盒',12,3,'actual_units'),('研磨','磨粉','kg',5,4,'actual_output_kg'),('咖啡烘焙','烘焙','kg',15,5,'actual_input_kg')) r(operation,fee,unit,price,n,basis)
 JOIN %[1]s.manufacturing_operations op ON op.name=r.operation
 CROSS JOIN %[1]s.manufacturing_operations bags WHERE bags.name='挂耳制袋'`)
	if bags > 0 {
		exec(`INSERT INTO %s.stock_batches(batch_code,item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,qty_units,remaining_units) VALUES('BOX-IN','finished_product',$1,$2,$3,$4,$5,$5)`, bag.ProductID, bag.BomSpecID, bag.BomVariantID, cmd.CustomerID, bags)
		exec(`INSERT INTO %s.stock_ledger_entries(item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,source_batch_code,warehouse,qty_change_units) VALUES('finished_product',$1,$2,$3,$4,'BOX-IN','PR600-CUSTOMER-FINISHED',$5)`, bag.ProductID, bag.BomSpecID, bag.BomVariantID, cmd.CustomerID, bags)
	}
	exec(`UPDATE %[1]s.material_batch_locations SET qty_g=$1 WHERE material_id=(SELECT id FROM %[1]s.materials WHERE name='普咖一号生豆')`, green)
	exec(`UPDATE %[1]s.material_batches SET remaining_g=$1 WHERE material_id=(SELECT id FROM %[1]s.materials WHERE name='普咖一号生豆')`, green)
	cmd.ProcessingWorkOrderInput = app.ProcessingWorkOrderInput{ProductID: box.ProductID, BomSpecID: box.BomSpecID, WorkOrderTypeID: box.ID, TypeVersionID: box.VersionID, Qty: 10, DynamicProcessing: true}
	return pool, schema, cmd
}

func TestPrivateProcessingBoxQuote(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		bags, green int64
		want        float64
		ready       float64
	}{{100, 0, 20, 10}, {0, 750, 143.75, 6}, {35, 1000, 100.45, 10}} {
		t.Run(fmt.Sprintf("stock%d", tc.bags), func(t *testing.T) {
			pool, schema, cmd := seedDynamicBox(t, tc.bags, tc.green)
			repo := NewRepository(pool, schema)
			p, e := repo.PreviewProcessingRequest(ctx, cmd)
			if e != nil || p.ProcessingPlan == nil || p.ProcessingPlan.ReadyQty != tc.ready || !p.CanSubmit || p.PricingQuote == nil || p.PricingQuote.TotalAmount != tc.want {
				t.Fatalf("plan %+v quote %+v err %v", p.ProcessingPlan, p.PricingQuote, e)
			}
			cmd.PlanRevision = p.ProcessingPlan.Revision
			res, e := repo.CreateProcessingRequest(ctx, cmd)
			if e != nil || res.ProcessingPlan == nil || res.ProcessingPlan.PendingQty != 10-tc.ready || len(res.ProcessingPlan.Batches) != 1 {
				t.Fatalf("created plan %+v err=%v", res.ProcessingPlan, e)
			}
			again, e := repo.CreateProcessingRequest(ctx, cmd)
			if e != nil || again.ID != res.ID {
				t.Fatalf("retry %v %v", again.ID, e)
			}
		})
	}
}

func TestDynamicProcessingPendingBatches(t *testing.T) {
	ctx := context.Background()
	pool, schema, cmd := seedDynamicBox(t, 0, 750)
	repo := NewRepository(pool, schema)
	update := func(g int) {
		for _, q := range []string{"UPDATE %[1]s.material_batch_locations SET qty_g=$1 WHERE material_id=(SELECT id FROM %[1]s.materials WHERE name='普咖一号生豆')", "UPDATE %[1]s.material_batches SET remaining_g=$1 WHERE material_id=(SELECT id FROM %[1]s.materials WHERE name='普咖一号生豆')"} {
			if _, err := pool.Exec(ctx, fmt.Sprintf(q, schema), g); err != nil {
				t.Fatal(err)
			}
		}
	}
	trial := func(c app.CreateProcessingRequestCommand) app.ProcessingRequestPreview {
		p, e := repo.PreviewProcessingRequest(ctx, c)
		if e != nil || p.ProcessingPlan == nil {
			t.Fatalf("preview: %v", e)
		}
		return p
	}
	submit := func(c app.CreateProcessingRequestCommand) app.ProcessingRequest {
		res, e := repo.CreateProcessingRequest(ctx, c)
		if e != nil || res.ProcessingPlan == nil {
			t.Fatalf("submit: %v", e)
		}
		return res
	}
	c := cmd
	c.DynamicProcessing = false
	if _, e := repo.PreviewProcessingRequest(ctx, c); e == nil {
		t.Fatal("old client bypassed dynamic pricing")
	}
	cmd.PlanRevision = trial(cmd).ProcessingPlan.Revision
	update(625)
	if _, e := repo.CreateProcessingRequest(ctx, cmd); e == nil {
		t.Fatal("accepted stale stock")
	}
	update(750)
	res := submit(cmd)
	count := func(q string) int {
		var n int
		if e := pool.QueryRow(ctx, fmt.Sprintf(q, schema), res.ID).Scan(&n); e != nil {
			t.Fatal(e)
		}
		return n
	}
	held := func() int {
		return count("SELECT coalesce(sum(reserved_units-returned_units),0) FROM %s.customer_processing_material_reservations WHERE request_id=$1 AND status='reserved'")
	}
	if count("SELECT count(*) FROM %s.customer_processing_production_demands WHERE request_id=$1") != 0 || held() != 44 {
		t.Fatalf("waiting parent: held %v", held())
	}
	a := app.CreateProcessingRequestCommand{CustomerID: cmd.CustomerID, CreatedBy: "employee", ProcessingWorkOrderInput: app.ProcessingWorkOrderInput{PendingRequestID: res.ID}}
	if _, e := repo.PreviewProcessingRequest(ctx, a); e == nil {
		t.Fatal("non-employee can manage batches")
	}
	a.ManageBatches = true
	other := a
	other.CustomerID++
	if _, e := repo.PreviewProcessingRequest(ctx, other); e == nil {
		t.Fatal("wrong customer")
	}
	if q := trial(a); q.CanSubmit || q.ProcessingPlan.ReadyQty != 0 || held() != 44 {
		t.Fatalf("recheck changed stock %+v held %v", q.ProcessingPlan, held())
	}
	update(1250)
	q := trial(a)
	if q.ProcessingPlan.ReadyQty != 4 || held() != 44 {
		t.Fatalf("after replenishment: %+v held %v", q.ProcessingPlan, held())
	}
	a.IdempotencyKey = "split"
	a.PlanRevision = q.ProcessingPlan.Revision
	a.Qty = 5
	if _, e := repo.CreateProcessingRequest(ctx, a); e == nil {
		t.Fatal("overproduction")
	}
	a.Qty = 2
	split := submit(a)
	if split.ProcessingPlan.PendingQty != 2 || len(split.ProcessingPlan.Batches) != 2 || held() != 22 {
		t.Fatalf("split %+v held %v", split.ProcessingPlan, held())
	}
	if retry := submit(a); len(retry.ProcessingPlan.Batches) != 2 || held() != 22 {
		t.Fatal("duplicate split")
	}
	if list, e := repo.ListProcessingRequests(ctx, cmd.CustomerID, 20); e != nil || len(list) != 1 || list[0].ProcessingPlan.PendingQty != 2 {
		t.Fatalf("listing: %d %v", len(list), e)
	}
	last := split.ProcessingPlan.Batches[1]
	child, e := repo.GetProcessingRequest(ctx, cmd.CustomerID, last.ID)
	if e != nil || child.PricingQuote == nil || child.PricingQuote.Items[0].Dynamic.OrderedQty != 10 {
		t.Fatalf("lost tier %v %+v", e, child.PricingQuote)
	}
	a.ClosePending = true
	a.Qty = 0
	a.IdempotencyKey = "close"
	a.PlanRevision = res.ProcessingPlan.Revision
	if _, e := repo.CreateProcessingRequest(ctx, a); e == nil {
		t.Fatal("stale close")
	}
	a.PlanRevision = split.ProcessingPlan.Revision
	closed := submit(a)
	if closed.ProcessingPlan.ClosedQty != 2 || closed.ProcessingPlan.PendingQty != 0 || held() != 0 || submit(a).ID != res.ID {
		t.Fatalf("closed: %+v held %v", closed.ProcessingPlan, held())
	}
}

func TestDynamicProcessingCatalogueVersionAndConcurrentStock(t *testing.T) {
	ctx := context.Background()
	pool, schema, c := seedDynamicBox(t, 100, 0)
	repo := NewRepository(pool, schema)
	catalogue := func(want bool) {
		t.Helper()
		types, e := repo.ListProcessingWorkOrderTypesForCustomer(ctx, c.CustomerID)
		if e != nil {
			t.Fatal(e)
		}
		for _, p := range types {
			if p.ID == c.WorkOrderTypeID {
				if p.DynamicProcessing != want {
					t.Fatalf("catalogue mode %v", p.DynamicProcessing)
				}
				return
			}
		}
		t.Fatal("missing published SKU")
	}
	catalogue(true)
	p, e := repo.PreviewProcessingRequest(ctx, c)
	if e != nil {
		t.Fatal(e)
	}
	c.PlanRevision = p.ProcessingPlan.Revision
	exec := func(sql string) {
		if _, err := pool.Exec(ctx, fmt.Sprintf(sql, schema)); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO %s.outsource_template_versions(id,template_id,version_no,status)VALUES(820,819,2,'published')")
	catalogue(false)
	if _, e = repo.CreateProcessingRequest(ctx, c); e == nil {
		t.Fatal("new version accepted previous preview")
	}
	exec("DELETE FROM %s.outsource_template_versions WHERE id=820 AND template_id=819")
	out := make(chan error, 2)
	for i := 0; i < 2; i++ {
		cmd := c
		cmd.IdempotencyKey = fmt.Sprintf("reserve-%d", i)
		go func() { _, err := repo.CreateProcessingRequest(ctx, cmd); out <- err }()
	}
	first, second := <-out, <-out
	if (first == nil) == (second == nil) {
		t.Fatalf("expected one successful hold, got %v and %v", first, second)
	}
	again, err := repo.PreviewProcessingRequest(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if again.ProcessingPlan.ReadyQty != 0 || again.ProcessingPlan.Nodes[0].Used != 0 {
		t.Fatalf("held stock reused: %+v", again.ProcessingPlan)
	}
}
