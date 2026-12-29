package customerportal

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	app "orderapp/internal/application/customerportal"
)

func TestProcessingCustomerWarehouseNames(t *testing.T) {
	ctx := context.Background()
	pool, s := newParcelTestDB(t)
	_, err := pool.Exec(ctx, fmt.Sprintf(`
    INSERT INTO %[1]s.warehouses(code,name,kind,customer_id,is_virtual) VALUES
      ('virtual_test','测试客户成品仓','finished',7430,true), ('virtual_other','其他客户仓','finished',7431,true);
    INSERT INTO %[1]s.processing_job_requests(id,customer_id,request_no) VALUES (7501,7430,'PJ-WH');
    INSERT INTO %[1]s.processing_job_request_items(id,request_id,product_name,target_warehouse) VALUES(7502,7501,'测试商品','virtual_test');
    INSERT INTO %[1]s.materials(id,code,name,unit,cost_unit) VALUES(7510,'TEST-BEAN','豆','kg','kg'), (7511,'TEST-ITEM','外袋','pic','pic'), (7512,'TEST-BAG','内袋','袋','袋');
    INSERT INTO %[1]s.customer_processing_material_reservations(request_id,request_item_id,customer_id,material_id,reserved_g,reserved_units,consumed_units,returned_units)
      VALUES (7501,7502,7430,7510,14200,0,0,0),(7501,7502,7430,7511,0,1221,1,0),(7501,7502,7430,7511,0,74,0,4),(7501,7502,7430,7512,0,20,0,0);
    INSERT INTO %[1]s.customer_processing_supply_reservations(customer_id,consumer_request_item_id,source_warehouse,component_type,component_id,supplier_product_id,supplier_bom_spec_id,supplier_unit_factor,required_units)
    VALUES(7430,7502,'virtual_test','finished_product',742,742,78,1,3);
    `, s))
	if err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool, s)
	for _, tc := range []struct{ code, name, history string }{
		{"virtual_test", "测试客户成品仓", "测试客户成品仓"},
		{"virtual_other", "", "仓库名称未记录"},
	} {
		if _, err = pool.Exec(ctx, fmt.Sprintf("UPDATE %s.processing_job_request_items SET target_warehouse=$1 WHERE id=7502", s), tc.code); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, fmt.Sprintf("UPDATE %s.customer_processing_supply_reservations SET source_warehouse=$1 WHERE consumer_request_item_id=7502", s), tc.code); err != nil {
			t.Fatal(err)
		}
		got, err := repo.GetProcessingRequest(ctx, 7430, 7501)
		if err != nil || len(got.Items) != 1 || len(got.Items[0].SupplyLinks) != 1 {
			t.Fatalf("request %v err %v", got, err)
		}
		// Check the additive customer-facing JSON contract and retain both exact codes.
		row := got.Items[0]
		data, err := json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		var view struct {
			Units map[string]int64 `json:"material_reserved_by_unit"`
			Name  string           `json:"target_warehouse_name"`
			Links []struct {
				Name string `json:"source_warehouse_name"`
			} `json:"supply_links"`
		}
		if err = json.Unmarshal(data, &view); err != nil {
			t.Fatal(err)
		}
		if row.MaterialReservedG != 14200 || row.MaterialReservedUnits != 1310 || len(view.Units) != 2 || view.Units["pic"] != 1290 || view.Units["袋"] != 20 {
			t.Errorf("unexpected active reservations: %+v", view.Units)
		}
		if row.TargetWarehouse != tc.code || row.SupplyLinks[0].SourceWarehouse != tc.code || view.Name != tc.name || len(view.Links) != 1 || view.Links[0].Name != tc.name {
			t.Errorf("unexpected warehouse identity or display name %s: %+v", tc.code, view)
		}
		q := app.ProcessingHistoryQuery{Section: "expected", Document: "PJ-WH", Page: 1, Limit: 20}
		page, err := repo.ProcessingHistory(ctx, 7430, q)
		if err != nil || len(page.Rows) != 1 || page.Rows[0].Cells[1] != tc.history || page.Rows[0].Cells[2] != "PJ-WH" {
			t.Errorf("expected reservations: %+v err=%v", page, err)
		}
	}
}
