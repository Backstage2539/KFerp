package production

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	app "orderapp/internal/application/production"
)

func TestPiecePackagingKilogramOutput(t *testing.T) {
	pool, schema := newProductionFlowTestDB(t)
	ctx := context.Background()
	e, wo, _ := startProductCompletionAtomicityFixture(t, ctx, pool, schema, 88953)
	// Quantity capacity schedules three units. This operation reports in kg
	// and carries the cost of the 3000 g issued at start.
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf(`UPDATE %[1]s.work_orders SET material_consumption_policy='bom_start_v1',operation_material_bindings='{}',
		output_qty=3,output_unit='kg',inventory_unit='kg',planned_inventory_qty=3,planned_output_g=3000,planned_g=3000,
		process_snapshot_json='{"operations":[{"seq":1,"operation":"包装","execution_json":"{\"version\":1,\"node_key\":\"first\",\"receipt_enabled\":true,\"output_unit\":\"kg\",\"reporting_type\":\"piece\"}"}]}' WHERE id=%[2]d;
		DELETE FROM %[1]s.production_execution_batches WHERE job_card_id IN (SELECT id FROM %[1]s.job_cards WHERE work_order_id=%[2]d);
		UPDATE %[1]s.job_cards SET status='pending',operation='包装',sequence_no=1,planned_input_qty=3,scheduling_mode='quantity',batch_size_unit='件',actual_input_qty=0,actual_output_qty=0 WHERE work_order_id=%[2]d;
		UPDATE %[1]s.work_order_material_reservations SET required_g=3000 WHERE work_order_id=%[2]d AND required_g>0;
		UPDATE %[1]s.material_batches SET unit_cost=10 WHERE material_id=10;
		UPDATE %[1]s.stock_batches SET unit_cost=10 WHERE item_type='material' AND item_id=10;`, schema, wo))
	var card int64
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT min(id) FROM %s.job_cards WHERE work_order_id=$1", schema), wo).Scan(&card); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/job-cards/%d/", card)
	get := func(endpoint string) app.OperationCompletionPreview {
		t.Helper()
		res := serveMultilevelProductionJSON(t, e, "GET", path+endpoint, nil)
		var p app.OperationCompletionPreview
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &p) != nil || p.BlockedReason != "" {
			t.Fatalf("preview %d: %s", res.Code, res.Body)
		}
		return p
	}
	p := get("start-preview")
	if p.InputUnit != "kg" || p.InputQty != 3 || p.PlannedQty != 3 {
		t.Errorf("expected 3 kg input for 3 kg output, got %v %s for %v %s", p.InputQty, p.InputUnit, p.PlannedQty, p.OutputUnit)
	}
	start := serveMultilevelProductionJSON(t, e, "POST", path+"start", map[string]any{"actual_input_qty": p.InputQty, "input_unit": p.InputUnit, "request_id": "piece-kg-start", "expected_version": p.Version, "materials": p.Materials})
	if start.Code != 200 {
		t.Fatal(start.Body)
	}
	p = get("completion-preview")
	if p.PackagingAvailableG != 3000 || p.StartedInputQty != 3 {
		t.Errorf("issued %v g, start balance %v kg", p.PackagingAvailableG, p.StartedInputQty)
	}
	excess := serveMultilevelProductionJSON(t, e, "POST", path+"complete", map[string]any{
		"actual_input_qty": 4, "actual_output_qty": 3, "input_unit": "kg", "output_unit": "kg",
		"expected_version": p.Version, "request_id": "piece-kg-excess", "finish_operation": true, "remainder_mode": "plan_transfer",
	})
	if excess.Code != 400 || !strings.Contains(excess.Body.String(), "实际处理投入超过已确认投入余额") {
		t.Fatalf("unexpected excess input response %d: %s", excess.Code, excess.Body)
	}
	command := map[string]any{"actual_input_qty": 3, "actual_output_qty": 3, "input_unit": "kg", "output_unit": "kg", "request_id": "piece-kg-finish", "expected_version": p.Version, "finish_operation": true, "actual_minutes": 1, "remainder_mode": "plan_transfer"}
	for i := 0; i < 2; i++ {
		res := serveMultilevelProductionJSON(t, e, "POST", path+"complete", command)
		if res.Code != 200 {
			t.Fatalf("completion %d: %s", res.Code, res.Body)
		}
	}
	assertProductionFlowCount(t, pool, schema, "production_started_inputs", fmt.Sprintf("job_card_id=%d AND input_qty=3 AND remaining_qty=0 AND remaining_cost=0", card), 1)
	assertProductionFlowCount(t, pool, schema, "production_started_input_components", "unit='g' AND qty=3000 AND remaining_qty=0 AND remaining_cost=0", 1)
	assertProductionFlowCount(t, pool, schema, "production_operation_events", fmt.Sprintf("job_card_id=%d AND kind='start' AND input_qty=3 AND input_unit='kg' AND status='posted'", card), 1)
	assertProductionFlowCount(t, pool, schema, "production_operation_events", fmt.Sprintf("job_card_id=%d AND kind='complete' AND input_qty=3 AND output_qty=3 AND status='posted'", card), 1)
	assertProductionFlowCount(t, pool, schema, "job_cards", fmt.Sprintf("id=%d AND status='completed' AND actual_input_qty=3 AND actual_output_qty=3", card), 1)
}
