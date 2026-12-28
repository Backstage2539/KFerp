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
	catalogapp "orderapp/internal/application/catalog"
	materialsapp "orderapp/internal/application/materials"
	catalogpg "orderapp/internal/infrastructure/postgres/catalog"
	materialspg "orderapp/internal/infrastructure/postgres/materials"
	cataloghttp "orderapp/internal/interfaces/http/catalog"
)

func TestCustomerDefaultMaterialGroupBatchAndMove(t *testing.T) {
	pool, s := newProductionFlowTestDB(t)
	ctx := context.Background()
	_, err := pool.Exec(ctx, fmt.Sprintf(`
INSERT INTO %[1]s.customers(id,name,active) VALUES(851,'甲',true),(852,'乙',true);
CREATE TABLE %[1]s.business_groups(id bigint PRIMARY KEY,code text,name text,active boolean,sort_order int);
CREATE TABLE %[1]s.business_group_usages(group_id bigint,usage_key text,active boolean);
CREATE TABLE %[1]s.business_group_items(id bigint PRIMARY KEY,group_id bigint,parent_id bigint,name text,active boolean,sort_order int);
CREATE TABLE %[1]s.business_group_assignments(id bigserial PRIMARY KEY,group_id bigint,group_item_id bigint,usage_key text,object_key text,object_id bigint,object_ref text,sort_order int,created_by text,updated_by text);
CREATE TABLE %[1]s.customer_product_catalog_nodes(id bigint PRIMARY KEY,customer_id bigint,source_group_id bigint,source_item_id bigint,parent_source_item_id bigint,name text);
INSERT INTO %[1]s.business_groups VALUES(10,'beans','生豆',true,1),(20,'coffee','商品豆',true,2),(30,'inactive','停用',false,3),(40,'default_inventory','库存',true,4);
INSERT INTO %[1]s.business_group_usages VALUES(10,'material_catalog',true),(20,'product_catalog',true),(30,'material_catalog',true),(40,'material_catalog',true);
INSERT INTO %[1]s.business_group_items VALUES(11,10,0,'水洗',true,1),(12,10,0,'日晒',true,2),(13,10,0,'旧',false,3),(21,20,0,'商品',true,1);
INSERT INTO %[1]s.customer_product_catalog_nodes VALUES(301,851,20,21,0,'商品'),(302,852,10,11,0,'其他客户');
`, s))
	if err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error { c.Set("basic_auth_admin", true); return next(c) }
	})
	registerMaterialsAPI(e, materialsapp.NewService(materialspg.NewRepository(pool, s)))
	cataloghttp.RegisterRoutes(e, cataloghttp.Dependencies{Catalog: catalogapp.NewService(catalogpg.NewRepository(pool, s))})
	const body = `{"owner_type":"customer","owner_customer_id":851,"rows":[{"name":"甲料","unit":"kg","group_id":10,"group_item_id":11,"use_default_material_group":true},{"name":"根分组","unit":"kg","group_id":10,"use_default_material_group":true}]}`
	rec := postMaterialBatch(e, "batch", body)
	var result MaterialListResponse
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &result) != nil || len(result.Rows) != 2 || result.Rows[0].OwnerCustomerID != 851 {
		t.Fatalf("default batch %d %s", rec.Code, rec.Body)
	}
	bad := strings.Replace(body, `"group_id":10,"use_default`, `"group_id":20,"use_default`, 1)
	if rec = postMaterialBatch(e, "bad", bad); rec.Code != 400 || !strings.Contains(rec.Body.String(), "第 2 行") {
		t.Fatalf("unexpected product group batch %d %s", rec.Code, rec.Body)
	}
	move := func(owner, group, item, node, status int) {
		t.Helper()
		payload := fmt.Sprintf(`{"usage_key":"material_catalog","object_key":"material","object_id":%d,"owner_customer_id":%d,"group_id":%d,"group_item_id":%d,"customer_catalog_node_id":%d,"use_default_material_group":true}`, result.Rows[0].ID, owner, group, item, node)
		req := httptest.NewRequest(http.MethodPost, "/api/business-group-assignments", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("move %s: %d %s", payload, rec.Code, rec.Body)
		}
	}
	if _, err = pool.Exec(ctx, "INSERT INTO "+s+".customer_material_classification_settings(customer_id,mode,updated_by) VALUES (851,'customer','test')"); err != nil {
		t.Fatal(err)
	}
	move(851, 10, 12, 0, 400)
	if rec = postMaterialBatch(e, "stale", body); rec.Code != 400 || !strings.Contains(rec.Body.String(), "分组来源") {
		t.Fatalf("stale source batch %d %s", rec.Code, rec.Body)
	}
	if _, err = pool.Exec(ctx, "UPDATE "+s+".customer_material_classification_settings SET mode='default' WHERE customer_id=851"); err != nil {
		t.Fatal(err)
	}
	move(851, 10, 12, 0, 200)
	move(852, 10, 11, 0, 400)
	move(851, 10, 11, 302, 400)
	move(851, 20, 21, 0, 400)
	move(851, 30, 0, 0, 400)
	move(851, 40, 0, 0, 400)
	move(851, 10, 13, 0, 400)
	move(851, 10, 21, 0, 400)
	if _, err = pool.Exec(ctx, "UPDATE "+s+".business_group_usages SET active=false WHERE group_id=10"); err != nil {
		t.Fatal(err)
	}
	move(851, 10, 11, 0, 400)
	var ok bool
	err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT
        (SELECT count(*) FROM %[1]s.materials WHERE owner_customer_id=851)=2
        AND (SELECT count(*) FROM %[1]s.business_group_assignments WHERE group_id=10 AND group_item_id IN (0,12))=2
        AND (SELECT count(*) FROM %[1]s.customer_product_catalog_nodes)=2
        AND (SELECT count(*) FROM %[1]s.audit_logs WHERE action='save_business_group_assignment')=3`, s)).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("unexpected assignments, audit or ownership after move: %v", err)
	}
}
