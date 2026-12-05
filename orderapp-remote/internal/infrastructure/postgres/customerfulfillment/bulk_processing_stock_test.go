package customerfulfillment

import (
	"context"
	"fmt"
	"testing"

	app "orderapp/internal/application/customerfulfillment"
	portal "orderapp/internal/infrastructure/postgres/customerportal"
)

func TestBulkRoastTenKgPhysicalAvailabilityExcludesGrindingHold(t *testing.T) {
	pool, schema := seedPR703StockProduct(t)
	ctx := context.Background()
	if err := portal.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	_, err := pool.Exec(ctx, fmt.Sprintf(`
 UPDATE %[1]s.products SET product_kind='roasted' WHERE id=910;
 UPDATE %[1]s.production_bom_specs SET inventory_unit='kg' WHERE id=7031;
 UPDATE %[1]s.production_bom_version_variants SET inventory_unit='kg' WHERE id=7032;
 UPDATE %[1]s.finished_inventory SET onhand_units=0,onhand_loose_g=10500 WHERE product_id=910 AND bom_spec_id=7031 AND warehouse='DEV-E2E-A1';
 INSERT INTO %[1]s.stock_batches(id,batch_code,item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,qty_g,remaining_g,quality_status) VALUES(8501,'BULK-A','finished_product',910,7031,7032,501,1250,1250,'pass'),(8502,'BULK-B','finished_product',910,7031,7032,501,9250,9250,'pass');
 INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,bom_spec_id,bom_variant_id,warehouse,owner_customer_id,source_batch_code,qty_change_g,qty_after_g)
 VALUES('finished_product',910,7031,7032,'DEV-E2E-A1',501,'BULK-A',1250,1250),('finished_product',910,7031,7032,'DEV-E2E-A1',501,'BULK-B',9250,9250);
 INSERT INTO %[1]s.processing_job_requests(id,customer_id,request_no) VALUES(8500,501,'PJ-GRIND');
 INSERT INTO %[1]s.processing_job_request_items(id,request_id,line_no)VALUES(8500,8500,1);
 INSERT INTO %[1]s.customer_processing_supply_reservations(id,customer_id,consumer_request_item_id,component_type,component_id,supplier_product_id,supplier_bom_spec_id,supplier_unit_factor,required_g)
 VALUES(8500,501,8500,'material',920,910,7031,1000,500);
 INSERT INTO %[1]s.customer_processing_supply_batch_holds(reservation_id,stock_batch_id,warehouse,source_g) VALUES(8500,8501,'DEV-E2E-A1',500);
 `, schema))
	if err != nil {
		t.Fatal(err)
	}
	r := NewRepository(pool, schema)
	snapshot, err := r.loadMiniCustomerFinishedStock(ctx, pool, 501, false)
	if err != nil {
		t.Fatal(err)
	}
	item := app.MiniDirectShipItemCommand{ProductID: 910, BomSpecID: 7031, BomVariantID: 7032, InventoryUnit: "kg", Qty: 10, IsProcessingProduct: true}
	allocations, shortages := planMiniDirectShipAllocations([]app.MiniDirectShipItemCommand{item}, snapshot.Candidates)
	if len(shortages) != 0 || len(allocations) != 2 {
		t.Fatalf("ten kg allocations=%+v shortages=%+v", allocations, shortages)
	}
	weights := map[int64]int64{}
	var totalQty int64
	for _, a := range allocations {
		g, n := a.physicalAmounts()
		if n != 0 {
			t.Fatalf("quantity recorded as pieces: %+v", a)
		}
		weights[a.BatchID] += g
		totalQty += a.Qty
	}
	if weights[8501] != 750 || weights[8502] != 9250 || totalQty != 10 {
		t.Fatalf("weight=%v quantity=%d", weights, totalQty)
	}
	item.Qty = 11
	_, virtual, gaps := planMiniDirectShipFulfillment([]app.MiniDirectShipItemCommand{item}, snapshot.Candidates, nil)
	if len(virtual) != 0 || len(gaps) != 1 || gaps[0].StockAvailableQty != 10 {
		t.Fatalf("grinding hold reused: virtual=%v gaps=%+v", virtual, gaps)
	}
	// Intermediate supply remains available to downstream production until consumed.
	if _, err = pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s.processing_job_requests(id,customer_id,request_no,material_reservation_validated) VALUES(8510,501,'PJ-ROAST',true);
 INSERT INTO %[1]s.processing_job_request_items(id,request_id,line_no,product_id,bom_spec_id,bom_variant_id,product_name,inventory_unit,target_qty,target_warehouse) VALUES(8510,8510,1,910,7031,7032,'熟豆','kg',5,'DEV-E2E-A1');`, schema)); err != nil {
		t.Fatal(err)
	}
	item.Qty = 14
	cmd := app.MiniDirectShipCommand{CustomerID: 501, FulfillmentMode: "stock", Items: []app.MiniDirectShipItemCommand{item}}
	physical, expected, gaps, e := r.stockModePlan(ctx, pool, cmd, false)
	if e != nil || len(gaps) != 0 || len(physical) != 2 || len(expected) != 1 || expected[0].ProcessingRequestItemID != 8510 || expected[0].Qty != 4 {
		t.Fatalf("normal reservation physical=%v expected=%v gaps=%v err=%v", physical, expected, gaps, e)
	}
	if _, err = pool.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.customer_processing_supply_reservations SET supplier_request_item_id=8510,source_received_qty=0,required_g=3000 WHERE id=8500`, schema)); err != nil {
		t.Fatal(err)
	}
	_, expected, gaps, e = r.stockModePlan(ctx, pool, cmd, false)
	if e != nil || len(gaps) != 1 || len(expected) != 1 || expected[0].Qty != 2 || gaps[0].StockAvailableQty != 10 || gaps[0].AvailableQty != 12 {
		t.Fatalf("grind claim not shared expected=%+v gaps=%+v err=%v", expected, gaps, e)
	}

	catalog, e := r.MiniDirectShipCatalog(ctx, app.MiniDirectShipCatalogQuery{CustomerID: 501, FulfillmentMode: "stock"})
	if e != nil {
		t.Fatal(e)
	}
	assertBulkHidden := func(c app.MiniDirectShipCatalog) {
		t.Helper()
		for _, family := range c.ProductFamilies {
			for _, spec := range family["specs"].([]map[string]any) {
				if spec["bom_spec_id"] == int64(7031) {
					t.Fatalf("散装熟豆可被选为代发成品: %+v", spec)
				}
			}
		}
	}
	assertBulkHidden(catalog)

	if _, err = pool.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.finished_inventory SET onhand_loose_g=0 WHERE product_id=910 AND bom_spec_id=7031;
 UPDATE %[1]s.stock_batches SET remaining_g=0 WHERE id IN(8501,8502)`, schema)); err != nil {
		t.Fatal(err)
	}
	cmd.Items[0].Qty = 2
	physical, expected, gaps, e = r.stockModePlan(ctx, pool, cmd, false)
	if e != nil || len(physical) != 0 || len(expected) != 1 || expected[0].Qty != 2 || len(gaps) != 0 {
		t.Fatalf("expected-only reservation became physical: %+v %+v %+v %v", physical, expected, gaps, e)
	}
	catalog, e = r.MiniDirectShipCatalog(ctx, app.MiniDirectShipCatalogQuery{CustomerID: 501, FulfillmentMode: "stock"})
	if e != nil {
		t.Fatal(e)
	}
	assertBulkHidden(catalog)
	t.Run("two whole-gram reservations cannot promise the remaining kilogram", func(t *testing.T) {
		if _, e := pool.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.processing_job_request_items SET target_qty=1.021 WHERE id=8510;
		UPDATE %[1]s.customer_processing_supply_reservations SET required_g=10,supplier_unit_factor=980 WHERE id=8500;
		INSERT INTO %[1]s.customer_processing_supply_reservations(customer_id,supplier_request_item_id,consumer_request_item_id,component_type,component_id,supplier_product_id,supplier_bom_spec_id,supplier_unit_factor,required_g)
		VALUES(501,8510,8500,'material',920,910,7031,980,10)`, schema)); e != nil {
			t.Fatal(e)
		}
		items, e := r.loadMiniProcessingOutputCandidates(ctx, pool, 501, false)
		if e != nil {
			t.Fatal(e)
		}
		for _, i := range items {
			if i.ProcessingRequestItemID == 8510 && i.AvailableQty > 0 {
				t.Fatalf("1.021 kg minus two 11g claims cannot ship a whole kg: %+v", i)
			}
		}
		if _, e = pool.Exec(ctx, fmt.Sprintf("UPDATE %s.processing_job_request_items SET target_qty=1.022 WHERE id=8510", schema)); e != nil {
			t.Fatal(e)
		}
		items, e = r.loadMiniProcessingOutputCandidates(ctx, pool, 501, false)
		if e != nil {
			t.Fatal(e)
		}
		for _, i := range items {
			if i.ProcessingRequestItemID == 8510 && i.AvailableQty == 1 {
				return
			}
		}
		t.Fatalf("exactly 1kg should remain once upstream target is 1.022kg: %+v", items)
	})

}
