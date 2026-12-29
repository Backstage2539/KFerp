package customerportal

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	app "orderapp/internal/application/customerportal"

	"github.com/labstack/echo/v4"
)

const miniRoastPayload = `{
 "product_id":21,"bom_spec_id":302,"work_order_type_id":2,"type_version_id":20,
 "idempotency_key":"pj-819","note":"先装两袋","expected_completion_date":"2027-01-15",
 "roast_batch":{"input_g":4000,"revision":"rev-1","lines":[
 {"work_order_type_id":2,"qty":2},
 {"work_order_type_id":3,"qty":2},
 {"work_order_type_id":4,"fill":true,"box_type_id":5}]}}`

func miniRoastRequest(t *testing.T, svc fakeService, method, suffix, body string, auth bool, status int) []byte {
	t.Helper()
	e := echo.New()
	RegisterRoutes(e, Dependencies{CustomerPortal: svc})
	req := httptest.NewRequest(method, "/api/mini/processing-requests"+suffix, strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	if auth {
		req.Header.Set(echo.HeaderAuthorization, "Bearer mini-token")
	}
	res := httptest.NewRecorder()
	e.ServeHTTP(res, req)
	if res.Code != status {
		t.Fatalf("%s %s got %d expected %d: %s", method, suffix, res.Code, status, res.Body.String())
	}
	return res.Body.Bytes()
}

func TestMiniRoastPreviewSubmitAndReplace(t *testing.T) {
	lines := []app.RoastChoice{{TypeID: 2, Qty: 2}, {TypeID: 3, Qty: 2}, {TypeID: 4, Fill: true, BoxTypeID: 5}}
	want := app.ProcessingWorkOrderInput{ProductID: 21, BomSpecID: 302, WorkOrderTypeID: 2, TypeVersionID: 20, RoastBatch: &app.RoastInput{InputG: 4000, Revision: "rev-1", Lines: lines}}
	preview := &app.RoastPreview{InputG: 4000, CapacityG: []int64{3000, 4000}, OutputG: 3200, RemainingG: 6, Revision: "rev-1",
		Options: []app.RoastOption{{TypeID: 4, Kind: "filter", WeightG: 10, MaximumQty: 174}, {TypeID: 5, Kind: "carton", BagsPerBox: 10, ParentTypeID: 4}, {TypeID: 6, Kind: "bean", Unavailable: true}},
		Lines:   []app.RoastLine{{RoastChoice: lines[0], UsedG: 1000, RemainingG: 2200}, {RoastChoice: lines[1], UsedG: 454, RemainingG: 1746}, {RoastChoice: app.RoastChoice{TypeID: 4, Qty: 174, Fill: true, BoxTypeID: 5}, UsedG: 1740, RemainingG: 6, BoxQty: 17, LooseQty: 4}}}
	for _, replace := range []bool{false, true} {
		body := miniRoastPayload
		result := app.ProcessingRequest{ID: 90, RequestNo: "PJ-90", Status: "awaiting_schedule", CanReplaceRoast: true, RoastBatch: preview}
		if replace {
			body = strings.Replace(body, `"product_id":21`, `"replaces_request_id":88,"product_id":21`, 1)
			want.ReplacesRequestID = 88
			result.ReplacesRequestID = 88
		}
		var cmd app.CreateProcessingRequestCommand
		svc := fakeService{processingCmd: &cmd, processingPreview: app.ProcessingRequestPreview{CanSubmit: true, RoastBatch: preview}, processing: result}
		raw := miniRoastRequest(t, svc, http.MethodPost, "/preview", body, true, http.StatusOK)
		var quote app.ProcessingRequestPreview
		if err := json.Unmarshal(raw, &quote); err != nil || !quote.CanSubmit || !reflect.DeepEqual(quote.RoastBatch, preview) || !reflect.DeepEqual(cmd.ProcessingWorkOrderInput, want) {
			t.Fatalf("preview %s command=%+v err=%v", raw, cmd, err)
		}
		if strings.Contains(string(raw), `"minimum_qty"`) {
			t.Fatalf("obsolete production rule in preview: %s", raw)
		}
		for _, key := range []string{`"capacity_g":[3000,4000]`, `"unavailable":true`, `"box_qty":17`, `"loose_qty":4`, `"remaining_g":6`} {
			if !strings.Contains(string(raw), key) {
				t.Fatalf("missing %s: %s", key, raw)
			}
		}
		cmd = app.CreateProcessingRequestCommand{}
		raw = miniRoastRequest(t, svc, http.MethodPost, "", body, true, http.StatusOK)
		var saved app.ProcessingRequest
		if err := json.Unmarshal(raw, &saved); err != nil || !reflect.DeepEqual(saved, result) || !reflect.DeepEqual(cmd.ProcessingWorkOrderInput, want) || cmd.IdempotencyKey != "pj-819" || cmd.Note != "先装两袋" || cmd.ExpectedCompletionDate != "2027-01-15" {
			t.Fatalf("submit %s command=%+v err=%v", raw, cmd, err)
		}
	}
}

func TestMiniRoastDetailActualsAndLegacy(t *testing.T) {
	g := int64(3180)
	zero := 0.0
	current := app.ProcessingRequest{ID: 90, ReplacesRequestID: 88, RoastBatch: &app.RoastPreview{ActualOutputG: &g, Lines: []app.RoastLine{{ActualLooseQty: &zero}}}}
	old := app.ProcessingRequest{ID: 88, Status: "cancelled", ReplacedByRequestID: 90}
	legacy := app.ProcessingRequest{ID: 89, Status: "submitted"}
	svc := fakeService{processing: current, processingRows: []app.ProcessingRequest{current, old, legacy}}
	raw := miniRoastRequest(t, svc, http.MethodGet, "/90", "", true, http.StatusOK)
	if !strings.Contains(string(raw), `"actual_output_g":3180`) || !strings.Contains(string(raw), `"actual_loose_qty":0`) {
		t.Fatal(string(raw))
	}
	var detail struct {
		Request app.ProcessingRequest `json:"request"`
	}
	if err := json.Unmarshal(raw, &detail); err != nil || !reflect.DeepEqual(detail.Request, current) {
		t.Fatalf("detail %s %v", raw, err)
	}
	raw = miniRoastRequest(t, svc, http.MethodGet, "?limit=10", "", true, http.StatusOK)
	var list struct {
		Rows []app.ProcessingRequest `json:"rows"`
	}
	if err := json.Unmarshal(raw, &list); err != nil || !reflect.DeepEqual(list.Rows, svc.processingRows) {
		t.Fatalf("list %s %v", raw, err)
	}
	var cmd app.CreateProcessingRequestCommand
	svc.processingCmd = &cmd
	svc.processing = legacy
	raw = miniRoastRequest(t, svc, http.MethodPost, "", `{"idempotency_key":"legacy","items":[{"product_id":8,"spec_g":454,"qty":20}]}`, true, http.StatusOK)
	if strings.Contains(string(raw), "roast_batch") || cmd.RoastBatch != nil || cmd.ReplacesRequestID != 0 || len(cmd.Items) != 1 || cmd.Items[0].ProductID != 8 || cmd.IdempotencyKey != "legacy" {
		t.Fatalf("legacy %s %+v", raw, cmd)
	}
}

func TestMiniRoastRequiresTokenAndIntegralInputs(t *testing.T) {
	var cmd app.CreateProcessingRequestCommand
	svc := fakeService{processingCmd: &cmd}
	for _, suffix := range []string{"/preview", ""} {
		miniRoastRequest(t, svc, http.MethodPost, suffix, miniRoastPayload, false, http.StatusUnauthorized)
		miniRoastRequest(t, svc, http.MethodPost, suffix, strings.Replace(miniRoastPayload, `"qty":2`, `"qty":1.5`, 1), true, http.StatusBadRequest)
	}
	if cmd.RoastBatch != nil {
		t.Fatal("invalid payload reached service")
	}
}
func TestMiniRoastDoesNotReturnEmployeeReview(t *testing.T) {
	g := int64(3500)
	row := app.ProcessingRequest{ID: 90, RoastBatch: &app.RoastPreview{ActualOutputG: &g, Lines: []app.RoastLine{{FillReview: &app.RoastFillReview{MaxQty: 7, Message: "检查包材"}}}}}
	svc := fakeService{processing: row, processingRows: []app.ProcessingRequest{row}}
	for _, path := range []string{"/90", ""} {
		raw := string(miniRoastRequest(t, svc, http.MethodGet, path, "", true, http.StatusOK))
		if strings.Contains(raw, "fill_review") || !strings.Contains(raw, `"actual_output_g":3500`) {
			t.Fatal(raw)
		}
	}
}

func TestMiniRoastQuantitySelection(t *testing.T) {
	body := strings.Replace(miniRoastPayload, `"input_g":4000`, `"input_g":3500,"custom":true`, 1)
	for _, suffix := range []string{"/preview", ""} {
		var got app.CreateProcessingRequestCommand
		miniRoastRequest(t, fakeService{processingCmd: &got}, http.MethodPost, suffix, body, true, http.StatusOK)
		buf, _ := json.Marshal(got.RoastBatch)
		if !strings.Contains(string(buf), `"custom":true`) || !strings.Contains(string(buf), `"input_g":3500`) {
			t.Fatalf("lost batch selection for %s: %s", suffix, buf)
		}
	}
	miniRoastRequest(t, fakeService{}, http.MethodPost, "/preview", strings.Replace(body, "3500", "3500.1", 1), true, http.StatusBadRequest)
}

func TestMiniDynamicProcessingPreservesRevision(t *testing.T) {
	var cmd app.CreateProcessingRequestCommand
	miniRoastRequest(t, fakeService{processingCmd: &cmd}, http.MethodPost, "/preview", `{"work_order_type_id":9,"type_version_id":12,"product_id":21,"bom_spec_id":302,"qty":10,"dynamic_processing":true,"plan_revision":"check-35"}`, true, 200)
	raw, _ := json.Marshal(cmd.ProcessingWorkOrderInput)
	if !strings.Contains(string(raw), `"dynamic_processing":true`) || !strings.Contains(string(raw), `"plan_revision":"check-35"`) {
		t.Fatalf("lost dynamic input: %s", raw)
	}
}
