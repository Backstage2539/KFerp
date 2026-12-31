package sales

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	app "orderapp/internal/application/sales"
)

func dynamicProcessingBillingFixture(t *testing.T) (*pgxpool.Pool, string, app.OutsourceTemplate) {
	t.Helper()
	pool, s := processingBillingFixture(t)
	ctx := context.Background()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(query, s), args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TABLE %[1]s.manufacturing_operations(id bigint PRIMARY KEY,name text,status text);
 INSERT INTO %[1]s.manufacturing_operations VALUES(10,'制袋','active'),(20,'装盒','active'),(30,'磨粉','active'),(40,'烘焙','active');
 CREATE TABLE %[1]s.processing_job_requests(id bigint PRIMARY KEY,customer_id bigint,pricing_quote jsonb);
 CREATE TABLE %[1]s.processing_job_request_items(id bigint PRIMARY KEY,request_id bigint,line_no int);
 ALTER TABLE %[1]s.customer_processing_production_demands ADD COLUMN request_id bigint, ADD COLUMN request_item_id bigint;
 ALTER TABLE %[1]s.work_orders ADD COLUMN sales_spec_snapshot_json jsonb DEFAULT '{}',ADD COLUMN customer_id bigint DEFAULT 0, ADD COLUMN processing_request_item_id bigint DEFAULT 0,ADD COLUMN bom_spec_id bigint DEFAULT 0,ADD COLUMN bom_variant_id bigint DEFAULT 0;
 ALTER TABLE %[1]s.job_cards ADD COLUMN operation_id bigint,ADD COLUMN actual_output_qty numeric,ADD COLUMN sequence_no int,ADD COLUMN status text,ADD COLUMN metrics_json jsonb;
 ALTER TABLE %[1]s.customer_processing_material_reservations ADD COLUMN customer_id bigint,ADD COLUMN request_item_id bigint,ADD COLUMN component_bom_spec_id bigint;
 INSERT INTO %[1]s.customer_processing_material_reservations(work_order_id,customer_id,request_item_id,source_customer_id,source_owner_type,material_id,component_type,component_product_id,component_bom_spec_id,consumed_units,status)
 VALUES(100,19,61,19,'customer',80,'finished_product',80,81,35,'consumed'),(100,19,61,19,'customer',80,'finished_product',80,99,100,'consumed');
 CREATE TABLE %[1]s.stock_entries(id bigint primary key,work_order_id bigint,status text,purpose text,is_return bool);
 CREATE TABLE %[1]s.stock_entry_items(stock_entry_id bigint,item_type text,owner_customer_id bigint,product_id bigint,bom_spec_id bigint,bom_variant_id bigint,qty_units bigint,qty_g bigint);
 INSERT INTO %[1]s.customers VALUES(19,'加工客户'),(20,'其他客户');
 INSERT INTO %[1]s.processing_job_request_items VALUES(61,51,1);
 INSERT INTO %[1]s.customer_processing_production_demands(customer_id,request_no,linked_work_order_id,request_id,request_item_id) VALUES(19,'PJ-1',100,51,61);
 INSERT INTO %[1]s.work_orders(id,work_order_no,product_id,product_name,status,completed_at,sales_spec_snapshot_json,customer_id,processing_request_item_id,bom_spec_id,bom_variant_id) VALUES
 (100,'WO100',90,'盒装','completed',now(),'{"processing_request_item_id":61,"processing_recursive_request_id":51}',19,61,91,92),
 (101,'WO101',80,'新制挂耳','completed',now(),'{"processing_consumer_request_item_id":61,"processing_recursive_request_id":51}',19,0,81,82),
 (102,'WO102',0,'研磨','completed',now(),'{"processing_consumer_request_item_id":61,"processing_recursive_request_id":51}',19,0,0,0),
 (103,'WO103',0,'烘焙','completed',now(),'{"processing_consumer_request_item_id":61,"processing_recursive_request_id":51}',19,0,0,0);
 INSERT INTO %[1]s.job_cards(work_order_id,operation_id,actual_input_qty,actual_output_qty,actual_minutes,sequence_no,status,metrics_json) VALUES
 (100,20,100,10,10,1,'completed','{"input_unit":"袋","inventory_unit":"盒"}'),
 (101,10,0.65,65,10,1,'completed','{"input_unit":"kg","inventory_unit":"袋"}'),
 (102,30,0.6,0.6,10,1,'completed','{"input_unit":"kg","inventory_unit":"kg"}'),
 (103,40,0.75,0.6,10,1,'completed','{"input_unit":"kg","inventory_unit":"kg"}');
 INSERT INTO %[1]s.stock_entries VALUES(201,100,'submitted','manufacture',false),(202,100,'draft','manufacture',false);
 INSERT INTO %[1]s.stock_entry_items VALUES(201,'finished_product',19,90,91,92,9,0),(201,'finished_product',20,90,91,92,88,0),
 (201,'finished_product',19,90,91,93,88,0),(202,'finished_product',19,90,91,92,88,0);`)
	repo := NewRepository(pool, s)
	rule := func(op int64, name, unit, basis string, rate float64) app.OutsourceTemplateRuleInput {
		return app.OutsourceTemplateRuleInput{Name: name, FeeType: "processing", Basis: basis, UnitPrice: rate, ProcessingRulePricing: app.ProcessingRulePricing{OperationID: op, BillingUnit: unit, DynamicProcessing: true}}
	}
	combo := rule(20, "组合", "盒", "actual_units", 12)
	combo.CombinedOperationID = 10
	combo.Tiers = []app.ProcessingTier{{MinQuantity: 0, UnitPrice: 12}, {MinQuantity: 10, UnitPrice: 11}}
	cmd := app.SaveOutsourceTemplateCommand{Name: "组合费用", Actor: "财务", Rules: []app.OutsourceTemplateRuleInput{
		combo, rule(20, "仅装盒", "盒", "actual_units", 2), rule(10, "制袋", "袋", "actual_units", 1.2), rule(30, "磨粉", "kg", "actual_output_kg", 5), rule(40, "烘焙", "kg", "actual_input_kg", 15)}}
	if err := app.NewService(repo).SaveOutsourceTemplate(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	templates, err := repo.ListOutsourceTemplates(ctx)
	if err != nil || len(templates) != 1 {
		t.Fatalf("templates=%v error=%v", templates, err)
	}
	tpl := templates[0]
	item := app.DynamicProcessingItem{LineNo: 1, ProductID: 90, BomSpecID: 91, BomVariantID: 92, InventoryUnit: "盒", Qty: 10, StockBags: 35, BagProductID: 80, BagBomSpecID: 81, BagsPerBox: 10, BagOperationID: 10, BoxOperationID: 20,
		Operations: map[int64]app.ProcessingOperationMeasure{10: {ProductID: 80, BomSpecID: 81, OutputQty: 65, OutputUnit: "袋"}, 20: {OutputQty: 10, OutputUnit: "盒"}, 30: {OutputKG: .65}, 40: {InputKG: .8125}}}
	quote, err := app.CalculateDynamicProcessingQuote(app.ProcessingQuote{TemplateID: tpl.ID, TemplateVersionID: tpl.CurrentVersionID}, tpl.Rules, []app.DynamicProcessingItem{item}, nil)
	if err != nil {
		t.Fatal(err)
	}
	exec("INSERT INTO %s.processing_job_requests VALUES(51,19,$1)", quote)
	cmd.Rules[0].Tiers[1].UnitPrice = 20
	if err := app.NewService(repo).SaveOutsourceTemplate(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	return pool, s, tpl
}

func TestDynamicProcessingBillingActualReceiptsAndLockedParent(t *testing.T) {
	pool, s, tpl := dynamicProcessingBillingFixture(t)
	ctx := context.Background()
	repo := NewRepository(pool, s)
	rows, err := repo.ListProcessingBillingCandidates(ctx, 19)
	if err != nil || len(rows) != 1 || rows[0].WorkOrderID != 100 {
		t.Fatalf("only parent should be billable: %v %v", rows, err)
	}
	request := app.PreviewProcessingBillingCommand{CustomerID: 19, WorkOrderIDs: []int64{101}}
	if _, err = repo.PreviewProcessingBilling(ctx, request); err == nil {
		t.Fatal("accepted separate upstream charge")
	}
	request.WorkOrderIDs = []int64{100}
	bill, err := repo.PreviewProcessingBilling(ctx, request)
	// 5.5 × 11 + 3.5 × 2 + .6 × 5 + .75 × 15.
	if err != nil || bill.TotalAmount != 81.75 || len(bill.Lines) != 4 || bill.WorkOrders[0].ActualUnits != 9 {
		t.Fatalf("bill=%+v err=%v", bill, err)
	}
	confirm := app.ConfirmProcessingBillingCommand{CustomerID: 19, TemplateVersionID: tpl.CurrentVersionID, WorkOrderIDs: request.WorkOrderIDs, Actor: "财务"}
	result, err := repo.ConfirmProcessingBilling(ctx, confirm)
	if err != nil || result.TotalAmount != 81.75 {
		t.Fatalf("confirmation=%+v err=%v", result, err)
	}
	var amount float64
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT SUM(amount)::float8 FROM %s.customer_fee_items", s)).Scan(&amount); err != nil || amount != 81.75 {
		t.Fatal(amount, err)
	}
}

func TestDynamicProcessingPublishedSpecsAndSingleProduct(t *testing.T) {
	pool, s := processingBillingFixture(t)
	ctx := context.Background()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(query, s), args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TABLE %[1]s.manufacturing_operations(id bigint PRIMARY KEY,name text,status text);
 INSERT INTO %[1]s.manufacturing_operations VALUES(10,'制袋','active'),(20,'装盒','active');
 CREATE TABLE %[1]s.products(id bigint PRIMARY KEY,name text,active bool,customer_id bigint);
 CREATE TABLE %[1]s.customer_portal_profiles(customer_id bigint PRIMARY KEY,processing_price_template_id bigint);
 INSERT INTO %[1]s.customer_portal_profiles VALUES(19,42),(20,42),(21,43);
 INSERT INTO %[1]s.customers VALUES(20,'同模板客户'),(21,'另一模板客户'),(22,'未配置门户');
 CREATE TABLE %[1]s.production_bom_output_bindings(output_type text,output_id bigint,bom_id bigint,bom_version_id bigint,is_default bool);
 CREATE TABLE %[1]s.production_boms(id bigint PRIMARY KEY,output_type text,output_product_id bigint,status text);
 CREATE TABLE %[1]s.production_bom_versions(id bigint PRIMARY KEY,bom_id bigint,status text);
 CREATE TABLE %[1]s.production_bom_version_variants(version_id bigint,bom_spec_id bigint,spec_name_snapshot text,inventory_unit text,sort_order int);
 CREATE TABLE %[1]s.production_bom_specs(id bigint PRIMARY KEY,bom_id bigint,name text,inventory_unit text,code text);
 INSERT INTO %[1]s.products VALUES(80,'手封',true,19),(81,'停用',false,19),(82,'同款',true,20),(83,'同款',true,21),(84,'共享',true,0),(85,'无门户',true,22);
 INSERT INTO %[1]s.production_bom_output_bindings VALUES('product',80,5,6,true),('product',81,8,9,true);
 INSERT INTO %[1]s.production_boms VALUES(5,'product',80,'active'),(8,'product',81,'active');
 INSERT INTO %[1]s.production_bom_versions VALUES(6,5,'published'),(7,5,'draft'),(9,8,'published');
 INSERT INTO %[1]s.production_bom_specs VALUES(91,5,'规格','袋','BOM-SPEC-000091'),(92,8,'规格','袋','旧');
 INSERT INTO %[1]s.production_bom_output_bindings SELECT 'product',id,id,id,true FROM %[1]s.products WHERE id>=82;
 INSERT INTO %[1]s.production_boms SELECT id,'product',id,'active' FROM %[1]s.products WHERE id>=82;
 INSERT INTO %[1]s.production_bom_versions SELECT id,id,'published' FROM %[1]s.products WHERE id>=82;
 INSERT INTO %[1]s.production_bom_specs SELECT id,id,'相同规格','袋','S-'||id FROM %[1]s.products WHERE id>=82;
 INSERT INTO %[1]s.production_bom_version_variants SELECT id,id,'','袋',1 FROM %[1]s.products WHERE id>=82;
 INSERT INTO %[1]s.production_bom_version_variants VALUES(6,91,'十克','袋',1),(7,91,'旧规格','袋',2),(9,92,'已停用','袋',3);
 ALTER TABLE %[1]s.work_orders ADD COLUMN bom_spec_id bigint;
 ALTER TABLE %[1]s.job_cards ADD COLUMN operation_id bigint,ADD COLUMN actual_output_qty numeric,ADD COLUMN sequence_no int,ADD COLUMN status text,ADD COLUMN metrics_json jsonb;
 INSERT INTO %[1]s.customers VALUES(19,'加工客户');
 INSERT INTO %[1]s.customer_processing_production_demands(customer_id,request_no,linked_work_order_id) VALUES(19,'PJ-1',100);
 INSERT INTO %[1]s.work_orders(id,work_order_no,product_id,product_name,status,completed_at,bom_spec_id,running_item_id) VALUES(100,'WO100',80,'手封','completed',now(),91,1);
 INSERT INTO %[1]s.job_cards(work_order_id,operation_id,actual_input_qty,actual_output_qty,actual_minutes,sequence_no,status,metrics_json)
 VALUES(100,10,1,100,10,1,'completed','{"input_unit":"kg","inventory_unit":"袋"}');`)
	repo := NewRepository(pool, s)
	specs, err := repo.ListProcessingSpecOptions(ctx)
	if err != nil || len(specs) != 5 {
		t.Fatal(specs, err)
	}
	byProduct := map[int64]app.ProcessingSpecOption{}
	for _, spec := range specs {
		byProduct[spec.ProductID] = spec
	}
	if byProduct[80].BomSpecID != 91 || byProduct[80].SpecName != "十克" || byProduct[80].SpecCode != "BOM-SPEC-000091" {
		t.Fatal(byProduct)
	}
	for _, want := range []struct {
		product, owner, template int64
		name                     string
	}{
		{80, 19, 42, "加工客户"}, {82, 20, 42, "同模板客户"}, {83, 21, 43, "另一模板客户"},
		{84, 0, 0, ""}, {85, 22, 0, "未配置门户"},
	} {
		got := byProduct[want.product]
		if got.ProductID != want.product || got.OwnerCustomerID != want.owner || got.OwnerCustomerName != want.name || got.ProcessingPriceTemplateID != want.template {
			t.Fatalf("want %+v, got %+v", want, got)
		}
	}
	base := app.OutsourceTemplateRuleInput{Name: "普通", FeeType: "processing", Basis: "actual_units", UnitPrice: 1.2, ProcessingRulePricing: app.ProcessingRulePricing{OperationID: 10, DynamicProcessing: true, BillingUnit: "袋"}}
	hand := base
	hand.Name, hand.UnitPrice, hand.ProductID, hand.BomSpecID, hand.ProductName = "手封", 0.75, 80, 91, "伪造名称"
	hand.SpecGroup = 2
	shared := hand
	shared.ProductID, shared.BomSpecID = 84, 84
	cmd := app.SaveOutsourceTemplateCommand{Name: "单工序", Actor: "财务", Rules: []app.OutsourceTemplateRuleInput{base, hand, shared}}
	if err = app.NewService(repo).SaveOutsourceTemplate(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	templates, err := repo.ListOutsourceTemplates(ctx)
	if err != nil || len(templates) != 1 || len(templates[0].Rules) != 3 {
		t.Fatal(templates, err)
	}
	rules := templates[0].Rules
	if rules[0].SpecGroup != 0 || rules[1].SpecGroup != 2 || rules[2].SpecGroup != 2 || rules[1].ID == rules[2].ID ||
		rules[1].ProductName != "手封" || rules[1].BomSpecID != 91 || rules[2].ProductName != "共享" || rules[2].BomSpecID != 84 {
		t.Fatalf("incorrect published group: %+v", rules)
	}
	cmd.Rules[2].BomSpecID = 91
	if err = app.NewService(repo).SaveOutsourceTemplate(ctx, cmd); err == nil {
		t.Fatal("accepted another product's spec")
	}
	after, err := repo.ListOutsourceTemplates(ctx)
	if err != nil || len(after) != 1 || after[0].CurrentVersionID != templates[0].CurrentVersionID {
		t.Fatalf("failed group should not publish a partial version: %+v, %v", after, err)
	}
	cmd2 := app.PreviewProcessingBillingCommand{CustomerID: 19, TemplateID: templates[0].ID, WorkOrderIDs: []int64{100}}
	bill, err := repo.PreviewProcessingBilling(ctx, cmd2)
	if err != nil || bill.TotalAmount != 75 || len(bill.Lines) != 1 {
		t.Fatalf("single-product charge: %+v err=%v", bill, err)
	}
	exec("UPDATE %s.work_orders SET bom_spec_id=0")
	if _, err = repo.PreviewProcessingBilling(ctx, cmd2); err == nil {
		t.Fatal("ambiguous product scope")
	}
}

// Expose the isolated billing graph to the external, cross-package HTTP test.
var ProcessingBillingFixtureForHTTP = dynamicProcessingBillingFixture
