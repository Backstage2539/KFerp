package customerfulfillment

import (
	"context"
	"fmt"
	"strings"
	"testing"

	app "orderapp/internal/application/customerfulfillment"
)

func seedMergeIssuedBills(t *testing.T) *Repository {
	t.Helper()
	ctx := context.Background()
	pool, schema := newMiniDirectShipTestDB(t)
	repo := NewRepository(pool, schema)
	_, err := pool.Exec(ctx, fmt.Sprintf(`
INSERT INTO %[1]s.customers(id,name) VALUES(840,'测试甲'),(841,'测试乙');
INSERT INTO %[1]s.customer_service_capabilities(customer_id,capability_code,enabled) VALUES(840,'settlement',true);
INSERT INTO %[1]s.orders(id,order_no,customer_id,order_date,grand_total,resolution_credit_cents) VALUES
 (360,'SO-CREDIT',840,'2026-12-09',1032,103200),
 (361,'SO-NEW',840,'2026-12-14',1032,0);
UPDATE %[1]s.orders SET pay_status_id=(SELECT id FROM %[1]s.pay_statuses WHERE name='未付款' LIMIT 1);
INSERT INTO %[1]s.customer_settlement_batches(id,customer_id,settlement_no,status,total_amount,processing_billing_run_id) VALUES
 (701,840,'CB-OLD','confirmed',2236.10,0),
 (702,840,'CB-NEW','confirmed',1032,0),
 (703,840,'CB-PAID','paid',110.10,0),
 (704,841,'CB-OTHER','confirmed',112,0),
 (705,840,'CB-PROCESSING','confirmed',113,101),
 (706,840,'CB-DRAFT','draft',114,0),
 (707,840,'CB-THIRD','confirmed',176.10,0),
 (708,840,'CB-NO-DUE','confirmed',0,0);
UPDATE %[1]s.customer_settlement_batches SET period_from='2026-11-12',period_to='2026-12-14',confirmed_at=now();
INSERT INTO %[1]s.customer_fee_items(id,customer_id,source_type,source_id,fee_type,amount,occurred_at,status,settlement_batch_id) VALUES
 (111,840,'manual',11,'direct_ship_service',1204.10,'2026-12-09','settled',701),
 (112,840,'manual',12,'direct_ship_service',110.10,'2026-11-09','settled',703),
 (113,840,'manual',13,'direct_ship_service',176.10,'2026-12-14','settled',707);
INSERT INTO %[1]s.customer_settlement_lines(id,customer_id,settlement_batch_id,charge_type,source_type,source_id,occurred_at,receivable_cents,amount_cents,due_cents,settlement_status) VALUES
 (801,840,701,'order_goods','order',360,'2026-12-09',103200,103200,103200,'confirmed'),
 (802,840,701,'direct_ship_service','customer_fee_item',111,'2026-12-09',120410,120410,120410,'confirmed'),
 (803,840,702,'order_goods','order',361,'2026-12-14',103200,103200,103200,'confirmed'),
 (805,840,707,'direct_ship_service','customer_fee_item',113,'2026-12-14',17610,17610,17610,'confirmed'),
 (804,840,703,'direct_ship_service','customer_fee_item',112,'2026-11-09',11010,11010,11010,'confirmed');
INSERT INTO %[1]s.order_resolution_requests(id,order_id,idempotency_key,status,applied,request_hash,command_json,plan_json,actor)
 VALUES(901,360,'merge-credit','completed',true,'test','{}','{}','test');
INSERT INTO %[1]s.order_resolution_billing_adjustments(request_id,line_id,credit_cents,posting_date,actor)
 VALUES(901,801,103200,'2026-12-30','test');
`, schema))
	if err != nil {
		t.Fatal(err)
	}
	return repo
}

func TestReadIssuedBillsConsistentSelection(t *testing.T) {
	ctx := context.Background()
	repo := seedMergeIssuedBills(t)
	// Expose the batches only to a repeatable, read-only transaction. This
	// catches regressions to single-bill reads outside the shared snapshot.
	_, err := repo.pool.Exec(ctx, fmt.Sprintf(`
ALTER TABLE %[1]s.customer_settlement_batches RENAME TO merge_test_batches;
CREATE VIEW %[1]s.customer_settlement_batches AS SELECT * FROM %[1]s.merge_test_batches
 WHERE current_setting('transaction_read_only')='on' AND current_setting('transaction_isolation')='repeatable read';
`, repo.schema))
	if err != nil {
		t.Fatal(err)
	}

	bills, err := repo.ReadIssuedBills(ctx, 840, []int64{702, 701})
	if err != nil || len(bills) != 2 {
		t.Fatalf("selected %d bills: %v", len(bills), err)
	}
	if b := bills[0]; b.BatchID != 702 || b.DueAmountCents != 103200 || len(b.Lines) != 1 || b.Lines[0].ID != 803 {
		t.Fatalf("lost the selected order or its line: %+v", b)
	}
	if b := bills[1]; b.BatchID != 701 || b.TotalAmountCents != 223610 || b.AdjustmentCents != 103200 || b.DueAmountCents != 120410 || len(b.Lines) != 2 {
		t.Fatalf("incorrect credit or snapshot: %+v", b)
	}
	for _, badID := range []int64{703, 704, 705, 706, 708, 999} {
		if partial, err := repo.ReadIssuedBills(ctx, 840, []int64{701, badID}); err == nil || len(partial) != 0 {
			t.Errorf("invalid batch %d returned %d bills, err %v", badID, len(partial), err)
		}
	}
}

func previewIssuedBillMerge(t *testing.T, svc *app.Service, key string, ids ...int64) app.MergeIssuedBillsCommand {
	t.Helper()
	preview, err := svc.PreviewBillMerge(context.Background(), 840, ids)
	if err != nil || preview.MergeVersion == "" || preview.BatchID != 0 || preview.Status != "merge_preview" {
		t.Fatalf("preview %v: status=%s id=%d err=%v", ids, preview.Status, preview.BatchID, err)
	}
	return app.MergeIssuedBillsCommand{CustomerID: 840, BillIDs: ids, MergeVersion: preview.MergeVersion, IdempotencyKey: key, Actor: "test"}
}

func mergeTestPayment(b app.BillingBill, action, key string) app.BillingPaymentCommand {
	cmd := app.BillingPaymentCommand{
		CustomerID: 840, BatchID: b.BatchID, Action: action, Actor: "test", IdempotencyKey: key,
		ExpectedDueAmountCents: &b.DueAmountCents, ExpectedPaymentRevision: &b.PaymentRevision,
	}
	if action == "pay" {
		cmd.ReceiptDate, cmd.PaymentMethod = "2026-11-10", "微信"
	}
	return cmd
}

func TestMergeIssuedBillsLifecycle(t *testing.T) {
	ctx := context.Background()
	repo := seedMergeIssuedBills(t)
	svc := app.NewService(repo)
	checkDue := func(want int64) {
		t.Helper()
		totals, err := repo.BillingSummary(ctx, 840)
		if err != nil || totals.IssuedCents != want || totals.UnbilledCents != 0 {
			t.Fatalf("issued=%d unbilled=%d want issued=%d err=%v", totals.IssuedCents, totals.UnbilledCents, want, err)
		}
	}
	checkDue(241220)
	cmd := previewIssuedBillMerge(t, svc, "merge-once", 701, 702)
	first, err := svc.MergeIssuedBills(ctx, cmd)
	if err != nil || first.BatchID <= 0 || first.Status != "confirmed" || first.SettlementNo == "" || len(first.MergedBills) != 2 ||
		first.TotalAmountCents != 326810 || first.AdjustmentCents != 103200 || first.DueAmountCents != 223610 {
		t.Fatalf("first merge=%+v err=%v", first, err)
	}
	if replay, err := svc.MergeIssuedBills(ctx, cmd); err != nil || replay.BatchID != first.BatchID {
		t.Fatalf("idempotent merge returned %d, err=%v", replay.BatchID, err)
	}
	if _, err := svc.PreviewBillMerge(ctx, 840, []int64{701, 707}); err == nil {
		t.Fatal("reused a merged source")
	}
	origins := map[int64]string{801: "CB-OLD", 802: "CB-OLD", 803: "CB-NEW"}
	for _, l := range first.Lines {
		if l.SourceSettlementNo == "" || l.SourceSettlementNo != origins[l.ID] {
			t.Fatalf("incorrect source for line %d: %q", l.ID, l.SourceSettlementNo)
		}
		delete(origins, l.ID)
	}
	if len(origins) != 0 {
		t.Fatalf("original lines lost: %v", origins)
	}
	checkDue(241220)
	nextCmd := previewIssuedBillMerge(t, svc, "merge-again", first.BatchID, 707)
	conflict := nextCmd
	conflict.IdempotencyKey = cmd.IdempotencyKey
	if _, err := svc.MergeIssuedBills(ctx, conflict); err == nil {
		t.Fatal("reused key for a different selection")
	}
	last, err := svc.MergeIssuedBills(ctx, nextCmd)
	if err != nil || last.BatchID <= 0 || last.BatchID == first.BatchID || last.TotalAmountCents != 344420 || last.DueAmountCents != 241220 || last.AdjustmentCents != 103200 || len(last.Lines) != 4 {
		t.Fatalf("second merge=%+v err=%v", last, err)
	}
	var lines, fees int
	err = repo.pool.QueryRow(ctx, fmt.Sprintf(`SELECT
	  (SELECT count(*) FROM %[1]s.customer_settlement_lines WHERE settlement_batch_id=$1 AND id IN (801,802,803,805) AND reversed_at IS NULL),
	  (SELECT count(*) FROM %[1]s.customer_fee_items WHERE settlement_batch_id=$1 AND id IN (111,113) AND status='settled')`, repo.schema), last.BatchID).Scan(&lines, &fees)
	if err != nil || lines != 4 || fees != 2 {
		t.Fatalf("linked lines=%d fees=%d err=%v", lines, fees, err)
	}
	page, err := svc.ListIssuedBills(ctx, app.BillingQuery{CustomerID: 840})
	if err != nil || page.Total != 3 || page.Summary.DueAmountCents != 241220 {
		t.Fatalf("active page: %d %+v err=%v", page.Total, page.Summary, err)
	}
	history, err := svc.ListIssuedBills(ctx, app.BillingQuery{CustomerID: 840, Status: "merged"})
	if err != nil || history.Total != 4 || history.Summary.TotalAmountCents != 0 || history.Summary.DueAmountCents != 0 {
		t.Fatalf("history: %d summary=%+v err=%v", history.Total, history.Summary, err)
	}
	for _, b := range history.Rows {
		if b.Status != "merged" || b.MergedIntoID == 0 || b.MergedIntoNo == "" {
			t.Errorf("missing merge target for %d", b.BatchID)
		}
	}
	checkDue(241220)
	paid, err := svc.ChangeBillingPayment(ctx, mergeTestPayment(last, "pay", "merged-pay"))
	if err != nil || paid.DueAmountCents != 0 || paid.ReceivedCents != 241220 {
		t.Fatalf("pay: received=%d due=%d err=%v", paid.ReceivedCents, paid.DueAmountCents, err)
	}
	checkDue(0)
	var count int
	var actual, receivable int64
	err = repo.pool.QueryRow(ctx, fmt.Sprintf("SELECT count(*),coalesce(sum(actual_cents),0),coalesce(sum(receivable_cents),0) FROM %s.cash_receipts WHERE customer_id=840 AND reversed_at IS NULL", repo.schema)).Scan(&count, &actual, &receivable)
	if err != nil || count != 1 || actual != 241220 || receivable != 241220 {
		t.Fatalf("receipt count=%d cash=%d receivable=%d err=%v", count, actual, receivable, err)
	}
	old, err := svc.GetIssuedBill(ctx, 840, 701)
	if err != nil || old.Status != "merged" || old.DueAmountCents != 120410 || old.AdjustmentCents != 103200 || len(old.Lines) != 2 || old.MergedIntoID != first.BatchID || old.MergedIntoNo != first.SettlementNo {
		t.Fatalf("source snapshot changed: %+v err=%v", old, err)
	}
	if _, err := svc.ChangeBillingPayment(ctx, mergeTestPayment(old, "pay", "old-pay")); err == nil {
		t.Fatal("merged source accepted payment")
	}
	restored, err := svc.ChangeBillingPayment(ctx, mergeTestPayment(paid, "reverse", "merged-reverse"))
	if err != nil || restored.DueAmountCents != 241220 || restored.ReceivedCents != 0 {
		t.Fatalf("reverse: received=%d due=%d err=%v", restored.ReceivedCents, restored.DueAmountCents, err)
	}
	checkDue(241220)
}

func TestMergeIssuedBillsStalePreviewAndPriorReceipt(t *testing.T) {
	ctx := context.Background()
	repo := seedMergeIssuedBills(t)
	svc := app.NewService(repo)
	stale := previewIssuedBillMerge(t, svc, "stale", 702, 707)
	source, err := svc.GetIssuedBill(ctx, 840, 707)
	if err != nil {
		t.Fatal(err)
	}
	cmd := mergeTestPayment(source, "pay", "original-partial")
	partial := int64(1000)
	cmd.ActualCents = &partial
	cmd.Allocations = []app.BillingPaymentLineAllocation{{LineID: 805, AmountCents: partial}}
	source, err = svc.ChangeBillingPayment(ctx, cmd)
	if err != nil || source.DueAmountCents != 16610 {
		t.Fatalf("partial: due=%d err=%v", source.DueAmountCents, err)
	}
	if _, err := svc.MergeIssuedBills(ctx, stale); err == nil {
		t.Fatal("accepted stale payment version")
	}
	merged, err := svc.MergeIssuedBills(ctx, previewIssuedBillMerge(t, svc, "after-reload", 702, 707))
	if err != nil || merged.ReceivedCents != partial || merged.DueAmountCents != 119810 {
		t.Fatalf("merge after partial: received=%d due=%d err=%v", merged.ReceivedCents, merged.DueAmountCents, err)
	}
	if _, err := svc.ChangeBillingPayment(ctx, mergeTestPayment(source, "reverse", "old-reverse")); err == nil {
		t.Fatal("merged source allowed reversal")
	}
	paid, err := svc.ChangeBillingPayment(ctx, mergeTestPayment(merged, "pay", "remainder"))
	if err != nil || paid.ReceivedCents != 120810 || paid.DueAmountCents != 0 {
		t.Fatalf("remaining payment: received=%d due=%d err=%v", paid.ReceivedCents, paid.DueAmountCents, err)
	}
	reopened, err := svc.ChangeBillingPayment(ctx, mergeTestPayment(paid, "reverse", "reverse-remainder"))
	if err != nil || reopened.ReceivedCents != partial || reopened.DueAmountCents != 119810 {
		t.Fatalf("reverse preserved prior cash: received=%d due=%d err=%v", reopened.ReceivedCents, reopened.DueAmountCents, err)
	}
}

// A failed audit must leave the original batches eligible for the very same request.
// Once the audit succeeds, competing merges cannot claim the shared source twice.
func TestMergeIssuedBillsRollbackAndCompetingSelections(t *testing.T) {
	ctx := context.Background()
	repo := seedMergeIssuedBills(t)
	svc := app.NewService(repo)
	first := previewIssuedBillMerge(t, svc, "overlap-a", 701, 702)
	second := previewIssuedBillMerge(t, svc, "overlap-b", 707, 702)
	exec := func(sql string) {
		t.Helper()
		if _, err := repo.pool.Exec(ctx, fmt.Sprintf(sql, repo.schema)); err != nil {
			t.Fatal(err)
		}
	}
	exec("ALTER TABLE %s.audit_logs ADD CONSTRAINT reject_merge_audit CHECK (false) NOT VALID")
	if _, err := svc.MergeIssuedBills(ctx, first); err == nil {
		t.Fatal("committed merge without audit")
	}
	exec("ALTER TABLE %s.audit_logs DROP CONSTRAINT reject_merge_audit")
	for _, cmd := range []app.MergeIssuedBillsCommand{first, second} {
		after := previewIssuedBillMerge(t, svc, cmd.IdempotencyKey, cmd.BillIDs...)
		if after.MergeVersion != cmd.MergeVersion {
			t.Fatal("failed merge changed original bills")
		}
	}

	results := make(chan error, 2)
	for _, cmd := range []app.MergeIssuedBillsCommand{first, second} {
		go func(cmd app.MergeIssuedBillsCommand) {
			_, err := svc.MergeIssuedBills(ctx, cmd)
			results <- err
		}(cmd)
	}
	a, b := <-results, <-results
	if (a == nil) == (b == nil) {
		t.Fatalf("expected one successful merge: %v / %v", a, b)
	}
	active, err := svc.ListIssuedBills(ctx, app.BillingQuery{CustomerID: 840, Status: "unpaid"})
	if err != nil || active.Total != 2 || active.Summary.DueAmountCents != 241220 {
		t.Fatalf("active unpaid=%d due=%d err=%v", active.Total, active.Summary.DueAmountCents, err)
	}
}

func TestMergeIssuedBillsDisputeAndReconciliation(t *testing.T) {
	ctx := context.Background()
	repo := seedMergeIssuedBills(t)
	svc := app.NewService(repo)
	cmd := previewIssuedBillMerge(t, svc, "dispute", 701, 702)
	_, err := repo.pool.Exec(ctx, fmt.Sprintf(`
INSERT INTO %[1]s.customer_statement_reconciliations(customer_id,settlement_id,status,statement_revision) VALUES
 (840,701,'confirmed','before'),(840,707,'confirmed','other');
INSERT INTO %[1]s.customer_statement_disputes(customer_id,settlement_id,status,reason) VALUES
 (840,702,'open','核对金额');
`, repo.schema))
	if err != nil {
		t.Fatal(err)
	}
	setDispute := func(status string) {
		t.Helper()
		if _, err := repo.pool.Exec(ctx, fmt.Sprintf("UPDATE %s.customer_statement_disputes SET status=$1 WHERE customer_id=840 AND settlement_id=702", repo.schema), status); err != nil {
			t.Fatal(err)
		}
	}
	checkStatus := func(want string) {
		t.Helper()
		var source, other string
		var count int
		err := repo.pool.QueryRow(ctx, fmt.Sprintf(`
SELECT max(status) FILTER(WHERE settlement_id=701),max(status) FILTER(WHERE settlement_id=707),count(*)
FROM %s.customer_statement_reconciliations WHERE customer_id=840`, repo.schema)).Scan(&source, &other, &count)
		if err != nil || source != want || other != "confirmed" || count != 2 {
			t.Fatalf("reconciliation: source=%s want=%s other=%s count=%d err=%v", source, want, other, count, err)
		}
	}
	for _, status := range []string{"open", "replied"} {
		setDispute(status)
		if _, err := svc.MergeIssuedBills(ctx, cmd); err == nil || !strings.Contains(err.Error(), "异议") {
			t.Fatalf("dispute=%s merge err=%v", status, err)
		}
		checkStatus("confirmed")
	}
	setDispute("resolved")
	if _, err := svc.MergeIssuedBills(ctx, cmd); err != nil {
		t.Fatalf("resolved dispute: %v", err)
	}
	checkStatus("superseded")
}
