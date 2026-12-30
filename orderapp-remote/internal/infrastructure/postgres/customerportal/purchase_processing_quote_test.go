package customerportal

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	cf "orderapp/internal/application/customerfulfillment"
	pa "orderapp/internal/application/production"
	sales "orderapp/internal/application/sales"
	rd "orderapp/internal/domain/orderresolution"
	"orderapp/internal/infrastructure/postgres/company"
	fulfillment "orderapp/internal/infrastructure/postgres/customerfulfillment"
	"orderapp/internal/infrastructure/postgres/manufacturing"
	resolution "orderapp/internal/infrastructure/postgres/orderresolution"
	prod "orderapp/internal/infrastructure/postgres/production"
	dbsales "orderapp/internal/infrastructure/postgres/sales"
	"strings"
	"testing"
	"time"
)

func TestPurchaseProcessingQuoteFromPublishedFactoryRecipes(t *testing.T) {
	verifyPurchaseThroughShipping(t, false, nil)
}
func TestOnDemandOriginalOrderDripThroughShipping(t *testing.T) {
	verifyPurchaseThroughShipping(t, true, nil)
}
func TestPurchaseRoastDraftReview(t *testing.T) {
	verifyPurchaseThroughShipping(t, false, verifyPurchaseRoastDraft)
}

type purchaseDraftCheck func(*testing.T, context.Context, *pgxpool.Pool, string, portalProcessingBOMSpecFixture, sales.SaveOrderCommand, int64, int64, int64)

func verifyPurchaseThroughShipping(t *testing.T, direct bool, check purchaseDraftCheck) {
	ctx := context.Background()
	pool, schema := newCustomerPortalTestDB(t)
	f := seedPortalProcessingBOMSpecFixture(t, ctx, pool, schema)
	if err := company.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	for _, e := range []error{manufacturing.EnsureSchema(ctx, pool, schema), dbsales.EnsureSchema(ctx, pool, schema), fulfillment.EnsureSchema(ctx, pool, schema), resolution.EnsureSchema(ctx, pool, schema)} {
		if e != nil {
			t.Fatal(e)
		}
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := pool.Exec(ctx, fmt.Sprintf(q, schema), args...); e != nil {
			t.Fatal(e)
		}
	}
	id := func(q string, args ...any) int64 {
		t.Helper()
		var val int64
		if e := pool.QueryRow(ctx, fmt.Sprintf(q, schema), args...).Scan(&val); e != nil {
			t.Fatal(e)
		}
		return val
	}
	exec(`UPDATE %s.products SET customer_id=0,visibility='public' WHERE id=$1`, f.ProductID)
	exec(`UPDATE %s.materials SET is_semi_finished=true,owner_customer_id=0 WHERE id=$1`, f.BeanID)
	exec(`UPDATE %s.materials SET kind='pack',owner_customer_id=0 WHERE id=$1`, f.BagID)
	exec(`UPDATE %s.production_bom_versions SET main_input_material_id=$2 WHERE id=$1`, f.VersionID, f.BeanID)
	exec(`UPDATE %s.production_bom_version_variants SET spec_name_snapshot='454g袋装',inventory_unit='袋' WHERE id=$1`, f.BomVariantID)
	exec(`UPDATE %s.production_bom_version_items SET qty_per_unit=0.454,consume_unit='kg' WHERE variant_id=$1 AND material_id=$2`, f.BomVariantID, f.BeanID)
	route := func(code string) (int64, int64) {
		op := id(`INSERT INTO %s.manufacturing_operations(code,name,status)VALUES($1,$1,'active')RETURNING id`, code)
		rt := id(`INSERT INTO %s.process_routes(name,status)VALUES($1,'active')RETURNING id`, code)
		exec(`INSERT INTO %s.process_route_operations(route_id,operation,operation_id,seq)VALUES($1,$2,$3,1)`, rt, code, op)
		return rt, op
	}
	grind, _ := route("grind")
	drip, op := route("Drip")
	powder := id(`INSERT INTO %s.materials(code,name,kind,unit,is_semi_finished)VALUES('P','粉','raw','kg',true) RETURNING id`)
	target := id(`INSERT INTO %s.products(name,sku_code,visibility,active)VALUES('工厂挂耳','PP-DRIP','public',true) RETURNING id`)
	bom := func(kind string, object, material, rt int64, unit string) (int64, int64) {
		output := "output_product_id"
		if kind == "material" {
			output = "output_material_id"
		}
		b := id("INSERT INTO %s.production_boms(code,name,output_type,"+output+",status)VALUES($1,$1,$2,$3,'active')RETURNING id", "PP-"+kind, kind, object)
		v := id(`INSERT INTO %s.production_bom_versions(bom_id,version_no,status,main_input_material_id,output_qty,output_unit,process_route_id)VALUES($1,'V001','published',$2,1,$3,$4)RETURNING id`, b, material, unit, rt)
		exec(`INSERT INTO %s.production_bom_output_bindings(output_type,output_id,bom_id,bom_version_id,is_default)VALUES($1,$2,$3,$4,true)`, kind, object, b, v)
		return b, v
	}
	_, g := bom("material", powder, 0, grind, "kg")
	exec(`INSERT INTO %s.production_bom_version_items(version_id,material_id,consume_unit,qty_per_unit)VALUES($1,$2,'kg',1)`, g, f.BeanID)
	b, v := bom("product", target, powder, drip, "袋")
	variant := func(n string, grams int64) int64 {
		s := id(`INSERT INTO %s.production_bom_specs(bom_id,code,spec_key,name,inventory_unit)VALUES($1,$2,$2,$2,'袋')RETURNING id`, b, n)
		varID := id(`INSERT INTO %s.production_bom_version_variants(version_id,bom_spec_id,spec_name_snapshot,inventory_unit,process_route_id)VALUES($1,$2,$3,'袋',$4)RETURNING id`, v, s, n, drip)
		exec(`INSERT INTO %s.production_bom_version_items(version_id,variant_id,material_id,consume_unit,qty_per_unit)VALUES($1,$2,$3,'g',$4)`, v, varID, powder, grams)
		return varID
	}
	ten := variant("PP-10", 10)
	twelve := variant("PP-12", 12)
	repo := dbsales.NewRepository(pool, schema)
	req := sales.PurchaseProcessingRequest{CustomerID: f.CustomerID, ProductID: f.ProductID, SpecID: f.BomSpecID, VariantID: f.BomVariantID, TargetVariantID: ten, Purchased: 10, Processed: 2}
	if _, e := repo.QuotePurchaseProcessing(ctx, req); e == nil {
		t.Fatal("disabled service accepted")
	}
	exec(`INSERT INTO %s.customer_fulfillment_settings(customer_id,purchase_processing)VALUES($1,'{"enabled":true,"default_grams":10,"label":"金丝虎"}')`, f.CustomerID)
	exec(`INSERT INTO %s.outsource_templates(id,name,active)VALUES(790,'测试',true)`)
	exec(`INSERT INTO %s.outsource_template_versions(id,template_id,version_no,status)VALUES(791,790,1,'published')`)
	exec(`INSERT INTO %s.outsource_template_rules(version_id,fee_type,name,basis,unit_price,pricing_json)VALUES(791,'processing','制袋','actual_units',1.2,jsonb_build_object('operation_id',$1::bigint,'billing_unit','袋'))`, op)
	exec(`UPDATE %s.customer_portal_profiles SET processing_price_template_id=790 WHERE customer_id=$1`, f.CustomerID)
	q, e := repo.QuotePurchaseProcessing(ctx, req)
	if e != nil || q.Bags != 90 || q.InputGrams != 908 || q.WholeUnits != 8 || q.Fee != 108 || q.TemplateVersionID != 791 || q.Label != "金丝虎" {
		t.Fatalf("quote=%+v err=%v", q, e)
	}
	exec(`CREATE TABLE IF NOT EXISTS %s.order_audit_logs(id bigserial,order_id bigint,actor text,field text,old_value text,new_value text,changed_at timestamptz default now())`)
	source := id(`INSERT INTO %s.sources(name)VALUES('购豆加工')RETURNING id`)
	typ := id(`INSERT INTO %s.order_types(name)VALUES('购豆销售')RETURNING id`)
	emp := id(`INSERT INTO %[1]s.company_employees(name,phone,department_id,active)VALUES('测试员工','PR790',(SELECT id FROM %[1]s.company_departments ORDER BY id LIMIT 1),true)RETURNING id`)
	exec(`UPDATE %s.customers SET responsible_employee_id=$2,default_source_id=$3,default_order_type_id=$4 WHERE id=$1`, f.CustomerID, emp, source, typ)
	price := 61.0
	cmd := sales.SaveOrderCommand{Actor: "employee:790", LegacyEmployeeFreight: true, DraftEmployeeID: emp, CustomerID: f.CustomerID, OrderDate: time.Now(), DocumentDate: time.Now(), PayStatusID: 1, ShipStatusID: 1, Items: []sales.OrderItemCommand{{ProductID: &f.ProductID, Name: "金色山脉", Units: 10, BomSpecID: f.BomSpecID, BomVariantID: f.BomVariantID, SalesUnit: "袋", ManualPrice: &price, PurchaseProcessing: &sales.PurchaseProcessingSelection{Processed: 2, TargetVariantID: ten, QuoteToken: q.Token}}}}
	var originalAddress string
	var saved sales.SaveOrderResult
	var err error
	if direct {
		saved.OrderID, originalAddress = editOriginalOrderToDrip(t, pool, schema, f, ten, twelve)
	} else {
		saved, err = repo.SaveOrder(ctx, cmd)
	}
	if err != nil {
		t.Fatal("保存购豆加工订单", err)
	}
	if check != nil {
		check(t, ctx, pool, schema, f, cmd, target, powder, emp)
		return
	}
	shipped := id(`INSERT INTO %s.ship_statuses(id,name) VALUES(790,'已发货') RETURNING id`)
	tracking := sales.FillOrderTrackingCommand{OrderID: saved.OrderID, TrackingNo: "SF790000000001", Actor: "仓库"}
	if direct {
		item := id(`SELECT source_item_id FROM %s.order_purchase_processing WHERE order_id=$1`, saved.OrderID)
		if _, e := repo.ShipProcessingParcel(ctx, sales.ProcessingParcelCommand{CustomerID: f.CustomerID, OrderID: saved.OrderID, Actor: "仓库", TrackingNo: "SF790000000002", Items: []sales.ProcessingParcelItem{{OrderItemID: item, Qty: 1}}}); e == nil || !strings.Contains(e.Error(), "一起发货") {
			t.Fatalf("禁止整豆单独出库 %v", e)
		}
		if _, e := repo.FillOrderTracking(ctx, tracking); e == nil || !strings.Contains(e.Error(), "尚未全部完工") {
			t.Fatalf("挂耳完工前发货检查 %v", e)
		}
	}
	var purchased, whole, planned, physical, grams int64
	var total float64
	var tags string
	err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT a.purchased_units,s.qty,d.processing_planned_units,d.qty,a.input_grams,s.line_total::float8,d.operation_notes_json->0->>'note' FROM %[1]s.order_purchase_processing a JOIN %[1]s.order_items s ON s.id=a.source_item_id JOIN %[1]s.order_items d ON d.id=a.delivery_item_id WHERE a.order_id=$1`, schema), saved.OrderID).Scan(&purchased, &whole, &planned, &physical, &grams, &total, &tags)
	if err != nil || purchased != 10 || whole != 8 || planned != 90 || physical != 0 || grams != 908 || total != 610 || tags != "金丝虎" {
		t.Fatalf("保存结果 purchased=%d whole=%d planned=%d physical=%d grams=%d total=%v tags=%q err=%v", purchased, whole, planned, physical, grams, total, tags, err)
	}
	batch := id(`INSERT INTO %s.material_batches(batch_code,material_id,material_name,received_g,qty_g,remaining_g,status,quality_status)VALUES('PP-BEAN',$1,'熟豆',908,908,908,'active','pass')RETURNING id`, f.BeanID)
	exec(`INSERT INTO %s.material_batch_locations(material_batch_id,batch_code,material_id,warehouse,qty_g)VALUES($1,'PP-BEAN',$2,'wip',908)`, batch, f.BeanID)
	pr := prod.NewRepository(pool, schema)
	makePlan := func(request string) pa.ProductionPlanDetail {
		t.Helper()
		summary, err := pr.PlanSummary(ctx, pa.PlanSummaryQuery{CustomerID: f.CustomerID})
		if err != nil {
			t.Fatal("排产汇总", err)
		}
		var key string
		for _, row := range summary.Rows {
			if row.ProductID == target && row.GapInventoryQty == 90 {
				key = row.SelectionID
				if key == "" {
					key = row.SelectionKey
				}
			}
		}
		if key == "" {
			t.Fatalf("没有90袋挂耳需求: %+v", summary.Rows)
		}
		plan, err := pr.CreateProductionPlan(ctx, pa.CreateProductionPlanCommand{CustomerID: f.CustomerID, Operator: "employee:790", Selected: map[string]bool{key: true}, RequestID: request})
		if err != nil {
			t.Fatal("创建加工计划", err)
		}
		return plan
	}
	if !direct {
		draftPlan := makePlan("before-edit")
		change := cmd
		change.EditID = saved.OrderID
		change.Items = append([]sales.OrderItemCommand(nil), cmd.Items...)
		change.Items[0].ItemID = id(`SELECT source_item_id FROM %s.order_purchase_processing WHERE order_id=$1`, saved.OrderID)
		change.Notes = "开工前重新确认标签与加工数量"
		if _, err := repo.SaveOrder(ctx, change); err != nil {
			t.Fatal("开工前更新有草稿计划的订单", err)
		}
		if got := id(`SELECT count(*) FROM %s.production_plans WHERE id=$1 AND status='cancelled'`, draftPlan.ID); got != 1 {
			t.Fatal("旧计划未撤销")
		}
	}
	exec(`UPDATE %s.production_bom_versions SET status='archived' WHERE id IN ($1,$2)`, g, v)
	nextVersion := id(`INSERT INTO %s.production_bom_versions(bom_id,version_no,status,main_input_material_id,output_qty,output_unit,process_route_id)VALUES($1,'V002','published',$2,1,'袋',$3)RETURNING id`, b, powder, drip)
	exec(`INSERT INTO %s.production_bom_version_variants(version_id,bom_spec_id,spec_name_snapshot,inventory_unit,process_route_id) SELECT $1,bom_spec_id,spec_name_snapshot,inventory_unit,process_route_id FROM %[1]s.production_bom_version_variants WHERE id=$2`, nextVersion, ten)
	exec(`UPDATE %s.production_bom_output_bindings SET bom_version_id=$2 WHERE bom_id=$1`, b, nextVersion)
	plan := makePlan("purchase-processing-plan")
	if len(plan.Items) != 2 {
		t.Fatalf("两道工序的加工计划 %d %+v", len(plan.Items), plan.Items)
	}
	for _, item := range plan.Items {
		if item.OutputMaterialID == powder && item.PlannedG != 908 {
			t.Errorf("研磨计划投入 %dg", item.PlannedG)
		}
		exec(`INSERT INTO %[1]s.production_plan_operation_splits(production_plan_id,production_plan_item_id,operation_seq,operation_id,operation,workstation,batch_size_qty,batch_size_unit,standard_minutes,planned_batch_count,planned_qty,planned_qty_g,planned_minutes)SELECT $1,$2,op.seq,op.operation_id,op.operation,'测试工位',$3::numeric,$4,10,1,$3,$5,10 FROM %[1]s.process_route_operations op WHERE op.route_id=$6`, plan.ID, item.ID, item.OutputQty, item.OutputUnit, item.PlannedG, item.ProcessRouteID)
	}
	released, err := pr.SubmitProductionPlan(ctx, pa.SubmitProductionPlanCommand{ID: plan.ID, Operator: "员工"})
	if err != nil {
		t.Fatalf("提交计划 %v; readiness=%+v sources=%+v", err, plan.Readiness, plan.ComponentSources)
	}
	if len(released.WorkOrders) != 2 {
		t.Fatalf("释放工单 %d", len(released.WorkOrders))
	}
	exec(`UPDATE %s.materials SET onhand_g=908 WHERE id=$1`, f.BeanID)
	var dripWork int64
	for _, kind := range []string{"material", "product"} {
		for _, w := range released.WorkOrders {
			if w.OutputType != kind {
				continue
			}
			card := id(`SELECT id FROM %s.job_cards WHERE work_order_id=$1 ORDER BY sequence_no,id LIMIT 1`, w.ID)
			preview, e := pr.PreviewOperationStart(ctx, card)
			if e != nil || preview.BlockedReason != "" {
				t.Fatalf("%s 开工预检 %s %v", kind, preview.BlockedReason, e)
			}
			_, e = pr.TransitionJobCard(ctx, pa.JobCardActionCommand{ID: card, Action: "start", EmployeeID: emp, Operator: "员工", ActualInputQty: preview.InputQty, InputUnit: preview.InputUnit, Materials: preview.Materials, ExpectedVersion: preview.Version, RequestID: "start-" + kind})
			if e != nil {
				t.Fatalf("%s 开工失败 %v", kind, e)
			}
			lock, e := repo.OrderEditability(ctx, saved.OrderID)
			if e != nil || lock.CanEdit {
				t.Fatalf("已开工订单仍可编辑 %+v %v", lock, e)
			}
			preview, e = pr.PreviewOperationCompletion(ctx, card)
			if e != nil || preview.BlockedReason != "" {
				t.Fatalf("%s 完工预检 %s %v", kind, preview.BlockedReason, e)
			}
			output := preview.PlannedQty
			if kind == "product" {
				output = 88
				dripWork = w.ID
			}
			_, e = pr.TransitionJobCard(ctx, pa.JobCardActionCommand{ID: card, Action: "complete", ExecutionBatchID: id(`SELECT COALESCE(max(id),0) FROM %s.production_execution_batches WHERE job_card_id=$1`, card), EmployeeID: emp, Operator: "员工", ActualInputQty: preview.InputQty, InputUnit: preview.InputUnit, OutputUnit: preview.OutputUnit, ActualOutputPresent: true, ActualOutputQty: output, ExpectedVersion: preview.Version, DifferenceReason: "试产损耗", RequestID: "complete-" + kind})
			if e != nil {
				t.Fatalf("%s 完工失败 %v (%v %s → %v %s)", kind, e, preview.InputQty, preview.InputUnit, output, preview.OutputUnit)
			}
		}
	}
	if got := id(`SELECT d.qty FROM %[1]s.order_items d JOIN %[1]s.order_purchase_processing a ON a.delivery_item_id=d.id WHERE a.order_id=$1`, saved.OrderID); got != 88 {
		t.Fatalf("挂耳交付 %d", got)
	}
	historyRepo := fulfillment.NewRepository(pool, schema)
	exec(`INSERT INTO %s.customer_service_capabilities(customer_id,capability_code,enabled)VALUES($1,'settlement',true)ON CONFLICT(customer_id,capability_code) DO UPDATE SET enabled=true`, f.CustomerID)
	feeQuery := cf.BillingQuery{CustomerID: f.CustomerID, FeeType: "purchase_processing", IncludePurchaseProcessing: true}
	// Read the first posted batch while this work order is still open.
	exec(`UPDATE %s.order_purchase_processing_jobs SET qualified_units=40,completed=false WHERE work_order_id=$1`, dripWork)
	part, e := repo.CustomerPurchaseProcessing(ctx, f.CustomerID, 0, 20, true)
	if e != nil || len(part) != 1 || part[0].Qualified != 40 || part[0].UnbilledActual != nil || part[0].Billed != 0 {
		t.Fatalf("分批报工时只确认已入库袋数 %+v %v", part, e)
	}
	pendingPage, err := historyRepo.ListUnbilledCharges(ctx, feeQuery)
	if err != nil || len(pendingPage.Rows) != 1 || pendingPage.Rows[0].ConfirmationStatus != "awaiting_completion" || pendingPage.Rows[0].DisplayAmountCents != 10800 || pendingPage.Rows[0].OrderID != saved.OrderID || pendingPage.Rows[0].SourceNo == "" || pendingPage.Rows[0].DueCents != 0 || pendingPage.SelectableTotal != 0 {
		t.Fatalf("未完工加工费 %+v %v", pendingPage, err)
	}
	for _, q := range []cf.BillingQuery{
		{CustomerID: f.CustomerID + 1000, IncludePurchaseProcessing: true, FeeType: "purchase_processing"},
		{CustomerID: f.CustomerID, FeeType: "purchase_processing"},
		{CustomerID: f.CustomerID, IncludePurchaseProcessing: true, DateTo: "2000-01-01", FeeType: "purchase_processing"},
	} {
		got, e := historyRepo.ListUnbilledCharges(ctx, q)
		if e != nil || got.Total != 0 {
			t.Fatalf("查询范围 %+v %+v %v", q, got, e)
		}
	}
	exec(`UPDATE %s.order_purchase_processing_jobs SET qualified_units=88,completed=true WHERE work_order_id=$1`, dripWork)
	ready, e := repo.CustomerPurchaseProcessing(ctx, f.CustomerID, 0, 20, true)
	if e != nil || len(ready) != 1 || ready[0].UnbilledActual == nil || *ready[0].UnbilledActual != 105.6 || ready[0].Billed != 0 {
		t.Fatalf("完工待出账 %+v %v", ready, e)
	}
	if _, e := historyRepo.CustomerPurchaseProcessing(ctx, f.CustomerID, 0, 30, true); e != nil {
		t.Fatal("购豆客户按费用能力查看", e)
	}
	exec(`UPDATE %s.customer_service_capabilities SET enabled=false WHERE customer_id=$1 AND capability_code='settlement'`, f.CustomerID)
	if _, e := historyRepo.CustomerPurchaseProcessing(ctx, f.CustomerID, 0, 30, true); e == nil {
		t.Fatal("停用费用权限仍可读取金额")
	}
	exec(`UPDATE %s.customer_service_capabilities SET enabled=true WHERE customer_id=$1 AND capability_code='settlement'`, f.CustomerID)
	page, e := historyRepo.ListUnbilledCharges(ctx, feeQuery)
	if e != nil || len(page.Rows) != 1 || page.Rows[0].DisplayAmountCents != 10560 || page.Rows[0].DueCents != 0 || page.SelectableTotal != 0 {
		t.Fatalf("实际加工费 %+v %v", page, e)
	}
	groupQuery := feeQuery
	groupQuery.GroupProcessing = true
	grouped, groupErr := historyRepo.ListUnbilledCharges(ctx, groupQuery)
	if groupErr != nil || len(grouped.Rows) != 1 || len(grouped.Rows[0].ProcessingItems) == 0 || grouped.Rows[0].ProcessingItems[0].SourceID != dripWork || grouped.Rows[0].ProcessingTotalCents != 10560 || grouped.ProcessingCents != 10560 {
		t.Fatalf("购豆加工需显示已完工计费明细 %+v %v", grouped, groupErr)
	}
	billCmd := sales.ConfirmProcessingBillingCommand{CustomerID: f.CustomerID, TemplateVersionID: 791, WorkOrderIDs: []int64{dripWork}, Actor: "财务"}
	bill, err := repo.ConfirmProcessingBilling(ctx, billCmd)
	if err != nil || bill.TotalAmount != 105.6 {
		t.Fatalf("加工出账 %+v err=%v", bill, err)
	}
	page, e = historyRepo.ListUnbilledCharges(ctx, feeQuery)
	if e != nil || page.Total != 0 {
		t.Fatalf("已出账行仍未移除 %+v %v", page, e)
	}
	// One billed production batch may cover only part of the original plan.
	exec(`UPDATE %s.order_purchase_processing_jobs SET planned_units=45 WHERE work_order_id=$1`, dripWork)
	partialPage, e := historyRepo.ListUnbilledCharges(ctx, feeQuery)
	if e != nil || len(partialPage.Rows) != 1 || partialPage.Rows[0].ConfirmationStatus != "partially_billed" || partialPage.Rows[0].DueCents != 0 {
		t.Fatalf("分批出账后保留尚待加工的原单行 %+v %v", partialPage, e)
	}
	exec(`UPDATE %s.order_purchase_processing_jobs SET planned_units=90 WHERE work_order_id=$1`, dripWork)
	replay, err := repo.ConfirmProcessingBilling(ctx, billCmd)
	if err != nil || replay.BillingRunID != bill.BillingRunID || !replay.Reused {
		t.Fatalf("重复出账 %+v %v", replay, err)
	}
	sourceItem := id(`SELECT source_item_id FROM %s.order_purchase_processing WHERE order_id=$1`, saved.OrderID)
	statuses, err := repo.PurchaseProcessingStatuses(ctx, []int64{sourceItem})
	if err != nil || statuses[sourceItem] == nil || statuses[sourceItem].Billed != 105.6 || statuses[sourceItem].Qualified != 88 || statuses[sourceItem].Paid != 0 {
		t.Fatalf("订单加工费用状态 %v %v", statuses, err)
	}
	history, err := repo.CustomerPurchaseProcessing(ctx, f.CustomerID, 0, 20, true)
	if err != nil || len(history) != 1 || history[0].SourceItemID != sourceItem || len(history[0].Jobs) != 2 || len(history[0].Bills) != 1 || history[0].Bills[0].Number == "" || history[0].UnbilledActual != nil || history[0].Purchased != 10 || history[0].Processed != 2 || history[0].Grams != 10 {
		t.Fatalf("购豆加工追溯 %+v %v", history, err)
	}
	foreignHistory, err := repo.CustomerPurchaseProcessing(ctx, f.CustomerID+1000, 0, 20, true)
	if err != nil || len(foreignHistory) != 0 {
		t.Fatalf("客户隔离 %+v %v", foreignHistory, err)
	}
	_, err = repo.PayProcessingBilling(ctx, sales.PayProcessingBillingCommand{BillingRunID: bill.BillingRunID, Actor: "财务"})
	if err != nil {
		t.Fatal(err)
	}
	detail, err := NewRepository(pool, schema).GetCustomerProcessingBill(ctx, f.CustomerID, bill.SettlementBatchID)
	if err != nil || len(detail.WorkOrders) != 1 || detail.WorkOrders[0].SourceOrderID != saved.OrderID || detail.WorkOrders[0].SourceItemName == "" || detail.WorkOrders[0].ReceivedCents != 10560 || detail.WorkOrders[0].DueCents != 0 {
		t.Fatalf("加工账单原单收款明细 %+v %v", detail, err)
	}
	statuses, err = repo.PurchaseProcessingStatuses(ctx, []int64{sourceItem})
	if err != nil || statuses[sourceItem].Paid != 105.6 {
		t.Fatalf("付款后订单状态 %v %v", statuses, err)
	}
	exec(`INSERT INTO %s.finished_inventory(product_id,bom_spec_id,bom_variant_id,spec_g,warehouse,onhand_units,onhand_loose_g)VALUES($1,$2,$3,0,'finished_goods',8,0)`, f.ProductID, f.BomSpecID, f.BomVariantID)
	exec(`INSERT INTO %s.stock_batches(batch_code,item_type,item_id,item_name,bom_spec_id,bom_variant_id,spec_g,qty_units,remaining_units,quality_status) VALUES('PP-WHOLE','finished_product',$1,'金色山脉',$2,$3,0,8,8,'pass')`, f.ProductID, f.BomSpecID, f.BomVariantID)
	if direct {
		result, e := repo.FillOrderTracking(ctx, tracking)
		if e != nil || result.Updated != 1 {
			t.Fatalf("原单回填运单 %+v %v", result, e)
		}
	} else {
		exec(`UPDATE %s.orders SET ship_method='pickup' WHERE id=$1`, saved.OrderID)

		edit, err := repo.OrderStatusEditData(ctx, saved.OrderID)
		if err != nil {
			t.Fatal("订单详情", err)
		}
		err = repo.UpdateOrderStatus(ctx, sales.UpdateOrderStatusCommand{OrderID: saved.OrderID, ExpectedEditRevision: edit.EditRevision, PaymentUnchanged: true, ShipStatusID: shipped, Actor: "仓库"})
		if err != nil {
			t.Fatal("实际发货", err)
		}
	}
	if got := id(`SELECT sum(deducted_units)::bigint FROM %s.order_stock_deductions WHERE order_id=$1 AND product_id=$2`, saved.OrderID, target); got != 88 {
		t.Fatalf("挂耳扣库 %d", got)
	}
	if got := id(`SELECT sum(deducted_units)::bigint FROM %s.order_stock_deductions WHERE order_id=$1 AND product_id=$2`, saved.OrderID, f.ProductID); got != 8 {
		t.Fatalf("整豆扣库 %d", got)
	}
	if direct {
		if id(`SELECT count(*) FROM %s.orders WHERE id=$1 AND receiver_name='原收件人' AND receiver_address=$2 AND ship_tracking_no=$3 AND portal_service_code='direct_ship'`, saved.OrderID, originalAddress, tracking.TrackingNo) != 1 {
			t.Fatal("混合发货未关联原收件人")
		}
		return
	}

	rr := resolution.NewRepository(pool, schema)
	rc, err := rr.Context(ctx, saved.OrderID)
	if err != nil {
		t.Fatal("退货来源", err)
	}
	var dripSource rd.ReturnSource
	if len(rc.ReturnSources) != 2 {
		t.Fatalf("退货来源须包含整豆与挂耳原批次 %+v", rc.ReturnSources)
	}
	for _, src := range rc.ReturnSources {
		if src.AvailableQuantity == 88 {
			dripSource = src
		}
	}
	returnDate := time.Now().Format("2006-01-02")
	var dispositions []rd.Disposition
	for _, d := range rc.Dependencies {
		if d.Status != "released" && d.Status != "cancelled" {
			dispositions = append(dispositions, rd.Disposition{Kind: d.Kind, ID: d.ID, Choice: "defer"})
		}
	}
	returned, err := rr.Submit(ctx, saved.OrderID, rd.Command{Action: "return", Reason: "customer_cancel", Scope: "selected", Timing: "stop_first", ExternalStatus: "none", PostingMode: "open_period", PostingDate: returnDate, Dispositions: dispositions, ReturnSettlement: "keep_receivable", Lines: []rd.Selection{{ItemID: dripSource.ItemID, Quantity: 1}}, ReturnSelections: []rd.ReturnSelection{{SourceKind: "shipment", SourceID: dripSource.ID, BatchID: dripSource.BatchID, Quantity: 1, Ownership: "company", Warehouse: "finished_goods", Quality: "quarantine"}}, Version: rc.Version, IdempotencyKey: "PP-RETURN"}, "销售")
	if err != nil {
		t.Fatal("申请按原批次退一袋挂耳", err)
	}
	var posted bool
	for _, s := range returned.Steps {
		if s.Kind == "return_stock" {
			_, err = rr.CompleteStep(ctx, saved.OrderID, returned.ID, s.ID, resolution.StepCommand{Choice: "receive", Note: "挂耳原批次核对", Reference: "PP-RETURN-1", PostingDate: returnDate, IdempotencyKey: "PP-RETURN-RECEIVE"}, "仓库")
			if err != nil {
				t.Fatal("退货入库", err)
			}
			posted = true
		}
	}
	if !posted || id(`SELECT coalesce(sum(remaining_units),0)::bigint FROM %s.stock_batches WHERE source_doc_type='order_resolution_return' AND item_id=$1`, target) != 1 {
		t.Fatal("退回的挂耳没有形成可追溯批次")
	}
	exec(`UPDATE %s.production_bom_versions SET status='archived' WHERE id=$1`, nextVersion)
	exec(`UPDATE %s.production_bom_versions SET status='published' WHERE id IN ($1,$2)`, g, v)
	exec(`UPDATE %s.production_bom_output_bindings SET bom_version_id=$2 WHERE bom_id=$1`, b, v)
	svc := cf.NewService(fulfillment.NewRepository(pool, schema))
	svc.UseSalesOrderService(sales.NewService(repo))
	exec(`UPDATE %s.production_bom_version_variants SET logistics_weight_g=CASE id WHEN $1::bigint THEN 465 ELSE 12 END WHERE id IN($1,$2,$3)`, f.BomVariantID, ten, twelve)
	content := fmt.Sprintf(`{"price_rows":[{"product_id":%[1]d,"parent_product_id":%[1]d,"bom_spec_id":%[2]d,"bom_variant_id":%[3]d,"source_price_record_id":1,"min_qty":1,"final_unit_price":61,"price_unit":"袋","inventory_unit":"袋","quantity_basis":"sales_spec_count","effective_sales_spec":{"product_id":%[1]d,"parent_product_id":%[1]d,"bom_spec_id":%[2]d,"bom_variant_id":%[3]d,"net_content_qty":454,"net_content_unit":"g","sales_unit":"袋","inventory_unit":"袋"}}]}`, f.ProductID, f.BomSpecID, f.BomVariantID)
	pub := id(`INSERT INTO %s.bean_list_publications(list_type,version_no,status,owner_type,owner_key,publication_purpose,content_json)VALUES('commercial','PP-790','published','official','','factory_supply',$1::jsonb) RETURNING id`, content)
	exec(`INSERT INTO %s.customer_order_price_table_bindings(customer_id,usage_code,product_type_key,publication_id)VALUES($1,'product_order','commercial',$2)`, f.CustomerID, pub)
	exec(`INSERT INTO %s.customer_service_capabilities(customer_id,capability_code,enabled)VALUES($1,'product_order',true) ON CONFLICT(customer_id,capability_code) DO UPDATE SET enabled=true`, f.CustomerID)
	exec(`INSERT INTO %s.customer_shipping_policies(customer_id,scene,revision,free_shipping,updated_by)VALUES($1,'sale',1,true,'test') ON CONFLICT(customer_id,scene) DO UPDATE SET free_shipping=true`, f.CustomerID)
	mini := cf.MiniDirectShipCommand{UsageCode: "product_order", DeliveryMode: "ship", CustomerID: f.CustomerID, RecipientName: "测试收货人", RecipientPhone: "13800000000", DetailAddress: "测试路1号", Province: "天津市", City: "天津市", District: "和平区", IdempotencyKey: "PP-MINI-ORDER", Actor: "测试客户", FreightProtocol: "deferred_freight_v1", Items: []cf.MiniDirectShipItemCommand{{ProductID: f.ProductID, BomSpecID: f.BomSpecID, BomVariantID: f.BomVariantID, Qty: 10, SalesUnit: "袋", PurchaseProcessing: &sales.PurchaseProcessingSelection{Processed: 2, TargetVariantID: ten}}}}
	miniPreview, err := svc.PreviewMiniDirectShip(ctx, mini)
	if err != nil || len(miniPreview.Items) != 1 || miniPreview.Items[0].ProcessingQuote == nil || miniPreview.Fees == nil || miniPreview.TotalAmount != 610 {
		t.Fatalf("客户商品下单预览 error=%v preview=%+v", err, miniPreview)
	}
	mini.PriceQuoteToken = miniPreview.PriceQuoteToken
	mini.FeeQuoteToken = miniPreview.Fees.FeeQuoteToken
	purchase, err := svc.SubmitMiniDirectShip(ctx, mini)
	if err != nil {
		t.Fatal("客户商品下单", err)
	}
	if got := id(`SELECT qty FROM %s.customer_direct_ship_request_items WHERE request_id=$1`, purchase.ID); got != 10 {
		t.Fatalf("客户购买数量 %d", got)
	}
	if _, err := svc.SubmitMiniDirectShip(ctx, mini); err != nil {
		t.Fatal("客户重试", err)
	}
	other := id(`INSERT INTO %s.customers(name,responsible_employee_id,default_source_id,default_order_type_id)VALUES('第二个隔离客户',$1,$2,$3) RETURNING id`, emp, source, typ)
	second := req
	second.CustomerID = other
	if _, err := repo.QuotePurchaseProcessing(ctx, second); err == nil {
		t.Fatal("其他客户继承了购豆加工权限")
	}
	exec(`INSERT INTO %s.customer_portal_profiles(customer_id,display_name,processing_price_template_id)VALUES($1,'第二个隔离客户',790)`, other)
	exec(`INSERT INTO %s.customer_fulfillment_settings(customer_id,purchase_processing)VALUES($1,'{"enabled":true,"default_grams":12,"label":"第二标签"}')`, other)
	own, err := repo.QuotePurchaseProcessing(ctx, second)
	if err != nil || own.Label != "第二标签" || own.Token == q.Token {
		t.Fatalf("第二客户试算 %+v %v", own, err)
	}
	otherOrder := cmd
	otherOrder.CustomerID = other
	otherOrder.Items = append([]sales.OrderItemCommand(nil), cmd.Items...)
	if _, err := repo.SaveOrder(ctx, otherOrder); err == nil {
		t.Fatal("接受了其他客户的试算凭据")
	}
	otherOrder.Items[0].PurchaseProcessing = &sales.PurchaseProcessingSelection{Processed: 2, TargetVariantID: ten, QuoteToken: own.Token}
	otherSaved, err := repo.SaveOrder(ctx, otherOrder)
	if err != nil {
		t.Fatal("第二客户下单", err)
	}
	if n := id(`SELECT count(*) FROM %s.order_purchase_processing WHERE order_id=$1 AND customer_id=$2 AND quote->>'label'='第二标签'`, otherSaved.OrderID, other); n != 1 {
		t.Fatal("第二客户的标签或订单身份不正确")
	}
	if err := rr.CancelEmployeeOrder(ctx, otherSaved.OrderID, emp, true, "customer_cancel", "测试员工"); err != nil {
		t.Fatal("取消整笔未开工订单", err)
	}
	if err := rr.CancelEmployeeOrder(ctx, otherSaved.OrderID, emp, true, "customer_cancel", "测试员工"); err != nil {
		t.Fatal("重复取消", err)
	}
	if got := id(`SELECT resolution_credit_cents FROM %s.orders WHERE id=$1 AND is_void`, otherSaved.OrderID); got != 61000 {
		t.Fatal("取消订单货款冲销", got)
	}
	pending, err := pr.PlanSummary(ctx, pa.PlanSummaryQuery{CustomerID: other})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range pending.Rows {
		if row.GapInventoryQty > 0 {
			t.Fatal("取消后仍有待产需求", row.ProductID)
		}
	}
	// Use the real order editor to retract an unstarted processing allocation.
	cancelledOrder, err := repo.SaveOrder(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	editCmd := cmd
	editCmd.EditID = cancelledOrder.OrderID
	editCmd.Items = append([]sales.OrderItemCommand(nil), cmd.Items...)
	editCmd.Items[0].ItemID = id(`SELECT source_item_id FROM %s.order_purchase_processing WHERE order_id=$1`, cancelledOrder.OrderID)
	editCmd.Items[0].PurchaseProcessing = &sales.PurchaseProcessingSelection{Cancel: true}
	if _, err := repo.SaveOrder(ctx, editCmd); err != nil {
		t.Fatal("取消未开工的加工", err)
	}
	remaining, e := historyRepo.ListUnbilledCharges(ctx, feeQuery)
	if e != nil {
		t.Fatal(e)
	}
	for _, row := range remaining.Rows {
		if row.OrderID == cancelledOrder.OrderID {
			t.Fatal("取消加工后预估仍在未出账列表")
		}
	}
	if got := id(`SELECT count(*) FROM %s.order_purchase_processing WHERE order_id=$1`, cancelledOrder.OrderID); got != 0 {
		t.Fatal("取消后仍有加工需求", got)
	}
	if got := id(`SELECT sum(qty)::bigint FROM %s.order_items WHERE order_id=$1`, cancelledOrder.OrderID); got != 10 {
		t.Fatal("取消后整豆交付数量", got)
	}
	fully := req
	fully.Processed = 10
	all, err := repo.QuotePurchaseProcessing(ctx, fully)
	if err != nil || all.WholeUnits != 0 || all.InputGrams != 4540 || all.Bags != 454 {
		t.Fatalf("全部加工 %+v %v", all, err)
	}
	over := req
	over.Processed = 11
	if _, err := repo.QuotePurchaseProcessing(ctx, over); err == nil {
		t.Fatal("超出购买数量仍允许加工")
	}
	objectCount := func() int64 {
		return id(`SELECT (SELECT count(*) FROM %[1]s.products)+(SELECT count(*) FROM %[1]s.materials)+(SELECT count(*) FROM %[1]s.production_boms)+(SELECT count(*) FROM %[1]s.production_bom_versions)`)
	}
	before := objectCount()
	for i := 0; i < 100; i++ {
		cmd.CustomerRequestID = fmt.Sprintf("repeat-%d", i)
		cmd.CustomerRequestHash = fmt.Sprintf("payload-%d", i)
		result, err := repo.SaveOrder(ctx, cmd)
		if err != nil {
			t.Fatalf("第%d次下单 %v", i+1, err)
		}
		if i == 99 {
			retry, e := repo.SaveOrder(ctx, cmd)
			if e != nil || retry.OrderID != result.OrderID {
				t.Fatalf("重复提交 %v %v", retry, e)
			}
		}
	}
	if after := objectCount(); after != before {
		t.Fatalf("100次购豆加工产生了%d条档案", after-before)
	}
	req.TargetVariantID = twelve
	q, e = repo.QuotePurchaseProcessing(ctx, req)
	if e != nil || q.Bags != 75 {
		t.Fatalf("12g quote=%+v err=%v", q, e)
	}
	// Check component loss and agreed packaging separately from the already purchased coffee.
	exec(`UPDATE %s.production_bom_version_items SET material_loss_rate=0.02 WHERE version_id=$1 AND material_id=$2`, g, f.BeanID)
	req.TargetVariantID = ten
	loss, e := repo.QuotePurchaseProcessing(ctx, req)
	if e != nil || loss.Bags != 88 {
		t.Fatalf("研磨行损耗 %+v %v", loss, e)
	}
	exec(`UPDATE %s.production_bom_version_items SET material_loss_rate=0 WHERE version_id=$1 AND material_id=$2`, g, f.BeanID)
	exec(`INSERT INTO %s.production_bom_version_items(version_id,variant_id,material_id,consume_unit,qty_per_unit,material_loss_rate)VALUES($1,$2,$3,'pic',1,0.10)`, v, ten, f.BagID)
	exec(`INSERT INTO %s.outsource_template_rules(version_id,fee_type,name,basis,unit_price,pricing_json)VALUES(791,'material','约定滤袋','factory_material_consumed',0.10,jsonb_build_object('material_id',$1::bigint,'billing_unit','件'))`, f.BagID)
	packaged, e := repo.QuotePurchaseProcessing(ctx, req)
	if e != nil || packaged.Fee != 118 {
		t.Fatalf("包装材料报价 %+v %v", packaged, e)
	}
	variant("PP-10-ALT", 10)
	req.TargetVariantID = ten
	if _, e = repo.QuotePurchaseProcessing(ctx, req); e == nil {
		t.Fatal("ambiguous route accepted")
	}
	exec(`UPDATE %s.materials SET owner_customer_id=$2 WHERE id=$1`, powder, f.CustomerID)
	if routes, e := repo.FactoryProcessingRoutes(ctx, f.ProductID, 0, 0); e != nil || len(routes) != 0 {
		t.Fatalf("private material exposed: %+v err=%v", routes, e)
	}
}

func editOriginalOrderToDrip(t *testing.T, pool *pgxpool.Pool, schema string, f portalProcessingBOMSpecFixture, ten, twelve int64) (int64, string) {
	t.Helper()
	ctx := context.Background()
	id := func(query string, args ...any) int64 {
		t.Helper()
		var n int64
		if e := pool.QueryRow(ctx, fmt.Sprintf(query, schema), args...).Scan(&n); e != nil {
			t.Fatal(e)
		}
		return n
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, e := pool.Exec(ctx, fmt.Sprintf(query, schema), args...); e != nil {
			t.Fatal(e)
		}
	}
	repo := fulfillment.NewRepository(pool, schema)
	svc := cf.NewService(repo)
	svc.UseSalesOrderService(sales.NewService(dbsales.NewRepository(pool, schema)))
	content := fmt.Sprintf(`{"price_rows":[{"product_id":%[1]d,"parent_product_id":%[1]d,"bom_spec_id":%[2]d,"bom_variant_id":%[3]d,"source_price_record_id":1,"min_qty":1,"final_unit_price":61,"price_unit":"袋","inventory_unit":"袋","quantity_basis":"sales_spec_count","effective_sales_spec":{"product_id":%[1]d,"parent_product_id":%[1]d,"bom_spec_id":%[2]d,"bom_variant_id":%[3]d,"net_content_qty":454,"net_content_unit":"g","sales_unit":"袋","inventory_unit":"袋"}}]}`, f.ProductID, f.BomSpecID, f.BomVariantID)
	pub := id(`INSERT INTO %s.bean_list_publications(list_type,version_no,status,owner_type,owner_key,publication_purpose,content_json)VALUES('commercial','PP-790','published','official','','factory_supply',$1::jsonb) RETURNING id`, content)
	exec(`INSERT INTO %s.customer_order_price_table_bindings(customer_id,usage_code,product_type_key,publication_id)VALUES($1,'direct_ship','commercial',$2)`, f.CustomerID, pub)
	exec(`INSERT INTO %s.customer_service_capabilities(customer_id,capability_code,enabled)VALUES($1,'direct_ship',true) ON CONFLICT(customer_id,capability_code) DO UPDATE SET enabled=true`, f.CustomerID)
	exec(`UPDATE %s.production_bom_version_variants SET logistics_weight_g=CASE id WHEN $1::bigint THEN 465 ELSE 12 END WHERE id IN ($1,$2,$3)`, f.BomVariantID, ten, twelve)
	settings, err := repo.LoadFulfillmentSettings(ctx, f.CustomerID)
	if err != nil {
		t.Fatal(err)
	}
	settings.Modes = []cf.FulfillmentModeSettings{{Mode: "on_demand", Enabled: true, FeeConfigured: true, ShippingFree: true, FixedFeeCents: 100}}
	_, err = repo.SaveFulfillmentSettings(ctx, cf.SaveFulfillmentSettingsCommand{Settings: settings, ExpectedRevision: settings.Revision, Actor: "员工"})
	if err != nil {
		t.Fatal(err)
	}
	c := cf.MiniDirectShipCommand{UsageCode: "direct_ship", FulfillmentMode: "on_demand", CustomerID: f.CustomerID, Actor: "员工", RecipientName: "原收件人", RecipientPhone: "13800000000", DetailAddress: "天津市和平区原地址", Province: "天津市", City: "天津市", District: "和平区", IdempotencyKey: "DIRECT-ORIGINAL", FreightProtocol: "deferred_freight_v1", Items: []cf.MiniDirectShipItemCommand{{ProductID: f.ProductID, BomSpecID: f.BomSpecID, BomVariantID: f.BomVariantID, Qty: 10}}}
	prev, err := svc.PreviewMiniDirectShip(ctx, c)
	if err != nil {
		t.Fatal("原单试算", err)
	}
	c.PriceQuoteToken, c.FeeQuoteToken = prev.PriceQuoteToken, prev.FeeQuoteToken
	orig, err := svc.SubmitMiniDirectShip(ctx, c)
	if err != nil {
		t.Fatal("原单提交", err)
	}
	read := func() cf.FulfillmentOrderEditContext {
		t.Helper()
		v, e := svc.FulfillmentOrderEdit(ctx, orig.OrderID)
		if e != nil || !v.CanEdit || len(v.Items) != 1 || v.Items[0].Qty != 10 || v.Items[0].ProcessingOptions == nil {
			t.Fatalf("读取原单 %v %+v", e, v)
		}
		return v
	}
	edit := func(sel *sales.PurchaseProcessingSelection) cf.FulfillmentOrderEditResult {
		t.Helper()
		v := read()
		i := v.Items[0]
		cmd := cf.FulfillmentOrderEditCommand{OrderID: v.OrderID, Actor: "员工", ExpectedEditRevision: v.EditRevision, OrderDate: v.OrderDate, ReceiverName: v.ReceiverName, ReceiverPhone: v.ReceiverPhone, ReceiverAddress: v.ReceiverAddress, Province: v.Province, City: v.City, District: v.District, Items: []cf.FulfillmentOrderEditItemCommand{{ItemID: i.ItemID, ProductID: i.ProductID, BomSpecID: i.BomSpecID, BomVariantID: i.BomVariantID, Qty: i.Qty, PurchaseProcessing: sel}}}
		p, e := svc.PreviewFulfillmentOrderEdit(ctx, cmd)
		if e != nil {
			t.Fatal("预览", e)
		}
		cmd.PreviewToken = p.PreviewToken
		result, e := svc.UpdateFulfillmentOrder(ctx, cmd)
		if e != nil || result.OrderID != orig.OrderID || result.RequestID != orig.ID || result.GoodsTotalCents != 61000 {
			t.Fatalf("保存原单 %v %+v", e, result)
		}
		if _, e = svc.UpdateFulfillmentOrder(ctx, cmd); e == nil && sel != nil {
			t.Fatal("重复请求不应再次修改")
		}
		return result
	}
	originalAddress := read().ReceiverAddress
	edit(&sales.PurchaseProcessingSelection{Processed: 10, TargetVariantID: twelve})
	if q := read().Items[0].ProcessingQuote; q == nil || q.WholeUnits != 0 || q.Bags != 378 {
		t.Fatalf("全部加工 %+v", q)
	}
	edit(&sales.PurchaseProcessingSelection{Cancel: true})
	if read().Items[0].ProcessingQuote != nil {
		t.Fatal("取消加工失败")
	}
	result := edit(&sales.PurchaseProcessingSelection{Processed: 2, TargetVariantID: ten})
	if q := result.Items[0].ProcessingQuote; q == nil || q.Bags != 90 || q.WholeUnits != 8 || q.Fee != 108 {
		t.Fatalf("部分加工 %+v", q)
	}
	before := id(`SELECT delivery_item_id FROM %s.order_purchase_processing WHERE order_id=$1`, orig.OrderID)
	edit(nil)
	if id(`SELECT delivery_item_id FROM %s.order_purchase_processing WHERE order_id=$1`, orig.OrderID) != before {
		t.Fatal("其他编辑重复创建挂耳行")
	}
	return orig.OrderID, originalAddress
}
