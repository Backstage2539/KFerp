package customerportal

import (
	"context"
	"fmt"
	"testing"

	app "orderapp/internal/application/customerportal"
	salesapp "orderapp/internal/application/sales"
	"orderapp/internal/infrastructure/postgres/sales"
)

func TestProcessingParcelAndStockUseCatalogNameOrHistoricalSnapshot(t *testing.T) {
	pool, schema := newParcelTestDB(t)
	ctx := context.Background()
	const product = "测试挂耳 A"
	const spec = "挂耳 A"
	const historic = "历史挂耳 A 挂耳 A"
	_, err := pool.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.products SET name='测试挂耳 A' WHERE id=742;
		UPDATE %[1]s.order_items SET item_name='测试挂耳 A 挂耳 A',spec='挂耳 A' WHERE id=7431;
		INSERT INTO %[1]s.order_items(order_id,line_no,item_name,spec,unit,qty) VALUES(7430,2,'历史挂耳 A 挂耳 A','挂耳 A','袋',1);
		INSERT INTO %[1]s.production_boms(id,code,name,output_type,output_product_id) VALUES(7478,'NAMED','测试','product',742);
		INSERT INTO %[1]s.production_bom_specs(id,bom_id,code,spec_key,name,inventory_unit) VALUES(78,7478,'NAMED','bag','挂耳 A','袋');
		UPDATE %[1]s.stock_ledger_entries SET item_name='测试挂耳 A 挂耳 A' WHERE item_type='finished_product' AND item_id=742;
		INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,item_name,owner_customer_id,warehouse,qty_change_units)
		VALUES('finished_product',7400,'历史挂耳 A 挂耳 A',7430,'MA-OUT',4)`, schema))
	if err != nil {
		t.Fatal(err)
	}
	repo := sales.NewRepository(pool, schema)
	lines, err := repo.ProcessingParcelOptions(ctx, 7430, 7430)
	if err != nil || len(lines) != 2 {
		t.Fatalf("parcel options: %+v, %v", lines, err)
	}
	if lines[0].Name != product || lines[0].Spec != spec || lines[1].Name != historic || lines[1].Spec != spec {
		t.Errorf("parcel names and specs: %+v", lines)
	}
	page, err := NewRepository(pool, schema).ProcessingHistory(ctx, 7430, app.ProcessingHistoryQuery{Section: "inventory", Page: 1, Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	names := map[any]any{}
	for _, row := range page.Rows {
		names[row.Cells[0]] = row.Cells[1]
	}
	if names[product] != spec || names[historic] != "未记录" {
		t.Errorf("inventory names and specs: %v", names)
	}
	parcel, err := repo.ShipProcessingParcel(ctx, salesapp.ProcessingParcelCommand{CustomerID: 7430, OrderID: 7430, TrackingNo: "NAME-TEST", Actor: "worker", Items: []salesapp.ProcessingParcelItem{{OrderItemID: 7431, Qty: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	var savedName, savedSpec string
	if err = pool.QueryRow(ctx, fmt.Sprintf("SELECT product_name,spec FROM %s.customer_processing_parcel_items WHERE parcel_id=$1", schema), parcel.ID).Scan(&savedName, &savedSpec); err != nil || savedName != product || savedSpec != spec {
		t.Errorf("parcel snapshot name=%q spec=%q err=%v", savedName, savedSpec, err)
	}
}
