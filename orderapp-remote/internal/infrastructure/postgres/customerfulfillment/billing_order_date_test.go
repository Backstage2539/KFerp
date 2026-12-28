package customerfulfillment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/xuri/excelize/v2"
	app "orderapp/internal/application/customerfulfillment"
	fulfillmenthttp "orderapp/internal/interfaces/http/customerfulfillment"
)

// An order entered in November was corrected to December 9. Both the
// service fee and the carrier bill arrived later, on December 28.
func seedBillingOrderDates(t *testing.T) *Repository {
	t.Helper()
	pool, s := newCustomerFulfillmentTestDB(t)
	_, err := pool.Exec(context.Background(), fmt.Sprintf(`
 INSERT INTO %[1]s.customers(id,name) VALUES(840,'出账日期甲'),(841,'出账日期乙');
 INSERT INTO %[1]s.customer_service_capabilities(customer_id,capability_code,enabled) VALUES(840,'settlement',true);
 INSERT INTO %[1]s.orders(id,order_no,customer_id,document_date,order_date,grand_total) VALUES
 (360,'SO-20261129-000360',840,'2026-11-29','2026-12-09',0),
 (361,'SO-OTHER',841,'2026-11-28','2026-11-28',0),
 (362,'SO-NOV',840,'2026-12-01','2026-11-28',12);
 INSERT INTO %[1]s.freight_actual_shipments(id,carrier_id,order_id,customer_id,tracking_no)
 VALUES(110,1,360,840,'SF-360'),(111,1,361,841,'SF-OTHER'),(112,1,362,840,'SF-362');
 INSERT INTO %[1]s.freight_actual_entries(id,shipment_id,request_key,actual_cents,target_cents,delta_cents,previous_actual_cents,previous_billed_cents,reason,created_by)
 VALUES(120,110,'date1',1630,1630,1630,0,0,'test','test'),(121,111,'date2',400,400,400,0,0,'test','test'),(122,112,'date3',900,900,900,0,0,'test','test');
 INSERT INTO %[1]s.customer_fee_items(id,customer_id,source_type,source_id,fee_type,amount,occurred_at,status,note) VALUES
 (101,840,'freight_actual',120,'shipping',16.30,'2026-12-28 10:00:00+08','unsettled','运费'),
 (102,840,'order',360,'direct_ship_service',2,'2026-12-28 10:00:00+08','unsettled','代发服务费'),
 (103,840,'direct_ship_order',362,'direct_ship_service',3,'2026-12-28 10:00:00+08','unsettled','历史代发'),
 (104,840,'freight_actual',121,'shipping',4,'2026-12-27 16:01:00+00','unsettled','关联不可用'),
 (105,840,'manual',360,'storage',5,'2026-12-27 16:05:00+00','unsettled','独立仓储费'),
 (106,840,'freight_actual',122,'shipping',9,'2026-12-28 10:00:00+08','unsettled','跨月运费');
 `, s))
	if err != nil {
		t.Fatal(err)
	}
	return NewRepository(pool, s)
}

func TestBillingOrderDateFilterAndDraft(t *testing.T) {
	r := seedBillingOrderDates(t)
	ctx := context.Background()
	for _, tc := range []struct {
		date string
		ids  map[int64]bool
	}{
		{"2026-12-09", map[int64]bool{101: true, 102: true}},
		{"2026-11-28", map[int64]bool{103: true, 106: true, 362: true}},
		{"2026-12-28", map[int64]bool{104: true, 105: true}},
	} {
		rows, err := r.ListUnbilledCharges(ctx, app.BillingQuery{CustomerID: 840, DateFrom: tc.date, DateTo: tc.date, Page: 1, Limit: 50})
		if err != nil {
			t.Fatal(err)
		}
		if rows.Total != len(tc.ids) || len(rows.Rows) != len(tc.ids) {
			t.Errorf("%s: got %d, want %d", tc.date, rows.Total, len(tc.ids))
		}
		for _, row := range rows.Rows {
			if row.OccurredAt != tc.date || !tc.ids[row.SourceID] {
				t.Errorf("date %s included source %d on %s", tc.date, row.SourceID, row.OccurredAt)
			}
			if row.SourceID == 104 && row.SourceNo != "" {
				t.Error("unrelated customer waybill exposed")
			}
			delete(tc.ids, row.SourceID)
		}
	}
	page, err := r.ListUnbilledCharges(ctx, app.BillingQuery{CustomerID: 840, FeeType: "shipping", Page: 2, Limit: 1})
	if err != nil || len(page.Rows) != 1 || page.Rows[0].SourceNo != "SF-360" {
		t.Errorf("order date sort before paging: %+v %v", page, err)
	}
	draft, err := r.CreateSettlement(ctx, app.CreateSettlementCommand{CustomerID: 840, PeriodFrom: "2026-12-09", PeriodTo: "2026-12-09", ChargeTypes: []string{"shipping", "direct_ship_service"}, CreatedBy: "test"})
	if err != nil || len(draft.Lines) != 2 || draft.TotalAmountCents != 1830 {
		t.Fatalf("draft size %d total %d err %v", len(draft.Lines), draft.TotalAmountCents, err)
	}
	for _, line := range draft.Lines {
		if line.OccurredAt != "2026-12-09" {
			t.Errorf("draft date %s", line.OccurredAt)
		}
	}
}

func TestBillingOrderDateHTTPPreviewIssueAndHistory(t *testing.T) {
	r := seedBillingOrderDates(t)
	ctx := context.Background()
	e := echo.New()
	fulfillmenthttp.RegisterRoutes(e, fulfillmenthttp.Dependencies{CustomerFulfillment: app.NewService(r)})
	request := func(path string, body any, version string, status int) *httptest.ResponseRecorder {
		t.Helper()
		method := http.MethodGet
		if body != nil {
			method = http.MethodPost
		}
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, "/api/customer-fulfillment/840/"+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if version != "" {
			req.Header.Set("If-Match", version)
		}
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s got %d want %d: %.160q", path, rec.Code, status, rec.Body.String())
		}
		return rec
	}
	var page app.BillingPage
	if err := json.Unmarshal(request("billing/unbilled?date_from=2026-12-09&date_to=2026-12-09", nil, "", 200).Body.Bytes(), &page); err != nil || page.Total != 2 {
		t.Errorf("unbilled total %d: %v", page.Total, err)
	}
	cmd := app.BillingPreviewCommand{Sources: []app.BillingSource{
		{ChargeType: "shipping", SourceType: "customer_fee_item", SourceID: 101},
		{ChargeType: "direct_ship_service", SourceType: "customer_fee_item", SourceID: 102},
		{ChargeType: "shipping", SourceType: "customer_fee_item", SourceID: 106},
	}}
	preview := func(date string) app.BillingPreview {
		t.Helper()
		var p app.BillingPreview
		if err := json.Unmarshal(request("settlements/preview", cmd, "", 200).Body.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		if p.PeriodFrom != "2026-11-28" || p.PeriodTo != date || len(p.Lines) != 3 || p.TotalAmountCents != 2730 || p.Lines[0].OccurredAt != date || p.Lines[1].OccurredAt != date || p.Lines[2].OccurredAt != "2026-11-28" || p.Lines[0].SourceNo != "SF-360" {
			t.Errorf("preview range %s to %s, total %d", p.PeriodFrom, p.PeriodTo, p.TotalAmountCents)
		}
		return p
	}
	change := func(date string) {
		t.Helper()
		if _, err := r.pool.Exec(ctx, fmt.Sprintf("UPDATE %s.orders SET order_date=$1 WHERE id=360", r.schema), date); err != nil {
			t.Fatal(err)
		}
	}
	p := preview("2026-12-09")
	issue := app.IssueBillingCommand{BillingPreviewCommand: cmd, PreviewVersion: p.PreviewVersion, IdempotencyKey: "date-840"}
	change("2026-12-10")
	request("settlements/preview.xlsx", cmd, p.PreviewVersion, 409)
	request("settlements/issue", issue, "", 409)
	p = preview("2026-12-10")
	issue.PreviewVersion = p.PreviewVersion
	x, err := excelize.OpenReader(request("settlements/preview.xlsx", cmd, p.PreviewVersion, 200).Body)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	if v, err := x.GetCellValue("费用明细", "B9"); err != nil || v != "2026-12-10" {
		t.Fatalf("excel preview date %q: %v", v, err)
	}
	var bill app.BillingBill
	if err = json.Unmarshal(request("settlements/issue", issue, "", 200).Body.Bytes(), &bill); err != nil {
		t.Fatal(err)
	}
	change("2026-12-11")
	path := fmt.Sprintf("billing/bills/%d", bill.BatchID)
	var history app.BillingBill
	if err = json.Unmarshal(request(path, nil, "", 200).Body.Bytes(), &history); err != nil {
		t.Fatal(err)
	}
	if history.PeriodFrom != "2026-11-28" || history.PeriodTo != "2026-12-10" || len(history.Lines) != 3 || history.TotalAmountCents != 2730 {
		t.Fatalf("history %+v", history.SettlementResult)
	}
	for _, l := range history.Lines {
		if l.SourceID != 106 && l.OccurredAt != "2026-12-10" {
			t.Fatalf("historic date changed: %s", l.OccurredAt)
		}
	}
	var unchanged int
	if err = r.pool.QueryRow(ctx, fmt.Sprintf("SELECT count(*) FROM %s.customer_fee_items WHERE id IN (101,102,106) AND (occurred_at AT TIME ZONE 'Asia/Shanghai')::date='2026-12-28'", r.schema)).Scan(&unchanged); err != nil || unchanged != 3 {
		t.Fatalf("source dates modified %d: %v", unchanged, err)
	}
}

func TestBillingOrderDateFallbackWithoutFreightTables(t *testing.T) {
	r := seedBillingOrderDates(t)
	ctx := context.Background()
	// Simulate an older installation within this test's isolated schema.
	if _, err := r.pool.Exec(ctx, fmt.Sprintf(`ALTER TABLE %[1]s.freight_actual_entries RENAME TO historical_freight_entries;
 UPDATE %[1]s.orders SET order_date=NULL WHERE id=362`, r.schema)); err != nil {
		t.Fatal(err)
	}
	p, err := r.ListUnbilledCharges(ctx, app.BillingQuery{CustomerID: 840, DateFrom: "2026-12-28", DateTo: "2026-12-28", Page: 1, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	// The direct fee with a dated order still belongs to Dec 9. The old
	// service fee without an order date and unlinked freight keep Dec 28.
	if p.Total != 5 {
		t.Fatalf("fallback sources: got %d, want 5", p.Total)
	}
	for _, row := range p.Rows {
		if row.SourceID == 102 || row.OccurredAt != "2026-12-28" {
			t.Fatalf("wrong fallback date: %d %s", row.SourceID, row.OccurredAt)
		}
	}
}
