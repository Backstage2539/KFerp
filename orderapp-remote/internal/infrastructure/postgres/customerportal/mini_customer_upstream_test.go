package customerportal

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	fulfillment "orderapp/internal/application/customerfulfillment"
	app "orderapp/internal/application/customerportal"
	dbfulfillment "orderapp/internal/infrastructure/postgres/customerfulfillment"
	portalhttp "orderapp/internal/interfaces/http/customerportal"
)

func TestMiniProcessingCustomerUpstream(t *testing.T) {
	t.Run("supplied", func(t *testing.T) { testCustomerUpstream(t, 0, true) })
	t.Run("mixed", func(t *testing.T) { testCustomerUpstream(t, 1450, true) })
}

func checkMiniCustomerUpstream(t *testing.T, ctx context.Context, pool *pgxpool.Pool, schema string, f portalProcessingBOMSpecFixture, p app.ProcessingWorkOrderType, powder, stock int64) {
	t.Helper()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(sql, schema), args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("UPDATE %s.customer_portal_profiles SET enabled=true WHERE customer_id=$1", f.CustomerID)
	exec("INSERT INTO %s.mini_users(id,openid) VALUES(850,'mini-upstream')")
	exec("INSERT INTO %s.customer_portal_user_bindings(mini_user_id,customer_id,role,status) VALUES(850,$1,'owner','approved')", f.CustomerID)
	exec("INSERT INTO %s.mini_sessions(token,mini_user_id,current_customer_id,expire_at) VALUES('customer',850,$1,now()+interval '1 day')", f.CustomerID)
	if stock > 0 {
		seedPortalProcessingMaterialStock(t, ctx, pool, schema, powder, "powder-present", stock, 0)
		exec("UPDATE %s.material_batches SET owner_customer_id=$1 WHERE material_id=$2", f.CustomerID, powder)
		exec("UPDATE %s.material_batch_locations SET warehouse='raw_846' WHERE material_id=$1", powder)
	}
	e := echo.New()
	repo := NewRepository(pool, schema)
	portalhttp.RegisterRoutes(e, portalhttp.Dependencies{CustomerPortal: app.NewService(repo, nil)})
	post := func(suffix, key string, status int, dest any) []byte {
		t.Helper()
		payload := fmt.Sprintf(`{"work_order_type_id":%d,"type_version_id":%d,"product_id":%d,"bom_spec_id":%d,"qty":645,"idempotency_key":%q}`, p.ID, p.VersionID, p.ProductID, p.BomSpecID, key)
		req := httptest.NewRequest(http.MethodPost, "/api/mini/processing-requests"+suffix, strings.NewReader(payload))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.Header.Set(echo.HeaderAuthorization, "Bearer customer")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s status=%d want=%d body=%s", req.URL, rec.Code, status, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), dest); err != nil {
			t.Fatal(err)
		}
		return rec.Body.Bytes()
	}
	var before app.ProcessingRequestPreview
	post("/preview", "first", 200, &before)
	grind := 6450 - stock
	if !before.CanSubmit || before.PricingQuote != nil {
		t.Fatalf("unexpected preview: %+v", before)
	}
	var found bool
	for _, m := range before.Materials {
		if m.MaterialID == powder {
			found = true
			if m.Upstream == nil || m.Upstream.MaterialID != f.BeanID || m.Upstream.RequiredG != grind || m.Upstream.OutputG != grind || m.AvailableG-m.VirtualAvailableG != stock {
				t.Fatalf("expected %dg of existing powder, %dg to grind, got %+v %+v", stock, grind, m, m.Upstream)
			}
		}
	}
	if !found {
		t.Fatal("missing powder on miniapp preview")
	}
	var created, again app.ProcessingRequest
	post("", "first", 200, &created)
	post("", "first", 200, &again)
	if created.ID <= 0 || created.ID != again.ID {
		t.Fatal("same request must not reserve twice")
	}

	checkShortage := func(v app.ProcessingRequestPreview, beans, bags int64) {
		t.Helper()
		if v.CanSubmit || len(v.Materials) != 3 {
			t.Fatal("a fresh request must not reuse reserved materials")
		}
		var gotBeans, gotBags bool
		for _, m := range v.Materials {
			switch m.MaterialID {
			case f.BagID:
				gotBags = true
				if m.ReservedUnits != 645 || m.AvailableUnits != bags || m.ShortageUnits != 645-bags {
					t.Errorf("incorrect packaging availability %+v", m)
				}
			case powder:
				gotBeans = true
				u := m.Upstream
				if u == nil || u.MaterialID != f.BeanID || u.ReservedG != grind || u.AvailableG != beans || u.ShortageG != 6450-beans {
					t.Errorf("incoming roasted beans expected %dg held, %dg free, got %+v", grind, beans, u)
				}
			}
		}
		if !gotBeans || !gotBags {
			t.Fatal("missing customer-supplied inputs")
		}
	}
	var next app.ProcessingRequestPreview
	var conflict struct {
		Preview app.ProcessingRequestPreview `json:"preview"`
	}
	checkLinks := func(body []byte, want bool) {
		t.Helper()
		type link struct {
			ID     int64  `json:"id"`
			Number string `json:"request_no"`
		}
		var v struct {
			Materials []struct {
				ID       int64  `json:"material_id"`
				Links    []link `json:"reserved_by"`
				Upstream struct {
					Links []link `json:"reserved_by"`
				} `json:"upstream"`
			} `json:"materials"`
		}
		if err := json.Unmarshal(body, &v); err != nil {
			t.Fatal(err)
		}
		check := func(label string, got []link, expected bool) {
			t.Helper()
			if expected {
				if len(got) != 1 || got[0].ID != created.ID || got[0].Number != created.RequestNo || got[0].Number == "" {
					t.Errorf("%s: expected only request %d/%s, got %+v", label, created.ID, created.RequestNo, got)
				}
			} else if len(got) > 0 {
				t.Errorf("%s: unrelated, released or invisible request exposed: %+v", label, got)
			}
		}
		for _, m := range v.Materials {
			check("direct material", m.Links, want && (m.ID == f.BagID || m.ID == powder && stock > 0))
			check("roasted beans", m.Upstream.Links, want && m.ID == powder)
		}
	}
	checkLinks(post("/preview", "second", 200, &next), true)
	post("", "second", 409, &conflict)
	checkShortage(next, stock, 0)
	checkShortage(conflict.Preview, stock, 0)
	assets, err := dbfulfillment.NewRepository(pool, schema).ListCustomerAssetInventory(ctx, fulfillment.CustomerAssetInventoryQuery{CustomerID: f.CustomerID, InventoryType: "raw_material"})
	if err != nil {
		t.Fatal(err)
	}
	var beansFound bool
	for _, asset := range assets {
		if asset.ItemID == f.BeanID {
			beansFound = true
			if asset.OccupiedQty != float64(grind)/1000 || asset.AvailableQty != float64(stock)/1000 {
				t.Errorf("physical inventory misses grinding commitment: %+v", asset)
			}
		}
	}
	if !beansFound {
		t.Error("roasted bean stock not found in inventory")
	}
	// Replenishment must not inherit a reservation that was bound to the
	// original lot, nor may another owner's beans supply this customer.
	seedPortalProcessingMaterialStock(t, ctx, pool, schema, f.BeanID, "free-beans", 250, 0)
	seedPortalProcessingMaterialStock(t, ctx, pool, schema, f.BagID, "free-bags", 0, 12)
	seedPortalProcessingMaterialStock(t, ctx, pool, schema, f.BeanID, "wrong-owner", 6450, 0)
	exec("UPDATE %s.material_batches SET owner_customer_id=$1 WHERE batch_code IN ('free-beans','free-bags')", f.CustomerID)
	exec("UPDATE %s.material_batches SET owner_customer_id=90909 WHERE batch_code='wrong-owner'")
	exec("UPDATE %s.material_batch_locations SET warehouse='raw_846' WHERE batch_code IN ('free-beans','free-bags','wrong-owner')")
	var restocked app.ProcessingRequestPreview
	checkLinks(post("/preview", "after-restock", 200, &restocked), true)
	checkShortage(restocked, stock+250, 12)
	assets, err = dbfulfillment.NewRepository(pool, schema).ListCustomerAssetInventory(ctx, fulfillment.CustomerAssetInventoryQuery{CustomerID: f.CustomerID, InventoryType: "raw_material"})
	if err != nil {
		t.Fatal(err)
	}
	wantHeld := map[string]float64{"free-beans": 0, "free-bags": 0, "PR600-BEAN-BATCH": float64(grind) / 1000, "PR600-BAG-BATCH": 645}
	for _, asset := range assets {
		for _, batch := range asset.Batches {
			want, ok := wantHeld[batch.BatchNo]
			if !ok || batch.OccupiedQty != want {
				t.Errorf("wrong lot held: %s occupied=%v want=%v", batch.BatchNo, batch.OccupiedQty, want)
			}
			delete(wantHeld, batch.BatchNo)
		}
	}
	if len(wantHeld) != 0 {
		t.Errorf("missing lot(s): %v", wantHeld)
	}
	var jobs, requests, qty int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*),(SELECT count(*) FROM %[1]s.processing_job_requests),max(planned_output_g) FILTER(WHERE output_material_id=$1) FROM %[1]s.work_orders`, schema), powder).Scan(&jobs, &requests, &qty); err != nil {
		t.Fatal(err)
	}
	t.Logf("645 bags: existing powder=%dg, grinding=%dg, requests=%d, work orders=%d, second request HTTP 409; 645 bags held, 12 restocked", stock, qty, requests, jobs)
	if jobs != 2 || requests != 1 || qty != grind {
		t.Fatalf("jobs=%d requests=%d grinding=%dg", jobs, requests, qty)
	}
	if stock != 0 {
		return
	}
	// Keep the stock commitments intact while severing each possible
	// customer/identity link. A visible quantity alone never grants a link.
	exec("INSERT INTO %s.customers(id,name) VALUES(90909,'other customer')")
	exec("UPDATE %s.processing_job_requests SET customer_id=90909")
	checkLinks(post("/preview", "other", 200, &next), false)
	exec("UPDATE %s.processing_job_requests SET customer_id=$1", f.CustomerID)
	exec("UPDATE %s.processing_job_request_items SET linked_work_order_id=0")
	exec("UPDATE %s.work_orders SET sales_spec_snapshot_json=sales_spec_snapshot_json-'processing_consumer_request_item_id'")
	checkLinks(post("/preview", "unlinked", 200, &next), false)
	// Before picking a batch, only the still-open warehouse reservation
	// carries the matching request item directly.
	exec("UPDATE %s.work_order_material_reservation_batches SET status='released'")
	checkLinks(post("/preview", "unpicked", 200, &next), true)
	exec("UPDATE %s.customer_processing_material_reservations SET status='released'")
	exec("UPDATE %s.customer_processing_supply_reservations SET status='released'")
	checkLinks(post("/preview", "released", 200, &next), false)
}
