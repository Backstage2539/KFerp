package customerportal

import (
	"context"
	"fmt"
	sales "orderapp/internal/application/sales"
	fulfillment "orderapp/internal/infrastructure/postgres/customerfulfillment"
	"orderapp/internal/infrastructure/postgres/manufacturing"
	dbsales "orderapp/internal/infrastructure/postgres/sales"
	"testing"
	"time"
	prod "orderapp/internal/infrastructure/postgres/production"
	pa "orderapp/internal/application/production"
)

func TestPurchaseProcessingQuoteFromPublishedFactoryRecipes(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerPortalTestDB(t)
	f := seedPortalProcessingBOMSpecFixture(t, ctx, pool, schema)
	ensureProcessingReadFixtures(t, ctx, pool, schema)
	for _, e := range []error{manufacturing.EnsureSchema(ctx, pool, schema), dbsales.EnsureSchema(ctx, pool, schema), fulfillment.EnsureSchema(ctx, pool, schema)} {
		if e != nil {
			t.Fatal(e)
		}
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := pool.Exec(ctx, fmt.Sprintf(q, schema), args...); e != nil {
			t.Fatal(e)
		}
	}
	id := func(q string, args ...any) int64 {
		t.Helper()
		var val int64
		if e := pool.QueryRow(ctx, fmt.Sprintf(q, schema), args...).Scan(&val); e != nil {
			t.Fatal(e)
		}
		return val
	}
	exec(`UPDATE %s.products SET customer_id=0,visibility='public' WHERE id=$1`, f.ProductID)
	exec(`UPDATE %s.materials SET is_semi_finished=true,owner_customer_id=0 WHERE id=$1`, f.BeanID)
	exec(`UPDATE %s.production_bom_versions SET main_input_material_id=$2 WHERE id=$1`, f.VersionID, f.BeanID)
	exec(`UPDATE %s.production_bom_version_variants SET spec_name_snapshot='454g袋装',inventory_unit='袋' WHERE id=$1`, f.BomVariantID)
	exec(`UPDATE %s.production_bom_version_items SET qty_per_unit=0.454,consume_unit='kg' WHERE variant_id=$1 AND material_id=$2`, f.BomVariantID, f.BeanID)
	route := func(code string) (int64, int64) {
		op := id(`INSERT INTO %s.manufacturing_operations(code,name,status)VALUES($1,$1,'active')RETURNING id`, code)
		rt := id(`INSERT INTO %s.process_routes(name,status)VALUES($1,'active')RETURNING id`, code)
		exec(`INSERT INTO %s.process_route_operations(route_id,operation,operation_id,seq)VALUES($1,$2,$3,1)`, rt, code, op)
		return rt, op
	}
	grind, _ := route("grind")
	drip, op := route("Drip")
	powder := id(`INSERT INTO %s.materials(code,name,kind,unit,is_semi_finished)VALUES('P','粉','raw','kg',true) RETURNING id`)
	target := id(`INSERT INTO %s.products(name,sku_code,visibility,active)VALUES('工厂挂耳','PP-DRIP','public',true) RETURNING id`)
	bom := func(kind string, object, material, rt int64, unit string) (int64, int64) {
		output := "output_product_id"
		if kind == "material" {
			output = "output_material_id"
		}
		b := id("INSERT INTO %s.production_boms(code,name,output_type,"+output+",status)VALUES($1,$1,$2,$3,'active')RETURNING id", "PP-"+kind, kind, object)
		v := id(`INSERT INTO %s.production_bom_versions(bom_id,version_no,status,main_input_material_id,output_qty,output_unit,process_route_id)VALUES($1,'V001','published',$2,1,$3,$4)RETURNING id`, b, material, unit, rt)
		exec(`INSERT INTO %s.production_bom_output_bindings(output_type,output_id,bom_id,bom_version_id,is_default)VALUES($1,$2,$3,$4,true)`, kind, object, b, v)
		return b, v
	}
	_, g := bom("material", powder, 0, grind, "kg")
	exec(`INSERT INTO %s.production_bom_version_items(version_id,material_id,consume_unit,qty_per_unit)VALUES($1,$2,'kg',1)`, g, f.BeanID)
	b, v := bom("product", target, powder, drip, "袋")
	variant := func(n string, grams int64) int64 {
		s := id(`INSERT INTO %s.production_bom_specs(bom_id,code,spec_key,name,inventory_unit)VALUES($1,$2,$2,$2,'袋')RETURNING id`, b, n)
		varID := id(`INSERT INTO %s.production_bom_version_variants(version_id,bom_spec_id,spec_name_snapshot,inventory_unit,process_route_id)VALUES($1,$2,$3,'袋',$4)RETURNING id`, v, s, n,drip)
		exec(`INSERT INTO %s.production_bom_version_items(version_id,variant_id,material_id,consume_unit,qty_per_unit)VALUES($1,$2,$3,'g',$4)`, v, varID, powder, grams)
		return varID
	}
	ten := variant("PP-10", 10)
	twelve := variant("PP-12", 12)
	repo := dbsales.NewRepository(pool, schema)
	req := sales.PurchaseProcessingRequest{CustomerID: f.CustomerID, ProductID: f.ProductID, SpecID: f.BomSpecID, VariantID: f.BomVariantID, TargetVariantID: ten, Purchased: 10, Processed: 2}
	if _, e := repo.QuotePurchaseProcessing(ctx, req); e == nil {
		t.Fatal("disabled service accepted")
	}
	exec(`INSERT INTO %s.customer_fulfillment_settings(customer_id,purchase_processing)VALUES($1,'{"enabled":true,"default_grams":10,"label":"金丝虎"}')`, f.CustomerID)
	exec(`INSERT INTO %s.outsource_templates(id,name,active)VALUES(790,'测试',true)`)
	exec(`INSERT INTO %s.outsource_template_versions(id,template_id,version_no,status)VALUES(791,790,1,'published')`)
	exec(`INSERT INTO %s.outsource_template_rules(version_id,fee_type,name,basis,unit_price,pricing_json)VALUES(791,'processing','制袋','actual_units',1.2,jsonb_build_object('operation_id',$1::bigint,'billing_unit','袋'))`, op)
	exec(`UPDATE %s.customer_portal_profiles SET processing_price_template_id=790 WHERE customer_id=$1`, f.CustomerID)
	q, e := repo.QuotePurchaseProcessing(ctx, req)
	if e != nil || q.Bags != 90 || q.InputGrams != 908 || q.WholeUnits != 8 || q.Fee != 108 || q.TemplateVersionID != 791 || q.Label != "金丝虎" {
		t.Fatalf("quote=%+v err=%v", q, e)
	}
	exec(`CREATE TABLE IF NOT EXISTS %s.order_audit_logs(id bigserial,order_id bigint,actor text,field text,old_value text,new_value text,changed_at timestamptz default now())`)
	source:=id(`INSERT INTO %s.sources(name)VALUES('购豆加工')RETURNING id`)
 typ:=id(`INSERT INTO %s.order_types(name)VALUES('购豆销售')RETURNING id`)
 emp:=id(`INSERT INTO %[1]s.company_employees(name,phone,department_id,active)VALUES('测试员工','PR790',(SELECT id FROM %[1]s.company_departments ORDER BY id LIMIT 1),true)RETURNING id`)
 exec(`UPDATE %s.customers SET responsible_employee_id=$2,default_source_id=$3,default_order_type_id=$4 WHERE id=$1`,f.CustomerID,emp,source,typ)
 price:=61.0
 cmd:=sales.SaveOrderCommand{Actor:"employee:790",LegacyEmployeeFreight:true,DraftEmployeeID:emp,CustomerID:f.CustomerID,OrderDate:time.Now(),DocumentDate:time.Now(),PayStatusID:1,ShipStatusID:1, Items:[]sales.OrderItemCommand{{ProductID:&f.ProductID,Name:"金色山脉",Units:10,BomSpecID:f.BomSpecID,BomVariantID:f.BomVariantID,SalesUnit:"袋",ManualPrice:&price,PurchaseProcessing:&sales.PurchaseProcessingSelection{Processed:2,TargetVariantID:ten,QuoteToken:q.Token}}}}
 saved,err:=repo.SaveOrder(ctx,cmd)
 if err!=nil{t.Fatal("保存购豆加工订单",err)}
 var purchased,whole,planned,physical,grams int64
 var total float64
 var tags string
 err=pool.QueryRow(ctx,fmt.Sprintf(`SELECT a.purchased_units,s.qty,d.processing_planned_units,d.qty,a.input_grams,s.line_total::float8,d.operation_notes_json->0->>'note' FROM %[1]s.order_purchase_processing a JOIN %[1]s.order_items s ON s.id=a.source_item_id JOIN %[1]s.order_items d ON d.id=a.delivery_item_id WHERE a.order_id=$1`,schema),saved.OrderID).Scan(&purchased,&whole,&planned,&physical,&grams,&total,&tags)
 if err!=nil || purchased!=10 || whole!=8 || planned!=90 || physical!=0 || grams!=908 || total!=610 || tags!="金丝虎"{t.Fatalf("保存结果 purchased=%d whole=%d planned=%d physical=%d grams=%d total=%v tags=%q err=%v",purchased,whole,planned,physical,grams,total,tags,err)}
 batch:=id(`INSERT INTO %s.material_batches(batch_code,material_id,material_name,received_g,qty_g,remaining_g,status,quality_status)VALUES('PP-BEAN',$1,'熟豆',908,908,908,'active','pass')RETURNING id`,f.BeanID)
 exec(`INSERT INTO %s.material_batch_locations(material_batch_id,batch_code,material_id,warehouse,qty_g)VALUES($1,'PP-BEAN',$2,'wip',908)`,batch,f.BeanID)
 pr:=prod.NewRepository(pool,schema)
 summary,err:=pr.PlanSummary(ctx,pa.PlanSummaryQuery{CustomerID:f.CustomerID})
 if err!=nil{t.Fatal("排产汇总",err)}
 var key string
 for _,row:=range summary.Rows{if row.ProductID==target&&row.GapInventoryQty==90{key=row.SelectionID;if key==""{key=row.SelectionKey}}}
 if key==""{t.Fatalf("没有90袋挂耳需求: %+v",summary.Rows)}
 plan,err:=pr.CreateProductionPlan(ctx,pa.CreateProductionPlanCommand{CustomerID:f.CustomerID,Operator:"employee:790",Selected:map[string]bool{key:true},RequestID:"purchase-processing-plan"})
 if err!=nil{t.Fatal("创建加工计划",err)}
 if len(plan.Items)!=2{t.Fatalf("两道工序的加工计划 %d %+v",len(plan.Items),plan.Items)}
 for _,item:=range plan.Items{
  if item.OutputMaterialID==powder && item.PlannedG!=908 {t.Errorf("研磨计划投入 %dg",item.PlannedG)}
  exec(`INSERT INTO %[1]s.production_plan_operation_splits(production_plan_id,production_plan_item_id,operation_seq,operation_id,operation,workstation,batch_size_qty,batch_size_unit,standard_minutes,planned_batch_count,planned_qty,planned_qty_g,planned_minutes)SELECT $1,$2,op.seq,op.operation_id,op.operation,'测试工位',$3::numeric,$4,10,1,$3,$5,10 FROM %[1]s.process_route_operations op WHERE op.route_id=$6`,plan.ID,item.ID,item.OutputQty,item.OutputUnit,item.PlannedG,item.ProcessRouteID)
 }
 released,err:=pr.SubmitProductionPlan(ctx,pa.SubmitProductionPlanCommand{ID:plan.ID,Operator:"员工"})
 if err!=nil{t.Fatalf("提交计划 %v; readiness=%+v sources=%+v",err,plan.Readiness,plan.ComponentSources)}
 if len(released.WorkOrders)!=2{t.Fatalf("释放工单 %d",len(released.WorkOrders))}
 req.TargetVariantID = twelve
	q, e = repo.QuotePurchaseProcessing(ctx, req)
	if e != nil || q.Bags != 75 {
		t.Fatalf("12g quote=%+v err=%v", q, e)
	}
	variant("PP-10-ALT", 10)
	req.TargetVariantID = ten
	if _, e = repo.QuotePurchaseProcessing(ctx, req); e == nil {
		t.Fatal("ambiguous route accepted")
	}
	exec(`UPDATE %s.materials SET owner_customer_id=$2 WHERE id=$1`, powder, f.CustomerID)
	if routes, e := repo.FactoryProcessingRoutes(ctx, f.ProductID, 0, 0); e != nil || len(routes) != 0 {
		t.Fatalf("private material exposed: %+v err=%v", routes, e)
	}
}
