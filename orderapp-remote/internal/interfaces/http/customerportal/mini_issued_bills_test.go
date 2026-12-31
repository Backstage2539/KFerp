package customerportal

import (
	"context"
	"encoding/json"
	"github.com/labstack/echo/v4"
	"net/http"
	"net/http/httptest"
	fulfillment "orderapp/internal/application/customerfulfillment"
	portal "orderapp/internal/application/customerportal"
	"testing"
)

type issuedBillFake struct {
	*miniCustomerFulfillmentFake
	page       *fulfillment.BillingBillsPage
	query      fulfillment.BillingQuery
	customerID int64
	id         int64
}

func (f *issuedBillFake) ListIssuedBills(_ context.Context, q fulfillment.BillingQuery) (fulfillment.BillingBillsPage, error) {
	f.query = q
	if f.page != nil {
		return *f.page, nil
	}
	return fulfillment.BillingBillsPage{Summary: fulfillment.IssuedBillSummary{UnpaidCount: 2, DueAmountCents: 236610}}, nil
}
func (f *issuedBillFake) GetIssuedBill(_ context.Context, customerID, id int64) (fulfillment.BillingBill, error) {
	f.customerID = customerID
	f.id = id
	if f.page != nil {
		return f.page.Rows[0], nil
	}
	return fulfillment.BillingBill{SettlementResult: fulfillment.SettlementResult{BatchID: id, Lines: []fulfillment.SettlementLineSummary{{ID: 2, OccurredAt: "2026-12-27"}, {ID: 1, OccurredAt: "2026-11-29"}}}}, nil
}
func (f *issuedBillFake) GetBillingPDFSettings(_ context.Context, _, _ int64) (fulfillment.BillingPDFSettings, error) {
	return fulfillment.BillingPDFSettings{}, nil
}
func miniBillRequest(fake *issuedBillFake) func(string) *httptest.ResponseRecorder {
	e := echo.New()
	RegisterRoutes(e, Dependencies{CustomerPortal: fakeService{me: portal.CurrentContext{MiniUserID: 17, CurrentCustomerID: 74, Capabilities: []portal.Capability{{Code: portal.CapabilitySettlement, Enabled: true}}}}, CustomerFulfillment: fake})
	return func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set(echo.HeaderAuthorization, "Bearer token")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}
}

func TestMiniIssuedBillScopesToSessionAndValidatesDates(t *testing.T) {
	fake := &issuedBillFake{miniCustomerFulfillmentFake: &miniCustomerFulfillmentFake{}}
	request := miniBillRequest(fake)
	rec := request("/api/mini/customer-issued-bills?customer_id=999&date_from=2026-11-08&date_to=2026-11-09&status=unpaid&page=2&limit=5")
	if rec.Code != 200 || fake.query.CustomerID != 74 || fake.query.DateFrom != "2026-11-08" || fake.query.DateTo != "2026-11-09" || fake.query.Page != 2 || fake.query.Status != "unpaid" {
		t.Fatalf("response=%d %s query=%+v", rec.Code, rec.Body, fake.query)
	}
	if rec = request("/api/mini/customer-issued-bills/4"); rec.Code != 200 || fake.customerID != 74 || fake.id != 4 {
		t.Fatalf("detail=%d customer=%d id=%d", rec.Code, fake.customerID, fake.id)
	}
	for _, tc := range []struct {
		suffix string
		first  int64
	}{{"", 1}, {"?order_date_sort=desc", 2}} {
		var bill fulfillment.BillingBill
		rec = request("/api/mini/customer-issued-bills/4" + tc.suffix)
		if json.Unmarshal(rec.Body.Bytes(), &bill) != nil || len(bill.Lines) != 2 || bill.Lines[0].ID != tc.first {
			t.Errorf("mini ordering: wanted %d as first line", tc.first)
		}
	}
	if rec = request("/api/mini/customer-issued-bills/4?order_date_sort=bad"); rec.Code != 400 {
		t.Errorf("invalid sort status %d", rec.Code)
	}
	if rec = request("/api/mini/customer-issued-bills?date_from=2026-11-09&date_to=2026-11-08"); rec.Code != 400 {
		t.Fatalf("expected invalid range, got %d", rec.Code)
	}
}

func TestMiniIssuedBillNetTotalsAndStockFreight(t *testing.T) {
	stock := &fulfillment.BillingLineDetail{
		OrderID: 7, OrderNo: "SO-STOCK", FulfillmentMode: "stock", ReceiverAddress: "测试地址",
		Items:      []fulfillment.AccountOrderItem{{Name: "测试豆", Spec: "454g", Quantity: "24", UnitPrice: "43", LineTotal: "1032"}},
		Cargo:      []fulfillment.BillingCargoItem{{Name: "测试豆", Spec: "454g", Quantity: "24", Unit: "袋"}},
		Shipments:  []fulfillment.AccountShipment{{TrackingNo: "TEST001"}},
		ServiceFee: &fulfillment.BillingServiceFee{PackageQty: 24},
	}
	retained := &fulfillment.BillingLineDetail{OrderID: 8, OrderNo: "SO-RETAINED", DeliveryMode: "customer_stock", Items: stock.Items}
	bill := fulfillment.BillingBill{
		SettlementResult: fulfillment.SettlementResult{
			BatchID: 9, SettlementNo: "CBM-TEST", TotalAmountCents: 347130, FeeItems: 4,
			Lines: []fulfillment.SettlementLineSummary{
				{ID: 1, ChargeType: "order_goods", SourceType: "order", SourceID: 7, AmountCents: 103200, AdjustmentCents: 103200, Detail: stock},
				{ID: 2, ChargeType: "shipping", SourceType: "order", SourceID: 7, AmountCents: 2710, DueCents: 2710, Detail: stock, SourceSettlementNo: "CB-A", Description: "原单运费 24袋"},
				{ID: 3, ChargeType: "order_goods", SourceType: "order", SourceID: 8, AmountCents: 103200, DueCents: 103200, Detail: retained},
				{ID: 4, ChargeType: "order_goods", SourceType: "order", SourceID: 9, AmountCents: 138020, DueCents: 138020},
			},
		},
		AdjustmentCents: 103200, DueAmountCents: 243930, MergedBills: []fulfillment.BillingBill{{}},
	}
	page := fulfillment.BillingBillsPage{
		Rows: []fulfillment.BillingBill{bill}, Total: 2, Limit: 1, Page: 1,
		Summary: fulfillment.IssuedBillSummary{Count: 2, UnpaidCount: 1, TotalAmountCents: 349130, ReceivedCents: 2000, DueAmountCents: 243930, AdjustmentCents: 103200},
	}
	request := miniBillRequest(&issuedBillFake{miniCustomerFulfillmentFake: &miniCustomerFulfillmentFake{}, page: &page})
	var listed fulfillment.BillingBillsPage
	rec := request("/api/mini/customer-issued-bills?limit=1")
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &listed) != nil || len(listed.Rows) != 1 {
		t.Fatalf("bad list: %d %s", rec.Code, rec.Body)
	}
	if listed.Summary.TotalAmountCents != 245930 || listed.Summary.AdjustmentCents != 0 || listed.Summary.Count != 2 || listed.Summary.ReceivedCents != 2000 {
		t.Errorf("expected full filtered net amount including paid bill from another page, got %+v", listed.Summary)
	}
	var detail fulfillment.BillingBill
	rec = request("/api/mini/customer-issued-bills/9")
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &detail) != nil {
		t.Fatalf("bad detail: %d %s", rec.Code, rec.Body)
	}
	for _, b := range []fulfillment.BillingBill{listed.Rows[0], detail} {
		if b.TotalAmountCents != 243930 || b.DueAmountCents != 243930 || b.AdjustmentCents != 0 || len(b.MergedBills) > 0 || b.FeeItems != 3 || len(b.Lines) != 3 {
			t.Errorf("bill total %d due %d adjustment %d lines %d", b.TotalAmountCents, b.DueAmountCents, b.AdjustmentCents, len(b.Lines))
			continue
		}
		for _, l := range b.Lines {
			switch l.ID {
			case 2:
				d := l.Detail
				if l.SourceSettlementNo != "" || l.AmountCents != 2710 || l.Description != "运费" || d == nil || d.OrderNo != "SO-STOCK" || d.FulfillmentMode != "stock" || d.ReceiverAddress != "测试地址" || len(d.Items) != 0 || len(d.Shipments) != 0 || d.ServiceFee != nil || len(d.Cargo) != 1 || d.Cargo[0] != (fulfillment.BillingCargoItem{Name: "测试豆", Spec: "454g"}) {
					t.Errorf("bad stock freight: %+v %+v", l, d)
				}
			case 3:
				if l.AmountCents != 103200 || l.Detail == nil || len(l.Detail.Items) != 1 || l.Detail.Items[0].UnitPrice != "43" {
					t.Error("lost valid retained purchase")
				}
			case 4:
			default:
				t.Errorf("unexpected line %d", l.ID)
			}
		}
	}
	if page.Rows[0].TotalAmountCents != 347130 || page.Rows[0].Lines[1].SourceSettlementNo != "CB-A" || stock.Cargo[0].Quantity != "24" || stock.Items[0].UnitPrice != "43" || stock.ServiceFee == nil {
		t.Error("modified source records")
	}
}

func TestMiniIssuedBillPartialCreditAndPaidSummary(t *testing.T) {
	page := fulfillment.BillingBillsPage{Rows: []fulfillment.BillingBill{
		{SettlementResult: fulfillment.SettlementResult{BatchID: 1, TotalAmountCents: 800, FeeItems: 1, Lines: []fulfillment.SettlementLineSummary{
			{ChargeType: "direct_ship_service", AmountCents: 800, AdjustmentCents: 300, ReceivedCents: 200, DueCents: 300, Detail: &fulfillment.BillingLineDetail{AmountCents: 800, FulfillmentMode: "stock", Items: []fulfillment.AccountOrderItem{{Name: "测试豆", Quantity: "3"}}}},
		}}, ReceivedCents: 200, DueAmountCents: 300, AdjustmentCents: 300},
		{SettlementResult: fulfillment.SettlementResult{BatchID: 2, TotalAmountCents: 900, FeeItems: 2}, ReceivedCents: 900},
	}}
	request := miniBillRequest(&issuedBillFake{miniCustomerFulfillmentFake: &miniCustomerFulfillmentFake{}, page: &page})
	rec := request("/api/mini/customer-issued-bills")
	var out fulfillment.BillingBillsPage
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil || len(out.Rows) != 2 || len(out.Rows[0].Lines) != 1 {
		t.Fatalf("bad list: %d %s", rec.Code, rec.Body)
	}
	l := out.Rows[0].Lines[0]
	if out.Rows[0].TotalAmountCents != 500 || l.AmountCents != 500 || l.AdjustmentCents != 0 || l.Detail == nil || l.Detail.AmountCents != 500 || len(l.Detail.Cargo) != 1 || l.Detail.Cargo[0].Name != "测试豆" || len(l.Detail.Items) != 0 {
		t.Errorf("partial credit or historic cargo wrong: %+v %+v", l, l.Detail)
	}
	if out.Rows[1].TotalAmountCents != 900 || out.Rows[1].FeeItems != 2 {
		t.Error("lost paid or summary-only bill")
	}
}
