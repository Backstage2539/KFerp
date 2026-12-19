package production

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	app "orderapp/internal/application/production"
)

func TestCountedBoxCompletionFromStartedLots(t *testing.T) {
	for _, tc := range []struct {
		boxes   int
		reports []int
	}{{10, []int{4, 6}}, {6, []int{6}}} {
		t.Run(fmt.Sprintf("%d_boxes", tc.boxes), func(t *testing.T) {
			pool, schema := newProductionFlowTestDB(t)
			ctx := context.Background()
			e, wo, _ := startProductCompletionAtomicityFixture(t, ctx, pool, schema, 88961)
			mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf(`UPDATE %[1]s.work_orders SET material_snapshot='[{"component_type":"product","component_product_id":2,"component_spec_g":10,"material_name":"挂耳","unit":"袋","qty_per_unit":10},{"component_type":"material","material_id":20,"material_name":"挂耳盒子","unit":"个","qty_per_unit":1}]',material_consumption_policy='bom_start_v1',operation_material_bindings='{}',output_qty=%[3]d,output_unit='盒',inventory_unit='盒',planned_inventory_qty=%[3]d,process_snapshot_json='{"operations":[{"seq":1,"operation":"包装","execution_json":"{\"version\":1,\"node_key\":\"pack\",\"receipt_enabled\":true,\"output_unit\":\"盒\",\"reporting_type\":\"piece\"}"}]}' WHERE id=%[2]d;
            UPDATE %[1]s.materials SET unit='个',cost_unit='个' WHERE id=20;
            UPDATE %[1]s.job_cards SET status='pending',sequence_no=1,operation='包装',planned_input_qty=%[3]d,actual_input_qty=0,actual_output_qty=0 WHERE work_order_id=%[2]d;
            DELETE FROM %[1]s.work_order_material_reservation_batches WHERE work_order_id=%[2]d AND material_id=10;
            UPDATE %[1]s.work_order_material_reservations SET component_type='product',component_id=2,material_id=0,component_spec_g=10,material_name='挂耳',unit='袋',required_g=0,reserved_g=0,required_units=10*%[3]d,reserved_units=10*%[3]d WHERE work_order_id=%[2]d AND material_id=10;
            UPDATE %[1]s.work_order_material_reservations SET unit='个',required_units=%[3]d,reserved_units=%[3]d,material_name='挂耳盒子' WHERE work_order_id=%[2]d AND material_id=20;
            UPDATE %[1]s.work_order_material_reservation_batches SET reserved_units=%[3]d WHERE work_order_id=%[2]d AND material_id=20;
            INSERT INTO %[1]s.products(id,name,default_price,active) VALUES(2,'挂耳',1,true);
            INSERT INTO %[1]s.finished_inventory(product_id,spec_g,warehouse,onhand_units) VALUES(2,10,'wip',100);
            INSERT INTO %[1]s.stock_batches(batch_code,item_type,item_id,item_name,spec_g,qty_g,qty_units,remaining_g,remaining_units,unit_cost,quality_status) VALUES('BOX-INPUT','finished_product',2,'挂耳',10,1000,100,1000,100,100,'pass');
            INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,spec_g,warehouse,source_batch_code,qty_change_units) VALUES('finished_product',2,10,'wip','BOX-INPUT',100);
            INSERT INTO %[1]s.work_order_material_reservation_batches(reservation_id,work_order_id,material_id,component_id,component_type,component_spec_g,stock_batch_id,batch_code,warehouse,reserved_units) SELECT r.id,r.work_order_id,0,2,'product',10,s.id,s.batch_code,'wip',r.reserved_units FROM %[1]s.work_order_material_reservations r CROSS JOIN %[1]s.stock_batches s WHERE r.work_order_id=%[2]d AND r.component_type='product' AND s.batch_code='BOX-INPUT';`, schema, wo, tc.boxes))
			var id int64
			if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT min(id) FROM %s.job_cards WHERE work_order_id=$1", schema), wo).Scan(&id); err != nil {
				t.Fatal(err)
			}
			path := fmt.Sprintf("/api/job-cards/%d/", id)
			preview := func(route string) app.OperationCompletionPreview {
				t.Helper()
				res := serveMultilevelProductionJSON(t, e, "GET", path+route, nil)
				var p app.OperationCompletionPreview
				if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &p) != nil {
					t.Fatalf("preview: %s", res.Body)
				}
				return p
			}
			p := preview("start-preview")
			res := serveMultilevelProductionJSON(t, e, "POST", path+"start", map[string]any{"expected_version": p.Version, "request_id": "box-start", "input_unit": p.InputUnit, "actual_input_qty": tc.boxes, "materials": p.Materials})
			if res.Code != 200 {
				t.Fatalf("start: %s", res.Body)
			}
			done := 0
			for i, qty := range tc.reports {
				p = preview("completion-preview")
				if p.BlockedReason != "" || !p.CountedPackaging || p.PlanRemainderEligible || p.PlannedQty != float64(tc.boxes-done) {
					t.Fatalf("cannot report %d boxes: %s remaining %v", qty, p.BlockedReason, p.PlannedQty)
				}
				done += qty
				cmd := map[string]any{"expected_version": p.Version, "request_id": fmt.Sprintf("box-report-%d", i), "input_unit": p.InputUnit, "output_unit": p.OutputUnit, "actual_input_qty": qty, "actual_output_qty": qty, "finish_operation": done == tc.boxes, "actual_minutes": 1, "actual_minutes_explicit": true}
				if i == 0 {
					cmd["actual_remainder_g"] = 0
					rejected := serveMultilevelProductionJSON(t, e, "POST", path+"complete", cmd)
					if rejected.Code == 200 {
						t.Fatal("unexpected weight settlement on count-only lot")
					}
					delete(cmd, "actual_remainder_g")
					assertProductionFlowCount(t, pool, schema, "production_operation_events", "kind='complete' AND status='posted'", 0)
				}
				for replay := 0; replay < 2; replay++ {
					res = serveMultilevelProductionJSON(t, e, "POST", path+"complete", cmd)
					if res.Code != 200 {
						t.Fatalf("complete: %s", res.Body)
					}
				}
				for _, c := range []struct {
					kind   string
					perBox int
				}{{"product", 10}, {"material", 1}} {
					assertProductionFlowCount(t, pool, schema, "production_started_input_components", fmt.Sprintf("component_type='%s' AND remaining_qty=%d", c.kind, (tc.boxes-done)*c.perBox), 1)
				}
				assertProductionFlowCount(t, pool, schema, "stock_entries", fmt.Sprintf("job_card_id=%d AND entry_type='finished_receipt'", id), i+1)
				assertProductionFlowCount(t, pool, schema, "production_operation_events", fmt.Sprintf("job_card_id=%d AND kind='complete' AND status='posted'", id), i+1)
				var received int
				if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT coalesce(sum(i.qty_units),0) FROM %[1]s.stock_entry_items i JOIN %[1]s.stock_entries e ON e.id=i.stock_entry_id WHERE e.job_card_id=$1 AND e.entry_type='finished_receipt'`, schema), id).Scan(&received); err != nil || received != done {
					t.Fatalf("received %d boxes, want %d: %v", received, done, err)
				}

			}
			assertProductionFlowCount(t, pool, schema, "job_cards", fmt.Sprintf("id=%d AND status='completed' AND actual_output_qty=%d", id, tc.boxes), 1)
			assertProductionFlowCount(t, pool, schema, "production_started_input_components", fmt.Sprintf("remaining_cost=0 AND cost=(SELECT SUM(a.cost) FROM %s.production_started_input_component_allocations a WHERE a.component_id=production_started_input_components.id)", schema), 2)
		})
	}
}
