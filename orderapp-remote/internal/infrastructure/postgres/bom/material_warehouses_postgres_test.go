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
			('finished','成品',41,true,'finished',true,70),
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
			(91,9,'a',0,1),(21,2,'b',0,1),(71,7,'raw',0,0);
	`, schema))
	if err != nil {
		t.Fatal(err)
	}

	e := echo.New()
	bomhttp.RegisterRoutes(e, bomhttp.Dependencies{Bom: bomapp.NewService(NewRepository(pool, schema))})
	get := func(url string) []byte {
		t.Helper()
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status=%d body=%s", url, rec.Code, rec.Body.String())
		}
		return rec.Body.Bytes()
	}

	const raw = `{"code":"raw","name":"原料仓","customer_id":0,"is_virtual":false,"kind":"raw","material_ids":[]}`
	for _, tc := range []struct {
		owner int
		want  string
	}{
		{41, `[{"code":"a","name":"甲包材","customer_id":41,"is_virtual":true,"kind":"packaging","material_ids":[1,5]},
			{"code":"shared","name":"公共仓","customer_id":0,"is_virtual":false,"kind":"packaging","material_ids":[1,3]},` + raw + `]`},
		{42, `[{"code":"b","name":"乙原料","customer_id":42,"is_virtual":true,"kind":"raw_materials","material_ids":[2]},
			{"code":"shared","name":"公共仓","customer_id":0,"is_virtual":false,"kind":"packaging","material_ids":[2,3]},` + raw + `]`},
		{0, `[{"code":"shared","name":"公共仓","customer_id":0,"is_virtual":false,"kind":"packaging","material_ids":[3]},` + raw + `]`},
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
	if _, err := pool.Exec(ctx, fmt.Sprintf("UPDATE %s.warehouses SET active=false", schema)); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(get("/api/bom/material-warehouses?owner_customer_id=41"))); got != "[]" {
		t.Errorf("no active warehouses: got %s want []", got)
	}
}
