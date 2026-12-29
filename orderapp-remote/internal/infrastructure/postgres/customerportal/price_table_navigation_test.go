package customerportal

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerportal"
	portalhttp "orderapp/internal/interfaces/http/customerportal"
)

func TestMiniMeProcessingPriceTableBinding(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerPortalTestDB(t)
	ensureCustomerPortalERPBindingTestSchema(t, ctx, pool, schema)
	exec := func(query string) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(query, schema)); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO %[1]s.customers(id,name) VALUES (501,'库存代发'),(502,'兼营订货'),(503,'普通客户');
	INSERT INTO %[1]s.customer_portal_profiles(customer_id,enabled) VALUES (501,true),(502,true),(503,true);
	INSERT INTO %[1]s.customer_service_capabilities(customer_id,capability_code,enabled) VALUES
	(501,'processing',true),(501,'direct_ship',true),(501,'product_order',false),
	(502,'processing',true),(502,'product_order',true),(503,'product_order',true);
	INSERT INTO %[1]s.customer_fulfillment_settings(customer_id,modes_json) VALUES (501,'[{"mode":"stock","enabled":true}]');
	INSERT INTO %[1]s.mini_users(id,openid) VALUES(848,'nav-session');
	INSERT INTO %[1]s.customer_portal_user_bindings(mini_user_id,customer_id,role,status) VALUES(848,501,'owner','approved'),(848,502,'owner','approved'),(848,503,'owner','approved');
	INSERT INTO %[1]s.mini_sessions(token,mini_user_id,current_customer_id,expire_at) VALUES('nav-token',848,501,now()+interval '1 day');
	INSERT INTO %[1]s.bean_list_publications(id,list_type,version_no,status) VALUES (848,'commercial','NAV','published');
	INSERT INTO %[1]s.customer_order_price_table_bindings(customer_id,usage_code,product_type_key,publication_id) VALUES(502,'product_order','commercial',848)`)
	repo := NewRepository(pool, schema)
	service := app.NewService(repo, nil)
	e := echo.New()
	portalhttp.RegisterRoutes(e, portalhttp.Dependencies{CustomerPortal: service})
	check := func(token string, customerID int64, switchTo bool, want string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/mini/me?customer_id=502", nil)
		if switchTo {
			req = httptest.NewRequest(http.MethodPost, "/api/mini/current-customer", strings.NewReader(fmt.Sprintf(`{"customer_id":%d}`, customerID)))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		}
		req.Header.Set(echo.HeaderAuthorization, "Bearer "+token)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status %d: %s", req.URL, rec.Code, rec.Body.String())
		}
		var me struct {
			CustomerID   int64            `json:"current_customer_id"`
			Bound        json.RawMessage  `json:"has_bound_price_table"`
			Capabilities []app.Capability `json:"capabilities"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil {
			t.Fatal(err)
		}
		if me.CustomerID != customerID || string(me.Bound) != want {
			t.Errorf("%s customer=%d has_bound_price_table=%q, want customer=%d flag=%q", req.URL, me.CustomerID, me.Bound, customerID, want)
		}
		if customerID == 501 && !(app.CurrentContext{Capabilities: me.Capabilities}).HasCapability(app.CapabilityProductOrder) {
			t.Fatal("stock ordering capability must remain enabled independently of actual bindings")
		}
	}
	check("nav-token", 501, false, "false")
	check("nav-token", 502, true, "true")
	check("nav-token", 502, false, "true")
	check("nav-token", 503, true, "")
	check("nav-token", 503, false, "")
	exec(`INSERT INTO %[1]s.customer_order_price_table_bindings(customer_id,usage_code,product_type_key,publication_id) VALUES(501,'direct_ship','commercial',848)`)
	check("nav-token", 501, true, "false")
	check("nav-token", 501, false, "false")
	exec(`UPDATE %[1]s.customer_fulfillment_settings SET modes_json='[{"mode":"on_demand","enabled":true}]' WHERE customer_id=501`)
	check("nav-token", 501, false, "true")
	check("nav-token", 502, true, "true")
	check("nav-token", 501, true, "true")

	exec(`INSERT INTO %[1]s.company_employees(name,phone,account_type,department_id,active)
	VALUES('admin','13960009998','internal_employee',(SELECT id FROM %[1]s.company_departments WHERE active LIMIT 1),true);
	INSERT INTO %[1]s.employee_roles(employee_id,role_code) SELECT id,'admin' FROM %[1]s.company_employees WHERE phone='13960009998'`)
	admin, err := repo.CreatePhoneVerifiedLoginSession(ctx, app.CreatePhoneVerifiedLoginSessionCommand{Identify: true, Registration: true, CredentialHash: strings.Repeat("e", 64), OpenID: "nav-test", Phone: "13960009998"})
	if err != nil {
		t.Fatal(err)
	}
	check(admin.Token, 0, false, "")
	for _, start := range []func(context.Context, string, int64) (app.AdminPreviewSession, error){service.StartAdminPreview, service.StartCustomerDelegation} {
		preview, err := start(ctx, admin.Token, 501)
		if err != nil {
			t.Fatal(err)
		}
		check(preview.Token, 501, false, "true")
	}
	exec(`UPDATE %[1]s.customer_service_capabilities SET enabled=false WHERE customer_id=501 AND capability_code='direct_ship'`)
	check("nav-token", 501, false, "false")
	exec(`INSERT INTO %[1]s.customer_order_price_table_bindings(customer_id,usage_code,product_type_key,publication_id) VALUES(501,'product_order','commercial',848)`)
	check("nav-token", 501, false, "true")
	// Simulate a schema from before price table bindings were introduced.
	exec(`ALTER TABLE %[1]s.customer_order_price_table_bindings RENAME TO archived_bindings`)
	check("nav-token", 501, false, "false")
}
