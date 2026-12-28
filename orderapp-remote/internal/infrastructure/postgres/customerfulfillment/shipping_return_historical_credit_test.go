package customerfulfillment

import (
	"context"
	"fmt"
	"slices"
	"testing"

	app "orderapp/internal/application/sales"
	d "orderapp/internal/domain/shippingreturn"
	fp "orderapp/internal/infrastructure/postgres/freight"
	migration "orderapp/internal/infrastructure/postgres/productspecmigration"
	sp "orderapp/internal/infrastructure/postgres/sales"
)

// An old order had already received its own 12 units before being included
// again in a shared 12-unit completion. A simple pro rata split of the second
// log leaves 6 units missing for the November order, despite full production.
func TestShippingReturnHistoricalProductionCredit(t *testing.T) {
	pool, schema := seedPR703StockProduct(t)
	ctx := context.Background()
	if err := fp.NewRepository(pool, schema).EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(sql, schema)); err != nil {
			t.Fatal(err)
		}
	}
	exec(`
INSERT INTO %[1]s.warehouses(code,name,kind,active) VALUES('finished_goods','成品仓','finished',true) ON CONFLICT(code) DO NOTHING;
INSERT INTO %[1]s.orders(id,order_no,order_date,customer_id,receiver_name,receiver_phone,process_status_id,logistics_company_id,source_warehouse)
VALUES (83201,'CREDIT-OLD','2026-10-22',501,'测试','13800001234',NULL,1,'finished_goods'),
       (83202,'CREDIT-OTHER','2026-10-26',501,'另单','13800005678',NULL,1,'finished_goods'),
       (83203,'CREDIT-NOV','2026-11-02',501,'测试','13800001234',NULL,1,'finished_goods');
INSERT INTO %[1]s.order_items(order_id,line_no,product_id,bom_spec_id,bom_variant_id,item_name,spec,qty,unit,unit_price,line_total)
VALUES(83201,1,910,7031,7032,'咖啡','454g袋',12,'袋',30,360),
      (83202,1,910,7031,7032,'咖啡','454g袋',2,'袋',30,60),
      (83203,1,910,7031,7032,'咖啡','454g袋',12,'袋',30,360);
INSERT INTO %[1]s.produce_running_items(id,batch_id,product_id,bom_spec_id,bom_variant_id,product_name,spec_g,need_g,order_nos,status,planned_units,finished_at)
VALUES (851,'RUN-OLD',910,7031,7032,'咖啡',0,5448,'CREDIT-OLD','done',12,'2026-10-24'),
       (852,'RUN-SHARED',910,7031,7032,'咖啡',0,5448,'CREDIT-OLD, CREDIT-NOV','done',12,'2026-11-03'),
       (853,'RUN-OTHER',910,7031,7032,'咖啡',0,908,'CREDIT-OTHER','done',2,'2026-11-04');
INSERT INTO %[1]s.work_orders(work_order_no,running_item_id,batch_id,product_id,bom_spec_id,bom_variant_id,order_nos,status,completed_at)
SELECT 'WO-'||batch_id,id,batch_id,product_id,bom_spec_id,bom_variant_id,order_nos,'completed',finished_at
FROM %[1]s.produce_running_items WHERE id IN(851,852,853);
INSERT INTO %[1]s.production_logs(running_item_id,batch_id,product_id,bom_spec_id,bom_variant_id,product_name,spec_g,order_nos,finished_units,finished_total_g,finished_at)
SELECT id,batch_id,product_id,bom_spec_id,bom_variant_id,product_name,spec_g,order_nos,planned_units,need_g,finished_at
FROM %[1]s.produce_running_items WHERE id IN(851,852,853) ORDER BY id;
INSERT INTO %[1]s.stock_batches(batch_code,item_type,item_id,item_name,spec_g,bom_spec_id,bom_variant_id,owner_customer_id,qty_units,remaining_units,quality_status)
VALUES('CREDIT-V1','finished_product',910,'咖啡',0,7031,7032,0,26,26,'passed');
INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,item_name,owner_customer_id,spec_g,bom_spec_id,bom_variant_id,warehouse,source_doc_type,source_doc_id,source_batch_code,qty_change_units,qty_after_units)
VALUES('finished_product',910,'咖啡',0,0,7031,7032,'finished_goods','production_run',852,'CREDIT-V1',26,26);
UPDATE %[1]s.production_bom_versions SET status='archived' WHERE id=7030;
INSERT INTO %[1]s.production_bom_versions(id,bom_id,version_no,status,output_qty,output_unit) VALUES(7033,7030,'V2','published',1,'袋');
INSERT INTO %[1]s.production_bom_version_variants(id,version_id,bom_spec_id,spec_name_snapshot,inventory_unit,is_default,logistics_weight_g)
VALUES(7034,7033,7031,'454g袋','袋',true,454);
UPDATE %[1]s.production_bom_output_bindings SET bom_version_id=7033 WHERE output_type='product' AND output_id=910;
INSERT INTO %[1]s.stock_batches(batch_code,item_type,item_id,item_name,spec_g,bom_spec_id,bom_variant_id,owner_customer_id,qty_units,remaining_units,quality_status)
VALUES('CREDIT-V2','finished_product',910,'咖啡',0,7031,7034,0,26,0,'passed');
INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,item_name,owner_customer_id,spec_g,bom_spec_id,bom_variant_id,warehouse,source_doc_type,source_doc_id,source_batch_code,qty_change_units,qty_after_units)
VALUES('finished_product',910,'咖啡',0,0,7031,7034,'finished_goods','production_run',854,'CREDIT-V2',26,26);
INSERT INTO %[1]s.finished_inventory(product_id,bom_spec_id,bom_variant_id,spec_g,warehouse,owner_customer_id,onhand_units)
VALUES(910,7031,7034,0,'finished_goods',0,26);`)
	if err := migration.EnsureAuthorityProjection(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	repo := sp.NewRepository(pool, schema)
	cfg := d.DefaultTemplate()
	cfg.CarrierID = 1
	batch, err := repo.ImportShippingReturn(ctx, "tester", "credit.xlsx", "credit-nov", cfg, []d.Row{
		{RowNo: 2, TrackingNo: "SF-CREDIT", Receiver: "测*", Phone: "138****1234", Time: "2026-11-04 12:00:00", ActualCents: 610, Status: "pending"},
	})
	if err != nil || batch.Pending != 1 || batch.Updated != 0 || len(batch.Rows) != 1 || len(batch.Rows[0].Candidates) != 2 || batch.Rows[0].BulkEligible {
		t.Fatalf("shared recipient requires a manual choice, got %+v %v", batch, err)
	}
	candidate := func(wantReady bool) d.Row {
		t.Helper()
		matches, err := repo.ShippingReturnCandidates(ctx, 83203)
		if err != nil || len(matches) != 1 || matches[0].OrderID != 83203 || matches[0].ID != batch.Rows[0].ID {
			t.Fatalf("expected one waybill for the November order, got %+v %v", matches, err)
		}
		c := matches[0]
		if c.CanSelect != wantReady || (!wantReady && c.BlockReason == "") {
			t.Fatalf("November shipment readiness = %v, want %v, reason %q", c.CanSelect, wantReady, c.BlockReason)
		}
		return c
	}
	assertReadyList := func(number string, want int) {
		t.Helper()
		list, err := repo.ListOrders(ctx, app.OrderListQuery{Q: number, ShipReadyOnly: true, Limit: 10})
		if err != nil || len(list.Rows) != want || list.Summary.Orders != want || list.HasNext {
			t.Fatalf("ready list for %s: rows=%d total=%d hasNext=%v, want %d: %v", number, len(list.Rows), list.Summary.Orders, list.HasNext, want, err)
		}
		if want == 1 {
			o := list.Rows[0]
			if o.ID != 83203 || o.OrderNo != number || o.ProcessStatus != "生产完成" || o.FulfillmentProgress == nil || !o.FulfillmentProgress.CanShip || o.FulfillmentProgress.Production != "生产完成" {
				t.Fatalf("wrong order or progress in ready list: %s %s %+v", o.OrderNo, o.ProcessStatus, o.FulfillmentProgress)
			}
		}
	}
	assertReadyList("CREDIT-NOV", 1)
	assertReadyList("CREDIT-OLD", 0)
	exec("INSERT INTO %[1]s.order_shipping_trackings(order_id,tracking_no) VALUES(83203,'EXISTING')")
	assertReadyList("CREDIT-NOV", 0)
	exec("DELETE FROM %[1]s.order_shipping_trackings WHERE order_id=83203 AND tracking_no='EXISTING'")
	// The batch and per-order picker must agree, without updating the order.
	choice := candidate(true)
	if !slices.ContainsFunc(batch.Rows[0].Candidates, func(c d.Row) bool {
		return c.OrderID == choice.OrderID && c.CanSelect
	}) {
		t.Fatalf("batch lost November readiness: %+v", batch.Rows[0].Candidates)
	}
	// A completed-looking production history cannot override an explicit
	// pending state, an active run, an output shortage or unavailable stock.
	blocked := func() {
		t.Helper()
		assertReadyList("CREDIT-NOV", 0)
		c := candidate(false)
		result, err := repo.SelectShippingReturn(ctx, "tester", c.OrderID, c.ID, c.Version)
		if err == nil || result.Updated != 0 || len(result.OrderIDs) != 0 {
			t.Fatalf("blocked shipment confirmed: %+v %v", result, err)
		}
		assertMiniDirectShipCount(t, pool, schema, "shipping_return_rows", "status='pending' AND selected_order_id IS NULL", 1)
		assertMiniDirectShipCount(t, pool, schema, "order_shipping_trackings", "order_id=83203", 0)
		assertMiniDirectShipCount(t, pool, schema, "freight_actual_shipments", "order_id=83203", 0)
		assertMiniDirectShipCount(t, pool, schema, "order_stock_deductions", "order_id=83203", 0)
	}
	exec("UPDATE %[1]s.orders SET process_status_id=(SELECT id FROM %[1]s.order_process_statuses WHERE name='待生产' LIMIT 1) WHERE id=83203")
	blocked()
	exec("UPDATE %[1]s.orders SET process_status_id=NULL WHERE id=83203")
	exec("UPDATE %[1]s.produce_running_items SET status='running' WHERE id=852")
	blocked()
	exec("UPDATE %[1]s.produce_running_items SET status='done' WHERE id=852")
	exec("UPDATE %[1]s.work_orders SET status='running' WHERE running_item_id=852")
	blocked()
	exec("UPDATE %[1]s.work_orders SET status='completed' WHERE running_item_id=852")
	exec("UPDATE %[1]s.production_logs SET finished_units=11 WHERE running_item_id=852")
	blocked()
	exec("UPDATE %[1]s.production_logs SET finished_units=12,bom_variant_id=7034 WHERE running_item_id=852")
	blocked()
	exec("UPDATE %[1]s.production_logs SET bom_variant_id=7032 WHERE running_item_id=852")
	exec("UPDATE %[1]s.production_logs SET finished_at=NULL WHERE running_item_id=852")
	blocked()
	exec("UPDATE %[1]s.production_logs SET finished_at='2026-11-03' WHERE running_item_id=852")
	exec("INSERT INTO %[1]s.order_items(order_id,line_no,item_name,spec,qty,unit,unit_price,line_total) VALUES(83203,2,'未核实商品','袋',1,'袋',30,30)")
	blocked()
	exec("DELETE FROM %[1]s.order_items WHERE order_id=83203 AND line_no=2")
	exec("UPDATE %[1]s.stock_batches SET remaining_units=11 WHERE batch_code='CREDIT-V1'")
	blocked()
	// A physical shortage keeps the shipment blocked, but does not undo
	// production or put this order back in the unproduced filter.
	list, err := repo.ListOrders(ctx, app.OrderListQuery{Q: "CREDIT-NOV", UnproducedOnly: true, Limit: 10})
	if err != nil || len(list.Rows) != 0 || list.Summary.Orders != 0 {
		t.Fatalf("completed order included in unproduced results: %d, %v", len(list.Rows), err)
	}
	exec("UPDATE %[1]s.stock_batches SET remaining_units=15 WHERE batch_code='CREDIT-V2'")
	blocked()
	exec("UPDATE %[1]s.stock_batches SET remaining_units=CASE WHEN batch_code='CREDIT-V1' THEN 26 ELSE 0 END WHERE batch_code IN ('CREDIT-V1','CREDIT-V2')")
	// The factory's remaining 26 units include 15 reserved by production.
	exec(`INSERT INTO %[1]s.work_order_material_reservations (id,status) VALUES(832,'reserved');
	INSERT INTO %[1]s.work_order_material_reservation_batches(reservation_id,work_order_id,material_id,stock_batch_id,component_type,status,reserved_units,consumed_units,returned_units,reserved_g,consumed_g,returned_g)
	SELECT 832,832,0,id,'product','reserved',17,1,1,0,0,0 FROM %[1]s.stock_batches WHERE batch_code='CREDIT-V1'`)
	blocked()
	exec("UPDATE %[1]s.work_order_material_reservations SET status='released' WHERE id=832")
	assertReadyList("CREDIT-NOV", 1)
	choice = candidate(true)
	assertMiniDirectShipCount(t, pool, schema, "orders", "id IN (83201,83202,83203) AND process_status_id IS NULL", 3)
	assertMiniDirectShipCount(t, pool, schema, "order_stock_batch_allocations", "order_id IN (83201,83202,83203)", 0)
	for _, want := range []int{1, 0} {
		result, err := repo.SelectShippingReturn(ctx, "tester", choice.OrderID, choice.ID, choice.Version)
		if err != nil || result.Updated != want || len(result.OrderIDs) != want || (want == 1 && result.OrderIDs[0] != choice.OrderID) {
			t.Fatalf("manual confirmation updated %d, want %d: %v", result.Updated, want, err)
		}
	}
	assertReadyList("CREDIT-NOV", 0)
	list, err = repo.ListOrders(ctx, app.OrderListQuery{Q: "CREDIT-NOV", Limit: 10})
	if err != nil || len(list.Rows) != 1 || list.Summary.Orders != 1 {
		t.Fatalf("shipped list: rows=%d total=%d: %v", len(list.Rows), list.Summary.Orders, err)
	}
	shipped := list.Rows[0]
	if shipped.ID != 83203 || shipped.ShipStatus != "已发货" || shipped.ShipTrackingNo != "SF-CREDIT" || shipped.FulfillmentProgress == nil || shipped.FulfillmentProgress.CanShip {
		t.Fatalf("unexpected shipment status: %s %s %+v", shipped.ShipStatus, shipped.ShipTrackingNo, shipped.FulfillmentProgress)
	}
	assertMiniDirectShipCount(t, pool, schema, "orders", "id IN (83201,83202) AND coalesce(ship_tracking_no,'')=''", 2)
	assertMiniDirectShipCount(t, pool, schema, "orders", "id=83203 AND process_status_id IS NULL AND ship_tracking_no='SF-CREDIT'", 1)
	assertMiniDirectShipCount(t, pool, schema, "shipping_return_rows", "status='applied' AND selected_order_id=83203", 1)
	assertMiniDirectShipCount(t, pool, schema, "order_shipping_trackings", "order_id=83203", 1)
	assertMiniDirectShipCount(t, pool, schema, "freight_actual_shipments", "order_id=83203 AND actual_cents=610", 1)
	assertMiniDirectShipCount(t, pool, schema, "audit_logs", "entity_type='order' AND entity_id=83203 AND field='shipping_return'", 1)
	assertMiniDirectShipCount(t, pool, schema, "order_stock_batch_allocations", "order_id IN (83201,83202)", 0)
	assertMiniDirectShipCount(t, pool, schema, "order_stock_deductions", "order_id IN (83201,83202)", 0)
	assertMiniDirectShipCount(t, pool, schema, "order_stock_deductions", "order_id=83203 AND bom_variant_id=7032 AND deducted_units=12 AND batch_code='CREDIT-V1'", 1)
	assertMiniDirectShipCount(t, pool, schema, "stock_ledger_entries", "source_doc_type='sales_order_shipment' AND source_doc_id=83203 AND qty_change_units=-12", 1)
	assertMiniDirectShipCount(t, pool, schema, "stock_batches", "batch_code='CREDIT-V1' AND remaining_units=14", 1)
	assertMiniDirectShipCount(t, pool, schema, "finished_inventory", "product_id=910 AND bom_spec_id=7031 AND warehouse='finished_goods' AND onhand_units=14", 1)
}
