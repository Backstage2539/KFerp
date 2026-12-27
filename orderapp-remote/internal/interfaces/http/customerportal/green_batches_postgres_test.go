package customerportal

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"image"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	app "orderapp/internal/application/greenbatch"
	pg "orderapp/internal/infrastructure/postgres/greenbatch"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

type greenHTTPFixture struct {
	pool   *pgxpool.Pool
	schema string
	store  pg.Store
	portal *fakeService
	e      *echo.Echo
	call   func(string, string, any, int, any)
}

const greenBasePath = "/api/mini/employee/green"

func newGreenHTTPFixture(t *testing.T) greenHTTPFixture {
	t.Helper()
	dsn := os.Getenv("ORDERAPP_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set ORDERAPP_TEST_DATABASE_URL for isolated database test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	schema := fmt.Sprintf("test_green_batches_%d", time.Now().UnixNano())
	if _, err = pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE") })
	if _, err = pool.Exec(ctx, "CREATE TABLE "+schema+".audit_logs(actor text,entity_type text, entity_id bigint,action text,field text,old_value text,new_value text,meta jsonb)"); err != nil {
		t.Fatal(err)
	}
	store := pg.New(pool, schema)
	if err = store.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	portal := employeePortalService()
	portal.me.Roles = []string{"green_batch_manager"}
	portal.me.Permissions = []string{app.Write, app.Configure}
	e := echo.New()
	registerGreenBatches(e, &portal, store)
	base := greenBasePath
	call := func(method, path string, body any, status int, out any) {
		t.Helper()
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, base+path, bytes.NewReader(b))
		r.Header.Set("Authorization", "Bearer test")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		e.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		if out != nil {
			if err = json.Unmarshal(w.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	return greenHTTPFixture{pool, schema, store, &portal, e, call}
}

func TestGreenBatchLedgerPostgresHTTP(t *testing.T) {
	f := newGreenHTTPFixture(t)
	pool, schema, store, portal, e, call := f.pool, f.schema, f.store, f.portal, f.e, f.call
	base := greenBasePath
	ctx := context.Background()
	var cfg app.Config
	call("GET", "/config", nil, 200, &cfg)
	if len(cfg.Fields) != 14 || len(cfg.Defaults) != 5 {
		t.Fatal(cfg)
	}
	var list []app.Batch
	call("GET", "/batches", nil, 200, &list)
	if len(list) != 0 {
		t.Fatal(list)
	}
	var ids []string
	for _, f := range cfg.Fields {
		ids = append(ids, f.ID)
	}
	call("PUT", "/config", app.Change{Version: cfg.Version, Action: "defaults", Fields: ids[:10]}, 200, &cfg)
	call("PUT", "/config", app.Change{Version: cfg.Version, Action: "defaults", Fields: ids[:11]}, 400, nil)
	call("PUT", "/config", app.Change{Version: cfg.Version, Action: "add", Name: "来源", Kind: "link"}, 200, &cfg)
	link := cfg.Fields[len(cfg.Fields)-1].ID
	var source1, source2, target app.Batch
	create := func(key string, out *app.Batch) {
		call("POST", "/batches", app.Save{RequestID: key, ConfigVersion: cfg.Version}, 200, out)
	}
	// Saving shortcuts must not invalidate a draft created using the current version.
	testGreenQuickFilters(t, pool, schema, portal, call, cfg)
	create("source-001", &source1)
	create("source-002", &source2)
	create("target-001", &target)
	if target.No == source1.No || target.No == source2.No || source1.No == source2.No {
		t.Fatal("duplicate numbers")
	}
	var photo bytes.Buffer
	form := multipart.NewWriter(&photo)
	part, err := form.CreateFormFile("file", "warehouse.png")
	if err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(part, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	form.Close()
	req := httptest.NewRequest("POST", base+"/photos", &photo)
	req.Header.Set("Authorization", "Bearer test")
	req.Header.Set("Content-Type", form.FormDataContentType())
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	var asset struct{ ID string }
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &asset) != nil || asset.ID == "" {
		t.Fatal(w.Body.String())
	}
	get := httptest.NewRequest("GET", base+"/photos/"+asset.ID, nil)
	get.Header.Set("Authorization", "Bearer test")
	w = httptest.NewRecorder()
	e.ServeHTTP(w, get)
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
		t.Fatal("protected photo retrieval", w.Code)
	}
	refs, _ := json.Marshal([]string{source1.No, source2.No})
	pic, _ := json.Marshal(asset.ID)
	cmd := app.Save{ConfigVersion: cfg.Version, Batch: app.Batch{Version: target.Version, Display: []string{link, "quantity"}, Values: map[string]json.RawMessage{link: refs, "photo": pic, "quantity": json.RawMessage("0")}}}
	call("PUT", "/batches/"+target.No, cmd, 200, &target)
	call("PUT", "/batches/"+target.No, cmd, 409, nil)
	cmd.Version = target.Version
	cmd.Values[link] = json.RawMessage(`["GB-invalid"]`)
	call("PUT", "/batches/"+target.No, cmd, 400, nil)
	call("PUT", "/config", app.Change{Version: cfg.Version, Action: "defaults", Fields: []string{}}, 200, &cfg)
	call("GET", "/batches?q="+target.No, nil, 200, &list)
	if len(list) != 1 || len(list[0].Display) != 2 {
		t.Fatal(list)
	}
	call("GET", "/batches/"+source1.No, nil, 200, &source1)
	if source1.Display != nil {
		t.Fatal("lost inheritance")
	}
	call("PUT", "/config", app.Change{Version: cfg.Version, Action: "remove", ID: link}, 200, &cfg)
	cmd.ConfigVersion = cfg.Version
	cmd.Display = []string{}
	delete(cmd.Values, link)
	call("PUT", "/batches/"+target.No, cmd, 200, &target)
	if target.Display == nil || len(target.Display) != 0 || target.Values[link] == nil || string(target.Values["quantity"]) != "0" {
		t.Fatal("lost history or empty override", target)
	}
	cmd.Display = nil
	cmd.Version = target.Version
	call("PUT", "/batches/"+target.No, cmd, 200, &target)
	if target.Display != nil {
		t.Fatal("did not restore defaults")
	}
	var wg sync.WaitGroup
	nos := make(chan string, 8)
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			key := "duplicate-save"
			if i >= 4 {
				key = fmt.Sprintf("other-%03d", i)
			}
			b, err := store.Save(ctx, "tester", 7, "", app.Save{RequestID: key, ConfigVersion: cfg.Version})
			if err != nil {
				errs <- err
				return
			}
			nos <- b.No
		}(i)
	}
	wg.Wait()
	close(nos)
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	unique := map[string]bool{}
	for n := range nos {
		unique[n] = true
	}
	if len(unique) != 5 {
		t.Fatalf("concurrent create got %d unique batches", len(unique))
	}
	if err = store.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	saved, err := store.Config(ctx)
	if err != nil || saved.Version != cfg.Version || len(saved.Defaults) != 0 {
		t.Fatal("schema restart reset config")
	}
	if saved.QuickFilters == nil || len(saved.QuickFilters) != 0 || saved.QuickFiltersVersion != 3 {
		t.Fatal("legacy config writes or restart reset the explicitly empty shortcut list")
	}
	var audits int
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM "+schema+".audit_logs WHERE action='create'").Scan(&audits); err != nil || audits != 8 {
		t.Fatalf("expected eight distinct creation logs: %d %v", audits, err)
	}
	testGreenShortNumbers(t, pool, schema, store, call, link, target.No)
	portal.me.Permissions = []string{app.Write}
	call("PUT", "/tags", app.TagChange{Field: "process", Name: "水洗", Code: "X", Previous: "WS"}, 403, nil)
	// The retired link dimension still protects both sources of the existing batch.
	var blocked map[string]string
	remove := func(b app.Batch, version, status int, out any) {
		call("DELETE", fmt.Sprintf("/batches/%s?version=%d", b.No, version), nil, status, out)
	}
	remove(source1, source1.Version, 409, &blocked)
	if !strings.Contains(blocked["error"], target.No) {
		t.Fatalf("missing referring batch: %v", blocked)
	}
	var currentCfg app.Config
	call("GET", "/config", nil, 200, &currentCfg)
	remove(target, target.Version-1, 409, nil)
	remove(target, target.Version, 200, nil)
	remove(target, target.Version, 200, nil)
	call("GET", "/batches/"+target.No, nil, 404, nil)
	call("PUT", "/batches/"+target.No, app.Save{ConfigVersion: currentCfg.Version, Batch: target}, 404, nil)
	call("GET", "/batches?q="+target.No, nil, 200, &list)
	if len(list) != 0 {
		t.Fatal("deleted batch still visible", list)
	}
	call("POST", "/batches", app.Save{ConfigVersion: saved.Version, RequestID: "target-001"}, 404, nil)
	// A copy is a new issue. Its audit source is independent of material links.
	copyCmd := app.Save{CopyFrom: source2.No, RequestID: "copied-from-02", ConfigVersion: currentCfg.Version, Batch: app.Batch{Values: map[string]json.RawMessage{"process": json.RawMessage(`"水洗"`), "plot": json.RawMessage(`"南坡"`)}}}
	var copied app.Batch
	call("POST", "/batches", copyCmd, 200, &copied)
	if copied.No != "PWS-D2-12" || copied.Version != 1 || len(copied.Corrections) != 0 {
		t.Fatal(copied)
	}
	call("POST", "/batches", copyCmd, 200, &copied)
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM "+schema+".audit_logs WHERE meta->>'copied_from'=$1 AND meta->>'batch_no'=$2", source2.No, copied.No).Scan(&audits); err != nil || audits != 1 {
		t.Fatal("copy audit", audits, err)
	}
	remove(copied, copied.Version, 200, nil)
	copyCmd.RequestID = "copied-from-03"
	linkID := currentCfg.Fields[len(currentCfg.Fields)-1].ID
	copyCmd.Values[linkID], _ = json.Marshal([]string{target.No})
	call("POST", "/batches", copyCmd, 400, nil)
	delete(copyCmd.Values, linkID)
	call("POST", "/batches", copyCmd, 200, &copied)
	if copied.No != "PWS-D2-13" {
		t.Fatalf("deleted serial was reused: %v", copied)
	}
	remove(source1, source1.Version, 200, nil)
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM "+schema+".audit_logs WHERE action='delete' AND meta->>'batch_no'=$1", target.No).Scan(&audits); err != nil || audits != 1 {
		t.Fatal("delete audit", audits, err)
	}
	portal.me.Permissions = []string{app.Write, app.Configure}
	testGreenRuleParts(t, call, linkID)
	testGreenCards(t, call)
	testGreenRackUpgrade(t, pool, schema, store)
	testArchivedGreenTags(t, call)
	testInstanceMigration(t, pool, schema, store, call, asset.ID)
	testGreenInstances(t, store, call, asset.ID, func() { portal.me.EmployeeID++; portal.me.Permissions = []string{app.Write} })
	call("PUT", "/config", greenObj{"action": "move_group", "id": "鲜果信息", "delta": 1}, 403, nil)
	portal.me.Permissions = []string{app.Write, app.Configure}
	testGreenMilestones(t, pool, schema, call, asset.ID)
	testDateDimension(t, call)
	testGreenFilteredTotals(t, portal, call)

	portal.me.Permissions = []string{app.Write}
	call("GET", "/tables", nil, 200, nil)
	call("PUT", "/tags/visibility", map[string]any{}, 403, nil)
	portal.me.Permissions = nil
	call("GET", "/sum?field=quantity", nil, 403, nil)
	call("GET", "/tables", nil, 403, nil)
	call("GET", "/tables/shed-log/rows", nil, 403, nil)
	call("GET", "/templates", nil, 403, nil)
	call("POST", "/templates", nil, 403, nil)
	call("GET", "/batches/"+copied.No+"/tables/yard", nil, 403, nil)
	call("PUT", "/batches/"+copied.No+"/tables/yard", nil, 403, nil)
	call("POST", "/batches/"+copied.No+"/tables/yard/rows", nil, 403, nil)
	portal.me.Permissions = nil
	remove(source2, source2.Version, 403, nil)
	call("GET", "/tags?field=process", nil, 403, nil)
	call("GET", "/photos/"+asset.ID, nil, 403, nil)
	call("GET", "/batches/"+target.No, nil, 403, nil)
}
