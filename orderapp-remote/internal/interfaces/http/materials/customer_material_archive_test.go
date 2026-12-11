package materials

import (
	"bytes"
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

func TestCustomerMaterialDefaultsAndLockedCode(t *testing.T) {
	pool, schema := newProductionFlowTestDB(t)
	var owner int64
	if err := pool.QueryRow(context.Background(), fmt.Sprintf("INSERT INTO %s.customers(name,active) VALUES('客户物料测试',true) RETURNING id", schema)).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	registerMaterialsAPI(e, materialsapp.NewService(postgresmaterials.NewRepository(pool, schema)))
	send := func(method, path string, body map[string]any) (*httptest.ResponseRecorder, materialsapp.Material) {
		t.Helper()
		payload, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		var row materialsapp.Material
		_ = json.Unmarshal(rec.Body.Bytes(), &row)
		return rec, row
	}
	body := map[string]any{"owner_type": "customer", "owner_customer_id": owner, "name": "寄存豆", "unit": "kg"}
	rec, m := send(http.MethodPost, "/api/materials", body)
	if rec.Code != 200 || m.SupplyMode != "customer_supplied" || !strings.HasPrefix(m.Code, "CSTM-") || m.IsSemiFinished {
		t.Fatalf("create response %d %s", rec.Code, rec.Body.String())
	}
	path := fmt.Sprintf("/api/materials/%d", m.ID)
	rec, updated := send(http.MethodPost, path, map[string]any{"name": "寄存生豆", "kind": "bean"})
	if rec.Code != 200 || updated.Code != m.Code || updated.SupplyMode != m.SupplyMode {
		t.Fatalf("update %d %s", rec.Code, rec.Body.String())
	}
	rec, _ = send(http.MethodPost, path, map[string]any{"name": "寄存生豆", "code": "手改"})
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "编码") {
		t.Fatalf("code edit %d %s", rec.Code, rec.Body.String())
	}
	body["supply_mode"] = "manufacture"
	body["name"] = "熟豆"
	body["code"] = m.Code
	rec, roasted := send(http.MethodPost, "/api/materials", body)
	if rec.Code != 200 || roasted.SupplyMode != "manufacture" || !roasted.IsSemiFinished || roasted.Code == m.Code || !strings.HasPrefix(roasted.Code, "CSTM-") {
		t.Fatalf("customer manufactured output %d %s", rec.Code, rec.Body.String())
	}
	body["supply_mode"] = "customer_supplied"
	body["owner_type"] = "factory"
	body["owner_customer_id"] = 0
	rec, _ = send(http.MethodPost, "/api/materials", body)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "客户物料须选择归属客户") {
		t.Fatalf("factory customer-supplied %d %s", rec.Code, rec.Body.String())
	}
}
