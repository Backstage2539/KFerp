package sales

import (
	"context"
	"fmt"
	app "orderapp/internal/application/sales"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func verifyLockedFactoryMaterialPrice(t *testing.T, pool *pgxpool.Pool, schema string) {
	t.Helper()
	ctx := context.Background()
	repo := NewRepository(pool, schema)
	const workID, customerID = 95, 19
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
 ALTER TABLE %[1]s.materials ADD COLUMN name text NOT NULL DEFAULT '',ADD COLUMN unit text NOT NULL DEFAULT 'kg',ADD COLUMN owner_customer_id bigint NOT NULL DEFAULT 0,ADD COLUMN deprecated_at timestamptz;
 INSERT INTO %[1]s.materials(id,name,owner_customer_id) VALUES(3,'原料3',0),(7,'客供料',19);
 ALTER TABLE %[1]s.customer_processing_material_reservations ADD COLUMN customer_id bigint NOT NULL DEFAULT 19;
 INSERT INTO %[1]s.customer_processing_material_reservations(work_order_id,customer_id,material_id,component_type,material_batch_id,reserved_g,required_g,consumed_g,returned_g,source_owner_type,source_customer_id,status) VALUES
 (95,19,3,'material',41,3000,3000,2750,250,'factory',0,'consumed'),
 (95,19,3,'material',42,2000,2000,2000,0,'factory',0,'consumed'),
 (95,19,3,'material',43,7500,7500,7500,0,'customer',19,'consumed'),
 (95,19,3,'finished_product',0,4000,4000,4000,0,'factory',0,'consumed'),
 (95,20,3,'material',44,8000,8000,8000,0,'factory',0,'consumed'),
 (95,19,3,'material',45,400,400,400,0,'factory',0,'released');
 INSERT INTO %[1]s.produce_running_outputs(running_item_id,product_id,spec_g,finished_units) VALUES(75,505,400,50);
 INSERT INTO %[1]s.processing_job_request_items VALUES(7,8,1);
 UPDATE %[1]s.customer_processing_production_demands SET request_id=8,request_item_id=7 WHERE linked_work_order_id=95`, schema)); err != nil {
		t.Fatal(err)
	}
	for _, option := range mustFactoryOptions(t, ctx, repo) {
		if option.ID == 7 {
			t.Fatalf("customer material returned in factory options: %+v", option)
		}
	}
	cmd := app.SaveOutsourceTemplateCommand{Name: "厂供料协议", Actor: "财务", Rules: []app.OutsourceTemplateRuleInput{
		{Name: "生产加工费", FeeType: "processing", Basis: app.BillingBasisActualUnits, UnitPrice: 0.45},
		{Name: "厂供材料费 · 原料3", FeeType: "material", Basis: app.BillingBasisFactoryMaterialConsumed, ProcessingRulePricing: app.ProcessingRulePricing{MaterialID: 3, BillingUnit: "kg"}, UnitPrice: 18.5},
	}}
	svc := app.NewService(repo)
	bad := cmd
	bad.Rules = append([]app.OutsourceTemplateRuleInput(nil), cmd.Rules...)
	bad.Rules[1].MaterialID = 7
	if err := svc.SaveOutsourceTemplate(ctx, bad); err == nil {
		t.Fatal("customer material accepted in factory-material pricing")
	}
	if err := svc.SaveOutsourceTemplate(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	var version, templateID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT v.id,v.template_id FROM %[1]s.outsource_template_versions v
 JOIN %[1]s.outsource_templates t ON t.id=v.template_id WHERE t.name=$1`, schema), cmd.Name).Scan(&version, &templateID); err != nil {
		t.Fatal(err)
	}
	snapshot := app.ProcessingQuote{TemplateID: templateID, TemplateVersionID: version, TemplateName: cmd.Name, VersionNo: 1, Items: []app.ProcessingQuoteItem{{LineNo: 1, InventoryUnit: "件", GramsPerUnit: 400}}}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.processing_job_requests VALUES(8,19,$1)`, schema), snapshot); err != nil {
		t.Fatal(err)
	}
	cmd.Rules[1].UnitPrice = 35
	if err := svc.SaveOutsourceTemplate(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	preview, err := svc.PreviewProcessingBilling(ctx, app.PreviewProcessingBillingCommand{CustomerID: customerID, TemplateID: templateID, WorkOrderIDs: []int64{workID}})
	if err != nil || preview.TotalAmount != 110.38 || preview.TemplateVersionID != version || len(preview.Lines) != 2 {
		t.Fatalf("preview=%+v err=%v", preview, err)
	}
	got := preview.Lines[1]
	if got.MaterialID != 3 || got.FeeType != "material" || got.BaseQuantity != 4.75 || got.UnitPrice != 18.5 || got.Amount != 87.88 {
		t.Fatalf("negotiated material line=%+v", got)
	}
	confirm := app.ConfirmProcessingBillingCommand{CustomerID: customerID, TemplateVersionID: version, WorkOrderIDs: []int64{workID}, Actor: "财务"}
	booked, err := svc.ConfirmProcessingBilling(ctx, confirm)
	if err != nil || booked.TotalAmount != 110.38 {
		t.Fatalf("confirm=%+v err=%v", booked, err)
	}
	reused, err := svc.ConfirmProcessingBilling(ctx, confirm)
	if err != nil || !reused.Reused || reused.BillingRunID != booked.BillingRunID {
		t.Fatalf("retry=%+v err=%v", reused, err)
	}
	var materialID int64
	var quantity, rate, amount float64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT (calculation_json->>'material_id')::bigint,base_quantity::float8,unit_price::float8,amount::float8
 FROM %s.processing_billing_line_snapshots WHERE billing_run_id=$1 AND fee_type='material'`, schema), booked.BillingRunID).Scan(&materialID, &quantity, &rate, &amount); err != nil || materialID != 3 || quantity != 4.75 || rate != 18.5 || amount != 87.88 {
		t.Fatalf("frozen material id=%d quantity=%v rate=%v amount=%v err=%v", materialID, quantity, rate, amount, err)
	}
}

func mustFactoryOptions(t *testing.T, ctx context.Context, repo Repository) []app.ProcessingMaterialOption {
	t.Helper()
	options, err := repo.ListProcessingFactoryMaterialOptions(ctx)
	if err != nil || len(options) != 2 {
		t.Fatalf("factory options=%+v err=%v", options, err)
	}
	return options
}
