package customerportal

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	pa "orderapp/internal/application/production"
	sa "orderapp/internal/application/sales"
	prod "orderapp/internal/infrastructure/postgres/production"
	dbsales "orderapp/internal/infrastructure/postgres/sales"
)

func verifyPurchaseRoastDraft(t *testing.T, ctx context.Context, pool *pgxpool.Pool, schema string, f portalProcessingBOMSpecFixture, cmd sa.SaveOrderCommand, target, powder, employee int64) {
	t.Helper()
	id := func(query string, args ...any) int64 {
		t.Helper()
		var n int64
		if err := pool.QueryRow(ctx, fmt.Sprintf(query, schema), args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(query, schema), args...); err != nil {
			t.Fatal(err)
		}
	}
	// The purchase also delivers eight whole bags. A separate 70-bag sale makes
	// the ordinary roast target (8 + 70) x .454 = 35.412 kg.
	regular := cmd
	regular.Items = append([]sa.OrderItemCommand(nil), cmd.Items...)
	regular.Items[0].PurchaseProcessing = nil
	regular.Items[0].Units = 70
	salesRepo := dbsales.NewRepository(pool, schema)
	if _, err := salesRepo.SaveOrder(ctx, regular); err != nil {
		t.Fatal(err)
	}
	green := id(`INSERT INTO %s.materials(code,name,kind,unit,onhand_g) VALUES('ROAST-GREEN','生豆验收','raw','kg',50000) RETURNING id`)
	op := id(`INSERT INTO %s.manufacturing_operations(code,name,status) VALUES('ROAST','烘焙','active') RETURNING id`)
	route := id(`INSERT INTO %s.process_routes(name,status) VALUES('烘焙','active') RETURNING id`)
	exec(`INSERT INTO %s.process_route_operations(route_id,operation,operation_id,seq) VALUES($1,'烘焙',$2,1)`, route, op)
	exec(`UPDATE %s.production_bom_versions SET process_route_id=$2 WHERE id=$1`, f.VersionID, route)
	exec(`UPDATE %s.production_bom_version_variants SET process_route_id=$2 WHERE id=$1`, f.BomVariantID, route)
	bom := id(`INSERT INTO %s.production_boms(code,name,output_type,output_material_id,status) VALUES('ROAST','松饼熟豆','material',$1,'active') RETURNING id`, f.BeanID)
	version := id(`INSERT INTO %s.production_bom_versions(bom_id,version_no,status,output_qty,output_unit,process_route_id) VALUES($1,'V1','published',1,'kg',$2) RETURNING id`, bom, route)
	exec(`INSERT INTO %s.production_bom_output_bindings(output_type,output_id,bom_id,bom_version_id,is_default) VALUES('material',$1,$2,$3,true)`, f.BeanID, bom, version)
	exec(`INSERT INTO %s.production_bom_version_items(version_id,material_id,consume_unit,qty_per_unit) VALUES($1,$2,'kg',1)`, version, green)
	exec(`UPDATE %s.material_batch_locations SET qty_g=0 WHERE material_id=$1`, f.BeanID)
	seedPortalProcessingMaterialStock(t, ctx, pool, schema, green, "ROAST-GREEN-A", 50000, 0)
	seedPortalProcessingMaterialStock(t, ctx, pool, schema, f.BeanID, "ROAST-SAMPLE", 908, 0)
	exec(`UPDATE %s.material_batch_locations SET warehouse='wip' WHERE batch_code IN ('ROAST-SAMPLE','ROAST-GREEN-A')`)
	seedPortalProcessingMaterialStock(t, ctx, pool, schema, f.BagID, "ROAST-PACK", 0, 78)
	exec(`UPDATE %s.material_batch_locations SET warehouse='wip' WHERE batch_code='ROAST-PACK'`)
	repo := prod.NewRepository(pool, schema)
	summary, err := repo.PlanSummary(ctx, pa.PlanSummaryQuery{CustomerID: f.CustomerID})
	if err != nil {
		t.Fatal(err)
	}
	selected := map[string]bool{}
	for _, row := range summary.Rows {
		if row.ProductID == target || row.ProductID == f.ProductID {
			key := row.SelectionID
			if key == "" {
				key = row.SelectionKey
			}
			selected[key] = true
		}
	}
	exec(`UPDATE %s.production_bom_output_bindings SET is_default=false WHERE bom_id=$1`, bom)
	exec(`UPDATE %s.material_batch_locations SET qty_g=0 WHERE batch_code='ROAST-SAMPLE'`)
	_, missing := repo.CreateProductionPlan(ctx, pa.CreateProductionPlanCommand{CustomerID: f.CustomerID, Operator: "验收", Selected: selected, RequestID: "missing-roast-recipe"})
	if missing == nil || !strings.Contains(missing.Error(), "熟豆缺少已发布的烘焙配方") {
		t.Fatalf("缺配方提示 %v", missing)
	}
	exec(`UPDATE %s.production_bom_output_bindings SET is_default=true WHERE bom_id=$1`, bom)
	exec(`UPDATE %s.material_batch_locations SET qty_g=908 WHERE batch_code='ROAST-SAMPLE'`)
	creationPreview, err := repo.PreviewProductionPlan(ctx, pa.CreateProductionPlanCommand{CustomerID: f.CustomerID, Selected: selected})
	if err != nil {
		t.Fatal(err)
	}
	var grindingSale int64
	for _, item := range creationPreview.Items {
		if item.OutputMaterialID == powder {
			var identity struct {
				Source int64 `json:"purchase_source_item_id"`
			}
			if err := json.Unmarshal([]byte(item.SalesSpecSnapshotJSON), &identity); err != nil {
				t.Fatal("预览的研磨产出缺少订单行", err)
			}
			grindingSale = identity.Source
		}
	}
	if grindingSale == 0 {
		t.Fatal("预览的研磨产出缺少订单行")
	}
	plan, err := repo.CreateProductionPlan(ctx, pa.CreateProductionPlanCommand{CustomerID: f.CustomerID, Operator: "验收", Selected: selected, RequestID: "roast-draft-review"})
	if err != nil {
		t.Fatal(err)
	}
	roastQty := func(detail pa.ProductionPlanDetail) float64 {
		for _, item := range detail.Items {
			if item.OutputMaterialID == f.BeanID {
				return item.OutputQty
			}
		}
		return 0
	}
	if math.Abs(roastQty(plan)-35.412) > 1e-6 {
		t.Fatalf("initial roast=%v", roastQty(plan))
	}
	source := id(`SELECT id FROM %s.production_plan_component_sources WHERE production_plan_id=$1 AND component_id=$2`, plan.ID, green)
	for _, number := range []string{"SE-TEST-310", "SE-TEST-311"} {
		stock := id(`INSERT INTO %s.stock_entries(entry_no,entry_type,status) VALUES($1,'material_transfer','submitted') RETURNING id`, number)
		line := id(`INSERT INTO %s.stock_entry_items(stock_entry_id,item_type,material_id,item_name,from_warehouse,to_warehouse,qty_g) VALUES($1,'material',$2,'生豆验收','material','wip',25000) RETURNING id`, stock, green)
		exec(`INSERT INTO %[1]s.production_plan_material_transfer_links(production_plan_id,production_plan_item_id,component_source_id,stock_entry_id,stock_entry_item_id,plan_revision,qty_g) SELECT production_plan_id,production_plan_item_id,id,$2,$3,1,25000 FROM %[1]s.production_plan_component_sources WHERE id=$1`, source, stock, line)
	}
	for _, test := range []struct {
		stock  int
		target float64
	}{{300, 36.020}, {0, 36.320}} {
		exec(`UPDATE %s.material_batch_locations SET qty_g=$1 WHERE batch_code='ROAST-SAMPLE'`, test.stock)
		plan, err = repo.GetProductionPlan(ctx, plan.ID)
		if err != nil {
			t.Fatal(err)
		}
		pending, err := repo.SyncProductionPlanSupply(ctx, plan.ID, "自动刷新", plan.DraftToken, false)
		if err != nil || !pending.ReviewRequired {
			t.Fatalf("旧草稿须先确认 %+v %v", pending.Summary, err)
		}
		preview, err := repo.ReviewProductionPlanSupply(ctx, plan.ID, "计划员", plan.DraftToken, "", true)
		if err != nil {
			t.Fatal(err)
		}
		found := map[string]bool{}
		for _, row := range preview.Changes {
			found[row.Kind] = true
		}
		if preview.PreviewToken == "" || !found["烘焙投料"] || !found["分给磨粉"] || !found["烘焙产出"] {
			t.Fatalf("预览缺少数量变化 %+v", preview.Changes)
		}
		old := plan.DraftToken
		if _, err = repo.ReviewProductionPlanSupply(ctx, plan.ID, "计划员", old, "stale", false); err == nil {
			t.Fatal("接受了过期预览")
		}
		saved, err := repo.ReviewProductionPlanSupply(ctx, plan.ID, "计划员", old, preview.PreviewToken, false)
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(roastQty(saved.Plan)-test.target) > 1e-6 {
			t.Fatalf("烘焙产量 %f want %f", roastQty(saved.Plan), test.target)
		}
		replay, err := repo.ReviewProductionPlanSupply(ctx, plan.ID, "计划员", old, preview.PreviewToken, false)
		if err != nil || replay.Plan.Revision != saved.Plan.Revision {
			t.Fatalf("重试有副作用 %v", err)
		}
		if got := id(`SELECT count(*) FROM %[1]s.production_plan_material_transfer_links l JOIN %[1]s.production_plan_component_sources s ON s.id=l.component_source_id JOIN %[1]s.stock_entries e ON e.id=l.stock_entry_id WHERE l.production_plan_id=$1 AND s.id=$2 AND e.status='submitted'`, plan.ID, source); got != 2 {
			t.Fatalf("确认调拨关联数量 %d", got)
		}
		if got := id(`SELECT count(*) FROM %s.audit_logs WHERE entity_type='production_plan' AND entity_id=$1 AND action='recalculate_material_supply' AND meta->>'preview_token'=$2`, plan.ID, preview.PreviewToken); got != 1 {
			t.Fatal("重试重复审计")
		}
		plan = saved.Plan
	}
	if qty := id(`SELECT d.required_g FROM %[1]s.production_plan_item_dependencies d JOIN %[1]s.production_plan_items i ON i.id=d.production_plan_item_id WHERE d.production_plan_id=$1 AND i.output_material_id=$2 AND d.component_id=$3`, plan.ID, powder, f.BeanID); qty != 908 {
		t.Fatalf("供给研磨 %dg", qty)
	}
	for _, src := range plan.ComponentSources {
		if src.ComponentID == f.BeanID && src.UpstreamG == 908 && (src.TransferG != 0 || src.ShortageG != 0) {
			t.Fatal("前道生产错误计入缺料调拨")
		}
	}
	previewTransfers, err := repo.PreviewPlanMaterialTransfers(ctx, pa.PlanMaterialTransferCommand{ProductionPlanID: plan.ID, DraftToken: plan.DraftToken, Operator: "仓库"})
	if err != nil {
		t.Fatal(err)
	}
	for _, group := range previewTransfers.Groups {
		for _, entry := range group.Items {
			for _, src := range plan.ComponentSources {
				if src.ID == entry.SourceID && src.ComponentID == f.BeanID {
					t.Fatal("烘焙供应被列入批量调拨")
				}
			}
		}
	}
	// Submit and receive the roast batch, then start grinding using that receipt.
	for _, item := range plan.Items {
		exec(`INSERT INTO %[1]s.production_plan_operation_splits(production_plan_id,production_plan_item_id,operation_seq,operation_id,operation,workstation,batch_size_qty,batch_size_unit,standard_minutes,planned_batch_count,planned_qty,planned_qty_g,planned_minutes) SELECT $1,$2,op.seq,op.operation_id,op.operation,'验收工位',$3,$4,10,1,$3,$5,10 FROM %[1]s.process_route_operations op WHERE op.route_id=$6`, plan.ID, item.ID, item.OutputQty, item.OutputUnit, item.PlannedG, item.ProcessRouteID)
	}
	released, err := repo.SubmitProductionPlan(ctx, pa.SubmitProductionPlanCommand{ID: plan.ID, Operator: "计划员"})
	if err != nil {
		t.Fatal("提交", err)
	}
	for _, material := range []int64{f.BeanID, powder} {
		var work int64
		for _, job := range released.WorkOrders {
			if job.OutputMaterialID == material {
				work = job.ID
			}
		}
		card := id(`SELECT id FROM %s.job_cards WHERE work_order_id=$1 ORDER BY sequence_no,id LIMIT 1`, work)
		pre, e := repo.PreviewOperationStart(ctx, card)
		if e != nil || pre.BlockedReason != "" {
			t.Fatalf("开工 %d %s %v", material, pre.BlockedReason, e)
		}
		if _, e = repo.TransitionJobCard(ctx, pa.JobCardActionCommand{ID: card, Action: "start", EmployeeID: employee, Operator: "员工", ActualInputQty: pre.InputQty, InputUnit: pre.InputUnit, Materials: pre.Materials, ExpectedVersion: pre.Version, RequestID: fmt.Sprint("start-", card)}); e != nil {
			t.Fatal(e)
		}
		if material == powder {
			if len(pre.Materials) == 0 {
				t.Fatal("磨粉未领料")
			}
			break
		}
		pre, e = repo.PreviewOperationCompletion(ctx, card)
		if e != nil || pre.BlockedReason != "" {
			t.Fatal(pre.BlockedReason, e)
		}
		batch := id(`SELECT id FROM %s.production_execution_batches WHERE job_card_id=$1 ORDER BY id DESC LIMIT 1`, card)
		if _, e = repo.TransitionJobCard(ctx, pa.JobCardActionCommand{ID: card, Action: "complete", EmployeeID: employee, Operator: "员工", ExecutionBatchID: batch, ActualOutputQty: pre.PlannedQty, ActualInputQty: pre.InputQty, InputUnit: pre.InputUnit, ActualOutputPresent: true, OutputUnit: pre.OutputUnit, ExpectedVersion: pre.Version, RequestID: fmt.Sprint("finish-", card)}); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := repo.ReviewProductionPlanSupply(ctx, plan.ID, "计划员", plan.DraftToken, "", true); e == nil || !strings.Contains(e.Error(), "草稿") {
		t.Fatalf("已下达应被冻结 %v", e)
	}
}
