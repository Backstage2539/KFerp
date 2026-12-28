package customerfulfillment

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerfulfillment"
	fulfillmenthttp "orderapp/internal/interfaces/http/customerfulfillment"
)

func TestFulfillmentSettingsHTTPDisplaysOnlyCurrentBoundWarehouse(t *testing.T) {
	pool, schema := seedPR703StockProduct(t)
	ctx := context.Background()
	repo := NewRepository(pool, schema)
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(sql, schema)); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO %[1]s.customer_portal_profiles(customer_id,enabled,capability_template_key) VALUES(501,true,'public_sku_direct_ship');
		INSERT INTO %[1]s.company_employees(id,name,phone,account_type,department_id,active) VALUES(838,'客户账号','13900000838','channel_customer',(SELECT id FROM %[1]s.company_departments ORDER BY id LIMIT 1),true);
		UPDATE %[1]s.warehouses SET name='喜沁仓库' WHERE code='DEV-E2E-A1'`)
	if _, err := repo.UpsertCustomerERPBinding(ctx, app.UpsertCustomerERPBindingCommand{CustomerID: 501, EmployeeID: 838, Role: "customer", Status: "active", Actor: "test"}); err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("employee_id", int64(838))
			return next(c)
		}
	})
	fulfillmenthttp.RegisterRoutes(e, fulfillmenthttp.Dependencies{CustomerFulfillment: app.NewService(repo)})
	const internal = "/api/customer-fulfillment/501/settings"
	const portal = "/api/customer-processing/portal/direct-ship/settings?customer_id=502"
	get := func(path string) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		var data struct {
			CustomerID int64            `json:"customer_id"`
			Modes      []map[string]any `json:"modes"`
		}
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &data) != nil || data.CustomerID != 501 || len(data.Modes) != 2 {
			t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "客户B成品仓") || strings.Contains(rec.Body.String(), "客户A成品仓2") || data.Modes[1]["warehouse_name"] != nil {
			t.Fatalf("unrelated warehouse exposed: %s", rec.Body.String())
		}
		return data.Modes[0]
	}
	for _, path := range []string{internal, portal} {
		mode := get(path)
		if mode["warehouse_code"] != "DEV-E2E-A1" || mode["warehouse_name"] != "喜沁仓库" || mode["warehouse_is_virtual"] != true {
			t.Errorf("GET %s virtual warehouse: %+v", path, mode)
		}
	}
	exec(`UPDATE %[1]s.warehouses SET name='客户实体仓',is_virtual=false WHERE code='DEV-E2E-A1'`)
	if mode := get(internal); mode["warehouse_name"] != "客户实体仓" || mode["warehouse_is_virtual"] != false {
		t.Errorf("physical warehouse after rename: %+v", mode)
	}
	// A client replaying a previous GET cannot write warehouse metadata into settings.
	var draft app.FulfillmentSettings
	if err := json.Unmarshal([]byte(`{"customer_id":501,"modes":[{"mode":"stock","enabled":true,"fee_configured":true,"warehouse_code":"DEV-E2E-A1","warehouse_name":"伪造仓名","warehouse_is_virtual":true}]}`), &draft); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SaveFulfillmentSettings(ctx, app.SaveFulfillmentSettingsCommand{Settings: draft, ExpectedRevision: 1, Actor: "test"}); err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT modes_json::text FROM %s.customer_fulfillment_settings WHERE customer_id=501`, schema)).Scan(&stored); err != nil || strings.Contains(stored, "warehouse_name") || strings.Contains(stored, "warehouse_is_virtual") {
		t.Fatalf("warehouse display metadata persisted: %s, %v", stored, err)
	}
	for _, update := range []string{"active=false", "active=true,kind='raw'", "kind='finished',customer_id=502"} {
		exec(`UPDATE %[1]s.warehouses SET ` + update + ` WHERE code='DEV-E2E-A1'`)
		if mode := get(portal); mode["warehouse_name"] != nil || mode["warehouse_is_virtual"] != nil {
			t.Errorf("unavailable warehouse exposed after %s: %+v", update, mode)
		}
	}
}
