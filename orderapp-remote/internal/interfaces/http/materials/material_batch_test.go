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
	postgresmaterials "orderapp/internal/infrastructure/postgres/materials"
)

func TestMaterialBatchAtomicRetryAndScope(t *testing.T) {
	pool, schema := newProductionFlowTestDB(t)
	ctx := context.Background()
	var owner int64
	if err := pool.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s.customers(name,active) VALUES('批量客户',true) RETURNING id", schema)).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	registerMaterialsAPI(e, materialsapp.NewService(postgresmaterials.NewRepository(pool, schema)))
	post := func(key, body string) *httptest.ResponseRecorder {
		return postMaterialBatch(e, key, body)
	}

	body := fmt.Sprintf(`{"owner_type":"customer","owner_customer_id":%d,"rows":[{"name":"批量生豆 A","unit":"kg","min_level_qty":2,"batch_no":"X-A"},{"name":"批量生豆 B","unit":"kg"}]}`, owner)
	results := make(chan *httptest.ResponseRecorder, 2)
	for i := 0; i < 2; i++ {
		go func() { results <- post("same", body) }()
	}
	var firstID int64
	for i := 0; i < 2; i++ {
		rec := <-results
		if rec.Code != http.StatusOK {
			t.Fatalf("batch status=%d body=%s", rec.Code, rec.Body.String())
		}
		var result MaterialListResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if len(result.Rows) != 2 || result.Rows[0].ID <= 0 || result.Rows[0].ID == result.Rows[1].ID || !strings.HasPrefix(result.Rows[0].Code, "CSTM-") || result.Rows[0].SupplyMode != "customer_supplied" || result.Rows[0].OwnerCustomerID != owner || result.Rows[0].MinLevelQty != 2 || result.Rows[0].BatchNo != "X-A" {
			t.Fatalf("incorrect material response %s", rec.Body.String())
		}
		if i == 1 && firstID != result.Rows[0].ID {
			t.Fatal("duplicate submit created another material")
		}
		firstID = result.Rows[0].ID
	}
	if rec := post("same", strings.Replace(body, "批量生豆 B", "另一个", 1)); rec.Code != http.StatusConflict {
		t.Fatalf("key conflict %d %s", rec.Code, rec.Body.String())
	}
	if rec := post("", body); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing key %d %s", rec.Code, rec.Body.String())
	}
	bad := strings.Replace(body, `"name":"批量生豆 B"`, `"name":"批量生豆 B","supply_mode":"invalid"`, 1)
	if rec := post("recover", bad); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "第 2 行") {
		t.Fatalf("invalid row %d %s", rec.Code, rec.Body.String())
	}
	countMaterials := func(want int) {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT count(*) FROM %s.materials WHERE owner_customer_id=$1", schema), owner).Scan(&n); err != nil || n != want {
			t.Fatalf("material count=%d want=%d err=%v", n, want, err)
		}
	}
	countMaterials(2)
	if rec := post("recover", body); rec.Code != http.StatusOK {
		t.Fatalf("retry after correction %d %s", rec.Code, rec.Body.String())
	}
	countMaterials(4)
}

func postMaterialBatch(e *echo.Echo, key, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/materials/batch", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.Header.Set("Idempotency-Key", key)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestMaterialBatchClassifiesOnlyInBoundCustomersCatalog(t *testing.T) {
	pool, schema := newProductionFlowTestDB(t)
	ctx := context.Background()
	_, err := pool.Exec(ctx, fmt.Sprintf(`
CREATE TABLE %[1]s.customer_product_catalog_nodes(id bigint PRIMARY KEY,customer_id bigint,source_group_id bigint,source_item_id bigint,parent_source_item_id bigint,name text);
CREATE TABLE %[1]s.business_group_assignments(id bigserial PRIMARY KEY,group_id bigint,group_item_id bigint,usage_key text,object_key text,object_id bigint,object_ref text,sort_order int,created_by text,updated_by text);
CREATE TABLE %[1]s.customer_erp_user_bindings(id BIGSERIAL PRIMARY KEY, customer_id BIGINT,employee_id BIGINT,status TEXT);
INSERT INTO %[1]s.customers (id,name,active) VALUES(851,'客户一',true),(852,'客户二',true);
INSERT INTO %[1]s.customer_product_catalog_nodes VALUES(91,851,8,9,0,'生豆'),(92,852,8,9,0,'生豆');
INSERT INTO %[1]s.company_employees(name,phone,account_type,department_id,active) SELECT '批量客户账号','13900000851','channel_customer',id,true FROM %[1]s.company_departments ORDER BY id LIMIT 1;
INSERT INTO %[1]s.customer_erp_user_bindings(customer_id,employee_id,status) SELECT 851,id,'active' FROM %[1]s.company_employees WHERE phone='13900000851';`, schema))
	if err != nil {
		t.Fatal(err)
	}
	var employeeID int64
	if err := pool.QueryRow(ctx, "SELECT employee_id FROM "+schema+".customer_erp_user_bindings LIMIT 1").Scan(&employeeID); err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("employee_id", employeeID)
			c.Set("actor", "批量客户账号")
			return next(c)
		}
	})
	registerMaterialsAPI(e, materialsapp.NewService(postgresmaterials.NewRepository(pool, schema)))
	body := `{"owner_type":"customer","owner_customer_id":851,"rows":[{"name":"生豆甲","unit":"kg","group_id":8,"group_item_id":9,"customer_catalog_node_id":91},{"name":"生豆乙","unit":"kg","group_id":8,"group_item_id":9,"customer_catalog_node_id":91}]}`
	if rec := postMaterialBatch(e, "scope", strings.Replace(body, "851", "852", 1)); rec.Code != http.StatusForbidden {
		t.Fatalf("bound customer mismatch %d %s", rec.Code, rec.Body.String())
	}
	foreign := strings.Replace(body, `"name":"生豆乙","unit":"kg","group_id":8,"group_item_id":9,"customer_catalog_node_id":91`, `"name":"生豆乙","unit":"kg","group_id":8,"group_item_id":9,"customer_catalog_node_id":92`, 1)
	if rec := postMaterialBatch(e, "scope", foreign); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "第 2 行") || !strings.Contains(rec.Body.String(), "分类不属于当前客户") {
		t.Fatalf("other customer's node %d %s", rec.Code, rec.Body.String())
	}
	for _, table := range []string{"materials", "business_group_assignments", "material_batch_requests", "audit_logs WHERE actor='批量客户账号'"} {
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+schema+"."+table).Scan(&count); err != nil || count != 0 {
			t.Fatalf("rollback %s count=%d: %v", table, count, err)
		}
	}
	for i := 0; i < 2; i++ {
		if rec := postMaterialBatch(e, "scope", body); rec.Code != http.StatusOK {
			t.Fatalf("customer group %d %s", rec.Code, rec.Body.String())
		}
	}
	for _, query := range []string{
		"SELECT count(*) FROM " + schema + ".business_group_assignments WHERE group_id=8 AND group_item_id=9 AND usage_key='material_catalog' AND created_by='批量客户账号'",
		"SELECT count(*) FROM " + schema + ".audit_logs WHERE entity_type='material' AND field='owner_customer_id' AND actor='批量客户账号'",
		"SELECT count(*) FROM " + schema + ".audit_logs WHERE action='save_business_group_assignment' AND actor='批量客户账号'",
	} {
		var count int
		if err := pool.QueryRow(ctx, query).Scan(&count); err != nil || count != 2 {
			t.Fatalf("%s returned %d: %v", query, count, err)
		}
	}
}
