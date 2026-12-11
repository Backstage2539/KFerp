package materials

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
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
CREATE TABLE %[1]s.customer_erp_user_bindings(id bigserial PRIMARY KEY, customer_id bigint,employee_id bigint,status text);
INSERT INTO %[1]s.customers(id,name,active) VALUES(851,'客户甲',true),(852,'客户乙',true);
INSERT INTO %[1]s.customer_product_catalog_nodes VALUES(91,851,8,9,0,'生豆甲','A',1),(92,852,8,9,0,'生豆乙','B',1);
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
		return func(c echo.Context) error { c.Set("employee_id", actorID); return next(c) }
	})
	registerMaterialsAPI(e, materialsapp.NewService(materialspg.NewRepository(pool, schema)))
	request := func(customer string, status int) map[string]json.RawMessage {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/materials/customer-classifications?customer_id="+customer, nil)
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
	request("", http.StatusBadRequest)
	request("852", http.StatusOK)
	actorID = employeeID
	result := request("851", http.StatusOK)
	var nodes []struct{ ID int64 }
	if len(result) != 1 || json.Unmarshal(result["nodes"], &nodes) != nil || len(nodes) != 1 || nodes[0].ID != 91 {
		t.Fatalf("unexpected material classifications: %s", result)
	}
	request("852", http.StatusForbidden)
	if _, err := pool.Exec(ctx, "UPDATE "+schema+".customer_erp_user_bindings SET status='disabled'"); err != nil {
		t.Fatal(err)
	}
	request("852", http.StatusForbidden)
}
