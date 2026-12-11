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

func TestCustomerArchivePhysicalBalanceAfterReceipt(t *testing.T) {
	ctx := context.Background()
	pool, schema := newProductionFlowTestDB(t)
	run := func(query string) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(query, schema)); err != nil {
			t.Fatal(err)
		}
	}
	run(`INSERT INTO %[1]s.customers(id,name) VALUES(71,'孟也'),(72,'另一客户');
		INSERT INTO %[1]s.materials(id,code,name,kind,unit,cost_unit,owner_customer_id,onhand_g) VALUES
		(1,'CSTM-1','寄存豆','bean','kg','kg',71,0),(2,'CSTM-2','客供袋','pack','袋','袋',71,0),
		(3,'MAT-3','厂料','bean','kg','kg',0,3000),(4,'CSTM-4','另一客户豆','bean','kg','kg',72,0),
		(5,'CSTM-5','旧档案','bean','kg','kg',71,2000);
		CREATE TABLE %[1]s.material_batches(id bigint PRIMARY KEY, material_id bigint,owner_customer_id bigint,remaining_g bigint,remaining_units bigint);
		CREATE TABLE %[1]s.material_batch_locations(material_batch_id bigint,material_id bigint,warehouse text,qty_g bigint,qty_units bigint,PRIMARY KEY(material_batch_id,warehouse));
		INSERT INTO %[1]s.material_batches VALUES(10,1,71,10000,0),(20,2,71,0,8),(30,3,0,19000,0),(40,4,72,12000,0);
		INSERT INTO %[1]s.material_batch_locations VALUES(10,1,'客户原料仓',10000,0),(20,2,'客户包材仓',0,8),(40,4,'另一客户原料仓',12000,0)`)
	e := echo.New()
	registerMaterialsAPI(e, materialsapp.NewService(postgresmaterials.NewRepository(pool, schema)))
	check := func(owner int64, id int64, grams, units int64, stock float64) {
		t.Helper()
		rec := httptest.NewRecorder()
		path := "/api/materials?owner_type=factory"
		if owner > 0 {
			path = fmt.Sprintf("/api/materials?owner_type=customer&customer_id=%d", owner)
		}
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		var page MaterialListResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &page); rec.Code != 200 || err != nil {
			t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
		}
		for _, m := range page.Rows {
			if m.OwnerCustomerID != owner {
				t.Fatalf("foreign material: %+v", m)
			}
			if m.ID == id {
				if m.OnhandG != grams || m.OnhandUnits != units || m.StockQty != stock {
					t.Fatalf("%s physical balance = %dg, %d units, %.3f %s; want %dg, %d units, %.3f", m.Name, m.OnhandG, m.OnhandUnits, m.StockQty, m.Unit, grams, units, stock)
				}
				return
			}
		}
		t.Fatalf("missing material %d", id)
	}
	check(71, 1, 10000, 0, 10)
	check(71, 2, 0, 8, 8)
	check(72, 4, 12000, 0, 12)
	check(0, 3, 3000, 0, 3)
	check(71, 5, 2000, 0, 2)
	// Move part of one lot, add a lot without location history and a lot owned by someone else.
	run(`UPDATE %[1]s.material_batch_locations SET qty_g=6500 WHERE material_batch_id=10;
		INSERT INTO %[1]s.material_batch_locations VALUES(10,1,'生产周转仓',3500,0),(12,1,'其他客户仓',26000,0);
		INSERT INTO %[1]s.material_batches VALUES(11,1,71,1200,0),(12,1,72,26000,0),(13,1,0,300,0)`)
	check(71, 1, 11500, 0, 11.5)
	// A query issued between the two writes of an open transfer never sees half a move.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.material_batch_locations SET qty_g=qty_g-500 WHERE material_batch_id=10 AND warehouse='客户原料仓'`, schema)); err != nil {
		t.Fatal(err)
	}
	check(71, 1, 11500, 0, 11.5)
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.material_batch_locations SET qty_g=qty_g+500 WHERE material_batch_id=10 AND warehouse='生产周转仓'`, schema)); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	check(71, 1, 11500, 0, 11.5)
	run(`UPDATE %[1]s.material_batch_locations SET qty_g=0 WHERE material_batch_id=10`)
	check(71, 1, 1500, 0, 1.5)
	edit := func(body string, status int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/materials/1", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("edit: %d %s", rec.Code, rec.Body.String())
		}
	}
	edit(`{"name":"寄存生豆","onhand_g":1500}`, 200)
	edit(`{"name":"寄存生豆","onhand_g":1600}`, 400)
	var header int64
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT onhand_g FROM %s.materials WHERE id=1", schema)).Scan(&header); err != nil || header != 0 {
		t.Fatalf("archive edit changed stock header: %d, %v", header, err)
	}
	run(`ALTER TABLE %[1]s.material_batch_locations RENAME TO prior_locations`)
	check(71, 1, 11500, 0, 11.5)
}
