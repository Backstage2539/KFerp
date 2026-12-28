package customerportal

import (
	"context"
	"encoding/json"
	"fmt"
	"orderapp/internal/infrastructure/postgres/company"
	"orderapp/internal/infrastructure/postgres/orderresolution"
	"sort"
	"strings"
	"testing"

	app "orderapp/internal/application/production"
	salesapp "orderapp/internal/application/sales"
	dbprod "orderapp/internal/infrastructure/postgres/production"
	dbsales "orderapp/internal/infrastructure/postgres/sales"
)

func TestRoastProductionGraph(t *testing.T) {
	for _, actual := range []int{3200, 2434, 3154} {
		t.Run(fmt.Sprint(actual), func(t *testing.T) { testRoastProductionGraph(t, actual, false, false) })
	}
	t.Run("actual_98", func(t *testing.T) { testRoastProductionGraph(t, 3200, true, false) })
	t.Run("custom", func(t *testing.T) { testRoastProductionGraph(t, 3200, false, true) })
}

func testRoastProductionGraph(t *testing.T, roasted int, fewerSingles, custom bool) {
	pool, schema, cmd := seedRoastExample(t)
	expectedGrind, expectedBoxes := int64(1730), int64(170)
	if fewerSingles {
		cmd.RoastBatch.Lines[2].Qty = 100
		expectedGrind, expectedBoxes = 1000, 100
	}
	ctx := context.Background()
	if custom {
		// Keep the same 4 kg order and yield, but make 3 kg the only enabled preset.
		if _, err := pool.Exec(ctx, fmt.Sprintf(`UPDATE %s.manufacturing_workstation_capacities SET batch_size_qty=3 WHERE code='咖啡烘焙'`, schema)); err != nil {
			t.Fatal(err)
		}
		cmd.RoastBatch.Custom = true
	}
	portal := NewRepository(pool, schema)
	b, err := portal.PreviewProcessingRequest(ctx, cmd)
	if err != nil || b.RoastBatch == nil || !b.CanSubmit {
		t.Fatalf("preview %v %v", b.RoastBatch, err)
	}
	cmd.RoastBatch.Revision = b.RoastBatch.Revision
	j, err := portal.CreateProcessingRequest(ctx, cmd)
	if err != nil || len(j.Items) != 4 {
		t.Fatalf("request %d %v", len(j.Items), err)
	}
	if roasted == 2434 {
		// An old confirmed order can carry obsolete rules in both snapshots.
		// Its valid quantity and recipe still drive scheduling and billing.
		_, err = pool.Exec(ctx, fmt.Sprintf(`UPDATE %s.processing_job_requests
 SET roast_batch=jsonb_set(roast_batch,'{options,2,minimum_qty}','100'),
 roast_plan=jsonb_set(roast_plan,'{nodes,4,minimums}','[{"workstation_id":9999,"operation_id":9999,"minimum_qty":100,"unit":"袋"}]')
 WHERE id=$1`, schema), j.ID)
		if err != nil {
			t.Fatal(err)
		}
		old, err := portal.GetProcessingRequest(ctx, cmd.CustomerID, j.ID)
		if err != nil || old.RoastBatch == nil || len(old.RoastBatch.Lines) != 3 || old.RoastBatch.Lines[2].Qty != 173 {
			t.Fatalf("historical request: %+v %v", old.RoastBatch, err)
		}
		raw, err := json.Marshal(old.RoastBatch)
		if err != nil || strings.Contains(string(raw), `"minimum_qty"`) {
			t.Fatalf("obsolete rule returned: %s %v", raw, err)
		}
	}
	prod := dbprod.NewRepository(pool, schema)
	c := app.CreateProductionPlanCommand{SourceType: "customer_processing", CustomerID: cmd.CustomerID, From: "2020-01-01", To: "2099-01-01", Selected: map[string]bool{}, Operator: "测试", RequestID: "plan-roast-batch"}
	for i, line := range j.Items {
		key := fmt.Sprintf("product:%d:bom_spec:%d::customer:%d::target:%s", line.ProductID, line.BomSpecID, cmd.CustomerID, line.TargetWarehouse)
		c.Selected[key] = true
		if i == 0 {
			if _, err = prod.PreviewProductionPlan(ctx, c); err == nil {
				t.Fatal("partial request was planned")
			}
		}
	}
	p, err := prod.PreviewProductionPlan(ctx, c)
	if err != nil || len(p.Items) != 6 || len(p.ManufacturingPlan.Edges) != 5 {
		t.Fatalf("preview items=%d, graph=%+v, err=%v", len(p.Items), p.ManufacturingPlan, err)
	}
	detail, err := prod.CreateProductionPlan(ctx, c)
	if err != nil || len(detail.Items) != 6 {
		t.Fatalf("plan=%d err=%v", len(detail.Items), err)
	}
	var roast, grind, piece, green, beans, boxes int64
	err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT
 count(*) FILTER(WHERE sales_spec_snapshot_json?'roast_input_g' AND planned_g=4000 AND planned_output_g=3200),
 count(*) FILTER(WHERE output_type='material' AND planned_output_g=$1),
 count(*) FILTER(WHERE output_type='product'),
 (SELECT sum(r.reserved_g) FROM %[1]s.customer_processing_material_reservations r JOIN %[1]s.production_plan_items i ON i.id=r.production_plan_item_id WHERE i.sales_spec_snapshot_json?'roast_input_g'),
 (SELECT sum(d.required_g) FROM %[1]s.production_plan_item_dependencies d JOIN %[1]s.production_plan_items i ON i.id=d.depends_on_plan_item_id WHERE i.sales_spec_snapshot_json?'roast_input_g'),
 (SELECT sum(d.required_units) FROM %[1]s.production_plan_item_dependencies d WHERE d.component_type='product')
 FROM %[1]s.production_plan_items`, schema), expectedGrind).Scan(&roast, &grind, &piece, &green, &beans, &boxes)
	if err != nil || roast != 1 || grind != 1 || piece != 4 || green != 4000 || beans != 1454+expectedGrind || boxes != expectedBoxes {
		t.Fatalf("roast %d grind %d piece %d green %d beans %d boxed %d err=%v", roast, grind, piece, green, beans, boxes, err)
	}

	var splits []app.ProductionPlanOperationSplit
	for _, it := range detail.Items {
		row := app.ProductionPlanOperationSplit{ProductionPlanItemID: it.ID, OperationSeq: 1, PlannedQty: it.PlannedInventoryQty}
		err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT op.operation_id,w.workstation_id,c.id FROM %[1]s.process_route_operations op JOIN %[1]s.manufacturing_workstation_operations w USING(operation_id)
  JOIN %[1]s.manufacturing_workstation_capacities c ON c.workstation_id=w.workstation_id WHERE op.route_id=$1`, schema), it.ProcessRouteID).Scan(&row.OperationID, &row.WorkstationID, &row.WorkstationCapacityID)
		if err != nil {
			t.Fatal(err)
		}
		if it.OutputType == "material" {
			row.PlannedQty = 4
			row.PlannedBatchCount = 1
			if custom || it.PlannedG != 4000 {
				qty := float64(it.PlannedG) / 1000
				row.CustomBatchSizeQty = &qty
				row.PlannedQty = qty
			}
		}
		splits = append(splits, row)
	}
	if _, err = prod.SaveProductionPlanOperationSplits(ctx, app.SaveProductionPlanOperationSplitsCommand{ID: detail.ID, Items: splits, Operator: "计划员"}); err != nil {
		t.Fatal("排产", err)
	}
	// Simulate warehouse confirmation in the isolated test fixture.
	_, err = pool.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.material_batch_locations SET warehouse='wip' WHERE warehouse='PR819-RAW';
 UPDATE %[1]s.customer_processing_material_reservations SET source_warehouse_code='wip' WHERE source_warehouse_code='PR819-RAW'`, schema))
	if err != nil {
		t.Fatal(err)
	}
	released, err := prod.SubmitProductionPlan(ctx, app.SubmitProductionPlanCommand{ID: detail.ID, Operator: "计划员"})
	if err != nil || len(released.WorkOrders) != 6 {
		t.Fatal("下达", len(released.WorkOrders), err)
	}

	id := func(query string, args ...any) int64 {
		t.Helper()
		var n int64
		if err := pool.QueryRow(ctx, fmt.Sprintf(query, schema), args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if err = company.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	if err = orderresolution.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	employee := id(`INSERT INTO %[1]s.company_employees(name,phone,department_id,active)VALUES('测试员工','PR819',(SELECT id FROM %[1]s.company_departments ORDER BY id LIMIT 1),true)RETURNING id`)
	priority := func(w app.WorkOrderRow) float64 {
		var snap map[string]any
		if e := json.Unmarshal([]byte(w.SalesSpecSnapshotJSON), &snap); e != nil {
			t.Fatal(e)
		}
		return snap["roast_priority"].(float64)
	}
	sort.Slice(released.WorkOrders, func(i, j int) bool { return priority(released.WorkOrders[i]) < priority(released.WorkOrders[j]) })
	for _, w := range released.WorkOrders {
		if (roasted != 3200 || fewerSingles) && priority(w) > 3 {
			var suggested *float64
			if err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT (sales_spec_snapshot_json->'roast_shortfall'->>'suggested')::float8 FROM %s.work_orders WHERE id=$1`, schema), w.ID).Scan(&suggested); err != nil {
				t.Fatal(err)
			}
			if suggested != nil {
				if _, err = prod.StartWorkOrder(ctx, app.WorkOrderStartCommand{ID: w.ID, Operator: "员工"}); err == nil {
					t.Fatal("未确认少产直接开工")
				}
				err = prod.ConfirmRoastShortfall(ctx, app.ConfirmRoastShortfallCommand{ID: w.ID, Suggested: *suggested, Note: "实际烘焙损耗", Operator: "员工"})
				if err != nil {
					t.Fatal("调整生产量", *suggested, err)
				}
			}
		}
		card := id(`SELECT id FROM %s.job_cards WHERE work_order_id=$1 ORDER BY sequence_no,id LIMIT 1`, w.ID)
		preview, e := prod.PreviewOperationStart(ctx, card)
		if e != nil || preview.BlockedReason != "" {
			t.Fatalf("%s 开工预检 %s %v", w.OutputName, preview.BlockedReason, e)
		}
		_, e = prod.TransitionJobCard(ctx, app.JobCardActionCommand{ID: card, Action: "start", EmployeeID: employee, Operator: "员工", ActualInputQty: preview.InputQty, InputUnit: preview.InputUnit, Materials: preview.Materials, ExpectedVersion: preview.Version, RequestID: fmt.Sprint("start-", card)})
		if e != nil {
			t.Fatalf("%s 开工失败 %v (%v %s 材料 %+v)", w.OutputName, e, preview.InputQty, preview.InputUnit, preview.Materials)
		}
		preview, e = prod.PreviewOperationCompletion(ctx, card)
		if e != nil || preview.BlockedReason != "" {
			t.Fatalf("%s 完工预检 %s %v", w.OutputName, preview.BlockedReason, e)
		}
		var actual []app.ComponentActual
		if preview.ReportByMaterial {
			preview.InputUnit = "kg"
			for _, in := range preview.StartedInputs {
				for _, m := range in.Components {
					actual = append(actual, app.ComponentActual{ID: m.ID, Qty: m.RemainingQty})
				}
			}
		}
		if fewerSingles && priority(w) == 5 {
			if preview.PlannedQty != 100 {
				t.Fatal("应当计划100袋", preview.PlannedQty)
			}
			preview.PlannedQty = 98
		}
		if priority(w) == 1 {
			preview.PlannedQty = float64(roasted) / 1000
		}
		_, e = prod.TransitionJobCard(ctx, app.JobCardActionCommand{ID: card, Action: "complete", ComponentActuals: actual, ExecutionBatchID: id(`SELECT COALESCE(max(id),0) FROM %s.production_execution_batches WHERE job_card_id=$1`, card), EmployeeID: employee, Operator: "员工", ActualInputQty: preview.InputQty, InputUnit: preview.InputUnit, OutputUnit: preview.OutputUnit, ActualOutputPresent: true, ActualOutputQty: preview.PlannedQty, ExpectedVersion: preview.Version, DifferenceReason: "试产损耗", RequestID: fmt.Sprint("complete-", card)})
		if e != nil {
			t.Fatalf("%s 完工失败 %v (%v %s → %v %s)", w.OutputName, e, preview.InputQty, preview.InputUnit, preview.PlannedQty, preview.OutputUnit)
		}
		if custom && priority(w) == 1 {
			if n := id(`SELECT count(*) FROM %s.job_cards WHERE work_order_id=$1 HAVING bool_and(planned_input_qty=4000 AND custom_batch_size_qty=4 AND planned_batch_count=1)`, w.ID); n != 1 {
				t.Fatal("自定义 4 kg 应整批下达一张烘焙任务卡")
			}
			if g := id(`SELECT sum(consumed_g) FROM %s.work_order_material_reservations WHERE work_order_id=$1`, w.ID); g != 4000 {
				t.Fatalf("自定义 4 kg 实耗 %d g", g)
			}
		}
	}

	var workIDs []int64
	for _, w := range released.WorkOrders {
		workIDs = append(workIDs, w.ID)
	}
	fee, err := dbsales.NewRepository(pool, schema).PreviewProcessingBilling(ctx, salesapp.PreviewProcessingBillingCommand{CustomerID: cmd.CustomerID, TemplateID: 819, TemplateVersionID: 819, WorkOrderIDs: workIDs})
	if err != nil {
		t.Fatal("结算预览", err)
	}
	if fewerSingles || roasted == 2434 {
		if fee.TotalAmount != 61 {
			t.Fatalf("实际98袋账单 %+v", fee.Lines)
		}
		if q := id(`SELECT sum(remaining_units) FROM %s.stock_batches WHERE item_type='finished_product' AND item_id=$1 AND owner_customer_id=$2`, j.Items[2].ProductID, cmd.CustomerID); q != 8 {
			t.Fatalf("98袋装9盒后应余8袋，实余%d袋", q)
		}
		if q := id(`SELECT sum(remaining_units) FROM %s.stock_batches WHERE item_type='finished_product' AND item_id=$1 AND owner_customer_id=$2`, j.Items[3].ProductID, cmd.CustomerID); q != 9 {
			t.Fatalf("98袋应装9盒，实际%d盒", q)
		}
		return
	}
	if roasted == 3154 {
		if fee.TotalAmount != 61 {
			t.Fatalf("少产账单 %+v", fee.Lines)
		}
		return
	}
	if fee.TotalAmount != 64 {
		t.Fatalf("实产账单 %+v", fee.Lines)
	}
	if q := id(`SELECT (roast_batch->>'actual_remaining_g')::bigint FROM %s.processing_job_requests WHERE id=$1`, j.ID); q != 16 {
		t.Fatalf("实际余料 %d", q)
	}
	if q := id(`SELECT sum(remaining_units) FROM %s.stock_batches WHERE item_type='finished_product' AND item_id=$1 AND owner_customer_id=$2`, j.Items[2].ProductID, cmd.CustomerID); q != 3 {
		t.Fatalf("实际散袋 %d", q)
	}
	if q := id(`SELECT sum(remaining_units) FROM %s.stock_batches WHERE item_type='finished_product' AND item_id=$1 AND owner_customer_id=$2`, j.Items[3].ProductID, cmd.CustomerID); q != 17 {
		t.Fatalf("实际装盒 %d", q)
	}
}
