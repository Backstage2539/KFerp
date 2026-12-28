package stock

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	stockapp "orderapp/internal/application/stock"
	postgresstock "orderapp/internal/infrastructure/postgres/stock"

	"github.com/labstack/echo/v4"
)

func TestAdjustmentOptionsRequiresWarehouseAndType(t *testing.T) {
	e := echo.New()
	RegisterRoutes(e, Dependencies{Stock: stockapp.NewService(&fakeStockRepo{})})
	for query, want := range map[string]string{
		"warehouse=finished_goods":                  "请选择物料或成品",
		"item_type=material":                        "请选择盘点仓库",
		"item_type=invalid&warehouse=raw_materials": "请选择物料或成品",
	} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/stock/adjustment-options?"+query, nil))
		var body errorResponse
		if rec.Code != http.StatusBadRequest || json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.Error != want {
			t.Errorf("query=%s: status %d body=%s", query, rec.Code, rec.Body.String())
		}
	}
}

func TestAdjustmentOptionsPostgresAPI(t *testing.T) {
	ctx := context.Background()
	pool, schema := newStockHTTPPostgresTestDB(t)
	defer func() {
		_, _ = pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE")
		pool.Close()
	}()
	exec := func(sql string) {
		t.Helper()
		mustExecStockHTTPPostgres(t, ctx, pool, fmt.Sprintf(sql, schema))
	}
	exec(`
CREATE TABLE %[1]s.materials(id bigint primary key,code text,name text,unit text,purchase_price numeric,onhand_g bigint);
CREATE TABLE %[1]s.products(id bigint primary key,sku_code text,name text);
CREATE TABLE %[1]s.production_bom_specs(id bigint primary key,bom_id bigint,name text,inventory_unit text);
CREATE TABLE %[1]s.production_bom_versions(id bigint primary key,bom_id bigint,status text);
CREATE TABLE %[1]s.production_bom_output_bindings(output_type text,output_id bigint,bom_id bigint,bom_version_id bigint,is_default bool);
CREATE TABLE %[1]s.production_bom_version_variants(id bigint primary key,version_id bigint,bom_spec_id bigint,spec_name_snapshot text,inventory_unit text,is_default bool);`)
	if err := postgresstock.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	exec(`
INSERT INTO %[1]s.warehouses(code,kind,customer_id,active) VALUES('client','finished',74,true),('other','finished',75,true),('off','finished',74,false),('empty','finished',74,true);
INSERT INTO %[1]s.warehouses(code,kind,customer_id,active) VALUES('client_raw','raw',74,true);
INSERT INTO %[1]s.materials(id,code,name,unit,owner_customer_id) VALUES
 (1,'M1','来料','kg',0),(2,'M2','滤袋','袋',0),(3,'M3','零余额','件',0),(4,'M4','仅档案','件',0),
 (5,'M5','仅其他仓','袋',0),(6,'M6','货主混用','袋',0),(7,'M7','客户料','袋',74);
INSERT INTO %[1]s.material_batches(id,batch_code,material_id,owner_customer_id,quality_status) VALUES
 (1,'A',1,0,'pass'),(2,'B',1,0,'hold'),(3,'C',2,0,'pass'),(4,'D',3,0,'pass'),(5,'E',5,0,'pass'),
 (6,'F',6,0,'pass'),(7,'G',6,74,'pass'),(8,'H',7,74,'pass');
INSERT INTO %[1]s.material_batch_locations(material_batch_id,batch_code,material_id,warehouse,qty_g,qty_units) VALUES
 (1,'A',1,'raw_materials',1250,0),(1,'A',1,'wip',9000,0),(2,'B',1,'raw_materials',250,0),
 (3,'C',2,'raw_materials',0,13),(4,'D',3,'raw_materials',0,0),(5,'E',5,'wip',0,12),
 (6,'F',6,'raw_materials',0,1),(7,'G',6,'raw_materials',0,2),(8,'H',7,'raw_materials',0,1),
 (8,'H',7,'client_raw',0,2),(3,'C',2,'client_raw',0,3);
INSERT INTO %[1]s.products VALUES(7,'P7','红岩'),(8,'P8','仅档案'),(9,'P9','旧商品'),(10,'P10','其他客户');
INSERT INTO %[1]s.production_bom_versions VALUES(1,5,'archived'),(2,5,'published');
INSERT INTO %[1]s.production_bom_output_bindings VALUES('product',7,5,2,true);
INSERT INTO %[1]s.production_bom_specs VALUES(91,5,'小袋','袋'),(92,5,'大袋','袋'),(93,5,'他仓规格','袋'),(94,5,'旧规格','袋'),(95,5,'散装','kg');
INSERT INTO %[1]s.production_bom_version_variants VALUES
 (191,1,91,'小袋旧版','袋',true),(291,2,91,'227g','袋',true),(292,2,92,'454g','袋',false),
 (293,2,93,'1kg','袋',false),(194,1,94,'旧规格','袋',false),(295,2,95,'计重','kg',false);
INSERT INTO %[1]s.finished_inventory(product_id,bom_spec_id,bom_variant_id,spec_g,warehouse,owner_customer_id,onhand_units) VALUES
 (7,91,191,0,'client',74,99),(7,92,292,0,'client',74,0),(7,93,293,0,'other',75,10),
 (7,94,194,0,'client',74,0),(7,95,295,0,'client',74,0),(9,0,0,227,'client',74,8),
 (10,0,0,227,'client',75,1),(7,91,291,227,'client',74,15);
INSERT INTO %[1]s.stock_batches(batch_code,item_type,item_id,bom_spec_id,bom_variant_id,spec_g,owner_customer_id,remaining_units,remaining_g,quality_status) VALUES
 ('OLD','finished_product',7,91,191,0,74,4,0,'pass'),('NEW','finished_product',7,91,291,0,74,2,0,'reject'),
 ('OTHER','finished_product',7,91,291,0,75,20,0,'pass'),('LEG','finished_product',9,0,0,454,74,2,1000,'pass'),
 ('ZERO','finished_product',9,0,0,0,74,1,0,'pass'),('CONFLICT','finished_product',10,0,0,227,74,1,227,'pass'),
 ('BAD_SPEC','finished_product',7,91,291,227,74,15,3405,'pass');
INSERT INTO %[1]s.stock_ledger_entries(source_batch_code,item_type,item_id,bom_spec_id,bom_variant_id,spec_g,warehouse,owner_customer_id,qty_change_units)
 SELECT batch_code,item_type,item_id,bom_spec_id,bom_variant_id,spec_g,CASE WHEN batch_code='OTHER' THEN 'other' ELSE 'client' END,owner_customer_id,remaining_units FROM %[1]s.stock_batches;
INSERT INTO %[1]s.stock_ledger_entries(source_batch_code,item_type,item_id,bom_spec_id,bom_variant_id,warehouse,source_doc_type,qty_change_units)
 VALUES('OLD','finished_product',7,91,191,'client','sales_order_shipment',-1);
`)
	e := echo.New()
	RegisterRoutes(e, Dependencies{Stock: stockapp.NewService(postgresstock.NewRepository(pool, schema))})
	get := func(kind, warehouse string, status int) []map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/stock/adjustment-options?item_type="+kind+"&warehouse="+warehouse, nil))
		var data struct{ Rows []map[string]any }
		if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &data) != nil || status == 200 && data.Rows == nil {
			t.Fatalf("%s %s: status=%d body=%s", kind, warehouse, rec.Code, rec.Body.String())
		}
		return data.Rows
	}
	get("finished_product", "off", 400)
	get("material", "client", 400)
	get("finished_product", "raw_materials", 400)
	if rows := get("finished_product", "empty", 200); len(rows) != 0 {
		t.Fatalf("empty warehouse: %v", rows)
	}
	mat := get("material", "raw_materials", 200)
	byID := map[float64]map[string]any{}
	for _, row := range mat {
		byID[row["item_id"].(float64)] = row
	}
	m := byID[1]
	if len(mat) != 4 || m["unit_code"] != "kg" || m["item_code"] != "M1" || m["book_qty"] != 1.5 || m["available_qty"] != 1.25 || m["frozen_qty"] != 0.25 || byID[2]["book_qty"] != 13.0 || byID[3]["book_qty"] != 0.0 {
		t.Fatalf("warehouse materials: %v", mat)
	}
	if byID[7]["owner_customer_id"] != 74.0 || byID[7]["book_qty"] != 1.0 || byID[6] != nil {
		t.Fatalf("shared warehouse must honor the material's actual owner: %v", mat)
	}
	if rows := get("material", "client_raw", 200); len(rows) != 1 || rows[0]["item_id"] != 7.0 || rows[0]["owner_customer_id"] != 74.0 || rows[0]["book_qty"] != 2.0 {
		t.Fatalf("customer warehouse counted another owner's material: %v", rows)
	}
	if m["is_weight"] != true || byID[2]["is_weight"] != false {
		t.Errorf("material unit types missing: kg=%v 袋=%v", m["is_weight"], byID[2]["is_weight"])
	}
	finished := get("finished_product", "client", 200)
	specs := map[float64]map[string]any{}
	for _, row := range finished {
		if row["warehouse"] != "client" || row["owner_customer_id"] != 74.0 {
			t.Fatalf("cross warehouse/owner: %v", row)
		}
		id := row["bom_spec_id"].(float64)
		if id > 0 && row["spec_g"] != 0.0 {
			t.Fatalf("a BOM spec with a legacy pack size would shadow valid stock: %v", row)
		}
		if id == 0 {
			id = row["spec_g"].(float64)
		}
		specs[id] = row
	}
	p := specs[91]
	if p["is_weight"] != false || specs[95]["is_weight"] != true {
		t.Errorf("product unit types missing: 袋=%v kg=%v", p["is_weight"], specs[95]["is_weight"])
	}
	if len(finished) != 7 || p["item_name"] != "红岩" || p["item_code"] != "P7" || p["bom_spec_name"] != "227g" || p["is_default"] != true || p["bom_variant_id"] != 291.0 || p["unit_code"] != "袋" || p["book_qty"] != 6.0 || p["available_qty"] != 4.0 || p["frozen_qty"] != 2.0 || p["blocked_reason"] != "" {
		t.Fatalf("warehouse products: %v", finished)
	}
	if specs[92]["book_qty"] != 0.0 || specs[92]["blocked_reason"] != "" || specs[454]["loose_g"] != 92.0 || specs[454]["book_units"] != 2.0 || specs[0]["blocked_reason"] != "" {
		t.Errorf("missing zero/legacy stock: %v", specs)
	}
	for _, id := range []float64{94, 95, 227} {
		if specs[id] == nil || specs[id]["blocked_reason"] == "" {
			t.Errorf("expected unusable spec %v to explain why: %v", id, specs[id])
		}
	}
	exec(`
UPDATE %[1]s.stock_ledger_entries SET owner_customer_id=75 WHERE source_batch_code='OLD' AND qty_change_units>0;
UPDATE %[1]s.stock_batches SET source_doc_type=' manual_adjustment ',qty_units=-1 WHERE batch_code='LEG';`)
	for _, row := range get("finished_product", "client", 200) {
		if row["bom_spec_id"] == 91.0 {
			t.Errorf("mixed-owner lots appeared as countable stock: %v", row)
		}
		if row["spec_g"] == 454.0 && row["blocked_reason"] == "" {
			t.Errorf("legacy reduction needs reconciliation before counting: %v", row)
		}
	}
	exec(`
INSERT INTO %[1]s.materials(id,name,unit) SELECT n,'物料'||n,'件' FROM generate_series(100,600) n;
INSERT INTO %[1]s.material_batches(id,batch_code,material_id) SELECT n,'lot'||n,n FROM generate_series(100,600) n;
INSERT INTO %[1]s.material_batch_locations(material_batch_id,batch_code,material_id,warehouse,qty_units)
 SELECT n,'lot'||n,n,'packaging',1 FROM generate_series(100,600) n;`)
	if n := len(get("material", "packaging", 200)); n != 501 {
		t.Fatalf("warehouse list truncated to %d", n)
	}
}
