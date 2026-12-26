package customerportal

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	fulfillment "orderapp/internal/application/customerfulfillment"
	salesapp "orderapp/internal/application/sales"
)

func reviewRequest(e *echo.Echo, method, url, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer token")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

type reviewSales struct{ *miniEmployeeStatusSalesFake }

func (s reviewSales) SaveOrder(ctx context.Context, cmd salesapp.SaveOrderCommand) (salesapp.SaveOrderResult, error) {
	result, err := s.miniEmployeeSalesFake.SaveOrder(ctx, cmd)
	if cmd.SubmitCorrection {
		result.CorrectionID = 72
	}
	return result, err
}

func TestMiniEmployeeFinanceReviewGate(t *testing.T) {
	s := reviewSales{miniEmployeeStatusFixture()}
	s.editability.CanEdit = true
	form, _ := (&miniEmployeeSalesFake{}).formFixture(42)
	form.EditData.EditRevision = "r1"
	form.EditData.PaymentVoucherAssetID = 555
	form.EditData.PayStatusID = 2
	form.EditData.PaymentMethod = "微信支付"
	form.EditData.FinanceReview = &salesapp.OrderFinanceState{Status: "pending"}
	s.orderFormResult = &form
	s.listResult.Rows[0].PaidAmount = "106.00"
	portal := employeePortalService()
	portal.me.Permissions = append(portal.me.Permissions, "orders.resolve")
	cancel := &employeeCancelRecorder{}
	e := echo.New()
	registerMiniEmployeeAPI(e, portal, s, Dependencies{EmployeeOrderCancellation: cancel})
	const url = "/api/mini/employee/orders/42"
	const update = `{"edit_revision":"r1","customer_id":8,"order_date":"2026-12-26","notes":"改价格","items":[{"product_id":551,"qty":2,"price_override":true,"unit_price":50,"bean_list_publication_id":901,"bean_list_version_no":"V9.1","price_source_json":"{\"publication_id\":901,\"list_type\":\"commercial\"}"}]}`
	correction := `{"submit_correction":true,` + update[1:]
	rec := reviewRequest(e, "GET", url, "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"finance_review":{"status":"pending"`) || strings.Contains(rec.Body.String(), `"paid_amount":"106.00"`) {
		t.Fatalf("pending detail %d %s", rec.Code, rec.Body.String())
	}
	rec = reviewRequest(e, "PUT", url, update)
	if rec.Code != 200 || s.save.SubmitCorrection || s.save.PaymentVoucherAssetID != 555 || s.save.PaymentGoodsAmount != 0 || s.save.PaymentShippingAmount != 0 {
		t.Fatalf("pending save %d %s %+v", rec.Code, rec.Body.String(), s.save)
	}
	amount := int64(10000)
	form.EditData.FinanceReview = &salesapp.OrderFinanceState{Status: "confirmed", ActualCents: &amount, ConfirmedBy: "internal-actor"}
	rec = reviewRequest(e, "GET", url, "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"actual_cents":10000`) || strings.Contains(rec.Body.String(), "internal-actor") || !strings.Contains(rec.Body.String(), `"can_update_status":false`) || !strings.Contains(rec.Body.String(), `"can_cancel":false`) || !strings.Contains(rec.Body.String(), `"can_edit":true`) {
		t.Fatalf("confirmed detail %d %s", rec.Code, rec.Body.String())
	}
	rec = reviewRequest(e, "PUT", url, update)
	if rec.Code != 409 || !strings.Contains(rec.Body.String(), "finance_correction_required") || s.saveCalls != 1 {
		t.Fatalf("stale draft %d %s", rec.Code, rec.Body.String())
	}
	rec = reviewRequest(e, "PUT", url+"/status", `{"edit_revision":"r1","pay_status_id":1,"ship_status_id":2}`)
	if rec.Code != 409 || s.statusCalls != 0 {
		t.Fatalf("status bypass %d %s", rec.Code, rec.Body.String())
	}
	rec = reviewRequest(e, "POST", url+"/cancel", `{"reason":"entry_error"}`)
	if rec.Code != 409 || cancel.id != 0 {
		t.Fatalf("cancel bypass %d %s", rec.Code, rec.Body.String())
	}
	rec = reviewRequest(e, "PUT", url, correction)
	if rec.Code != 200 || s.saveCalls != 2 || !s.save.SubmitCorrection || !strings.Contains(rec.Body.String(), `"correction_id":72`) {
		t.Fatalf("correction %d %s", rec.Code, rec.Body.String())
	}
	form.EditData.FinanceReview.Status = "closed"
	form.EditData.FinanceReview.CorrectionID = 72
	rec = reviewRequest(e, "PUT", url, correction)
	if rec.Code != 409 || s.saveCalls != 2 {
		t.Fatalf("duplicate %d %s", rec.Code, rec.Body.String())
	}
	form.EditData.FinanceReview.CorrectionID = 0
	form.EditData.FinanceReview.Adjusted = true
	rec = reviewRequest(e, "GET", url, "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "\"can_edit\":false") || !strings.Contains(rec.Body.String(), "已调整") {
		t.Fatalf("adjusted %d %s", rec.Code, rec.Body.String())
	}
	rec = reviewRequest(e, "PUT", url, correction)
	if rec.Code != 409 || s.saveCalls != 2 {
		t.Fatalf("adjusted duplicate %d %s", rec.Code, rec.Body.String())
	}

	// The transaction may see confirmation after OrderForm returned a draft.
	form.EditData.FinanceReview = &salesapp.OrderFinanceState{Status: "pending"}
	s.saveError = salesapp.NewOrderEditConflictError("财务已完成对账，请提交财务更正")
	rec = reviewRequest(e, "PUT", url, update)
	if rec.Code != 409 || !strings.Contains(rec.Body.String(), "finance_correction_required") || s.saveCalls != 3 {
		t.Fatalf("transaction race %d %s", rec.Code, rec.Body.String())
	}
	rec = reviewRequest(e, "PUT", url, correction)
	if rec.Code != 409 || s.saveCalls != 3 {
		t.Fatalf("unexpected correction on editable order %d %s", rec.Code, rec.Body.String())
	}
}

func TestMiniEmployeeFinanceReviewSwitchCustomerReprices(t *testing.T) {
	s := miniEmployeeStatusFixture()
	form, _ := (&miniEmployeeSalesFake{}).formFixture(42)
	form.EditData.EditRevision = "r1"
	form.EditData.ResponsibleID = 5
	form.EditData.FinanceReview = &salesapp.OrderFinanceState{Status: "pending"}
	form.EditData.BeanListPublicationID = 901
	form.EditData.Items = []salesapp.OrderEditItem{{ItemID: 71, ProductID: 551, CustomerItemCodeSnapshot: "old-customer-code"}}
	form.Customers = append(form.Customers, salesapp.CustomerOption{ID: 9, Name: "客户 B", ResponsibleEmployeeID: 7})
	form.BeanListVersionOptions[0].CustomerID = 9
	form.BeanListVersionOptions[0].ID = 902
	price := &form.Products[0].Tiers[0]
	price.PublicationID = 902
	price.PriceSourceJSON = `{"publication_id":902,"list_type":"commercial"}`
	s.orderFormResult = &form
	e := echoForMiniStatus(s)
	const body = `{"edit_revision":"r1","customer_id":9,"order_date":"2026-12-25","items":[{"item_id":71,"product_id":551,"qty":1,"spec_g":227,"bean_list_publication_id":902,"bean_list_version_no":"V9.1","price_source_json":"{\"publication_id\":902,\"list_type\":\"commercial\"}"}]}`
	rec := reviewRequest(e, "PUT", "/api/mini/employee/orders/42", body)
	if rec.Code != 200 || s.save.CustomerID != 9 || s.save.PreserveResponsibleSnapshot || s.save.ResponsibleID == 5 || s.save.BeanListPublicationID == 901 || len(s.save.Items) != 1 || s.save.Items[0].CustomerItemCodeSnapshot != "" || s.save.Items[0].PreserveExistingSnapshot || s.save.Items[0].BeanListPublicationID != 902 {
		t.Fatalf("change %d %s %+v", rec.Code, rec.Body.String(), s.save)
	}
	rec = reviewRequest(e, "PUT", "/api/mini/employee/orders/42", strings.ReplaceAll(body, "902", "901"))
	if rec.Code != 400 || s.saveCalls != 1 {
		t.Fatalf("old table %d %s", rec.Code, rec.Body.String())
	}
	form.EditData.DeliveryMode = "customer_stock"
	form.EditData.DeliveryWarehouseCode = "old-warehouse"
	rec = reviewRequest(e, "PUT", "/api/mini/employee/orders/42", body)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "请为新客户选择留厂仓库") || s.saveCalls != 1 {
		t.Fatalf("retained delivery without target warehouse %d %s", rec.Code, rec.Body.String())
	}
}

type reviewFreight struct {
	*miniCustomerFulfillmentFake
	calls int
}

func (r *reviewFreight) QuoteFulfillmentFees(ctx context.Context, c fulfillment.FulfillmentFeeQuoteCommand) (fulfillment.FulfillmentFeeQuote, error) {
	r.calls++
	return fulfillment.FulfillmentFeeQuote{}, nil
}
func TestMiniEmployeeFreightReviewRequiresOriginalOrderScope(t *testing.T) {
	e := echo.New()
	sales := miniEmployeeStatusFixture()
	f := &reviewFreight{miniCustomerFulfillmentFake: &miniCustomerFulfillmentFake{}}
	registerMiniCustomerFulfillmentAPI(e, employeePortalService(), f, sales, "")
	rec := reviewRequest(e, "POST", "/api/mini/employee/freight-preview", `{"order_id":43,"customer_id":8}`)
	if rec.Code != 404 || f.calls != 0 || sales.listQuery.EmployeeID != 7 || sales.listQuery.Scope != "mine" {
		t.Fatalf("foreign quote %d %s", rec.Code, rec.Body.String())
	}
	rec = reviewRequest(e, "POST", "/api/mini/employee/freight-preview", `{"order_id":42,"customer_id":8}`)
	if rec.Code != 200 || f.calls != 1 {
		t.Fatalf("own quote %d %s", rec.Code, rec.Body.String())
	}
	rec = reviewRequest(e, "POST", "/api/mini/employee/freight-preview", "{\"order_id\":42,\"customer_id\":999}")
	if rec.Code != 400 || f.calls != 1 {
		t.Fatalf("foreign destination customer %d %s", rec.Code, rec.Body.String())
	}
}
