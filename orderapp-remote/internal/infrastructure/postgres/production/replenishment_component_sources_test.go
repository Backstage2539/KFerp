package production

import (
	"context"
	"fmt"
	app "orderapp/internal/application/production"
	"testing"
)

func TestReplenishmentFreezesOriginalProductOwnerWarehouseAndRecipe(t *testing.T) {
	ctx := context.Background()
	p, s := newProductionTestDB(t)
	t.Cleanup(func() { _, _ = p.Exec(ctx, "DROP SCHEMA IF EXISTS "+s+" CASCADE"); p.Close() })
	mustExecProductionSQL(t, ctx, p, fmt.Sprintf(`CREATE TABLE %[1]s.work_orders(id bigint,customer_id bigint,output_product_id bigint,bom_spec_id bigint,bom_variant_id bigint,production_plan_id bigint,production_plan_item_id bigint,target_warehouse text);
 CREATE TABLE %[1]s.work_order_material_reservations(work_order_id bigint,component_type text,component_id bigint,component_bom_spec_id bigint,component_bom_variant_id bigint,source_warehouse text,source_owner_customer_id bigint);
 CREATE TABLE %[1]s.work_order_dependencies(work_order_id bigint,depends_on_work_order_id bigint,component_type text,component_id bigint,component_bom_spec_id bigint,component_bom_variant_id bigint);
 CREATE TABLE %[1]s.production_plan_items(id bigint,sales_spec_snapshot_json jsonb);
 INSERT INTO %[1]s.production_plan_items VALUES(2,'{}'),(3,'{}');
 INSERT INTO %[1]s.work_orders VALUES(79,310,0,0,0,125,130,'wip'),(70,310,1157,466,567,123,127,'customer-310'),(71,311,1157,466,567,128,150,'customer-311');
 INSERT INTO %[1]s.work_order_material_reservations VALUES(79,'product',1157,466,567,'wip',310);
 INSERT INTO %[1]s.work_order_dependencies VALUES(79,70,'product',1157,466,567);`, s))
	tx, err := p.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	original := linkedReplenishmentSource{ID: 79, OwnerID: 310}
	root := app.ProductionPlanItem{ID: 2, CustomerID: 310}
	if err = freezeReplenishmentProductInputsTx(ctx, tx, s, original, &root); err != nil {
		t.Fatal(err)
	}
	got := replenishmentProductInputs(root)[manufacturingItemIdentityKey("product", 1157, 466)]
	if got.OwnerID != 310 || got.VariantID != 567 || got.Warehouse != "wip" || got.SupplierPlan != 123 || got.SupplierItem != 127 || got.SupplierWarehouse != "customer-310" {
		t.Fatalf("frozen source %+v", got)
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.work_order_dependencies SET depends_on_work_order_id=71", s)); err != nil {
		t.Fatal(err)
	}
	other := app.ProductionPlanItem{ID: 3, CustomerID: 310}
	if err = freezeReplenishmentProductInputsTx(ctx, tx, s, original, &other); err == nil {
		t.Fatal("accepted source work order of another customer")
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.work_order_material_reservations SET source_owner_customer_id=311", s)); err != nil {
		t.Fatal(err)
	}
	if err = freezeReplenishmentProductInputsTx(ctx, tx, s, original, &other); err == nil {
		t.Fatal("accepted another customer's reservation")
	}
}
