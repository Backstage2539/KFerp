package sales

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	postgressales "orderapp/internal/infrastructure/postgres/sales"

	"github.com/labstack/echo/v4"
)

func TestOnDemandBulkTracking(t *testing.T) {
	t.Run("archived", func(t *testing.T) { checkOnDemandTracking(t, true, false) })
	t.Run("published", func(t *testing.T) { checkOnDemandTracking(t, false, false) })
	t.Run("two lines across batches", func(t *testing.T) { checkOnDemandTracking(t, true, true) })
}

func checkOnDemandTracking(t *testing.T, archived, split bool) {
	pool, schema := newOrderAPITestDB(t)
	ctx := context.Background()
	seedOrderAPITestData(t, ctx, pool, schema)
	if err := postgressales.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	seedOrderAPIBOMSpecIdentity(t, ctx, pool, schema)
	exec := func(sql string) { t.Helper(); mustExecOrderAPITestSQL(t, ctx, pool, fmt.Sprintf(sql, schema)) }
	exec(`
 UPDATE %[1]s.product_bom_spec_migrations SET state='ready' WHERE product_id=7;
 CREATE TABLE %[1]s.work_orders(id bigint PRIMARY KEY,product_id bigint,bom_spec_id bigint,bom_variant_id bigint,bom_version_id bigint);
 CREATE TABLE %[1]s.production_operation_events(id bigint PRIMARY KEY,work_order_id bigint);
 INSERT INTO %[1]s.work_orders VALUES(301,7,9001,9101,8101);
 INSERT INTO %[1]s.production_operation_events VALUES(401,301);
 ALTER TABLE %[1]s.orders ADD COLUMN IF NOT EXISTS fulfillment_mode text NOT NULL DEFAULT '';
 ALTER TABLE %[1]s.orders ADD COLUMN IF NOT EXISTS delivery_mode text NOT NULL DEFAULT 'ship';
 ALTER TABLE %[1]s.order_stock_batch_allocations ADD COLUMN IF NOT EXISTS order_item_id bigint NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS warehouse text NOT NULL DEFAULT 'finished_goods', ADD COLUMN IF NOT EXISTS request_id bigint DEFAULT 0;
 CREATE TABLE IF NOT EXISTS %[1]s.warehouses(code text PRIMARY KEY,active boolean,customer_id bigint,is_virtual boolean default false);
 INSERT INTO %[1]s.warehouses(code,active,customer_id) VALUES ('finished_goods',true,0) ON CONFLICT DO NOTHING;
 ALTER TABLE %[1]s.stock_batches ADD COLUMN IF NOT EXISTS owner_customer_id bigint NOT NULL DEFAULT 0;
 ALTER TABLE %[1]s.finished_inventory ADD COLUMN IF NOT EXISTS owner_customer_id bigint NOT NULL DEFAULT 0;
 ALTER TABLE %[1]s.stock_ledger_entries ADD COLUMN IF NOT EXISTS owner_customer_id bigint NOT NULL DEFAULT 0;
 UPDATE %[1]s.production_bom_version_variants SET inventory_unit='kg' WHERE id=9101;
 INSERT INTO %[1]s.production_bom_version_variants(id,version_id,bom_spec_id,spec_name_snapshot,inventory_unit) VALUES (9201,8101,9001,'kg','kg');
 UPDATE %[1]s.production_bom_specs SET inventory_unit='kg' WHERE id=9001;
 INSERT INTO %[1]s.ship_statuses(id,name) VALUES (2,'已发货') ON CONFLICT DO NOTHING;
 INSERT INTO %[1]s.orders(id,order_no,order_date,customer_id,order_type_id,ship_status_id,ship_method,source_warehouse,portal_service_code,fulfillment_mode,receiver_name,receiver_phone,receiver_address)
 VALUES (33,'SO-BULK',CURRENT_DATE,3,1,1,'sf_small','finished_goods','direct_ship','on_demand','测试员','13800000000','测试地址'),
 (34,'SO-OTHER',CURRENT_DATE,3,1,1,'sf_small','finished_goods','','','','','');
 INSERT INTO %[1]s.order_items(order_id,line_no,product_id,item_name,qty,unit,sales_unit,spec,product_kind,bom_spec_id,bom_variant_id)
 VALUES (33,1,7,'称重商品',3,'kg','kg','1KG','generic',9001,9101);
 INSERT INTO %[1]s.finished_inventory(product_id,bom_spec_id,bom_variant_id,spec_g,warehouse,onhand_units,onhand_loose_g)
 VALUES (7,9001,9101,0,'finished_goods',0,3000);
 INSERT INTO %[1]s.stock_batches(id,batch_code,item_type,item_id,bom_spec_id,bom_variant_id,qty_g,remaining_g)
 VALUES (201,'BULK-A','finished_product',7,9001,9101,3000,3000);
 INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,bom_spec_id,bom_variant_id,source_doc_type,source_doc_id,source_batch_code,qty_change_g,qty_after_g)
 VALUES ('finished_product',7,9001,9101,'production_operation_event',401,'BULK-A',3000,3000);`)
	e := newOrderAPITestEcho(pool, schema)
	fill := func(want int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/orders/33/shipping-tracking", strings.NewReader(`{"tracking_no":"SF-BULK-1"}`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("tracking HTTP %d, want %d: %s", rec.Code, want, rec.Body.String())
		}
	}
	check := func(sql string) {
		t.Helper()
		var ok bool
		if err := pool.QueryRow(ctx, fmt.Sprintf(sql, schema)).Scan(&ok); err != nil || !ok {
			t.Fatalf("check %s: %t, %v", sql, ok, err)
		}
	}
	// A shipment must use a real, releasable factory batch with the frozen version.
	for _, tc := range []struct{ set, reset string }{
		{"bom_variant_id=9201", "bom_variant_id=9101"},
		{"owner_customer_id=3", "owner_customer_id=0"},
		{"quality_status='hold'", "quality_status='unchecked'"},
		{"remaining_g=2999", "remaining_g=3000"},
	} {
		exec("UPDATE %[1]s.stock_batches SET " + tc.set + " WHERE id=201")
		fill(http.StatusBadRequest)
		exec("UPDATE %[1]s.stock_batches SET " + tc.reset + " WHERE id=201")
	}
	exec(`UPDATE %[1]s.stock_ledger_entries SET warehouse='wip' WHERE source_batch_code='BULK-A'`)
	fill(http.StatusBadRequest)
	exec(`UPDATE %[1]s.stock_ledger_entries SET warehouse='finished_goods' WHERE source_batch_code='BULK-A';
 INSERT INTO %[1]s.order_stock_batch_allocations(order_id,product_id,bom_spec_id,bom_variant_id,batch_id,batch_code,allocated_g)
 VALUES (34,7,9001,9101,201,'BULK-A',1);`)
	fill(http.StatusBadRequest)
	exec(`DELETE FROM %[1]s.order_stock_batch_allocations WHERE order_id=34;
 CREATE TABLE %[1]s.work_order_material_reservations(id bigint, status text);
 CREATE TABLE %[1]s.work_order_material_reservation_batches(reservation_id bigint,stock_batch_id bigint,status text,component_type text,
   reserved_g bigint, consumed_g bigint, returned_g bigint, reserved_units bigint, consumed_units bigint, returned_units bigint);
 INSERT INTO %[1]s.work_order_material_reservations VALUES (99,'reserved');
 INSERT INTO %[1]s.work_order_material_reservation_batches VALUES (99,201,'reserved','product',50,0,0,0,0,0);`)
	fill(http.StatusBadRequest)
	exec(`UPDATE %[1]s.work_order_material_reservation_batches SET returned_g=50;`)
	check(`SELECT ship_status_id=1 AND coalesce(ship_tracking_no,'')='' AND
   NOT EXISTS (SELECT 1 FROM %[1]s.order_shipping_trackings WHERE order_id=33) AND
   NOT EXISTS (SELECT 1 FROM %[1]s.order_stock_deductions WHERE order_id=33) AND
   (SELECT onhand_loose_g=3000 FROM %[1]s.finished_inventory WHERE product_id=7 AND bom_spec_id=9001)
   FROM %[1]s.orders WHERE id=33`)
	exec(`UPDATE %[1]s.product_bom_spec_migrations SET state='cutover' WHERE product_id=7;`)
	if split {
		exec(`UPDATE %[1]s.order_items SET qty=1 WHERE order_id=33;
   INSERT INTO %[1]s.order_items(order_id,line_no,product_id,item_name,qty,unit,sales_unit,spec,product_kind,bom_spec_id,bom_variant_id)
   VALUES(33,2,7,'称重商品',2,'kg','kg','1KG','generic',9001,9101);
   UPDATE %[1]s.stock_batches SET qty_g=1500,remaining_g=1500 WHERE id=201;
   UPDATE %[1]s.stock_ledger_entries SET qty_change_g=1500,qty_after_g=1500 WHERE source_batch_code='BULK-A';
   INSERT INTO %[1]s.stock_batches(id,batch_code,item_type,item_id,bom_spec_id,bom_variant_id,qty_g,remaining_g)
   VALUES (202,'BULK-B','finished_product',7,9001,9101,1500,1500);
   INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,bom_spec_id,bom_variant_id,source_doc_type,source_doc_id,source_batch_code,qty_change_g,qty_after_g)
   VALUES ('finished_product',7,9001,9101,'production_operation_event',401,'BULK-B',1500,3000);`)
	}
	if archived {
		exec(`UPDATE %[1]s.production_bom_versions SET status='archived' WHERE id=8101;
 INSERT INTO %[1]s.production_bom_versions(id,bom_id,version_no,status) VALUES (8102,8001,'V002','published');
 INSERT INTO %[1]s.production_bom_output_bindings(bom_id,bom_version_id,output_type,output_id,is_default) VALUES (8001,8102,'product',7,true);
 INSERT INTO %[1]s.production_bom_version_variants(id,version_id,bom_spec_id,spec_name_snapshot,inventory_unit) VALUES (9301,8102,9001,'kg','kg');`)
	}
	if archived && !split {
		allocation := fmt.Sprintf(`INSERT INTO %[1]s.order_stock_batch_allocations(order_id,order_item_id,product_id,bom_spec_id,bom_variant_id,batch_id,batch_code,warehouse,need_g,allocated_g)
 SELECT 33,id,7,9001,9101,201,'BULK-A','finished_goods',3000,$1 FROM %[1]s.order_items WHERE order_id=33`, schema)
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, allocation, 3000)
		tx.Rollback(ctx)
		if err != nil {
			t.Fatalf("frozen batch allocation: %v", err)
		}
		if _, err = pool.Exec(ctx, allocation, 3001); err == nil || !strings.Contains(err.Error(), "bom_variant_not_current") {
			t.Fatalf("unexpected over-allocation result: %v", err)
		}
		// No historical ledger entry or deduction without an exact matching allocation.
		for _, sql := range []string{
			`INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,bom_spec_id,bom_variant_id,source_doc_type,source_doc_id,source_batch_code,qty_change_g,qty_before_g,qty_after_g) VALUES ('finished_product',7,9001,9101,'sales_order_shipment',33,'BULK-A',-3000,3000,0)`,
			`INSERT INTO %[1]s.order_stock_deductions(order_id,product_id,bom_spec_id,bom_variant_id,batch_id,batch_code,deducted_g,source_doc_type,source_doc_id) VALUES (33,7,9001,9101,201,'BULK-A',3000,'sales_order_shipment_inventory_sync_v2',33)`,
		} {
			if _, err = pool.Exec(ctx, fmt.Sprintf(sql, schema)); err == nil || !strings.Contains(err.Error(), "bom_variant_not_current") {
				t.Fatalf("unexpected unallocated movement result: %v", err)
			}
		}
	}
	fill(http.StatusOK)
	fill(http.StatusOK)
	check(`SELECT count(*)=1 FROM %[1]s.order_shipping_trackings WHERE order_id=33`)
	check(`SELECT s.name='已发货' AND o.ship_tracking_no='SF-BULK-1' FROM %[1]s.orders o JOIN %[1]s.ship_statuses s ON s.id=o.ship_status_id WHERE o.id=33`)
	check(`SELECT remaining_g=0 AND remaining_units=0 FROM %[1]s.stock_batches WHERE id=201`)
	check(`SELECT onhand_loose_g=0 AND onhand_units=0 FROM %[1]s.finished_inventory WHERE product_id=7 AND bom_spec_id=9001`)
	if split {
		check(`SELECT count(*)=3 AND sum(allocated_g)=3000 AND sum(allocated_units)=0 FROM %[1]s.order_stock_batch_allocations WHERE order_id=33`)
		check(`SELECT remaining_g=0 AND remaining_units=0 FROM %[1]s.stock_batches WHERE id=202`)
		check(`SELECT count(*)=2 AND sum(deducted_g)=3000 AND sum(deducted_units)=0 FROM %[1]s.order_stock_deductions WHERE order_id=33`)
		check(`SELECT count(*)=2 AND sum(qty_change_g)=-3000 FROM %[1]s.stock_ledger_entries WHERE source_doc_id=33 AND source_doc_type='sales_order_shipment'`)
	} else {
		check(`SELECT count(*)=1 FROM %[1]s.order_stock_deductions WHERE order_id=33 AND batch_id=201 AND bom_variant_id=9101 AND deducted_g=3000 AND deducted_units=0`)
		check(`SELECT count(*)=1 FROM %[1]s.stock_ledger_entries WHERE source_doc_id=33 AND source_doc_type='sales_order_shipment' AND qty_change_g=-3000 AND qty_change_units=0 AND source_batch_code='BULK-A'`)
	}
	check(`SELECT count(*)>0 FROM %[1]s.order_audit_logs WHERE order_id=33 AND field='ship_tracking_no'`)
}
