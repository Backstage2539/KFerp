package sales

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	authzapp "orderapp/internal/application/authz"
	salesapp "orderapp/internal/application/sales"
	"orderapp/internal/interfaces/http/support"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
)

type detailQueryTrace struct {
	calls, publications int
}

func (trace *detailQueryTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	trace.calls++
	if strings.Contains(data.SQL, ".bean_list_publications ") {
		trace.publications++
	}
	return ctx
}

func (*detailQueryTrace) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestOrderAPIDetailLightweightPreservesOrderWithoutCatalog(t *testing.T) {
	pool, schema := newOrderAPITestDB(t)
	ctx := context.Background()
	seedOrderAPITestData(t, ctx, pool, schema)
	seedOrderAPIBOMSpecIdentity(t, ctx, pool, schema)
	mustExecOrderAPITestSQL(t, ctx, pool, fmt.Sprintf(`
		ALTER TABLE %[1]s.order_items ADD COLUMN IF NOT EXISTS material_source_mode TEXT NOT NULL DEFAULT 'factory',
			ADD COLUMN IF NOT EXISTS customer_product_reference_id BIGINT NOT NULL DEFAULT 0;
		INSERT INTO %[1]s.production_bom_specs(id,bom_id,code,spec_key,name,inventory_unit)
		SELECT n,8001,'SPEC-'||n,n||'g-bag',n||'g','袋' FROM generate_series(10001,10256) n;
		INSERT INTO %[1]s.production_bom_version_variants(id,version_id,bom_spec_id,spec_name_snapshot,inventory_unit)
		SELECT n,8101,n,n||'g','袋' FROM generate_series(10001,10256) n;
		INSERT INTO %[1]s.sales_order_assets(id,kind,filename,object_key) VALUES(12,'payment_voucher','paid.png','paid.png');
		INSERT INTO %[1]s.orders(id, order_no, order_date, customer_id, source_id, order_type_id, pay_status_id, ship_status_id, total_amount, grand_total, payment_voucher_asset_id)
		VALUES(91, 'SO-DETAIL', '2026-05-15', 3, 1, 1, 2, 1, 440, 440, 12);
		INSERT INTO %[1]s.bean_list_publications(id,list_type,version_no,product_type_name,owner_type,owner_key)
		VALUES (1,'commercial','V1','公用','official',''), (2,'commercial','V2','自用','customer','3');
		INSERT INTO %[1]s.order_items(order_id,line_no,product_id,bom_spec_id,bom_variant_id,item_name,qty,unit,spec,unit_price,line_total,bean_list_publication_id,price_source_json)
		SELECT 91,n,7,9002,9102,'橘皮乌龙',1,'件','454g',88,88,CASE WHEN n=5 THEN 99 WHEN n=3 THEN 2 ELSE 1 END,
			CASE WHEN n=4 THEN '{"price_list_name":"历史表","price_list_published_at":"2026-05-11"}'::jsonb
			     ELSE jsonb_build_object('final_unit_price',88,'cost_source_snapshot',jsonb_build_object('bom_version_no','BOM-'||n)) END
		FROM generate_series(1,5) n;
	`, schema))
	cfg := pool.Config()
	trace := &detailQueryTrace{}
	cfg.ConnConfig.Tracer = trace
	traced, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer traced.Close()
	e := newOrderAPITestEcho(traced, schema)
	read := func(query string) json.RawMessage {
		t.Helper()
		*trace = detailQueryTrace{}
		start := time.Now()
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/orders/91/detail"+query, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("detail%s: %d %s", query, rec.Code, rec.Body.String())
		}
		t.Logf("detail%s: %d queries, %d bytes in %s", query, trace.calls, rec.Body.Len(), time.Since(start))
		var body struct {
			EditData   json.RawMessage   `json:"edit_data"`
			EditID     int               `json:"edit_id"`
			EditMode   bool              `json:"edit_mode"`
			Today      string            `json:"today"`
			OrderTypes []apiOption       `json:"order_types"`
			Specs      []json.RawMessage `json:"product_bom_spec_options"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.EditID != 91 || !body.EditMode || body.Today != "2026-05-15" {
			t.Fatalf("lost order identity: %+v", body)
		}
		if query == "" && (len(body.OrderTypes) != 2 || len(body.Specs) == 0) {
			t.Fatal("default detail must retain order types and BOM spec options")
		}
		if query != "" && len(body.Specs) != 0 {
			t.Error("lightweight detail included the BOM spec catalog")
		}
		if query != "" && (len(body.OrderTypes) != 1 || body.OrderTypes[0].ID != 1 || body.OrderTypes[0].Name != "批发订单") {
			t.Errorf("lightweight detail needs the order's type only, got %+v", body.OrderTypes)
		}
		return body.EditData
	}
	full := read("")
	fullCalls := trace.calls
	light := read("?inline_generation=2&lightweight=1")
	if trace.calls >= fullCalls {
		t.Errorf("lightweight detail must skip editor master data, got %d queries vs %d full", trace.calls, fullCalls)
	}
	if trace.publications != 1 {
		t.Errorf("expected one batch read for missing publication snapshots, got %d", trace.publications)
	}
	if !bytes.Equal(full, light) {
		t.Errorf("lightweight must return the same edit_data as full detail")
	}
	for _, want := range []string{
		"paid.png", `"bom_spec_id":9002`, `"bom_variant_id":9102`, `"edit_revision":"`,
		`"quote_source_trace":[{`, `"production_source_trace":[{`, "BOM-1", "BOM-2",
		"公用", "自用", "历史表", `"price_list_publication_id":99`,
	} {
		if !bytes.Contains(light, []byte(want)) {
			t.Errorf("missing %s", want)
		}
	}

	mustExecOrderAPITestSQL(t, ctx, pool, fmt.Sprintf(`
		UPDATE %s.order_items SET price_source_json = price_source_json ||
			'{"price_list_name":"已冻结","price_list_published_at":"2026-05-12"}'::jsonb WHERE order_id=91
	`, schema))
	frozen := read("?lightweight=1")
	if trace.publications != 0 || !bytes.Contains(frozen, []byte("已冻结")) {
		t.Error("already frozen snapshots must not read current price lists")
	}
}

type lightweightDetailRepo struct {
	capturingOrderDetailRepo
}

func (*lightweightDetailRepo) EmployeeOrderRow(context.Context, salesapp.OrderListQuery) (*salesapp.OrderRow, error) {
	panic("lightweight detail must not load the employee order list")
}

func (*lightweightDetailRepo) OrderDetailForm(ctx context.Context, id int64) (salesapp.OrderFormData, error) {
	if id == 90 {
		return salesapp.OrderFormData{}, nil
	}
	return new(capturingOrderDetailRepo).OrderForm(ctx, id)
}

func TestOrderAPIDetailLightweightEnforcesCustomerScope(t *testing.T) {
	repo := &lightweightDetailRepo{}
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("employee_id", int64(7))
			return next(c)
		}
	})
	e.Use(support.AuthorizationMiddleware(&orderAPIAuthzService{actor: authzapp.Actor{Permissions: []string{"customer_processing.read"}}}))
	registerOrderAPI(e, salesapp.NewService(repo), nil)
	for id, want := range map[int]int{88: http.StatusOK, 89: http.StatusForbidden, 90: http.StatusNotFound} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/orders/%d/detail?lightweight=1", id), nil))
		if rec.Code != want {
			t.Errorf("detail %d status=%d, want %d", id, rec.Code, want)
		}
		if id == 88 {
			if !strings.Contains(rec.Body.String(), "兰卡拼配") {
				t.Error("missing product")
			}
			for _, key := range []string{"payment_voucher", "finance_review", "quote_source_trace", "production_source_trace", "cost_source_snapshot"} {
				if strings.Contains(rec.Body.String(), key) {
					t.Errorf("customer detail leaked %s", key)
				}
			}
		}
	}
	if repo.formEditID != 0 {
		t.Error("lightweight detail read the full editor catalog")
	}
}
