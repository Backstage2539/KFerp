package production

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	postgrescustomerportal "orderapp/internal/infrastructure/postgres/customerportal"
)

func TestProcessingBOMSpecCannotReplanReleasedRequest(t *testing.T) {
	pool, s := newProductionFlowTestDB(t)
	ctx := context.Background()
	seedMultilevelMaterialOutputFlow(t, ctx, pool, s)
	if err := postgrescustomerportal.EnsureSchema(ctx, pool, s); err != nil {
		t.Fatal(err)
	}
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf(`
		DELETE FROM %[1]s.orders;
		INSERT INTO %[1]s.customers(id,name,active) VALUES(101,'加工客户',true);
		INSERT INTO %[1]s.warehouses(code,name,kind,active,customer_id)
		VALUES('TEST-FINISHED','客户成品仓','customer_processing',true,101);
		UPDATE %[1]s.products SET unit_rule_override_json='{"inventory_unit":"袋"}' WHERE id=1;
		DELETE FROM %[1]s.production_bom_version_items WHERE version_id=100;
		UPDATE %[1]s.production_bom_versions SET output_qty=1,output_unit='袋',process_route_id=31,material_loss_rate=0 WHERE id=100;
		INSERT INTO %[1]s.production_bom_specs(id,bom_id,code,spec_key,name,inventory_unit)
		VALUES(501,100,'BS-227','bag-227','227g袋','袋');
		INSERT INTO %[1]s.production_bom_version_variants(id,version_id,bom_spec_id,spec_name_snapshot,inventory_unit,is_default,process_route_id)
		VALUES(601,100,501,'227g袋','袋',true,31);
		INSERT INTO %[1]s.production_bom_version_items(version_id,variant_id,material_id,component_type,consume_unit,qty_per_unit)
		VALUES(100,601,10,'material','kg',0.227);
	`, s))
	seedProductionFlowWIPBatch(t, ctx, pool, s, 5010, 10, "GUARD-WIP", "在制熟豆", 2270)
	seedRequest := func(requestID, itemID int) {
		t.Helper()
		mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf(`
			INSERT INTO %[1]s.processing_job_requests(id,customer_id,request_no,target_product_id,target_spec_g,target_qty,status)
			VALUES(%[2]d,101,'CP-%[2]d',1,0,2,'submitted');
			INSERT INTO %[1]s.processing_job_request_items(
				id,request_id,line_no,product_id,parent_product_id,bom_spec_id,bom_variant_id,product_name,spec_name,
				inventory_unit,spec_g,target_qty,need_g,target_warehouse,bom_version_id,bom_version_no,bom_source_product_id,material_snapshot_json,status
			) VALUES(%[3]d,%[2]d,1,1,1,501,601,'包装熟豆','227g袋','袋',0,2,0,'TEST-FINISHED',100,'V001',1,
				'[{"material_id":10,"material_name":"在制熟豆","unit":"kg","source":"bom","component_type":"material","consume_unit":"kg","qty_per_unit":0.227,"output_qty":1,"output_unit":"袋"}]','submitted');
			INSERT INTO %[1]s.customer_processing_production_demands(
				request_id,request_item_id,request_no,customer_id,product_id,bom_spec_id,bom_variant_id,
				product_name,spec_name,inventory_unit,spec_g,target_qty,need_g,target_warehouse,status,created_at
			) VALUES(%[2]d,%[3]d,'CP-%[2]d',101,1,501,601,'包装熟豆','227g袋','袋',0,2,0,'TEST-FINISHED','planned','2026-08-20');
			INSERT INTO %[1]s.customer_processing_material_reservations(
				request_id,request_item_id,customer_id,material_id,material_batch_id,required_g,reserved_g,source_warehouse_code
			) VALUES(%[2]d,%[3]d,101,10,5010,454,454,'wip');
		`, s, requestID, itemID))
	}
	app := newProductionFlowTestEcho(pool, s)
	unplanned := func() []UnprodNeedRow {
		t.Helper()
		rec := serveMultilevelProductionJSON(t, app, http.MethodGet, "/api/produce/unproduced?from=2026-08-01&to=2026-08-31&demand_status=unplanned", nil)
		var data UnprodSummaryPageData
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &data) != nil {
			t.Fatalf("list unplanned demands: %d %s", rec.Code, rec.Body.String())
		}
		return data.Rows
	}
	create := func(selection string) *httptest.ResponseRecorder {
		t.Helper()
		return serveMultilevelProductionJSON(t, app, http.MethodPost, "/api/production-plans", map[string]any{
			"from": "2026-08-01", "to": "2026-08-31", "selected": []string{selection},
		})
	}
	seedRequest(41, 51)
	rows := unplanned()
	if len(rows) != 1 || rows[0].ProcessingRequestItemID != 51 || rows[0].SelectionID == "" || !rows[0].DemandSelectable {
		t.Fatalf("expected a selectable processing demand: %+v", rows)
	}
	first := rows[0]
	// Both requests must have read the unplanned line before either claims it.
	blocker, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Rollback(ctx)
	if _, err := blocker.Exec(ctx, "SELECT id FROM "+s+".customer_processing_production_demands WHERE request_item_id=51 FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { results <- create(first.SelectionID) }()
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		var waiters int
		err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname=current_database()
			AND wait_event_type='Lock' AND query LIKE $1`, "%"+s+".customer_processing_production_demands WHERE request_no%").Scan(&waiters)
		if err != nil || time.Now().After(deadline) {
			t.Fatalf("wait for both requests: waiters=%d err=%v", waiters, err)
		}
		if waiters == 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := blocker.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	successes := 0
	for _, rec := range []*httptest.ResponseRecorder{<-results, <-results} {
		if rec.Code == http.StatusOK {
			successes++
		} else if (rec.Code != http.StatusBadRequest && rec.Code != http.StatusConflict) || !strings.Contains(rec.Body.String(), "代加工") {
			t.Fatalf("unexpected concurrent result: %d %s", rec.Code, rec.Body.String())
		}
	}
	if successes != 1 {
		t.Fatalf("expected one successful creation, got %d", successes)
	}
	var plan, item, work int64
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT production_plan_id,id FROM %s.production_plan_items WHERE processing_request_item_id=51", s)).Scan(&plan, &item); err != nil {
		t.Fatal(err)
	}
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf(`
		INSERT INTO %s.production_plan_operation_splits(production_plan_id,production_plan_item_id,operation_seq,operation,
			batch_size_qty,batch_size_unit,standard_minutes,planned_batch_count,planned_qty,planned_qty_g,planned_minutes)
		VALUES(%d,%d,1,'包装',2,'袋',15,1,2,0,15)`, s, plan, item))
	submit := serveMultilevelProductionJSON(t, app, http.MethodPost, fmt.Sprintf("/api/production-plans/%d/submit", plan), nil)
	if submit.Code != http.StatusOK {
		t.Fatalf("submit first plan: %d %s", submit.Code, submit.Body.String())
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT id FROM %s.work_orders WHERE processing_request_item_id=51 AND spec_g=0 AND status='released'", s)).Scan(&work); err != nil {
		t.Fatal(err)
	}
	checkOriginal := func() {
		t.Helper()
		var reservationPlan, reservationItem, reservationWork int64
		if err := pool.QueryRow(ctx, fmt.Sprintf(`
			SELECT production_plan_id,production_plan_item_id,work_order_id FROM %s.customer_processing_material_reservations
			WHERE request_item_id=51 AND material_batch_id=5010 AND reserved_g=454 AND status='reserved'
		`, s)).Scan(&reservationPlan, &reservationItem, &reservationWork); err != nil {
			t.Fatal(err)
		}
		if reservationPlan != plan || reservationItem != item || reservationWork != work {
			t.Errorf("original 454 g hold points to plan/item/work %d/%d/%d, want %d/%d/%d", reservationPlan, reservationItem, reservationWork, plan, item, work)
		}
		assertProductionFlowCount(t, pool, s, "production_plan_items", "processing_request_item_id=51", 1)
		link := fmt.Sprintf("production_plan_id=%d AND production_plan_item_id=%d", plan, item)
		assertProductionFlowCount(t, pool, s, "processing_job_request_items", fmt.Sprintf("id=51 AND linked_work_order_id=%d AND %s", work, link), 1)
		assertProductionFlowCount(t, pool, s, "customer_processing_production_demands", fmt.Sprintf("request_item_id=51 AND linked_work_order_id=%d AND %s", work, link), 1)
		assertProductionFlowCount(t, pool, s, "customer_processing_material_reservations", "request_item_id=51", 1)
	}
	checkOriginal()
	if rows = unplanned(); len(rows) != 0 {
		t.Errorf("released request still listed as unplanned: request_item=%d selectable=%v", rows[0].ProcessingRequestItemID, rows[0].DemandSelectable)
	}
	// Neither a stale browser selection nor the legacy key may take over the first plan.
	for _, key := range []string{first.SelectionID, first.SelectionKey} {
		if rec := create(key); rec.Code != http.StatusBadRequest && rec.Code != http.StatusConflict {
			t.Errorf("replayed selection %q: status=%d, want rejection", key, rec.Code)
		}
	}
	checkOriginal()

	seedRequest(42, 52)
	rows = unplanned()
	if len(rows) != 1 || rows[0].ProcessingRequestItemID != 52 || !rows[0].DemandSelectable || rows[0].GapInventoryQty != 2 {
		t.Fatalf("only the second same-spec request should be selectable: %+v", rows)
	}
	// A stale scoped product key now matches a different, valid line. Do not
	// silently plan that line on behalf of a client replaying the first one.
	for _, selected := range [][]string{{first.SelectionKey}, {first.SelectionID, rows[0].SelectionID}} {
		rec := serveMultilevelProductionJSON(t, app, http.MethodPost, "/api/production-plans", map[string]any{
			"from": "2026-08-01", "to": "2026-08-31", "selected": selected,
		})
		if (rec.Code != http.StatusBadRequest && rec.Code != http.StatusConflict) || !strings.Contains(rec.Body.String(), "代加工") {
			t.Fatalf("stale selection took over a different request: status=%d", rec.Code)
		}
		assertProductionFlowCount(t, pool, s, "production_plan_items", "processing_request_item_id=52", 0)
	}
	if rec := create(rows[0].SelectionID); rec.Code != http.StatusOK {
		t.Fatalf("create second plan: %d %s", rec.Code, rec.Body.String())
	}
	assertProductionFlowCount(t, pool, s, "production_plan_items", fmt.Sprintf("processing_request_item_id=52 AND production_plan_id<>%d AND planned_inventory_qty=2", plan), 1)
	checkOriginal()

	// Recreate a historical collision. Request 51 still has a released work
	// order, but the newer draft has taken its back-links. Its other request
	// (52) and a posted transfer must survive every rejected operation.
	var draft, revision int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT p.id,p.revision FROM %[1]s.production_plans p JOIN %[1]s.production_plan_items i ON i.production_plan_id=p.id
		WHERE i.processing_request_item_id=52 AND p.status='draft'`, s)).Scan(&draft, &revision); err != nil {
		t.Fatal(err)
	}
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf(`
		-- Rebuild supply from the complete set of roots, not the old single-item graph.
		UPDATE %[1]s.production_plans SET supply_graph_json=NULL WHERE id=%[2]d;
		INSERT INTO %[1]s.production_plan_items
		SELECT (jsonb_populate_record(i,jsonb_build_object('id',99,'production_plan_id',%[2]d))).*
		FROM %[1]s.production_plan_items i WHERE i.id=%[3]d;
		INSERT INTO %[1]s.production_plan_component_sources
		SELECT (jsonb_populate_record(c,jsonb_build_object('id',99,'production_plan_id',%[2]d,'production_plan_item_id',99))).*
		FROM %[1]s.production_plan_component_sources c WHERE c.production_plan_item_id=%[3]d AND component_id=10;
		INSERT INTO %[1]s.production_plan_operation_splits(production_plan_id,production_plan_item_id,operation_seq,operation,
			batch_size_qty,batch_size_unit,standard_minutes,planned_batch_count,planned_qty,planned_qty_g,planned_minutes)
		SELECT %[2]d,id,1,'包装',2,'袋',15,1,2,0,15 FROM %[1]s.production_plan_items WHERE production_plan_id=%[2]d;
		UPDATE %[1]s.processing_job_request_items SET production_plan_id=%[2]d,production_plan_item_id=99,status='planned' WHERE id=51;
		UPDATE %[1]s.customer_processing_production_demands SET production_plan_id=%[2]d,production_plan_item_id=99 WHERE request_item_id=51;
		UPDATE %[1]s.customer_processing_material_reservations SET production_plan_id=%[2]d,production_plan_item_id=99 WHERE request_item_id=51;
		INSERT INTO %[1]s.stock_entries(id,entry_no,entry_type,purpose,status,source_type,source_id,submitted_at)
		VALUES(91,'GUARD-TRANSFER','material_transfer','material_transfer','submitted','production_plan_material_transfer',%[2]d,now());
		INSERT INTO %[1]s.stock_entry_items(id,stock_entry_id,item_type,material_id,from_warehouse,to_warehouse,qty_g,batch_code)
		VALUES(92,91,'material',10,'raw_materials','wip',454,'GUARD-WIP');
		INSERT INTO %[1]s.stock_entry_batch_allocations(stock_entry_item_id,material_batch_id,batch_code,qty_g)
		VALUES(92,5010,'GUARD-WIP',454);
		INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,warehouse,source_doc_type,source_doc_id,source_batch_code,
			qty_before_g,qty_change_g,qty_after_g) VALUES
			('material',10,'raw_materials','stock_entry',91,'GUARD-WIP',454,-454,0),
			('material',10,'wip','stock_entry',91,'GUARD-WIP',1816,454,2270);
		INSERT INTO %[1]s.production_plan_material_transfer_links(production_plan_id,production_plan_item_id,component_source_id,
			stock_entry_id,stock_entry_item_id,plan_revision,qty_g,equivalent_qty_g)
		VALUES(%[2]d,99,99,91,92,%[4]d,454,454);
	`, s, draft, item, revision))
	assertProductionFlowCount(t, pool, s, "production_plan_component_sources", "id=99 AND production_plan_item_id=99", 1)
	snapshot := func(t *testing.T) map[string]string {
		t.Helper()
		out := map[string]string{}
		for _, table := range []string{
			"production_plans", "production_plan_items", "production_plan_component_sources", "production_plan_operation_splits",
			"processing_job_request_items", "customer_processing_production_demands", "customer_processing_material_reservations",
			"work_orders", "work_order_material_reservations", "work_order_material_reservation_batches",
			"stock_entries", "stock_entry_items", "stock_ledger_entries", "stock_entry_batch_allocations",
			"production_plan_material_transfer_links", "material_batch_locations", "material_batches",
		} {
			var data string
			if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT COALESCE(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x))::text,'[]') FROM %s.%s x", s, table)).Scan(&data); err != nil {
				t.Fatal(err)
			}
			out[table] = data
		}
		return out
	}
	before := snapshot(t)
	for _, tc := range []struct {
		name, method, suffix string
		body                 any
	}{
		{"submit", http.MethodPost, "/submit", nil},
		{"cancel", http.MethodPost, "/cancel", map[string]any{"note": "冲突草稿"}},
		{"edit", http.MethodPatch, "", map[string]any{"revision": revision, "from": "2026-08-01", "to": "2026-08-31", "selected": []string{rows[0].SelectionID}}},
	} {
		if !t.Run(tc.name, func(t *testing.T) {
			rec := serveMultilevelProductionJSON(t, app, tc.method, fmt.Sprintf("/api/production-plans/%d%s", draft, tc.suffix), tc.body)
			if (rec.Code != http.StatusBadRequest && rec.Code != http.StatusConflict) || !strings.Contains(rec.Body.String(), "代加工") {
				t.Errorf("expected processing conflict, got %d %.200s", rec.Code, rec.Body.String())
			}
			for table, after := range snapshot(t) {
				if before[table] != after {
					t.Errorf("%s changed despite processing conflict", table)
				}
			}
		}) {
			return // A failed mutation may have changed the shared fixture.
		}
	}
}
