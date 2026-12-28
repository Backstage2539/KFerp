package materials

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	materialsapp "orderapp/internal/application/materials"
	materialspg "orderapp/internal/infrastructure/postgres/materials"
)

func TestMaterialClassificationReadNodesOnlyAndBoundScope(t *testing.T) {
	pool, schema := newProductionFlowTestDB(t)
	ctx := context.Background()
	_, err := pool.Exec(ctx, fmt.Sprintf(`
CREATE TABLE %[1]s.customer_product_catalog_nodes(id bigint PRIMARY KEY,customer_id bigint,source_group_id bigint,source_item_id bigint,parent_source_item_id bigint,name text,code text,sort_order int);
CREATE TABLE %[1]s.business_groups(id bigint PRIMARY KEY,name text,code text,active boolean);
CREATE TABLE %[1]s.business_group_usages(group_id bigint,usage_key text,active boolean);
CREATE TABLE %[1]s.business_group_assignments(group_id bigint,group_item_id bigint,usage_key text,object_key text,object_id bigint,object_ref text DEFAULT '');
CREATE TABLE %[1]s.customer_erp_user_bindings(id bigserial PRIMARY KEY, customer_id bigint,employee_id bigint,status text);
INSERT INTO %[1]s.customers(id,name,active) VALUES(851,'客户甲',true),(852,'客户乙',true),(853,'停用客户',false),(854,'客户丙',true),(855,'客户丁',true);
INSERT INTO %[1]s.customer_product_catalog_nodes VALUES(91,851,8,9,0,'生豆甲','A',1),(92,852,8,9,0,'生豆乙','B',1),(93,854,10,11,0,'包材','C',1);
INSERT INTO %[1]s.business_groups VALUES(8,'商品组','goods',true),(10,'物料组','materials',true);
INSERT INTO %[1]s.business_group_usages VALUES(8,'product_catalog',true),(8,'material_catalog',false),(10,'material_catalog',true);
INSERT INTO %[1]s.materials(id,code,name,owner_customer_id) VALUES(1,'M1','乙的生豆',852),(2,'M2','丙的包材',854),(3,'M3','丁的包材',855);
INSERT INTO %[1]s.business_group_assignments(group_id,group_item_id,usage_key,object_key,object_id) VALUES(8,9,'material_catalog','material',1),(10,11,'material_catalog','material',2),(8,9,'material_catalog','material',3);
INSERT INTO %[1]s.company_employees(name,phone,account_type,department_id,active) SELECT '客户账号','13900000851','channel_customer',id,true FROM %[1]s.company_departments ORDER BY id LIMIT 1;
INSERT INTO %[1]s.customer_erp_user_bindings(customer_id,employee_id,status) SELECT 851,id,'active' FROM %[1]s.company_employees WHERE phone='13900000851';`, schema))
	if err != nil {
		t.Fatal(err)
	}
	var employeeID int64
	if err := pool.QueryRow(ctx, "SELECT employee_id FROM "+schema+".customer_erp_user_bindings LIMIT 1").Scan(&employeeID); err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	var actorID int64
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("employee_id", actorID)
			c.Set("actor", "物料管理员")
			return next(c)
		}
	})
	registerMaterialsAPI(e, materialsapp.NewService(materialspg.NewRepository(pool, schema)))
	request := func(method, customer, body string, status int) map[string]json.RawMessage {
		t.Helper()
		req := httptest.NewRequest(method, "/api/materials/customer-classifications?customer_id="+customer, strings.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("customer %s returned %d want %d: %s", customer, rec.Code, status, rec.Body)
		}
		payload := make(map[string]json.RawMessage)
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		return payload
	}
	get := func(customer string, status int) map[string]json.RawMessage {
		t.Helper()
		return request(http.MethodGet, customer, "", status)
	}
	put := func(customer, mode string, status int) map[string]json.RawMessage {
		t.Helper()
		return request(http.MethodPut, customer, fmt.Sprintf(`{"mode":%q}`, mode), status)
	}
	checkMode := func(result map[string]json.RawMessage, expected string) {
		t.Helper()
		if string(result["mode"]) != fmt.Sprintf("%q", expected) {
			t.Fatalf("expected mode %s, got %s", expected, result)
		}
	}
	get("", http.StatusBadRequest)
	checkMode(get("852", http.StatusOK), "customer")
	checkMode(get("854", http.StatusOK), "default")
	checkMode(get("855", http.StatusOK), "default")
	actorID = employeeID
	result := get("851", http.StatusOK)
	var nodes []struct{ ID int64 }
	if string(result["configured"]) != "false" || json.Unmarshal(result["nodes"], &nodes) != nil || len(nodes) != 1 || nodes[0].ID != 91 {
		t.Fatalf("unexpected material classifications: %s", result)
	}
	checkMode(result, "default")
	get("852", http.StatusForbidden)
	put("851", "customer", http.StatusForbidden)
	put("852", "default", http.StatusForbidden)
	if _, err := pool.Exec(ctx, "UPDATE "+schema+".customer_erp_user_bindings SET status='disabled'"); err != nil {
		t.Fatal(err)
	}
	get("852", http.StatusForbidden)
	put("851", "customer", http.StatusForbidden)
	actorID = 0
	for _, id := range []string{"", "0", "853", "999"} {
		put(id, "default", http.StatusBadRequest)
		get(id, http.StatusBadRequest)
	}
	put("852", "all", http.StatusBadRequest)
	put("852", "", http.StatusBadRequest)
	count := func(query string, want int) {
		t.Helper()
		var got int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+schema+"."+query).Scan(&got); err != nil || got != want {
			t.Fatalf("count %s got %d want %d err %v", query, got, want, err)
		}
	}
	count("customer_material_classification_settings", 0)
	count("audit_logs WHERE action='save_material_classification_mode'", 0)
	checkMode(put("852", "default", http.StatusOK), "default")
	saved := get("852", http.StatusOK)
	checkMode(saved, "default")
	if string(saved["configured"]) != "true" {
		t.Fatalf("saved preference not marked as configured: %s", saved)
	}
	checkMode(put("851", "customer", http.StatusOK), "customer")
	checkMode(get("851", http.StatusOK), "customer")
	checkMode(put("851", "default", http.StatusOK), "default")
	checkMode(get("851", http.StatusOK), "default")
	checkMode(get("852", http.StatusOK), "default")
	count("customer_material_classification_settings", 2)
	count("audit_logs WHERE action='save_material_classification_mode'", 3)
	count(`audit_logs WHERE actor='物料管理员' AND entity_type='customer_material_classification' AND entity_id=852
		AND field='material_classification_mode' AND old_value='customer' AND new_value='default'
		AND meta->>'customer_id'='852' AND meta->>'customer_name'='客户乙' AND meta->>'mode'='default'`, 1)
	count("customer_product_catalog_nodes", 3)
	count("business_group_assignments WHERE group_id=8 AND group_item_id=9 AND object_id=1", 1)
	if _, err := pool.Exec(ctx, "ALTER TABLE "+schema+".audit_logs ADD CONSTRAINT fail_mode_audit CHECK(action <> 'save_material_classification_mode') NOT VALID"); err != nil {
		t.Fatal(err)
	}
	put("852", "customer", http.StatusInternalServerError)
	checkMode(get("852", http.StatusOK), "default")
}
