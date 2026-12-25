package stock_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	matapp "orderapp/internal/application/materials"
	app "orderapp/internal/application/stock"
	matpg "orderapp/internal/infrastructure/postgres/materials"
	stock "orderapp/internal/infrastructure/postgres/stock"
	mathttp "orderapp/internal/interfaces/http/materials"
	productionhttp "orderapp/internal/interfaces/http/production"
	stockhttp "orderapp/internal/interfaces/http/stock"
)

// Exercise the same draft, submit and reversal routes used by the ERP form.
func TestCustomerGreenTransferHTTPLifecycle(t *testing.T) {
	pool, schema := stock.SetupCustomerGreenTransferTest(t)
	service := app.NewService(stock.NewRepository(pool, schema))
	ctx := context.Background()
	if err := matpg.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	_, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TABLE %[1]s.company_employees(id bigint primary key,active boolean,account_type text);
 CREATE TABLE %[1]s.customers(id bigint primary key,name text,active boolean);
 CREATE TABLE %[1]s.customer_erp_user_bindings(id bigint primary key,employee_id bigint,customer_id bigint,status text);
 INSERT INTO %[1]s.company_employees VALUES(1,true,'staff');
 INSERT INTO %[1]s.customers VALUES(42,'原料客户',true);
 INSERT INTO %[1]s.materials(id,code,name,kind,unit,cost_unit,owner_customer_id,is_customer_supplied) VALUES(210,'CSTM-0000000210','测试卡蒂姆生豆','bean','kg','kg',42,true); INSERT INTO %[1]s.customer_green_sale_materials VALUES(42,9,210)`, schema))
	if err != nil {
		t.Fatal(err)
	}
	server := echo.New()
	server.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error { c.Set("employee_id", int64(1)); return next(c) }
	})
	mathttp.RegisterRoutes(server, mathttp.Dependencies{Materials: matapp.NewService(matpg.NewRepository(pool, schema))})
	stockhttp.RegisterRoutes(server, stockhttp.Dependencies{Stock: service})
	productionhttp.RegisterRoutes(server, productionhttp.Dependencies{Stock: service})
	request := func(method, path, body string, target any) {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		res := httptest.NewRecorder()
		server.ServeHTTP(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("%s %s = %d: %s", method, path, res.Code, res.Body.String())
		}
		if target != nil {
			if err := json.NewDecoder(res.Body).Decode(target); err != nil {
				t.Fatal(err)
			}
		}
	}
	var options app.TransferOptionsResult
	request("GET", "/api/stock/transfer-options?warehouse=source&to_warehouse=target&item_type=finished_product", "", &options)
	if len(options.Rows) != 1 || !options.Rows[0].ConvertsToCustomerMaterial || options.Rows[0].AvailableG != 20000 {
		t.Fatalf("options=%+v", options)
	}
	const body = `{"purpose":"material_transfer","idempotency_key":"test-raw-bean-http","items":[{"item_type":"finished_product","product_id":9,"owner_customer_id":42,"bom_spec_id":91,"bom_variant_id":191,"inventory_unit":"kg","from_warehouse":"source","to_warehouse":"target","batch_code":"BEAN","qty_g":20000}]}`
	var draft, posted, retry, rev app.StockDocumentDetail
	request("POST", "/api/stock-documents", body, &draft)
	if draft.Status != "draft" {
		t.Fatalf("draft: %+v", draft)
	}
	path := fmt.Sprintf("/api/stock-documents/%d", draft.ID)
	request("POST", path+"/submit", "{}", &posted)
	request("POST", path+"/submit", "{}", &retry)
	if posted.Status != "submitted" || retry.ID != posted.ID || len(posted.Items[0].TransferBatchMoves) != 1 {
		t.Fatalf("posting=%+v retry=%+v", posted, retry)
	}
	var search struct {
		Rows []struct {
			ID         int64
			Code, Kind string
			Owner      int64 `json:"owner_customer_id"`
		}
	}
	request("GET", "/api/materials?active=active&limit=50&q=测试卡蒂姆&customer_id=42&owner_type=customer", "", &search)
	if len(search.Rows) != 1 || search.Rows[0].ID != 210 || search.Rows[0].Kind != "bean" || search.Rows[0].Owner != 42 {
		t.Fatalf("creator material search=%+v", search)
	}
	request("POST", path+"/cancel", "{}", &rev)
	if rev.Status != "cancelled" {
		t.Fatalf("reversal=%+v", rev)
	}
}
