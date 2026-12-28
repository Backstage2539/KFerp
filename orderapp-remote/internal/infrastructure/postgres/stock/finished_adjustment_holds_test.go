package stock

import (
	"context"
	"fmt"
	"strings"
	"testing"

	stockapp "orderapp/internal/application/stock"
)

func TestFinishedAdjustmentHolds(t *testing.T) {
	ctx := context.Background()
	pool, s, repo := newFinishedAdjustmentTestRepo(t)
	mustExecStockSQL(t, ctx, pool, fmt.Sprintf(`
UPDATE %[1]s.warehouses SET customer_id=74 WHERE code='customer_wh';
CREATE TABLE %[1]s.production_bom_versions(id bigint,bom_id bigint,status text);
CREATE TABLE %[1]s.production_bom_output_bindings(output_type text,output_id bigint,bom_id bigint,bom_version_id bigint,is_default bool);
CREATE TABLE %[1]s.production_bom_specs(id bigint,bom_id bigint,inventory_unit text);
CREATE TABLE %[1]s.production_bom_version_variants(id bigint,version_id bigint,bom_spec_id bigint,inventory_unit text);
INSERT INTO %[1]s.production_bom_versions VALUES(41,31,'published');
INSERT INTO %[1]s.production_bom_output_bindings VALUES('product',7,31,41,true);
INSERT INTO %[1]s.production_bom_specs VALUES(91,31,'袋'),(92,31,'袋');
INSERT INTO %[1]s.production_bom_version_variants VALUES(191,41,91,'袋'),(192,41,92,'袋');
CREATE TABLE %[1]s.work_order_material_reservations(id bigint,component_type text,component_id bigint,component_bom_spec_id bigint,component_spec_g bigint,source_owner_customer_id bigint,source_warehouse text,status text,reserved_units bigint,consumed_units bigint,returned_units bigint,reserved_g bigint,consumed_g bigint,returned_g bigint);
CREATE TABLE %[1]s.work_order_material_reservation_batches(reservation_id bigint,work_order_id bigint,stock_batch_id bigint,component_type text,component_id bigint,component_bom_spec_id bigint,owner_customer_id bigint,warehouse text,status text,reserved_units bigint,consumed_units bigint,returned_units bigint,reserved_g bigint,consumed_g bigint,returned_g bigint);
CREATE TABLE %[1]s.work_orders(id bigint,production_plan_id bigint);
CREATE TABLE %[1]s.customer_processing_supply_batch_holds(reservation_id bigint,stock_batch_id bigint,warehouse text,source_g bigint,source_units bigint);
CREATE TABLE %[1]s.customer_processing_supply_reservations(id bigint,customer_id bigint,supplier_product_id bigint,supplier_bom_spec_id bigint,consumer_request_item_id bigint,status text);
CREATE TABLE %[1]s.processing_job_request_items(id bigint,linked_work_order_id bigint,production_plan_id bigint,status text);
`, s))
	count := func(units int64, blocked bool) {
		t.Helper()
		_, err := repo.CreateAdjustment(ctx, stockapp.StockAdjustmentCommand{
			ItemType: itemTypeFinishedProduct, ItemID: 7, BomSpecID: 91, Warehouse: "customer_wh",
			TargetUnits: units, Reason: "客户成品盘点", Operator: "qa",
		})
		if blocked && (err == nil || !strings.Contains(err.Error(), "预留")) || !blocked && err != nil {
			t.Errorf("count to %d, expected blocked=%v, got %v", units, blocked, err)
		}
	}
	count(9, false)
	mustExecStockSQL(t, ctx, pool, fmt.Sprintf(`
INSERT INTO %[1]s.work_order_material_reservations VALUES(1,'product',7,92,0,74,'customer_wh','reserved',2,0,0,0,0,0);
`, s))
	count(8, false) // Same product, different known specification.
	mustExecStockSQL(t, ctx, pool, fmt.Sprintf("UPDATE %s.work_order_material_reservations SET component_bom_spec_id=0", s))
	count(7, true) // An unknown specification could cover this lot.
	mustExecStockSQL(t, ctx, pool, fmt.Sprintf("UPDATE %s.work_order_material_reservations SET component_bom_spec_id=91", s))
	count(7, true) // Same specification, no batch assignment.
	mustExecStockSQL(t, ctx, pool, fmt.Sprintf(`
INSERT INTO %[1]s.work_orders VALUES(10,1);
INSERT INTO %[1]s.work_order_material_reservation_batches
 SELECT 1,10,id,'product',7,91,74,'customer_wh','reserved',2,0,0,0,0,0 FROM %[1]s.stock_batches WHERE qty_units=9;
INSERT INTO %[1]s.processing_job_request_items VALUES(20,10,1,'active');
INSERT INTO %[1]s.customer_processing_supply_reservations VALUES(30,74,7,91,20,'converted');
INSERT INTO %[1]s.customer_processing_supply_batch_holds SELECT 30,id,'customer_wh',0,5 FROM %[1]s.stock_batches WHERE qty_units=9;
`, s))
	count(4, true) // Five earmarked, including the two assigned to the work order.
	count(5, false)
	mustExecStockSQL(t, ctx, pool, fmt.Sprintf("UPDATE %s.customer_processing_supply_batch_holds SET stock_batch_id=0", s))
	count(4, true)
	mustExecStockSQL(t, ctx, pool, fmt.Sprintf("UPDATE %s.customer_processing_supply_reservations SET status='released'", s))
	count(2, false)
}

func TestFinishedAdjustmentHoldsLegacyReservation(t *testing.T) {
	ctx := context.Background()
	pool, s, repo := newFinishedAdjustmentTestRepo(t)
	mustExecStockSQL(t, ctx, pool, fmt.Sprintf(`
UPDATE %[1]s.warehouses SET customer_id=74 WHERE code='customer_wh';
CREATE TABLE %[1]s.work_order_material_reservations(id bigint,component_type text,component_id bigint,source_warehouse text,status text,reserved_units bigint,consumed_units bigint,returned_units bigint,reserved_g bigint,consumed_g bigint,returned_g bigint);
INSERT INTO %[1]s.work_order_material_reservations VALUES(1,'product',7,'customer_wh','reserved',2,0,0,0,0,0);
`, s))
	cmd := stockapp.StockAdjustmentCommand{ItemType: itemTypeFinishedProduct, ItemID: 7, SpecG: 454, Warehouse: "customer_wh", TargetUnits: 5, Reason: "盘点", Operator: "qa"}
	if _, err := repo.CreateAdjustment(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	cmd.TargetUnits = 4
	if _, err := repo.CreateAdjustment(ctx, cmd); err == nil || !strings.Contains(err.Error(), "预留") {
		t.Fatalf("unbound reservation without spec or owner was not protected: %v", err)
	}
}
