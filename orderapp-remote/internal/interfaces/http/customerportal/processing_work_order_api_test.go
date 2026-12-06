package customerportal

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	customerportalapp "orderapp/internal/application/customerportal"

	"github.com/labstack/echo/v4"
)

func TestMiniProcessingPreviewAndRequestReadAPIsUseMultiTargetContract(t *testing.T) {
	var cmd customerportalapp.CreateProcessingRequestCommand
	row := customerportalapp.ProcessingRequest{
		ID: 9, RequestNo: "PJ-0000000009", Status: "awaiting_schedule",
		Items: []customerportalapp.ProcessingRequestItem{{ID: 10, ProductID: 101, ProductName: "目标一", SpecG: 227, Qty: 3}},
	}
	e := echo.New()
	RegisterRoutes(e, Dependencies{CustomerPortal: fakeService{
		processing:     row,
		processingRows: []customerportalapp.ProcessingRequest{row},
		processingPreview: customerportalapp.ProcessingRequestPreview{
			CanSubmit: true,
			Items:     []customerportalapp.ProcessingRequestItem{{ProductID: 101, SpecG: 227, Qty: 3, BomVersionID: 7}},
		},
		processingCmd: &cmd,
	}})

	previewReq := httptest.NewRequest(http.MethodPost, "/api/mini/processing-requests/preview", strings.NewReader(`{"items":[{"product_id":101,"spec_g":227,"qty":3},{"product_id":102,"spec_g":454,"qty":2}]}`))
	previewReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	previewReq.Header.Set(echo.HeaderAuthorization, "Bearer mini-token")
	previewRec := httptest.NewRecorder()
	e.ServeHTTP(previewRec, previewReq)
	if previewRec.Code != http.StatusOK || !strings.Contains(previewRec.Body.String(), `"can_submit":true`) || !strings.Contains(previewRec.Body.String(), `"bom_version_id":7`) {
		t.Fatalf("preview status=%d body=%s", previewRec.Code, previewRec.Body.String())
	}
	if len(cmd.Items) != 2 || cmd.InputMaterialID != 0 || cmd.InputQtyG != 0 {
		t.Fatalf("preview command=%+v, want only target items", cmd)
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/mini/processing-requests", nil)
	listReq.Header.Set(echo.HeaderAuthorization, "Bearer mini-token")
	listRec := httptest.NewRecorder()
	e.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), `"rows"`) || !strings.Contains(listRec.Body.String(), `"PJ-0000000009"`) {
		t.Fatalf("list status=%d body=%s", listRec.Code, listRec.Body.String())
	}

	detailReq := httptest.NewRequest(http.MethodGet, "/api/mini/processing-requests/9", nil)
	detailReq.Header.Set(echo.HeaderAuthorization, "Bearer mini-token")
	detailRec := httptest.NewRecorder()
	e.ServeHTTP(detailRec, detailReq)
	if detailRec.Code != http.StatusOK || !strings.Contains(detailRec.Body.String(), `"request"`) || !strings.Contains(detailRec.Body.String(), `"目标一"`) {
		t.Fatalf("detail status=%d body=%s", detailRec.Code, detailRec.Body.String())
	}
}

func TestMiniProcessingBOMSpecIdentityBindsPreviewSubmitAndReadback(t *testing.T) {
	var cmd customerportalapp.CreateProcessingRequestCommand
	item := customerportalapp.ProcessingRequestItem{
		ID: 10, LineNo: 1, ProductID: 101, ParentProductID: 101,
		BomSpecID: 501, BomVariantID: 601, ProductName: "袋装商品", SpecName: "227g袋",
		InventoryUnit: "袋", Qty: 2, BomVersionID: 7,
	}
	row := customerportalapp.ProcessingRequest{
		ID: 9, RequestNo: "PJ-0000000009", Status: "awaiting_schedule", Items: []customerportalapp.ProcessingRequestItem{item},
	}
	e := echo.New()
	RegisterRoutes(e, Dependencies{CustomerPortal: fakeService{
		processing: row, processingRows: []customerportalapp.ProcessingRequest{row},
		processingPreview: customerportalapp.ProcessingRequestPreview{CanSubmit: true, Items: []customerportalapp.ProcessingRequestItem{item}},
		processingCmd:     &cmd,
	}})
	payload := `{"items":[{"product_id":101,"bom_spec_id":501,"bom_variant_id":601,"qty":2}],"note":"规格代加工"}`

	previewReq := httptest.NewRequest(http.MethodPost, "/api/mini/processing-requests/preview", strings.NewReader(payload))
	previewReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	previewReq.Header.Set(echo.HeaderAuthorization, "Bearer mini-token")
	previewRec := httptest.NewRecorder()
	e.ServeHTTP(previewRec, previewReq)
	if previewRec.Code != http.StatusOK || !strings.Contains(previewRec.Body.String(), `"bom_spec_id":501`) || !strings.Contains(previewRec.Body.String(), `"inventory_unit":"袋"`) {
		t.Fatalf("preview status=%d body=%s", previewRec.Code, previewRec.Body.String())
	}
	if len(cmd.Items) != 1 || cmd.Items[0].ProductID != 101 || cmd.Items[0].BomSpecID != 501 || cmd.Items[0].BomVariantID != 601 || cmd.Items[0].SpecG != 0 || cmd.Items[0].Qty != 2 {
		t.Fatalf("preview command=%+v", cmd)
	}

	submitReq := httptest.NewRequest(http.MethodPost, "/api/mini/processing-requests", strings.NewReader(payload))
	submitReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	submitReq.Header.Set(echo.HeaderAuthorization, "Bearer mini-token")
	submitRec := httptest.NewRecorder()
	e.ServeHTTP(submitRec, submitReq)
	if submitRec.Code != http.StatusOK || !strings.Contains(submitRec.Body.String(), `"bom_variant_id":601`) {
		t.Fatalf("submit status=%d body=%s", submitRec.Code, submitRec.Body.String())
	}
	if len(cmd.Items) != 1 || cmd.Items[0].BomSpecID != 501 || cmd.Items[0].BomVariantID != 601 || cmd.Note != "规格代加工" {
		t.Fatalf("submit command=%+v", cmd)
	}

	for _, endpoint := range []string{"/api/mini/processing-requests", "/api/mini/processing-requests/9"} {
		req := httptest.NewRequest(http.MethodGet, endpoint, nil)
		req.Header.Set(echo.HeaderAuthorization, "Bearer mini-token")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"product_id":101`) || !strings.Contains(rec.Body.String(), `"bom_spec_id":501`) || !strings.Contains(rec.Body.String(), `"bom_variant_id":601`) || !strings.Contains(rec.Body.String(), `"inventory_unit":"袋"`) {
			t.Fatalf("readback %s status=%d body=%s", endpoint, rec.Code, rec.Body.String())
		}
	}
}

func TestMiniProcessingRequestDetailReturnsNotFoundForAnotherCustomerOrMissingRequest(t *testing.T) {
	e := echo.New()
	RegisterRoutes(e, Dependencies{CustomerPortal: fakeService{err: fmt.Errorf("processing request not found")}})
	req := httptest.NewRequest(http.MethodGet, "/api/mini/processing-requests/99", nil)
	req.Header.Set(echo.HeaderAuthorization, "Bearer mini-token")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestMiniProcessingSubmitReturnsConflictWithLatestPreviewWhenInventoryChanged(t *testing.T) {
	preview := customerportalapp.ProcessingRequestPreview{
		CanSubmit: false,
		Materials: []customerportalapp.ProcessingMaterialPreview{{MaterialID: 7, RequiredG: 1000, AvailableG: 500, ShortageG: 500}},
	}
	e := echo.New()
	RegisterRoutes(e, Dependencies{CustomerPortal: fakeService{err: &customerportalapp.ProcessingMaterialsUnavailableError{Preview: preview}}})
	req := httptest.NewRequest(http.MethodPost, "/api/mini/processing-requests", strings.NewReader(`{"items":[{"product_id":101,"spec_g":227,"qty":3}]}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.Header.Set(echo.HeaderAuthorization, "Bearer mini-token")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"shortage_g":500`) || !strings.Contains(rec.Body.String(), `"processing materials unavailable"`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestMiniStockProcessingRejectsUnavailableSourceWithAnActionableMessage(t *testing.T) {
	e := echo.New()
	rec := httptest.NewRecorder()
	ctx := e.NewContext(httptest.NewRequest(http.MethodPost, "/api/mini/processing-requests/preview", nil), rec)
	if err := miniBusinessError(ctx, customerportalapp.ErrProcessingStockRouteUnavailable); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "请刷新库存") {
		t.Fatalf("response=%d %s", rec.Code, rec.Body.String())
	}
}

func TestProcessingAPIKeepsFractionalKilograms(t *testing.T) {
	var cmd customerportalapp.CreateProcessingRequestCommand
	e := echo.New()
	RegisterRoutes(e, Dependencies{CustomerPortal: fakeService{processingCmd: &cmd}})
	for _, path := range []string{"/api/mini/processing-requests/preview", "/api/mini/processing-requests"} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"items":[{"product_id":101,"bom_spec_id":501,"qty":0.5}]}`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.Header.Set(echo.HeaderAuthorization, "Bearer mini-token")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != 200 || len(cmd.Items) != 1 || float64(cmd.Items[0].Qty) != 0.5 {
			t.Fatalf("%s: %d %s quantity=%+v", path, rec.Code, rec.Body.String(), cmd.Items)
		}
	}
}

func TestMiniPrivateProductProcessingKeepsExactPublishedIdentity(t *testing.T) {
	var cmd customerportalapp.CreateProcessingRequestCommand
	e := echo.New()
	RegisterRoutes(e, Dependencies{CustomerPortal: fakeService{
		processingCmd: &cmd,
		processingPreview: customerportalapp.ProcessingRequestPreview{CanSubmit: true, Materials: []customerportalapp.ProcessingMaterialPreview{
			{MaterialID: 3, MaterialName: "厂供原料", RequiredG: 5000, OwnerType: "factory", RatioPct: 20},
		}},
	}})
	for _, path := range []string{"/api/mini/processing-requests/preview", "/api/mini/processing-requests"} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"work_order_type_id":11,"type_version_id":12,"product_id":13,"bom_spec_id":14,"qty":50}`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.Header.Set(echo.HeaderAuthorization, "Bearer mini-token")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != 200 || cmd.ProductID != 13 || cmd.BomSpecID != 14 || cmd.Qty != 50 || cmd.StockSource != nil {
			t.Fatalf("%s: %d %s command=%+v", path, rec.Code, rec.Body.String(), cmd)
		}
		if strings.HasSuffix(path, "/preview") && (!strings.Contains(rec.Body.String(), `"owner_type":"factory"`) || !strings.Contains(rec.Body.String(), `"ratio_pct":20`)) {
			t.Fatalf("BOM ownership breakdown unavailable: %s", rec.Body.String())
		}
	}
}
