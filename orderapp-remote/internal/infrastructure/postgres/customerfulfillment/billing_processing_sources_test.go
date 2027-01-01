package customerfulfillment

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerfulfillment"
	api "orderapp/internal/interfaces/http/customerfulfillment"
)

func seedStockProcessingSources(t *testing.T) (*Repository, func(string)) {
	t.Helper()
	pool, schema := seedPR703StockProduct(t)
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(context.Background(), fmt.Sprintf(sql, schema)); err != nil {
			t.Fatal(err)
		}
	}
	exec(`
 INSERT INTO %[1]s.customer_service_capabilities(customer_id,capability_code,enabled) VALUES(501,'settlement',true);
 INSERT INTO %[1]s.orders(id,order_no,customer_id,order_date,grand_total,portal_service_code,fulfillment_mode)
 VALUES(884,'SO-884',501,'2027-01-01',0,'direct_ship','stock');
 INSERT INTO %[1]s.order_items(id,order_id,line_no,product_id,item_name,spec,qty,unit,bom_spec_id,bom_variant_id)
 VALUES(884,884,1,910,'零售咖啡','454g袋',20,'袋',7031,7032);
 INSERT INTO %[1]s.freight_actual_shipments(id,carrier_id,order_id,customer_id,tracking_no) VALUES(884,1,884,501,'SF-884');
 INSERT INTO %[1]s.freight_actual_entries(id,shipment_id,request_key,actual_cents,target_cents,delta_cents,previous_actual_cents,previous_billed_cents,reason,created_by)
 VALUES(885,884,'trace',1250,1250,1250,0,0,'test','test');
 INSERT INTO %[1]s.customer_fee_items(id,customer_id,source_type,source_id,fee_type,amount,status)
 VALUES (901,501,'freight_actual',885,'shipping',12.50,'unsettled'),(902,501,'direct_ship_order',884,'direct_ship_service',2,'unsettled');
 INSERT INTO %[1]s.processing_job_requests(id,customer_id,request_no,dynamic_parent_id,created_at)
 VALUES(71,501,'PJ-71',0,'2026-12-31'),(72,501,'PJ-72',71,'2026-12-31'),(73,501,'PJ-73',0,'2026-12-31');
 INSERT INTO %[1]s.processing_job_request_items(id,request_id,product_id,bom_spec_id,bom_variant_id,product_name,spec_name,inventory_unit,linked_work_order_id)
 VALUES(82,72,910,7031,7032,'零售咖啡','454g袋','袋',92),(83,73,910,7031,7032,'零售咖啡','454g袋','袋',93);
 INSERT INTO %[1]s.work_orders(id,work_order_no,product_id,bom_spec_id,bom_variant_id,customer_id,processing_request_item_id,status,inventory_unit)
 VALUES(92,'WO-92',910,7031,7032,501,82,'completed','袋'),(93,'WO-93',910,7031,7032,501,0,'completed','袋');
 INSERT INTO %[1]s.production_operation_events(id,work_order_id,job_card_id,status,request_id,expected_version,operator,input_unit,output_qty,output_unit,warehouse,receipt_enabled,final_output,payload,result)
 VALUES(502,92,1,'posted','EV-502','1','test','袋',20,'袋','A1',true,true,'{}','{}');
 INSERT INTO %[1]s.stock_entries(id,entry_no,entry_type,purpose,status,work_order_id,source_type,source_id)
 VALUES(802,'RE-2','finished_receipt','manufacture','submitted',92,'operation_completion',502),
       (803,'RE-3','finished_receipt','manufacture','submitted',93,'work_order_complete',93);
 INSERT INTO %[1]s.stock_entry_items(stock_entry_id,item_type,product_id,bom_spec_id,bom_variant_id,owner_customer_id,batch_code,qty_units)
 VALUES(802,'finished_product',910,7031,7032,501,'FP-A',20),(803,'finished_product',910,7031,7032,501,'FP-B',8);
 INSERT INTO %[1]s.stock_batches(id,batch_code,item_type,item_id,item_name,bom_spec_id,bom_variant_id,owner_customer_id,qty_units,remaining_units,source_doc_type,source_doc_id)
 VALUES(882,'FP-A','finished_product',910,'零售咖啡',7031,7032,501,20,0,'production_operation_event',502),
       (883,'FP-B','finished_product',910,'零售咖啡',7031,7032,501,8,0,'stock_entry',803);
 INSERT INTO %[1]s.customer_direct_ship_requests(id,customer_id,request_no) VALUES(884,501,'DS-884');
 INSERT INTO %[1]s.customer_direct_ship_request_items(id,request_id,product_id,bom_spec_id,bom_variant_id,qty) VALUES(884,884,910,7031,7032,20);
 INSERT INTO %[1]s.customer_direct_ship_request_orders(id,request_id,order_id) VALUES(884,884,884);
 INSERT INTO %[1]s.customer_direct_ship_request_allocations(request_id,request_item_id,request_order_id,order_id,order_item_id,product_id,bom_spec_id,bom_variant_id,warehouse_code,batch_id,batch_code,allocated_qty,allocated_units)
 VALUES(884,884,884,884,884,910,7031,7032,'A1',882,'FP-A',20,20);
 INSERT INTO %[1]s.order_stock_deductions(order_id,product_id,bom_spec_id,bom_variant_id,batch_id,batch_code,deducted_units,source_doc_type,source_doc_id)
 VALUES(884,910,7031,7032,882,'FP-A',20,'sales_order_shipment_inventory_sync_v2',884);`)
	return NewRepository(pool, schema), exec
}

func TestStockProcessingSourcesHTTP(t *testing.T) {
	repo, exec := seedStockProcessingSources(t)
	type charge struct {
		Type    string              `json:"charge_type"`
		No      string              `json:"source_no"`
		Parent  string              `json:"dispatch_parent_no"`
		ID      int64               `json:"source_id"`
		Sources []map[string]string `json:"processing_sources"`
		Due     int64               `json:"due_cents"`
	}
	readPage := func(finance bool, filter string, groups, fees int, cents int64) []charge {
		t.Helper()
		e := echo.New()
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c echo.Context) error { c.Set("basic_auth_admin", finance); return next(c) }
		})
		api.RegisterRoutes(e, api.Dependencies{CustomerFulfillment: app.NewService(repo)})
		w := httptest.NewRecorder()
		e.ServeHTTP(w, httptest.NewRequest("GET", "/api/customer-fulfillment/501/billing/unbilled?date_from=2027-01-01&date_to=2027-01-01&group_orders=1&group_processing=1"+filter, nil))
		var page struct {
			Rows  []charge `json:"rows"`
			Total int      `json:"total"`
			Cents int64    `json:"fulfillment_cents"`
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &page) != nil || page.Total != groups || len(page.Rows) != fees || page.Cents != cents {
			t.Fatalf("billing changed: %d %s", w.Code, w.Body)
		}
		return page.Rows
	}
	read := func(finance bool, filter string) []charge {
		t.Helper()
		if filter == "&fee_type=shipping" {
			return readPage(finance, filter, 1, 1, 1250)
		}
		return readPage(finance, filter, 1, 2, 1450)
	}
	for _, row := range read(true, "") {
		if len(row.Sources) != 1 {
			t.Fatalf("expected one shipped batch on each fee, got %+v", row)
		}
		s := row.Sources[0]
		if s["request_date"] != "2026-12-31" || s["request_no"] != "PJ-71" || s["batch_no"] != "PJ-72" || s["batch_code"] != "FP-A" || s["quantity"] != "20" || s["unit"] != "袋" || s["product_name"] != "零售咖啡" || s["spec"] != "454g袋" {
			t.Fatalf("incorrect shipment: %+v", s)
		}
	}
	freight := read(true, "&fee_type=shipping")
	if len(freight) != 1 || freight[0].Due != 1250 || len(freight[0].Sources) != 1 {
		t.Fatalf("freight-only row %+v", freight)
	}
	assertHidden := func(allowed bool) {
		t.Helper()
		for _, row := range read(allowed, "") {
			if len(row.Sources) > 0 {
				t.Fatalf("unexpected source: %+v", row)
			}
		}
	}
	assertHidden(false)
	for _, change := range []struct{ table, field, where, bad, good string }{
		{"orders", "fulfillment_mode", "id=884", "'on_demand'", "'stock'"},
		{"stock_batches", "owner_customer_id", "id=882", "502", "501"},
		{"order_stock_deductions", "bom_variant_id", "order_id=884", "7033", "7032"},
		{"processing_job_requests", "customer_id", "id=71", "502", "501"},
		{"stock_entries", "status", "id=802", "'cancelled'", "'submitted'"},
		{"order_stock_deductions", "deducted_units", "order_id=884", "0", "20"},
	} {
		update := "UPDATE %[1]s." + change.table + " SET " + change.field + "=VALUE WHERE " + change.where
		exec(strings.Replace(update, "VALUE", change.bad, 1))
		assertHidden(true)
		exec(strings.Replace(update, "VALUE", change.good, 1))
	}
	// The receipt can be posted through stock operations, with the item
	// (not the header) as the batch source.
	exec(`UPDATE %[1]s.stock_batches SET source_doc_type='stock_entry_item',
 source_doc_id=(SELECT id FROM %[1]s.stock_entry_items WHERE stock_entry_id=803) WHERE id=883;
 UPDATE %[1]s.work_orders SET output_product_id=910 WHERE id=92;`)
	if got := read(true, "")[0].Sources; len(got) != 1 || got[0]["request_no"] != "PJ-71" {
		t.Fatalf("explicit output not traced: %+v", got)
	}
	exec(`INSERT INTO %[1]s.stock_entries(id,entry_no,entry_type,status) VALUES(804,'MOVE','finished_transfer','submitted');
 INSERT INTO %[1]s.stock_batches(id,batch_code,item_type,item_id,item_name,bom_spec_id,bom_variant_id,owner_customer_id,qty_units,remaining_units,source_doc_type,source_doc_id)
 VALUES(884,'FP-MOVE','finished_product',910,'零售咖啡',7031,7032,501,20,0,'stock_entry_transfer',44);
 INSERT INTO %[1]s.stock_entry_finished_batch_moves(id,stock_entry_id,stock_entry_item_id,source_batch_id,source_batch_code,target_batch_id,target_batch_code,bom_spec_id,bom_variant_id,qty_units)
 VALUES(44,804,1,882,'FP-A',884,'FP-MOVE',7031,7032,20);
 UPDATE %[1]s.order_stock_deductions SET batch_id=884,batch_code='FP-MOVE' WHERE order_id=884;`)
	if got := read(true, "")[0].Sources; len(got) != 1 || got[0]["request_no"] != "PJ-71" || got[0]["batch_code"] != "FP-MOVE" {
		t.Fatalf("moved stock: %+v", got)
	}
	exec("UPDATE %[1]s.stock_batches SET owner_customer_id=502 WHERE id=882")
	assertHidden(true)
	exec(`UPDATE %[1]s.stock_batches SET owner_customer_id=501 WHERE id=882;
 UPDATE %[1]s.order_stock_deductions SET batch_id=882,batch_code='FP-A',deducted_units=12 WHERE order_id=884;
 INSERT INTO %[1]s.order_stock_deductions(order_id,product_id,bom_spec_id,bom_variant_id,batch_id,batch_code,deducted_units,source_doc_type,source_doc_id)
 VALUES(884,910,7031,7032,883,'FP-B',8,'sales_order_shipment_inventory_sync_v2',884);`)
	// When the final parcel ships the system also stores an aggregate deduction.
	exec(`
 INSERT INTO %[1]s.customer_processing_parcels(id,customer_id,order_id,tracking_no,payload_hash,actor,complete)
 VALUES(51,501,884,'SF-884','a','test',false),(52,501,884,'SF-885','b','test',true);
 INSERT INTO %[1]s.customer_processing_parcel_items(parcel_id,order_item_id,product_id,bom_spec_id,bom_variant_id,spec_g,product_name,spec,unit,batch_id,batch_code,warehouse,shipped_qty,shipped_g,shipped_units)
 VALUES(51,884,910,7031,7032,0,'零售咖啡','454g袋','袋',882,'FP-A','A1',12,0,12),
       (52,884,910,7031,7032,0,'零售咖啡','454g袋','袋',883,'FP-B','A1',8,0,8);`)
	mixed := readPage(true, "", 2, 3, 1450)
	checkRef := func(ref charge) {
		t.Helper()
		if ref.Type != "stock_dispatch_reference" || ref.Parent != "PJ-73" || ref.No != "SO-884" || ref.Due != 0 || ref.ID != 0 || len(ref.Sources) != 2 {
			t.Fatalf("secondary request: %+v", ref)
		}
	}
	checkRef(mixed[2])
	checkRef(readPage(true, "&fee_type=shipping&limit=1&page=2", 2, 1, 1250)[0])
	src := mixed[0].Sources
	if len(src) != 2 || src[0]["request_no"] != "PJ-71" || src[0]["quantity"] != "12" || src[0]["tracking_no"] != "SF-884" || src[1]["request_no"] != "PJ-73" || src[1]["batch_no"] != "" || src[1]["quantity"] != "8" || src[1]["tracking_no"] != "SF-885" {
		t.Fatalf("split parcel attribution: %+v", src)
	}
	exec("UPDATE %[1]s.stock_batches SET source_doc_id=999 WHERE id=883")
	if got := read(true, "")[0].Sources; len(got) != 2 || got[1]["request_no"] != "" {
		t.Fatalf("wrong receipt item: %+v", got)
	}
	exec(`UPDATE %[1]s.stock_batches SET source_doc_id=(SELECT id FROM %[1]s.stock_entry_items WHERE stock_entry_id=803) WHERE id=883;
 UPDATE %[1]s.processing_job_requests SET customer_id=502 WHERE id=73;`)
	src = read(true, "")[0].Sources
	if len(src) != 2 || src[0]["request_no"] != "PJ-71" || src[1]["request_no"] != "" || src[1]["quantity"] != "8" {
		t.Fatalf("partially untraced shipment %+v", src)
	}
}

func TestStockProcessingQuantity(t *testing.T) {
	for _, tc := range []struct {
		units, grams                int64
		unit, quantity, displayUnit string
	}{
		{20, 4540, "袋", "20", "袋"},
		{0, 1250, "kg", "1.25", "kg"},
		{0, 20, "克", "20", "克"},
		{0, 230, "", "230", "g"},
		{3, 0, "", "3", "件"},
	} {
		n, u := stockProcessingQuantity(tc.units, tc.grams, tc.unit)
		if n != tc.quantity || u != tc.displayUnit {
			t.Errorf("%+v got %s %s", tc, n, u)
		}
	}
}
