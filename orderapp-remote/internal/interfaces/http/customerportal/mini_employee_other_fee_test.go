package customerportal

import (
	"context"
	"encoding/json"
	"github.com/labstack/echo/v4"
	"net/http/httptest"
	salesapp "orderapp/internal/application/sales"
	stockapp "orderapp/internal/application/stock"
	"testing"
)

type employeeOrderWarehouseFixture struct{ customerID int64 }

func (w *employeeOrderWarehouseFixture) ListWarehouses(_ context.Context, q stockapp.WarehouseListQuery) ([]stockapp.WarehouseRow, error) {
	w.customerID = q.CustomerID
	return []stockapp.WarehouseRow{
		{Code: "OK", Name: "客户仓", Active: true, CustomerID: 3, Kind: "finished"},
		{Code: "FOREIGN", Active: true, CustomerID: 9, Kind: "finished"},
		{Code: "RAW", Name: "客户生豆仓", Active: true, CustomerID: 3, Kind: "raw"},
		{Code: "ROAST", Name: "客户熟豆仓", Active: true, CustomerID: 3, Kind: "wip"},
		{Code: "OFF", CustomerID: 3, Kind: "finished"},
		{Code: "FACTORY", Active: true, Kind: "raw"},
	}, nil
}
func TestEmployeeRetainedOrderOtherFee(t *testing.T) {
	var req miniEmployeeOrderRequest
	if err := json.Unmarshal([]byte(`{"order_date":"2026-11-20","delivery_mode":"customer_stock","delivery_warehouse_code":"OK","other_fee":"18.50","other_fee_note":"包装"}`), &req); err != nil {
		t.Fatal(err)
	}
	cmd, err := miniEmployeeSaveOrderCommand(req, "worker", 0)
	if err != nil || cmd.DeliveryMode != "customer_stock" || cmd.DeliveryWarehouseCode != "OK" || cmd.OtherFee == nil || *cmd.OtherFee != 18.5 || cmd.OtherFeeNote == nil || *cmd.OtherFeeNote != "包装" {
		t.Fatalf("retained order fields lost: %+v, %v", cmd, err)
	}
}
func TestEmployeeOrderFormIncludesAllActiveWarehousesOfTheCustomer(t *testing.T) {
	form := salesapp.OrderFormData{Customers: []salesapp.CustomerOption{{ID: 3}}}
	w := &employeeOrderWarehouseFixture{}
	e := echo.New()

	reader := &entryCacheFixture{miniEmployeeSalesFake: miniEmployeeSalesFake{orderFormResult: &form}, revision: "unchanged-db"}
	registerMiniEmployeeAPI(e, employeePortalService(), reader, Dependencies{EmployeeWarehouses: w})
	// An installed Mini Program may still pass its pre-release cache revision.
	oldRevision := entryRevision("warehouses/3/[]/[]", reader.revision)
	for _, path := range []string{"/api/mini/employee/order-form?customer_id=3", "/api/mini/employee/order-entry/warehouses?customer_id=3&known_revision=" + oldRevision} {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Authorization", "Bearer token")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		var resp struct {
			Warehouses []struct{ Code, Name, Kind string } `json:"delivery_warehouses"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if rec.Code != 200 || w.customerID != 3 || len(resp.Warehouses) != 3 {
			t.Fatalf("%s warehouses: %d %s", path, rec.Code, rec.Body.String())
		}
		got := resp.Warehouses
		if got[0].Code != "OK" || got[1].Code != "RAW" || got[1].Kind != "raw" || got[2].Code != "ROAST" || got[2].Kind != "wip" {
			t.Fatalf("%s warehouse options: %+v", path, got)
		}
	}
}
