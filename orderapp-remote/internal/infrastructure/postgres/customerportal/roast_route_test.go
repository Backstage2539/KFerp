package customerportal

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	app "orderapp/internal/application/customerportal"
)

func TestRoastRouteWithUnclassifiedInput(t *testing.T) {
	for _, tc := range []struct {
		name              string
		roastSeq, sortSeq int
	}{
		{"roast_only", 1, 0},
		{"sorting_before_roast", 2, 1},
		{"sorting_after_roast", 1, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			pool, schema, cmd := seedRoastExample(t)
			repo := NewRepository(pool, schema)
			exec := func(q string, args ...any) {
				t.Helper()
				tag, err := pool.Exec(ctx, fmt.Sprintf(q, schema), args...)
				if err != nil || tag.RowsAffected() != 1 {
					t.Fatalf("fixture %s: %v %v", q, tag, err)
				}
			}
			// Customer-supplied coffee can be saved as an ordinary material.
			// Neither its name nor its classification identifies the operation.
			exec(`UPDATE %s.materials SET kind='other',name='普咖1号' WHERE name='普咖一号生豆'`)
			var roastID, routeID int64
			if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT operation_id, route_id FROM %s.process_route_operations WHERE operation='咖啡烘焙'`, schema)).Scan(&roastID, &routeID); err != nil {
				t.Fatal(err)
			}
			exec(`UPDATE %s.process_routes SET name='普咖一号加工' WHERE id=$1`, routeID)
			exec(`UPDATE %s.manufacturing_operations SET name='咖啡烘焙+除石',code='OP-01' WHERE id=$1`, roastID)
			exec(`UPDATE %s.process_route_operations SET operation='咖啡烘焙+除石',seq=$2 WHERE operation_id=$1`, roastID, tc.roastSeq)
			if tc.sortSeq != 0 {
				exec(`WITH op AS (INSERT INTO %[1]s.manufacturing_operations(name,code) VALUES('色选','OP-02') RETURNING id)
					INSERT INTO %[1]s.process_route_operations(route_id,operation,operation_id,seq) SELECT $1,'色选',id,$2 FROM op`, routeID, tc.sortSeq)
			}
			types, err := repo.ListProcessingWorkOrderTypesForCustomer(ctx, cmd.CustomerID)
			if err != nil || len(types) != 4 {
				t.Fatalf("catalog size %d: %v", len(types), err)
			}
			for _, p := range types {
				wantBean := p.ProductID == cmd.ProductID
				if p.RoastRequired != wantBean || p.RoastDownstream == wantBean {
					t.Errorf("spec %s: required=%v downstream=%v", p.SpecName, p.RoastRequired, p.RoastDownstream)
				}
			}
			cmd.RoastBatch.Lines = []app.RoastChoice{{TypeID: cmd.WorkOrderTypeID, Fill: true}}
			preview, err := repo.PreviewProcessingRequest(ctx, cmd)
			b := preview.RoastBatch
			if err != nil || !preview.CanSubmit || b == nil || !slices.Equal(b.CapacityG, []int64{4000}) || b.OutputG != 3200 || b.RemainingG != 200 || len(b.Lines) != 1 || b.Lines[0].Qty != 6 {
				t.Fatalf("preview %+v: %v", b, err)
			}
			cmd.RoastBatch.Revision = b.Revision
			job, err := repo.CreateProcessingRequest(ctx, cmd)
			if err != nil || len(job.Items) != 1 || job.Items[0].Qty != 6 {
				t.Fatalf("submitted %d lines: %v", len(job.Items), err)
			}
			var frozenID, reserved int64
			err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT (j.roast_plan->>'roast_operation_id')::bigint,sum(m.reserved_g)
				FROM %[1]s.processing_job_requests j JOIN %[1]s.customer_processing_material_reservations m ON m.request_id=j.id
				WHERE j.id=$1 GROUP BY j.id`, schema), job.ID).Scan(&frozenID, &reserved)
			if err != nil || frozenID != roastID || reserved != 4000 {
				t.Fatalf("frozen operation=%d want %d, reserved=%dg: %v", frozenID, roastID, reserved, err)
			}
		})
	}
}

func TestRoastRouteRejectsInvalidChain(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change string
	}{
		{"bean_without_roasting", `UPDATE %[1]s.manufacturing_operations SET name='色选',code='OP-02' WHERE name='咖啡烘焙';
		 UPDATE %[1]s.process_route_operations SET operation='色选' WHERE operation='咖啡烘焙'`},
		{"inactive_route", `UPDATE %s.process_routes SET status='inactive' WHERE name='咖啡烘焙'`},
		{"inactive_operation", `UPDATE %s.manufacturing_operations SET status='inactive' WHERE name='咖啡烘焙'`},
		{"inactive_sorting", `WITH op AS (INSERT INTO %[1]s.manufacturing_operations(name,code,status) VALUES('色选','SORT','inactive') RETURNING id)
          INSERT INTO %[1]s.process_route_operations(route_id,operation,operation_id,seq) SELECT r.id,'色选',op.id,2 FROM %[1]s.process_routes r CROSS JOIN op WHERE r.name='咖啡烘焙'`},
		{"multiple_roasters", `WITH op AS (INSERT INTO %[1]s.manufacturing_operations(name,code) VALUES('第二次烘焙','R2') RETURNING id)
          INSERT INTO %[1]s.process_route_operations(route_id,operation,operation_id,seq) SELECT r.id,'第二次烘焙',op.id,2 FROM %[1]s.process_routes r CROSS JOIN op WHERE r.name='咖啡烘焙'`},
		{"other_owner", `UPDATE %s.materials SET owner_customer_id=owner_customer_id+1 WHERE name='咖啡烘焙' AND is_semi_finished`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			pool, schema, cmd := seedRoastExample(t)
			repo := NewRepository(pool, schema)
			tag, err := pool.Exec(ctx, fmt.Sprintf(tc.change, schema))
			if err != nil || tag.RowsAffected() != 1 {
				t.Fatalf("fixture %v: %v", tag, err)
			}
			types, err := repo.ListProcessingWorkOrderTypesForCustomer(ctx, cmd.CustomerID)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range types {
				if p.RoastRequired || p.RoastDownstream {
					t.Errorf("unrelated spec %s leaked into roasting catalog", p.SpecName)
				}
			}
			if p, err := repo.PreviewProcessingRequest(ctx, cmd); err == nil && p.CanSubmit {
				t.Fatal("invalid roast request can be submitted")
			}
			if _, err := repo.CreateProcessingRequest(ctx, cmd); err == nil {
				t.Fatal("invalid roast request accepted")
			}
		})
	}
}

// A published product may use an unclassified factory bag. Identifying
// the roasting route must not bypass that bag's separate sales quote.
func TestRoastRouteSeparateBagQuote(t *testing.T) {
	ctx := context.Background()
	pool, schema, cmd := seedRoastExample(t)
	r := NewRepository(pool, schema)
	p, q := cmd.RoastBatch.Lines[0].TypeID, cmd.RoastBatch.Lines[1].TypeID
	cmd.RoastBatch.Lines = []app.RoastChoice{{TypeID: p, Qty: 2}, {TypeID: q, Fill: true}}
	_, err := pool.Exec(ctx, fmt.Sprintf(`
 UPDATE %[1]s.materials SET kind='other' WHERE name='普咖一号生豆';
 UPDATE %[1]s.production_bom_version_items SET material_loss_rate=.18 WHERE version_id IN
   (SELECT bom_version_id FROM %[1]s.production_bom_output_bindings b JOIN %[1]s.materials m ON b.output_id=m.id WHERE b.output_type='material' AND m.name='咖啡烘焙');
 WITH bag AS (INSERT INTO %[1]s.materials(code,name,kind,unit,cost_unit) VALUES('BAG-227','227g豆袋','other','pic','pic') RETURNING id)
 UPDATE %[1]s.production_bom_version_items i SET material_id=CASE WHEN m.is_semi_finished THEN m.id ELSE bag.id END,
 qty_per_unit=CASE WHEN m.is_semi_finished THEN 0.230 ELSE 1 END
 FROM %[1]s.production_bom_version_variants v, %[1]s.materials m, bag
 WHERE v.id=i.variant_id AND m.id=i.material_id AND v.bom_spec_id=(SELECT id FROM %[1]s.production_bom_specs WHERE spec_key='bag-227')`, schema))
	if err != nil {
		t.Fatal(err)
	}
	expectBlocked := func(err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "227g豆袋") || !strings.Contains(err.Error(), "材料单价") {
			t.Fatalf("missing bag price guard: %v", err)
		}
	}
	_, err = r.PreviewProcessingRequest(ctx, cmd)
	expectBlocked(err)
	_, err = r.CreateProcessingRequest(ctx, cmd)
	expectBlocked(err)
	var count int
	if err = pool.QueryRow(ctx, fmt.Sprintf("select count(*) from %s.processing_job_requests", schema)).Scan(&count); err != nil || count != 0 {
		t.Fatalf("orders after rejection=%d, err=%v", count, err)
	}
	_, err = pool.Exec(ctx, fmt.Sprintf(`
 INSERT INTO %[1]s.outsource_template_rules(version_id,fee_type,name,basis,unit_price,pricing_json)
 SELECT 819,'material','227g豆袋','factory_material_consumed',0.5,jsonb_build_object('material_id',id,'billing_unit','pic')
 FROM %[1]s.materials WHERE code='BAG-227'`, schema))
	if err != nil {
		t.Fatal(err)
	}
	preview, err := r.PreviewProcessingRequest(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	b := preview.RoastBatch
	if b == nil || len(b.Lines) != 2 || b.OutputG != 3280 || b.Lines[1].Qty != 9 || b.RemainingG != 210 || preview.PricingQuote.TotalAmount != 55.5 {
		t.Fatalf("preview=%+v price=%+v", b, preview.PricingQuote)
	}
}

func TestRoastBatchWithSharedPackagingAndDynamicPrices(t *testing.T) {
	pool, schema, cmd := seedDynamicBox(t, 0, 10000)
	ctx := context.Background()
	_, err := pool.Exec(ctx, fmt.Sprintf(`
 INSERT INTO %[1]s.manufacturing_workstation_operations(workstation_id,operation_id)
 SELECT w.id,o.id FROM %[1]s.manufacturing_workstations w CROSS JOIN %[1]s.manufacturing_operations o WHERE w.name='熟豆分装' AND o.name='挂耳装盒';
 UPDATE %[1]s.products SET is_processing_product=true WHERE name='10g';
 UPDATE %[1]s.production_bom_version_items SET component_type='finished_product' WHERE component_type='product';
 UPDATE %[1]s.process_route_operations SET operation_id=(SELECT id FROM %[1]s.manufacturing_operations WHERE name='挂耳装盒') WHERE operation='熟豆分装'`, schema))
	if err != nil {
		t.Fatal(err)
	}
	var first app.ProcessingWorkOrderType
	if err = pool.QueryRow(ctx, "SELECT draft FROM "+schema+".processing_work_order_types WHERE draft->>'spec_name'='227g'").Scan(&first); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool, schema)
	cmd.ProcessingWorkOrderInput = app.ProcessingWorkOrderInput{ProductID: first.ProductID, BomSpecID: first.BomSpecID, WorkOrderTypeID: first.ID, TypeVersionID: first.VersionID, RoastBatch: &app.RoastInput{InputG: 4000}}
	menu, err := repo.PreviewProcessingRequest(ctx, cmd)
	if err != nil || menu.RoastBatch == nil || len(menu.RoastBatch.Options) != 4 {
		t.Fatalf("options %+v: %v", menu.RoastBatch, err)
	}
	var second, bag, box int64
	for _, o := range menu.RoastBatch.Options {
		switch o.Kind {
		case "bean":
			if o.TypeID != first.ID {
				second = o.TypeID
			}
		case "filter":
			bag = o.TypeID
		case "carton":
			box = o.TypeID
		}
	}
	cmd.RoastBatch.Lines = []app.RoastChoice{{TypeID: first.ID, Qty: 2}, {TypeID: second, Qty: 2}}
	got, err := repo.PreviewProcessingRequest(ctx, cmd)
	if err != nil || !got.CanSubmit || len(got.Items) != 2 || got.PricingQuote == nil || len(got.PricingQuote.Lines) != 1 || got.PricingQuote.TotalAmount != 60 {
		t.Errorf("expected one shared roasting charge, got %+v: %v", got.RoastBatch, err)
	}
	cmd.RoastBatch.Lines[1] = app.RoastChoice{TypeID: bag, Qty: 20, BoxTypeID: box}
	got, err = repo.PreviewProcessingRequest(ctx, cmd)
	if err == nil || !strings.Contains(err.Error(), "组合价") || got.CanSubmit {
		t.Errorf("fixed batch must not substitute separate prices for a bundle: %+v, %v", got.RoastBatch, err)
	}
}
