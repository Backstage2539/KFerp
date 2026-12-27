package customerportal

import (
	"context"
	"encoding/json"
	"github.com/labstack/echo/v4"
	"net/http/httptest"
	app "orderapp/internal/application/greenbatch"
	"strings"
	"testing"
)

func TestGreenBatchRoutesRequireEmployeeGrant(t *testing.T) {
	for _, item := range []struct {
		path, method, kind string
		grants             []string
		want               int
	}{
		{"/batches", "GET", "employee", []string{"orders.read"}, 403},
		{"/batches/NO1/renumber", "POST", "employee", []string{app.Configure}, 403},
		{"/batches/NO1/renumber", "POST", "customer", []string{app.Write}, 403},
		{"/photos/abc", "GET", "customer", []string{"green_batches.write"}, 403},
		{"/config", "PUT", "employee", []string{"green_batches.write"}, 403},
		{"/batches", "POST", "preview", []string{"green_batches.write"}, 403},
	} {
		portal := employeePortalService()
		portal.me.AccountType = item.kind
		portal.me.Permissions = item.grants
		e := echo.New()
		registerGreenBatches(e, portal, nil)
		req := httptest.NewRequest(item.method, "/api/mini/employee/green"+item.path, nil)
		req.Header.Set("Authorization", "Bearer token")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != item.want {
			t.Errorf("%s %s got %d", item.method, item.path, rec.Code)
		}
	}
}

func TestExternalLedgerSessionBoundary(t *testing.T) {
	e := echo.New()
	e.Use(adminPreviewReadOnlyMiddleware(nil))
	for _, path := range []string{"/api/mini/me", "/api/mini/employee/green/config", "/api/mini/products", "/api/company/employees"} {
		e.GET(path, func(c echo.Context) error { return c.NoContent(204) })
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Authorization", "Bearer gx_test-session")
		w := httptest.NewRecorder()
		e.ServeHTTP(w, req)
		want := 403
		if path == "/api/mini/me" || path == "/api/mini/employee/green/config" {
			want = 204
		}
		if w.Code != want {
			t.Errorf("%s: %d want %d", path, w.Code, want)
		}
	}
}

type batchSaveRecorder struct {
	GreenBatchStore
	cmd app.Save
}

func (s *batchSaveRecorder) Save(_ context.Context, _ string, _ int64, _ string, cmd app.Save) (app.Batch, error) {
	s.cmd = cmd
	return cmd.Batch, nil
}

func TestGreenBatchNoteAndPhotosWireFormat(t *testing.T) {
	portal := employeePortalService()
	portal.me.Permissions = []string{app.Write}
	store := &batchSaveRecorder{}
	e := echo.New()
	registerGreenBatches(e, portal, store)
	for _, tc := range []struct {
		body, want string
		supplied   bool
	}{
		{`{"note":"翻晒","values":{"photo":["b","a"]}}`, "翻晒", true},
		{`{"note":"","values":{"photo":["b","a"]}}`, "", true},
		{`{"values":{"photo":["b","a"]}}`, "", false},
	} {
		req := httptest.NewRequest("PUT", "/api/mini/employee/green/batches/GB-01", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer token")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != 200 || (store.cmd.Note != nil) != tc.supplied || tc.supplied && *store.cmd.Note != tc.want || string(store.cmd.Values["photo"]) != `["b","a"]` {
			t.Fatalf("status %d payload %#v", rec.Code, store.cmd)
		}
	}
}

type rackConfigAPI struct {
	GreenBatchStore
	config app.Config
}

func (s *rackConfigAPI) Change(_ context.Context, _ string, cmd app.Change) (app.Config, error) {
	err := s.config.Apply(cmd, "unused")
	return s.config, err
}

func TestRackScanConfigurationAPI(t *testing.T) {
	portal := employeePortalService()
	portal.me.Permissions = []string{app.Write, app.Configure}
	e := echo.New()
	store := &rackConfigAPI{config: app.Initial()}
	registerGreenBatches(e, portal, store)
	req := httptest.NewRequest("PUT", "/api/mini/employee/green/config", strings.NewReader(`{"version":1,"id":"rack","action":"field","scan_qr":true}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer token")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	var cfg app.Config
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &cfg) != nil {
		t.Fatalf("config status %d: %s", rec.Code, rec.Body.String())
	}
	for _, f := range cfg.Fields {
		if f.ScanQR != (f.ID == "rack") {
			t.Fatal("unexpected scan switch", f)
		}
	}
}
