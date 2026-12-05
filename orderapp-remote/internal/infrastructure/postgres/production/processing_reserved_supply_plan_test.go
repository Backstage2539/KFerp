package production

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	app "orderapp/internal/application/production"
	domain "orderapp/internal/domain/production"
	"strings"
	"testing"
)

func TestProcessingBookedSupplyGraphKeepsRoastGrindDripAndExactSources(t *testing.T) {
	product := domain.ManufacturingItemRef{Type: "product", ID: 7, BomSpecID: 71, Name: "熟豆", Unit: "kg"}
	powder := domain.ManufacturingItemRef{Type: "material", ID: 8, Name: "粉", Unit: "g"}
	drip := domain.ManufacturingItemRef{Type: "product", ID: 9, BomSpecID: 90, Name: "挂耳", Unit: "袋", Scope: "root:20"}
	root := app.ProductionPlanItem{ID: 20, PlanID: 1, ProcessingRequestItemID: 99, CustomerID: 42}
	boms := []domain.ManufacturingBOM{{VersionID: 1, Output: powder, OutputQty: 900, Components: []domain.ManufacturingBOMComponent{{Item: product, Qty: 1}}}, {VersionID: 2, Output: drip, OutputQty: 100, Components: []domain.ManufacturingBOMComponent{{Item: powder, Qty: 900}}}}
	e := manufacturingExpansion{Bases: map[string]manufacturingOutputBOMPlanBasis{powder.Key(): {VersionID: 1}}, Roots: map[string]app.ProductionPlanItem{drip.Key(): root}, Specs: map[string]int64{}, Owners: map[string]int64{}, Supplies: map[string][]pendingMaterialSupply{}}
	claims := []processingPlanClaim{{consumer: 99, kind: "material", component: 8, product: 7, spec: 71, customer: 42, unit: "kg", factor: 900, needed: .5, g: 450, supplier: 70, supplierPlan: 101, supplierWork: 201}, {consumer: 99, kind: "material", component: 8, product: 7, spec: 71, customer: 42, unit: "kg", factor: 900, needed: .25, g: 225, supplier: 72, supplierPlan: 102, supplierWork: 202}, {consumer: 99, kind: "material", component: 8, product: 7, spec: 71, customer: 42, unit: "kg", factor: 900, needed: .25, g: 225, received: 0.25, warehouse: "客户仓"}}
	avail := map[string]float64{}
	inflight := map[string]float64{}
	adjusted, err := applyProcessingPlanClaims(&e, boms, claims, avail, inflight)
	if err != nil {
		t.Fatal(err)
	}
	// Reloading a draft restores both the catalog recipe and the scoped frozen recipe.
	frozen := adjusted[len(adjusted)-1]
	frozen.VersionID = 303
	boms = append(boms, frozen)
	e.Supplies = map[string][]pendingMaterialSupply{}
	e.Bases[frozen.Output.Key()] = manufacturingOutputBOMPlanBasis{VersionID: 303}
	adjusted, err = applyProcessingPlanClaims(&e, boms, claims, avail, inflight)
	if err != nil {
		t.Fatal(err)
	}
	if got := e.Bases[frozen.Output.Key()].VersionID; got != 303 {
		t.Fatalf("frozen grind version %d want 303", got)
	}
	plan, err := domain.BuildMultilevelManufacturingPlanWithSupply([]domain.ManufacturingDemand{{Item: drip, Qty: 100}}, adjusted, avail, inflight)
	if err != nil {
		t.Fatal(err)
	}
	var grind, roast bool
	for _, n := range plan.Nodes {
		switch n.Item.ID {
		case 8:
			grind = n.ShortageQty == 900 && n.Action == domain.ManufacturingSupplyManufacture
		case 7:
			roast = n.ShortageQty == 0 && n.InflightCoveredQty == 0.75 && n.StockCoveredQty == 0.25
			sup := e.Supplies[n.Item.Key()]
			if len(sup) != 2 || sup[0].ID != 201 || sup[0].G != 500 || sup[1].ID != 202 || sup[1].G != 250 {
				t.Fatalf("wrong suppliers %+v", sup)
			}
		}
	}
	if !grind || !roast {
		t.Fatalf("wrong booked chain %+v", plan)
	}
	claims[0].supplierWork = 0
	claims[0].supplierPlan = 0
	if _, err = applyProcessingPlanClaims(&e, boms, claims, avail, inflight); err == nil {
		t.Fatal("unplanned upstream should be scheduled explicitly")
	}
}

func TestProcessingBookedSupplyPublishesAndIncreasesOnlyNamedUpstream(t *testing.T) {
	ctx := context.Background()
	pool, s := newProductionTestDB(t)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+s+" CASCADE"); pool.Close() })
	for _, setup := range []func(context.Context, *pgxpool.Pool, string) error{ensureStockLedgerTables, ensureProductionRunTable, ensureProductionLogTable, ensureWorkOrderTables, ensureMultilevelProductionTables, ensurePlanningSupplyTables, ensureProductionReplanSchema} {
		if err := setup(ctx, pool, s); err != nil {
			t.Fatal(err)
		}
	}
	mustExecProductionSQL(t, ctx, pool, fmt.Sprintf(`CREATE TABLE %[1]s.processing_job_requests(id int PRIMARY KEY,customer_id int);
 CREATE TABLE %[1]s.processing_job_request_items(id int PRIMARY KEY,request_id int,product_id int,bom_spec_id int,production_plan_item_id int,linked_work_order_id int,inventory_unit text,target_warehouse text);
 CREATE TABLE %[1]s.customer_processing_supply_reservations(id int PRIMARY KEY,customer_id int,consumer_request_item_id int,component_type text,component_id int,component_bom_spec_id int,supplier_product_id int,supplier_bom_spec_id int,supplier_request_item_id int,supplier_unit_factor numeric,source_received_qty numeric,source_warehouse text,required_g bigint,required_units bigint,converted_g bigint,converted_units bigint,status text,created_at timestamptz default now());
 INSERT INTO %[1]s.production_plans(id,plan_no,status) VALUES(1,'P1','draft'),(2,'P2','submitted');
 INSERT INTO %[1]s.production_plan_items(id,production_plan_id,processing_request_item_id,customer_id)VALUES(20,1,99,42),(21,1,72,42),(22,2,70,42);
 INSERT INTO %[1]s.work_orders(id,work_order_no,production_plan_id,production_plan_item_id,processing_request_item_id,status,customer_id)VALUES(201,'ROAST-A',2,22,70,'released',42),(202,'ROAST-B',1,21,72,'released',42),(203,'GRIND',1,20,99,'released',42);
 INSERT INTO %[1]s.processing_job_requests VALUES(1,42);
 INSERT INTO %[1]s.processing_job_request_items VALUES(70,1,7,71,22,201,'kg','C42'),(72,1,7,71,21,202,'kg','C42'),(99,1,9,90,20,203,'袋','C42');
 INSERT INTO %[1]s.customer_processing_supply_reservations VALUES(1,42,99,'finished_product',7,71,7,71,70,1000,0,'C42',500,0,0,0,'reserved',now()),(2,42,99,'finished_product',7,71,7,71,72,1000,0,'C42',250,0,0,0,'reserved',now());
 `, s))
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	root := app.ProductionPlanItem{ID: 20, PlanID: 1, ProcessingRequestItemID: 99, CustomerID: 42}
	other := app.ProductionPlanItem{ID: 21, PlanID: 1, ProcessingRequestItemID: 72, CustomerID: 42}
	raw := domain.ManufacturingItemRef{Type: "product", ID: 7, BomSpecID: 71, Unit: "kg", Scope: "processing:99:finished_product:7"}
	e := manufacturingExpansion{Roots: map[string]app.ProductionPlanItem{"consumer": root, "other": other}, Specs: map[string]int64{}, Supplies: map[string][]pendingMaterialSupply{raw.Key(): {{ID: 201, PlanItemID: 22, OwnerID: 42, Warehouse: "C42", G: 500, ProcessingSupplier: 70}, {PlanItemID: 21, OwnerID: 42, Warehouse: "C42", G: 250, ProcessingSupplier: 72}}}, Plan: domain.ManufacturingPlan{Nodes: []domain.ManufacturingPlanNode{{Item: raw}}, Edges: []domain.ManufacturingSupplyEdge{{ConsumerKey: "consumer", SupplierKey: raw.Key(), InflightCoveredQty: .75}}}}
	if _, err = createExpandedProductionItemsReusingTx(ctx, tx, s, 1, []app.ProductionPlanItem{root, other}, nil, &e); err != nil {
		t.Fatal(err)
	}
	if err = validateInflightSupplyAtSubmitTx(ctx, tx, s, 1); err != nil {
		t.Fatal(err)
	}
	count, err := createWorkOrderDependenciesForProductionPlanTx(ctx, tx, s, 1, map[int64]int64{20: 203, 21: 202})
	if err != nil || count != 2 {
		t.Fatalf("published scoped dependencies %d %v", count, err)
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("INSERT INTO %s.customer_processing_supply_reservations VALUES(3,42,99,'finished_product',7,71,7,71,70,1000,0,'C42',75,0,0,0,'reserved',now())", s)); err != nil {
		t.Fatal(err)
	}
	if err = attachIncreasedProcessingSupplyTx(ctx, tx, s, 1, 20, 203, 99, 2); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ sql, want string }{
		{"SELECT string_agg(concat_ws('/',depends_on_work_order_id,component_type,component_id,required_g,delivered_g),',' ORDER BY depends_on_work_order_id) FROM %s.work_order_dependencies WHERE work_order_id=203", "201/product/7/575/0,202/product/7/250/0"},
		{"SELECT string_agg(concat_ws('/',depends_on_plan_item_id,required_g),',' ORDER BY depends_on_plan_item_id) FROM %s.production_plan_item_dependencies WHERE production_plan_item_id=20", "21/250,22/575"},
		{"SELECT concat_ws('/',count(*),max(supplier_work_order_id),max(required_g),max(status)) FROM %s.production_supply_allocations", "1/201/575/reserved"},
	} {
		var got string
		err := tx.QueryRow(ctx, fmt.Sprintf(tc.sql, s)).Scan(&got)
		if err != nil || got != tc.want {
			t.Errorf("%s => %s want %s %v", tc.sql, got, tc.want, err)
		}
	}
}

func TestStockProcessingGrindKeepsTheArchivedVariantChosenByCustomer(t *testing.T) {
	roast := domain.ManufacturingItemRef{Type: "product", ID: 7, BomSpecID: 71, BomVariantID: 72, Unit: "kg"}
	powder := domain.ManufacturingItemRef{Type: "material", ID: 8, Unit: "g"}
	drip := domain.ManufacturingItemRef{Type: "product", ID: 9, BomSpecID: 90, Unit: "袋", Scope: "root:20"}
	boms := []domain.ManufacturingBOM{
		{VersionID: 1, Output: powder, OutputQty: 980, Components: []domain.ManufacturingBOMComponent{{Item: roast, Qty: 1}}},
		{VersionID: 2, Output: drip, OutputQty: 98, Components: []domain.ManufacturingBOMComponent{{Item: powder, Qty: 980}}},
	}
	e := manufacturingExpansion{
		Bases:  map[string]manufacturingOutputBOMPlanBasis{powder.Key(): {VersionID: 1, Snapshot: `[{"material_id":7,"unit":"kg","component_type":"finished_product","component_product_id":7,"component_bom_spec_id":71,"component_bom_variant_id":72}]`}},
		Roots:  map[string]app.ProductionPlanItem{drip.Key(): {ID: 20, ProcessingRequestItemID: 99, CustomerID: 42}},
		Owners: map[string]int64{}, Specs: map[string]int64{}, Supplies: map[string][]pendingMaterialSupply{},
	}
	claim := processingPlanClaim{consumer: 99, customer: 42, kind: "material", component: 8, product: 7, spec: 71, variant: 69, unit: "g", factor: 0.98, needed: 1000, g: 980, received: 1000}
	out, err := applyProcessingPlanClaims(&e, boms, []processingPlanClaim{claim}, map[string]float64{}, map[string]float64{})
	if err != nil {
		t.Fatal(err)
	}
	grind := out[len(out)-1]
	if grind.Components[0].Item.BomVariantID != 69 || !strings.Contains(e.Bases[grind.Output.Key()].Snapshot, `"component_bom_variant_id":69`) {
		t.Fatalf("planned grind changed the customer's source variant: %+v %+v", grind, e.Bases[grind.Output.Key()])
	}
}

func TestProcessingPlanningPreservesPreviouslyRoundedGrams(t *testing.T) {
	for g := int64(1); g <= 4000; g++ {
		got, qty := measuredProcessingSource(float64(g)/1000, "kg")
		if got != g || qty != 0 {
			t.Fatalf("%d g became %d g and %d pieces", g, got, qty)
		}
	}
}
