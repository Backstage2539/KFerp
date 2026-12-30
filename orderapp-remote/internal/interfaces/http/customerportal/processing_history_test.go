package customerportal

import (
	"bytes"
	"context"
	"github.com/labstack/echo/v4"
	"net/http"
	"net/http/httptest"
	app "orderapp/internal/application/customerportal"
	"strings"
	"testing"
)

type historyFake struct {
	fakeService
	customer  int64
	query     app.ProcessingHistoryQuery
	sections  []string
	requestNo string
}

func (f *historyFake) ProcessingCharges(_ context.Context, id int64, requestNo string) (app.ProcessingCharges, error) {
	f.customer = id
	f.requestNo = requestNo
	return app.ProcessingCharges{NetCents: 169920}, nil
}

func (f *historyFake) ProcessingHistory(_ context.Context, customer int64, q app.ProcessingHistoryQuery) (app.ProcessingHistoryPage, error) {
	f.customer, f.query = customer, q
	return app.ProcessingHistoryPage{Rows: []app.ProcessingHistoryRow{}}, nil
}
func (f *historyFake) ProcessingHistoryExport(_ context.Context, id int64, q app.ProcessingHistoryQuery, sections []string) ([]app.ProcessingHistoryPage, error) {
	f.customer, f.query, f.sections = id, q, sections
	return []app.ProcessingHistoryPage{{Title: "工单", Columns: []string{"订单"}}}, nil
}
func (f *historyFake) GetProcessingBillForCustomer(_ context.Context, customerID, billID int64) (app.CustomerBillDetail, error) {
	if customerID == 74 && billID == 10 {
		return app.CustomerBillDetail{CustomerBillSummary: app.CustomerBillSummary{ID: 10, SettlementNo: "PB-74", Status: "confirmed", TotalAmount: "18.25", Currency: "CNY"}, Lines: []app.CustomerBillLine{{FeeName: "烘焙费", OperationName: "烘焙", BaseQuantity: "10.00", UnitPrice: "2.00", Manual: true, CalculatedAmount: "20.00", Amount: "18.25"}}}, nil
	}
	return app.CustomerBillDetail{}, app.ErrCustomerBillNotFound
}
func TestProcessingHistoryCustomerScopeAndExportCapabilities(t *testing.T) {
	f := &historyFake{fakeService: fakeService{me: app.CurrentContext{MiniUserID: 1, CurrentCustomerID: 74, Capabilities: []app.Capability{{Code: "processing", Enabled: true}}}}}
	e := echo.New()
	RegisterRoutes(e, Dependencies{CustomerPortal: f})
	call := func(path string) int {
		req := httptest.NewRequest(http.MethodGet, "/api/mini/processing-history/"+path, nil)
		req.Header.Set("Authorization", "Bearer token")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec.Code
	}
	if got := call("production?customer_id=999&page=3&product=挂耳&document=WO10&status=running&date_from=2026-11-01"); got != 200 || f.customer != 74 || f.query.Page != 3 || f.query.Document != "WO10" {
		t.Fatalf("scope/list status=%d customer=%d query=%+v", got, f.customer, f.query)
	}
	if got := call("expected?include_shipping=true"); got != 200 || f.query.IncludeShipping {
		t.Fatalf("未开通代发也带出了订单：%d %+v", got, f.query)
	}
	f.me.Capabilities = append(f.me.Capabilities, app.Capability{Code: app.CapabilityDirectShip, Enabled: true})
	if got := call("expected"); got != 200 || !f.query.IncludeShipping {
		t.Fatalf("有代发权限缺少代发预约：%d %+v", got, f.query)
	}
	if got := call("charges?request_no=PJ-8&customer_id=999"); got != 403 || f.requestNo != "" {
		t.Fatalf("read charges without settlement: %d", got)
	}
	if got := call("fees"); got != 403 {
		t.Fatalf("fees without settlement = %d", got)
	}
	if got := call("bill/10.xlsx"); got != 403 {
		t.Fatalf("bill without settlement = %d", got)
	}
	f.me.Capabilities = append(f.me.Capabilities, app.Capability{Code: "settlement", Enabled: true})
	if got := call("charges?request_no=PJ-8&customer_id=999"); got != 200 || f.requestNo != "PJ-8" || f.customer != 74 {
		t.Fatalf("scoped charges: %d %s %d", got, f.requestNo, f.customer)
	}
	if got := call("production?date_from=2026-11-15&date_to=2026-11-01"); got != 400 {
		t.Fatalf("reverse dates = %d", got)
	}
}

func TestProcessingHistoryDocumentDownloadsUseSnapshotAndAuthorizedSections(t *testing.T) {
	f := &historyFake{fakeService: fakeService{me: app.CurrentContext{MiniUserID: 1, CurrentCustomerID: 74, Capabilities: []app.Capability{{Code: "processing", Enabled: true}, {Code: "settlement", Enabled: true}}}}}
	e := echo.New()
	RegisterRoutes(e, Dependencies{CustomerPortal: f})
	call := func(part string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/mini/processing-history/"+part, nil)
		req.Header.Set("Authorization", "Bearer token")
		r := httptest.NewRecorder()
		e.ServeHTTP(r, req)
		return r
	}
	detail := call("bill/10")
	if detail.Code != 200 || !strings.Contains(detail.Body.String(), `"manual":true`) || !strings.Contains(detail.Body.String(), `"calculated_amount":"20.00"`) || !strings.Contains(detail.Body.String(), `"amount":"18.25"`) || !strings.Contains(detail.Body.String(), `"operation_name":"烘焙"`) {
		t.Fatalf("bill detail %d %s", detail.Code, detail.Body)
	}
	for _, tc := range []struct{ part, header, prefix string }{{"bill/10.pdf", "application/pdf", "%PDF-"}, {"bill/10.xlsx", "application/vnd.openxmlformats", "PK"}, {"report.xlsx?product=生豆&customer_id=75", "application/vnd.openxmlformats", "PK"}} {
		r := call(tc.part)
		if r.Code != 200 || !strings.HasPrefix(r.Header().Get("Content-Type"), tc.header) || !bytes.HasPrefix(r.Body.Bytes(), []byte(tc.prefix)) || r.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("%s response %d %v", tc.part, r.Code, r.Header())
		}
	}
	if f.customer != 74 || f.query.Product != "生豆" || strings.Contains(strings.Join(f.sections, " "), "shipping") {
		t.Fatalf("export scope %v customer=%d filter=%s", f.sections, f.customer, f.query.Product)
	}
	if r := call("bill/75.xlsx"); r.Code != 404 {
		t.Fatal(r.Code)
	}
}
