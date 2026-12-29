package production

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"testing"

	postgrescustomerportal "orderapp/internal/infrastructure/postgres/customerportal"
)

func TestPendingProcessingRequestsAreReadOnlyInPlanning(t *testing.T) {
	pool, s := newProductionFlowTestDB(t)
	ctx := context.Background()
	seedMultilevelMaterialOutputFlow(t, ctx, pool, s)
	if err := postgrescustomerportal.EnsureSchema(ctx, pool, s); err != nil {
		t.Fatal(err)
	}
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf(`
		DELETE FROM %[1]s.orders;
		INSERT INTO %[1]s.customers(id,name,active) VALUES (101,'测试客户',true),(102,'其他客户',true);
		INSERT INTO %[1]s.processing_job_requests(id,customer_id,request_no,target_product_id,target_qty,status,created_at,dynamic_plan,dynamic_parent_id)
		VALUES (3,101,'PJ-0000000003',1,200,'awaiting_materials','2026-12-28 16:05+00',
			'{"plan":{"target_qty":200,"pending_qty":200,"unit":"盒","nodes":[
				{"name":"滤袋","unit":"个","shortage":0},
				{"name":"挂耳盒","unit":"盒","shortage":200,"available":0,"required":200}]},"recipe":"secret"}',0),
			(4,101,'PJ-CHILD',1,100,'awaiting_materials','2026-12-29 00:06+08',
			'{"plan":{"pending_qty":100,"unit":"盒"}}',3),
			(5,101,'PJ-CLOSED',1,100,'cancelled','2026-12-29 00:06+08',
			'{"plan":{"pending_qty":100,"unit":"盒"}}',0),
			(6,101,'PJ-RELEASED',1,100,'awaiting_materials','2026-12-29 00:06+08',
			'{"plan":{"pending_qty":0,"unit":"盒"}}',0),
			(7,101,'PJ-INCOMPLETE',1,100,'awaiting_materials','2026-12-29 00:06+08',
			'{"plan":{"pending_qty":"unknown","unit":"盒"}}',0);
		INSERT INTO %[1]s.processing_job_request_items(
			request_id,line_no,product_id,parent_product_id,product_name,inventory_unit,target_qty,status
		) SELECT id,1,1,1,'盒装挂耳','盒',target_qty,status FROM %[1]s.processing_job_requests;
	`, s))
	e := newProductionFlowTestEcho(pool, s)
	fetch := func(query string) []map[string]any {
		t.Helper()
		res := serveMultilevelProductionJSON(t, e, http.MethodGet, "/api/produce/unproduced?"+query, nil)
		var data struct {
			Rows    []UnprodNeedRow         `json:"rows"`
			Plans   []ProducePlanDisplayRow `json:"plan_rows"`
			Pending []map[string]any        `json:"pending_processing_requests"`
		}
		if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &data) != nil {
			t.Fatalf("%s: %d %s", query, res.Code, res.Body)
		}
		if len(data.Rows) != 0 || len(data.Plans) != 0 {
			t.Fatalf("pending requests became schedulable: %+v", data)
		}
		return data.Pending
	}
	want := []map[string]any{{
		"request_id": float64(3), "request_no": "PJ-0000000003", "customer_id": float64(101),
		"customer_name": "测试客户", "product_name": "盒装挂耳", "unit": "盒",
		"pending_qty": float64(200), "created_at": "2026-12-29 00:05",
		"shortages": []any{map[string]any{"name": "挂耳盒", "shortage": float64(200), "unit": "盒"}},
	}}
	for _, q := range []string{"demand_status=unplanned&customer_id=101&from=2026-12-29&to=2026-12-29", "demand_status=all", "plan=1&selected=PJ-0000000003"} {
		if got := fetch(q); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: expected only the waiting parent and shortage details, got %+v", q, got)
		}
	}
	forged := serveMultilevelProductionJSON(t, e, http.MethodPost, "/api/production-plans", map[string]any{
		"from": "2026-12-28", "to": "2026-12-29", "selected": []string{"PJ-0000000003"},
	})
	if forged.Code < 400 || forged.Code >= 500 {
		t.Fatalf("unexpected plan creation response: %d %s", forged.Code, forged.Body)
	}
	for _, q := range []string{"customer_id=102", "from=2026-12-30", "to=2026-12-28", "demand_status=in_production", "demand_status=completed"} {
		if got := fetch(q); len(got) != 0 {
			t.Fatalf("%s leaked %+v", q, got)
		}
	}
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf(`UPDATE %s.processing_job_requests SET dynamic_plan='{"plan":{"pending_qty":4,"unit":"盒","batches":[{"id":4,"qty":196}]}}' WHERE id=3`, s))
	got := fetch("")
	if len(got) != 1 || got[0]["pending_qty"] != float64(4) {
		t.Fatalf("expected only unassigned remainder: %+v", got)
	}
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf("UPDATE %s.processing_job_requests SET status='planned' WHERE id=3", s))
	if got := fetch(""); len(got) != 0 {
		t.Fatalf("released parent still visible: %+v", got)
	}
	// A ready order is still unassigned. Once a 200-box batch completes,
	// only qualified, posted receipts count against the customer target.
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf(`
 UPDATE %[1]s.processing_job_requests SET status='awaiting_schedule',dynamic_plan='{"plan":{"target_qty":200,"pending_qty":200,"unit":"盒","batches":[]}}' WHERE id=3`, s))
	if got := fetch(""); len(got) != 1 || got[0]["pending_qty"] != float64(200) {
		t.Fatalf("ready order lost: %+v", got)
	}
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf(`
 UPDATE %[1]s.processing_job_requests SET status='planned',dynamic_plan='{"plan":{"target_qty":200,"pending_qty":0,"unit":"盒","batches":[{"id":4,"qty":200}]}}' WHERE id=3;
 INSERT INTO %[1]s.work_orders(id,work_order_no,status,output_type,output_product_id,customer_id) VALUES(8881,'WO-RECHECK','completed','product',1,101);
 UPDATE %[1]s.processing_job_request_items SET linked_work_order_id=8881,target_qty=200 WHERE request_id=4;
 INSERT INTO %[1]s.stock_entries(id,entry_no,entry_type,source_type,status,work_order_id) VALUES(8882,'REC-RECHECK','finished_receipt','work_order_complete','submitted',8881);
 INSERT INTO %[1]s.stock_entry_items(stock_entry_id,item_type,product_id,owner_customer_id,to_warehouse,qty_units,batch_code) VALUES(8882,'finished_product',1,101,'FIN',198,'PJ-RECHECK');
 INSERT INTO %[1]s.stock_batches(batch_code,item_type,item_id,owner_customer_id,qty_units,remaining_units) VALUES('PJ-RECHECK','finished_product',1,101,198,198)
 `, s))
	if got := fetch(""); len(got) != 1 || got[0]["pending_qty"] != float64(2) {
		t.Fatalf("actual shortfall should be 2: %+v", got)
	}
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf("UPDATE %s.processing_job_requests SET dynamic_plan=jsonb_set(dynamic_plan,'{plan,closed_qty}','2') WHERE id=3", s))
	if got := fetch(""); len(got) != 0 {
		t.Fatalf("closed remainder reopened: %+v", got)
	}
	assertProductionFlowCount(t, pool, s, "customer_processing_production_demands", "true", 0)
	assertProductionFlowCount(t, pool, s, "production_plans", "true", 0)
}
