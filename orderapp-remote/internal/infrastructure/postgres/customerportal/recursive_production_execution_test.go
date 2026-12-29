package customerportal

import (
	"context"
	"fmt"
	"testing"

	portalapp "orderapp/internal/application/customerportal"
	production "orderapp/internal/application/production"
	sales "orderapp/internal/application/sales"
	stock "orderapp/internal/application/stock"
	"orderapp/internal/infrastructure/postgres/company"
	"orderapp/internal/infrastructure/postgres/orderresolution"
	dbproduction "orderapp/internal/infrastructure/postgres/production"
	dbsales "orderapp/internal/infrastructure/postgres/sales"
	dbstock "orderapp/internal/infrastructure/postgres/stock"
)

func TestRecursiveProcessingExecutionAndBilling(t *testing.T) {
	executeRecursiveBox(t, 10)
}

func TestRecursiveProcessingShortReceipt(t *testing.T) {
	executeRecursiveBox(t, 9)
}

func executeRecursiveBox(t *testing.T, actualBoxes int64) {
	t.Helper()
	ctx := context.Background()
	pool, schema, cmd := seedDynamicBox(t, 36, 1000)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	id := func(query string, args ...any) int64 {
		t.Helper()
		var n int64
		must(pool.QueryRow(ctx, fmt.Sprintf(query, schema), args...).Scan(&n))
		return n
	}
	// The quote fixture seeds lots and ledger only. A posted transfer also
	// requires the customer's warehouse balance.
	_, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s.finished_inventory(product_id,bom_spec_id,bom_variant_id,spec_g,warehouse,owner_customer_id,onhand_units)
 SELECT item_id,bom_spec_id,bom_variant_id,spec_g,'PR600-CUSTOMER-FINISHED',owner_customer_id,remaining_units FROM %[1]s.stock_batches WHERE batch_code='BOX-IN'`, schema))
	must(err)
	if actualBoxes == 10 {
		// The same route is also used for regular sales. Its standard final
		// destination is not an appropriate receipt for these customer singles.
		_, err = pool.Exec(ctx, fmt.Sprintf(`UPDATE %s.process_route_operations SET execution_json='{"version":1,"node_key":"drip","receipt_enabled":true,"source_warehouse":"wip","receipt_warehouse":"finished_goods","output_unit":"袋"}' WHERE operation='挂耳制袋'`, schema))
		must(err)
	}
	must(company.EnsureSchema(ctx, pool, schema))
	must(orderresolution.EnsureSchema(ctx, pool, schema))
	employee := id(`INSERT INTO %[1]s.company_employees(name,phone,department_id,active)VALUES('测试员工','PR856',(SELECT id FROM %[1]s.company_departments ORDER BY id LIMIT 1),true)RETURNING id`)
	portal := NewRepository(pool, schema)
	p, err := portal.PreviewProcessingRequest(ctx, cmd)
	must(err)
	if !p.CanSubmit || p.ProcessingPlan == nil {
		t.Fatal("加工预览缺少生产链")
	}
	cmd.PlanRevision = p.ProcessingPlan.Revision
	request, err := portal.CreateProcessingRequest(ctx, cmd)
	must(err)
	if n := id("SELECT count(*) FROM %s.audit_logs WHERE entity_type='production_plan' AND action='auto_schedule'"); n != 1 {
		t.Fatalf("自动排产日志数 %d", n)
	}
	if n := id("SELECT count(*) FROM %s.work_orders WHERE customer_id=$1 AND sales_spec_snapshot_json?'processing_recursive_request_id'", cmd.CustomerID); n != 4 {
		t.Fatalf("应当生成烘焙、研磨、挂耳制袋、挂耳装盒各一单，实际 %d", n)
	}
	if n := id("SELECT count(*) FROM %s.work_order_dependencies"); n != 3 {
		t.Fatalf("工序接续关系异常 %d", n)
	}
	repo := dbproduction.NewRepository(pool, schema)
	shop := production.NewService(repo)
	inventory := stock.NewService(dbstock.NewRepository(pool, schema))
	work := func(op string) int64 {
		t.Helper()
		return id("SELECT work_order_id FROM %s.job_cards WHERE operation=$1", op)
	}
	roast, grind, pack, box := work("咖啡烘焙"), work("研磨"), work("挂耳制袋"), work("挂耳装盒")
	card := func(wo int64) int64 { t.Helper(); return id("SELECT id FROM %s.job_cards WHERE work_order_id=$1", wo) }
	if n := id("SELECT sum(reserved_units) FROM %s.customer_processing_material_reservations WHERE work_order_id=$1 AND component_type='material'", box); n != 10 {
		t.Fatalf("装盒包材预留 %d", n)
	}
	if n := id("SELECT sum(reserved_units) FROM %s.customer_processing_material_reservations WHERE work_order_id=$1 AND component_type='material'", pack); n != 64 {
		t.Fatalf("制袋包材预留 %d", n)
	}
	for _, wo := range []int64{roast, grind, pack, box} {
		_, items, err := repo.GetWorkOrderFrozenSourceIssueItems(ctx, wo)
		must(err)
		for _, i := range items {
			if i.OwnerCustomerID != cmd.CustomerID || i.ToWarehouse != "wip" || i.BatchCode == "" {
				t.Fatalf("错误批次 %+v", i)
			}
			if i.ProductID > 0 && (i.BatchCode != "BOX-IN" || i.QtyUnits != 36 || wo != box) {
				t.Fatalf("错领成品 %+v", i)
			}
			_, err = inventory.CreateAndSubmitStockDocument(ctx, stock.StockDocumentCommand{Purpose: stock.PurposeMaterialTransferForManufacture, WorkOrderID: wo, Operator: "PR856", Items: []stock.StockDocumentItemCommand{{
				ItemType: i.ItemType, MaterialID: i.MaterialID, ProductID: i.ProductID, BomSpecID: i.BomSpecID, BomVariantID: i.BomVariantID, SpecG: i.SpecG, InventoryUnit: i.InventoryUnit, OwnerCustomerID: i.OwnerCustomerID,
				QtyG: i.QtyG, QtyUnits: i.QtyUnits, BatchCode: i.BatchCode, FromWarehouse: i.FromWarehouse, ToWarehouse: i.ToWarehouse,
			}}})
			if err != nil {
				t.Fatalf("领料 %+v 失败 %v", i, err)
			}
		}
		_, items, err = repo.GetWorkOrderFrozenSourceIssueItems(ctx, wo)
		must(err)
		if len(items) > 0 {
			t.Fatalf("重复领料 %+v", items)
		}
	}
	start := func(wo int64, key string) error {
		t.Helper()
		p, err := shop.PreviewOperationStart(ctx, card(wo))
		must(err)
		_, err = shop.StartJobCard(ctx, production.JobCardActionCommand{ID: p.JobCardID, EmployeeID: employee, Operator: "PR856", RequestID: key, ExpectedVersion: p.Version, ActualInputQty: p.InputQty, InputUnit: p.InputUnit, Materials: p.Materials})
		return err
	}
	if err = start(box, "early-box"); err == nil {
		t.Fatal("只有36袋，不能提前装10盒")
	}
	if n := id("SELECT sum(consumed_units) FROM %s.work_order_material_reservation_batches WHERE work_order_id=$1", box); n != 0 {
		t.Fatalf("等待前道期间已扣料 %d", n)
	}
	for _, wo := range []int64{roast, grind, pack, box} {
		if err = start(wo, fmt.Sprint("start-", wo)); err != nil {
			t.Fatalf("工单 %d 开工 %v", wo, err)
		}
		p, err := shop.PreviewOperationCompletion(ctx, card(wo))
		must(err)
		qty := map[int64]float64{roast: 0.64, grind: 0.64, pack: 64, box: 10}[wo]
		if wo != roast && p.PlannedQty != qty {
			t.Fatalf("工单%d 计划产量 %v %s，期望 %v", wo, p.PlannedQty, p.OutputUnit, qty)
		}
		if wo == box {
			qty = float64(actualBoxes)
		}
		done := true
		finish := production.JobCardActionCommand{ID: p.JobCardID, EmployeeID: employee, Operator: "PR856", RequestID: fmt.Sprint("done-", wo), ExpectedVersion: p.Version, ActualInputQty: p.InputQty, InputUnit: p.InputUnit, ActualOutputPresent: true, ActualOutputQty: qty, OutputUnit: p.OutputUnit, ActualMinutes: 10, FinishOperation: &done, DifferenceReason: "按实际用料完工", ExecutionBatchID: id("SELECT COALESCE(max(id),0) FROM %s.production_execution_batches WHERE job_card_id=$1", p.JobCardID)}
		if p.ReportByMaterial {
			finish.InputUnit = "kg"
			for _, in := range p.StartedInputs {
				for _, c := range in.Components {
					finish.ComponentActuals = append(finish.ComponentActuals, production.ComponentActual{ID: c.ID, Qty: c.RemainingQty})
				}
			}
		}
		if _, err = shop.CompleteJobCard(ctx, finish); err != nil {
			t.Fatalf("工单%d 完工 %v，计划 %v %s，投入 %v %s", wo, err, p.PlannedQty, p.OutputUnit, p.InputQty, p.InputUnit)
		}
	}
	if n := id("SELECT sum(consumed_g) FROM %s.work_order_material_reservations WHERE work_order_id=$1", roast); n != 800 {
		t.Fatalf("生豆实耗 %d", n)
	}
	if n := id("SELECT sum(consumed_units) FROM %s.customer_processing_material_reservations WHERE work_order_id=$1 AND component_type='finished_product'", box); n != 36 {
		t.Fatalf("装盒实耗现货 %d", n)
	}
	if n := id("SELECT sum(consumed_units) FROM %s.work_order_material_reservation_batches WHERE work_order_id=$1 AND component_type='product'", box); n != 100 {
		t.Fatalf("装盒实耗全部挂耳 %d", n)
	}
	if n := id("SELECT sum(remaining_units) FROM %s.stock_batches WHERE item_type='finished_product' AND owner_customer_id=$1", cmd.CustomerID); n != actualBoxes {
		t.Fatalf("最终成品库存 %d", n)
	}
	parent, err := portal.GetProcessingRequest(ctx, cmd.CustomerID, request.ID)
	must(err)
	if parent.ProcessingPlan == nil || parent.ProcessingPlan.PendingQty != float64(10-actualBoxes) {
		t.Fatalf("10 盒实收 %d 后待补应为 %d，实际 %+v", actualBoxes, 10-actualBoxes, parent.ProcessingPlan)
	}
	if actualBoxes == 9 {
		recheck := portalapp.CreateProcessingRequestCommand{CustomerID: cmd.CustomerID, CreatedBy: "PR856", ManageBatches: true, ProcessingWorkOrderInput: portalapp.ProcessingWorkOrderInput{PendingRequestID: request.ID}}
		trial, err := portal.PreviewProcessingRequest(ctx, recheck)
		must(err)
		if trial.ProcessingPlan == nil || trial.ProcessingPlan.TargetQty != 1 || trial.ProcessingPlan.ReadyQty != 1 {
			t.Fatalf("少产后员工复核应仅试算1盒 %+v", trial.ProcessingPlan)
		}
		recheck.ClosePending = true
		recheck.IdempotencyKey = "close-received-short"
		recheck.PlanRevision = parent.ProcessingPlan.Revision
		closed, err := portal.CreateProcessingRequest(ctx, recheck)
		must(err)
		plan := closed.ProcessingPlan
		if plan == nil || plan.PendingQty != 0 || plan.ClosedQty != 1 || len(plan.Batches) != 1 || plan.Batches[0].ActualQty != 9 || plan.Batches[0].Status != "completed" {
			t.Fatalf("关闭待补未保留实际入库 %+v", plan)
		}
		if n := id("SELECT count(*) FROM %s.work_orders WHERE status='completed'"); n != 4 {
			t.Fatalf("关闭待补后原完成工单数 %d", n)
		}
	}
	// Stocked singles cover 3.6 boxes first. Bill only the remaining
	// received boxes at the combined rate, plus actual roasting and grinding.
	expectedCharge := map[int64]float64{10: 99.2, 9: 87.2}[actualBoxes]
	billing := dbsales.NewRepository(pool, schema)
	fee, err := billing.PreviewProcessingBilling(ctx, sales.PreviewProcessingBillingCommand{CustomerID: cmd.CustomerID, TemplateID: 819, TemplateVersionID: 819, WorkOrderIDs: []int64{box}})
	must(err)
	if fee.TotalAmount != expectedCharge {
		t.Fatalf("加工费 %v 预期 %v，明细 %+v", fee.TotalAmount, expectedCharge, fee.Lines)
	}
	if _, err = billing.PreviewProcessingBilling(ctx, sales.PreviewProcessingBillingCommand{CustomerID: cmd.CustomerID, TemplateID: 819, TemplateVersionID: 819, WorkOrderIDs: []int64{pack}}); err == nil {
		t.Fatal("前道工单不能重复独立结算")
	}
}

func TestRecursiveProcessingDeferToManualScheduling(t *testing.T) {
	ctx := context.Background()
	pool, schema, cmd := seedDynamicBox(t, 100, 0)
	if _, err := pool.Exec(ctx, fmt.Sprintf("UPDATE %s.manufacturing_workstation_capacities SET status='disabled' WHERE code='挂耳装盒'", schema)); err != nil {
		t.Fatal(err)
	}
	portal := NewRepository(pool, schema)
	p, err := portal.PreviewProcessingRequest(ctx, cmd)
	if err != nil || p.ProcessingPlan == nil {
		t.Fatal("预览", err)
	}
	cmd.PlanRevision = p.ProcessingPlan.Revision
	request, err := portal.CreateProcessingRequest(ctx, cmd)
	if err != nil || len(request.Items) != 1 {
		t.Fatal("缺少工位应保留待排产", err)
	}
	var audit int
	if err = pool.QueryRow(ctx, fmt.Sprintf("SELECT count(*) FROM %s.audit_logs WHERE entity_type='processing_job_request_item' AND action='defer_auto_schedule'", schema)).Scan(&audit); err != nil || audit != 1 {
		t.Fatalf("人工排产日志 %d %v", audit, err)
	}
	var pending, planned, reserved int64
	if err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT (SELECT count(*) FROM %[1]s.processing_job_request_items WHERE status='awaiting_schedule' AND linked_work_order_id=0 AND production_plan_id=0),(SELECT count(*) FROM %[1]s.production_plans),(SELECT sum(reserved_units) FROM %[1]s.customer_processing_material_reservations WHERE status='reserved' AND component_type='finished_product' AND production_plan_id=0)`, schema)).Scan(&pending, &planned, &reserved); err != nil || pending != 1 || planned != 0 || reserved != 100 {
		t.Fatalf("待排产=%d，计划=%d，挂耳预留=%d，err=%v", pending, planned, reserved, err)
	}
	if _, err = pool.Exec(ctx, fmt.Sprintf("UPDATE %s.manufacturing_workstation_capacities SET status='active' WHERE code='挂耳装盒'", schema)); err != nil {
		t.Fatal(err)
	}
	key := fmt.Sprintf("product:%d:bom_spec:%d::customer:%d::target:%s", cmd.ProductID, cmd.BomSpecID, cmd.CustomerID, request.Items[0].TargetWarehouse)
	plan, err := dbproduction.NewRepository(pool, schema).CreateProductionPlan(ctx, production.CreateProductionPlanCommand{SourceType: "erp_order", CustomerID: cmd.CustomerID, From: "2020-01-01", To: "2099-01-01", Selected: map[string]bool{key: true}, Operator: "PR856", RequestID: "manual-box-only"})
	if err != nil || len(plan.Items) != 1 || plan.Items[0].OutputQty != 10 || plan.Items[0].ProcessingRequestItemID != request.Items[0].ID {
		t.Fatalf("人工排产未复用仅装盒任务，任务数=%d err=%v", len(plan.Items), err)
	}
}

// 10 boxes -> 70 singles + 30 from inventory -> grind 500g plus 200g
// existing powder -> roast 300g plus 200g roasted beans -> 375g green.
func TestRecursiveProcessingMixedStockAndFrozenVariant(t *testing.T) {
	ctx := context.Background()
	pool, s, cmd := seedDynamicBox(t, 30, 375)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	number := func(query string, args ...any) int64 {
		t.Helper()
		var n int64
		must(pool.QueryRow(ctx, fmt.Sprintf(query, s), args...).Scan(&n))
		return n
	}
	for _, name := range []string{"研磨", "咖啡烘焙"} {
		mat := number("SELECT id FROM %s.materials WHERE name=$1", name)
		seedPortalProcessingMaterialStock(t, ctx, pool, s, mat, "existing-"+name, 200, 0)
		_, err := pool.Exec(ctx, fmt.Sprintf("UPDATE %s.material_batches SET owner_customer_id=$1 WHERE material_id=$2", s), cmd.CustomerID, mat)
		must(err)
		_, err = pool.Exec(ctx, fmt.Sprintf("UPDATE %s.material_batch_locations SET warehouse='PR819-RAW' WHERE material_id=$1", s), mat)
		must(err)
	}
	// Deliberately place a previous variant first in the same warehouse's FIFO.
	spec := number("SELECT bom_spec_id FROM %s.stock_batches WHERE batch_code='BOX-IN'")
	bom := number("SELECT bom_id FROM %s.production_bom_specs WHERE id=$1", spec)
	current := number("SELECT bom_version_id FROM %s.production_bom_output_bindings WHERE bom_id=$1 AND is_default", bom)
	old := seedPortalMallArchivedVariant(t, ctx, pool, s, portalProcessingBOMSpecFixture{BomID: bom, BomSpecID: spec})
	previous := number("SELECT version_id FROM %s.production_bom_version_variants WHERE id=$1", old)
	publish := func(version int64) {
		t.Helper()
		_, err := pool.Exec(ctx, fmt.Sprintf("UPDATE %s.production_bom_versions SET status='archived' WHERE bom_id=$1", s), bom)
		must(err)
		_, err = pool.Exec(ctx, fmt.Sprintf("UPDATE %s.production_bom_versions SET status='published' WHERE id=$1", s), version)
		must(err)
		_, err = pool.Exec(ctx, fmt.Sprintf("UPDATE %s.production_bom_output_bindings SET bom_version_id=$1 WHERE bom_id=$2 AND is_default", s), version, bom)
		must(err)
	}
	publish(previous)
	_, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s.stock_batches(batch_code,item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,qty_units,remaining_units,created_at)
 SELECT 'OLD-BOX-IN',item_type,item_id,bom_spec_id,%[2]d,owner_customer_id,90,90,now()-interval '1 day' FROM %[1]s.stock_batches WHERE batch_code='BOX-IN';
 INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,source_batch_code,warehouse,qty_change_units)
 SELECT item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,batch_code,'PR600-CUSTOMER-FINISHED',90 FROM %[1]s.stock_batches WHERE batch_code='OLD-BOX-IN'`, s, old))
	publish(current)
	must(err)
	portal := NewRepository(pool, s)
	p, err := portal.PreviewProcessingRequest(ctx, cmd)
	must(err)
	if !p.CanSubmit || p.ProcessingPlan == nil || p.ProcessingPlan.ReadyQty != 10 {
		t.Fatalf("数量预览 %+v", p.ProcessingPlan)
	}
	cmd.PlanRevision = p.ProcessingPlan.Revision
	_, err = portal.CreateProcessingRequest(ctx, cmd)
	must(err)
	if n := number("SELECT coalesce(sum(reserved_units),0) FROM %s.work_order_material_reservation_batches WHERE component_type='product' AND batch_code='BOX-IN'"); n != 30 {
		t.Fatalf("实际冻结原版本成品 %d，期望 30", n)
	}
	for op, expect := range map[string]int64{"咖啡烘焙": 375, "研磨": 500, "挂耳制袋": 700} {
		if n := number(`SELECT sum(r.required_g) FROM %[1]s.work_order_material_reservations r JOIN %[1]s.job_cards j ON j.work_order_id=r.work_order_id WHERE j.operation=$1`, op); n != expect {
			t.Errorf("工序%s 预计投料%dg 期望%dg", op, n, expect)
		}
	}
	if n := number(`SELECT sum(required_g) FROM %s.work_order_dependencies WHERE component_type='material'`); n != 800 {
		t.Errorf("磨粉和熟豆接续只应补缺口，共%dg", n)
	}
}
