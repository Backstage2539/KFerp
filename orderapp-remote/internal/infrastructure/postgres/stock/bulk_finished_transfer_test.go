package stock

import (
	"context"
	"fmt"
	"testing"

	app "orderapp/internal/application/stock"
)

func TestCustomerRoastBulkTransfersKeepWarehouseBatchAndReservationGrams(t *testing.T) {
	for _, picking := range []bool{false, true} {
		t.Run(fmt.Sprintf("picking_%t", picking), func(t *testing.T) {
			p, s, svc, _ := setupPickingSnapshotTest(t)
			ctx := context.Background()
			mustExecStockSQL(t, ctx, p, fmt.Sprintf(`
CREATE TABLE %[1]s.production_bom_specs(id bigint primary key,name text,inventory_unit text);
CREATE TABLE %[1]s.production_bom_version_variants(id bigint primary key,bom_spec_id bigint,spec_name_snapshot text,inventory_unit text);
INSERT INTO %[1]s.production_bom_specs VALUES(91,'散装熟豆','kg');
INSERT INTO %[1]s.production_bom_version_variants VALUES(191,91,'散装熟豆','kg');
UPDATE %[1]s.warehouses SET customer_id=42 WHERE code='finished_goods';
INSERT INTO %[1]s.stock_batches(batch_code,item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,qty_g,remaining_g,quality_status)
VALUES('ROAST-KG','finished_product',9,91,191,42,12000,12000,'pass');
INSERT INTO %[1]s.finished_inventory(product_id,bom_spec_id,bom_variant_id,spec_g,warehouse,owner_customer_id,onhand_units,onhand_loose_g) VALUES(9,91,191,0,'finished_goods',42,0,12000);
INSERT INTO %[1]s.work_order_material_reservations(work_order_id,material_id,reserved_g) VALUES(99,9,2000);
INSERT INTO %[1]s.work_order_material_reservation_batches(reservation_id,work_order_id,material_id,component_type,component_id,component_bom_spec_id,component_bom_variant_id,stock_batch_id,batch_code,warehouse,owner_customer_id,reserved_g)
SELECT r.id,r.work_order_id,9,'product',9,91,191,b.id,b.batch_code,'finished_goods',42,2000 FROM %[1]s.work_order_material_reservations r, %[1]s.stock_batches b WHERE r.work_order_id=99 AND b.batch_code='ROAST-KG';
`, s))
			cmd := app.StockDocumentCommand{Purpose: app.PurposeMaterialTransfer, Operator: "test", Items: []app.StockDocumentItemCommand{{ProductID: 9, ItemType: "finished_product", BomSpecID: 91, BomVariantID: 191, InventoryUnit: "kg", QtyG: 10000, BatchCode: "ROAST-KG", OwnerCustomerID: 42, FromWarehouse: "finished_goods", ToWarehouse: "wip"}}}
			if picking {
				cmd.Purpose = app.PurposeMaterialTransferForManufacture
				cmd.WorkOrderID = 88
				mustExecStockSQL(t, ctx, p, fmt.Sprintf(`INSERT INTO %[1]s.work_order_material_reservations(work_order_id,material_id,reserved_g) VALUES(88,9,10000);
INSERT INTO %[1]s.work_order_material_reservation_batches(reservation_id,work_order_id,material_id,component_type,component_id,component_bom_spec_id,component_bom_variant_id,stock_batch_id,batch_code,warehouse,owner_customer_id,reserved_g)
SELECT r.id,88,9,'product',9,91,191,b.id,b.batch_code,'finished_goods',42,10000 FROM %[1]s.work_order_material_reservations r,%[1]s.stock_batches b WHERE r.work_order_id=88 AND r.material_id=9 AND b.batch_code='ROAST-KG';`, s))
			}
			if !picking {
				options, err := svc.ListTransferOptions(ctx, app.TransferOptionsQuery{Warehouse: "finished_goods", ItemType: "finished_product"})
				if err != nil || len(options.Rows) != 1 || options.Rows[0].AvailableG != 10000 || options.Rows[0].AvailableUnits != 0 || options.Rows[0].InventoryUnit != "kg" {
					t.Fatalf("frozen kg options: %+v %v", options, err)
				}
			}
			cmd.Items[0].QtyG = 10001
			if _, err := svc.CreateAndSubmitStockDocument(ctx, cmd); err == nil {
				t.Fatal("other work order's 2000g were transferable")
			}
			cmd.Items[0].QtyG = 10000
			doc, err := svc.CreateAndSubmitStockDocument(ctx, cmd)
			if err != nil {
				t.Fatal(err)
			}
			check := func(src, dst, wipReservation int64) {
				t.Helper()
				var a, b, c, d, e, f, n int64
				err := p.QueryRow(ctx, fmt.Sprintf(`SELECT
(SELECT onhand_loose_g FROM %[1]s.finished_inventory WHERE product_id=9 AND warehouse='finished_goods' AND owner_customer_id=42),
(SELECT onhand_loose_g FROM %[1]s.finished_inventory WHERE product_id=9 AND warehouse='wip' AND owner_customer_id=42),
(SELECT remaining_g FROM %[1]s.stock_batches WHERE batch_code='ROAST-KG'),
(SELECT remaining_g FROM %[1]s.stock_batches WHERE source_batch_id='ROAST-KG' AND owner_customer_id=42),
(SELECT reserved_g FROM %[1]s.work_order_material_reservation_batches WHERE work_order_id=99 AND batch_code='ROAST-KG'),
(SELECT COALESCE(SUM(reserved_g),0) FROM %[1]s.work_order_material_reservation_batches WHERE work_order_id=88 AND warehouse='wip' AND component_type='product'),
(SELECT SUM(remaining_units) FROM %[1]s.stock_batches WHERE item_id=9)`, s)).Scan(&a, &b, &c, &d, &e, &f, &n)
				if err != nil || a != src || b != dst || c != src || d != dst || e != 2000 || f != wipReservation || n != 0 {
					t.Fatalf("warehouse %d/%d batch %d/%d reserved other=%d station=%d units=%d err=%v", a, b, c, d, e, f, n, err)
				}
			}
			wipReservation := int64(0)
			if picking {
				wipReservation = 10000
			}
			check(2000, 10000, wipReservation)
			if _, err = svc.CancelStockDocument(ctx, doc.ID, "test"); err != nil {
				t.Fatal(err)
			}
			check(12000, 0, 0)
		})
	}
}
