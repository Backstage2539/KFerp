package stock

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	stockapp "orderapp/internal/application/stock"
	postgresstock "orderapp/internal/infrastructure/postgres/stock"

	"github.com/labstack/echo/v4"
)

func postCount(e *echo.Echo, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/stock/adjustments", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestExplicitQuantityAdjustmentRequiresWarehouse(t *testing.T) {
	for _, typ := range []string{"material", "finished_product"} {
		repo := &fakeStockRepo{}
		e := echo.New()
		RegisterRoutes(e, Dependencies{Stock: stockapp.NewService(repo)})
		rec := postCount(e, fmt.Sprintf(`{"adjustment_type":"quantity","item_type":%q,"item_id":1,"warehouse":"  ","spec_g":454,"target_units":1,"reason":"实盘"}`, typ))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "仓库") || repo.adjustment.ItemID != 0 {
			t.Errorf("%s accepted empty warehouse: %d %s", typ, rec.Code, rec.Body.String())
		}
	}
}

func TestQuantityAdjustmentRequiresWarehouseStockPostgresAPI(t *testing.T) {
	pool, schema := newStockHTTPPostgresTestDB(t)
	ctx := context.Background()
	t.Cleanup(func() { _, _ = pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); pool.Close() })
	mustExecStockHTTPPostgres(t, ctx, pool, fmt.Sprintf(`
CREATE TABLE %[1]s.materials(id BIGINT PRIMARY KEY,name TEXT,unit TEXT DEFAULT 'g',purchase_price NUMERIC DEFAULT 0,onhand_g BIGINT DEFAULT 0,onhand_units BIGINT DEFAULT 0,updated_at TIMESTAMPTZ);
CREATE TABLE %[1]s.products(id BIGINT PRIMARY KEY,name TEXT);
CREATE TABLE %[1]s.audit_logs(id BIGSERIAL PRIMARY KEY,actor TEXT,entity_type TEXT,entity_id BIGINT,action TEXT,field TEXT,old_value TEXT,new_value TEXT,meta JSONB,created_at TIMESTAMPTZ);
`, schema))
	if err := postgresstock.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	mustExecStockHTTPPostgres(t, ctx, pool, fmt.Sprintf(`
INSERT INTO %[1]s.materials(id,name,owner_customer_id) VALUES(1,'有仓位',0),(2,'待补录',0),(3,'批次货主冲突',0),(4,'客户物料',74),(5,'仅有错货主批次',74);
INSERT INTO %[1]s.material_batches(batch_code,material_id,owner_customer_id) VALUES('A',1,0),('B',3,0),('C',3,74),('D',4,74),('E',5,75);
INSERT INTO %[1]s.material_batch_locations(material_batch_id,batch_code,material_id,warehouse,qty_g)
SELECT id,batch_code,material_id,'raw_materials',CASE WHEN batch_code='C' THEN 10 ELSE 0 END FROM %[1]s.material_batches;
INSERT INTO %[1]s.warehouses(code,name,kind,customer_id) VALUES('raw_75','另一客户专仓','raw',75),('raw_74','客户专仓','raw',74);
INSERT INTO %[1]s.material_batch_locations(material_batch_id,batch_code,material_id,warehouse,qty_g)
SELECT id,batch_code,material_id,wh,0 FROM %[1]s.material_batches CROSS JOIN unnest(ARRAY['raw_74','raw_75','wip']) wh WHERE batch_code='D';
INSERT INTO %[1]s.products(id,name) VALUES(7,'红岩'),(8,'红岩');
INSERT INTO %[1]s.warehouses(code,name,kind,customer_id) VALUES('customer_wh','客户仓','finished',74);
INSERT INTO %[1]s.finished_inventory(product_id,spec_g,warehouse,owner_customer_id)
VALUES(7,454,'finished_shop',0),(7,227,'customer_wh',75),(8,454,'raw_materials',0);
INSERT INTO %[1]s.stock_batches(batch_code,item_type,item_id,spec_g,owner_customer_id,source_doc_type)
VALUES('F1','finished_product',7,454,74,'stock_entry_transfer'),('F2','finished_product',7,100,75,'stock_entry_transfer');
INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,spec_g,warehouse,source_batch_code,source_doc_type,owner_customer_id)
VALUES('finished_product',7,454,'customer_wh','F1','stock_entry',74),('finished_product',7,100,'customer_wh','F2','stock_entry',75);
`, schema))
	e := echo.New()
	RegisterRoutes(e, Dependencies{Stock: stockapp.NewService(postgresstock.NewRepository(pool, schema))})
	for _, tc := range []struct{ name, body string }{
		{"material in another warehouse", `{"item_type":"material","item_id":1,"warehouse":"packaging","target_qty":1,"reason":"跨仓"}`},
		{"catalog only", `{"adjustment_type":"quantity","item_type":"material","item_id":2,"warehouse":"raw_materials","target_qty":1,"reason":"无记录"}`},
		{"mixed material owners", `{"item_type":"material","item_id":3,"warehouse":"raw_materials","target_qty":1,"reason":"错批次"}`},
		{"customer material in another customer's warehouse", `{"item_type":"material","item_id":4,"warehouse":"raw_75","target_qty":1,"reason":"错货主"}`},
		{"zero material batch of another owner", `{"item_type":"material","item_id":5,"warehouse":"raw_materials","target_qty":1,"reason":"错批次"}`},
		{"wrong warehouse kind", `{"item_type":"finished_product","item_id":8,"warehouse":"raw_materials","spec_g":454,"target_units":1,"reason":"错类型"}`},
		{"same name, different product", `{"item_type":"finished_product","item_id":8,"warehouse":"finished_shop","spec_g":454,"target_units":1,"reason":"同名"}`},
		{"product alias in default warehouse", `{"item_type":"product","item_id":7,"spec_g":454,"target_units":1,"reason":"错仓"}`},
		{"zero summary of another owner", `{"item_type":"finished_product","item_id":7,"warehouse":"customer_wh","spec_g":227,"target_units":1,"reason":"错货主"}`},
		{"zero batch of another owner", `{"item_type":"finished_product","item_id":7,"warehouse":"customer_wh","spec_g":100,"target_units":1,"reason":"错货主"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if rec := postCount(e, tc.body); rec.Code != http.StatusBadRequest {
				t.Errorf("unexpected adjustment: %d %s", rec.Code, rec.Body.String())
			}
		})
	}
	var writes int
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %s.stock_adjustments`, schema)).Scan(&writes); err != nil || writes != 0 {
		t.Fatalf("rejected counts wrote %d adjustments, error %v", writes, err)
	}
	for _, body := range []string{
		`{"adjustment_type":"quantity","item_type":"material","item_id":1,"warehouse":"raw_materials","target_qty":12,"reason":"零余额仓位"}`,
		`{"item_type":"material","item_id":2,"warehouse":"","target_qty":9,"reason":"物料档案补录"}`,
		`{"adjustment_type":"quantity","item_type":"finished_product","item_id":7,"warehouse":"customer_wh","spec_g":454,"target_units":2,"reason":"仅有零余额批次"}`,
	} {
		if rec := postCount(e, body); rec.Code != http.StatusOK {
			t.Fatalf("expected adjustment %s: %d %s", body, rec.Code, rec.Body.String())
		}
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %[1]s.stock_ledger_entries WHERE source_doc_type='stock_adjustment' AND
		((warehouse='raw_materials' AND item_id IN (1,2) AND owner_customer_id=0) OR (warehouse='customer_wh' AND item_id=7 AND owner_customer_id=74))`, schema)).Scan(&writes); err != nil || writes != 3 {
		t.Fatalf("expected three correctly owned entries, got %d, error %v", writes, err)
	}
	for _, warehouse := range []string{"raw_materials", "wip", "raw_74"} {
		t.Run("customer material in "+warehouse, func(t *testing.T) {
			body := fmt.Sprintf(`{"adjustment_type":"quantity","item_type":"material","item_id":4,"warehouse":%q,"target_qty":16,"reason":"客户物料盘盈"}`, warehouse)
			if rec := postCount(e, body); rec.Code != http.StatusOK {
				t.Fatalf("customer material adjustment: %d %s", rec.Code, rec.Body.String())
			}
			var owned int
			if err := pool.QueryRow(ctx, fmt.Sprintf(`
				SELECT count(*) FROM %[1]s.stock_ledger_entries l
				JOIN %[1]s.stock_batches b ON b.batch_code=l.source_batch_code
				JOIN %[1]s.material_batches m ON m.batch_code=b.batch_code
				JOIN %[1]s.material_batch_locations p ON p.material_batch_id=m.id AND p.warehouse=l.warehouse
				WHERE l.source_doc_type='stock_adjustment' AND l.item_id=4 AND l.warehouse=$1 AND p.qty_g=16
				  AND l.owner_customer_id=74 AND b.owner_customer_id=74 AND m.owner_customer_id=74
			`, schema), warehouse).Scan(&owned); err != nil || owned != 1 {
				t.Fatalf("owned customer receipt count=%d, error %v", owned, err)
			}
		})
	}
}
