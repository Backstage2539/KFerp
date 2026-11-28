package customerportal

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v4"
	"net/http/httptest"
	"net/url"
	salesapp "orderapp/internal/application/sales"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type entryCacheFixture struct {
	miniEmployeeSalesFake
	reads    int
	revision string
}

func (f *entryCacheFixture) EmployeeEntryRevision(context.Context, string, int64) (string, error) {
	return f.revision, nil
}
func (f *entryCacheFixture) EmployeeEntryData(_ context.Context, part string, customerID int64) (salesapp.OrderFormData, error) {
	f.reads++
	return f.formFixture(0)
}

func TestEmployeeEntryConditionalReads(t *testing.T) {
	e := echo.New()
	data := &entryCacheFixture{revision: "one"}
	registerMiniEmployeeAPI(e, employeePortalService(), data)
	read := func(path string) map[string]any {
		t.Helper()
		req := httptest.NewRequest("GET", "/api/mini/employee/order-entry/"+path, nil)
		req.Header.Set("Authorization", "Bearer token")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("%s: status %d", path, rec.Code)
		}
		var result map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	base := read("base")
	if base["customers"] == nil || base["product_families"] != nil {
		t.Fatalf("unexpected bootstrap fields %v", base)
	}
	cat := read("catalog?customer_id=8")
	rev := cat["revision"].(string)
	if cat["product_families"] == nil || cat["customers"] != nil {
		t.Fatal("catalog shape")
	}
	if read("catalog?customer_id=8&known_revision=" + url.QueryEscape(rev))["unchanged"] != true || data.reads != 3 || data.orderFormCalls != 0 {
		t.Fatal("conditional read rebuilt the form")
	}
	// Both cold clients and clients that adopt the resolved canonical IDs reuse the same build.
	if read("catalog?customer_id=8")["revision"] != rev || data.reads != 3 {
		t.Fatal("cold client rebuilt warm catalog")
	}
	explicit := cat["selected_revision"].(string)
	if read("catalog?customer_id=8&selected_price_table_ids=901&known_revision=" + explicit)["unchanged"] != true || data.reads != 3 {
		t.Fatal("resolved selection missed cache")
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest("GET", "/api/mini/employee/order-entry/catalog?customer_id=8&known_revision="+rev, nil))
	if rec.Code != 401 || data.reads != 3 {
		t.Fatal("unauthenticated cache hit")
	}
	data.revision = "two"
	if read("catalog?customer_id=8&known_revision=" + url.QueryEscape(rev))["product_families"] == nil {
		t.Fatal("changed revision did not refresh")
	}
}

func TestEmployeeEntryRecipientRevisionIsScopedToLogin(t *testing.T) {
	e := echo.New()
	reader := &entryCacheFixture{revision: "one"}
	registerMiniEmployeeAPI(e, employeePortalService(), reader)
	read := func(session, revision string) map[string]any {
		t.Helper()
		req := httptest.NewRequest("GET", "/api/mini/employee/order-entry/base?known_revision="+url.QueryEscape(revision), nil)
		req.Header.Set("Authorization", "Bearer "+session)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		var result map[string]any
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &result) != nil {
			t.Fatalf("base response status %d", rec.Code)
		}
		return result
	}
	original := read("first-login", "")["revision"].(string)
	if read("first-login", original)["unchanged"] != true || reader.reads != 1 {
		t.Fatal("current session did not reuse its recipient data")
	}
	next := read("second-login", original)
	if next["customers"] == nil || next["revision"] == original || reader.reads != 2 {
		t.Fatal("a new login reused the prior session's recipient data")
	}
}

type concurrentEntryFixture struct {
	entryCacheFixture
	count   atomic.Int32
	options atomic.Int32
	gate    chan struct{}
	first   chan struct{}
}

func (f *concurrentEntryFixture) EmployeeEntryData(_ context.Context, part string, _ int64) (salesapp.OrderFormData, error) {
	if part == "price-tables" {
		f.options.Add(1)
		return f.formFixture(0)
	}
	if f.count.Add(1) == 1 {
		close(f.first)
	}
	<-f.gate
	return f.formFixture(0)
}
func TestEquivalentEmployeeCatalogRequestsShareOneBuild(t *testing.T) {
	e := echo.New()
	data := &concurrentEntryFixture{entryCacheFixture: entryCacheFixture{revision: "one"}, gate: make(chan struct{}), first: make(chan struct{})}
	registerMiniEmployeeAPI(e, employeePortalService(), data)
	var wg sync.WaitGroup
	get := func(selection string) {
		defer wg.Done()
		req := httptest.NewRequest("GET", "/api/mini/employee/order-entry/catalog?customer_id=8"+selection, nil)
		req.Header.Set("Authorization", "Bearer token")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Errorf("status %d", rec.Code)
		}
	}
	wg.Add(1)
	go get("&selected_price_table_ids=901")
	<-data.first
	wg.Add(1)
	go get("")
	metadataReady := make(chan int, 1)
	go func() {
		req := httptest.NewRequest("GET", "/api/mini/employee/order-entry/price-tables?customer_id=8", nil)
		req.Header.Set("Authorization", "Bearer token")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		metadataReady <- rec.Code
	}()
	select {
	case status := <-metadataReady:
		if status != 200 {
			t.Errorf("metadata returned %d while product loading was blocked", status)
		}
	case <-time.After(2 * time.Second):
		t.Error("metadata waited for product details")
	}
	close(data.gate)
	wg.Wait()
	wg.Add(1)
	get("&preferred_price_table_ids=901")
	if got := data.options.Load(); got != 1 {
		t.Fatalf("read table options %d times for one revision", got)
	}
	if got := data.count.Load(); got != 1 {
		t.Fatalf("read full catalog %d times for one effective selection", got)
	}
}

type priceTableEntryFixture struct {
	entryCacheFixture
	dataParts []string
	inactive  bool
}

func (f *priceTableEntryFixture) EmployeeEntryRevision(_ context.Context, part string, customerID int64) (string, error) {
	if f.inactive || customerID != 8 {
		return "", pgx.ErrNoRows
	}
	if part != "catalog" {
		return "unrelated", nil
	}
	return f.revision, nil
}
func (f *priceTableEntryFixture) EmployeeEntryData(ctx context.Context, part string, customerID int64) (salesapp.OrderFormData, error) {
	f.dataParts = append(f.dataParts, part)
	return f.entryCacheFixture.EmployeeEntryData(ctx, part, customerID)
}

func TestEmployeeEntryPriceTables(t *testing.T) {
	data := &priceTableEntryFixture{entryCacheFixture: entryCacheFixture{revision: "one"}}
	form, err := data.formFixture(0)
	if err != nil {
		t.Fatal(err)
	}
	form.BeanListVersionOptions[0].IsCustomerOwned = true
	form.BeanListVersionOptions = append(form.BeanListVersionOptions,
		salesapp.BeanListVersionOption{CustomerID: 8, ID: 900, ListType: "commercial", IsCustomerOwned: true},
		salesapp.BeanListVersionOption{CustomerID: 0, ID: 111, ListType: "commercial", IsDefault: true},
		salesapp.BeanListVersionOption{CustomerID: 9, ID: 999, ListType: "commercial", IsDefault: true, IsCustomerOwned: true},
	)
	data.orderFormResult = &form
	portal := employeePortalService()
	e := echo.New()
	registerMiniEmployeeAPI(e, &portal, data)
	get := func(path string, authenticated bool, status int) map[string]any {
		t.Helper()
		req := httptest.NewRequest("GET", "/api/mini/employee/order-entry/"+path, nil)
		if authenticated {
			req.Header.Set("Authorization", "Bearer token")
		}
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s: status %d, want %d", path, rec.Code, status)
		}
		var result map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	path := "price-tables?customer_id=8"
	get(path+"&selected_price_table_ids=901", true, 400)
	get(path+"&preferred_price_table_ids=901", true, 400)
	tables := get(path, true, 200)
	if !reflect.DeepEqual(data.dataParts, []string{"price-tables"}) ||
		len(tables) != 3 || tables["price_table_options"] == nil || !reflect.DeepEqual(tables["selected_price_table_ids"], []any{float64(901)}) {
		t.Fatalf("wrong lightweight projection or data source: %v, parts %v", tables, data.dataParts)
	}
	rawOptions, ok := tables["price_table_options"].([]any)
	if !ok || len(rawOptions) != 2 {
		t.Fatalf("expected current official and customer tables, got %v", rawOptions)
	}
	for _, row := range rawOptions {
		id := row.(map[string]any)["id"]
		if id != float64(901) && id != float64(111) {
			t.Fatalf("returned a non-current or other customer's table %v", id)
		}
	}
	revision, ok := tables["revision"].(string)
	if !ok || revision == "" {
		t.Fatal("missing revision")
	}
	known := path + "&known_revision=" + revision
	unchanged := get(known, true, 200)
	if len(unchanged) != 2 || unchanged["unchanged"] != true || len(data.dataParts) != 1 {
		t.Fatal("unchanged metadata rebuilt")
	}
	full := get("catalog?customer_id=8&known_revision="+revision, true, 200)
	if !reflect.DeepEqual(data.dataParts, []string{"price-tables", "catalog-details"}) {
		t.Fatalf("full catalog did not reuse lightweight options: %v", data.dataParts)
	}
	if full["product_families"] == nil || full["revision"] == revision ||
		!reflect.DeepEqual(tables["price_table_options"], full["price_table_options"]) ||
		!reflect.DeepEqual(tables["selected_price_table_ids"], full["selected_price_table_ids"]) {
		t.Fatal("metadata and full catalog selections differ, or response revisions collide")
	}
	data.revision = "two"
	if get(known, true, 200)["revision"] == revision {
		t.Fatal("catalog change did not invalidate metadata")
	}
	get(known, false, 401)
	portal.me.Permissions = nil
	get(known, true, 403)
	portal.me.Permissions = []string{"orders.write"}
	data.inactive = true
	get(known, true, 404)
}
