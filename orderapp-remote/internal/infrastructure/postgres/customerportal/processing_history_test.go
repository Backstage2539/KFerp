package customerportal

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	fulfillmentapp "orderapp/internal/application/customerfulfillment"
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
	exec(`INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,item_name,owner_customer_id,warehouse,source_doc_type,source_doc_id,qty_before_g,qty_change_g,created_at)
SELECT 'material',42,'历史测试生豆',74,'MA','收料',i,i-1,1,'2026-11-03 01:00+08'::timestamptz + i*interval '1 second' FROM generate_series(1,205) i`)
	q.Section, q.Product, q.Page, q.Limit = "movements", "历史测试生豆", 3, 100
	last, err := repo.ProcessingHistory(ctx, 74, q)
	if err != nil || last.Total != 205 || len(last.Rows) != 5 {
		t.Fatalf("third page: total=%d rows=%d err=%v", last.Total, len(last.Rows), err)
	}
	all, err := repo.ProcessingHistoryExport(ctx, 74, q, []string{"movements"})
	if err != nil || len(all) != 1 || len(all[0].Rows) != 205 {
		t.Fatalf("volume export: sheets=%d err=%v", len(all), err)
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

func newParcelTestDB(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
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
 INSERT INTO %[1]s.logistics_companies(id,name) VALUES(7449,'测试承运商');
 INSERT INTO %[1]s.orders(id,order_no,customer_id,portal_service_code,source_warehouse,confirmation_status,receiver_name,receiver_address,receiver_phone) VALUES (7430,'SO-PART',7430,'direct_ship','MA-OUT','accepted','测试','测试仓','13800000000');
 UPDATE %[1]s.orders SET logistics_company_id=7449 WHERE id=7430;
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
	return pool, schema
}

func TestProcessingParcelShips300Then200Atomically(t *testing.T) {
	pool, schema := newParcelTestDB(t)
	ctx := context.Background()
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

func TestParcelHistoryDistinguishesCarrierActualFromCustomerReceivable(t *testing.T) {
	pool, schema := newParcelTestDB(t)
	ctx := context.Background()
	if err := freight.NewRepository(pool, schema).EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	_, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s.order_shipping_trackings(order_id,tracking_no) VALUES(7430,'ACTUAL-ONLY');
 INSERT INTO %[1]s.freight_actual_shipments(carrier_id,tracking_no,order_id,customer_id,actual_cents,billed_cents,revision) VALUES(1,'ACTUAL-ONLY',7430,7430,1234,0,1);`, schema))
	if err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool, schema)
	for _, sections := range [][]string{{"shipping", "fees"}, {"shipping"}} {
		pages, err := repo.ProcessingHistoryExport(ctx, 7430, app.ProcessingHistoryQuery{Document: "ACTUAL-ONLY"}, sections)
		if err != nil {
			t.Fatal(err)
		}
		got := pages[0]
		col := -1
		for i, v := range got.Columns {
			if v == "承运商实际运费（元）" {
				col = i
			}
		}
		if len(sections) == 1 {
			if col != -1 {
				t.Fatal("shipping-only customer could see settlement data")
			}
			continue
		}
		if col < 0 || len(got.Rows) != 1 || got.Rows[0].Cells[col] != 12.34 {
			t.Fatalf("free shipping must retain actual carrier cost: %+v", got)
		}
	}
}

func TestProcessingParcelSplitsTenKgAsRealGrams(t *testing.T) {
	pool, schema := newParcelTestDB(t)
	ctx := context.Background()
	_, err := pool.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.orders SET fulfillment_mode='stock' WHERE id=7430;
 UPDATE %[1]s.order_items SET qty=10,unit='kg' WHERE id=7431;
 UPDATE %[1]s.customer_direct_ship_request_items SET qty=10,inventory_unit='kg' WHERE id=7434;
 UPDATE %[1]s.stock_batches SET qty_units=0,remaining_units=0,qty_g=750,remaining_g=750 WHERE id=7435;
 UPDATE %[1]s.stock_ledger_entries SET qty_change_units=0,qty_after_units=0,qty_change_g=750,qty_after_g=750 WHERE item_id=742;
 UPDATE %[1]s.finished_inventory SET onhand_units=0,onhand_loose_g=10000 WHERE product_id=742;
 UPDATE %[1]s.customer_direct_ship_request_allocations SET allocated_qty=0,allocated_g=750,allocated_units=0 WHERE order_id=7430;
 UPDATE %[1]s.order_stock_batch_allocations SET allocated_g=750,allocated_units=0,need_g=750,need_units=0 WHERE order_id=7430;
 INSERT INTO %[1]s.stock_batches(id,batch_code,item_type,item_id,item_name,bom_spec_id,bom_variant_id,owner_customer_id,qty_g,remaining_g,quality_status) VALUES(7437,'B-KG-2','finished_product',742,'熟豆',78,79,7430,9250,9250,'passed');
 INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,item_name,bom_spec_id,bom_variant_id,owner_customer_id,warehouse,source_batch_code,qty_change_g,qty_after_g) VALUES('finished_product',742,'熟豆',78,79,7430,'MA-OUT','B-KG-2',9250,9250);
 INSERT INTO %[1]s.order_stock_batch_allocations(order_id,order_item_id,product_id,bom_spec_id,bom_variant_id,warehouse,batch_id,batch_code,request_id,allocated_g,need_g) VALUES(7430,7431,742,78,79,'MA-OUT',7437,'B-KG-2',7432,9250,9250);
 INSERT INTO %[1]s.customer_direct_ship_request_allocations(request_id,request_item_id,request_order_id,order_id,order_item_id,product_id,bom_spec_id,bom_variant_id,warehouse_code,batch_id,batch_code,allocated_qty,allocated_g) VALUES(7432,7434,7433,7430,7431,742,78,79,'MA-OUT',7437,'B-KG-2',10,9250);`, schema))
	if err != nil {
		t.Fatal(err)
	}
	r := sales.NewRepository(pool, schema)
	for _, tc := range []struct{ qty, left int64 }{{4, 6}, {6, 0}} {
		o, e := r.ProcessingParcelOptions(ctx, 7430, 7430)
		if e != nil || len(o) != 1 || o[0].Available != tc.qty+tc.left {
			t.Fatalf("kg availability=%+v err=%v", o, e)
		}
		p, e := r.ShipProcessingParcel(ctx, salesapp.ProcessingParcelCommand{CustomerID: 7430, OrderID: 7430, Actor: "员工", TrackingNo: fmt.Sprint("TEST-KG-", tc.qty), Items: []salesapp.ProcessingParcelItem{{OrderItemID: 7431, Qty: tc.qty}}})
		if e != nil {
			t.Fatal(e)
		}
		var batch, summary, actual, units int64
		e = pool.QueryRow(ctx, fmt.Sprintf(`SELECT (SELECT SUM(remaining_g) FROM %[1]s.stock_batches WHERE id IN(7435,7437)),(SELECT onhand_loose_g FROM %[1]s.finished_inventory WHERE product_id=742),(SELECT SUM(shipped_g) FROM %[1]s.customer_processing_parcel_items WHERE parcel_id=$1),(SELECT SUM(shipped_units) FROM %[1]s.customer_processing_parcel_items WHERE parcel_id=$1)`, schema), p.ID).Scan(&batch, &summary, &actual, &units)
		if e != nil || batch != tc.left*1000 || summary != batch || actual != tc.qty*1000 || units != 0 {
			t.Fatalf("stock=%d aggregate=%d g=%d pieces=%d err=%v", batch, summary, actual, units, e)
		}
		var remainingCredits int64
		if e = pool.QueryRow(ctx, fmt.Sprintf("SELECT sum(allocated_qty) FROM %s.customer_direct_ship_request_allocations WHERE order_id=7430", schema)).Scan(&remainingCredits); e != nil || remainingCredits != tc.left {
			t.Fatalf("remaining whole units=%d expected=%d err=%v", remainingCredits, tc.left, e)
		}

	}
}

func TestProcessingParcelRecordsCarrierForCustomerAndFreightMatch(t *testing.T) {
	p, s := newParcelTestDB(t)
	ctx := context.Background()
	if err := freight.NewRepository(p, s).EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.logistics_companies(id,name,active) VALUES(7450,'测试A',true),(7451,'测试B',true); UPDATE %[1]s.orders SET logistics_company_id=0 WHERE id=7430`, s)); err != nil {
		t.Fatal(err)
	}
	repo := sales.NewRepository(p, s)
	send := func(tracking string, carrier int64, n int64) error {
		c := salesapp.ProcessingParcelCommand{CustomerID: 7430, OrderID: 7430, Actor: "warehouse", TrackingNo: tracking, Items: []salesapp.ProcessingParcelItem{{OrderItemID: 7431, Qty: n}}}
		c.CarrierID = carrier
		_, err := repo.ShipProcessingParcel(ctx, c)
		return err
	}
	if err := send("CARRIER-300", 7450, 300); err != nil {
		t.Fatal(err)
	}
	view, err := customerfulfillment.NewRepository(p, s).GetMiniDirectShipRequest(ctx, 7430, 7432)
	if err != nil || len(view.Packages) != 1 || view.Packages[0].CarrierName != "测试A" {
		t.Fatalf("actual carrier missing: %+v %v", view.Packages, err)
	}
	if err = send("CARRIER-300", 7451, 300); err == nil {
		t.Fatal("carrier conflict on replay accepted")
	}
	if err = send("CARRIER-200", 7451, 200); err != nil {
		t.Fatal(err)
	}
	view, err = customerfulfillment.NewRepository(p, s).GetMiniDirectShipRequest(ctx, 7430, 7432)
	if err != nil || len(view.Packages) != 2 || view.Packages[0].CarrierName != "测试A" || view.Packages[1].CarrierName != "测试B" {
		t.Fatalf("per parcel carriers: %+v %v", view.Packages, err)
	}
	freightRepo := freight.NewRepository(p, s)
	for _, carrier := range []int64{7450, 7451} {
		result, e := freightRepo.PreviewImport(ctx, carrier, fmt.Sprint("parcel-test-", carrier), "fixture.xlsx", []freight.ImportRow{{RowNo: 2, TrackingNo: "CARRIER-200", ActualCents: 1234}}, "test")
		if e != nil || len(result.Rows) != 1 || (result.Rows[0].OrderID == 7430) != (carrier == 7451) {
			t.Fatalf("freight match for carrier %d: %+v %v", carrier, result, e)
		}
	}
	var id int64
	if err = p.QueryRow(ctx, fmt.Sprintf(`SELECT logistics_company_id FROM %s.orders WHERE id=7430`, s)).Scan(&id); err != nil || id != 7450 {
		t.Fatalf("freight matching carrier %d %v", id, err)
	}
}

func TestProcessingShippingHistoryShowsActualReadinessAndCatalogIdentity(t *testing.T) {
	pool, s := newParcelTestDB(t)
	ctx := context.Background()
	repo := NewRepository(pool, s)
	_, err := pool.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.orders SET fulfillment_mode='stock' WHERE id=7430;
 UPDATE %[1]s.order_items SET item_name='挂耳 10g',spec='10g' WHERE id=7431;
 UPDATE %[1]s.customer_direct_ship_request_allocations SET status='released' WHERE order_id=7430;`, s))
	if err != nil {
		t.Fatal(err)
	}
	assertStatus := func(want string) {
		t.Helper()
		page, err := repo.ProcessingHistory(ctx, 7430, app.ProcessingHistoryQuery{Section: "shipping", Document: "SO-PART", Status: want, Page: 1, Limit: 10})
		if err != nil || len(page.Rows) != 1 {
			t.Fatalf("status %s: %+v %v", want, page, err)
		}
		values := map[string]any{}
		for i, k := range page.Columns {
			values[k] = page.Rows[0].Cells[i]
		}
		if values["商品"] != "挂耳" || values["规格"] != "10g" || values["单位"] != "袋" || values["订单数量"] != 500.0 || values["发货仓库"] != "成品仓" || values["发货状态"] != want {
			t.Fatalf("unexpected customer shipment: %+v", values)
		}
	}
	assertStatus("待备货")
	if _, err = pool.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_direct_ship_request_allocations SET status='reserved' WHERE order_id=7430`, s)); err != nil {
		t.Fatal(err)
	}
	assertStatus("待发货")
}

func TestExpectedHistoryShowsOutputReservedForShippingInNativeUnits(t *testing.T) {
	pool, s := newParcelTestDB(t)
	ctx := context.Background()
	_, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s.processing_job_requests(id,customer_id,request_no) VALUES(7510,7430,'PJ-SUPPLIER');
 INSERT INTO %[1]s.processing_job_request_items(id,request_id,product_name) VALUES(7511,7510,'挂耳');
 INSERT INTO %[1]s.customer_processing_output_reservations(customer_id,request_id,request_item_id,order_id,order_item_id,processing_request_id,processing_request_item_id,product_id,bom_spec_id,bom_variant_id,reserved_qty,converted_qty,converted_native_qty,shortfall_qty,status)
 VALUES(7430,7432,7434,7430,7431,7510,7511,742,78,79,500,300,300,200,'shortfall')`, s))
	if err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool, s)
	q := app.ProcessingHistoryQuery{Section: "expected", Document: "SO-PART", Page: 1, Limit: 20}
	sheets, err := repo.ProcessingHistoryExport(ctx, 7430, q, []string{"expected", "shipping"})
	if err != nil || len(sheets) != 2 || len(sheets[0].Rows) != 1 {
		t.Fatalf("缺少代发预约: %+v %v", sheets, err)
	}
	c := sheets[0].Rows[0].Cells
	if c[1] != "PJ-SUPPLIER" || c[2] != "DS-PART / SO-PART" || c[4] != "袋" || c[5] != 500.0 || c[6] != 300.0 || c[7] != 200.0 || c[8] != "缺口" {
		t.Fatalf("袋分配: %v", c)
	}
	sheets, err = repo.ProcessingHistoryExport(ctx, 7430, q, []string{"expected"})
	if err != nil || len(sheets[0].Rows) != 0 {
		t.Fatalf("无代发权限: %+v %v", sheets, err)
	}
	sheets, err = repo.ProcessingHistoryExport(ctx, 7431, q, []string{"expected", "shipping"})
	if err != nil || len(sheets[0].Rows) != 0 {
		t.Fatalf("其他客户: %+v %v", sheets, err)
	}
	_, err = pool.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.customer_direct_ship_request_items SET inventory_unit='kg' WHERE id=7434;
 UPDATE %[1]s.customer_processing_output_reservations SET reserved_qty=2,converted_qty=0,converted_native_qty=0.75,shortfall_qty=2 WHERE order_id=7430`, s))
	if err != nil {
		t.Fatal(err)
	}
	q.Document = "PJ-SUPPLIER"
	sheets, err = repo.ProcessingHistoryExport(ctx, 7430, q, []string{"expected", "shipping"})
	if err != nil || len(sheets[0].Rows) != 1 {
		t.Fatalf("重量预约: %+v %v", sheets, err)
	}
	c = sheets[0].Rows[0].Cells
	if c[4] != "kg" || c[5] != 2.0 || c[6] != 0.75 || c[7] != 1.25 {
		t.Fatalf("重量分配: %v", c)
	}
}

func TestRecordedShipmentHistoryTotalsAtParcelByOrderProductAndSpec(t *testing.T) {
	pool, schema := newParcelTestDB(t)
	ctx := context.Background()
	_, err := pool.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.order_items SET qty=300 WHERE id=7431;
 INSERT INTO %[1]s.products(id,name) VALUES(743,'独立商品');
 INSERT INTO %[1]s.orders(id,order_no,customer_id,portal_service_code) VALUES(7499,'SO-OTHER',7430,'direct_ship');
 INSERT INTO %[1]s.order_items(id,order_id,line_no,product_id,bom_spec_id,item_name,spec,qty,unit,unit_price,line_total) VALUES
 (7500,7499,1,742,78,'挂耳','A',90,'袋',0,0),(7501,7430,2,742,78,'挂耳','A',200,'袋',0,0),
 (7502,7430,3,742,79,'挂耳','B',70,'袋',0,0),(7503,7430,4,743,80,'独立商品','C',40,'袋',0,0);
 INSERT INTO %[1]s.customer_processing_parcels(id,customer_id,order_id,tracking_no,payload_hash,actor,created_at) VALUES
 (88,7430,7499,'OTHER','h','test','2026-10-01'),(90,7430,7430,'FIRST','h','test','2026-10-01'),(91,7430,7430,'SECOND','h','test','2026-10-01');
 INSERT INTO %[1]s.customer_processing_parcel_items(parcel_id,order_item_id,product_id,bom_spec_id,bom_variant_id,spec_g,product_name,spec,unit,batch_id,batch_code,warehouse,shipped_qty,shipped_g,shipped_units)
 SELECT v.parcel,v.line,i.product_id,i.bom_spec_id,i.bom_variant_id,0,i.item_name,CASE WHEN i.bom_spec_id=78 THEN 'A' ELSE i.spec END,i.unit,0,'','MA-OUT',v.qty,0,v.qty
 FROM (VALUES(88,7500,90),(90,7431,300),(90,7502,70),(90,7503,30),(91,7501,200),(91,7503,10))v(parcel,line,qty)
 JOIN %[1]s.order_items i ON i.id=v.line`, schema))
	if err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool, schema)
	for _, tc := range []struct {
		tracking, product      string
		total, parcel, ordered float64
	}{{"FIRST", "独立商品", 30, 30, 40}, {"SECOND", "挂耳", 500, 200, 500}, {"SECOND", "独立商品", 40, 10, 40}, {"OTHER", "挂耳", 90, 90, 90}} {
		history, e := repo.ProcessingHistory(ctx, 7430, app.ProcessingHistoryQuery{Section: "shipping", Document: tc.tracking, Product: tc.product, Page: 1, Limit: 10})
		if e != nil || len(history.Rows) != 1 {
			t.Fatalf("query %+v: %+v %v", tc, history, e)
		}
		m := map[string]any{}
		for i, c := range history.Columns {
			m[c] = history.Rows[0].Cells[i]
		}
		if m["订单实发"] != tc.total || m["包裹实发"] != tc.parcel || m["订单数量"] != tc.ordered {
			t.Fatalf("运单%s %s: 订单累计/包裹/订货 = %v/%v/%v，期望%v/%v/%v", tc.tracking, tc.product, m["订单实发"], m["包裹实发"], m["订单数量"], tc.total, tc.parcel, tc.ordered)
		}
	}
}

func TestShippingCorrectionCustomerFeeVisibility(t *testing.T) {
	pool, schema := newParcelTestDB(t)
	ctx := context.Background()
	if err := freight.NewRepository(pool, schema).EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	// The original fee and its reversal must remain auditable without becoming
	// customer-facing waybills, refunds, or selectable charges.
	_, err := pool.Exec(ctx, fmt.Sprintf(`
 INSERT INTO %[1]s.freight_actual_shipments(id,carrier_id,tracking_no,order_id,customer_id,actual_cents,billed_cents,revision,released_at)
 VALUES(51,1,'WRONG-SF',7430,7430,0,0,2,now()),(52,1,'RIGHT-SF',7430,7430,800,1300,1,NULL);
 INSERT INTO %[1]s.freight_actual_entries(id,shipment_id,request_key,actual_cents,target_cents,delta_cents,previous_actual_cents,previous_billed_cents,reason,created_by,reverses_id)
 VALUES(61,51,'old',1130,1630,1630,0,0,'old','test',NULL),(62,51,'undo',0,0,-1630,1130,1630,'undo','test',61),(63,52,'new',800,1300,1300,0,0,'new','test',NULL);
 INSERT INTO %[1]s.customer_fee_items(customer_id,source_type,source_id,fee_type,amount,status,note)
 VALUES(7430,'freight_actual',61,'shipping',16.30,'reversed','WRONG-SF'),(7430,'freight_actual',62,'shipping',-16.30,'reversed','internal correction'),(7430,'freight_actual',63,'shipping',13,'unsettled','RIGHT-SF');
 INSERT INTO %[1]s.order_shipping_trackings(order_id,tracking_no) VALUES(7430,'RIGHT-SF');`, schema))
	if err != nil {
		t.Fatal(err)
	}
	portal := NewRepository(pool, schema)
	fulfillment := customerfulfillment.NewRepository(pool, schema)
	fees, err := portal.listFeeItems(ctx, 7430, 20)
	if err != nil || len(fees) != 1 || fees[0].SourceID != 63 {
		t.Errorf("customer fee list includes released freight: %+v %v", fees, err)
	}
	history, err := portal.ProcessingHistory(ctx, 7430, app.ProcessingHistoryQuery{Section: "fees", Page: 1, Limit: 20})
	if err != nil || history.Total != 1 || len(history.Rows) != 1 || history.Rows[0].Cells[9] != 13.0 {
		t.Errorf("fee history includes released freight: %+v %v", history, err)
	}
	account, err := fulfillment.CustomerAccount(ctx, fulfillmentapp.AccountQuery{CustomerID: 7430, View: "order_fees", OrderID: 7430})
	if err != nil || len(account.Fees) != 1 || account.Summary.RefundCents != 0 || len(account.OrderFeeGroups) != 1 || len(account.OrderFeeGroups[0].Shipments) != 1 || account.OrderFeeGroups[0].Shipments[0].TrackingNo != "RIGHT-SF" {
		t.Errorf("released freight reappeared on customer account: fees=%+v refund=%d %v", account.Fees, account.Summary.RefundCents, err)
	}
	bill, err := fulfillment.ListUnbilledCharges(ctx, fulfillmentapp.BillingQuery{CustomerID: 7430, FeeType: "shipping"})
	if err != nil || len(bill.Rows) != 1 || bill.Rows[0].SourceNo != "RIGHT-SF" || bill.Rows[0].DueCents != 1300 {
		t.Errorf("unbilled charges=%+v %v", bill.Rows, err)
	}
	// If the same waybill is entered again without a cost, a released zero
	// balance is not a freshly confirmed zero-cost shipment.
	if _, err = pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.order_shipping_trackings(order_id,tracking_no) VALUES(7430,'WRONG-SF')`, schema)); err != nil {
		t.Fatal(err)
	}
	parcels, err := portal.ProcessingHistory(ctx, 7430, app.ProcessingHistoryQuery{Section: "shipping", Document: "WRONG-SF", IncludeFreight: true, Page: 1, Limit: 20})
	if err != nil || len(parcels.Rows) != 1 || parcels.Rows[0].Cells[len(parcels.Columns)-1] != nil {
		t.Errorf("released zero appears as a confirmed carrier cost: %+v %v", parcels, err)
	}
}
