package production

import (
	"context"
	"fmt"
	"testing"

	app "orderapp/internal/application/production"
)

// All specs here use units, so the query must work without any legacy gram rows.
func TestProductionCreditBOMDemand(t *testing.T) {
	pool, schema := newProductionTestDB(t)
	ctx := context.Background()
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE")
		pool.Close()
	})
	mustExecProductionSQL(t, ctx, pool, fmt.Sprintf(`
 CREATE TABLE %[1]s.orders (id bigint PRIMARY KEY,order_no text,customer_id bigint,is_void boolean DEFAULT false);
 CREATE TABLE %[1]s.order_items (id bigint PRIMARY KEY,order_id bigint,product_id bigint,bom_spec_id bigint,bom_variant_id bigint);
 CREATE TABLE %[1]s.production_plans(id bigint PRIMARY KEY,plan_no text,status text);
 CREATE TABLE %[1]s.production_plan_items (id bigint PRIMARY KEY,production_plan_id bigint,product_id bigint,bom_spec_id bigint,bom_variant_id bigint,spec_g bigint,customer_id bigint,order_nos text,replan_status text,demand_sources_json jsonb);
 CREATE TABLE %[1]s.work_orders (id bigint PRIMARY KEY,production_plan_item_id bigint,work_order_no text,status text);
 CREATE TABLE %[1]s.finished_inventory(product_id bigint,bom_spec_id bigint,spec_g bigint,warehouse text,onhand_units bigint,onhand_loose_g bigint);
 CREATE TABLE %[1]s.stock_batches(id bigint PRIMARY KEY,batch_code text,item_type text,item_id bigint,bom_spec_id bigint,bom_variant_id bigint,spec_g bigint,owner_customer_id bigint,remaining_units bigint,quality_status text);
 ALTER TABLE %[1]s.stock_batches ADD COLUMN remaining_g bigint DEFAULT 0;
 CREATE TABLE %[1]s.work_order_material_reservations (id bigint PRIMARY KEY,status text);
 CREATE TABLE %[1]s.work_order_material_reservation_batches (reservation_id bigint,stock_batch_id bigint,component_type text,status text,reserved_units bigint,consumed_units bigint,returned_units bigint,reserved_g bigint,consumed_g bigint,returned_g bigint);
 CREATE TABLE %[1]s.customer_processing_material_reservations (finished_stock_batch_id bigint,status text,reserved_units bigint,consumed_units bigint,returned_units bigint,reserved_g bigint,consumed_g bigint,returned_g bigint);
 CREATE TABLE %[1]s.stock_ledger_entries(id bigint PRIMARY KEY,source_batch_code text,item_type text,item_id bigint,bom_spec_id bigint,bom_variant_id bigint,spec_g bigint,owner_customer_id bigint,warehouse text);
 CREATE TABLE %[1]s.order_stock_batch_allocations(order_id bigint,order_item_id bigint,batch_id bigint,batch_code text,product_id bigint,bom_spec_id bigint,bom_variant_id bigint,spec_g bigint,allocated_g bigint,allocated_units bigint);
 CREATE TABLE %[1]s.order_stock_deductions(order_id bigint,batch_id bigint,batch_code text,product_id bigint,bom_spec_id bigint,bom_variant_id bigint,spec_g bigint,deducted_units bigint);
 INSERT INTO %[1]s.orders(id,order_no,customer_id) VALUES(1,'SO-1',11),(2,'SO-2',11),(3,'SO-3',22),(4,'SO-4',22),(5,'SO-5',22),(6,'SO-6',33),(7,'SO-7',44);
 INSERT INTO %[1]s.order_items VALUES(101,1,20,81,90),(102,2,20,81,90),(103,3,20,81,90),(104,4,20,81,91),(105,5,20,81,92),(106,6,20,81,90),(107,7,20,81,90);
 INSERT INTO %[1]s.production_plans VALUES(1,'P1','completed'),(2,'P2','draft'),(3,'P3','cancelled');
 INSERT INTO %[1]s.production_plan_items VALUES
 (10,1,20,81,90,0,11,'SO-1,SO-2','active','[{"order_item_id":101}]'),
 (11,2,20,81,90,0,33,'SO-6','active','[]'),
 (12,3,20,81,90,0,11,'SO-2','active','[{"order_item_id":102}]');
 INSERT INTO %[1]s.work_orders VALUES(100,10,'W1','completed');
 INSERT INTO %[1]s.finished_inventory VALUES(20,81,0,'finished_goods',86,0);
 INSERT INTO %[1]s.stock_batches VALUES
 (1,'B1','finished_product',20,81,90,0,0,26,'passed'),
 (2,'B2','finished_product',20,81,91,0,0,60,'passed'),
 (3,'C1','finished_product',20,81,90,0,42,200,'passed'),
 (4,'X1','finished_product',20,81,90,0,0,100,'held'),
 (5,'X2','finished_product',20,81,90,0,0,500,'passed');
 INSERT INTO %[1]s.orders(id,order_no,customer_id) VALUES(9,'SO-9',55),(10,'SO-10',55);
 INSERT INTO %[1]s.order_items VALUES(109,9,20,81,93),(110,10,20,81,90);
 INSERT INTO %[1]s.stock_batches VALUES(6,'B3','finished_product',20,81,93,0,0,0,'passed',8750);
 INSERT INTO %[1]s.order_stock_batch_allocations VALUES(9,109,6,'B3',20,81,93,0,1000,0);
 INSERT INTO %[1]s.work_order_material_reservations VALUES(1,'reserved');
 INSERT INTO %[1]s.work_order_material_reservation_batches VALUES(1,6,'product','reserved',0,0,0,1500,250,250);
 INSERT INTO %[1]s.customer_processing_material_reservations VALUES(6,'reserved',0,0,0,1000,500,0);
 INSERT INTO %[1]s.stock_ledger_entries SELECT id,batch_code,item_type,item_id,bom_spec_id,bom_variant_id,spec_g,owner_customer_id,'finished_goods' FROM %[1]s.stock_batches;
 INSERT INTO %[1]s.stock_ledger_entries VALUES(7,'X2','finished_product',20,81,90,0,0,'other');
 INSERT INTO %[1]s.order_stock_batch_allocations VALUES(7,107,1,'B1',20,81,90,0,0,3),(8,108,1,'B1',20,81,90,0,0,9);
 INSERT INTO %[1]s.order_stock_deductions VALUES(8,1,'B1',20,81,90,0,9);
 `, schema))
	makeDemand := func(variant int64, ids ...int64) productionDemand {
		row := productionDemand{UnprodNeedRow: UnprodNeedRow{ProductID: 20, BomSpecID: 81, BomVariantID: variant, InventoryUnit: "袋", InventoryQtyPerSalesUnit: 1, SalesSpecSnapshotJSON: fmt.Sprintf(`{"bom_spec_id":81,"bom_variant_id":%d}`, variant)}}
		for _, id := range ids {
			no := fmt.Sprintf("SO-%d", id)
			if row.OrderNos != "" {
				row.OrderNos += ","
			}
			row.OrderNos += no
			row.OrderDetails = append(row.OrderDetails, app.ProductionDemandOrder{OrderItemID: 100 + id, OrderID: id, OrderNo: no, Quantity: 20})
			row.SalesSpecCount += 20
		}
		return row
	}
	repo := NewRepository(pool, schema)
	demands := []productionDemand{makeDemand(90, 3), makeDemand(90, 1, 2), makeDemand(91, 4), makeDemand(92, 5), makeDemand(90, 6)}
	weight := makeDemand(93, 9)
	weight.InventoryUnit = "kg"
	otherWarehouse := makeDemand(90, 10)
	otherWarehouse.sourceWarehouse = "other"
	processing := makeDemand(90, 7)
	processing.DemandSource = "customer_processing"
	processing.forceSalesSpecCount = processing.SalesSpecCount
	processing.OrderDetails = nil
	// An explicit allocation removes the same amount from the line and its batch.
	weight.SalesSpecCount = 21
	weight.OrderDetails[0].Quantity = 21
	demands, err := excludeReservedOrderFulfillment(ctx, pool, schema, append(demands, weight, otherWarehouse))
	if err != nil {
		t.Fatal(err)
	}
	demands = append(demands, processing)
	rows, err := finalizeUnproducedNeeds(ctx, pool, schema, demands)
	if err != nil {
		t.Fatal(err)
	}
	rows, err = repo.splitUnproducedNeedsByProductionPlan(ctx, rows)
	if err != nil {
		t.Fatal(err)
	}
	byOrder := map[string]UnprodNeedRow{}
	for _, row := range rows {
		byOrder[row.OrderNos] = row
	}
	if a := byOrder["SO-1"]; a.DemandStatus != "completed" || a.ProductionPlanID != 1 || a.WorkOrderID != 100 || a.DemandSelectable {
		t.Errorf("completed demand lost its plan: status=%q plan=%d work=%d", a.DemandStatus, a.ProductionPlanID, a.WorkOrderID)
	}
	if a := byOrder["SO-6"]; a.DemandStatus != "in_production" || a.ProductionPlanID != 2 || a.DemandSelectable {
		t.Errorf("legacy plan reference lost: status=%q plan=%d", a.DemandStatus, a.ProductionPlanID)
	}
	for _, no := range []string{"SO-1", "SO-6"} {
		a := byOrder[no]
		if a.SalesSpecCount != 20 || a.GapInventoryQty != 0 || a.GapSalesSpecCount != 0 || a.GapG != 0 {
			t.Errorf("planned %s demand=%g gap=%g/%g/%d, want 20 with no remaining plan gap", no, a.SalesSpecCount, a.GapInventoryQty, a.GapSalesSpecCount, a.GapG)
		}
	}
	if a := byOrder["SO-9"]; a.GapG != 13750 || a.AvailableG != 6250 || a.InvG != 8750 {
		t.Errorf("weight stock inventory=%d available=%d gap=%d, want 8750/6250/13750 g", a.InvG, a.AvailableG, a.GapG)
	}
	for _, want := range []struct {
		no             string
		available, gap float64
	}{{"SO-2", 23, 0}, {"SO-3", 3, 17}, {"SO-4", 60, 0}, {"SO-5", 0, 20}, {"SO-7", 0, 20}, {"SO-9", 6.25, 13.75}, {"SO-10", 500, 0}} {
		a := byOrder[want.no]
		if a.DemandStatus != "unplanned" || a.ProductionPlanID != 0 || a.AvailableInventoryQty != want.available || a.GapInventoryQty != want.gap || a.DemandSelectable != (want.gap > 0) {
			t.Errorf("%s available=%g gap=%g status=%s selectable=%v, want %g/%g unplanned", want.no, a.AvailableInventoryQty, a.GapInventoryQty, a.DemandStatus, a.DemandSelectable, want.available, want.gap)
		}
	}
}
