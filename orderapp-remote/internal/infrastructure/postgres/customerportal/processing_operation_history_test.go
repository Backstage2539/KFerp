package customerportal

import (
	"context"
	"fmt"
	app "orderapp/internal/application/customerportal"
	"orderapp/internal/infrastructure/postgres/production"
	"testing"
)

func TestProcessingOperationHistoryReportsCardUnitsAndActualStarts(t *testing.T) {
	pool, s := newCustomerPortalTestDB(t)
	ctx := context.Background()
	if err := production.EnsureSchema(ctx, pool, s); err != nil {
		t.Fatal(err)
	}
	_, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s.customers(id,name) VALUES(7310,'客户');
 INSERT INTO %[1]s.processing_job_requests(id,customer_id,request_no) VALUES(77,7310,'PJ-Q');
 INSERT INTO %[1]s.processing_job_request_items(id,request_id,product_name,linked_work_order_id) VALUES(55,77,'咖啡',71);
 INSERT INTO %[1]s.work_orders(id,work_order_no,customer_id,output_unit,inventory_unit) VALUES(71,'WO-Q',7310,'袋','袋');
 INSERT INTO %[1]s.job_cards(id,work_order_id,sequence_no,operation,status,planned_input_qty,batch_size_unit,scheduling_mode,actual_input_qty,actual_output_qty,actual_loss_qty,started_at) VALUES
 (101,71,1,'烘焙','running',11765,'kg','batch',0,0,0,now()),(102,71,2,'包装','completed',2000,'kg','batch',2,200,0.1,now()),(103,71,3,'装盒','pending',20,'盒','quantity',0,0,0,NULL);
 INSERT INTO %[1]s.production_operation_events(work_order_id,job_card_id,kind,status,request_id,expected_version,operator,input_qty,input_unit,output_qty,output_unit,warehouse,payload) VALUES
 (71,101,'start','posted','q1','v','测试',11.765,'kg',0,'kg','wip','{}'),
 (71,102,'start','posted','q2','v','测试',2,'kg',0,'袋','wip','{}'),
 (71,102,'complete','posted','q3','v','测试',2,'kg',200,'袋','wip','{}');`, s))
	if err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool, s)
	q := app.ProcessingHistoryQuery{Section: "operations", Page: 1, Limit: 10}
	page, err := repo.ProcessingHistory(ctx, 7310, q)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Rows) != 3 {
		t.Fatal(page.Rows)
	}
	index := map[string]int{}
	for i, h := range page.Columns {
		index[h] = i
	}
	for _, h := range []string{"计划投入", "计划投入单位", "实际投入", "投入单位", "实际产出", "产出单位", "实际损耗", "损耗单位"} {
		if _, ok := index[h]; !ok {
			t.Fatalf("missing %s in %v", h, page.Columns)
		}
	}
	want := map[string][]any{"烘焙": {11.765, "kg", 11.765, "kg", nil, "kg", nil, "kg"}, "包装": {2.0, "kg", 2.0, "kg", 200.0, "袋", 0.1, "kg"}, "装盒": {20.0, "盒", nil, "盒", nil, "盒", nil, "盒"}}
	for _, row := range page.Rows {
		expected := want[row.Cells[index["工序"]].(string)]
		for i, key := range []string{"计划投入", "计划投入单位", "实际投入", "投入单位", "实际产出", "产出单位", "实际损耗", "损耗单位"} {
			if got := row.Cells[index[key]]; got != expected[i] {
				t.Fatalf("%s %s got %v want %v", row.Cells[index["工序"]], key, got, expected[i])
			}
		}
	}
	id, err := repo.ProcessingRequestIDByWorkOrder(ctx, 7310, 71)
	if err != nil || id != 77 {
		t.Fatalf("linked request = %d %v", id, err)
	}
	id, err = repo.ProcessingRequestIDByWorkOrder(ctx, 9999, 71)
	if err != nil || id != 0 {
		t.Fatalf("foreign request = %d %v", id, err)
	}
	detail := app.ProcessingRequest{ID: 77, CustomerID: 7310, Items: []app.ProcessingRequestItem{{ID: 55, LinkedWorkOrderID: 71}}}
	if err := repo.LoadProcessingExecutionSteps(ctx, &detail); err != nil {
		t.Fatal(err)
	}
	steps := detail.Items[0].ProductionSteps
	if len(steps) != 3 || steps[0].Operation != "烘焙" || steps[0].ActualInputQty == nil || *steps[0].ActualInputQty != 11.765 || steps[0].ActualOutputQty != nil || steps[1].OutputUnit != "袋" || steps[1].ActualOutputQty == nil || *steps[1].ActualOutputQty != 200 || steps[2].ActualInputQty != nil {
		t.Fatalf("scoped operational detail: %+v", steps)
	}
	foreign := app.ProcessingRequest{ID: 77, CustomerID: 9900, Items: []app.ProcessingRequestItem{{ID: 55, LinkedWorkOrderID: 71}}}
	if err := repo.LoadProcessingExecutionSteps(ctx, &foreign); err != nil || len(foreign.Items[0].ProductionSteps) != 0 {
		t.Fatalf("foreign steps returned: %+v %v", foreign.Items, err)
	}
	sheets, err := repo.ProcessingHistoryExport(ctx, 7310, q, []string{"operations"})
	if err != nil || len(sheets) != 1 || fmt.Sprint(sheets[0].Rows) != fmt.Sprint(page.Rows) {
		t.Fatalf("export mismatch: %+v %v", sheets, err)
	}
}

func TestProcessingOperationHistoryUsesFrozenPiecePlanForBatchCards(t *testing.T) {
	pool, schema := newCustomerPortalTestDB(t)
	ctx := context.Background()
	if err := production.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	_, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s.customers(id,name) VALUES(7310,'寄存咖啡客户');
 INSERT INTO %[1]s.processing_job_requests(id,customer_id,request_no) VALUES(77,7310,'PJ-DRIP');
 INSERT INTO %[1]s.processing_job_request_items(id,request_id,product_name,linked_work_order_id) VALUES(55,77,'挂耳',78);
 INSERT INTO %[1]s.work_orders(id,work_order_no,customer_id,output_type,output_qty,output_unit,inventory_unit,material_consumption_policy,process_snapshot_json)
 VALUES(78,'WO-DRIP',7310,'product',980,'袋','袋','bom_start_v1','{"operations":[{"seq":1,"execution_json":{"output_unit":"袋"}},{"seq":2,"execution_json":{"output_unit":"袋"}}]}');
 INSERT INTO %[1]s.job_cards(id,work_order_id,sequence_no,operation,status,planned_input_qty,batch_size_unit,scheduling_mode,actual_input_qty,actual_output_qty,started_at,completed_at)
 VALUES(112,78,1,'挂耳','completed',980,'件','batch',960,960,now(),now()),
 (114,78,2,'分线一','completed',5991,'g','batch',585,585,now(),now()),
 (115,78,2,'分线二','pending',4009,'g','batch',0,0,NULL,NULL);
 INSERT INTO %[1]s.production_operation_events(work_order_id,job_card_id,kind,status,request_id,expected_version,operator,input_qty,input_unit,output_qty,output_unit,planned_qty,warehouse,payload)
 VALUES(78,112,'start','posted','s','v','测试',960,'袋',0,'袋',0,'wip','{}'),
 (78,112,'complete','posted','c','v','测试',960,'袋',960,'袋',980,'wip','{}'),
 (78,114,'complete','posted','split','v','测试',585,'袋',585,'袋',588,'wip','{}');`, schema))
	if err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool, schema)
	q := app.ProcessingHistoryQuery{Section: "operations", Page: 1, Limit: 10}
	page, err := repo.ProcessingHistory(ctx, 7310, q)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Rows) != 3 {
		t.Fatalf("rows: %+v", page.Rows)
	}
	plans := map[string]float64{"挂耳": 980, "分线一": 588, "分线二": 392}
	for _, row := range page.Rows {
		if row.Cells[7] != plans[row.Cells[5].(string)] || row.Cells[8] != "袋" {
			t.Fatalf("%s plan %v %v, want %v 袋", row.Cells[5], row.Cells[7], row.Cells[8], plans[row.Cells[5].(string)])
		}
		if row.Cells[5] == "挂耳" && (row.Cells[9] != 960.0 || row.Cells[10] != "袋" || row.Cells[11] != 960.0 || row.Cells[12] != "袋") {
			t.Fatalf("actuals %+v", row.Cells)
		}
	}
	sheets, err := repo.ProcessingHistoryExport(ctx, 7310, q, []string{"operations"})
	if err != nil || len(sheets) != 1 || fmt.Sprint(sheets[0].Rows) != fmt.Sprint(page.Rows) {
		t.Fatalf("export/report mismatch %v", err)
	}
}
