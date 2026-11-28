package customerportal

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	app "orderapp/internal/application/customerportal"
	salesapp "orderapp/internal/application/sales"
	"orderapp/internal/infrastructure/postgres/authz"
	"orderapp/internal/infrastructure/postgres/company"
	"orderapp/internal/infrastructure/postgres/customerfulfillment"
	"orderapp/internal/infrastructure/postgres/freight"
	"orderapp/internal/infrastructure/postgres/production"
	"orderapp/internal/infrastructure/postgres/productspecmigration"
	"orderapp/internal/infrastructure/postgres/sales"
	"orderapp/internal/infrastructure/postgres/stock"
	"testing"
)

func TestProcessingHistoryReconcilesPeriodStockAndExportsPastFirstPage(t *testing.T) {
	pool, schema := newCustomerPortalTestDB(t)
	ctx := context.Background()
	for _, m := range []func(context.Context, *pgxpool.Pool, string) error{company.EnsureSchema, authz.EnsureSchema, stock.EnsureSchema, production.EnsureSchema, sales.EnsureSchema, customerfulfillment.EnsureSchema} {
		if err := m(ctx, pool, schema); err != nil {
			t.Fatal(err)
		}
	}
	if err := freight.NewRepository(pool, schema).EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(sql, schema)); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TABLE IF NOT EXISTS %[1]s.app_config(key text primary key,value text)`)
	exec(`INSERT INTO %[1]s.warehouses(code,name,kind,is_virtual,customer_id) VALUES('MA','马原料仓','raw',true,74),('OTHER','其他仓','raw',true,75)`)
	exec(`INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,item_name,owner_customer_id,warehouse,source_doc_type,source_doc_id,qty_before_g,qty_change_g,created_at)
 VALUES('material',41,'生豆',74,'MA','收料',1,0,100000,'2026-10-29 12:00+08'),('material',41,'生豆',74,'MA','领料',2,100000,-12000,'2026-11-02 12:00+08'),('material',41,'生豆',74,'MA','收料',3,88000,5000,'2026-11-04 23:59:59+08'),('material',41,'生豆',75,'OTHER','领料',4,0,999000,'2026-11-04 12:00+08')`)
	q := app.ProcessingHistoryQuery{Section: "inventory", DateFrom: "2026-11-01", DateTo: "2026-11-04", Page: 1, Limit: 1}
	repo := NewRepository(pool, schema)
	result, err := repo.ProcessingHistory(ctx, 74, q)
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 1 || len(result.Rows) != 1 {
		t.Fatalf("rows = %+v", result)
	}
	cells := result.Rows[0].Cells
	if cells[4] != 100.0 || cells[5] != 5.0 || cells[6] != 12.0 || cells[7] != 93.0 {
		t.Fatalf("期初/收/发/期末=%v", cells)
	}
	q.Section = "movements"
	q.Page = 2
	rows, err := repo.ProcessingHistory(ctx, 74, q)
	if err != nil || rows.Total != 2 || len(rows.Rows) != 1 {
		t.Fatalf("page=%+v err=%v", rows, err)
	}
	sheets, err := repo.ProcessingHistoryExport(ctx, 74, q, app.HistorySections(func(string) bool { return true }))
	if err != nil {
		t.Fatal(err)
	}
	if len(sheets) != 8 || len(sheets[1].Rows) != 2 {
		t.Fatalf("full export sheets=%d", len(sheets))
	}
}

func TestShippingReportSeparatesOrderDeductionAndWaybills(t *testing.T) {
	pool, schema := newCustomerPortalTestDB(t)
	ctx := context.Background()
	for _, m := range []func(context.Context, *pgxpool.Pool, string) error{company.EnsureSchema, authz.EnsureSchema, stock.EnsureSchema, production.EnsureSchema, sales.EnsureSchema, customerfulfillment.EnsureSchema} {
		if err := m(ctx, pool, schema); err != nil {
			t.Fatal(err)
		}
	}
	sql := `CREATE TABLE IF NOT EXISTS %[1]s.app_config(key text primary key,value text);
 INSERT INTO %[1]s.customers(id,name) VALUES(7471,'托管客户');
 INSERT INTO %[1]s.orders(id,order_no,customer_id,portal_service_code,order_date) VALUES (7471,'SO-MANY',7471,'direct_ship','2026-11-01'),(7472,'SO-ONE',7471,'direct_ship','2026-11-01');
 INSERT INTO %[1]s.order_items(order_id,line_no,product_id,item_name,qty,unit,unit_price,line_total) VALUES(7471,1,702,'挂耳',100,'袋',0,0),(7472,1,702,'挂耳',100,'袋',0,0);
 INSERT INTO %[1]s.order_shipments(id,shipment_no,status) VALUES(7471,'SH-MANY','shipped'),(7472,'SH-ONE','shipped');
 INSERT INTO %[1]s.order_shipment_orders(id,shipment_id,order_id,tracking_no,shipped_at) VALUES(7471,7471,7471,'SF-1、SF-2','2026-11-02 12:00+08'),(7472,7472,7472,'SF-3','2026-11-02 12:00+08');
 INSERT INTO %[1]s.order_stock_deductions(order_id,product_id,batch_code,deducted_units,source_doc_type,source_doc_id) VALUES (7471,702,'B1',7,'sales_order_shipment',7471),(7472,702,'B2',9,'sales_order_shipment_inventory_sync_v2',7472);`
	if _, err := pool.Exec(ctx, fmt.Sprintf(sql, schema)); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool, schema)
	q := app.ProcessingHistoryQuery{Section: "shipping", Page: 1, Limit: 20}
	rows, err := repo.ProcessingHistory(ctx, 7471, q)
	if err != nil {
		t.Fatal(err)
	}
	indexes := map[string]int{}
	for i, c := range rows.Columns {
		indexes[c] = i
	}
	for _, c := range []string{"订单实发", "包裹实发", "运单号", "订单号"} {
		if _, ok := indexes[c]; !ok {
			t.Fatalf("missing %s columns=%v", c, rows.Columns)
		}
	}
	totals := map[string]float64{}
	waybills := map[string]any{}
	for _, r := range rows.Rows {
		order := r.Cells[indexes["订单号"]].(string)
		if v, ok := r.Cells[indexes["订单实发"]].(float64); ok {
			totals[order] += v
		}
		if t, ok := r.Cells[indexes["运单号"]].(string); ok && t != "" {
			waybills[t] = r.Cells[indexes["包裹实发"]]
		}
	}
	if totals["SO-MANY"] != 7 || totals["SO-ONE"] != 9 || len(waybills) != 3 || waybills["SF-1"] != nil || waybills["SF-2"] != nil || waybills["SF-3"] != 9.0 {
		t.Fatalf("order=%v parcel=%v", totals, waybills)
	}
}

func TestProcessingParcelShips300Then200Atomically(t *testing.T) {
	pool, schema := newCustomerPortalTestDB(t)
	ctx := context.Background()
	for _, m := range []func(context.Context, *pgxpool.Pool, string) error{company.EnsureSchema, authz.EnsureSchema, stock.EnsureSchema, production.EnsureSchema, sales.EnsureSchema, customerfulfillment.EnsureSchema, productspecmigration.EnsureAuthorityView} {
		if err := m(ctx, pool, schema); err != nil {
			t.Fatal(err)
		}
	}
	sql := `CREATE TABLE IF NOT EXISTS %[1]s.app_config(key text primary key,value text);
 INSERT INTO %[1]s.customers(id,name) VALUES(7430,'客户测试');
 INSERT INTO %[1]s.products(id,name) VALUES(742,'挂耳');
 INSERT INTO %[1]s.warehouses(code,name,kind,is_virtual,customer_id) VALUES('MA-OUT','成品仓','finished',true,7430);
 INSERT INTO %[1]s.ship_statuses(name) VALUES('已发货');
 INSERT INTO %[1]s.orders(id,order_no,customer_id,portal_service_code,source_warehouse,confirmation_status,receiver_name,receiver_address,receiver_phone) VALUES (7430,'SO-PART',7430,'direct_ship','MA-OUT','accepted','测试','测试仓','13800000000');
 INSERT INTO %[1]s.order_items(id,order_id,line_no,product_id,bom_spec_id,bom_variant_id,item_name,qty,unit,unit_price,line_total) VALUES(7431,7430,1,742,78,79,'挂耳',500,'袋',0,0);
 INSERT INTO %[1]s.customer_direct_ship_requests(id,request_no,customer_id) VALUES(7432,'DS-PART',7430);
 INSERT INTO %[1]s.customer_direct_ship_request_orders(id,request_id,order_id,warehouse_code,order_no) VALUES(7433,7432,7430,'MA-OUT','SO-PART');
 INSERT INTO %[1]s.customer_direct_ship_request_items(id,request_id,line_no,product_id,bom_spec_id,bom_variant_id,product_name,inventory_unit,qty) VALUES(7434,7432,1,742,78,79,'挂耳','袋',500);
 INSERT INTO %[1]s.stock_batches(id,batch_code,item_type,item_id,item_name,bom_spec_id,bom_variant_id,owner_customer_id,qty_units,remaining_units,quality_status) VALUES(7435,'B7435','finished_product',742,'挂耳',78,79,7430,500,500,'pass');
 INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,item_name,bom_spec_id,bom_variant_id,owner_customer_id,warehouse,source_batch_code,qty_change_units,qty_after_units) VALUES('finished_product',742,'挂耳',78,79,7430,'MA-OUT','B7435',500,500);
 INSERT INTO %[1]s.finished_inventory(product_id,bom_spec_id,bom_variant_id,spec_g,warehouse,owner_customer_id,onhand_units) VALUES(742,78,79,0,'MA-OUT',7430,500);
 INSERT INTO %[1]s.order_stock_batch_allocations(order_id,order_item_id,product_id,bom_spec_id,bom_variant_id,warehouse,batch_id,batch_code,request_id,allocated_units,need_units) VALUES(7430,7431,742,78,79,'MA-OUT',7435,'B7435',7432,500,500);
 INSERT INTO %[1]s.customer_direct_ship_request_allocations(request_id,request_item_id,request_order_id,order_id,order_item_id,product_id,bom_spec_id,bom_variant_id,warehouse_code,batch_id,batch_code,allocated_qty,allocated_units) VALUES(7432,7434,7433,7430,7431,742,78,79,'MA-OUT',7435,'B7435',500,500);`
	if _, err := pool.Exec(ctx, fmt.Sprintf(sql, schema)); err != nil {
		t.Fatal(err)
	}
	repo := sales.NewRepository(pool, schema)
	send := func(key string, n int64) (salesapp.ProcessingParcelResult, error) {
		return repo.ShipProcessingParcel(ctx, salesapp.ProcessingParcelCommand{CustomerID: 7430, OrderID: 7430, TrackingNo: key, Actor: "worker", Items: []salesapp.ProcessingParcelItem{{OrderItemID: 7431, Qty: n}}})
	}
	first, err := send("TEST-300", 300)
	if err != nil || first.Complete {
		t.Fatalf("first %+v %v", first, err)
	}
	options, err := repo.ProcessingParcelOptions(ctx, 7430, 7430)
	if err != nil || len(options) != 1 || options[0].Shipped != 300 || options[0].Available != 200 {
		t.Fatalf("partial options=%+v %v", options, err)
	}
	foreign, err := repo.ProcessingParcelOptions(ctx, 7431, 7430)
	if err != nil || len(foreign) != 0 {
		t.Fatalf("foreign options=%+v %v", foreign, err)
	}
	if _, err = repo.ShipProcessingParcel(ctx, salesapp.ProcessingParcelCommand{CustomerID: 7431, OrderID: 7430, TrackingNo: "OTHER", Actor: "warehouse", Items: []salesapp.ProcessingParcelItem{{OrderItemID: 7431, Qty: 1}}}); err == nil {
		t.Fatal("foreign shipment admitted")
	}
	var stockLeft, batchLeft, reserved int64
	var reqStatus string
	if err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT (SELECT onhand_units FROM %[1]s.finished_inventory WHERE product_id=742),(SELECT remaining_units FROM %[1]s.stock_batches WHERE id=7435),(SELECT allocated_qty FROM %[1]s.customer_direct_ship_request_allocations WHERE request_id=7432),(SELECT status FROM %[1]s.customer_direct_ship_requests WHERE id=7432)`, schema)).Scan(&stockLeft, &batchLeft, &reserved, &reqStatus); err != nil || stockLeft != 200 || batchLeft != 200 || reserved != 200 || reqStatus != "partially_shipped" {
		t.Fatalf("first shipment physical=%d batch=%d reserved=%d status=%s err=%v", stockLeft, batchLeft, reserved, reqStatus, err)
	}
	if err := freight.NewRepository(pool, schema).EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	firstView, err := customerfulfillment.NewRepository(pool, schema).GetMiniDirectShipRequest(ctx, 7430, 7432)
	if err != nil || firstView.Status != "partially_shipped" || len(firstView.Packages) != 1 || len(firstView.Packages[0].ShippedItems) != 1 || firstView.Packages[0].ShippedItems[0].Qty != 300 {
		t.Fatalf("customer first view %+v %v", firstView, err)
	}
	retry, err := send("TEST-300", 300)
	if err != nil || retry.ID != first.ID {
		t.Fatalf("replay %+v %v", retry, err)
	}
	if _, err := send("TEST-300", 1); err == nil {
		t.Fatal("conflicting replay")
	}
	if _, err := send("TEST-201", 201); err == nil {
		t.Fatal("over dispatch")
	}
	second, err := send("TEST-200", 200)
	if err != nil || !second.Complete {
		t.Fatalf("second %+v %v", second, err)
	}
	var n, physical, count int
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT (SELECT remaining_units FROM %[1]s.stock_batches WHERE id=7435),(SELECT onhand_units FROM %[1]s.finished_inventory WHERE product_id=742),(SELECT count(*) FROM %[1]s.customer_processing_parcels WHERE order_id=7430)`, schema)).Scan(&n, &physical, &count); err != nil || n != 0 || physical != 0 || count != 2 {
		t.Fatalf("batch=%d physical=%d parcels=%d err=%v", n, physical, count, err)
	}
	page, err := NewRepository(pool, schema).ProcessingHistory(ctx, 7430, app.ProcessingHistoryQuery{Section: "shipping", Page: 1, Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]any{}
	for _, r := range page.Rows {
		var key string
		var v any
		for i, c := range page.Columns {
			if c == "运单号" {
				key, _ = r.Cells[i].(string)
			}
			if c == "包裹实发" {
				v = r.Cells[i]
			}
		}
		if key != "" {
			seen[key] = v
		}
	}

	mini, err := customerfulfillment.NewRepository(pool, schema).GetMiniDirectShipRequest(ctx, 7430, 7432)
	if err != nil {
		t.Fatal(err)
	}
	if mini.Status != "shipped" || len(mini.Packages) != 2 {
		t.Fatalf("mini=%+v", mini)
	}
	for _, p := range mini.Packages {
		if len(p.Items) != 0 || len(p.ShippedItems) != 1 || p.ShippedItems[0].Qty != seen[p.TrackingNo] {
			t.Fatalf("package detail %+v report=%v", p, seen)
		}
	}
	if seen["TEST-300"] != 300.0 || seen["TEST-200"] != 200.0 {
		t.Fatalf("reported=%v", seen)
	}
}
