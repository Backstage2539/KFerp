package production

import (
	"context"
	"fmt"
	"testing"

	app "orderapp/internal/application/production"
	domain "orderapp/internal/domain/production"
)

func TestCustomerProcessingAutoSplitUsesConfiguredCompatibleCapacity(t *testing.T) {
	ctx := context.Background()
	pool, s := newProductionTestDB(t)
	defer pool.Close()
	defer pool.Exec(ctx, "DROP SCHEMA "+s+" CASCADE")
	mustExecProductionSQL(t, ctx, pool, fmt.Sprintf(`
 CREATE TABLE %[1]s.process_route_operations(id bigint,route_id bigint,operation_id bigint,standard_cost_capacity_id bigint,workstation_capacity_id bigint,workstation_id bigint);
 CREATE TABLE %[1]s.manufacturing_workstations(id bigint,status text);
 CREATE TABLE %[1]s.manufacturing_operations(id bigint,status text);
 CREATE TABLE %[1]s.manufacturing_workstation_operations(workstation_id bigint,operation_id bigint);
 CREATE TABLE %[1]s.manufacturing_workstation_capacities(id bigint,workstation_id bigint,batch_size_unit text,scheduling_mode text,status text);
 INSERT INTO %[1]s.process_route_operations VALUES(41,9,6,12,0,0),(39,8,5,14,0,0);
 INSERT INTO %[1]s.manufacturing_workstations VALUES(6,'active'),(5,'active');
 INSERT INTO %[1]s.manufacturing_operations VALUES(6,'active'),(5,'active');
 INSERT INTO %[1]s.manufacturing_workstation_operations VALUES(6,6),(5,5);
 INSERT INTO %[1]s.manufacturing_workstation_capacities VALUES(12,6,'kg','batch','active'),(13,5,'件','batch','active'),(14,5,'件','batch','active');
 `, s))
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	grind := app.ProductionPlanItem{ID: 1, ProcessRouteID: 9, OutputType: "material", OutputQty: 6.45, OutputUnit: "kg", PlannedG: 6450, PlannedOutputG: 6450}
	mill := processSnapshotOperation{StepID: 41, Seq: 1, OperationID: 6, Operation: "研磨"}
	pack := app.ProductionPlanItem{ID: 2, ProcessRouteID: 8, OutputType: "product", OutputQty: 645, OutputUnit: "袋", SalesSpecCount: 645}
	bag := processSnapshotOperation{StepID: 39, Seq: 1, OperationID: 5, Operation: "分装"}
	for _, tc := range []struct {
		item     app.ProductionPlanItem
		op       processSnapshotOperation
		capacity int64
		qty      float64
	}{{grind, mill, 12, 6.45}, {pack, bag, 14, 645}} {
		split, err := autoProcessingSplitTx(ctx, tx, s, tc.item, tc.op)
		if err != nil || split.WorkstationCapacityID != tc.capacity || split.PlannedQty != tc.qty || split.OperationSeq != tc.op.Seq || split.ProductionPlanItemID != tc.item.ID {
			t.Fatalf("split %+v %v", split, err)
		}
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s.process_route_operations SET standard_cost_capacity_id=0", s)); err != nil {
		t.Fatal(err)
	}
	if _, err := autoProcessingSplitTx(ctx, tx, s, pack, bag); err == nil {
		t.Fatal("silently assigned one of two available capacities")
	}
	if split, err := autoProcessingSplitTx(ctx, tx, s, grind, mill); err != nil || split.WorkstationCapacityID != 12 {
		t.Fatalf("unique capacity %+v %v", split, err)
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s.process_route_operations SET workstation_id=5 WHERE id=41", s)); err != nil {
		t.Fatal(err)
	}
	if _, err := autoProcessingSplitTx(ctx, tx, s, grind, mill); err == nil {
		t.Fatal("silently overrode the configured station")
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s.process_route_operations SET workstation_id=6 WHERE id=41", s)); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s.manufacturing_workstations SET status='disabled' WHERE id=6", s)); err != nil {
		t.Fatal(err)
	}
	if _, err := autoProcessingSplitTx(ctx, tx, s, grind, mill); err == nil {
		t.Fatal("disabled station accepted")
	}
}

func TestCustomerProcessingGroundedSupplyOnlyGrindsRemainder(t *testing.T) {
	beans := domain.ManufacturingItemRef{Type: "material", ID: 7, Unit: "kg"}
	powder := domain.ManufacturingItemRef{Type: "material", ID: 8, Unit: "kg"}
	drip := domain.ManufacturingItemRef{Type: "product", ID: 9, BomSpecID: 90, Unit: "袋", Scope: "root:20"}
	boms := []domain.ManufacturingBOM{
		{VersionID: 1, Output: powder, OutputQty: 1, Components: []domain.ManufacturingBOMComponent{{Item: beans, Qty: 1}}},
		{VersionID: 2, Output: drip, OutputQty: 645, Components: []domain.ManufacturingBOMComponent{{Item: powder, Qty: 6.45}}},
	}
	e := manufacturingExpansion{Bases: map[string]manufacturingOutputBOMPlanBasis{powder.Key(): {VersionID: 1}}, Roots: map[string]app.ProductionPlanItem{drip.Key(): {ID: 20, ProcessingRequestItemID: 99, CustomerID: 42}}, Owners: map[string]int64{}, Specs: map[string]int64{}, Supplies: map[string][]pendingMaterialSupply{}}
	claim := processingPlanClaim{consumer: 99, customer: 42, kind: "material", component: 8, rawMaterial: 7, unit: "g", factor: 1, needed: 5000, g: 5000, received: 5000}
	stock, inflight := map[string]float64{}, map[string]float64{}
	out, err := applyProcessingPlanClaims(&e, boms, []processingPlanClaim{claim}, stock, inflight)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := domain.BuildMultilevelManufacturingPlanWithSupply([]domain.ManufacturingDemand{{Item: drip, Qty: 645}}, out, stock, inflight)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Nodes) != 3 {
		t.Fatalf("unexpected nodes %+v", plan)
	}
	for _, node := range plan.Nodes {
		if node.Item.ID == 8 && (node.ShortageQty != 5 || node.Action != domain.ManufacturingSupplyManufacture) {
			t.Fatalf("expected only 5 kg of grinding %+v", node)
		}
		if node.Item.ID == 7 && (node.ShortageQty != 0 || node.StockCoveredQty != 5) {
			t.Fatalf("raw stock not applied %+v", node)
		}
	}
}

func TestGroundedAutoGrindDoesNotSubstituteUnrelatedWIP(t *testing.T) {
	ctx := context.Background()
	pool, s := newProductionTestDB(t)
	defer pool.Close()
	defer pool.Exec(ctx, "DROP SCHEMA "+s+" CASCADE")
	mustExecProductionSQL(t, ctx, pool, fmt.Sprintf(`
 CREATE TABLE %[1]s.production_plan_items(id bigint,sales_spec_snapshot_json jsonb,output_material_id bigint);
 CREATE TABLE %[1]s.customer_processing_supply_reservations(id bigint, consumer_request_item_id bigint,customer_id bigint,component_id bigint,supplier_material_id bigint,supplier_product_id bigint,supplier_bom_spec_id bigint,status text);
 CREATE TABLE %[1]s.customer_processing_supply_batch_holds(reservation_id bigint,warehouse text,source_g bigint);
 INSERT INTO %[1]s.production_plan_items VALUES(9,'{"processing_consumer_request_item_id":45}',8);
 INSERT INTO %[1]s.customer_processing_supply_reservations VALUES(10,45,42,8,7,0,0,'reserved');
 INSERT INTO %[1]s.customer_processing_supply_batch_holds VALUES(10,'customer-store',6450);
 `, s))
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	sources := []app.ProductionPlanComponentSource{{ProductionPlanItemID: 9, ComponentType: "material", ComponentID: 7, RequiredG: 6450, SourceOwnerCustomerID: 42, Options: []app.ProductionPlanComponentSourceOption{
		{Warehouse: "wip", OwnerCustomerID: 42, AvailableG: 9999},
		{Warehouse: "customer-store", OwnerCustomerID: 42, AvailableG: 6450},
	}}}
	if err := restrictProcessingPickedSourceTx(ctx, tx, s, &sources[0]); err != nil {
		t.Fatal(err)
	}
	calculatePickingSources(sources)
	if got := sources[0]; got.WIPCoveredG != 0 || got.TransferG != 6450 || len(got.Allocations) != 1 || got.Allocations[0].Warehouse != "customer-store" {
		t.Fatalf("substituted other stock %+v", got.Allocations)
	}
	// A real WIP hold remains eligible. Existing product-source reservations
	// must also continue to support a staged transfer during draft review.
	if _, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s.customer_processing_supply_batch_holds SET warehouse='wip'", s)); err != nil {
		t.Fatal(err)
	}
	staged := app.ProductionPlanComponentSource{ProductionPlanItemID: 9, ComponentType: "material", ComponentID: 7, SourceOwnerCustomerID: 42, Options: []app.ProductionPlanComponentSourceOption{{Warehouse: "wip", OwnerCustomerID: 42, AvailableG: 9999}}}
	if err := restrictProcessingPickedSourceTx(ctx, tx, s, &staged); err != nil || len(staged.Options) != 1 || staged.Options[0].AvailableG != 6450 {
		t.Fatalf("WIP hold %+v %v", staged.Options, err)
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %[1]s.customer_processing_supply_batch_holds SET warehouse='customer-store'; UPDATE %[1]s.customer_processing_supply_reservations SET supplier_material_id=0,supplier_product_id=7", s)); err != nil {
		t.Fatal(err)
	}
	staged.ComponentType = "product"
	if err := restrictProcessingPickedSourceTx(ctx, tx, s, &staged); err != nil || len(staged.Options) != 1 || staged.Options[0].Warehouse != "wip" {
		t.Fatalf("staged customer product %+v %v", staged.Options, err)
	}
}
