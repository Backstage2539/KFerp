package customerportal

import (
	"context"
	"fmt"
	"testing"

	app "orderapp/internal/application/customerportal"
	"orderapp/internal/infrastructure/postgres/manufacturing"
	prod "orderapp/internal/infrastructure/postgres/production"
)

func TestProcessingStockRoastUsesOnlySelectedCustomerBean(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerPortalTestDB(t)
	f := seedPortalProcessingBOMSpecFixture(t, ctx, pool, schema)
	ensureProcessingReadFixtures(t, ctx, pool, schema)
	if err := manufacturing.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	_, err := pool.Exec(ctx, fmt.Sprintf(`
		UPDATE %[1]s.production_bom_version_variants SET inventory_unit='kg',spec_name_snapshot='散装熟豆' WHERE id=$1;
	`, schema), f.BomVariantID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.warehouses(code,name,kind,active,is_virtual,customer_id) VALUES('R600','客供生豆库','raw',true,true,$1);
	`, schema), f.CustomerID)
	if err != nil {
		t.Fatal(err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(query, schema), args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE %s.materials SET kind='green_bean',owner_customer_id=$1 WHERE id=$2`, f.CustomerID, f.BeanID)
	exec(`UPDATE %s.materials SET kind='packaging' WHERE id=$1`, f.BagID)
	exec(`UPDATE %s.material_batches SET owner_customer_id=$1,remaining_g=2000 WHERE material_id=$2`, f.CustomerID, f.BeanID)
	exec(`UPDATE %s.material_batch_locations SET warehouse='R600',qty_g=2000 WHERE material_id=$1`, f.BeanID)
	exec(`UPDATE %s.production_bom_version_items SET consume_unit='kg',qty_per_unit=1 WHERE variant_id=$1 AND material_id=$2`, f.BomVariantID, f.BeanID)
	exec(`INSERT INTO %[1]s.process_routes(id,name,status) VALUES(101,'烘焙','active');
		INSERT INTO %[1]s.process_route_operations(route_id,operation,operation_id,seq) VALUES(101,'烘焙',101,1)`)
	exec(`UPDATE %s.production_bom_version_variants SET process_route_id=101 WHERE id=$1`, f.BomVariantID)
	repo := NewRepository(pool, schema)
	source := app.ProcessingStockSource{InventoryType: "green_bean", ItemID: f.BeanID}
	routes, err := repo.ProcessingStockRoutes(ctx, f.CustomerID, []app.ProcessingStockSource{source})
	if err != nil || len(routes[source]) != 1 || routes[source][0].Action != "roast" {
		t.Fatalf("roast route: %+v %v", routes, err)
	}
	cmd := app.CreateProcessingRequestCommand{CustomerID: f.CustomerID, IdempotencyKey: "stock-route-roast", Items: []app.ProcessingRequestItemCommand{
		{ProductID: f.ProductID, BomSpecID: f.BomSpecID, BomVariantID: f.BomVariantID, Qty: 3, StockAction: "roast", StockSource: &source},
	}}
	p, err := repo.PreviewProcessingRequest(ctx, cmd)
	if err != nil || p.CanSubmit {
		t.Fatalf("insufficient selected stock accepted: %+v %v", p, err)
	}
	cmd.Items[0].Qty = 2
	p, err = repo.PreviewProcessingRequest(ctx, cmd)
	if err != nil || !p.CanSubmit {
		t.Fatalf("exact quantity rejected: %+v %v", p, err)
	}
	wrong := source
	wrong.ItemID = f.BagID
	cmd.Items[0].StockSource = &wrong
	if _, err = repo.PreviewProcessingRequest(ctx, cmd); err == nil {
		t.Fatal("unrelated source supplied")
	}
	cmd.Items[0].StockSource = &source
	result, err := repo.CreateProcessingRequest(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := repo.CreateProcessingRequest(ctx, cmd); err != nil || again.ID != result.ID {
		t.Fatalf("replay: %+v %v", again, err)
	}
	if _, err = repo.IncreaseProcessingRequest(ctx, app.ProcessingIncreaseCommand{CustomerID: f.CustomerID, RequestID: result.ID, ItemID: result.Items[0].ID, ExpectedQty: 2, Qty: 3, IdempotencyKey: "stock-route-increase"}); err == nil {
		t.Fatal("increase borrowed stock outside the selected inventory")
	}
}

func TestProcessingStockPackAndDripUseTheChosenLooseBean(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerPortalTestDB(t)
	f := seedPortalProcessingBOMSpecFixture(t, ctx, pool, schema)
	ensureProcessingReadFixtures(t, ctx, pool, schema)
	if err := manufacturing.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(query, schema), args...); err != nil {
			t.Fatal(err)
		}
	}
	id := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, fmt.Sprintf(query, schema), args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	exec(`UPDATE %s.warehouses SET is_virtual=true WHERE code='PR600-CUSTOMER-FINISHED'`)
	exec(`UPDATE %s.materials SET kind='packaging' WHERE id=$1`, f.BagID)
	exec(`UPDATE %s.production_bom_version_variants SET inventory_unit='kg',spec_name_snapshot='散装熟豆' WHERE id=$1`, f.BomVariantID)
	for _, grams := range []int64{2000, 40000} {
		batchCode := fmt.Sprintf("STOCK-%d", grams)
		warehouse := "PR600-CUSTOMER-FINISHED"
		if grams > 2000 {
			warehouse = "finished_goods"
		}
		exec(`INSERT INTO %s.stock_batches(batch_code,item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,qty_g,remaining_g) VALUES($1,'finished_product',$2,$3,$4,$5,$6,$6)`, batchCode, f.ProductID, f.BomSpecID, f.BomVariantID, f.CustomerID, grams)
		exec(`INSERT INTO %s.stock_ledger_entries(item_type,item_id,bom_spec_id,bom_variant_id,owner_customer_id,source_batch_code,warehouse,qty_change_g) VALUES('finished_product',$1,$2,$3,$4,$5,$6,$7)`, f.ProductID, f.BomSpecID, f.BomVariantID, f.CustomerID, batchCode, warehouse, grams)
	}
	packSpec := id(`INSERT INTO %s.production_bom_specs(bom_id,code,spec_key,name,inventory_unit) VALUES($1,'250-G','250-G','250 g / 袋','袋') RETURNING id`, f.BomID)
	packVariant := id(`INSERT INTO %s.production_bom_version_variants(version_id,bom_spec_id,spec_name_snapshot,inventory_unit) VALUES($1,$2,'250 g / 袋','袋') RETURNING id`, f.VersionID, packSpec)
	exec(`INSERT INTO %s.production_bom_version_items(version_id,variant_id,material_id,component_type,component_product_id,component_bom_spec_id,consume_unit,qty_per_unit) VALUES($1,$2,0,'product',$3,$4,'kg',0.250)`, f.VersionID, packVariant, f.ProductID, f.BomSpecID)
	exec(`INSERT INTO %s.production_bom_version_items(version_id,variant_id,material_id,consume_unit,qty_per_unit) VALUES($1,$2,$3,'fixed_qty',1)`, f.VersionID, packVariant, f.BagID)

	powder := id(`INSERT INTO %s.materials(code,name,kind,unit,cost_unit,owner_customer_id,is_semi_finished) VALUES('POWDER-A','咖啡粉 A','raw','kg','kg',$1,true) RETURNING id`, f.CustomerID)
	route := func(name string) int64 {
		routeID := id(`INSERT INTO %s.process_routes(name,status) VALUES($1,'active') RETURNING id`, name)
		exec(`INSERT INTO %s.process_route_operations(route_id,operation,operation_id,seq) VALUES($1,$2,$1,1)`, routeID, name)
		return routeID
	}
	grind := id(`INSERT INTO %s.production_boms(code,name,output_type,output_material_id,status) VALUES('GRIND-A','研磨 A','material',$1,'active') RETURNING id`, powder)
	grindVersion := id(`INSERT INTO %s.production_bom_versions(bom_id,version_no,status,output_qty,output_unit,process_route_id) VALUES($1,'1','published',0.98,'kg',$2) RETURNING id`, grind, route("研磨"))
	exec(`INSERT INTO %s.production_bom_output_bindings(output_type,output_id,bom_id,bom_version_id,is_default) VALUES('material',$1,$2,$3,true)`, powder, grind, grindVersion)
	exec(`INSERT INTO %s.production_bom_version_items(version_id,variant_id,material_id,component_type,component_product_id,component_bom_spec_id,consume_unit,qty_per_unit) VALUES($1,0,0,'product',$2,$3,'kg',1)`, grindVersion, f.ProductID, f.BomSpecID)

	exec(`UPDATE %s.production_bom_version_variants SET process_route_id=$2 WHERE id=$1`, packVariant, route("分装成袋"))
	drip := id(`INSERT INTO %s.products(name,sku_name,sku_code,product_kind,active,customer_id,visibility,is_processing_product) VALUES('挂耳 A','挂耳 A','DRIP-A','drip_bag',true,$1,'customer_only',true) RETURNING id`, f.CustomerID)
	dripBom := id(`INSERT INTO %s.production_boms(code,name,output_type,output_product_id,status) VALUES('DRIP-A','挂耳','product',$1,'active') RETURNING id`, drip)
	dripVersion := id(`INSERT INTO %s.production_bom_versions(bom_id,version_no,status,output_qty,output_unit,process_route_id) VALUES($1,'1','published',1,'袋',$2) RETURNING id`, dripBom, route("挂耳制袋"))
	dripSpec := id(`INSERT INTO %s.production_bom_specs(bom_id,code,spec_key,name,inventory_unit) VALUES($1,'DRIP-10','DRIP-10','10 g / 袋','袋') RETURNING id`, dripBom)
	dripVariant := id(`INSERT INTO %s.production_bom_version_variants(version_id,bom_spec_id,spec_name_snapshot,inventory_unit) VALUES($1,$2,'10 g / 袋','袋') RETURNING id`, dripVersion, dripSpec)
	exec(`UPDATE %s.production_bom_version_variants SET process_route_id=$2 WHERE id=$1`, dripVariant, route("挂耳制袋成品"))
	exec(`INSERT INTO %s.production_bom_output_bindings(output_type,output_id,bom_id,bom_version_id,is_default) VALUES('product',$1,$2,$3,true)`, drip, dripBom, dripVersion)
	exec(`INSERT INTO %s.production_bom_version_items(version_id,variant_id,material_id,consume_unit,qty_per_unit) VALUES($1,$2,$3,'kg',0.010),($1,$2,$4,'fixed_qty',1)`, dripVersion, dripVariant, powder, f.BagID)
	seedPortalProcessingMaterialStock(t, ctx, pool, schema, powder, "EXISTING-POWDER", 200000, 0)
	exec(`UPDATE %s.material_batches SET owner_customer_id=$1 WHERE material_id=$2`, f.CustomerID, powder)

	repo := NewRepository(pool, schema)
	source := app.ProcessingStockSource{InventoryType: "finished_product", ItemID: f.ProductID, ProductID: f.ProductID, BomSpecID: f.BomSpecID, BomVariantID: f.BomVariantID}
	routes, err := repo.ProcessingStockRoutes(ctx, f.CustomerID, []app.ProcessingStockSource{source})
	if err != nil || len(routes[source]) != 2 {
		tx, e := pool.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback(ctx)
		options, e := prod.OrderOperationOptionsTx(ctx, tx, schema, drip, dripSpec, dripVariant)
		recipe, e2 := repo.processingIntermediateRecipeTx(ctx, tx, f.CustomerID, powder)
		t.Fatalf("pack and drip routes: %+v, %v; options %+v %v; recipe %+v %v", routes, err, options, e, recipe, e2)
	}
	packLine := app.ProcessingRequestItemCommand{ProductID: f.ProductID, BomSpecID: packSpec, BomVariantID: packVariant, Qty: 9, StockSource: &source, StockAction: "pack"}
	dripLine := app.ProcessingRequestItemCommand{ProductID: drip, BomSpecID: dripSpec, BomVariantID: dripVariant, Qty: 197, StockSource: &source, StockAction: "drip"}
	tests := []struct {
		line     app.ProcessingRequestItemCommand
		want     bool
		required int64
	}{
		{packLine, false, 2250}, {dripLine, false, 2011},
	}
	packLine.Qty, dripLine.Qty = 8, 196
	tests = append(tests, struct {
		line     app.ProcessingRequestItemCommand
		want     bool
		required int64
	}{packLine, true, 2000}, struct {
		line     app.ProcessingRequestItemCommand
		want     bool
		required int64
	}{dripLine, true, 2000})
	for _, tc := range tests {
		p, err := repo.PreviewProcessingRequest(ctx, app.CreateProcessingRequestCommand{CustomerID: f.CustomerID, Items: []app.ProcessingRequestItemCommand{tc.line}})
		if err != nil || p.CanSubmit != tc.want || p.StockInput == nil || p.StockInput.RequiredG != tc.required || p.StockInput.AvailableG != 2000 {
			t.Fatalf("%s %v: %+v %v", tc.line.StockAction, tc.line.Qty, p, err)
		}
		if tc.line.StockAction == "drip" {
			operations := p.Items[0].Operations
			if len(operations) != 2 || operations[0].OutputType != "material" || operations[0].OutputID != powder || operations[1].OutputID != drip {
				t.Fatalf("grind should precede drip packing: %+v", operations)
			}
		}
	}
	dripLine.Qty = 98
	result, err := repo.CreateProcessingRequest(ctx, app.CreateProcessingRequestCommand{CustomerID: f.CustomerID, IdempotencyKey: "source-drip-98", Items: []app.ProcessingRequestItemCommand{dripLine}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Items) != 1 {
		t.Fatal(result)
	}
	var held, variant int64
	err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT h.source_g,s.supplier_bom_variant_id FROM %[1]s.customer_processing_supply_reservations s JOIN %[1]s.customer_processing_supply_batch_holds h ON h.reservation_id=s.id WHERE s.consumer_request_item_id=$1`, schema), result.Items[0].ID).Scan(&held, &variant)
	if err != nil || held != 1000 || variant != f.BomVariantID {
		t.Fatalf("grinding hold: %d %d %v", held, variant, err)
	}
	packLine.Qty = 5
	if preview, err := repo.PreviewProcessingRequest(ctx, app.CreateProcessingRequestCommand{CustomerID: f.CustomerID, Items: []app.ProcessingRequestItemCommand{packLine}}); err != nil || preview.CanSubmit {
		t.Fatalf("pack reused reserved roast: %+v %v", preview, err)
	}
	packLine.Qty = 4
	if _, err := repo.CreateProcessingRequest(ctx, app.CreateProcessingRequestCommand{CustomerID: f.CustomerID, IdempotencyKey: "source-pack-4", Items: []app.ProcessingRequestItemCommand{packLine}}); err != nil {
		t.Fatal(err)
	}
	// A customer may store the same kind of loose roast in their raw-material
	// warehouse. The grinding hold must reduce its material balance, not the
	// balance of a product with the same numeric identifier.
	exec(`INSERT INTO %s.warehouses(code,name,kind,active,is_virtual,customer_id) VALUES('ROAST-MAT','半成品库','raw',true,true,$1)`, f.CustomerID)
	roastMaterial := id(`INSERT INTO %s.materials(code,name,kind,unit,cost_unit,owner_customer_id,is_semi_finished) VALUES('ROAST-M','散装熟豆 M','roasted','kg','kg',$1,true) RETURNING id`, f.CustomerID)
	seedPortalProcessingMaterialStock(t, ctx, pool, schema, roastMaterial, "ROAST-MAT-A", 2000, 0)
	exec(`UPDATE %s.material_batches SET owner_customer_id=$1 WHERE material_id=$2`, f.CustomerID, roastMaterial)
	exec(`UPDATE %s.material_batch_locations SET warehouse='ROAST-MAT' WHERE material_id=$1`, roastMaterial)
	exec(`UPDATE %s.production_bom_version_items SET component_type='material',component_product_id=0,component_bom_spec_id=0,material_id=$2 WHERE version_id=$1`, grindVersion, roastMaterial)
	matSource := app.ProcessingStockSource{InventoryType: "semi_finished", ItemID: roastMaterial}
	dripLine.StockSource = &matSource
	p, err := repo.PreviewProcessingRequest(ctx, app.CreateProcessingRequestCommand{CustomerID: f.CustomerID, Items: []app.ProcessingRequestItemCommand{dripLine}})
	if err != nil || !p.CanSubmit || p.StockInput == nil || p.StockInput.RequiredG != 1000 || p.StockInput.AvailableG != 2000 {
		t.Fatalf("material grinding quote: %+v %v", p, err)
	}
	if _, err = repo.CreateProcessingRequest(ctx, app.CreateProcessingRequestCommand{CustomerID: f.CustomerID, IdempotencyKey: "material-roast-drip-98", Items: []app.ProcessingRequestItemCommand{dripLine}}); err != nil {
		t.Fatal(err)
	}
	dripLine.Qty = 99
	p, err = repo.PreviewProcessingRequest(ctx, app.CreateProcessingRequestCommand{CustomerID: f.CustomerID, Items: []app.ProcessingRequestItemCommand{dripLine}})
	if err != nil || p.CanSubmit || p.StockInput == nil || p.StockInput.AvailableG != 1000 {
		t.Fatalf("booked roasted material reused: %+v %v", p, err)
	}

}
