package sales

import (
	"context"
	"net/http/httptest"
	app "orderapp/internal/application/sales"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
)

type fakeProcessingRepriceRepo struct {
	fakeBillingSalesRepository
	cmd  app.RepriceProcessingCommand
	save bool
}

func (r *fakeProcessingRepriceRepo) RepriceProcessing(_ context.Context, cmd app.RepriceProcessingCommand, save bool) (app.ProcessingBillingPreview, error) {
	r.cmd, r.save = cmd, save
	return app.ProcessingBillingPreview{PreviewHash: "fresh", Updated: save}, nil
}

func TestProcessingRepriceAPI(t *testing.T) {
	r := &fakeProcessingRepriceRepo{}
	e := echo.New()
	registerOutsourceSettingsRoutes(e, app.NewService(r))
	for _, tc := range []struct {
		path, body string
		status     int
	}{
		{"/reprice/preview", `{"customer_id":19,"work_order_id":99,"mode":"latest"}`, 200},
		{"/reprice", `{"customer_id":19,"work_order_id":99,"mode":"latest","reason":"更新"}`, 400},
		{"/reprice", `{"customer_id":19,"work_order_id":99,"mode":"manual","reason":"议价","preview_hash":"old","lines":[{"rule_id":2,"amount_cents":-1}]}`, 400},
		{"/reprice", `{"customer_id":19,"work_order_id":99,"mode":"manual","reason":"议价","preview_hash":"old","lines":[{"rule_id":2,"amount_cents":1512}],"actor":"spoof"}`, 200},
		{"/confirm", `{"customer_id":19,"template_version_id":12,"work_order_ids":[99],"preview_hash":"token"}`, 200},
	} {
		req := httptest.NewRequest("POST", "/api/finance/customer-processing-billing"+tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != tc.status {
			t.Fatalf("%s: %d %s", tc.path, rec.Code, rec.Body)
		}
		if tc.status != 200 || tc.path == "/confirm" {
			continue
		}
		if r.save != (tc.path == "/reprice") || r.cmd.CustomerID != 19 || r.cmd.WorkOrderID != 99 || r.cmd.Actor == "spoof" || r.cmd.Actor == "" || !strings.Contains(rec.Body.String(), `"preview_hash":"fresh"`) {
			t.Fatal(r.cmd, rec.Body.String())
		}
	}
	if r.confirmCmd.PreviewHash != "token" {
		t.Fatal(r.confirmCmd)
	}
}
