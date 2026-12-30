package customerfulfillment

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/customerfulfillment"
	pg "orderapp/internal/infrastructure/postgres"
	"orderapp/internal/infrastructure/postgres/receipts"
)

// A later merge can supersede this bill, too. Retain the direct parents and
// the original selection on each new batch, without nesting their full history.
type billMergeInfo struct {
	Version     string            `json:"version"`
	BillIDs     []int64           `json:"bill_ids"`
	Sources     []app.BillingBill `json:"sources"`
	LineOrigins map[int64]string  `json:"line_origins"`
}

func (r *Repository) MergeIssuedBills(ctx context.Context, cmd app.MergeIssuedBillsCommand) (app.BillingBill, error) {
	var zero app.BillingBill
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return zero, err
	}
	defer tx.Rollback(ctx)
	customer := cmd.CustomerID
	// Follow the same lock ordering as billing issue, receipt and reversal.
	for _, key := range []string{fmt.Sprintf("mini-direct-ship:%d", customer), r.schema + ":finance-period"} {
		if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", key); err != nil {
			return zero, err
		}
	}
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1),hashtext('customer_settlement'))", fmt.Sprint(customer)); err != nil {
		return zero, err
	}
	var existing int64
	var info billMergeInfo
	err = tx.QueryRow(ctx, fmt.Sprintf("SELECT id,merge_info FROM %s.customer_settlement_batches WHERE customer_id=$1 AND merge_key=$2", r.schema), customer, cmd.IdempotencyKey).Scan(&existing, &info)
	if err == nil {
		if info.Version != cmd.MergeVersion || !slices.Equal(info.BillIDs, cmd.BillIDs) {
			return zero, fmt.Errorf("该请求已经用于其他账单，请重新核对")
		}
		return r.getIssuedBill(ctx, tx, customer, existing, nil)
	}
	if err != pgx.ErrNoRows {
		return zero, err
	}
	if err = r.lockBillMergeTx(ctx, tx, cmd); err != nil {
		return zero, err
	}
	rows, err := r.readIssuedBills(ctx, tx, customer, cmd.BillIDs)
	if err != nil {
		return zero, err
	}
	preview, err := app.BuildBillMerge(customer, cmd.BillIDs, rows)
	if err != nil {
		return zero, err
	}
	if preview.MergeVersion != cmd.MergeVersion {
		return zero, fmt.Errorf("账单金额或明细已变化，请重新预览")
	}
	info = billMergeInfo{Version: cmd.MergeVersion, BillIDs: cmd.BillIDs, Sources: preview.MergedBills, LineOrigins: map[int64]string{}}
	for _, line := range preview.Lines {
		info.LineOrigins[line.ID] = line.SourceSettlementNo
	}
	digest := sha256.Sum256([]byte(cmd.IdempotencyKey))
	number := fmt.Sprintf("CBM-%d-%x", customer, digest[:6])
	var target int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customer_settlement_batches
  (customer_id,settlement_no,period_from,period_to,status,total_amount,confirmed_at,created_by,merge_key,merge_info)
  VALUES($1,$2,NULLIF($3,'')::date,NULLIF($4,'')::date,'confirmed',$5::bigint/100.0,now(),$6,$7,$8::jsonb) RETURNING id`, r.schema),
		customer, number, preview.PeriodFrom, preview.PeriodTo, preview.TotalAmountCents, cmd.Actor, cmd.IdempotencyKey, info).Scan(&target)
	if err != nil {
		return zero, err
	}
	if err = r.transferMergeLines(ctx, tx, cmd, target, preview); err != nil {
		return zero, err
	}
	meta := pg.AuditMeta{"customer_id": customer, "settlement_no": number, "source_batch_ids": cmd.BillIDs, "target_batch_id": target, "line_count": len(preview.Lines), "total_amount_cents": preview.TotalAmountCents, "adjustment_cents": preview.AdjustmentCents, "received_cents": preview.ReceivedCents, "due_cents": preview.DueAmountCents, "merge_version": cmd.MergeVersion}
	for _, b := range rows {
		b.Status, b.MergedIntoID, b.MergedIntoNo = "merged", target, number
		b.PaymentReversible, b.PaymentAdditionalAllowed = false, false
		frozen, e := json.Marshal(b)
		if e != nil {
			return zero, e
		}
		tag, e := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_settlement_batches SET status='merged',merged_into_id=$3,merged_snapshot=$4::jsonb
    WHERE customer_id=$1 AND id=$2 AND status='confirmed' AND merged_into_id IS NULL`, r.schema), customer, b.BatchID, target, frozen)
		if e != nil {
			return zero, e
		}
		if tag.RowsAffected() != 1 {
			return zero, fmt.Errorf("原账单已变化，请重新预览")
		}
		if e = pg.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "customer_fulfillment_settlement", &b.BatchID, "merge_into", pg.StrPtr("status"), pg.StrPtr("confirmed"), pg.StrPtr("merged"), meta); e != nil {
			return zero, e
		}
	}
	if err = pg.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "customer_fulfillment_settlement", &target, "merge", nil, nil, &number, meta); err != nil {
		return zero, err
	}
	result, err := r.getIssuedBill(ctx, tx, customer, target, nil)
	if err != nil {
		return zero, err
	}
	if result.DueAmountCents != preview.DueAmountCents || result.ReceivedCents != preview.ReceivedCents || result.AdjustmentCents != preview.AdjustmentCents || result.TotalAmountCents != preview.TotalAmountCents || len(result.Lines) != len(preview.Lines) {
		return zero, fmt.Errorf("合并前后账单金额不一致，未合并")
	}
	before := map[int64]app.SettlementLineSummary{}
	for _, l := range preview.Lines {
		before[l.ID] = l
	}
	for _, l := range result.Lines {
		old, ok := before[l.ID]
		if !ok || l.DueCents != old.DueCents || l.ReceivedCents != old.ReceivedCents || l.AmountCents != old.AmountCents || l.AdjustmentCents != old.AdjustmentCents || old.SourceSettlementNo != l.SourceSettlementNo {
			return zero, fmt.Errorf("合并前后费用明细不一致，未合并")
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return zero, err
	}
	return result, nil
}

func (r *Repository) lockBillMergeTx(ctx context.Context, tx pgx.Tx, cmd app.MergeIssuedBillsCommand) error {
	customer, ids := cmd.CustomerID, cmd.BillIDs
	tag, err := tx.Exec(ctx, fmt.Sprintf(`SELECT id FROM %s.customer_settlement_batches WHERE customer_id=$1 AND id=ANY($2)
   AND status='confirmed' AND merged_into_id IS NULL AND COALESCE(processing_billing_run_id,0)=0 ORDER BY id FOR UPDATE`, r.schema), customer, ids)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != int64(len(ids)) {
		return fmt.Errorf("账单已变更，请刷新后重新选择")
	}
	var disputed bool
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT FROM %s.customer_statement_disputes WHERE customer_id=$1 AND settlement_id=ANY($2) AND status IN('open','replied'))`, r.schema), customer, ids).Scan(&disputed)
	if err != nil {
		return err
	}
	if disputed {
		return fmt.Errorf("账单有未处理完的对账异议，请先处理")
	}
	for _, sql := range []string{
		"SELECT id FROM %[1]s.customer_settlement_lines WHERE customer_id=$1 AND settlement_batch_id=ANY($2) AND reversed_at IS NULL ORDER BY id FOR UPDATE",
		"SELECT id FROM %[1]s.customer_fee_items WHERE customer_id=$1 AND settlement_batch_id=ANY($2) ORDER BY id FOR UPDATE",
		"SELECT id FROM %[1]s.orders WHERE customer_id=$1 AND id IN (SELECT source_id FROM %[1]s.customer_settlement_lines WHERE customer_id=$1 AND settlement_batch_id=ANY($2) AND source_type='order' AND reversed_at IS NULL) ORDER BY id FOR UPDATE",
	} {
		if _, err = tx.Exec(ctx, fmt.Sprintf(sql, r.schema), customer, ids); err != nil {
			return err
		}
	}
	var dates []string
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT array_agg(DISTINCT (d AT TIME ZONE 'Asia/Shanghai')::date::text)
  FROM (SELECT coalesce(confirmed_at,created_at) d FROM %s.customer_settlement_batches WHERE customer_id=$1 AND id=ANY($2) UNION ALL SELECT now()) t`, r.schema), customer, ids).Scan(&dates); err != nil {
		return err
	}
	for _, date := range dates {
		if err = receipts.EnsureDateOpenTx(ctx, tx, r.schema, date); err != nil {
			return fmt.Errorf("合并涉及的出账日期 %s 所属账期无法操作：%w", date, err)
		}
	}
	return nil
}

// Move the existing line IDs, never reissue their source charges. Credits,
// receipt allocations and frozen order details stay attached to those IDs.
func (r *Repository) transferMergeLines(ctx context.Context, tx pgx.Tx, cmd app.MergeIssuedBillsCommand, target int64, preview app.BillingBill) error {
	customer, ids := cmd.CustomerID, cmd.BillIDs
	var fees int64
	for _, l := range preview.Lines {
		if l.SourceType == "customer_fee_item" {
			fees++
		}
	}
	tag, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.customer_fee_items f SET settlement_batch_id=$3
 FROM %[1]s.customer_settlement_lines l WHERE l.customer_id=$1 AND l.settlement_batch_id=ANY($2) AND l.reversed_at IS NULL
 AND l.source_type='customer_fee_item' AND f.id=l.source_id AND f.customer_id=l.customer_id AND f.settlement_batch_id=l.settlement_batch_id`, r.schema), customer, ids, target)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != fees {
		return fmt.Errorf("费用和原账单关联不完整，请先核对")
	}
	var orphan bool
	if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT EXISTS(SELECT FROM %s.customer_fee_items WHERE customer_id=$1 AND settlement_batch_id=ANY($2) AND status='settled')", r.schema), customer, ids).Scan(&orphan); err != nil {
		return err
	}
	if orphan {
		return fmt.Errorf("原账单有未匹配到明细的费用，请先核对")
	}
	tag, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.customer_settlement_lines SET settlement_batch_id=$3 WHERE customer_id=$1 AND settlement_batch_id=ANY($2) AND reversed_at IS NULL", r.schema), customer, ids, target)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != int64(len(preview.Lines)) {
		return fmt.Errorf("账单行数已变化，请重新核对")
	}
	// A receipt remains the same cash event. Its allocations and audit references
	// are keyed by payment ID, not by the old bill number.
	_, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.customer_settlement_payments SET settlement_batch_id=$3 WHERE customer_id=$1 AND settlement_batch_id=ANY($2)", r.schema), customer, ids, target)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.customer_statement_reconciliations SET status='superseded',updated_at=now() WHERE customer_id=$1 AND settlement_id=ANY($2) AND status='confirmed'", r.schema), customer, ids)
	return err
}
