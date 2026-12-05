package customerportal

import (
	"bytes"
	"context"
	"fmt"
	"github.com/xuri/excelize/v2"
	"orderapp/internal/infrastructure/excel"
	"strings"
	"testing"

	app "orderapp/internal/application/customerportal"
	salesapp "orderapp/internal/application/sales"
	"orderapp/internal/infrastructure/postgres/freight"
	"orderapp/internal/infrastructure/postgres/sales"
)

func processingRequestMoneyFixture(t *testing.T) Repository {
	t.Helper()
	pool, schema := newParcelTestDB(t)
	ctx := context.Background()
	if err := freight.NewRepository(pool, schema).EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	sql := `INSERT INTO %[1]s.processing_job_requests(id,customer_id,request_no,idempotency_key) VALUES(75,7430,'PJ-75','75');
 INSERT INTO %[1]s.processing_job_request_items(id,request_id,product_id,product_name,linked_work_order_id) VALUES(76,75,742,'挂耳',702);
 INSERT INTO %[1]s.work_orders(id,work_order_no,customer_id,output_type,sales_spec_snapshot_json)
 VALUES(702,'WO-DRIP',7430,'finished_product','{}'),(701,'WO-GRIND',7430,'material','{"processing_consumer_request_item_id":76}');
 INSERT INTO %[1]s.customer_processing_output_reservations(customer_id,request_id,request_item_id,order_id,order_item_id,processing_request_id,processing_request_item_id,product_id,reserved_qty,converted_qty,status)
 VALUES(7430,7432,7434,7430,7431,75,76,742,500,500,'converted');
 INSERT INTO %[1]s.outsource_templates(id,name) VALUES(7100,'测试阶梯');
 INSERT INTO %[1]s.outsource_template_versions(id,template_id,version_no) VALUES(7100,7100,1);
 INSERT INTO %[1]s.processing_billing_runs(id,customer_id,template_id,template_version_id,settlement_batch_id,total_amount) VALUES(7110,7430,7100,7100,7120,67.2),(7111,7430,7100,7100,7121,1632);
 INSERT INTO %[1]s.customer_settlement_batches(id,customer_id,settlement_no,status,processing_billing_run_id,total_amount) VALUES(7120,7430,'CPB-GRIND','confirmed',7110,67.2),(7121,7430,'CPB-DRIP','confirmed',7111,1632);
 INSERT INTO %[1]s.processing_billing_work_orders(billing_run_id,work_order_id,work_order_no,request_no,product_name) VALUES(7110,701,'WO-GRIND','PJ-75','咖啡粉'),(7111,702,'WO-DRIP','PJ-75','挂耳');
 INSERT INTO %[1]s.processing_billing_line_snapshots(billing_run_id,work_order_id,fee_name,base_quantity,unit_price,amount,calculation_json) VALUES(7110,701,'研磨',9.6,7,67.2,'{"billing_unit":"kg"}'),(7111,702,'制袋',960,1.7,1632,'{"billing_unit":"袋","tier_min_quantity":900}');`
	if _, err := pool.Exec(ctx, fmt.Sprintf(sql, schema)); err != nil {
		t.Fatal(err)
	}
	return NewRepository(pool, schema)
}
func TestProcessingApplicationDocumentFollowsItsBillsAndParcels(t *testing.T) {
	repo := processingRequestMoneyFixture(t)
	ctx := context.Background()
	shipping := sales.NewRepository(repo.pool, repo.schema)
	for _, n := range []int64{300, 200} {
		_, err := shipping.ShipProcessingParcel(ctx, salesapp.ProcessingParcelCommand{CustomerID: 7430, OrderID: 7430, TrackingNo: fmt.Sprintf("TEST-%d", n), Actor: "qa", Items: []salesapp.ProcessingParcelItem{{OrderItemID: 7431, Qty: n}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	q := app.ProcessingHistoryQuery{Document: "PJ-75", Page: 1, Limit: 1}
	for _, s := range []string{"production", "bills", "shipping", "fees"} {
		q.Section = s
		got, err := repo.ProcessingHistory(ctx, 7430, q)
		if err != nil {
			t.Fatal(err)
		}
		if got.Total != 2 || len(got.Rows) != 1 {
			t.Errorf("apply-number %s page: %+v", s, got)
		}
	}
	for _, id := range []int64{7430, 9999} {
		pages, err := repo.ProcessingHistoryExport(ctx, id, q, []string{"production", "bills", "shipping", "fees"})
		if err != nil {
			t.Fatal(err)
		}
		data, err := excel.RenderProcessingHistory("开发测试", q, pages)
		if err != nil {
			t.Fatal(err)
		}
		file, err := excelize.OpenReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range []struct {
			sheet string
			ids   []string
		}{{"工单", []string{"WO-GRIND", "WO-DRIP"}}, {"加工账单", []string{"CPB-GRIND", "CPB-DRIP"}}, {"发货包裹", []string{"TEST-300", "TEST-200"}}} {
			rows, err := file.GetRows(entry.sheet)
			if err != nil {
				t.Fatal(err)
			}
			body := fmt.Sprint(rows)
			for _, marker := range entry.ids {
				if strings.Contains(body, marker) != (id == 7430) {
					t.Errorf("customer %d sheet %s marker %s contents %v", id, entry.sheet, marker, rows)
				}
			}
		}
		file.Close()
		for _, p := range pages {
			want := 2
			if id == 9999 {
				want = 0
			}
			if p.Total != want || len(p.Rows) != want {
				t.Errorf("customer %d, export %s records=%d want %d", id, p.Key, p.Total, want)
			}
		}
	}
}

func TestProcessingChargesOfficialTotalsByRequestAndReversal(t *testing.T) {
	repo := processingRequestMoneyFixture(t)
	var reader app.ProcessingChargeReader = repo
	ctx := context.Background()
	// A second request shares the grinding bill. It must not change the first
	// request's price. A paid bill and its separately recorded reversal net to zero.
	sql := `INSERT INTO %[1]s.processing_job_requests(id,customer_id,request_no,idempotency_key) VALUES(77,7430,'PJ-OTHER','77');
 INSERT INTO %[1]s.processing_billing_work_orders(billing_run_id,work_order_id,work_order_no,request_no,product_name) VALUES(7110,703,'WO-OTHER','PJ-OTHER','其他豆');
 INSERT INTO %[1]s.processing_billing_line_snapshots(billing_run_id,work_order_id,fee_name,amount) VALUES(7110,703,'其他研磨',5);
 UPDATE %[1]s.customer_settlement_batches SET total_amount=72.2 WHERE id=7120;
 UPDATE %[1]s.processing_billing_runs SET total_amount=72.2 WHERE id=7110;
 INSERT INTO %[1]s.customer_fee_items(customer_id,source_type,source_id,fee_type,amount,status,resolution_credit_cents) VALUES
 (7430,'order',7430,'direct_ship_service',12,'unsettled',300),(7430,'freight_actual',7430,'shipping',18,'unsettled',0),
 (7430,'estimate',7430,'shipping',99,'unsettled',0), (7430,'order',7430,'storage',50,'unsettled',0);
`
	if _, err := repo.pool.Exec(ctx, fmt.Sprintf(sql, repo.schema)); err != nil {
		t.Fatal(err)
	}
	stmt, err := reader.ProcessingCharges(ctx, 7430, "PJ-75")
	if err != nil || stmt.NetCents != 169920 || len(stmt.Bills) != 2 {
		t.Fatalf("request charges=%+v err=%v", stmt, err)
	}
	if stmt.Bills[0].Lines[0].Unit == "" || stmt.Bills[1].Lines[0].Unit == "" || stmt.Bills[1].Lines[0].TierMinQuantity == nil || *stmt.Bills[1].Lines[0].TierMinQuantity != 900 {
		t.Fatalf("unlabelled quantity: %+v", stmt.Bills)
	}
	other, err := reader.ProcessingCharges(ctx, 9999, "PJ-75")
	if err != nil || len(other.Bills) != 0 || other.NetCents != 0 {
		t.Fatalf("cross customer: %+v %v", other, err)
	}
	sql = `UPDATE %[1]s.customer_settlement_batches SET status='reversed',paid_at=now() WHERE id=7121;
 UPDATE %[1]s.processing_billing_runs SET status='reversed',paid_at=now() WHERE id=7111;
 INSERT INTO %[1]s.processing_billing_runs(id,customer_id,template_id,template_version_id,settlement_batch_id,total_amount,run_kind,source_billing_run_id) VALUES(7112,7430,7100,7100,7122,-1632,'reversal',7111);
 INSERT INTO %[1]s.customer_settlement_batches(id,customer_id,settlement_no,status,processing_billing_run_id,total_amount) VALUES(7122,7430,'CPR-DRIP','confirmed',7112,-1632);
 INSERT INTO %[1]s.processing_billing_work_orders(billing_run_id,work_order_id,work_order_no,request_no,product_name,run_kind) VALUES(7112,702,'WO-DRIP','PJ-75','挂耳','reversal');
 INSERT INTO %[1]s.processing_billing_line_snapshots(billing_run_id,work_order_id,fee_name,amount,line_kind) VALUES(7112,702,'制袋冲销',-1632,'reversal');`
	if _, err := repo.pool.Exec(ctx, fmt.Sprintf(sql, repo.schema)); err != nil {
		t.Fatal(err)
	}
	stmt, err = reader.ProcessingCharges(ctx, 7430, "PJ-75")
	if err != nil || stmt.NetCents != 6720 || stmt.ReceivedCents != 163200 || len(stmt.Bills) != 3 {
		t.Fatalf("net request after reversal=%+v err=%v", stmt, err)
	}
	summary, err := reader.ProcessingCharges(ctx, 7430, "")
	if err != nil || summary.NetCents != 7220 || summary.ReceivedCents != 163200 || summary.DirectShipCents != 900 || summary.FreightCents != 1800 {
		t.Fatalf("customer summary=%+v err=%v", summary, err)
	}
	// A whole-bill adjustment on a bill belonging to one PJ has no work order
	// on its line. The PJ fee report must still reconcile to its statement.
	sql = `INSERT INTO %[1]s.processing_billing_runs(id,customer_id,template_id,template_version_id,settlement_batch_id,total_amount,run_kind,source_billing_run_id)
 VALUES(7113,7430,7100,7100,7123,-5,'adjustment',7111);
 INSERT INTO %[1]s.customer_settlement_batches(id,customer_id,settlement_no,status,processing_billing_run_id,total_amount)
 VALUES(7123,7430,'CPA-DRIP','confirmed',7113,-5);
 INSERT INTO %[1]s.processing_billing_work_orders(billing_run_id,work_order_id,work_order_no,request_no,product_name,run_kind)
 VALUES(7113,702,'WO-DRIP','PJ-75','挂耳','adjustment');
 INSERT INTO %[1]s.processing_billing_line_snapshots(billing_run_id,work_order_id,fee_name,amount,line_kind)
 VALUES(7113,0,'整单调减',-5,'adjustment');`
	if _, err := repo.pool.Exec(ctx, fmt.Sprintf(sql, repo.schema)); err != nil {
		t.Fatal(err)
	}
	summary, err = reader.ProcessingCharges(ctx, 7430, "PJ-75")
	if err != nil || summary.NetCents != 6220 {
		t.Fatalf("adjusted request: %+v %v", summary, err)
	}
	report, err := repo.ProcessingHistory(ctx, 7430, app.ProcessingHistoryQuery{Section: "fees", Document: "PJ-75", Page: 1, Limit: 10})
	if err != nil || report.Total != 4 {
		t.Fatalf("adjusted PJ fees: %+v %v", report, err)
	}

}

func TestOrderOpensOnlyItsCustomersLinkedProcessingRequests(t *testing.T) {
	repo := processingRequestMoneyFixture(t)
	for _, tc := range []struct {
		customer, order int64
		want            int
	}{{7430, 7430, 1}, {7431, 7430, 0}, {7430, 999, 0}} {
		refs, err := repo.ProcessingSourcesForOrder(context.Background(), tc.customer, tc.order)
		if err != nil || len(refs) != tc.want {
			t.Fatalf("%+v: refs=%+v err=%v", tc, refs, err)
		}
		if tc.want == 1 && (refs[0].ID != 75 || refs[0].RequestNo != "PJ-75") {
			t.Fatalf("wrong source %+v", refs[0])
		}
	}
}

func TestSavedProcessingRequestNumberResolvesWithinCustomer(t *testing.T) {
	repo := processingRequestMoneyFixture(t)
	for _, c := range []int64{7430, 9999} {
		refs, err := repo.ProcessingRequestWithNumber(context.Background(), c, "PJ-75")
		if err != nil || (c == 7430 && (len(refs) != 1 || refs[0].ID != 75)) || (c != 7430 && len(refs) != 0) {
			t.Fatalf("customer %d: refs=%+v, err=%v", c, refs, err)
		}
	}
}

func TestProcessingRequestPageContainsEarlierCustomerRequests(t *testing.T) {
	repo := processingRequestMoneyFixture(t)
	ctx := context.Background()
	_, err := repo.pool.Exec(ctx, fmt.Sprintf("INSERT INTO %s.processing_job_requests(id,customer_id,request_no,idempotency_key) SELECT 8000+n,7430,'PJ-HISTORY-'||n,'PG-'||n FROM generate_series(1,32) n", repo.schema))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := repo.ListProcessingRequestPage(ctx, 7430, 31, 30)
	if err != nil || len(rows) != 3 || rows[2].RequestNo != "PJ-75" {
		t.Fatalf("earlier rows=%d err=%v", len(rows), err)
	}
	other, err := repo.ListProcessingRequestPage(ctx, 9999, 31, 0)
	if err != nil || len(other) != 0 {
		t.Fatalf("other customer page=%d err=%v", len(other), err)
	}
}
