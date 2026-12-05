package customerportal

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	app "orderapp/internal/application/customerportal"
	creator "orderapp/internal/application/productcreator"
	"orderapp/internal/infrastructure/postgres/manufacturing"
	creatorpg "orderapp/internal/infrastructure/postgres/productcreator"
)

func TestWorkOrderTypePublicationAndAudience(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerPortalTestDB(t)
	f := seedPortalProcessingBOMSpecFixture(t, ctx, pool, schema)
	ensureProcessingReadFixtures(t, ctx, pool, schema)
	if err := manufacturing.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	if err := creatorpg.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	id := func(q string, args ...any) int64 {
		t.Helper()
		var v int64
		if err := pool.QueryRow(ctx, fmt.Sprintf(q, schema), args...).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(q, schema), args...); err != nil {
			t.Fatal(err)
		}
	}
	other := id("INSERT INTO %s.customers(name)VALUES('other')RETURNING id")
	exec("INSERT INTO %s.customer_portal_profiles(customer_id) VALUES($1)", other)
	exec("INSERT INTO %s.customer_service_capabilities(customer_id,capability_code) VALUES($1,'processing'),($2,'processing')", f.CustomerID, other)
	route := id("INSERT INTO %s.process_routes(name,status)VALUES('烘焙','active')RETURNING id")
	op := id("INSERT INTO %s.manufacturing_operations(name)VALUES('烘焙')RETURNING id")
	step := id("INSERT INTO %s.process_route_operations(route_id,operation,operation_id,seq)VALUES($1,'烘焙',$2,1)RETURNING id", route, op)
	r := NewRepository(pool, schema)
	p := app.ProcessingWorkOrderType{Name: "咖啡代烘焙", InputKind: "green", OutputKind: "bulk_roasted", YieldRate: .85, RouteID: route, OperationStepID: step, CustomerIDs: []int64{f.CustomerID}}
	save := func(p app.ProcessingWorkOrderType, publish bool) app.ProcessingWorkOrderType {
		t.Helper()
		v, e := r.SaveWorkOrderType(ctx, p, publish, "tester")
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	expectCount := func(c int64, want int) {
		t.Helper()
		v, e := r.ListProcessingWorkOrderTypesForCustomer(ctx, c)
		if e != nil || len(v) != want {
			t.Fatalf("list customer %d: %+v, %v; want %d", c, v, e, want)
		}
		for _, row := range v {
			if len(row.CustomerIDs) > 0 || row.CreatorTemplateID > 0 {
				t.Fatal("internal configuration exposed")
			}
		}
	}
	draft := save(p, false)
	expectCount(f.CustomerID, 0)
	if _, err := r.SaveWorkOrderType(ctx, draft, true, "tester"); err == nil {
		t.Fatal("route without cost capacity published")
	}
	w := id("INSERT INTO %s.manufacturing_workstations(name)VALUES('焙机')RETURNING id")
	cp := id("INSERT INTO %s.manufacturing_workstation_capacities(workstation_id,name,batch_size_qty,batch_size_unit,standard_minutes)VALUES($1,'焙机',1,'kg',30)RETURNING id", w)
	exec("INSERT INTO %s.manufacturing_workstation_operations(workstation_id,operation_id)VALUES($1,$2)", w, op)
	exec("UPDATE %s.process_route_operations SET standard_cost_capacity_id=$1 WHERE id=$2", cp, step)
	one := save(draft, true)
	if one.CreatorVersionID <= 0 || one.SpecTemplateVariantID <= 0 || one.VersionID <= 0 {
		t.Fatal("publication not linked")
	}
	expectCount(f.CustomerID, 1)
	expectCount(other, 0)
	if _, e := r.SaveWorkOrderType(ctx, draft, false, "tester"); !errors.Is(e, app.ErrWorkOrderTypeConflict) {
		t.Fatalf("stale save: %v", e)
	}
	canvas := creatorpg.NewRepository(pool, schema)
	tpl, err := canvas.GetTemplate(ctx, one.CreatorTemplateID)
	if err != nil {
		t.Fatal(err)
	}
	tpl.Draft.Nodes[0].Name = "客户寄存生豆"
	if _, err := canvas.SaveTemplate(ctx, creator.TemplateSave{ID: tpl.ID, ExpectedRev: tpl.Revision, Name: "代烘焙二版", Workflow: tpl.Draft, Actor: "designer"}); err != nil {
		t.Fatal(err)
	}
	settingsFromCanvas, err := r.WorkOrderTypeSettings(ctx)
	if err != nil || len(settingsFromCanvas.Rows) != 1 {
		t.Fatal(err)
	}
	two := settingsFromCanvas.Rows[0]
	if two.Name != "代烘焙二版" || two.CanvasError != "" {
		t.Fatalf("canvas edits not read: %+v", two)
	}
	two = save(two, true)
	frozen, err := canvas.GetTemplate(ctx, two.CreatorTemplateID)
	if err != nil || frozen.Draft.Nodes[0].Name != "客户寄存生豆" {
		t.Fatalf("label discarded: %v", err)
	}

	var before app.ProcessingWorkOrderType
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT config FROM %s.processing_work_order_type_versions WHERE id=$1", schema), one.VersionID).Scan(&before); err != nil || before.Name != one.Name || before.CreatorVersionID == two.CreatorVersionID {
		t.Fatalf("previous version changed: %+v, %v", before, err)
	}
	tx, e := pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := r.processingWorkOrderTypeTx(ctx, tx, f.CustomerID, one.ID, one.VersionID); !errors.Is(e, app.ErrWorkOrderTypeUnavailable) {
		t.Fatalf("superseded version accepted: %v", e)
	}
	if _, e := r.processingWorkOrderTypeTx(ctx, tx, other, two.ID, two.VersionID); !errors.Is(e, app.ErrWorkOrderTypeUnavailable) {
		t.Fatalf("other customer: %v", e)
	}
	tx.Rollback(ctx)
	two.Status = "disabled"
	disabled := save(two, false)
	expectCount(f.CustomerID, 0)
	disabled.Status = "draft"
	draft = save(disabled, false)
	save(draft, false)
	expectCount(f.CustomerID, 0)
	if n := id("SELECT count(*) FROM %s.audit_logs WHERE entity_type='processing_work_order_type' AND action='publish' AND actor='tester'"); n != 2 {
		t.Fatalf("publication audit count=%d", n)
	}
	settings, e := r.WorkOrderTypeSettings(ctx)
	if e != nil || len(settings.Rows) != 1 || len(settings.Steps) == 0 {
		t.Fatalf("admin settings %+v %v", settings, e)
	}
	// Historical rows may have a "published" flag without the timestamp or
	// logistics weight that native BOM publication requires at order creation.
	tplID := id("INSERT INTO %s.production_bom_spec_templates(name,code)VALUES('袋装验收','test-pack')RETURNING id")
	specV := id("INSERT INTO %s.production_bom_spec_template_versions(template_id,version_no,status)VALUES($1,'v1','published')RETURNING id", tplID)
	variant := id("INSERT INTO %s.production_bom_spec_template_variants(version_id,spec_key,name,inventory_unit,is_default)VALUES($1,'250g','250g袋','袋',true)RETURNING id", specV)
	exec("INSERT INTO %s.production_bom_spec_template_variant_items(variant_id,is_main_input,consume_unit,qty_per_unit)VALUES($1,true,'main_input_unit',0.25)", variant)
	exec("UPDATE %s.manufacturing_workstation_capacities SET batch_size_unit='袋' WHERE id=$1", cp)
	bag := app.ProcessingWorkOrderType{Name: "分装", InputKind: "roasted", OutputKind: "bagged", OutputUnit: "袋", OutputGrams: 250, YieldRate: 1, RouteID: route, OperationStepID: step, SpecTemplateVersionID: specV, SpecTemplateVariantID: variant, CustomerIDs: []int64{f.CustomerID}}
	_, err = r.SaveWorkOrderType(ctx, bag, true, "tester")
	if err == nil || !strings.Contains(err.Error(), "已发布模板") {
		t.Fatalf("missing publication proof: %v", err)
	}
	exec("UPDATE %s.production_bom_spec_template_versions SET published_at=now() WHERE id=$1", specV)
	_, err = r.SaveWorkOrderType(ctx, bag, true, "tester")
	if err == nil || !strings.Contains(err.Error(), "物流重量") {
		t.Fatalf("missing logistics weight: %v", err)
	}
	exec("UPDATE %s.production_bom_spec_template_variants SET logistics_weight_g=251 WHERE id=$1", variant)
	save(bag, true)
}

func TestWorkOrderTypeCanvasRejectsUnboundChanges(t *testing.T) {
	cfg := app.ProcessingWorkOrderType{Name: "挂耳", InputKind: "roasted", OutputKind: "drip", OutputUnit: "袋", OutputGrams: 10, YieldRate: 1, RouteID: 20, GrindRouteID: 30, GrindYieldRate: .98, SpecTemplateVersionID: 3}
	g := cfg.CreatorWorkflow()
	changed := cfg.CreatorWorkflow()
	changed.Nodes[1].Config["route_id"] = int64(27)
	changed.Nodes[2].Config["material_loss_rate"] = .03
	changed.Nodes[0].X = 500
	if err := checkTypeCanvasEdits(g, changed, false); err != nil {
		t.Fatal(err)
	}
	changed.Nodes[0].Config["material_id"] = 42
	if err := checkTypeCanvasEdits(g, changed, false); err == nil {
		t.Fatal("modified source silently overwritten")
	}
	changed = cfg.CreatorWorkflow()
	changed.Nodes = append(changed.Nodes, changed.Nodes[0])
	if checkTypeCanvasEdits(g, changed, false) == nil {
		t.Fatal("additional material silently discarded")
	}
	changed = cfg.CreatorWorkflow()
	changed.Edges[0].Target = "output"
	if checkTypeCanvasEdits(g, changed, false) == nil {
		t.Fatal("disconnected grinding route accepted")
	}
}
