package production

import (
	"context"
	"encoding/json"
	"fmt"
	app "orderapp/internal/application/production"
	"testing"
)

// Drive the same start / report endpoints as the operator. The second report
// must roll back on an unconfirmed return, and replay without another receipt.
func TestDripBagActualMaterialsPartialAndFinalAPI(t *testing.T) {
	pool, schema := newProductionFlowTestDB(t)
	ctx := context.Background()
	e, wo, _ := startProductCompletionAtomicityFixture(t, ctx, pool, schema, 88951)
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf(`UPDATE %[1]s.work_orders SET material_consumption_policy='bom_start_v1',operation_material_bindings='{}',output_qty=190,output_unit='袋',inventory_unit='袋',planned_inventory_qty=190,process_snapshot_json='{"operations":[{"seq":1,"operation":"挂耳生产","execution_json":"{\"version\":1,\"node_key\":\"first\",\"receipt_enabled\":true,\"output_unit\":\"袋\"}"}]}' WHERE id=%[2]d;
    UPDATE %[1]s.job_cards SET status='pending',operation='挂耳生产',actual_input_qty=0,actual_output_qty=0 WHERE work_order_id=%[2]d;
    UPDATE %[1]s.material_batches SET unit_cost=10 WHERE material_id IN(10,20);
    UPDATE %[1]s.work_order_material_reservations SET required_g=1900 WHERE work_order_id=%[2]d AND required_g>0;`, schema, wo))
	var card int64
	if err := pool.QueryRow(ctx, fmt.Sprintf("select min(id) from %s.job_cards where work_order_id=$1", schema), wo).Scan(&card); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/job-cards/%d/", card)
	preview := func(route string) app.OperationCompletionPreview {
		t.Helper()
		res := serveMultilevelProductionJSON(t, e, "GET", path+route, nil)
		var p app.OperationCompletionPreview
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &p) != nil {
			t.Fatalf("%s: %d %s", route, res.Code, res.Body)
		}
		return p
	}
	p := preview("start-preview")
	for i := range p.Materials {
		if f := app.OperationUnitFactor(p.Materials[i].Unit); f > 0 {
			p.Materials[i].Qty = 2000 / f
		}
	}
	res := serveMultilevelProductionJSON(t, e, "POST", path+"start", map[string]any{"actual_input_qty": p.InputQty, "input_unit": p.InputUnit, "expected_version": p.Version, "request_id": "start-801", "difference_reason": "预留余粉", "materials": p.Materials})
	if res.Code != 200 {
		t.Fatal(res.Body)
	}
	for n := 1; n <= 2; n++ {
		p = preview("completion-preview")
		if !p.ReportByMaterial {
			t.Fatal("missing component preview", p.OperationName)
		}
		var actuals []app.ComponentActual
		for _, in := range p.StartedInputs {
			for _, c := range in.Components {
				used := c.RemainingQty
				if c.Unit == "g" {
					used = 960
				} else if n == 1 {
					used /= 2
				}
				actuals = append(actuals, app.ComponentActual{ID: c.ID, Qty: used})
			}
		}
		cmd := map[string]any{"component_actuals": actuals, "actual_input_qty": 0.96, "actual_output_qty": 95, "input_unit": "kg", "output_unit": "袋", "expected_version": p.Version, "request_id": fmt.Sprintf("finish-801-%d", n), "finish_operation": n == 2, "actual_minutes": 5}
		if n == 2 {
			res = serveMultilevelProductionJSON(t, e, "POST", path+"complete", cmd)
			if res.Code == 200 {
				t.Fatal("unconfirmed return was posted")
			}
			assertProductionFlowCount(t, pool, schema, "production_operation_events", "kind='complete' AND status='posted'", 1)
			cmd["return_unused"] = true
		}
		for replay := 0; replay < 2; replay++ {
			res = serveMultilevelProductionJSON(t, e, "POST", path+"complete", cmd)
			if res.Code != 200 {
				t.Fatalf("batch %d replay %d: %d %s", n, replay, res.Code, res.Body)
			}
		}
	}
	assertProductionFlowCount(t, pool, schema, "job_cards", fmt.Sprintf("id=%d AND actual_input_qty=1.92 AND actual_output_qty=190 AND status='completed'", card), 1)
	assertProductionFlowCount(t, pool, schema, "production_started_input_returns", "qty=80", 1)
	assertProductionFlowCount(t, pool, schema, "production_started_inputs", "remaining_qty=0 AND remaining_cost=0", 1)
	assertProductionFlowCount(t, pool, schema, "production_operation_events", "kind='material_return' AND status='posted'", 1)
	assertProductionFlowCount(t, pool, schema, "stock_entries", fmt.Sprintf("job_card_id=%d AND entry_type='finished_receipt'", card), 2)
	var balancesMatch bool
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT bool_and(c.remaining_cost=0 AND c.remaining_qty=0 AND
        c.cost=(SELECT COALESCE(sum(a.cost),0) FROM %[1]s.production_started_input_component_allocations a WHERE a.component_id=c.id)
              +(SELECT COALESCE(sum(r.cost),0) FROM %[1]s.production_started_input_returns r WHERE r.component_id=c.id))
        FROM %[1]s.production_started_input_components c JOIN %[1]s.production_started_inputs b ON b.id=c.input_id WHERE b.job_card_id=$1`, schema), card).Scan(&balancesMatch); err != nil || !balancesMatch {
		t.Fatalf("lot cost conservation: %v %v", balancesMatch, err)
	}
	assertProductionFlowCount(t, pool, schema, "stock_ledger_entries", "source_doc_type='production_input_return' AND warehouse='wip' AND qty_change_g=80", 1)

}

func TestWeightPackagingUsesIssuedGramsInsteadOfScheduledPieces(t *testing.T) {
	pool, schema := newProductionFlowTestDB(t)
	ctx := context.Background()
	e, wo, _ := startProductCompletionAtomicityFixture(t, ctx, pool, schema, 88952)
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf(`UPDATE %[1]s.work_orders SET material_consumption_policy='bom_start_v1',operation_material_bindings='{}',output_qty=180,output_unit='kg',inventory_unit='kg',planned_inventory_qty=180,planned_output_g=180000,process_snapshot_json='{"operations":[{"seq":1,"operation":"包装","execution_json":"{\"version\":1,\"node_key\":\"first\",\"receipt_enabled\":true,\"output_unit\":\"kg\"}"}]}' WHERE id=%[2]d;
    DELETE FROM %[1]s.production_execution_batches WHERE job_card_id IN (SELECT id FROM %[1]s.job_cards WHERE work_order_id=%[2]d);
    UPDATE %[1]s.job_cards SET status='pending',operation='包装',planned_input_qty=100,scheduling_mode='quantity',actual_input_qty=0,actual_output_qty=0 WHERE work_order_id=%[2]d;
    UPDATE %[1]s.work_order_material_reservations SET required_g=180000 WHERE work_order_id=%[2]d AND required_g>0;
    UPDATE %[1]s.materials SET onhand_g=180000 WHERE id=10;
    UPDATE %[1]s.material_batches SET qty_g=180000,remaining_g=180000 WHERE material_id=10;
    UPDATE %[1]s.material_batch_locations SET qty_g=180000 WHERE material_id=10;
    UPDATE %[1]s.stock_batches SET qty_g=180000,remaining_g=180000 WHERE item_type='material' AND item_id=10;`, schema, wo))
	var card int64
	if err := pool.QueryRow(ctx, fmt.Sprintf("select min(id) from %s.job_cards where work_order_id=$1", schema), wo).Scan(&card); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/job-cards/%d/", card)
	get := func(s string) app.OperationCompletionPreview {
		t.Helper()
		res := serveMultilevelProductionJSON(t, e, "GET", path+s, nil)
		var p app.OperationCompletionPreview
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &p) != nil {
			t.Fatalf("preview: %s", res.Body)
		}
		return p
	}
	p := get("start-preview")
	if p.InputQty != 180 {
		t.Fatalf("expected weight of BOM, got %v, %s", p.InputQty, p.BlockedReason)
	}
	res := serveMultilevelProductionJSON(t, e, "POST", path+"start", map[string]any{"actual_input_qty": 180, "input_unit": "kg", "request_id": "kg-start", "expected_version": p.Version, "materials": p.Materials})
	if res.Code != 200 {
		t.Fatal(res.Body)
	}
	// Reproduce the legacy scalar on an already-open card without changing its issued lots.
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf("UPDATE %s.production_started_inputs SET input_qty=0.1,remaining_qty=0.1 WHERE job_card_id=%d", schema, card))
	p = get("completion-preview")
	if !p.ReportByMaterial || p.InputQty != 180 {
		t.Fatalf("expected 180 kg, got %v, %s", p.InputQty, p.BlockedReason)
	}
	res = serveMultilevelProductionJSON(t, e, "POST", path+"complete", map[string]any{"actual_input_qty": 180, "actual_output_qty": 180, "input_unit": "kg", "output_unit": "kg", "request_id": "kg-finish", "expected_version": p.Version, "finish_operation": true})
	if res.Code != 200 {
		t.Fatal(res.Body)
	}
	assertProductionFlowCount(t, pool, schema, "job_cards", fmt.Sprintf("id=%d AND actual_input_qty=180 AND status='completed'", card), 1)
}
