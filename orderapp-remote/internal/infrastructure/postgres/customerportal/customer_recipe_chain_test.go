package customerportal

import (
	"context"
	"encoding/json"
	"fmt"
	bom "orderapp/internal/application/bom"
	portal "orderapp/internal/application/customerportal"
	app "orderapp/internal/application/productcreator"
	prod "orderapp/internal/application/production"
	sales "orderapp/internal/application/sales"
	stockapp "orderapp/internal/application/stock"
	bpg "orderapp/internal/infrastructure/postgres/bom"
	"orderapp/internal/infrastructure/postgres/company"
	"orderapp/internal/infrastructure/postgres/manufacturing"
	pc "orderapp/internal/infrastructure/postgres/productcreator"
	dbprod "orderapp/internal/infrastructure/postgres/production"
	salespg "orderapp/internal/infrastructure/postgres/sales"
	stockrepo "orderapp/internal/infrastructure/postgres/stock"
	"strings"
	"testing"
)

func TestCustomerRecipeSwitchPinsUpstreamVersions(t *testing.T) {
	for _, customerPackaging := range []bool{false, true} {
		t.Run(fmt.Sprintf("customer_packaging_%t", customerPackaging), func(t *testing.T) { verifyCustomerRecipe(t, customerPackaging, false) })
	}
}
func TestCustomerRecipeRetainedStockThroughDrip(t *testing.T) { verifyCustomerRecipe(t, false, true) }
func verifyCustomerRecipe(t *testing.T, customerPackaging, roastForStock bool) {
	ctx := context.Background()
	pool, schema := newCustomerPortalTestDB(t)
	f := seedPortalProcessingBOMSpecFixture(t, ctx, pool, schema)
	ensureProcessingReadFixtures(t, ctx, pool, schema)
	if err := pc.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	if err := manufacturing.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	if err := company.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	id := func(sql string, args ...any) int64 {
		t.Helper()
		var n int64
		if err := pool.QueryRow(ctx, fmt.Sprintf(sql, schema), args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(sql, schema), args...); err != nil {
			t.Fatal(err)
		}
	}
	material := func(code string, owner int64, semi bool) int64 {
		return id(`INSERT INTO %s.materials(code,name,kind,owner_customer_id,is_semi_finished,unit,cost_unit) VALUES($1,$1,'green_bean',$2,$3,'kg','kg') RETURNING id`, code, owner, semi)
	}
	raw := material("生豆", 0, false)
	owned := material("客户生豆", f.CustomerID, false)
	roast := material("熟豆", 0, true)
	powder := material("咖啡粉", 0, true)
	if err := salespg.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	route := func(name string) int64 {
		r := id("INSERT INTO %s.process_routes(name,status) VALUES($1,'active') RETURNING id", name)
		o := id("INSERT INTO %s.manufacturing_operations(name) VALUES($1) RETURNING id", name)
		w := id("INSERT INTO %s.manufacturing_workstations(name) VALUES($1) RETURNING id", name)
		unit := "kg"
		if strings.Contains(name, "制袋") {
			unit = "袋"
		}
		cp := id("INSERT INTO %s.manufacturing_workstation_capacities(workstation_id,name,batch_size_qty,batch_size_unit,standard_minutes) VALUES($1,$2,1,$3,30) RETURNING id", w, name, unit)
		exec("INSERT INTO %s.manufacturing_workstation_operations(workstation_id,operation_id) VALUES($1,$2)", w, o)
		exec("INSERT INTO %s.process_route_operations(route_id,operation,operation_id,seq,standard_cost_capacity_id) VALUES($1,$2,$3,1,$4)", r, name, o, cp)
		return r
	}
	exec("UPDATE %s.materials SET onhand_units=1000 WHERE id=$1", f.BagID)
	packingName := "制袋"
	if roastForStock {
		packingName = "挂耳制袋"
		exec("UPDATE %s.production_bom_version_items SET qty_per_unit=1.02 WHERE material_id=$1 AND version_id=$2", f.BagID, f.VersionID)
	}
	packing := route(packingName)
	exec("UPDATE %s.production_bom_versions SET process_route_id=$1 WHERE id=$2", packing, f.VersionID)
	exec("UPDATE %s.production_bom_version_variants SET process_route_id=$1 WHERE id=$2", packing, f.BomVariantID)
	portalRepo := NewRepository(pool, schema)
	svc := bom.NewService(bpg.NewRepository(pool, schema).WithPrivateProcessingBOMRefresh(portalRepo.RefreshPrivateProcessingDefaultBOMTx))
	stage := func(output, input int64, loss float64) bom.ProductionBomSummary {
		t.Helper()
		b, err := svc.CreateProductionBom(ctx, bom.CreateProductionBomCommand{Name: fmt.Sprint(output), OutputType: "material", OutputID: output, OutputMaterialID: output, OutputQty: 1, OutputUnit: "kg", Actor: "test"})
		if err != nil {
			t.Fatal(err)
		}
		_, err = svc.UpdateProductionBomVersionDraft(ctx, bom.UpdateProductionBomVersionDraftCommand{VersionID: b.LatestVersionID, OutputQty: 1, OutputUnit: "kg", ProcessRouteID: route(map[int64]string{roast: "烘焙", powder: "研磨"}[output]), MaterialLossRate: &loss, Items: []bom.ProductionBomDraftItem{{ComponentType: "material", MaterialID: input, ConsumeUnit: "ratio_pct", RatioPct: 100}}, Actor: "test"})
		if err != nil {
			t.Fatal(err)
		}
		if err = svc.PublishProductionBomVersion(ctx, bom.PublishProductionBomVersionCommand{VersionID: b.LatestVersionID, Actor: "test"}); err != nil {
			t.Fatal(err)
		}
		if _, err = svc.BindProductionBomOutput(ctx, bom.BindProductionBomOutputCommand{OutputType: "material", OutputID: output, BomID: b.ID, BomVersionID: b.LatestVersionID, Actor: "test"}); err != nil {
			t.Fatal(err)
		}
		return b
	}
	upstream := stage(roast, raw, 0.15)
	stage(powder, roast, 0.02)
	exec("INSERT INTO %s.product_unit_definitions(code,name,unit_type,active) VALUES('袋','袋','package',true) ON CONFLICT(code) DO UPDATE SET active=true,deleted_at=NULL")
	exec("UPDATE %s.production_bom_version_variants SET inventory_unit='袋',logistics_weight_g=235 WHERE id=$1", f.BomVariantID)
	exec("UPDATE %s.production_boms SET specification_mode='spec_group' WHERE id=$1", f.BomID)
	exec("UPDATE %s.production_bom_specs SET inventory_unit='袋' WHERE id=$1", f.BomSpecID)
	exec("UPDATE %s.products SET customer_id=$1 WHERE id=$2", f.CustomerID, f.ProductID)
	exec("UPDATE %s.production_bom_version_items SET material_id=$1,qty_per_unit=.010 WHERE material_id=$2 AND version_id=$3", powder, f.BeanID, f.VersionID)
	if customerPackaging {
		exec("UPDATE %s.materials SET owner_customer_id=$2,is_customer_supplied=true,onhand_units=0 WHERE id=$1", f.BagID, f.CustomerID)
		exec("UPDATE %s.material_batches SET owner_customer_id=$2 WHERE material_id=$1", f.BagID, f.CustomerID)
	}
	repo := pc.NewRepository(pool, schema).WithRecipeBOM(svc)
	cmd := app.RecipeSwitch{ProductID: f.ProductID, MaterialID: powder, Mappings: map[int64]int64{raw: owned}}
	apply := func(cmd app.RecipeSwitch) (int64, int64) {
		t.Helper()
		p, err := repo.ReviewCustomerRecipe(ctx, cmd, false, "test")
		if err != nil {
			t.Fatal(err)
		}
		var review struct {
			Token string `json:"review_token"`
		}
		v, _ := json.Marshal(p)
		if err = json.Unmarshal(v, &review); err != nil {
			t.Fatal(err)
		}
		cmd.ReviewToken = review.Token
		saved, err := repo.ReviewCustomerRecipe(ctx, cmd, true, "test")
		if err != nil {
			t.Fatal(err)
		}
		replay, err := repo.ReviewCustomerRecipe(ctx, cmd, true, "test")
		if err != nil || fmt.Sprint(replay) != fmt.Sprint(saved) {
			t.Fatal("repeat publication", replay, err)
		}
		s := saved.(map[string]any)
		return s["material_id"].(int64), s["version_id"].(int64)
	}
	makeProduct := func(code string, owner int64) int64 {
		product := id("INSERT INTO %s.products(name,sku_name,sku_code,product_kind,active,customer_id,visibility,is_processing_product) VALUES($1,$1,$1,'drip_bag',true,$2,'customer_only',true) RETURNING id", code, owner)
		b := id("INSERT INTO %s.production_boms(code,name,output_type,output_product_id,status,specification_mode) VALUES($1,$1,'product',$2,'active','spec_group') RETURNING id", code, product)
		v := id("INSERT INTO %s.production_bom_versions(bom_id,version_no,status,output_qty,output_unit,process_route_id) VALUES($1,'v1','published',1,'袋',$2) RETURNING id", b, packing)
		sp := id("INSERT INTO %s.production_bom_specs(bom_id,code,barcode,spec_key,name,inventory_unit) VALUES($1,$2,$2,'bag','10g','袋') RETURNING id", b, "SPEC-"+code)
		variant := id("INSERT INTO %s.production_bom_version_variants(version_id,bom_spec_id,spec_name_snapshot,inventory_unit,logistics_weight_g,process_route_id,is_default,sort_order) VALUES($1,$2,'10g','袋',12,$3,true,1) RETURNING id", v, sp, packing)
		exec("INSERT INTO %s.production_bom_version_items(version_id,variant_id,material_id,component_type,consume_unit,qty_per_unit) VALUES($1,$2,$3,'material','fixed_qty',.01)", v, variant, powder)
		exec("INSERT INTO %s.production_bom_output_bindings(output_type,output_id,bom_id,bom_version_id,is_default) VALUES('product',$1,$2,$3,true)", product, b, v)
		return product
	}
	otherCustomer := id("INSERT INTO %s.customers(name,active) VALUES('乙',true) RETURNING id")
	bProduct, cProduct := makeProduct("DRIP-B", f.CustomerID), makeProduct("DRIP-C", otherCustomer)
	otherRaw := material("乙生豆", otherCustomer, false)
	seedPortalProcessingMaterialStock(t, ctx, pool, schema, raw, "工厂生豆", 50000, 0)
	seedPortalProcessingMaterialStock(t, ctx, pool, schema, otherRaw, "乙生豆批次", 30000, 0)
	exec("UPDATE %s.material_batches SET owner_customer_id=$1 WHERE material_id=$2", otherCustomer, otherRaw)
	bcmd, ccmd := cmd, cmd
	bcmd.ProductID = bProduct
	ccmd.ProductID = cProduct
	if _, err := repo.ReviewCustomerRecipe(ctx, ccmd, false, "test"); err == nil {
		t.Fatal("cross-customer ingredient accepted")
	}
	ccmd.Mappings = map[int64]int64{raw: otherRaw}
	oldPowder, original := apply(cmd)
	if n := id("SELECT count(*) FROM %s.customer_recipe_outputs"); n != 2 {
		t.Fatal(n)
	}
	if n := id("SELECT count(*) FROM %s.production_bom_version_variants WHERE version_id=$1 AND bom_spec_id=$2", original, f.BomSpecID); n != 1 {
		t.Fatal("stable spec lost")
	}
	bPowder, bVersion := apply(bcmd)
	cPowder, cVersion := apply(ccmd)
	if bPowder != oldPowder || cPowder == oldPowder {
		t.Fatal("shared or isolated material identity", bPowder, cPowder, oldPowder)
	}
	exec("INSERT INTO %s.customer_service_capabilities(customer_id,capability_code,enabled) VALUES($1,'processing',true)", f.CustomerID)
	exec("INSERT INTO %s.warehouses(code,name,kind,customer_id,active,is_virtual) VALUES('C-RAW','客户原料仓','raw',$1,true,true)", f.CustomerID)
	exec("INSERT INTO %s.outsource_templates(id,name,active) VALUES(806,'挂耳代加工',true)")
	exec("INSERT INTO %s.outsource_template_versions(id,template_id,version_no,status) VALUES(806,806,1,'published')")
	exec("INSERT INTO %s.outsource_template_rules(version_id,fee_type,name,basis,unit_price,pricing_json) VALUES(806,'processing','制袋','actual_units',1,'{}')")
	exec("INSERT INTO %s.outsource_template_rules(version_id,fee_type,name,basis,unit_price,pricing_json) VALUES(806,'material','滤袋','factory_material_consumed',0.1,jsonb_build_object('material_id',$1::bigint,'billing_unit','个'))", f.BagID)
	exec("UPDATE %s.customer_portal_profiles SET processing_price_template_id=806 WHERE customer_id=$1", f.CustomerID)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err = portalRepo.EnablePrivateProcessingProductTx(ctx, tx, f.ProductID, f.CustomerID, "test"); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	types, err := portalRepo.ListProcessingWorkOrderTypesForCustomer(ctx, f.CustomerID)
	if err != nil || len(types) != 1 {
		t.Fatalf("types %v %v", types, err)
	}
	request := portal.CreateProcessingRequestCommand{CustomerID: f.CustomerID, IdempotencyKey: "recipe-49", ProcessingWorkOrderInput: portal.ProcessingWorkOrderInput{WorkOrderTypeID: types[0].ID, TypeVersionID: types[0].VersionID, ProductID: f.ProductID, BomSpecID: f.BomSpecID, Qty: 49}}
	preview, err := portalRepo.PreviewProcessingRequest(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	if preview.CanSubmit {
		t.Fatal("No customer stock available")
	}
	assertPortalProcessingMaterialNeed(t, preview.Materials, owned, 589, 0)
	if customerPackaging {
		exec("UPDATE %s.material_batch_locations SET warehouse='C-RAW' WHERE material_id=$1", f.BagID)
	}
	stockService := stockapp.NewService(stockrepo.NewRepository(pool, schema))
	oldRoast := id("SELECT material_id FROM %s.customer_recipe_outputs WHERE source_material_id=$1 AND source_snapshot->>'version_id'=$2 AND recipe_key LIKE $3", roast, fmt.Sprint(upstream.LatestVersionID), fmt.Sprint(f.CustomerID)+"/%")
	employee := id("INSERT INTO %[1]s.company_employees(name,phone,department_id,active) VALUES('员工','PR807',(SELECT id FROM %[1]s.company_departments ORDER BY id LIMIT 1),true) RETURNING id")
	production := dbprod.NewRepository(pool, schema)
	runPlan := func(plan prod.ProductionPlanDetail, stages []int64, rawBatches []prod.PlanMaterialTransferBatch) prod.ProductionPlanSubmitResult {
		t.Helper()
		for _, item := range plan.Items {
			exec(`INSERT INTO %[1]s.production_plan_operation_splits(production_plan_id,production_plan_item_id,operation_seq,operation_id,operation,workstation,batch_size_qty,batch_size_unit,standard_minutes,planned_batch_count,planned_qty,planned_qty_g,planned_minutes) SELECT $1,$2,op.seq,op.operation_id,op.operation,'验收工位',$3,$4,10,1,$3,$5,10 FROM %[1]s.process_route_operations op WHERE op.route_id=$6`, plan.ID, item.ID, item.OutputQty, item.OutputUnit, item.PlannedG, item.ProcessRouteID)
		}
		plan, err := production.GetProductionPlan(ctx, plan.ID)
		if err != nil {
			t.Fatal(err)
		}
		transfer := prod.PlanMaterialTransferCommand{ProductionPlanID: plan.ID, DraftToken: plan.DraftToken, Operator: "仓库", IdempotencyKey: fmt.Sprint("prepare-", plan.ID)}
		previewTransfers, err := production.PreviewPlanMaterialTransfers(ctx, transfer)
		if err != nil {
			t.Fatal("调拨预览", err)
		}
		for _, group := range previewTransfers.Groups {
			transfer.Items = append(transfer.Items, group.Items...)
		}
		for i, item := range transfer.Items {
			for _, source := range plan.ComponentSources {
				if item.SourceID == source.ID && source.ComponentID == owned && len(rawBatches) > 0 {
					transfer.Items[i].Batches = rawBatches
				}
			}
		}
		if len(transfer.Items) == 0 {
			t.Fatalf("没有可调拨批次 %+v", previewTransfers.Unavailable)
		}
		docs, err := production.CreatePlanMaterialTransfers(ctx, transfer)
		if err != nil {
			t.Fatal("调拨", err)
		}
		stock := stockrepo.NewRepository(pool, schema)
		for _, doc := range docs.Documents {
			if _, err = stock.SubmitStockDocument(ctx, doc.ID, "仓库"); err != nil {
				t.Fatal("确认调拨", err)
			}
		}
		released, err := production.SubmitProductionPlan(ctx, prod.SubmitProductionPlanCommand{ID: plan.ID, Operator: "计划员"})
		if err != nil {
			t.Fatal("提交", err)
		}
		for _, material := range stages {
			var work int64
			for _, job := range released.WorkOrders {
				if job.OutputMaterialID == material {
					work = job.ID
				}
			}
			card := id(`SELECT id FROM %s.job_cards WHERE work_order_id=$1 ORDER BY sequence_no,id LIMIT 1`, work)
			pre, e := production.PreviewOperationStart(ctx, card)
			if e != nil || pre.BlockedReason != "" {
				t.Fatalf("开工 %d %s %v", material, pre.BlockedReason, e)
			}
			if _, e = production.TransitionJobCard(ctx, prod.JobCardActionCommand{ID: card, Action: "start", EmployeeID: employee, Operator: "员工", ActualInputQty: pre.InputQty, InputUnit: pre.InputUnit, Materials: pre.Materials, ExpectedVersion: pre.Version, RequestID: fmt.Sprint("start-", card)}); e != nil {
				t.Fatalf("开工 %d: %v", material, e)
			}
			pre, e = production.PreviewOperationCompletion(ctx, card)
			if e != nil || pre.BlockedReason != "" {
				t.Fatal(pre.BlockedReason, e)
			}
			batch := id(`SELECT coalesce(max(id),0) FROM %s.production_execution_batches WHERE job_card_id=$1`, card)
			completion := prod.JobCardActionCommand{ID: card, Action: "complete", EmployeeID: employee, Operator: "员工", ExecutionBatchID: batch, ActualOutputQty: pre.PlannedQty, ActualInputQty: pre.InputQty, InputUnit: pre.InputUnit, ActualOutputPresent: true, OutputUnit: pre.OutputUnit, ExpectedVersion: pre.Version, RequestID: fmt.Sprint("finish-", card)}
			if roastForStock && material == 0 {
				if !pre.ReportByMaterial {
					t.Fatal("挂耳生产未进入逐料报工")
				}
				var filterCount float64
				for _, input := range pre.StartedInputs {
					for _, c := range input.Components {
						qty := c.RemainingQty
						if c.Unit != "g" && qty > 0 {
							filterCount += qty
							qty--
						}
						completion.ComponentActuals = append(completion.ComponentActuals, prod.ComponentActual{ID: c.ID, Qty: qty})
					}
				}
				if filterCount != 50 {
					t.Fatal("厂供滤袋实领", filterCount)
				}
				completion.InputUnit = "kg"
				completion.ActualInputQty = 0.49
				completion.ActualOutputQty = 49
				completion.ReturnUnused = true
			}
			if _, e = production.TransitionJobCard(ctx, completion); e != nil {
				t.Fatalf("完工 %d %v", material, e)
			}
			if _, e = production.TransitionJobCard(ctx, completion); e != nil {
				t.Fatal("重复报工", e)
			}
		}
		return released
	}
	stages := []int64{oldRoast, oldPowder, 0}
	if roastForStock {
		saleProduct := makeProduct("GREEN-SALE", 0)
		bought := receiveRecipeTestSale(t, ctx, pool, schema, f.CustomerID, saleProduct, owned, employee)
		delivery, err := stockService.ReceiveCustomerMaterial(ctx, stockapp.CustomerMaterialReceipt{CustomerID: f.CustomerID, MaterialID: owned, Warehouse: "C-RAW", LotNo: "客户送豆", Unit: "kg", QtyG: 10000, RequestKey: "delivery-10kg"}, "仓库")
		if err != nil {
			t.Fatal(err)
		}
		stockPlan, err := production.CreateProductionPlan(ctx, prod.CreateProductionPlanCommand{SourceType: "stock", Items: []prod.StockProductionTarget{{OutputType: "material", OutputMaterialID: oldRoast, OutputQty: 10.2, TargetWarehouse: "C-RAW"}}, Operator: "计划员", RequestID: "roast-12kg"})
		if err != nil {
			t.Fatal("烘焙备货", err)
		}
		runPlan(stockPlan, []int64{oldRoast}, []prod.PlanMaterialTransferBatch{{BatchCode: bought, QtyG: 8000}, {BatchCode: delivery.Items[0].BatchCode, QtyG: 4000}})
		for batch, left := range map[string]int64{bought: 12000, delivery.Items[0].BatchCode: 6000} {
			if n := id("SELECT sum(qty_g) FROM %s.material_batch_locations WHERE batch_code=$1", batch); n != left {
				t.Fatal("原料按批次实耗", batch, n, left)
			}
		}
		if raw := id("SELECT sum(l.qty_g) FROM %s.material_batch_locations l WHERE material_id=$1", owned); raw != 18000 {
			t.Fatalf("剩余生豆 %d", raw)
		}
		if g := id("SELECT sum(remaining_g) FROM %s.material_batches WHERE material_id=$1 AND owner_customer_id=$2", oldRoast, f.CustomerID); g != 10200 {
			t.Fatal("熟豆实收", g)
		}
		stages = []int64{oldPowder, 0}
	} else {
		for i, g := range []int64{300, 289} {
			_, err = stockService.ReceiveCustomerMaterial(ctx, stockapp.CustomerMaterialReceipt{CustomerID: f.CustomerID, MaterialID: owned, Warehouse: "C-RAW", LotNo: fmt.Sprint("LOT-RAW-", i), Unit: "kg", QtyG: g, RequestKey: fmt.Sprint("raw-", i)}, "仓库")
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	job, err := portalRepo.CreateProcessingRequest(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	if !roastForStock {
		if n := id("SELECT sum(reserved_g) FROM %s.customer_processing_material_reservations WHERE request_id=$1 AND material_id=$2 AND recipe_stage_material_id>0", job.ID, owned); n != 589 {
			t.Fatal("roast reservation", n)
		}
	}
	key := fmt.Sprintf("product:%d:bom_spec:%d::customer:%d::target:%s", f.ProductID, f.BomSpecID, f.CustomerID, job.Items[0].TargetWarehouse)
	plan, err := dbprod.NewRepository(pool, schema).CreateProductionPlan(ctx, prod.CreateProductionPlanCommand{SourceType: "customer_processing", CustomerID: f.CustomerID, From: "2020-01-01", To: "2099-01-01", Selected: map[string]bool{key: true}, Operator: "test", RequestID: "recipe-plan"})
	if err != nil || len(plan.Items) != len(stages) {
		t.Fatalf("expected roast, grind, pack, got %d: %v", len(plan.Items), err)
	}
	if !roastForStock {
		if n := id("SELECT count(*) FROM %[1]s.customer_processing_material_reservations r JOIN %[1]s.production_plan_items i ON i.id=r.production_plan_item_id AND i.output_material_id=r.recipe_stage_material_id WHERE r.request_id=$1 AND r.material_id=$2 AND i.customer_id=$3", job.ID, owned, f.CustomerID); n != 1 {
			t.Fatal("raw not bound to customer's roast operation", n)
		}
	}
	staleCmd := app.RecipeSwitch{ProductID: f.ProductID, MaterialID: oldPowder}
	stale, err := repo.ReviewCustomerRecipe(ctx, staleCmd, false, "test")
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(stale)
	var oldReview struct {
		Token string `json:"review_token"`
	}
	_ = json.Unmarshal(payload, &oldReview)
	staleCmd.ReviewToken = oldReview.Token
	v, err := svc.CreateProductionBomVersion(ctx, bom.CreateProductionBomVersionCommand{BomID: upstream.ID, SourceVersionID: upstream.LatestVersionID, Actor: "test"})
	if err != nil {
		t.Fatal(err)
	}
	exec("UPDATE %s.production_bom_versions SET material_loss_rate=.17 WHERE id=$1", v.ID)
	exec("UPDATE %s.production_bom_version_items SET material_loss_rate=.17 WHERE version_id=$1", v.ID)
	if err = svc.PublishProductionBomVersion(ctx, bom.PublishProductionBomVersionCommand{VersionID: v.ID, Actor: "test"}); err != nil {
		t.Fatal(err)
	}
	targets, err := repo.CustomerRecipeTargets(ctx, roast)
	if err != nil {
		t.Fatal(err)
	}
	targetsJSON, _ := json.Marshal(targets)
	if strings.Count(string(targetsJSON), `"product_id"`) != 3 {
		t.Fatal("indirect customer product missing")
	}
	if _, err := repo.ReviewCustomerRecipe(ctx, staleCmd, true, "test"); err == nil {
		t.Fatal("stale preview accepted")
	}
	pending, err := repo.CustomerRecipeTargets(ctx, 0)
	pendingJSON, _ := json.Marshal(pending)
	if err != nil || strings.Count(string(pendingJSON), `"product_id"`) != 3 {
		t.Fatalf("待升级商品 %s %v", pendingJSON, err)
	}
	cmd.MaterialID = oldPowder
	cmd.Mappings = nil
	assertUpgradeEstimate := func(product, material, ingredient int64) {
		t.Helper()
		trial := app.RecipeSwitch{ProductID: product, MaterialID: material, TrialOutputQty: 0.49}
		result, err := repo.ReviewCustomerRecipe(ctx, trial, false, "test")
		if err != nil {
			t.Fatal(err)
		}
		var response struct {
			Estimate struct {
				Previous, Current []struct {
					Material int64 `json:"material_id"`
					Grams    int64 `json:"grams"`
				}
			}
		}
		encoded, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(encoded, &response); err != nil {
			t.Fatal(err)
		}
		estimate := response.Estimate
		if len(estimate.Previous) != 1 || len(estimate.Current) != 1 || estimate.Previous[0].Material != ingredient || estimate.Current[0].Material != ingredient || estimate.Previous[0].Grams != 589 || estimate.Current[0].Grams != 603 {
			t.Fatalf("同产量的客户生豆试算应为 589g / 603g，实际 %+v", estimate)
		}
	}
	assertUpgradeEstimate(f.ProductID, oldPowder, owned)
	nextPowder, latest := apply(cmd)
	frozen, err := repo.FrozenProcessingRecipes(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := json.Marshal(frozen)
	var history []struct {
		Source struct {
			Inputs []struct {
				Version int64   `json:"version_id"`
				Loss    float64 `json:"material_loss_rate"`
			} `json:"inputs"`
		}
	}
	if err != nil || json.Unmarshal(snapshot, &history) != nil || len(history) != 1 || len(history[0].Source.Inputs) != 1 || history[0].Source.Inputs[0].Version != upstream.LatestVersionID || history[0].Source.Inputs[0].Loss != 0.15 {
		t.Fatalf("旧工单应展示确认时的烘焙配方：%s", snapshot)
	}
	oldRequest := request
	oldRequest.IdempotencyKey = "stale-request"
	if _, err := portalRepo.CreateProcessingRequest(ctx, oldRequest); err == nil {
		t.Fatal("旧版商品预览仍可提交")
	}
	updated, err := portalRepo.ListProcessingWorkOrderTypesForCustomer(ctx, f.CustomerID)
	if err != nil || len(updated) != 1 {
		t.Fatal("新版商品目录", updated, err)
	}
	fresh := request
	fresh.WorkOrderTypeID = updated[0].ID
	fresh.TypeVersionID = updated[0].VersionID
	afterUpgrade, err := portalRepo.PreviewProcessingRequest(ctx, fresh)
	if err != nil {
		t.Fatal("新版商品试算", err)
	}
	assertPortalProcessingMaterialNeed(t, afterUpgrade.Materials, owned, 603, 0)
	pending, err = repo.CustomerRecipeTargets(ctx, 0)
	pendingJSON, _ = json.Marshal(pending)
	if err != nil || strings.Count(string(pendingJSON), `"product_id"`) != 2 {
		t.Fatalf("未勾选商品 %s %v", pendingJSON, err)
	}
	if nextPowder == oldPowder || original == latest {
		t.Fatal("upstream edit leaked into existing version")
	}
	if n := id("SELECT count(*) FROM %s.production_bom_version_items WHERE version_id=$1 AND material_id=$2", original, oldPowder); n != 1 {
		t.Fatal("old product changed")
	}
	if n := id("SELECT count(*) FROM %s.customer_recipe_outputs"); n != 6 {
		t.Fatal(n)
	}
	for product, version := range map[int64]int64{bProduct: bVersion, cProduct: cVersion} {
		if n := id("SELECT bom_version_id FROM %s.production_bom_output_bindings WHERE output_type='product' AND output_id=$1 AND is_default", product); n != version {
			t.Fatal("unselected version changed", product, n)
		}
	}
	assertUpgradeEstimate(bProduct, bPowder, owned)
	assertUpgradeEstimate(cProduct, cPowder, otherRaw)
	released := runPlan(plan, stages, nil)
	var packingWork int64
	for _, work := range released.WorkOrders {
		if work.OutputProductID == f.ProductID {
			packingWork = work.ID
		}
	}
	if packingWork == 0 {
		t.Fatal("missing drip work order")
	}
	for _, stage := range []int64{oldRoast, oldPowder} {
		if n := id("SELECT count(*) FROM %s.material_batches WHERE material_id=$1 AND owner_customer_id=$2 AND qty_g>0", stage, f.CustomerID); n != 1 {
			t.Fatal("customer output batch", stage, n)
		}
	}
	if roastForStock {
		var finished string
		if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT batch_code FROM %s.stock_batches WHERE item_type='finished_product' AND item_id=$1 AND owner_customer_id=$2 AND qty_units=49", schema), f.ProductID, f.CustomerID).Scan(&finished); err != nil {
			t.Fatal(err)
		}
		trace, err := stockrepo.NewRepository(pool, schema).GetStockTrace(ctx, stockapp.StockTraceQuery{BatchCode: finished})
		if err != nil {
			t.Fatal("成品批次追溯", err)
		}
		seen := map[string]bool{}
		for _, origin := range trace.Origins {
			if origin.Document != "" {
				seen[origin.Source] = true
			}
		}
		if len(trace.Origins) < 5 || !seen["留厂购豆"] || !seen["客户来料"] {
			t.Fatalf("成品至两笔原料来源 %+v", trace.Origins)
		}
		if n := id("SELECT coalesce(sum(r.qty),0)::bigint FROM %[1]s.production_started_input_returns r JOIN %[1]s.production_started_input_components c ON c.id=r.component_id JOIN %[1]s.production_started_inputs i ON i.id=c.input_id WHERE i.work_order_id=$1 AND c.component_type='material' AND c.component_id=$2 AND c.owner_customer_id=0", packingWork, f.BagID); n != 1 {
			t.Fatal("滤袋实退", n)
		}
		if n := id("SELECT sum(qty_g) FROM %s.material_batches WHERE material_id=$1 AND owner_customer_id=$2", oldPowder, f.CustomerID); n != 490 {
			t.Fatal("研磨实收", n)
		}
		if n := id("SELECT sum(remaining_g) FROM %s.material_batches WHERE material_id=$1 AND owner_customer_id=$2", oldRoast, f.CustomerID); n != 9700 {
			t.Fatal("剩余熟豆", n)
		}
	} else {
		if n := id("SELECT count(distinct material_batch_id) FROM %s.customer_processing_material_reservations WHERE request_id=$1 AND material_id=$2 AND recipe_stage_material_id=$3 AND consumed_g>0", job.ID, owned, oldRoast); n != 2 {
			var rows string
			_ = pool.QueryRow(ctx, fmt.Sprintf("SELECT jsonb_agg(jsonb_build_array(material_batch_id,recipe_stage_material_id,reserved_g,consumed_g,status,source_warehouse_code))::text FROM %s.customer_processing_material_reservations WHERE request_id=$1 AND material_id=$2", schema), job.ID, owned).Scan(&rows)
			t.Fatal("实耗批次及烘焙工序", n, rows)
		}
		if n := id("SELECT sum(consumed_g) FROM %s.customer_processing_material_reservations WHERE request_id=$1 AND material_id=$2", job.ID, owned); n != 589 {
			t.Fatal("customer raw consumption", n)
		}
	}
	if n := id("SELECT remaining_g FROM %s.material_batches WHERE material_id=$1 AND owner_customer_id=$2", otherRaw, otherCustomer); n != 30000 {
		t.Fatal("乙的生豆余额", n)
	}
	salesRepo := salespg.NewRepository(pool, schema)
	billCmd := sales.ConfirmProcessingBillingCommand{CustomerID: f.CustomerID, TemplateVersionID: 806, WorkOrderIDs: []int64{packingWork}, Actor: "财务"}
	bill, err := salesRepo.ConfirmProcessingBilling(ctx, billCmd)
	wantBill := 53.90
	if customerPackaging {
		wantBill = 49
	}
	if err != nil || bill.TotalAmount != wantBill {
		t.Fatalf("49 袋工费与 49 个厂供滤袋 %+v %v", bill, err)
	}
	repeat, err := salesRepo.ConfirmProcessingBilling(ctx, billCmd)
	if err != nil || !repeat.Reused || repeat.TotalAmount != bill.TotalAmount {
		t.Fatalf("重复出账 %+v %v", repeat, err)
	}
}
