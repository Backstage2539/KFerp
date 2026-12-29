package customerportal

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	fulfillment "orderapp/internal/application/customerfulfillment"
	app "orderapp/internal/application/customerportal"
	"orderapp/internal/infrastructure/postgres/manufacturing"
	"orderapp/internal/infrastructure/postgres/productcreator"
	dbsales "orderapp/internal/infrastructure/postgres/sales"
	httpfulfillment "orderapp/internal/interfaces/http/customerfulfillment"
)

type upstreamCustomerScope struct {
	httpfulfillment.Service
	customer int64
}

func (s upstreamCustomerScope) CustomerPortalOverview(context.Context, int64) (fulfillment.CustomerPortalOverview, error) {
	return fulfillment.CustomerPortalOverview{CustomerID: s.customer, Capabilities: []string{"processing", "settlement"}}, nil
}

// A customer supplies roasted beans and outer bags. The factory grinds the beans
// and supplies the filter. This exercises the same shared API as the workbench.
func TestPrivateProcessingCustomerUpstream(t *testing.T) {
	t.Run("supplied", func(t *testing.T) { testCustomerUpstream(t, 0, false) })
	t.Run("mixed", func(t *testing.T) { testCustomerUpstream(t, 1450, false) })
}
func testCustomerUpstream(t *testing.T, stock int64, mini bool) {
	ctx := context.Background()
	pool, schema := newCustomerPortalTestDB(t)
	f := seedPortalProcessingBOMSpecFixture(t, ctx, pool, schema)
	ensureProcessingReadFixtures(t, ctx, pool, schema)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(manufacturing.EnsureSchema(ctx, pool, schema))
	must(dbsales.EnsureSchema(ctx, pool, schema))
	must(productcreator.EnsureSchema(ctx, pool, schema))
	exec := func(q string, a ...any) {
		t.Helper()
		_, err := pool.Exec(ctx, fmt.Sprintf(q, schema), a...)
		must(err)
	}
	number := func(q string, a ...any) int64 {
		t.Helper()
		var n int64
		must(pool.QueryRow(ctx, fmt.Sprintf(q, schema), a...).Scan(&n))
		return n
	}
	exec("INSERT INTO %s.customer_service_capabilities(customer_id,capability_code,enabled) VALUES($1,'processing',true)", f.CustomerID)
	exec("INSERT INTO %s.warehouses(code,name,kind,active,is_virtual,customer_id) VALUES('raw_846','客户原料仓','raw',true,true,$1)", f.CustomerID)
	exec("UPDATE %s.materials SET owner_customer_id=$1,is_customer_supplied=true,kind='other' WHERE id IN ($2,$3)", f.CustomerID, f.BeanID, f.BagID)
	exec("UPDATE %s.material_batches SET owner_customer_id=$1,qty_g=6450,remaining_g=6450 WHERE material_id=$2", f.CustomerID, f.BeanID)
	exec("UPDATE %s.material_batches SET owner_customer_id=$1,qty_units=645,remaining_units=645 WHERE material_id=$2", f.CustomerID, f.BagID)
	exec("UPDATE %s.material_batch_locations SET warehouse='raw_846',qty_g=6450 WHERE material_id=$1", f.BeanID)
	exec("UPDATE %s.material_batch_locations SET warehouse='raw_846',qty_units=645 WHERE material_id=$1", f.BagID)
	powder := number("INSERT INTO %s.materials(code,name,kind,unit,cost_unit,owner_customer_id,is_semi_finished) VALUES('powder846','测试咖啡粉','other','kg','kg',$1,true) RETURNING id", f.CustomerID)
	filter := number("INSERT INTO %s.materials(code,name,kind,unit,cost_unit) VALUES('filter846','挂耳滤袋','pack','个','个') RETURNING id")
	seedPortalProcessingMaterialStock(t, ctx, pool, schema, filter, "filter-lot", 0, 1000)
	exec("UPDATE %s.materials SET onhand_units=1000 WHERE id=$1", filter)
	route := func(name string, size float64, unit string) (int64, int64) {
		op := number("INSERT INTO %s.manufacturing_operations(name,status) VALUES($1,'active') RETURNING id", name)
		station := number("INSERT INTO %s.manufacturing_workstations(name,status) VALUES($1,'active') RETURNING id", name+"机器")
		capacity := number("INSERT INTO %s.manufacturing_workstation_capacities(workstation_id,name,status,batch_size_qty,batch_size_unit,standard_minutes,hourly_rate) VALUES($1,$2,'active',$3,$4,3,12) RETURNING id", station, name, size, unit)
		exec("INSERT INTO %s.manufacturing_workstation_operations(workstation_id,operation_id) VALUES($1,$2)", station, op)
		r := number("INSERT INTO %s.process_routes(name,status) VALUES($1,'active') RETURNING id", name)
		exec("INSERT INTO %s.process_route_operations(route_id,seq,operation,operation_id,standard_cost_capacity_id,batch_size_qty,batch_size_unit) VALUES($1,1,$2,$3,$4,$5,$6)", r, name, op, capacity, size, unit)
		return r, station
	}
	grind, station := route("磨粉", 15, "kg")
	pack, _ := route("挂耳生产", 1000, "件")
	exec("UPDATE %s.process_route_operations SET cost_method='piece',piece_rate=0.315 WHERE route_id=$1", pack)
	bom := number("INSERT INTO %s.production_boms(code,name,output_type,output_material_id,status) VALUES('grind846','熟豆磨粉','material',$1,'active') RETURNING id", powder)
	version := number("INSERT INTO %s.production_bom_versions(bom_id,version_no,status,output_qty,output_unit,process_route_id) VALUES($1,'v1','published',1,'kg',$2) RETURNING id", bom, grind)
	exec("INSERT INTO %s.production_bom_version_items(version_id,material_id,component_type,consume_unit,qty_per_unit) VALUES($1,$2,'material','kg',1)", version, f.BeanID)
	exec("INSERT INTO %s.production_bom_output_bindings(output_type,output_id,bom_id,bom_version_id,is_default) VALUES('material',$1,$2,$3,true)", powder, bom, version)
	exec("UPDATE %s.production_bom_versions SET process_route_id=$2 WHERE id=$1", f.VersionID, pack)
	exec("UPDATE %s.production_bom_version_variants SET process_route_id=$2,spec_name_snapshot='10g挂耳',logistics_weight_g=20 WHERE id=$1", f.BomVariantID, pack)
	exec("UPDATE %s.production_bom_version_items SET material_id=$2,consume_unit='kg',qty_per_unit=0.01 WHERE version_id=$1 AND material_id=$3", f.VersionID, powder, f.BeanID)
	exec("INSERT INTO %s.production_bom_version_items(version_id,variant_id,material_id,component_type,consume_unit,qty_per_unit) VALUES($1,$2,$3,'material','fixed_qty',1)", f.VersionID, f.BomVariantID, filter)
	exec("INSERT INTO %s.outsource_templates(id,name,active) VALUES(846,'挂耳加工费',true)")
	exec("INSERT INTO %s.outsource_template_versions(id,template_id,version_no,status) VALUES(846,846,1,'published')")
	exec("INSERT INTO %s.outsource_template_rules(version_id,fee_type,name,basis,unit_price,pricing_json) VALUES(846,'processing','挂耳','actual_units',1,'{}'),(846,'material','厂供滤袋','factory_material_consumed',0.1,jsonb_build_object('material_id',$1::bigint,'billing_unit','个'))", filter)
	exec("UPDATE %s.customer_portal_profiles SET processing_price_template_id=846 WHERE customer_id=$1", f.CustomerID)
	exec("INSERT INTO %[1]s.outsource_template_rules(version_id,fee_type,name,basis,unit_price,pricing_json) SELECT 846,'processing','磨粉','actual_input_kg',1,jsonb_build_object('operation_id',operation_id,'billing_unit','kg') FROM %[1]s.process_route_operations WHERE route_id=$1", grind)
	repo := NewRepository(pool, schema)
	tx, err := pool.Begin(ctx)
	must(err)
	defer tx.Rollback(ctx)
	must(repo.EnablePrivateProcessingProductTx(ctx, tx, f.ProductID, f.CustomerID, "test"))
	must(tx.Commit(ctx))
	// Simulate a product that was published before the additional catalogue field.
	exec("UPDATE %s.processing_work_order_type_versions SET config=jsonb_set(config,'{bom_components}',(SELECT jsonb_agg(x - 'is_semi_finished') FROM jsonb_array_elements(config->'bom_components') x))")
	types, err := repo.ListProcessingWorkOrderTypesForCustomer(ctx, f.CustomerID)
	must(err)
	if len(types) != 1 {
		t.Fatalf("catalog %+v", types)
	}
	p := types[0]
	var marked bool
	for _, component := range p.BOMComponents {
		if component.MaterialID == powder {
			marked = component.IsSemiFinished
		}
	}
	if !marked {
		t.Fatal("existing catalogue must identify manufactured powder without republishing")
	}
	if mini {
		checkMiniCustomerUpstream(t, ctx, pool, schema, f, p, powder, stock)
		return
	}
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("employee_id", int64(9))
			c.Set("operator_employee", "test846")
			return next(c)
		}
	})
	httpfulfillment.RegisterRoutes(e, httpfulfillment.Dependencies{CustomerFulfillment: upstreamCustomerScope{customer: f.CustomerID}, SharedProcessing: app.NewService(repo, nil)})
	post := func(suffix string, qty int, code int) string {
		t.Helper()
		payload := fmt.Sprintf(`{"work_order_type_id":%d,"type_version_id":%d,"product_id":%d,"bom_spec_id":%d,"qty":%d,"idempotency_key":"upstream-%d"}`, p.ID, p.VersionID, p.ProductID, p.BomSpecID, qty, qty)
		req := httptest.NewRequest(http.MethodPost, "/api/customer-processing/portal/processing-requests"+suffix, strings.NewReader(payload))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rr := httptest.NewRecorder()
		e.ServeHTTP(rr, req)
		if rr.Code != code {
			t.Fatalf("POST %s %d: %s", suffix, rr.Code, rr.Body.String())
		}
		return rr.Body.String()
	}
	preview := func(qty int) app.ProcessingRequestPreview {
		t.Helper()
		var val app.ProcessingRequestPreview
		must(json.Unmarshal([]byte(post("/preview", qty, 200)), &val))
		return val
	}
	checkSupply := func(v app.ProcessingRequestPreview, output, need, have, wantShort int64) {
		t.Helper()
		for _, m := range v.Items[0].Materials {
			if m.MaterialID != powder {
				continue
			}
			u := m.Upstream
			if !m.IsSemiFinished || u == nil || u.MaterialID != f.BeanID || u.RequiredG != need || u.OutputG != output || u.AvailableG != have || u.ShortageG != wantShort {
				t.Fatalf("incorrect grind preview: %+v, projected=%+v", m, u)
			}
			return
		}
		t.Fatal("missing powder")
	}
	exec("UPDATE %s.material_batch_locations SET qty_g=6449 WHERE material_id=$1", f.BeanID)
	short := preview(645)
	if !short.CanSubmit || short.MaterialsReady || short.Items[0].MaxProducibleQty != 644 {
		t.Fatalf("one gram short %#v", short)
	}
	checkSupply(short, 6450, 6450, 6449, 1)
	var placed app.ProcessingRequest
	must(json.Unmarshal([]byte(post("", 645, 200)), &placed))
	if placed.Status != "awaiting_materials" || placed.ProcessingPlan == nil || placed.ProcessingPlan.PendingQty != 645 || !placed.ProcessingPlan.FixedBatch {
		t.Fatal("缺料订单没有待安排")
	}
	if number("SELECT count(*) FROM %s.customer_processing_material_reservations") != 0 || number("SELECT count(*) FROM %s.customer_processing_production_demands") != 0 || number("SELECT count(*) FROM %s.work_orders") != 0 {
		t.Fatal("下单即占用或排产")
	}
	arrange := func() (app.ProcessingRequest, error) {
		a := app.CreateProcessingRequestCommand{ProductionPlanning: true, ManageBatches: true, CustomerID: f.CustomerID, CreatedBy: "test846", IdempotencyKey: "confirm", ProcessingWorkOrderInput: app.ProcessingWorkOrderInput{PendingRequestID: placed.ID}}
		check, e := repo.PreviewProcessingRequest(ctx, a)
		if e != nil {
			t.Fatal("核料失败", e)
		}
		if check.ProcessingPlan == nil || len(check.ProcessingPlan.Nodes) == 0 {
			t.Fatal("missing check")
		}
		a.PlanRevision = check.ProcessingPlan.Revision
		a.Qty = 645
		return repo.CreateProcessingRequest(ctx, a)
	}
	if _, e := arrange(); e == nil {
		t.Fatal("缺料不能安排")
	}
	exec("UPDATE %s.material_batch_locations SET qty_g=6450 WHERE material_id=$1", f.BeanID)
	exec("UPDATE %s.material_batches SET owner_customer_id=9999 WHERE material_id=$1", f.BeanID)
	wrong := preview(645)
	checkSupply(wrong, 6450, 6450, 0, 6450)
	if wrong.MaterialsReady {
		t.Fatal("used another customer's lot")
	}
	exec("UPDATE %s.material_batches SET owner_customer_id=$2 WHERE material_id=$1", f.BeanID, f.CustomerID)
	exec("UPDATE %s.materials SET is_customer_supplied=false WHERE id=$1", f.BeanID)
	if preview(645).MaterialsReady {
		t.Fatal("treated purchased material as customer input")
	}
	exec("UPDATE %s.materials SET is_customer_supplied=true WHERE id=$1", f.BeanID)
	exec("UPDATE %s.production_bom_versions SET material_loss_rate=0.02 WHERE id=$1", version)
	checkSupply(preview(645), 6450, 6582, 6450, 132)
	exec("UPDATE %s.production_bom_versions SET material_loss_rate=0 WHERE id=$1", version)
	seedPortalProcessingMaterialStock(t, ctx, pool, schema, powder, "powder-stock", 1450, 0)
	exec("UPDATE %s.material_batches SET owner_customer_id=$1 WHERE material_id=$2", f.CustomerID, powder)
	exec("UPDATE %s.material_batch_locations SET warehouse='raw_846' WHERE material_id=$1", powder)
	partial := preview(645)
	checkSupply(partial, 5000, 5000, 6450, 0)
	if partial.PricingQuote == nil || partial.PricingQuote.TotalAmount != 714.5 {
		t.Errorf("quote should charge milling on 5kg, got %+v", partial.PricingQuote)
	}
	ready := preview(100)
	for _, m := range ready.Materials {
		if m.Upstream != nil {
			t.Fatal("unnecessary grinding when powder covers order")
		}
	}
	if !ready.CanSubmit || len(ready.Items[0].Operations) != 1 {
		t.Errorf("stocked powder must skip grinding: %+v", ready.Items[0].Operations)
	}
	if stock > 0 {
		var mixed app.ProcessingRequest
		mixed, err = arrange()
		must(err)
		if number("SELECT planned_output_g FROM %s.work_orders WHERE output_material_id=$1", powder) != 6450-stock ||
			number("SELECT sum(required_g) FROM %s.work_order_dependencies WHERE material_id=$1", powder) != 6450-stock {
			t.Fatal("expected only the uncovered powder to be scheduled")
		}
		if mixed.Items[0].CanIncrease {
			t.Error("cannot adjust downstream quantity alone for a scheduled pair")
		}
		_, err = repo.IncreaseProcessingRequest(ctx, app.ProcessingIncreaseCommand{CustomerID: f.CustomerID, RequestID: mixed.ID, ItemID: mixed.Items[0].ID, ExpectedQty: 645, Qty: 646, IdempotencyKey: "increase"})
		if err == nil || !strings.Contains(err.Error(), "前道") {
			t.Errorf("independent resize of downstream order: %v", err)
		}
		assertProcessingUpstreamExecution(t, ctx, pool, schema, f.CustomerID, f.BeanID, f.BagID, powder, filter, stock)
		return
	}
	exec("UPDATE %s.material_batches SET quality_status='hold' WHERE material_id=$1", powder)
	exec("UPDATE %s.manufacturing_workstations SET status='disabled' WHERE id=$1", station)
	if _, e := arrange(); e == nil || !strings.Contains(e.Error(), "工位") {
		t.Fatal("missing station not reported", e)
	}
	if number("SELECT count(*) FROM %s.processing_job_requests") != 1 || number("SELECT count(*) FROM %s.customer_processing_supply_reservations") != 0 || number("SELECT count(*) FROM %s.production_plans") != 0 {
		t.Fatal("unschedulable request left reservations or plan")
	}
	exec("UPDATE %s.manufacturing_workstations SET status='active' WHERE id=$1", station)
	v := preview(645)
	if !v.CanSubmit || len(v.Items) != 1 || v.Items[0].MaxProducibleQty != 645 {
		t.Fatalf("expected 645 bags from 6450g, submit=%v materials=%+v", v.CanSubmit, v.Materials)
	}
	if number("SELECT count(*) FROM %s.work_orders") != 0 {
		t.Fatal("preview wrote work orders")
	}
	var created, again app.ProcessingRequest
	created, err = arrange()
	must(err)
	must(json.Unmarshal([]byte(post("", 645, 200)), &again))
	if created.ID == 0 || created.ID != again.ID || number("SELECT count(*) FROM %s.work_orders") != 2 {
		t.Fatalf("one upstream and one output work order expected, request=%d", created.ID)
	}
	if number("SELECT count(*) FROM %[1]s.work_orders w JOIN %[1]s.job_cards j ON j.work_order_id=w.id WHERE w.output_material_id=$1 AND w.customer_id=$2 AND j.workstation_id=$3", powder, f.CustomerID, station) != 1 {
		t.Fatal("grinding not assigned")
	}

	if number("SELECT count(*) FROM %s.job_cards WHERE started_at IS NOT NULL") != 0 || number("SELECT count(*) FROM %s.stock_entries") != 0 {
		t.Fatal("automatic release started work or posted a movement")
	}
	if number("SELECT count(*) FROM %s.work_order_dependencies WHERE required_g=6450 AND material_id=$1", powder) != 1 {
		t.Fatal("missing dependency on 6450g powder")
	}
	if number("SELECT count(*) FROM %s.audit_logs WHERE entity_type='production_plan' AND action='auto_schedule' AND actor='test846'") != 1 {
		t.Fatal("missing or duplicate auto-schedule log")
	}
	if number("SELECT count(*) FROM %s.customer_processing_supply_reservations WHERE supplier_material_id=$1 AND source_received_qty=6450 AND source_warehouse='raw_846'", f.BeanID) != 1 {
		t.Fatal("missing beans hold")
	}
	if created.Items[0].LinkedWorkOrderID == 0 || created.Items[0].ProductionPlanID == 0 || len(created.Items[0].Operations) != 2 {
		t.Fatal("missing order or operation link")
	}
	for _, m := range created.Items[0].Materials {
		if m.MaterialID == powder && !m.IsSemiFinished {
			t.Error("history mislabels powder")
		}
	}
	after := preview(1)
	if after.MaterialsReady {
		t.Fatal("reserved inputs reused")
	}
	checkSupply(after, 10, 10, 0, 10)
	// Show only the replenishment. A hold and the batch that fulfills it are one commitment.
	seedPortalProcessingMaterialStock(t, ctx, pool, schema, f.BeanID, "new-100g", 100, 0)
	exec("UPDATE %s.material_batches SET owner_customer_id=$1 WHERE batch_code='new-100g'", f.CustomerID)
	exec("UPDATE %s.material_batch_locations SET warehouse='raw_846' WHERE batch_code='new-100g'")
	checkSupply(preview(11), 110, 110, 100, 10)
	assertProcessingUpstreamExecution(t, ctx, pool, schema, f.CustomerID, f.BeanID, f.BagID, powder, filter, stock)
}
