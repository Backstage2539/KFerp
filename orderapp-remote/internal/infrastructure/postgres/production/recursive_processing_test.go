package production

import (
	"context"
	"fmt"
	"testing"

	app "orderapp/internal/application/production"
)

// 10 boxes need 100 singles; 30 are on hand. 70 new singles need 700g
// powder, 200g is on hand. Only 500g of coffee may enter grinding.
func TestRecursiveProcessingOnlySchedulesUncoveredInputs(t *testing.T) {
	ctx := context.Background()
	pool, s := newProductionTestDB(t)
	defer pool.Close()
	defer pool.Exec(ctx, "DROP SCHEMA "+s+" CASCADE")
	const carton = `[{"material_id":10,"material_name":"挂耳","unit":"袋","consume_unit":"unit","qty_per_unit":10,"output_qty":1,"output_unit":"盒","source":"finished_product","component_type":"finished_product","component_product_id":10,"component_bom_spec_id":51,"component_bom_variant_id":52}]`
	const bags = `[{"material_id":30,"material_name":"咖啡粉","unit":"kg","consume_unit":"kg","qty_per_unit":0.01,"output_qty":1,"output_unit":"袋"}]`
	const grind = `[{"material_id":40,"material_name":"熟豆","unit":"kg","consume_unit":"kg","qty_per_unit":1,"output_qty":1,"output_unit":"kg"}]`
	mustExecProductionSQL(t, ctx, pool, fmt.Sprintf(`
 CREATE TABLE %[1]s.processing_job_requests(id bigint,customer_id bigint,roast_plan jsonb);
 CREATE TABLE %[1]s.processing_job_request_items(id bigint,request_id bigint,operation_selection jsonb);
 CREATE TABLE %[1]s.customer_processing_material_reservations(request_item_id bigint,customer_id bigint,source_customer_id bigint,source_warehouse_code text,component_type text,material_id bigint,component_product_id bigint,component_bom_spec_id bigint,material_batch_id bigint DEFAULT 0,finished_stock_batch_id bigint DEFAULT 0,reserved_g bigint,reserved_units bigint,consumed_g bigint DEFAULT 0,consumed_units bigint DEFAULT 0,returned_g bigint DEFAULT 0,returned_units bigint DEFAULT 0,status text DEFAULT 'reserved');
 CREATE TABLE %[1]s.production_boms(id bigint,output_type text,output_product_id bigint,output_material_id bigint);
 CREATE TABLE %[1]s.production_bom_versions(id bigint,bom_id bigint,version_no text,process_route_id bigint,output_qty numeric, output_unit text,status text);
 CREATE TABLE %[1]s.production_bom_specs(id bigint,bom_id bigint,name text,inventory_unit text);
 CREATE TABLE %[1]s.production_bom_version_variants(id bigint,version_id bigint,bom_spec_id bigint,inventory_unit text,spec_name_snapshot text,process_route_id bigint);
 CREATE TABLE %[1]s.products(id bigint,name text,customer_id bigint);
 CREATE TABLE %[1]s.materials(id bigint,name text,unit text,owner_customer_id bigint);
 CREATE TABLE %[1]s.process_routes(id bigint,name text,status text,default_equipment text DEFAULT '',default_minutes int DEFAULT 0);
 CREATE TABLE %[1]s.process_route_operations(id bigint,route_id bigint,operation_id bigint,operation text,seq int,records_loss boolean,quality_checklist_json jsonb,execution_json jsonb);
 CREATE TABLE %[1]s.manufacturing_operations(id bigint,name text,note text);
 INSERT INTO %[1]s.processing_job_request_items VALUES(44,1,'[]');
 INSERT INTO %[1]s.processing_job_requests VALUES(1,7,'{"recursive":true,"customer_id":7,"request_id":1,"nodes":[
 {"request_item_id":44,"output_type":"product","output_id":20,"bom_version_id":21,"bom_spec_id":61,"bom_variant_id":62,"qty":10,"unit":"盒","material_snapshot":%[2]s},
 {"request_item_id":44,"output_type":"product","output_id":10,"bom_version_id":11,"bom_spec_id":51,"bom_variant_id":52,"qty":70,"unit":"袋","material_snapshot":%[3]s},
 {"request_item_id":44,"output_type":"material","output_id":30,"bom_version_id":31,"qty":0.5,"unit":"kg","material_snapshot":%[4]s}]}');
 INSERT INTO %[1]s.customer_processing_material_reservations(request_item_id,customer_id,source_customer_id,source_warehouse_code,component_type,material_id,component_product_id,component_bom_spec_id,reserved_g,reserved_units)
 VALUES(44,7,7,'customer','finished_product',10,10,51,0,30),(44,7,7,'raw','material',30,0,0,200,0),(44,7,7,'raw','material',40,0,0,500,0);
 INSERT INTO %[1]s.production_boms VALUES(2,'product',10,0),(3,'material',0,30);
 INSERT INTO %[1]s.production_bom_versions VALUES(11,2,'v1',110,1,'袋','archived'),(31,3,'v1',130,1,'kg','published');
 INSERT INTO %[1]s.production_bom_specs VALUES(51,2,'10g','袋');
 INSERT INTO %[1]s.production_bom_version_variants VALUES(52,11,51,'袋','10g',110);
 INSERT INTO %[1]s.products VALUES(10,'挂耳',7);
 INSERT INTO %[1]s.materials VALUES(30,'咖啡粉','kg',7);
 INSERT INTO %[1]s.process_routes(id,name,status) VALUES(110,'挂耳','active'),(130,'磨粉','active');
 INSERT INTO %[1]s.process_route_operations VALUES(77,110,2,'挂耳制袋',1,false,NULL,NULL),(78,130,3,'磨粉',1,false,NULL,NULL); `, s, carton, bags, grind))
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	root := app.ProductionPlanItem{ID: 9, CustomerID: 7, ProcessingRequestItemID: 44, ProductID: 20, OutputProductID: 20, OutputType: "product", BomVersionID: 21, BomSpecID: 61, BomVariantID: 62, PlannedInventoryQty: 10, InventoryUnit: "盒", SalesSpecCount: 10, MaterialSnapshot: carton}
	run := func() (manufacturingExpansion, error) {
		return buildManufacturingExpansionTx(ctx, tx, s, []app.ProductionPlanItem{root})
	}
	e, err := run()
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Plan.Nodes) != 3 || len(e.Plan.Edges) != 2 || len(e.Roots) != 1 {
		t.Fatalf("wrong production graph: %+v", e.Plan)
	}
	expected := map[int64]float64{10: 70, 30: 0.5}
	for _, edge := range e.Plan.Edges {
		b := e.Bases[edge.SupplierKey]
		if !(edge.ShortageQty > 0) || edge.ShortageQty != expected[b.OutputID] || e.Owners[edge.SupplierKey] != 7 {
			t.Fatalf("incorrect upstream quantity/owner: %+v", edge)
		}
		delete(expected, b.OutputID)
	}
	if len(expected) > 0 {
		t.Fatalf("missing %v", expected)
	}
	exec := func(q string) {
		t.Helper()
		if _, err = tx.Exec(ctx, fmt.Sprintf(q, s)); err != nil {
			t.Fatal(err)
		}
	}
	exec("UPDATE %s.customer_processing_material_reservations SET source_customer_id=8 WHERE material_id=10")
	if _, err = run(); err == nil {
		t.Fatal("another customer's singles covered a shortage")
	}
	exec("UPDATE %s.customer_processing_material_reservations SET source_customer_id=7,component_bom_spec_id=54 WHERE material_id=10")
	if _, err = run(); err == nil {
		t.Fatal("a different SKU covered a shortage")
	}
	exec("UPDATE %s.customer_processing_material_reservations SET component_bom_spec_id=51,reserved_units=100 WHERE material_id=10")
	exec("UPDATE %s.customer_processing_material_reservations SET status='released' WHERE material_id<>10")
	exec("UPDATE %s.processing_job_requests SET roast_plan=jsonb_set(roast_plan,'{nodes}',jsonb_build_array(roast_plan->'nodes'->0))")
	e, err = run()
	if err != nil || len(e.Plan.Nodes) != 1 || len(e.Plan.Edges) != 0 {
		t.Fatalf("all singles stocked: %+v, %v", e.Plan, err)
	}
}

// The same customer packaging item is both a direct box material and a
// single-serving material. Only the latter portion belongs to the bagger.
func TestRecursiveProcessingSharesPackagingAcrossTasks(t *testing.T) {
	ctx := context.Background()
	pool, s := newProductionTestDB(t)
	defer pool.Close()
	defer pool.Exec(ctx, "DROP SCHEMA "+s+" CASCADE")
	mustExecProductionSQL(t, ctx, pool, fmt.Sprintf(`
 CREATE TABLE %[1]s.customer_processing_material_reservations (
 id BIGSERIAL PRIMARY KEY,request_id BIGINT,request_item_id BIGINT,customer_id BIGINT,material_id BIGINT,component_type TEXT,component_product_id BIGINT,component_spec_g BIGINT,component_bom_spec_id BIGINT,bom_spec_id BIGINT,bom_variant_id BIGINT,
 required_g BIGINT DEFAULT 0,required_units BIGINT,reserved_g BIGINT DEFAULT 0,reserved_units BIGINT,consumed_g BIGINT DEFAULT 0,consumed_units BIGINT DEFAULT 0,returned_g BIGINT DEFAULT 0,returned_units BIGINT DEFAULT 0,
 source_owner_type TEXT,source_customer_id BIGINT,source_warehouse_code TEXT,consumption_warehouse_code TEXT,material_batch_id BIGINT,finished_stock_batch_id BIGINT,production_plan_id BIGINT,production_plan_item_id BIGINT,work_order_id BIGINT DEFAULT 0,status TEXT,updated_at TIMESTAMPTZ);
 INSERT INTO %[1]s.customer_processing_material_reservations(request_id,request_item_id,customer_id,material_id,component_type,component_bom_spec_id,required_units,reserved_units,source_customer_id,source_warehouse_code,production_plan_id,production_plan_item_id,status)
 VALUES(1,44,7,40,'material',0,74,74,7,'raw',2,11,'reserved')`, s))
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	item := app.ProductionPlanItem{ID: 12, PlanID: 2, CustomerID: 7, OutputType: "product", SalesSpecCount: 64, PlannedInventoryQty: 64, MaterialSnapshot: `[{"material_id":40,"material_name":"包材","unit":"个","consume_unit":"unit","qty_per_unit":1,"output_qty":1,"output_unit":"袋"}]`}
	if err = linkRecursiveProcessingHoldsTx(ctx, tx, s, item, roastPlanItem{RoastBatchNode: RoastBatchNode{RequestItemID: 44}, RootID: 11, Physical: []processingPhysicalHold{{kind: "material", component: 40, n: 64}}}); err != nil {
		t.Fatal(err)
	}
	var box, pack int64
	if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT coalesce(sum(reserved_units) FILTER (WHERE production_plan_item_id=11),0),coalesce(sum(reserved_units) FILTER (WHERE production_plan_item_id=12),0) FROM %s.customer_processing_material_reservations", s)).Scan(&box, &pack); err != nil || box != 10 || pack != 64 {
		t.Fatalf("装盒、制袋各需预留10、64个，实际 %d、%d 个 err=%v", box, pack, err)
	}
}
