package customerportal

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	app "orderapp/internal/application/customerportal"
	"orderapp/internal/infrastructure/postgres/manufacturing"
	"orderapp/internal/infrastructure/postgres/productcreator"
	dbsales "orderapp/internal/infrastructure/postgres/sales"
	"testing"
)

func seedRoastExample(t *testing.T) (*pgxpool.Pool, string, app.CreateProcessingRequestCommand) {
	ctx := context.Background()
	pool, schema := newCustomerPortalTestDB(t)
	f := seedPortalProcessingBOMSpecFixture(t, ctx, pool, schema)
	ensureProcessingReadFixtures(t, ctx, pool, schema)
	for _, ensure := range []func() error{
		func() error { return manufacturing.EnsureSchema(ctx, pool, schema) },
		func() error { return dbsales.EnsureSchema(ctx, pool, schema) },
		func() error { return productcreator.EnsureSchema(ctx, pool, schema) },
	} {
		if err := ensure(); err != nil {
			t.Fatal(err)
		}
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(q, schema), args...); err != nil {
			t.Fatal(err)
		}
	}
	id := func(q string, args ...any) int64 {
		t.Helper()
		var value int64
		if err := pool.QueryRow(ctx, fmt.Sprintf(q, schema), args...).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	exec(`INSERT INTO %s.customer_service_capabilities(customer_id,capability_code,enabled) VALUES($1,'processing',true)`, f.CustomerID)
	exec(`INSERT INTO %s.warehouses(code,name,kind,active,is_virtual,customer_id) VALUES('PR819-RAW','客户原料仓','raw',true,true,$1)`, f.CustomerID)
	exec(`UPDATE %s.materials SET owner_customer_id=$2,kind='bean',name='普咖一号生豆' WHERE id=$1`, f.BeanID, f.CustomerID)
	exec(`UPDATE %s.materials SET owner_customer_id=$2,kind='pack' WHERE id=$1`, f.BagID, f.CustomerID)
	exec(`UPDATE %s.material_batches SET owner_customer_id=$1 WHERE material_id IN ($2,$3)`, f.CustomerID, f.BeanID, f.BagID)
	exec(`UPDATE %s.material_batch_locations SET warehouse='PR819-RAW' WHERE material_id IN ($1,$2)`, f.BeanID, f.BagID)
	station := func(name, unit string, min int64) int64 {
		route := id(`INSERT INTO %s.process_routes(name,status) VALUES($1,'active') RETURNING id`, name)
		op := id(`INSERT INTO %s.manufacturing_operations(name,code) VALUES($1,$1) RETURNING id`, name)
		exec(`INSERT INTO %s.process_route_operations(route_id,operation,operation_id,seq) VALUES($1,$2,$3,1)`, route, name, op)
		rules := "[]"
		mode := "batch"
		if min > 0 {
			rules = fmt.Sprintf(`[{"operation_id":%d,"unit":"%s","minimum_qty":%d}]`, op, unit, min)
			mode = "quantity"
		}
		w := id(`INSERT INTO %s.manufacturing_workstations(code,name,status,minimum_rules) VALUES($1,$1,'active',$2) RETURNING id`, name, rules)
		exec(`INSERT INTO %s.manufacturing_workstation_operations(workstation_id,operation_id) VALUES($1,$2)`, w, op)
		exec(`INSERT INTO %s.manufacturing_workstation_capacities(workstation_id,code,name,status,batch_size_qty,batch_size_unit,standard_minutes,cost_method,production_capacity,scheduling_mode) VALUES($1,$2,$2,'active',4,$3,18,'time',1,$4)`, w, name, unit, mode)
		return route
	}
	semi := func(name string, from int64, loss float64) int64 {
		route := station(name, "kg", 0)
		mat := id(`INSERT INTO %s.materials(code,name,unit,cost_unit,is_semi_finished,owner_customer_id) VALUES($1,$1,'kg','kg',true,$2) RETURNING id`, name, f.CustomerID)
		bom := id(`INSERT INTO %s.production_boms(code,name,output_type,output_material_id,status) VALUES($1,$1,'material',$2,'active') RETURNING id`, name, mat)
		v := id(`INSERT INTO %s.production_bom_versions(bom_id,version_no,status,output_qty,output_unit,process_route_id,material_loss_rate) VALUES($1,'v1','published',1,'kg',$2,$3) RETURNING id`, bom, route, loss)
		exec(`INSERT INTO %s.production_bom_version_items(version_id,material_id,component_type,consume_unit,ratio_pct) VALUES($1,$2,'material','ratio_pct',100)`, v, from)
		exec(`INSERT INTO %s.production_bom_output_bindings(output_type,output_id,bom_id,bom_version_id,is_default) VALUES('material',$1,$2,$3,true)`, mat, bom, v)
		return mat
	}
	raw := semi("咖啡烘焙", f.BeanID, .2)
	powder := semi("研磨", raw, 0)
	pack := station("熟豆分装", "袋", 1)
	makeType := func(name, unit string, n, from, weight, route int64) app.ProcessingWorkOrderType {
		pid, bom, ver, spec, variant := f.ProductID, f.BomID, f.VersionID, f.BomSpecID, f.BomVariantID
		if n > 2 {
			pid = id(`INSERT INTO %s.products(name,sku_name,sku_code,product_kind,active,customer_id,visibility,is_processing_product) VALUES($1,$1,'SKU-'||$1,'drip_bag',true,$2,'customer_only',true) RETURNING id`, name, f.CustomerID)
			bom = id(`INSERT INTO %s.production_boms(code,name,output_type,output_product_id,status) VALUES($1,$1,'product',$2,'active') RETURNING id`, name, pid)
			ver = id(`INSERT INTO %s.production_bom_versions(bom_id,version_no,status,output_qty,output_unit,process_route_id) VALUES($1,'v1','published',1,$2,$3) RETURNING id`, bom, unit, route)
			exec(`INSERT INTO %s.production_bom_output_bindings(output_type,output_id,bom_id,bom_version_id,is_default) VALUES('product',$1,$2,$3,true)`, pid, bom, ver)
			exec(`INSERT INTO %s.product_bom_spec_migrations(product_id,state,legacy_catalog_product,spec_identity_mode,cutover_by,cutover_at) VALUES($1,'cutover',false,'bom_spec','test',now())`, pid)
		}
		if n != 2 {
			spec = id(`INSERT INTO %s.production_bom_specs(bom_id,code,barcode,spec_key,name,inventory_unit) VALUES($1,$2,$2,$2,$2,$3) RETURNING id`, bom, name, unit)
			variant = id(`INSERT INTO %s.production_bom_version_variants(version_id,bom_spec_id,spec_name_snapshot,inventory_unit,is_default,sort_order,process_route_id) VALUES($1,$2,$3,$4,$5,2,$6) RETURNING id`, ver, spec, name, unit, n != 1, route)
			if n == 4 {
				exec(`INSERT INTO %s.production_bom_version_items(version_id,variant_id,material_id,component_type,component_product_id,component_bom_spec_id,consume_unit,qty_per_unit) VALUES($1,$2,0,'finished_product',$3,$4,'fixed_qty',10)`, ver, variant, from, weight)
			} else {
				exec(`INSERT INTO %s.production_bom_version_items(version_id,variant_id,material_id,component_type,consume_unit,qty_per_unit) VALUES($1,$2,$3,'material','kg',$4)`, ver, variant, from, float64(weight)/1000)
			}
			exec(`INSERT INTO %s.production_bom_version_items(version_id,variant_id,material_id,component_type,consume_unit,qty_per_unit) VALUES($1,$2,$3,'material','fixed_qty',1)`, ver, variant, f.BagID)
		} else {
			exec(`UPDATE %s.production_bom_version_items SET material_id=$2 WHERE variant_id=$1 AND material_id=$3`, variant, from, f.BeanID)
			exec(`UPDATE %s.production_bom_version_variants SET process_route_id=$2 WHERE id=$1`, variant, route)
			exec(`UPDATE %s.production_bom_versions SET process_route_id=$2 WHERE id=$1`, ver, route)
		}
		p := app.ProcessingWorkOrderType{ProductID: pid, BomSpecID: spec, BomVariantID: variant, Name: name, OutputKind: "private_product", InputKind: "bom", OutputUnit: unit, ProductName: name, SpecName: name, CustomerIDs: []int64{f.CustomerID}}
		p.ID = id(`INSERT INTO %s.processing_work_order_types(draft,active,creator_template_id) VALUES('{}',true,819) RETURNING id`)
		p.VersionID = id(`INSERT INTO %s.processing_work_order_type_versions(type_id,config,published_by) VALUES($1,'{}','test') RETURNING id`, p.ID)
		exec(`UPDATE %s.processing_work_order_type_versions SET config=$2 WHERE id=$1`, p.VersionID, p)
		exec(`UPDATE %s.processing_work_order_types SET draft=$2,published_version_id=$3 WHERE id=$1`, p.ID, p, p.VersionID)
		return p
	}
	p := makeType("500g", "袋", 1, raw, 500, pack)
	q := makeType("227g", "袋", 2, raw, 227, pack)
	d := makeType("10g", "袋", 3, powder, 10, station("挂耳制袋", "袋", 100))
	b := makeType("10袋装", "盒", 4, d.ProductID, d.BomSpecID, station("挂耳装盒", "盒", 1))
	exec(`INSERT INTO %s.outsource_templates(id,name,active) VALUES(819,'代加工费用',true)`)
	exec(`INSERT INTO %s.outsource_template_versions(id,template_id,version_no,status)VALUES(819,819,1,'published')`)
	exec(`INSERT INTO %s.outsource_template_rules(version_id,fee_type,name,basis,unit_price,pricing_json)VALUES(819,'processing','包装','actual_units',1,'{}'),(819,'processing','烘焙','actual_input_kg',10,'{}')`)
	exec(`UPDATE %s.customer_portal_profiles SET processing_price_template_id=819 WHERE customer_id=$1`, f.CustomerID)
	cmd := app.CreateProcessingRequestCommand{CustomerID: f.CustomerID, CreatedBy: "PR819", IdempotencyKey: "roast-first", ProcessingWorkOrderInput: app.ProcessingWorkOrderInput{ProductID: p.ProductID, BomSpecID: p.BomSpecID, WorkOrderTypeID: p.ID, TypeVersionID: p.VersionID, RoastBatch: &app.RoastInput{InputG: 4000, Lines: []app.RoastChoice{{TypeID: p.ID, Qty: 2}, {TypeID: q.ID, Qty: 2}, {TypeID: d.ID, Qty: 173, BoxTypeID: b.ID}}}}}
	return pool, schema, cmd
}

func TestRoastCustomerFlow(t *testing.T) {
	pool, schema, cmd := seedRoastExample(t)
	ctx := context.Background()
	r := NewRepository(pool, schema)
	types, err := r.ListProcessingWorkOrderTypesForCustomer(ctx, cmd.CustomerID)
	if err != nil || len(types) != 4 || !types[0].RoastRequired || !types[3].RoastDownstream {
		t.Fatalf("catalog %v %v", types, err)
	}
	b, err := r.PreviewProcessingRequest(ctx, cmd)
	if err != nil || b.RoastBatch == nil || !b.CanSubmit || b.RoastBatch.RemainingG != 16 || b.PricingQuote.TotalAmount != 64 {
		t.Fatalf("preview %+v %v %v", b.RoastBatch, b.PricingQuote, err)
	}
	cmd.RoastBatch.Revision = b.RoastBatch.Revision
	res, err := r.CreateProcessingRequest(ctx, cmd)
	if err != nil || len(res.Items) != 4 || res.RoastBatch == nil || res.RoastBatch.RemainingG != 16 {
		t.Fatalf("create %v %v", res.RoastBatch, err)
	}
	again, err := r.CreateProcessingRequest(ctx, cmd)
	if err != nil || again.ID != res.ID {
		t.Fatal("duplicate", err)
	}
	var g, n, boxed int
	err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT sum(reserved_g),sum(reserved_units),(select sum(required_units) from %[1]s.customer_processing_supply_reservations) FROM %[1]s.customer_processing_material_reservations WHERE request_id=$1`, schema), res.ID).Scan(&g, &n, &boxed)
	if err != nil || g != 4000 || n != 194 || boxed != 170 {
		t.Fatal(g, n, boxed, err)
	}
}

func TestRoastChangeRevalidatesAndRollsBack(t *testing.T) {
	pool, schema, c := seedRoastExample(t)
	r := NewRepository(pool, schema)
	ctx := context.Background()
	preview := func() {
		b, e := r.PreviewProcessingRequest(ctx, c)
		if e != nil || !b.CanSubmit {
			t.Fatal(e, b.RoastBatch)
		}
		c.RoastBatch.Revision = b.RoastBatch.Revision
	}
	legacy := c
	legacy.RoastBatch = nil
	legacy.Qty = 1
	if _, e := r.CreateProcessingRequest(ctx, legacy); e == nil {
		t.Fatal("legacy request bypassed minimums")
	}
	preview()
	original, e := r.CreateProcessingRequest(ctx, c)
	if e != nil || !original.CanReplaceRoast || original.Items[0].CanIncrease {
		t.Fatalf("replace gate %v %v", original.CanReplaceRoast, e)
	}
	if original.RemainingReservableQty != 24 {
		t.Fatal("boxed bags exposed", original.RemainingReservableQty)
	}
	var input int64
	for _, m := range original.Items[0].Materials {
		input += m.RequiredG
	}
	if input != 4000 {
		t.Fatalf("incorrect input %d", input)
	}
	c.ReplacesRequestID = original.ID
	c.IdempotencyKey = "replace"
	c.RoastBatch.Lines = []app.RoastChoice{{TypeID: c.WorkOrderTypeID, Fill: true}}
	preview()
	if _, e = pool.Exec(ctx, fmt.Sprintf("UPDATE %s.manufacturing_workstations SET minimum_rules=jsonb_set(minimum_rules,'{0,minimum_qty}','2') WHERE name='熟豆分装'", schema)); e != nil {
		t.Fatal(e)
	}
	if _, e = r.CreateProcessingRequest(ctx, c); e == nil {
		t.Fatal("stale quote accepted")
	}
	old, e := r.GetProcessingRequest(ctx, c.CustomerID, original.ID)
	if e != nil || !old.CanReplaceRoast || old.Status != "awaiting_schedule" {
		t.Fatal("rollback", e, old.Status)
	}
	preview()
	amended, e := r.CreateProcessingRequest(ctx, c)
	if e != nil || amended.ReplacesRequestID != original.ID || len(amended.Items) != 1 || amended.Items[0].Qty != 6 {
		t.Fatal(e, amended.ReplacesRequestID)
	}
	old, e = r.GetProcessingRequest(ctx, c.CustomerID, original.ID)
	if e != nil || old.CanReplaceRoast || old.ReplacedByRequestID != amended.ID || old.Status != "cancelled" {
		t.Fatal("old state", e, old.Status)
	}
	var g, n int
	if e = pool.QueryRow(ctx, fmt.Sprintf("SELECT sum(reserved_g),sum(reserved_units) FROM %s.customer_processing_material_reservations WHERE status='reserved'", schema)).Scan(&g, &n); e != nil || g != 4000 || n != 6 {
		t.Fatal(g, n, e)
	}
}

func TestRoastCustomerBoundaryAndStock(t *testing.T) {
	pool, schema, c := seedRoastExample(t)
	r := NewRepository(pool, schema)
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(q, schema), args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO %[1]s.manufacturing_workstation_capacities(workstation_id,code,name,status,batch_size_qty,batch_size_unit,standard_minutes,cost_method,production_capacity,scheduling_mode) SELECT id,'small','3 kg','active',3,'kg',18,'time',1,'batch' FROM %[1]s.manufacturing_workstations WHERE name='咖啡烘焙'`)
	choices := c.RoastBatch.Lines
	preview := func() app.ProcessingRequestPreview {
		t.Helper()
		b, e := r.PreviewProcessingRequest(ctx, c)
		if e != nil || b.RoastBatch == nil {
			t.Fatalf("preview %v", e)
		}
		return b
	}
	c.RoastBatch = &app.RoastInput{}
	if p := preview(); len(p.RoastBatch.CapacityG) != 2 || p.CanSubmit || len(p.RoastBatch.Options) != 4 {
		t.Fatal(p)
	}
	c.RoastBatch.InputG = 3000
	c.RoastBatch.Lines = []app.RoastChoice{{TypeID: choices[0].TypeID, Qty: 3}}
	p := preview()
	if !p.CanSubmit || p.RoastBatch.RemainingG != 900 {
		t.Fatal(p)
	}
	c.RoastBatch.Lines = append(c.RoastBatch.Lines, app.RoastChoice{TypeID: choices[2].TypeID, Fill: true, BoxTypeID: choices[2].BoxTypeID})
	if p = preview(); p.CanSubmit || p.RoastBatch.Error == "" || p.RoastBatch.Lines[1].MaximumQty != 90 {
		t.Fatal(p)
	}
	exec(`UPDATE %s.manufacturing_workstations SET minimum_rules=jsonb_set(minimum_rules,'{0,minimum_qty}','90') WHERE name='挂耳制袋'`)
	if p = preview(); !p.CanSubmit || p.RoastBatch.Lines[1].BoxQty != 9 || p.RoastBatch.RemainingG != 0 || p.PricingQuote.TotalAmount != 42 {
		t.Fatal(p.RoastBatch, p.PricingQuote)
	}
	c.RoastBatch.Revision = p.RoastBatch.Revision
	exec(`UPDATE %s.processing_work_order_types SET active=false WHERE id=$1`, choices[2].BoxTypeID)
	if p = preview(); p.CanSubmit || p.RoastBatch.Error == "" {
		t.Fatal("retired carton offered")
	}
	if _, err := r.CreateProcessingRequest(ctx, c); err == nil {
		t.Fatal("retired carton accepted")
	}
	exec(`UPDATE %s.processing_work_order_types SET active=true WHERE id=$1`, choices[2].BoxTypeID)
	exec(`UPDATE %s.material_batch_locations SET qty_units=101 WHERE qty_units>0`)
	if p = preview(); p.CanSubmit || p.MaterialsReady {
		t.Fatal("not enough packaging")
	}
	exec(`UPDATE %s.material_batch_locations SET qty_units=102 WHERE qty_units>0`)
	exec(`UPDATE %s.material_batches SET owner_customer_id=0 WHERE qty_g>0`)
	if p = preview(); p.CanSubmit || p.MaterialsReady {
		t.Fatal("wrong owner supplied the roast")
	}
	exec(`UPDATE %s.material_batches SET owner_customer_id=$1 WHERE qty_g>0`, c.CustomerID)
	p = preview()
	c.RoastBatch.Revision = p.RoastBatch.Revision
	out := make(chan error, 2)
	for _, key := range []string{"a", "b"} {
		cmd := c
		cmd.IdempotencyKey = key
		go func() { _, err := r.CreateProcessingRequest(ctx, cmd); out <- err }()
	}
	ok := 0
	for i := 0; i < 2; i++ {
		if <-out == nil {
			ok++
		}
	}
	if ok != 1 {
		t.Fatal("concurrent reservation", ok)
	}
	var count int
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT count(*) FROM %s.processing_job_requests", schema)).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
}
