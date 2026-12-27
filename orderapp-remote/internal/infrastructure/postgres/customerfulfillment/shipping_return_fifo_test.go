package customerfulfillment

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	app "orderapp/internal/application/sales"
	d "orderapp/internal/domain/shippingreturn"
	fp "orderapp/internal/infrastructure/postgres/freight"
	migration "orderapp/internal/infrastructure/postgres/productspecmigration"
	sp "orderapp/internal/infrastructure/postgres/sales"
)

// The ordinary order was placed during V2 and shipped after V3 was published.
// The older V1 inventory is not interchangeable with the V2 units.
func TestShippingReturnFIFOUsesPhysicalVariants(t *testing.T) {
	pool, schema := seedPR703StockProduct(t)
	ctx := context.Background()
	if err := fp.NewRepository(pool, schema).EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
INSERT INTO %[1]s.warehouses(code,name,kind,active) VALUES('finished_goods','成品仓','finished',true) ON CONFLICT(code) DO NOTHING;
INSERT INTO %[1]s.stock_batches(batch_code,item_type,item_id,item_name,spec_g,bom_spec_id,bom_variant_id,owner_customer_id,qty_units,remaining_units,quality_status,created_at)
VALUES('FIFO-V1','finished_product',910,'咖啡',0,7031,7032,0,2,2,'passed','2026-11-01');
INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,item_name,owner_customer_id,spec_g,bom_spec_id,bom_variant_id,warehouse,source_doc_type,source_doc_id,source_batch_code,qty_change_units,qty_after_units)
VALUES('finished_product',910,'咖啡',0,0,7031,7032,'finished_goods','production_run',801,'FIFO-V1',2,2);
UPDATE %[1]s.production_bom_versions SET status='archived' WHERE id=7030;
INSERT INTO %[1]s.production_bom_versions(id,bom_id,version_no,status,output_qty,output_unit) VALUES(7033,7030,'V2','published',1,'袋');
INSERT INTO %[1]s.production_bom_version_variants(id,version_id,bom_spec_id,spec_name_snapshot,inventory_unit,is_default,logistics_weight_g)
VALUES(7034,7033,7031,'454g袋','袋',true,454);
UPDATE %[1]s.production_bom_output_bindings SET bom_version_id=7033 WHERE output_type='product' AND output_id=910;
INSERT INTO %[1]s.stock_batches(batch_code,item_type,item_id,item_name,spec_g,bom_spec_id,bom_variant_id,owner_customer_id,qty_units,remaining_units,quality_status,created_at) VALUES
('FIFO-V2-B','finished_product',910,'咖啡',0,7031,7034,0,1,1,'passed','2026-11-03'),
('FIFO-V2-A','finished_product',910,'咖啡',0,7031,7034,0,1,1,'passed','2026-11-02');
INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,item_name,owner_customer_id,spec_g,bom_spec_id,bom_variant_id,warehouse,source_doc_type,source_doc_id,source_batch_code,qty_change_units,qty_after_units)
SELECT item_type,item_id,item_name,owner_customer_id,spec_g,bom_spec_id,bom_variant_id,'finished_goods','production_run',id,batch_code,1,1
FROM %[1]s.stock_batches WHERE item_id=910 AND bom_spec_id=7031 AND bom_variant_id=7034;
INSERT INTO %[1]s.orders(id,order_no,order_date,customer_id,receiver_name,receiver_phone,process_status_id,logistics_company_id,source_warehouse)
VALUES(71401,'FIFO-ORDER','2026-11-03',501,'测试','13800001234',(SELECT id FROM %[1]s.order_process_statuses WHERE name='无需生产' LIMIT 1),1,'finished_goods'),
(71402,'FIFO-SECOND','2026-11-03',501,'测试','13800005678',(SELECT id FROM %[1]s.order_process_statuses WHERE name='无需生产' LIMIT 1),1,'finished_goods');
INSERT INTO %[1]s.order_items(order_id,line_no,product_id,bom_spec_id,bom_variant_id,item_name,spec,qty,unit,unit_price,line_total)
VALUES(71401,1,910,7031,7034,'咖啡','454g袋',2,'袋',30,60),(71402,1,910,7031,7034,'咖啡','454g袋',2,'袋',30,60);
UPDATE %[1]s.production_bom_versions SET status='archived' WHERE id=7033;
INSERT INTO %[1]s.production_bom_versions(id,bom_id,version_no,status,output_qty,output_unit) VALUES(7035,7030,'V3','published',1,'袋');
INSERT INTO %[1]s.production_bom_version_variants(id,version_id,bom_spec_id,spec_name_snapshot,inventory_unit,is_default,logistics_weight_g)
VALUES(7036,7035,7031,'454g袋','袋',true,454);
UPDATE %[1]s.production_bom_output_bindings SET bom_version_id=7035 WHERE output_type='product' AND output_id=910;
INSERT INTO %[1]s.finished_inventory(product_id,bom_spec_id,bom_variant_id,spec_g,warehouse,owner_customer_id,onhand_units)
VALUES(910,7031,7036,0,'finished_goods',0,4);`, schema)); err != nil {
		t.Fatal(err)
	}
	if err := migration.EnsureAuthorityProjection(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	repo := sp.NewRepository(pool, schema)
	cfg := d.DefaultTemplate()
	cfg.CarrierID = 1
	batch, err := repo.ImportShippingReturn(ctx, "tester", "fifo.xlsx", "fifo-review", cfg, []d.Row{
		{RowNo: 2, TrackingNo: "SF-FIFO", Receiver: "测*", Phone: "138****1234", Time: "2026-11-03 12:00:00", ActualCents: 610, Status: "pending"},
		{RowNo: 3, TrackingNo: "SF-SECOND", Receiver: "测*", Phone: "138****5678", Time: "2026-11-03 12:00:00", ActualCents: 610, Status: "pending"},
	})
	if err != nil || len(batch.Rows) != 2 {
		t.Fatalf("preview rows=%d: %v", len(batch.Rows), err)
	}
	choiceFor := func(row d.Row, id int64) app.ShippingReturnChoice {
		t.Helper()
		if !row.BulkEligible || len(row.Candidates) != 1 || row.Candidates[0].OrderID != id {
			t.Fatalf("order %d not ready: %s", id, row.BulkReason)
		}
		return app.ShippingReturnChoice{RowID: row.ID, OrderID: id, Version: row.Candidates[0].Version, TrackingNo: row.TrackingNo, ActualCents: row.ActualCents}
	}
	choice := choiceFor(batch.Rows[0], 71401)
	shortage := choiceFor(batch.Rows[1], 71402)
	assertMiniDirectShipCount(t, pool, schema, "order_stock_batch_allocations", "order_id IN (71401,71402)", 0)
	for _, want := range []int{1, 0} {
		posted, err := repo.ConfirmShippingReturn(ctx, "tester", batch.ID, choice)
		if err != nil || posted.Updated != want {
			t.Fatalf("confirm FIFO got updated=%d, want %d: %v", posted.Updated, want, err)
		}
	}
	// The second order saw the same availability at preview time. Only V1 remains.
	var conflict app.ShippingReturnConflict
	if posted, err := repo.ConfirmShippingReturn(ctx, "tester", batch.ID, shortage); !errors.As(err, &conflict) || !strings.Contains(conflict.Error(), "同版本") || posted.Updated != 0 {
		t.Fatalf("wrong-version stock accepted: %+v %v", posted, err)
	}
	updated, err := repo.ShippingReturnBatch(ctx, batch.ID)
	if err != nil || len(updated.Rows) != 2 || updated.Rows[1].BulkEligible || !strings.Contains(updated.Rows[1].BulkReason, "同版本") {
		t.Fatalf("insufficient matching batches must be blocked at refresh: %v", err)
	}
	assertMiniDirectShipCount(t, pool, schema, "shipping_return_rows", fmt.Sprintf("id=%d AND status='pending' AND coalesce(selected_order_id,0)=0", shortage.RowID), 1)
	assertMiniDirectShipCount(t, pool, schema, "order_shipping_trackings", "order_id=71401", 1)
	assertMiniDirectShipCount(t, pool, schema, "freight_actual_shipments", "order_id=71401", 1)
	assertMiniDirectShipCount(t, pool, schema, "orders", "id=71402 AND coalesce(ship_tracking_no,'')=''", 1)
	assertMiniDirectShipCount(t, pool, schema, "order_shipping_trackings", "order_id=71402", 0)
	assertMiniDirectShipCount(t, pool, schema, "freight_actual_shipments", "order_id=71402", 0)
	assertMiniDirectShipCount(t, pool, schema, "order_stock_batch_allocations", "order_id=71402", 0)
	assertMiniDirectShipCount(t, pool, schema, "order_stock_deductions", "order_id=71402", 0)
	assertMiniDirectShipCount(t, pool, schema, "stock_batches", "batch_code='FIFO-V1' AND remaining_units=2", 1)
	// With no live batches the V3 summary still cannot satisfy a V2 sale.
	if _, err := pool.Exec(ctx, fmt.Sprintf("UPDATE %s.stock_batches SET remaining_units=0 WHERE batch_code='FIFO-V1'", schema)); err != nil {
		t.Fatal(err)
	}
	updated, err = repo.ShippingReturnBatch(ctx, batch.ID)
	if err != nil || len(updated.Rows) != 2 || updated.Rows[1].BulkEligible {
		t.Fatalf("other-version summary bypassed FIFO: %v", err)
	}
	if _, err = repo.ConfirmShippingReturn(ctx, "tester", batch.ID, shortage); !errors.As(err, &conflict) {
		t.Fatalf("other-version summary accepted or not reported: %v", err)
	}
	assertMiniDirectShipCount(t, pool, schema, "order_stock_batch_allocations", "order_id=71401", 2)
	assertMiniDirectShipCount(t, pool, schema, "order_items", "order_id=71401 AND bom_variant_id=7034 AND qty=2", 1)
	assertMiniDirectShipCount(t, pool, schema, "finished_inventory", "product_id=910 AND bom_spec_id=7031 AND warehouse='finished_goods' AND onhand_units=2", 1)
	assertMiniDirectShipCount(t, pool, schema, "stock_batches", "batch_code IN ('FIFO-V2-A','FIFO-V2-B') AND remaining_units=0", 2)
	assertMiniDirectShipCount(t, pool, schema, "order_stock_deductions", "order_id=71401", 2)
	assertMiniDirectShipCount(t, pool, schema, "stock_ledger_entries", "source_doc_type='sales_order_shipment' AND source_doc_id=71401", 2)
	for _, table := range []struct{ table, filter, code string }{
		{"order_stock_batch_allocations", "order_id=71401 AND allocated_units=1", "batch_code"},
		{"order_stock_deductions", "order_id=71401 AND deducted_units=1", "batch_code"},
		{"stock_ledger_entries", "source_doc_type='sales_order_shipment' AND source_doc_id=71401 AND qty_change_units=-1", "source_batch_code"},
	} {
		var sequence string
		if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT string_agg(%s||':'||bom_variant_id,',' ORDER BY id) FROM %s.%s WHERE %s`, table.code, schema, table.table, table.filter)).Scan(&sequence); err != nil || sequence != "FIFO-V2-A:7034,FIFO-V2-B:7034" {
			t.Fatalf("%s FIFO versions %q: %v", table.table, sequence, err)
		}
	}
}
