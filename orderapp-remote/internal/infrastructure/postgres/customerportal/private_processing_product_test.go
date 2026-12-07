package customerportal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	catalogapp "orderapp/internal/application/catalog"
	app "orderapp/internal/application/customerportal"
	creator "orderapp/internal/application/productcreator"
	catalogpg "orderapp/internal/infrastructure/postgres/catalog"
	"orderapp/internal/infrastructure/postgres/manufacturing"
	"orderapp/internal/infrastructure/postgres/productcreator"

	dbsales "orderapp/internal/infrastructure/postgres/sales"
)

func TestPrivateProcessingProductBlendReservesBothOwners(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerPortalTestDB(t)
	f := seedPortalProcessingBOMSpecFixture(t, ctx, pool, schema)
	ensureProcessingReadFixtures(t, ctx, pool, schema)
	for _, ensure := range []func() error{
		func() error { return manufacturing.EnsureSchema(ctx, pool, schema) },
		func() error { return dbsales.EnsureSchema(ctx, pool, schema) },
		func() error { return productcreator.EnsureSchema(ctx, pool, schema) },
	} {
		if err := ensure(); err != nil {
			t.Fatal(err)
		}
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(q, schema), args...); err != nil {
			t.Fatal(err)
		}
	}
	id := func(q string, args ...any) int64 {
		t.Helper()
		var value int64
		if err := pool.QueryRow(ctx, fmt.Sprintf(q, schema), args...).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	exec(`INSERT INTO %s.customer_service_capabilities(customer_id,capability_code,enabled) VALUES($1,'processing',true)`, f.CustomerID)
	exec(`INSERT INTO %s.warehouses(code,name,kind,active,is_virtual,customer_id) VALUES('PR779-RAW','客户原料仓','raw',true,true,$1)`, f.CustomerID)
	second := id(`INSERT INTO %s.materials(code,name,unit,cost_unit,owner_customer_id,kind) VALUES('PR779-C2','原料2','kg','kg',$1,'green_bean') RETURNING id`, f.CustomerID)
	factory := id(`INSERT INTO %s.materials(code,name,unit,cost_unit,kind) VALUES('PR779-F3','原料3','kg','kg','green_bean') RETURNING id`)
	seedPortalProcessingMaterialStock(t, ctx, pool, schema, second, "PR779-C2-LOT", 20000, 0)
	seedPortalProcessingMaterialStock(t, ctx, pool, schema, factory, "PR779-F3-LOT", 4999, 0)
	exec(`UPDATE %s.products SET name='A',is_processing_product=false WHERE id=$1`, f.ProductID)
	exec(`UPDATE %s.materials SET owner_customer_id=$2,kind='green_bean',name='原料1' WHERE id=$1`, f.BeanID, f.CustomerID)
	exec(`UPDATE %s.material_batches SET owner_customer_id=$1 WHERE material_id IN ($2,$3)`, f.CustomerID, f.BeanID, second)
	exec(`UPDATE %s.material_batch_locations SET warehouse='PR779-RAW' WHERE material_id IN ($1,$2)`, f.BeanID, second)
	// A misfiled customer-owned batch of the factory material cannot cover a factory shortage.
	seedPortalProcessingMaterialStock(t, ctx, pool, schema, factory, "PR779-F3-MISFILED", 100000, 0)
	exec(`UPDATE %s.material_batches SET owner_customer_id=$1 WHERE batch_code='PR779-F3-MISFILED'`, f.CustomerID)
	route := id(`INSERT INTO %s.process_routes(name,status) VALUES('PR779拼配包装','active') RETURNING id`)
	op := id(`INSERT INTO %s.manufacturing_operations(name) VALUES('PR779拼配包装') RETURNING id`)
	exec(`INSERT INTO %s.process_route_operations(route_id,operation,operation_id,seq) VALUES($1,'拼配包装',$2,1)`, route, op)
	exec(`UPDATE %s.production_bom_versions SET process_route_id=$2 WHERE id=$1`, f.VersionID, route)
	exec(`UPDATE %s.production_bom_version_variants SET spec_name_snapshot='500 g',logistics_weight_g=510,process_route_id=$2 WHERE id=$1`, f.BomVariantID, route)
	exec(`DELETE FROM %s.production_bom_version_items WHERE variant_id=$1`, f.BomVariantID)
	exec(`INSERT INTO %s.production_bom_version_items(version_id,variant_id,material_id,component_type,consume_unit,qty_per_unit,ratio_pct)
	 VALUES($1,$2,$3,'material','kg',0.25,0),($1,$2,$4,'material','kg',0.15,0),($1,$2,$5,'material','kg',0.1,0)`, f.VersionID, f.BomVariantID, f.BeanID, second, factory)
	template := id(`INSERT INTO %s.business_templates(name,status,published_version)VALUES('拼配生产','published',1)RETURNING id`)
	version := id(`INSERT INTO %s.business_template_versions(template_id,version,name,workflow)VALUES($1,1,'拼配生产','{}')RETURNING id`, template)
	run := id(`INSERT INTO %s.product_creator_runs(template_id,template_version,status,workflow_snapshot)VALUES($1,1,'completed','{}')RETURNING id`, template)
	exec(`INSERT INTO %s.product_creator_run_steps(run_id,node_id,status,output_json)
	 VALUES($1,'publish','succeeded',jsonb_build_object('publication',jsonb_build_object('bom_id',$2::bigint,'version_id',$3::bigint,'default',true)))`, run, f.BomID, f.VersionID)
	exec(`INSERT INTO %s.outsource_templates(id,name,active) VALUES(779,'A加工费用',true)`)
	exec(`INSERT INTO %s.outsource_template_versions(id,template_id,version_no,status)VALUES(779,779,1,'published')`)
	exec(`INSERT INTO %s.outsource_template_rules(version_id,fee_type,name,basis,unit_price,pricing_json)VALUES(779,'processing','拼配加工','actual_units',1,'{}'),
	 (779,'material','厂供原料3','factory_material_consumed',6,jsonb_build_object('material_id',$1::bigint,'billing_unit','kg'))`, factory)
	exec(`UPDATE %s.customer_portal_profiles SET processing_price_template_id=779 WHERE customer_id=$1`, f.CustomerID)
	repo := NewRepository(pool, schema)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	bindingIDs, err := repo.EnableProcessingForCreatorRunTx(ctx, tx, run, "test")
	if err != nil || len(bindingIDs) != 1 {
		t.Fatalf("publish creator run directly: %v, %v", bindingIDs, err)
	}
	againIDs, err := repo.EnableProcessingForCreatorRunTx(ctx, tx, run, "test")
	if err != nil || len(againIDs) != 1 || againIDs[0] != bindingIDs[0] {
		t.Fatalf("repeat activation: %v, %v", againIDs, err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	publishedRows, err := repo.ListProcessingWorkOrderTypesForCustomer(ctx, f.CustomerID)
	if err != nil || len(publishedRows) != 1 {
		t.Fatalf("auto-listed product after publish: %+v, %v", publishedRows, err)
	}
	p := publishedRows[0]
	if len(p.BOMComponents) != 3 || p.ProductName != "A" {
		t.Fatalf("publication: %+v", p)
	}
	published, err := repo.ListProcessingWorkOrderTypesForCustomer(ctx, f.CustomerID)
	if err != nil || len(published) != 1 || published[0].ProductID != f.ProductID {
		t.Fatalf("private catalogue: %+v, %v", published, err)
	}
	settings, err := repo.WorkOrderTypeSettings(ctx)
	if err != nil || len(settings.Products) != 1 || settings.Products[0].CreatorVersionID != version {
		t.Fatalf("employee options: %+v, %v", settings.Products, err)
	}
	cmd := app.CreateProcessingRequestCommand{CustomerID: f.CustomerID, IdempotencyKey: "A-50", ProcessingWorkOrderInput: app.ProcessingWorkOrderInput{WorkOrderTypeID: p.ID, TypeVersionID: p.VersionID, ProductID: p.ProductID, BomSpecID: p.BomSpecID, Qty: 50}}
	preview, err := repo.PreviewProcessingRequest(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	if preview.CanSubmit || len(preview.Materials) != 3 || preview.Materials[2].RequiredG != 5000 || preview.Materials[2].ShortageG != 1 || preview.Materials[2].OwnerType != "factory" {
		t.Fatalf("factory shortage: %+v", preview.Materials)
	}
	var shortage *app.ProcessingMaterialsUnavailableError
	if _, err = repo.CreateProcessingRequest(ctx, cmd); !errors.As(err, &shortage) {
		t.Fatalf("short create: %v", err)
	}
	seedPortalProcessingMaterialStock(t, ctx, pool, schema, factory, "PR779-F3-TOPUP", 1000, 0)
	job, err := repo.CreateProcessingRequest(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	again, err := repo.CreateProcessingRequest(ctx, cmd)
	if err != nil || job.ID != again.ID {
		t.Fatalf("repeat created another order: %+v %v", again, err)
	}
	if len(job.Items) != 1 || len(job.Items[0].Materials) != 3 || job.Items[0].BomVersionID != f.VersionID || job.Items[0].ProductID != f.ProductID || job.PricingQuote == nil || job.PricingQuote.TotalAmount != 80 {
		t.Fatalf("created: %+v", job)
	}
	var snapshot []portalProcessingMaterialSnapshotRow
	if err = json.Unmarshal([]byte(job.Items[0].MaterialSnapshot), &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot[0].RatioPct != 0 || job.Items[0].Materials[0].RatioPct != 50 {
		t.Fatalf("display ratio must not change the fixed-quantity production BOM: %+v, %+v", snapshot[0], job.Items[0].Materials[0])
	}
	if got := id(`SELECT sum(reserved_g) FROM %s.customer_processing_material_reservations WHERE request_id=$1 AND source_customer_id=$2`, job.ID, f.CustomerID); got != 20000 {
		t.Fatalf("customer reserved %dg", got)
	}
	if got := id(`SELECT sum(reserved_g) FROM %s.customer_processing_material_reservations WHERE request_id=$1 AND source_owner_type='factory' AND source_customer_id=0`, job.ID); got != 5000 {
		t.Fatalf("factory reserved %dg", got)
	}
	foreign := id(`INSERT INTO %s.customers(name) VALUES('另一客户') RETURNING id`)
	exec(`INSERT INTO %s.customer_portal_profiles(customer_id,display_name)VALUES($1,'另一客户')`, foreign)
	exec(`INSERT INTO %s.customer_service_capabilities(customer_id,capability_code,enabled) VALUES($1,'processing',true)`, foreign)
	cmd.CustomerID = foreign
	if _, err = repo.PreviewProcessingRequest(ctx, cmd); !errors.Is(err, app.ErrWorkOrderTypeUnavailable) {
		t.Fatalf("foreign preview: %v", err)
	}
	catalog := catalogpg.NewRepository(pool, schema).WithPrivateProcessingEnrollment(repo.EnablePrivateProcessingProductTx)
	setProcessing := func(productID int64, enabled bool) error {
		return catalog.UpdateProductBasics(ctx, catalogapp.UpdateProductBasicsCommand{Actor: "test archive", ProductID: productID, ProductKind: "generic", SpecialAttrsJSON: "{}", IsProcessingProduct: &enabled})
	}
	if err := setProcessing(f.ProductID, false); err != nil {
		t.Fatal(err)
	}
	rows, err := repo.ListProcessingWorkOrderTypesForCustomer(ctx, f.CustomerID)
	if err != nil || len(rows) != 0 {
		t.Fatalf("disabled product still listed: %+v, %v", rows, err)
	}
	cmd.CustomerID, cmd.IdempotencyKey = f.CustomerID, "disabled-A-50"
	if _, err = repo.PreviewProcessingRequest(ctx, cmd); !errors.Is(err, app.ErrProcessingProductDisabled) {
		t.Fatalf("stale preview disabled error: %v", err)
	}
	if _, err = repo.CreateProcessingRequest(ctx, cmd); !errors.Is(err, app.ErrProcessingProductDisabled) {
		t.Fatalf("stale submission disabled error: %v", err)
	}
	history, err := repo.GetProcessingRequest(ctx, f.CustomerID, job.ID)
	if err != nil || history.ID != job.ID || history.Items[0].BomVersionID != f.VersionID {
		t.Fatalf("disabling a product affected the submitted work order: %+v, %v", history, err)
	}
	archiveProduct := id(`INSERT INTO %s.products(name,sku_name,sku_code,product_kind,active,customer_id,visibility) VALUES('B','B','B-ARCH','generic',true,$1,'customer_only') RETURNING id`, f.CustomerID)
	if err := setProcessing(archiveProduct, true); !catalogapp.IsValidationError(err) || !strings.Contains(err.Error(), "默认 BOM") {
		t.Fatalf("enable product without BOM: %v", err)
	}
	if got := id(`SELECT count(*) FROM %s.products WHERE id=$1 AND is_processing_product`, archiveProduct); got != 0 {
		t.Fatal("failed archive enable wrote an enabled switch")
	}
	archiveBOM := id(`INSERT INTO %s.production_boms(code,name,output_type,output_product_id,status) VALUES('BOM-B','B recipe','product',$1,'active') RETURNING id`, archiveProduct)
	archiveVersion := id(`INSERT INTO %s.production_bom_versions(bom_id,version_no,status,output_qty,output_unit,process_route_id) VALUES($1,'v1','published',1,'袋',$2) RETURNING id`, archiveBOM, route)
	archiveSpec := id(`INSERT INTO %s.production_bom_specs(bom_id,code,spec_key,name,inventory_unit) VALUES($1,'B-SPEC','bag','B 500g','袋') RETURNING id`, archiveBOM)
	archiveVariant := id(`INSERT INTO %s.production_bom_version_variants(version_id,bom_spec_id,spec_name_snapshot,inventory_unit,is_default,logistics_weight_g,process_route_id) VALUES($1,$2,'B 500g','袋',true,510,$3) RETURNING id`, archiveVersion, archiveSpec, route)
	exec(`INSERT INTO %s.production_bom_version_items(version_id,variant_id,material_id,component_type,consume_unit,qty_per_unit) VALUES($1,$2,$3,'material','kg',0.5)`, archiveVersion, archiveVariant, f.BeanID)
	exec(`INSERT INTO %s.production_bom_output_bindings(output_type,output_id,bom_id,bom_version_id,is_default,updated_by) VALUES('product',$1,$2,$3,true,'test')`, archiveProduct, archiveBOM, archiveVersion)
	if err := setProcessing(archiveProduct, true); err != nil {
		t.Fatalf("enable existing archive product without a creator run: %v", err)
	}
	rows, err = repo.ListProcessingWorkOrderTypesForCustomer(ctx, f.CustomerID)
	if err != nil || len(rows) != 1 || rows[0].ProductID != archiveProduct || rows[0].BomSpecID != archiveSpec || rows[0].BomVariantID != archiveVariant {
		t.Fatalf("expected only newly enabled B production specification: %+v, %v", rows, err)
	}
	rows, err = repo.ListProcessingWorkOrderTypesForCustomer(ctx, foreign)
	if err != nil || len(rows) != 0 {
		t.Fatalf("other customer's catalogue contained private product: %+v, %v", rows, err)
	}
	if got := id(`SELECT count(*) FROM %s.audit_logs WHERE entity_type='product' AND entity_id=$1 AND action='enable_processing'`, archiveProduct); got != 1 {
		t.Fatalf("archive enable audit count: %d", got)
	}
	if err := setProcessing(archiveProduct, false); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO %s.product_creator_run_steps(run_id,node_id,status,output_json)
	    VALUES($1,'output-a','succeeded',jsonb_build_object('object',jsonb_build_object('id',$2::bigint,'type','product','new',true))),
	          ($1,'output-b','succeeded',jsonb_build_object('object',jsonb_build_object('id',$3::bigint,'type','product','new',true)))`, run, f.ProductID, archiveProduct)
	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	selected := creator.WithSelectedProcessingPublication(ctx, []string{"output-b"})
	selectedIDs, err := repo.EnableProcessingForCreatorRunTx(selected, tx, run, "test selector")
	if err != nil || len(selectedIDs) != 1 {
		t.Fatalf("product-specific creator activation: %+v, %v", selectedIDs, err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	rows, err = repo.ListProcessingWorkOrderTypesForCustomer(ctx, f.CustomerID)
	if err != nil || len(rows) != 1 || rows[0].ProductID != archiveProduct {
		t.Fatalf("creator made unselected A available: %+v, %v", rows, err)
	}
	beforeRevision := rows[0]
	revisedVersion := id(`INSERT INTO %s.production_bom_versions(bom_id,version_no,status,output_qty,output_unit,process_route_id) VALUES($1,'v2','draft',1,'袋',$2) RETURNING id`, archiveBOM, route)
	revisedVariant := id(`INSERT INTO %s.production_bom_version_variants(version_id,bom_spec_id,spec_name_snapshot,inventory_unit,is_default,logistics_weight_g,process_route_id) VALUES($1,$2,'B 500g','袋',true,510,$3) RETURNING id`, revisedVersion, archiveSpec, route)
	exec(`INSERT INTO %s.production_bom_version_items(version_id,variant_id,material_id,component_type,consume_unit,qty_per_unit) VALUES($1,$2,$3,'material','kg',0.5)`, revisedVersion, revisedVariant, f.BeanID)
	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_bom_versions SET status='archived' WHERE id=$1`, schema), archiveVersion); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_bom_versions SET status='published' WHERE id=$1`, schema), revisedVersion); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_bom_output_bindings SET bom_version_id=$2 WHERE output_type='product' AND output_id=$1`, schema), archiveProduct, revisedVersion); err != nil {
		t.Fatal(err)
	}
	if err := repo.RefreshPrivateProcessingDefaultBOMTx(ctx, tx, archiveProduct, revisedVersion, "test BOM publisher"); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	rows, err = repo.ListProcessingWorkOrderTypesForCustomer(ctx, f.CustomerID)
	if err != nil || len(rows) != 1 || rows[0].ID != beforeRevision.ID || rows[0].VersionID == beforeRevision.VersionID || rows[0].BomVariantID != revisedVariant {
		t.Fatalf("enabled product did not follow the new default version: %+v, %v", rows, err)
	}
	cmd.ProcessingWorkOrderInput = app.ProcessingWorkOrderInput{WorkOrderTypeID: beforeRevision.ID, TypeVersionID: beforeRevision.VersionID, ProductID: beforeRevision.ProductID, BomSpecID: beforeRevision.BomSpecID, Qty: 1}
	if _, err = repo.PreviewProcessingRequest(ctx, cmd); !errors.Is(err, app.ErrWorkOrderTypeUnavailable) {
		t.Fatalf("preview accepted stale revision after replacing default BOM: %v", err)
	}
}
