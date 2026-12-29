package bom

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	bomapp "orderapp/internal/application/bom"
	bomhttp "orderapp/internal/interfaces/http/bom"
)

func TestBOMMaterialWarehousesPostgresAPI(t *testing.T) {
	ctx, pool, schema := newPR600BomMaintenanceTestDB(t)
	_, err := pool.Exec(ctx, fmt.Sprintf(`
		CREATE TABLE %[1]s.warehouses(code text PRIMARY KEY,name text,customer_id bigint,is_virtual boolean,kind text,active boolean,sort_order int);
		CREATE TABLE %[1]s.material_batches(id bigint PRIMARY KEY,material_id bigint,owner_customer_id bigint,quality_status text);
		CREATE TABLE %[1]s.material_batch_locations(material_batch_id bigint,material_id bigint,warehouse text,qty_g bigint,qty_units bigint,PRIMARY KEY(material_batch_id,warehouse));
		INSERT INTO %[1]s.warehouses VALUES
			('shared','公共仓',0,false,'packaging',true,10),
			('raw','原料仓',0,false,'raw',true,20),
			('a','甲包材',41,true,'packaging',true,30),
			('b','乙原料',42,true,'raw_materials',true,40),
			('inactive','已停用',41,true,'packaging',false,50),
			('unbound','未绑定',0,true,'packaging',true,60),
			('finished','甲成品',41,true,'finished',true,70),
			('finished_b','乙成品',42,true,'customer_finished',true,71),
			('public_finished','公共成品',0,false,'shared_finished',true,72),
			('loss','损耗',0,false,'loss',true,80),
			('wip','在制',0,false,'wip',true,90);
		INSERT INTO %[1]s.materials(id,code,name,kind,unit,cost_unit,owner_customer_id) VALUES
			(1,'M1','同名包材','pack','个','个',41),
			(2,'M2','同名包材','pack','个','个',42),
			(3,'M3','同名包材','pack','个','个',0),
			(4,'M4','已停用','pack','个','个',41),
			(5,'M5','冻结库存','other','kg','kg',41),
			(6,'M6','批次归属不同','pack','个','个',41),
			(7,'M7','零库存','pack','个','个',41),
			(8,'M8','从未入库','pack','个','个',41),
			(9,'M9','批次物料不同','pack','个','个',41);
		UPDATE %[1]s.materials SET deprecated_at=now() WHERE id=4;
		INSERT INTO %[1]s.material_batches VALUES
			(11,1,41,'normal'),(12,1,41,'normal'),(21,2,42,'normal'),(31,3,0,'normal'),
			(41,4,41,'normal'),(51,5,41,'hold'),(61,6,42,'normal'),(71,7,41,'normal'),
			(72,7,41,'normal'),(91,8,41,'normal');
		INSERT INTO %[1]s.material_batch_locations VALUES
			(11,1,'shared',0,1),(21,2,'shared',0,1),(31,3,'shared',0,1),
			(11,1,'a',0,1),(12,1,'a',0,2),(21,2,'a',0,1),(31,3,'a',0,1),
			(41,4,'a',0,1),(51,5,'a',500,0),(61,6,'a',0,1),(71,7,'a',0,4),(72,7,'a',0,-4),
			(91,9,'a',0,1),(21,2,'b',0,1),(71,7,'raw',0,0),(11,1,'finished',0,1);
	`, schema))
	if err != nil {
		t.Fatal(err)
	}

	_, err = pool.Exec(ctx, fmt.Sprintf(`
		ALTER TABLE %[1]s.products ADD COLUMN IF NOT EXISTS parent_product_id bigint DEFAULT 0;
		ALTER TABLE %[1]s.products ADD COLUMN IF NOT EXISTS product_kind text DEFAULT 'roasted_bean';
		ALTER TABLE %[1]s.products ADD COLUMN IF NOT EXISTS roast_level text, ADD COLUMN IF NOT EXISTS drip_bag_grams numeric, ADD COLUMN IF NOT EXISTS drip_box_bag_count int;
		CREATE TABLE %[1]s.order_items(order_id bigint,product_id bigint);
		CREATE TABLE %[1]s.orders(id bigint,is_void boolean);
		INSERT INTO %[1]s.customers(id,name) VALUES (41,'甲'),(42,'乙');
		INSERT INTO %[1]s.product_unit_definitions(code) VALUES ('袋'),('kg'),('个') ON CONFLICT DO NOTHING;
		CREATE TABLE %[1]s.stock_batches(
			batch_code text PRIMARY KEY, item_id bigint, bom_spec_id bigint, owner_customer_id bigint,
			remaining_units bigint,remaining_g bigint DEFAULT 0, spec_g bigint DEFAULT 0,
			item_type text DEFAULT 'finished_product',bom_variant_id bigint DEFAULT 0);
		CREATE TABLE %[1]s.stock_ledger_entries(
			id bigserial PRIMARY KEY, source_batch_code text, item_id bigint, bom_spec_id bigint, owner_customer_id bigint,
			warehouse text,source_batch_id text DEFAULT '',spec_g bigint DEFAULT 0,item_type text DEFAULT 'finished_product');
		CREATE TABLE %[1]s.finished_inventory(
			product_id bigint, bom_spec_id bigint, owner_customer_id bigint, warehouse text, onhand_units bigint,
			onhand_loose_g bigint DEFAULT 0, spec_g bigint DEFAULT 0, bom_variant_id bigint DEFAULT 0);
		INSERT INTO %[1]s.products(id,name,customer_id,active,product_kind,parent_product_id) VALUES
			(101,'同名',41,true,'drip_bag',0),(102,'同名',42,true,'drip_bag',0),(103,'公用',0,true,'drip_bag',0),
			(104,'已停用',41,false,'drip_bag',0),(105,'生豆',41,true,'green_bean',0),(106,'子商品',41,true,'drip_bag',101);
		INSERT INTO %[1]s.production_boms(id,code,name,output_type,output_product_id,status)
			SELECT id+100,'B-'||id,name,'product',id,'active' FROM %[1]s.products;
		INSERT INTO %[1]s.production_bom_versions(id,bom_id,version_no,status,published_at)
			SELECT id+100,id,'V1','published',now() FROM %[1]s.production_boms;
		INSERT INTO %[1]s.production_bom_output_bindings(output_type,output_id,bom_id,bom_version_id,is_default)
			SELECT 'product',id,id+100,id+200,true FROM %[1]s.products;
		INSERT INTO %[1]s.production_bom_specs(id,bom_id,code,spec_key,name,inventory_unit)
			SELECT id+400,id+100,'S-'||id,'bag','袋装','袋' FROM %[1]s.products;
		INSERT INTO %[1]s.production_bom_specs(id,bom_id,code,spec_key,name,inventory_unit) VALUES
			(511,201,'S-511','weight','散装','kg'),(512,201,'S-512','expired','旧规格','袋'),
			(513,201,'S-513','ledger','台账不符','袋'),(514,201,'S-514','zero','零库存','袋'),
			(515,201,'S-515','loose','历史克重','袋'),(516,201,'S-516','other','其他仓','袋');
		INSERT INTO %[1]s.production_bom_version_variants(id,version_id,bom_spec_id,spec_name_snapshot,inventory_unit)
			SELECT id+100,bom_id+100,id,CASE WHEN id=501 THEN '当前袋装' ELSE name END,inventory_unit
			FROM %[1]s.production_bom_specs WHERE id<>512;

		INSERT INTO %[1]s.stock_batches(batch_code,item_id,bom_spec_id,owner_customer_id,remaining_units) VALUES
			('moved',101,501,41,2),('split',101,501,41,1),('transferred',103,503,41,1),
			('mismatch',101,513,41,1),('empty',101,514,41,0),('hidden',101,516,41,1);
		INSERT INTO %[1]s.stock_ledger_entries(source_batch_code,item_id,bom_spec_id,owner_customer_id,warehouse,source_batch_id) VALUES
			('moved',101,501,41,'public_finished',''),('moved',101,501,41,'finished',''),
			('split',101,501,41,'finished',''),('',103,503,41,'finished','transferred'),
			('mismatch',101,513,41,'finished',''),('mismatch',101,513,42,'finished_b',''),
			('empty',101,514,41,'finished',''),('hidden',101,516,41,'finished',''),('hidden',101,516,41,'wip','');
		INSERT INTO %[1]s.finished_inventory(product_id,bom_spec_id,owner_customer_id,warehouse,onhand_units,onhand_loose_g,spec_g) VALUES
			(101,501,41,'public_finished',3,0,0),(101,511,41,'finished',0,300,0),
			(102,502,42,'finished_b',1,0,0),(103,503,0,'public_finished',1,0,0),
			(101,512,41,'finished',1,0,0),(101,0,41,'finished',1,0,227),(101,515,41,'finished',1,0,227),
			(101,502,41,'finished',1,0,0),(102,502,41,'finished',1,0,0),(103,503,0,'finished',1,0,0),
			(104,504,41,'finished',1,0,0),(105,505,41,'finished',1,0,0),(106,506,41,'finished',1,0,0),
			(101,514,41,'finished',0,0,0),(101,516,41,'shared',1,0,0),(101,511,0,'public_finished',1,0,0);
	`, schema))
	if err != nil {
		t.Fatal(err)
	}

	e := echo.New()
	bomhttp.RegisterRoutes(e, bomhttp.Dependencies{Bom: bomapp.NewService(NewRepository(pool, schema))})
	request := func(t *testing.T, method, url, body string) []byte {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, url, strings.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s: status=%d body=%s", method, url, rec.Code, rec.Body.String())
		}
		return rec.Body.Bytes()
	}
	get := func(url string) []byte { return request(t, http.MethodGet, url, "") }

	const raw = `{"code":"raw","name":"原料仓","customer_id":0,"is_virtual":false,"kind":"raw","material_ids":[],"product_specs":[]}`
	const factory = `{"product_id":103,"bom_spec_id":503,"bom_spec_name":"袋装","inventory_unit":"袋"}`
	const sharedFinished = `{"code":"public_finished","name":"公共成品","customer_id":0,"is_virtual":false,"kind":"shared_finished","material_ids":[],"product_specs":[` + factory + `]}`
	for _, tc := range []struct {
		owner int
		want  string
	}{
		{41, `[{"code":"a","name":"甲包材","customer_id":41,"is_virtual":true,"kind":"packaging","material_ids":[1,5],"product_specs":[]},
			{"code":"finished","name":"甲成品","customer_id":41,"is_virtual":true,"kind":"finished","material_ids":[],"product_specs":[
				{"product_id":101,"bom_spec_id":501,"bom_spec_name":"当前袋装","inventory_unit":"袋"},
				{"product_id":101,"bom_spec_id":511,"bom_spec_name":"散装","inventory_unit":"kg"},` + factory + `]},
			{"code":"shared","name":"公共仓","customer_id":0,"is_virtual":false,"kind":"packaging","material_ids":[1,3],"product_specs":[]},` + raw + `,` + sharedFinished + `]`},
		{42, `[{"code":"b","name":"乙原料","customer_id":42,"is_virtual":true,"kind":"raw_materials","material_ids":[2],"product_specs":[]},
			{"code":"finished_b","name":"乙成品","customer_id":42,"is_virtual":true,"kind":"customer_finished","material_ids":[],"product_specs":[
				{"product_id":102,"bom_spec_id":502,"bom_spec_name":"袋装","inventory_unit":"袋"}]},
			{"code":"shared","name":"公共仓","customer_id":0,"is_virtual":false,"kind":"packaging","material_ids":[2,3],"product_specs":[]},` + raw + `,` + sharedFinished + `]`},
		{0, `[{"code":"shared","name":"公共仓","customer_id":0,"is_virtual":false,"kind":"packaging","material_ids":[3],"product_specs":[]},` + raw + `,` + sharedFinished + `]`},
	} {
		response := get(fmt.Sprintf("/api/bom/material-warehouses?owner_customer_id=%d", tc.owner))
		var got, want any
		if err := json.Unmarshal(response, &got); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(tc.want), &want); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("owner %d: got %s want %s", tc.owner, response, tc.want)
		}
	}

	var catalog []bomapp.Option
	if err := json.Unmarshal(get("/api/bom/materials"), &catalog); err != nil {
		t.Fatal(err)
	}
	available := map[int64]bool{}
	for _, item := range catalog {
		available[item.ID] = true
	}
	if !available[7] || !available[8] || available[4] {
		t.Fatalf("unfiltered catalog = %v", available)
	}
	t.Run("publish mixed components from customer warehouse", func(t *testing.T) {
		var template bomapp.ProductionBomSpecTemplate
		response := request(t, http.MethodPost, "/api/production-bom-spec-templates", `{"owner_customer_id":41,"name":"客户组合"}`)
		if err := json.Unmarshal(response, &template); err != nil || len(template.Versions) != 1 {
			t.Fatalf("create template: %s, %v", response, err)
		}
		path := fmt.Sprintf("/api/production-bom-spec-template-versions/%d", template.Versions[0].ID)
		request(t, http.MethodPut, path+"/draft", `{"variants":[{"spec_key":"bag","name":"组合","inventory_unit":"袋","is_default":true,"logistics_weight_g":100,
			"items":[{"is_main_input":true,"component_type":"material","consume_unit":"main_input_unit","qty_per_unit":0.1},
				{"component_type":"material","material_id":1,"consume_unit":"个","qty_per_unit":1},
				{"component_type":"product","component_product_id":101,"component_bom_spec_id":501,"consume_unit":"袋","qty_per_unit":1},
				{"component_type":"product","component_product_id":103,"component_bom_spec_id":503,"consume_unit":"袋","qty_per_unit":1}]}]}`)
		request(t, http.MethodPost, path+"/publish", "")
		var saved bomapp.ProductionBomSpecTemplate
		detail := fmt.Sprintf("/api/production-bom-spec-templates/%d?owner_customer_id=41&version_id=%d", template.ID, template.Versions[0].ID)
		if err := json.Unmarshal(request(t, http.MethodGet, detail, ""), &saved); err != nil || len(saved.Variants) != 1 {
			t.Fatalf("published template: %+v, %v", saved, err)
		}
		items := saved.Variants[0].Items
		if len(items) != 4 || items[1].MaterialID != 1 || items[2].ComponentProductID != 101 || items[2].ComponentBomSpecID != 501 ||
			items[3].ComponentProductID != 103 || items[3].ComponentBomSpecID != 503 || items[3].RequiresReplacement {
			t.Fatalf("published components: %+v", items)
		}
	})
	// Keep all stock in place. None of the three products has a usable default version now.
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		UPDATE %[1]s.production_bom_output_bindings SET is_default=false WHERE output_id=101;
		UPDATE %[1]s.production_bom_versions SET status='draft',published_at=NULL WHERE id=302;
		UPDATE %[1]s.production_boms SET status='inactive' WHERE id=203;
	`, schema)); err != nil {
		t.Fatal(err)
	}
	for _, owner := range []int{41, 42} {
		var warehouses []bomapp.MaterialWarehouse
		if err := json.Unmarshal(get(fmt.Sprintf("/api/bom/material-warehouses?owner_customer_id=%d", owner)), &warehouses); err != nil {
			t.Fatal(err)
		}
		for _, warehouse := range warehouses {
			if len(warehouse.ProductSpecs) != 0 {
				t.Errorf("warehouse %s returned unavailable specs: %v", warehouse.Code, warehouse.ProductSpecs)
			}
		}
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf("UPDATE %s.warehouses SET active=false", schema)); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(get("/api/bom/material-warehouses?owner_customer_id=41"))); got != "[]" {
		t.Errorf("no active warehouses: got %s want []", got)
	}
}
