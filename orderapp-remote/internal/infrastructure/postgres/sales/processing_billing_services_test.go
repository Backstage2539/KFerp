package sales

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	app "orderapp/internal/application/sales"
	"testing"
)

func verifyLockedServicePrice(t *testing.T, pool *pgxpool.Pool, schema string) {
	t.Helper()
	ctx := context.Background()
	repo := NewRepository(pool, schema)
	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TABLE %[1]s.manufacturing_operations(id bigint PRIMARY KEY,name text,status text);
 INSERT INTO %[1]s.manufacturing_operations VALUES(12,'挂耳','active'),(13,'烘焙','active');
 CREATE TABLE %[1]s.processing_job_requests(id bigint PRIMARY KEY,customer_id bigint,pricing_quote jsonb);
 CREATE TABLE %[1]s.processing_job_request_items(id bigint PRIMARY KEY,request_id bigint,line_no int);
 ALTER TABLE %[1]s.customer_processing_production_demands ADD COLUMN request_id bigint,ADD COLUMN request_item_id bigint;
 UPDATE %[1]s.customer_processing_production_demands SET request_id=5,request_item_id=6 WHERE linked_work_order_id=94;
 INSERT INTO %[1]s.processing_job_request_items VALUES(6,5,1);
 ALTER TABLE %[1]s.job_cards ADD COLUMN operation_id bigint,ADD COLUMN actual_output_qty numeric,ADD COLUMN sequence_no int,ADD COLUMN status text,ADD COLUMN metrics_json jsonb;
 UPDATE %[1]s.job_cards SET operation_id=12,actual_input_qty=1.3,actual_output_qty=12,sequence_no=1,status='completed',metrics_json='{"input_unit":"kg","inventory_unit":"盒"}' WHERE work_order_id=94`, schema)); err != nil {
		t.Fatal(err)
	}
	cmd := app.SaveOutsourceTemplateCommand{Name: "费用专用模板", Actor: "财务", Rules: []app.OutsourceTemplateRuleInput{
		{Name: "挂耳费", FeeType: "processing", Basis: app.BillingBasisActualUnits, ProcessingRulePricing: app.ProcessingRulePricing{OperationID: 12, BillingUnit: "袋", Tiers: []app.ProcessingTier{{MinQuantity: 0, UnitPrice: 1}, {MinQuantity: 100, UnitPrice: .7}}}},
		{Name: "烘焙费", FeeType: "roasting", Basis: app.BillingBasisActualInputKG, ProcessingRulePricing: app.ProcessingRulePricing{OperationID: 13, BillingUnit: "kg", Tiers: []app.ProcessingTier{{MinQuantity: 0, UnitPrice: 20}}}},
	}}
	if err := repo.SaveOutsourceTemplate(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	var version, templateID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT v.id,v.template_id FROM %[1]s.outsource_template_versions v JOIN %[1]s.outsource_templates t ON t.id=v.template_id WHERE t.name=$1", schema), cmd.Name).Scan(&version, &templateID); err != nil {
		t.Fatal(err)
	}
	snap := app.ProcessingQuote{TemplateID: templateID, TemplateVersionID: version, TemplateName: cmd.Name, VersionNo: 1, Items: []app.ProcessingQuoteItem{{LineNo: 1, InventoryUnit: "盒", BagsPerBox: 10, GramsPerUnit: 100, OperationIDs: []int64{12, 13}}}}
	if _, err := pool.Exec(ctx, fmt.Sprintf("INSERT INTO %s.processing_job_requests VALUES(5,19,$1)", schema), snap); err != nil {
		t.Fatal(err)
	}
	// The grinder can be represented by a separate real work order with a
	// request-line snapshot and no duplicate production demand.
	if _, err := pool.Exec(ctx, fmt.Sprintf(`ALTER TABLE %[1]s.work_orders ADD COLUMN sales_spec_snapshot_json jsonb DEFAULT '{}',ADD COLUMN customer_id bigint DEFAULT 0;
    INSERT INTO %[1]s.work_orders(id,work_order_no,product_id,product_name,spec_g,status,running_item_id,completed_at,sales_spec_snapshot_json,customer_id)VALUES(198,'WO-source-child',0,'烘焙中间产出',0,'completed',98,now(),'{"processing_consumer_request_item_id":6}',19);
    INSERT INTO %[1]s.produce_running_items(id,input_g) VALUES(98,1500);
    INSERT INTO %[1]s.job_cards(work_order_id,operation_id,actual_input_qty,actual_output_qty,actual_minutes,sequence_no,status,metrics_json) VALUES(198,13,1.5,1.2,10,1,'completed','{"input_unit":"kg","inventory_unit":"kg"}')`, schema)); err != nil {
		t.Fatal(err)
	}
	child, err := repo.PreviewProcessingBilling(ctx, app.PreviewProcessingBillingCommand{CustomerID: 19, TemplateID: templateID, WorkOrderIDs: []int64{198}})
	if err != nil || child.TotalAmount != 30 || child.TemplateVersionID != version || len(child.Lines) != 1 || child.Lines[0].OperationID != 13 {
		t.Fatalf("independently billed intermediate work order %+v: %v", child, err)
	}
	cmd.Rules[0].Tiers[1].UnitPrice = 9
	if err := repo.SaveOutsourceTemplate(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	list, err := repo.ListProcessingBillingCandidates(ctx, 19)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, row := range list {
		if row.WorkOrderID == 94 {
			found = row.LockedTemplateVersionID == version && row.LockedTemplateLabel != ""
		}
	}
	if !found {
		t.Fatalf("candidate locked version missing: %+v", list)
	}
	preview, err := repo.PreviewProcessingBilling(ctx, app.PreviewProcessingBillingCommand{CustomerID: 19, TemplateID: templateID, WorkOrderIDs: []int64{94}})
	if err != nil || preview.TotalAmount != 84 || preview.TemplateVersionID != version || len(preview.Lines) != 1 || preview.Lines[0].BaseQuantity != 120 || preview.Lines[0].OperationName != "挂耳" {
		t.Fatalf("preview=%+v err=%v", preview, err)
	}
	if _, err := repo.ConfirmProcessingBilling(ctx, app.ConfirmProcessingBillingCommand{CustomerID: 19, TemplateVersionID: version + 1, WorkOrderIDs: []int64{94}, Actor: "财务"}); err == nil {
		t.Fatal("confirmed different version")
	}
	confirmation, err := repo.ConfirmProcessingBilling(ctx, app.ConfirmProcessingBillingCommand{CustomerID: 19, TemplateVersionID: version, WorkOrderIDs: []int64{94}, Actor: "财务"})
	if err != nil {
		t.Fatal(err)
	}
	var unit string
	var threshold float64
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT calculation_json->>'billing_unit',(calculation_json->>'tier_min_quantity')::numeric FROM %s.processing_billing_line_snapshots WHERE billing_run_id=$1", schema), confirmation.BillingRunID).Scan(&unit, &threshold); err != nil || unit != "袋" || threshold != 100 {
		t.Fatalf("unit=%s tier=%v err=%v", unit, threshold, err)
	}
}
