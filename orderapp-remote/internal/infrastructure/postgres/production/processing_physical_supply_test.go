package production

import (
	"context"
	"fmt"
	app "orderapp/internal/application/production"
	domain "orderapp/internal/domain/production"
	"testing"
)

func TestProcessingPhysicalSupplyRespectsBookedOwnersOnSharedMaterial(t *testing.T) {
	pool, s := newProductionTestDB(t)
	ctx := context.Background()
	t.Cleanup(func() { _, _ = pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+s+" CASCADE"); pool.Close() })
	mustExecProductionSQL(t, ctx, pool, fmt.Sprintf(`
 CREATE TABLE %[1]s.customer_processing_material_reservations(request_item_id int,customer_id int,component_type text,material_id int,component_bom_spec_id int,source_customer_id int,source_warehouse_code text,status text,reserved_g int,reserved_units int,consumed_g int default 0,consumed_units int default 0,returned_g int default 0,returned_units int default 0,material_batch_id int default 0,finished_stock_batch_id int default 0);
 INSERT INTO %[1]s.customer_processing_material_reservations(request_item_id,customer_id,component_type,material_id,component_bom_spec_id,source_customer_id,source_warehouse_code,status,reserved_g,reserved_units)VALUES(91,42,'material',12,0,42,'C42','reserved',0,6),(91,42,'material',12,0,0,'P','reserved',0,4),(77,55,'material',12,0,55,'OTHER','reserved',0,100);
 CREATE TABLE %[1]s.customers(id int,name text); INSERT INTO %[1]s.customers VALUES(42,'客户');
 CREATE TABLE %[1]s.warehouses(code text,name text,sort_order int,customer_id int,active bool);
 INSERT INTO %[1]s.warehouses VALUES('C42','客户仓',1,42,true),('P','工厂包材',2,0,true),('wip','在制',3,0,true);
 CREATE TABLE %[1]s.material_batches(id int,owner_customer_id int,status text,quality_status text);
 INSERT INTO %[1]s.material_batches VALUES(1,42,'active','pass'),(2,0,'active','pass'),(3,55,'active','pass');
 CREATE TABLE %[1]s.material_batch_locations(material_batch_id int,material_id int,warehouse text,qty_g int,qty_units int);INSERT INTO %[1]s.material_batch_locations VALUES(1,12,'C42',0,10),(2,12,'P',0,100),(3,12,'P',0,10);
 CREATE TABLE %[1]s.work_order_material_reservation_batches(material_batch_id int,warehouse text,status text,reserved_g int,consumed_g int,returned_g int,reserved_units int,consumed_units int,returned_units int);
 `, s))
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	source := app.ProductionPlanComponentSource{ID: -1, ProductionPlanItemID: 7, ComponentType: "material", ComponentID: 12, RequiredUnits: 10}
	opts, booked, err := processingPickedOptionsTx(ctx, tx, s, source, 91, 42)
	if err != nil || !booked || len(opts) != 2 {
		t.Fatalf("booked options %+v %v", opts, err)
	}
	allocated := map[int64]int64{}
	for _, o := range opts {
		allocated[o.OwnerCustomerID] += o.AvailableUnits
	}
	if allocated[42] != 6 || allocated[0] != 4 || allocated[55] != 0 {
		t.Fatalf("wrong booked quantities %+v", allocated)
	}
	root := domain.ManufacturingItemRef{Type: "product", ID: 5, Scope: "root:7", Unit: "袋"}
	raw := domain.ManufacturingItemRef{Type: "material", ID: 12, Unit: "个"}
	boms := []domain.ManufacturingBOM{{VersionID: 1, Output: root, OutputQty: 10, Components: []domain.ManufacturingBOMComponent{{Item: raw, Qty: 10}}}}
	e := manufacturingExpansion{Roots: map[string]app.ProductionPlanItem{root.Key(): {ID: 7, ProcessingRequestItemID: 91, CustomerID: 42}}, Specs: map[string]int64{}, Owners: map[string]int64{}}
	available := map[string]float64{raw.Key(): 100}
	if err = assignProcessingPhysicalCoverage(ctx, tx, s, &e, boms, available); err != nil {
		t.Fatal(err)
	}
	scoped := boms[0].Components[0].Item
	if scoped.Scope == "" || available[scoped.Key()] != 10 {
		t.Fatalf("reserved source graph %+v %v", scoped, available)
	}
}
