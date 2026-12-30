package sales

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/sales"
)

func TestProcessingRepriceFrozenBatchManualAndConfirmation(t *testing.T) {
	ctx := context.Background()
	pool, s, locked := dynamicProcessingBillingFixture(t)
	repo := NewRepository(pool, s)
	exec := func(stmt string) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(stmt, s)); err != nil {
			t.Fatal(err)
		}
	}
	exec(`ALTER TABLE %[1]s.processing_job_requests ADD COLUMN request_no text DEFAULT 'PJ-1', ADD COLUMN status text DEFAULT 'completed', ADD COLUMN created_at timestamptz DEFAULT now(), ADD COLUMN replaced_by_request_id bigint DEFAULT 0, ADD COLUMN dynamic_parent_id bigint DEFAULT 0`)
	pending := func() UnbilledProcessingItem {
		t.Helper()
		tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		items, err := repo.UnbilledProcessingWork(ctx, tx, 19, "", "")
		if err != nil || len(items) != 1 {
			t.Fatalf("pending: %+v %v", items, err)
		}
		return items[0]
	}
	regular := func() app.ProcessingBillingPreview {
		t.Helper()
		p, err := repo.PreviewProcessingBilling(ctx, app.PreviewProcessingBillingCommand{CustomerID: 19, TemplateID: locked.ID, WorkOrderIDs: []int64{100}})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	svc := app.NewService(repo)
	original := regular()
	if original.TotalAmount != 81.75 || original.Updated || original.PreviewHash == "" {
		t.Fatalf("invalid original %+v", original)
	}
	cmd := app.RepriceProcessingCommand{CustomerID: 19, WorkOrderID: 100, Actor: "tester", Mode: "latest", Reason: "重新议价"}
	for _, bad := range []app.RepriceProcessingCommand{{CustomerID: 20, WorkOrderID: 100, Mode: "latest"}, {CustomerID: 19, WorkOrderID: 101, Mode: "latest"}} {
		if _, err := svc.RepriceProcessing(ctx, bad, false); err == nil {
			t.Fatalf("accepted mismatched work: %+v", bad)
		}
	}
	p, err := svc.RepriceProcessing(ctx, cmd, false)
	// At 9 actual boxes we must still use the >=10 tier on the original order. 5.5 × 20 + 3.5 × 2 + .6 × 5 + .75 × 15.
	if err != nil || p.TotalAmount != 131.25 || p.TemplateVersionID == locked.CurrentVersionID || p.PreviewHash == "" {
		t.Fatalf("new frozen parent tiers: %+v %v", p, err)
	}
	if w := pending(); w.Updated || w.VersionID != locked.CurrentVersionID || w.TemplateID != locked.ID || w.ProductQuantity != 9 || w.ProductUnit != "盒" {
		t.Fatalf("preview mutated ledger %+v", w)
	}
	cmd.PreviewHash = p.PreviewHash
	saved, err := svc.RepriceProcessing(ctx, cmd, true)
	if err != nil || !saved.Updated || saved.TotalAmount != p.TotalAmount {
		t.Fatalf("save latest: %+v %v", saved, err)
	}
	if _, err = svc.RepriceProcessing(ctx, cmd, true); err == nil {
		t.Fatal("accepted replayed edit")
	}
	latest := regular()
	if latest.TotalAmount != p.TotalAmount || !latest.Updated || latest.TemplateVersionID != p.TemplateVersionID {
		t.Fatalf("latest not applied to bill: %+v", latest)
	}
	if w := pending(); !w.Updated || w.VersionID != latest.TemplateVersionID || len(w.Lines) != 4 {
		t.Fatalf("saved version not in ledger %+v", w)
	}
	cmd.Mode = "manual"
	cmd.PreviewHash = ""
	base, err := svc.RepriceProcessing(ctx, cmd, false)
	if err != nil {
		t.Fatal(err)
	}
	cmd.PreviewHash = base.PreviewHash
	cents := int64(324)
	cmd.Lines = []app.ProcessingRepriceLine{{RuleID: 99999999, AmountCents: &cents}}
	if _, err = svc.RepriceProcessing(ctx, cmd, true); err == nil {
		t.Fatal("accepted invented rule")
	}
	first := base.Lines[0]
	cmd.Lines[0].RuleID = first.RuleID
	manual, err := svc.RepriceProcessing(ctx, cmd, true)
	if err != nil || manual.TotalAmount != roundProcessingBillingMoney(latest.TotalAmount-first.Amount+3.24) {
		t.Fatalf("manual %+v: %v", manual, err)
	}
	if w := pending(); w.Lines[0].Amount != 3.24 || !w.Lines[0].Manual {
		t.Fatalf("manual amount not projected %+v", w)
	}
	bill := app.ConfirmProcessingBillingCommand{CustomerID: 19, TemplateVersionID: p.TemplateVersionID, WorkOrderIDs: []int64{100}, Actor: "tester"}
	for _, v := range []string{latest.PreviewHash, "", "fabricated"} {
		bill.PreviewHash = v
		if _, err = repo.ConfirmProcessingBilling(ctx, bill); err == nil {
			t.Fatalf("accepted stale confirmation %q", v)
		}
	}
	final := regular()
	bill.PreviewHash = final.PreviewHash
	confirmed, err := repo.ConfirmProcessingBilling(ctx, bill)
	if err != nil || confirmed.TotalAmount != manual.TotalAmount {
		t.Fatalf("confirmation %+v %v", confirmed, err)
	}
	if _, err = svc.RepriceProcessing(ctx, cmd, false); err == nil {
		t.Fatal("edited issued work")
	}
	var source, count int64
	var amt float64
	if err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT (pricing_quote->>'template_version_id')::bigint,(SELECT count(*) FROM %[1]s.audit_logs WHERE action='reprice' AND actor='tester'),(SELECT sum(amount)::float8 FROM %[1]s.processing_billing_line_snapshots) FROM %[1]s.processing_job_requests WHERE id=51`, s)).Scan(&source, &count, &amt); err != nil || source != locked.CurrentVersionID || count != 2 || amt != final.TotalAmount {
		t.Fatalf("original=%d audits=%d amount=%v err=%v", source, count, amt, err)
	}
}

func TestProcessingRepricePurchaseTiersAndOwnership(t *testing.T) {
	ctx := context.Background()
	pool, s, locked := dynamicProcessingBillingFixture(t)
	repo := NewRepository(pool, s)
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
 CREATE TABLE %[1]s.orders(id bigint,customer_id bigint,is_void bool,order_no text);
 INSERT INTO %[1]s.orders VALUES (550,19,false,'SO-550');
 CREATE TABLE %[1]s.order_purchase_processing(source_item_id bigint,customer_id bigint,order_id bigint,quote jsonb);
 CREATE TABLE %[1]s.order_purchase_processing_jobs(source_item_id bigint,work_order_id bigint,completed bool,qualified_units bigint);
 ALTER TABLE %[1]s.stock_entry_items ADD COLUMN material_id bigint;
 INSERT INTO %[1]s.work_orders(id,work_order_no,product_id,product_name,status,completed_at,customer_id) VALUES
  (121,'WP1',80,'挂耳','completed',now(),19),(122,'WP2',80,'挂耳','completed',now(),20);
 UPDATE %[1]s.work_orders SET spec_g=10 WHERE id IN (121,122); INSERT INTO %[1]s.order_purchase_processing_jobs VALUES(501,121,true,88),(501,122,true,88);
 `, s)); err != nil {
		t.Fatal(err)
	}
	q := app.PurchaseProcessingQuote{TemplateID: locked.ID, TemplateVersionID: locked.CurrentVersionID, Route: app.PurchaseProcessingRoute{ProductID: 80, SpecID: 81, DripGrams: 10, DripOperationID: 10}, PurchaseProcessingEstimate: app.PurchaseProcessingEstimate{Bags: 100}}
	if _, err := pool.Exec(ctx, fmt.Sprintf("INSERT INTO %s.order_purchase_processing VALUES(501,19,550,$1)", s), q); err != nil {
		t.Fatal(err)
	}
	cmd := app.RepriceProcessingCommand{WorkOrderID: 121, CustomerID: 19, Reason: "议价", Mode: "latest", Actor: "tester"}
	p, err := repo.RepriceProcessing(ctx, cmd, false)
	if err != nil {
		t.Fatal(err)
	}
	cmd.PreviewHash = p.PreviewHash
	if err = app.NewService(repo).SaveOutsourceTemplate(ctx, app.SaveOutsourceTemplateCommand{Name: locked.Name, Actor: "财务", Rules: []app.OutsourceTemplateRuleInput{{Name: "制袋", FeeType: "processing", Basis: "actual_units", ProcessingRulePricing: app.ProcessingRulePricing{DynamicProcessing: true, OperationID: 10, BillingUnit: "袋", Tiers: []app.ProcessingTier{{MinQuantity: 0, UnitPrice: 1.4}, {MinQuantity: 100, UnitPrice: 1.1}}}}}}); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.RepriceProcessing(ctx, cmd, true); err == nil {
		t.Fatal("saved superseded template version")
	}
	p, err = repo.RepriceProcessing(ctx, cmd, false)
	if err != nil || p.TotalAmount != 96.8 {
		t.Fatalf("purchase order tier 100 × actual 88: %+v, %v", p, err)
	}
	cmd.PreviewHash = p.PreviewHash
	if _, err = repo.RepriceProcessing(ctx, cmd, true); err != nil {
		t.Fatal(err)
	}
	candidates, err := repo.ListProcessingBillingCandidates(ctx, 19)
	if err != nil {
		t.Fatal(err)
	}
	for _, candidate := range candidates {
		if candidate.WorkOrderID == 121 && candidate.LockedTemplateVersionID != p.TemplateVersionID {
			t.Fatalf("old candidate version %+v", candidate)
		}
	}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	items, err := repo.UnbilledPurchaseProcessingWork(ctx, tx, 19, locked.CurrentVersionID, []int64{121})
	if err != nil || len(items) != 1 || !items[0].Updated || items[0].ProductQuantity != 88 || items[0].ProductUnit != "袋" || len(items[0].Lines) != 1 || items[0].Lines[0].Amount != 96.8 {
		t.Fatalf("purchase item %+v %v", items, err)
	}
	_ = tx.Rollback(ctx)
	cmd.WorkOrderID = 122
	if _, err = repo.RepriceProcessing(ctx, cmd, false); err == nil {
		t.Fatal("purchase linked to a different customer's work")
	}
	if _, err = pool.Exec(ctx, fmt.Sprintf("UPDATE %s.orders SET is_void=true", s)); err != nil {
		t.Fatal(err)
	}
	cmd.WorkOrderID = 121
	if _, err = repo.RepriceProcessing(ctx, cmd, false); err == nil {
		t.Fatal("repriced void purchase")
	}
}

func TestProcessingRepriceSelectsOrderedTiersBeforeActualUsage(t *testing.T) {
	ctx := context.Background()
	pool, s, locked := dynamicProcessingBillingFixture(t)
	repo := NewRepository(pool, s)
	cmd := app.SaveOutsourceTemplateCommand{Name: locked.Name, Actor: "财务"}
	for _, rule := range locked.Rules {
		if rule.OperationID == 40 {
			rule.Tiers = []app.ProcessingTier{{MinQuantity: 0, UnitPrice: 15}, {MinQuantity: .82, UnitPrice: 10}}
		}
		cmd.Rules = append(cmd.Rules, app.OutsourceTemplateRuleInput{ProcessingRulePricing: rule.ProcessingRulePricing, FeeType: rule.FeeType, Name: rule.Name, Basis: rule.Basis, UnitPrice: rule.UnitPrice})
	}
	if err := repo.SaveOutsourceTemplate(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	p, err := repo.RepriceProcessing(ctx, app.RepriceProcessingCommand{WorkOrderID: 100, CustomerID: 19, Mode: "latest"}, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range p.Lines {
		if line.OperationID == 40 {
			// The order anticipated 0.8125 kg. Actual inputs are 0.75 kg.
			if line.Amount != 11.25 || line.UnitPrice != 15 || line.BaseQuantity != .75 {
				t.Fatalf("priced at actual instead of ordered quantity: %+v", line)
			}
			return
		}
	}
	t.Fatal("missing roast charge")
}

func TestProcessingRepriceMultipleBillsAndRepeatedManual(t *testing.T) {
	ctx := context.Background()
	pool, s := processingBillingFixture(t)
	repo := NewRepository(pool, s)
	exec := func(stmt string) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(stmt, s)); err != nil {
			t.Fatal(err)
		}
	}
	cmd := app.SaveOutsourceTemplateCommand{Name: "普通价", Actor: "tester", Rules: []app.OutsourceTemplateRuleInput{
		{Name: "固定费用", FeeType: "labor", Basis: "fixed_per_work_order", UnitPrice: 15},
		{Name: "烘焙", FeeType: "roasting", Basis: "actual_input_kg", UnitPrice: 10},
	}}
	if err := repo.SaveOutsourceTemplate(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	exec(`CREATE TABLE %[1]s.processing_job_requests(id bigint primary key, customer_id bigint, pricing_quote jsonb,status text default 'completed');
 ALTER TABLE %[1]s.customer_processing_production_demands ADD COLUMN request_id bigint;
 INSERT INTO %[1]s.customers VALUES (19,'多工单');
 INSERT INTO %[1]s.processing_job_requests(id,customer_id,pricing_quote)
 SELECT x.id,19,CASE WHEN x.id<>303 THEN jsonb_build_object('template_version_id',v.id) END FROM generate_series(301,304) x(id) CROSS JOIN %[1]s.outsource_template_versions v;
 INSERT INTO %[1]s.work_orders(id,work_order_no,product_id,product_name,running_item_id,status,completed_at)
 SELECT id,'WO-'||id,31,'成品',id,'completed',now() FROM %[1]s.processing_job_requests;
 INSERT INTO %[1]s.customer_processing_production_demands(customer_id,request_no,linked_work_order_id,request_id)
 SELECT customer_id,'PJ-'||id,id,id FROM %[1]s.processing_job_requests;
 INSERT INTO %[1]s.produce_running_items SELECT id,1000 FROM %[1]s.processing_job_requests;`)
	edit := app.RepriceProcessingCommand{CustomerID: 19, WorkOrderID: 301, Mode: "manual", Reason: "优惠", Actor: "tester"}
	for _, cents := range []int64{1100, 700} {
		edit.Lines = nil
		p, err := repo.RepriceProcessing(ctx, edit, false)
		if err != nil || len(p.Lines) != 2 {
			t.Fatal(p, err)
		}
		edit.PreviewHash = p.PreviewHash
		edit.Lines = []app.ProcessingRepriceLine{{RuleID: p.Lines[0].RuleID, AmountCents: &cents}}
		saved, err := repo.RepriceProcessing(ctx, edit, true)
		if err != nil || saved.Lines[0].CalculatedAmount != 15 || saved.Lines[0].Amount != float64(cents)/100 || saved.Lines[0].UnitPrice != 15 {
			t.Fatal(saved, err)
		}
	}
	cmd.Rules = cmd.Rules[:1]
	if err := repo.SaveOutsourceTemplate(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE %[1]s.processing_job_requests SET pricing_quote=jsonb_build_object('template_version_id',(SELECT MAX(id) FROM %[1]s.outsource_template_versions)) WHERE id=304`)
	edit.Mode = "latest"
	edit.Lines = nil
	if _, err := repo.RepriceProcessing(ctx, edit, false); err == nil {
		t.Error("lost the roasting fee silently")
	}
	preview := func(ids ...int64) (app.ProcessingBillingPreview, error) {
		return repo.PreviewProcessingBilling(ctx, app.PreviewProcessingBillingCommand{CustomerID: 19, TemplateID: 1, WorkOrderIDs: ids})
	}
	for _, id := range []int64{303, 304} {
		if _, err := preview(id, 301); err == nil {
			t.Fatalf("mixed versions accepted for %d", id)
		}
		if _, err := preview(302, id); err == nil {
			t.Fatalf("original versions mixed for %d", id)
		}
	}
	forward, err := preview(301, 302)
	if err != nil || forward.TotalAmount != 42 || forward.Lines[0].CalculatedAmount != 15 {
		t.Fatal(forward, err)
	}
	reversed, err := preview(302, 301)
	if err != nil || reversed.PreviewHash != forward.PreviewHash {
		t.Fatal("unstable multiple-work preview", err)
	}
	bill, err := repo.ConfirmProcessingBilling(ctx, app.ConfirmProcessingBillingCommand{CustomerID: 19, TemplateVersionID: forward.TemplateVersionID, WorkOrderIDs: []int64{302, 301}, PreviewHash: reversed.PreviewHash, Actor: "tester"})
	if err != nil || bill.TotalAmount != 42 {
		t.Fatal(bill, err)
	}
}

func TestProcessingRepriceUnpricedLegacyExplicitSelection(t *testing.T) {
	ctx := context.Background()
	pool, s := processingBillingFixture(t)
	repo := NewRepository(pool, s)
	for _, name := range []string{"老客价", "另一模板"} {
		if err := repo.SaveOutsourceTemplate(ctx, app.SaveOutsourceTemplateCommand{Name: name, Actor: "tester", Rules: []app.OutsourceTemplateRuleInput{{FeeType: "roasting", Name: "烘焙", Basis: "actual_input_kg", UnitPrice: 10}}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TABLE %[1]s.processing_job_requests(id bigint primary key, customer_id bigint,pricing_quote jsonb);
 ALTER TABLE %[1]s.customer_processing_production_demands ADD COLUMN request_id bigint;
 INSERT INTO %[1]s.customers VALUES(19,'老客户');
 INSERT INTO %[1]s.processing_job_requests VALUES(901,19,NULL),(902,19,NULL),(903,19,'{"template_version_id":1}');
 INSERT INTO %[1]s.work_orders(id,work_order_no,product_id,product_name,running_item_id,status,completed_at)
 SELECT id,'WO-'||id,31,'成品',id,'completed',now() FROM %[1]s.processing_job_requests;
 INSERT INTO %[1]s.customer_processing_production_demands(customer_id,request_no,linked_work_order_id,request_id)
 SELECT customer_id,'PJ-'||id,id,id FROM %[1]s.processing_job_requests;
 INSERT INTO %[1]s.produce_running_items SELECT id,1000 FROM %[1]s.processing_job_requests;
 INSERT INTO %[1]s.production_logs(running_item_id,input_g,finished_total_g) VALUES(901,900,750),(903,900,750);`, s)); err != nil {
		t.Fatal(err)
	}
	cmd := app.RepriceProcessingCommand{CustomerID: 19, WorkOrderID: 901, Mode: "manual", Reason: "核对旧单", Actor: "tester"}
	if _, err := repo.RepriceProcessing(ctx, cmd, false); err == nil {
		t.Fatal("selected a template automatically")
	}
	cmd.TemplateID = 1
	p, err := repo.RepriceProcessing(ctx, cmd, false)
	if err != nil || p.TotalAmount != 9 {
		t.Fatalf("selected template: %+v, %v", p, err)
	}
	cents := int64(525)
	cmd.Lines = []app.ProcessingRepriceLine{{RuleID: p.Lines[0].RuleID, AmountCents: &cents}}
	cmd.PreviewHash = p.PreviewHash
	cmd.TemplateID = 2
	if _, err = repo.RepriceProcessing(ctx, cmd, true); err == nil {
		t.Fatal("changed the preview's template")
	}
	cmd.TemplateID = 1
	saved, err := repo.RepriceProcessing(ctx, cmd, true)
	if err != nil || saved.TotalAmount != 5.25 {
		t.Fatal(saved, err)
	}
	p, err = repo.PreviewProcessingBilling(ctx, app.PreviewProcessingBillingCommand{CustomerID: 19, TemplateID: 2, WorkOrderIDs: []int64{901}})
	if err != nil || p.TemplateID != 1 || p.TotalAmount != 5.25 || !p.Updated {
		t.Fatal(p, err)
	}
	cmd.TemplateID = 2
	cmd.Lines = nil
	for _, id := range []int64{901, 902, 903} {
		cmd.WorkOrderID = id
		if _, err = repo.RepriceProcessing(ctx, cmd, false); err == nil {
			t.Fatalf("changed existing template or accepted missing actuals for %d", id)
		}
	}
	cmd.TemplateID = 0
	cmd.WorkOrderID = 901
	if p, err = repo.RepriceProcessing(ctx, cmd, false); err != nil || p.TotalAmount != 5.25 {
		t.Fatal(p, err)
	}
	confirmed, err := repo.ConfirmProcessingBilling(ctx, app.ConfirmProcessingBillingCommand{CustomerID: 19, TemplateVersionID: saved.TemplateVersionID, WorkOrderIDs: []int64{901}, PreviewHash: saved.PreviewHash, Actor: "tester"})
	if err != nil || confirmed.TotalAmount != 5.25 {
		t.Fatal(confirmed, err)
	}
}

func TestUnpricedLegacyDirectBillingRequiresOnlyChargeActuals(t *testing.T) {
	ctx := context.Background()
	pool, s := processingBillingFixture(t)
	repo := NewRepository(pool, s)
	for _, basis := range []string{app.BillingBasisActualInputKG, app.BillingBasisActualOutputKG, app.BillingBasisFixedPerWorkOrder} {
		err := repo.SaveOutsourceTemplate(ctx, app.SaveOutsourceTemplateCommand{Name: basis, Actor: "tester", Rules: []app.OutsourceTemplateRuleInput{{FeeType: "processing", Name: basis, Basis: basis, UnitPrice: 10}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
 INSERT INTO %[1]s.customers VALUES(19,'历史客户');
 INSERT INTO %[1]s.work_orders(id,work_order_no,product_id,product_name,running_item_id,status,completed_at)
 SELECT id,'WO-'||id,31,'成品',id,'completed',now() FROM generate_series(501,508) w(id);
 INSERT INTO %[1]s.customer_processing_production_demands(customer_id,request_no,linked_work_order_id)
 SELECT 19,'PJ-'||id,id FROM %[1]s.work_orders;
 INSERT INTO %[1]s.produce_running_items SELECT id,2000 FROM %[1]s.work_orders;
 INSERT INTO %[1]s.production_logs(running_item_id,input_g,finished_total_g) VALUES(502,0,1100);
 ALTER TABLE %[1]s.job_cards ADD COLUMN metrics_json jsonb, ADD COLUMN status text, ADD COLUMN sequence_no integer;
 INSERT INTO %[1]s.job_cards(work_order_id,actual_input_qty,status,sequence_no,metrics_json) VALUES
 (503,900,'completed',1,'{"input_unit":"g"}'),
 (505,1.5,'completed',1,'{"input_unit":"kg"}'),
 (506,1.5,'completed',1,'{"input_unit":"kg"}'),(506,500,'completed',1,'{"input_unit":"克"}'),
 (506,2300,'completed',2,'{"input_unit":"g"}'),(506,3000,'pending',1,'{"input_unit":"g"}'),
 (507,1.5,'completed',1,'{}'),(508,1.5,'completed',1,'{"input_unit":"kg"}'),(508,2,'completed',1,'{"input_unit":"袋"}');
 `, s)); err != nil {
		t.Fatal(err)
	}
	preview := func(id, version int64) (app.ProcessingBillingPreview, error) {
		return repo.PreviewProcessingBilling(ctx, app.PreviewProcessingBillingCommand{CustomerID: 19, TemplateVersionID: version, WorkOrderIDs: []int64{id}})
	}
	confirm := func(id, version int64, hash string) (app.ProcessingBillingConfirmation, error) {
		return repo.ConfirmProcessingBilling(ctx, app.ConfirmProcessingBillingCommand{CustomerID: 19, TemplateVersionID: version, WorkOrderIDs: []int64{id}, PreviewHash: hash, Actor: "tester"})
	}
	for _, id := range []int64{501, 502, 507, 508} {
		if p, err := preview(id, 1); err == nil {
			t.Errorf("unverified input reached direct preview for %d: %.2f", id, p.TotalAmount)
		}
	}
	for _, id := range []int64{505, 507, 508} {
		p, err := repo.RepriceProcessing(ctx, app.RepriceProcessingCommand{CustomerID: 19, WorkOrderID: id, Mode: "manual", TemplateID: 1, Actor: "tester"}, false)
		if id == 505 && (err != nil || p.TotalAmount != 15) || id != 505 && err == nil {
			t.Errorf("manual pricing with card input id=%d total=%.2f err=%v", id, p.TotalAmount, err)
		}
	}
	if b, err := confirm(501, 1, ""); err == nil {
		t.Errorf("planned input reached direct confirmation: %.2f", b.TotalAmount)
	}
	var count int
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT count(*) FROM %s.processing_billing_runs", s)).Scan(&count); err != nil || count != 0 {
		t.Errorf("unexpected invoices %d: %v", count, err)
	}
	for _, tc := range []struct {
		id, version int64
		amount      float64
	}{{502, 2, 11}, {503, 1, 9}, {504, 3, 10}, {505, 1, 15}, {506, 1, 20}} {
		p, err := preview(tc.id, tc.version)
		if err != nil || p.TotalAmount != tc.amount {
			t.Fatalf("valid legacy basis id=%d total=%.2f err=%v", tc.id, p.TotalAmount, err)
		}
		b, err := confirm(tc.id, tc.version, p.PreviewHash)
		if err != nil || b.TotalAmount != tc.amount {
			t.Fatalf("valid direct confirmation id=%d total=%.2f err=%v", tc.id, b.TotalAmount, err)
		}
	}
}

func TestProcessingRepriceRechecksApplicationAfterPreview(t *testing.T) {
	ctx := context.Background()
	pool, s, locked := dynamicProcessingBillingFixture(t)
	repo := NewRepository(pool, s)
	exec := func(stmt string) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(stmt, s)); err != nil {
			t.Fatal(err)
		}
	}
	exec(`ALTER TABLE %[1]s.processing_job_requests ADD COLUMN status text DEFAULT 'completed', ADD COLUMN dynamic_parent_id bigint DEFAULT 0,ADD COLUMN replaced_by_request_id bigint DEFAULT 0;
 INSERT INTO %[1]s.processing_job_requests(id,customer_id) VALUES(50,19),(52,20);
 UPDATE %[1]s.processing_job_requests SET dynamic_parent_id=50 WHERE id=51;`)
	cmd := app.PreviewProcessingBillingCommand{CustomerID: 19, TemplateID: locked.ID, WorkOrderIDs: []int64{100}}
	p, err := repo.PreviewProcessingBilling(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	edit := app.RepriceProcessingCommand{CustomerID: 19, WorkOrderID: 100, Mode: "latest", Reason: "更新", Actor: "tester"}
	changed, err := repo.RepriceProcessing(ctx, edit, false)
	if err != nil {
		t.Fatal(err)
	}
	edit.PreviewHash = changed.PreviewHash
	bill := app.ConfirmProcessingBillingCommand{CustomerID: 19, TemplateVersionID: p.TemplateVersionID, WorkOrderIDs: []int64{100}, PreviewHash: p.PreviewHash, Actor: "tester"}
	for _, change := range []string{"status='cancelled' WHERE id=51", "status='cancelled' WHERE id=50", "replaced_by_request_id=53 WHERE id=51", "replaced_by_request_id=53 WHERE id=50", "dynamic_parent_id=52 WHERE id=51", "dynamic_parent_id=99 WHERE id=51", "customer_id=20 WHERE id=51"} {
		exec(`UPDATE %[1]s.processing_job_requests SET status='completed',customer_id=19,replaced_by_request_id=0,dynamic_parent_id=CASE WHEN id=51 THEN 50 ELSE 0 END WHERE id IN (50,51);
    UPDATE %[1]s.processing_job_requests SET ` + change)
		if candidates, err := repo.ListProcessingBillingCandidates(ctx, 19); err != nil || len(candidates) != 0 {
			t.Errorf("obsolete work was offered for billing after %s: %v err=%v", change, candidates, err)
		}
		if _, err = repo.PreviewProcessingBilling(ctx, cmd); err == nil {
			t.Errorf("stale preview accepted after %s", change)
		}
		if _, err = repo.ConfirmProcessingBilling(ctx, bill); err == nil {
			t.Errorf("stale confirm accepted after %s", change)
		}
		if _, err = repo.RepriceProcessing(ctx, edit, true); err == nil {
			t.Errorf("stale edit accepted after %s", change)
		}
	}
	var n int
	if err = pool.QueryRow(ctx, fmt.Sprintf("SELECT (SELECT count(*) FROM %[1]s.processing_billing_runs)+(SELECT count(*) FROM %[1]s.processing_billing_overrides)", s)).Scan(&n); err != nil || n > 0 {
		t.Fatalf("writes despite obsolete requests: %d err=%v", n, err)
	}
}
