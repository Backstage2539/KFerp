package customerportal

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	salesapp "orderapp/internal/application/sales"
)

// A customer was reassigned to employee 7. Its order belongs to employee 8.
type historySales struct {
	*miniEmployeeStatusSalesFake
	currentOwner int64
	cardsQuery   salesapp.EmployeeOrderCardsQuery
}

func (s *historySales) EmployeeOrderRow(ctx context.Context, q salesapp.OrderListQuery) (*salesapp.OrderRow, error) {
	s.listQuery = q
	if q.Scope != "mine" || q.EmployeeID != s.currentOwner || !q.IncludeCustomerOrders {
		return nil, nil
	}
	return s.miniEmployeeSalesFake.EmployeeOrderRow(ctx, q)
}

func (s *historySales) ListEmployeeOrderCards(_ context.Context, q salesapp.EmployeeOrderCardsQuery) (salesapp.EmployeeOrderCardsPage, error) {
	s.cardsQuery = q
	return salesapp.EmployeeOrderCardsPage{Rows: []salesapp.EmployeeOrderCard{{ID: 42, CustomerHistoryOnly: true, HasPaymentVoucher: true}}}, nil
}

func historyAPI(t *testing.T) (*historySales, *employeeCancelRecorder, func(string, string) *httptest.ResponseRecorder) {
	t.Helper()
	s := &historySales{miniEmployeeStatusSalesFake: miniEmployeeStatusFixture(), currentOwner: 7}
	s.editability = salesapp.OrderEditability{CanEdit: true}
	s.listResult.Rows[0] = salesapp.OrderRow{ID: 42, OrderNo: "SO-42", CustomerID: 8, ResponsibleType: "employee", ResponsibleID: 8, ResponsibleName: "原负责人", CustomerHistoryOnly: true, HasPaymentVoucher: true, InvoiceFilename: "private.pdf", InvoiceFileURL: "/private.pdf"}
	ed := s.orderFormResult.EditData
	ed.PaymentVoucherAssetID = 19
	ed.PaymentVoucher = &salesapp.SalesOrderAsset{ID: 19, Filename: "private.jpg", Kind: "payment_voucher"}
	portal := employeePortalService()
	portal.me.Permissions = append(portal.me.Permissions, "orders.resolve")
	e := echo.New()
	cancel := &employeeCancelRecorder{}
	registerMiniEmployeeAPI(e, portal, s, Dependencies{EmployeeOrderCancellation: cancel})
	registerMiniEmployeePaymentVoucherAPI(e, portal, s, t.TempDir())
	return s, cancel, func(method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/mini/employee/orders"+path, nil)
		req.Header.Set("Authorization", "Bearer token")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}
}

func TestMiniEmployeeCustomerHistoryLists(t *testing.T) {
	for _, lightweight := range []string{"0", "1"} {
		t.Run(lightweight, func(t *testing.T) {
			s, _, request := historyAPI(t)
			rec := request(http.MethodGet, "?lightweight="+lightweight+"&scope=all&employee_id=8&q=SO-42")
			if lightweight == "1" {
				if q := s.cardsQuery; !q.IncludeCustomerOrders || q.Scope != "mine" || q.EmployeeID != 7 || q.Q != "SO-42" {
					t.Fatalf("card scope %+v", q)
				}
			} else if q := s.listQuery; !q.IncludeCustomerOrders || q.Scope != "mine" || q.EmployeeID != 7 || q.Q != "SO-42" {
				t.Fatalf("order scope %+v", q)
			}
			body := rec.Body.String()
			if rec.Code != 200 || !strings.Contains(body, `"customer_history_only":true`) || strings.Contains(body, "private.pdf") || strings.Contains(body, `"has_payment_voucher":true`) {
				t.Fatalf("read-only list: %d %s", rec.Code, body)
			}
		})
	}
}

func TestMiniEmployeeCustomerHistoryDetailReadOnly(t *testing.T) {
	s, _, request := historyAPI(t)
	rec := request(http.MethodGet, "/42")
	var body miniEmployeeOrderDetailResponse
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.Order.ResponsibleID != 8 || body.Order.ResponsibleName != "原负责人" || !strings.Contains(rec.Body.String(), `"customer_history_only":true`) {
		t.Fatalf("expected original owner in read-only detail, got %d %s", rec.Code, rec.Body.String())
	}
	if body.CanCancel || body.CanEdit || body.CanUpdateStatus || body.CanUpdateShipStatus || !strings.Contains(body.EditBlockReason, "只读") || !strings.Contains(body.StatusUpdateBlockReason, "只读") || s.editabilityCalls != 0 || s.documentListCalls != 0 || body.Order.PaymentVoucherAssetID != 0 || body.Order.PaymentVoucher != nil || strings.Contains(rec.Body.String(), "private.") {
		t.Fatalf("exposed actions or files: %s", rec.Body.String())
	}
	s.currentOwner = 10
	if rec = request(http.MethodGet, "/42"); rec.Code != 404 || s.detailFormCalls != 1 {
		t.Fatalf("reassignment did not revoke access: %d", rec.Code)
	}
}

func TestMiniEmployeeCustomerHistoryRejectsChangedCustomer(t *testing.T) {
	s, _, request := historyAPI(t)
	s.orderFormResult.EditData.CustomerID = 13
	if rec := request(http.MethodGet, "/42"); rec.Code != 404 || s.detailFormCalls != 1 || s.documentListCalls != 0 {
		t.Fatalf("customer changed between reads: %d %s", rec.Code, rec.Body.String())
	}
}

func TestMiniEmployeeCustomerHistoryDoesNotGrantOtherActions(t *testing.T) {
	s, cancel, request := historyAPI(t)
	for _, target := range []string{"PUT /42", "PUT /42/status", "POST /42/cancel", "GET /42/copy-details", "GET /42/payment-voucher", "POST /42/payment-voucher", "GET /42/documents/sales-order.pdf", "POST /42/documents/delivery-note.png"} {
		method, path, _ := strings.Cut(target, " ")
		rec := request(method, path+"?include_customer_orders=1&scope=all&employee_id=8")
		if rec.Code != 404 || s.listQuery.IncludeCustomerOrders || s.listQuery.Scope != "mine" || s.listQuery.EmployeeID != 7 || s.listQuery.OrderID != 42 {
			t.Errorf("%s: %d scope=%+v", target, rec.Code, s.listQuery)
		}
	}
	if s.detailFormCalls+s.orderFormCalls+s.saveCalls+s.statusCalls+s.documentLoadCalls+s.generateCalls != 0 || cancel.id != 0 {
		t.Fatal("history read leaked into file or order operations")
	}
}

// Released clients filter the list of payment options on reconciled orders.
func TestMiniEmployeeCustomerHistoryReconciledOrderHasEmptyOptions(t *testing.T) {
	s, _, request := historyAPI(t)
	actual := int64(1500)
	s.orderFormResult.EditData.FinanceReview = &salesapp.OrderFinanceState{Status: "confirmed", ActualCents: &actual, ConfirmedBy: "test"}
	rec := request(http.MethodGet, "/42?include_documents=false")
	var body miniEmployeeOrderDetailResponse
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.Order.FinanceReview == nil || body.Order.FinanceReview.ConfirmedBy != "" || body.Order.PaidAmount != "15.00" {
		t.Fatalf("missing or invalid review: %d %s", rec.Code, rec.Body.String())
	}
	if p, h := body.StatusOptions.PayStatuses, body.StatusOptions.ShipStatuses; p == nil || h == nil || len(p)+len(h) != 0 {
		t.Errorf("expected empty arrays for history order, got %#v", body.StatusOptions)
	}
}
