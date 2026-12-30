package sales

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	app "orderapp/internal/application/sales"
	pg "orderapp/internal/infrastructure/postgres"
)

// Edits are an overlay on the immutable work-order quote. Every read still
// checks ownership and runs the normal calculation on actual production data.
type processingOverride struct {
	SourceVersion, Version, Revision int64
	Amounts                          map[int64]int64
	Reason                           string
}

type processingOverrides map[int64]processingOverride

func (r Repository) processingPricesTx(ctx context.Context, tx pgx.Tx, customer int64, ids []int64) (int64, processingOverrides, error) {
	changes := processingOverrides{}
	if relationExistsTx(ctx, tx, r.schema+".processing_billing_overrides") {
		rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT work_order_id,COALESCE(source_version_id,0),template_version_id,revision,amounts_json,reason FROM %s.processing_billing_overrides WHERE customer_id=$1 AND work_order_id=ANY($2)`, r.schema), customer, ids)
		if err != nil {
			return 0, nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var c processingOverride
			if err = rows.Scan(&id, &c.SourceVersion, &c.Version, &c.Revision, &c.Amounts, &c.Reason); err != nil {
				return 0, nil, err
			}
			changes[id] = c
		}
		if err = rows.Err(); err != nil {
			return 0, nil, err
		}
	}
	if len(changes) == 0 && len(ids) <= 1 {
		v, err := r.frozenProcessingBillingVersionTx(ctx, tx, customer, ids)
		return v, changes, err
	}
	var version int64
	for i, id := range ids {
		source, err := r.frozenProcessingBillingVersionTx(ctx, tx, customer, []int64{id})
		if err != nil {
			return 0, nil, err
		}
		if c, ok := changes[id]; ok {
			if source != c.SourceVersion {
				return 0, nil, fmt.Errorf("原加工申请价目已变化，请核对工单")
			}
			source = c.Version
		}
		if i > 0 && version != source {
			return 0, nil, fmt.Errorf("所选工单的计价版本不同，请按版本分别出账")
		}
		version = source
	}
	return version, changes, nil
}

func processingHash(v ...any) (string, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

// Apply overrides only to lines actually produced by this work order's rules.
// An old rule ID can never be reused for a different fee or a different batch.
func finalizeProcessingPreview(p *app.ProcessingBillingPreview, changes processingOverrides) error {
	expected := 0
	for _, c := range changes {
		expected += len(c.Amounts)
	}
	p.TotalAmount = 0
	p.Updated = len(changes) > 0
	for i := range p.Lines {
		line := &p.Lines[i]
		c := changes[line.WorkOrderID]
		if cents, ok := c.Amounts[line.RuleID]; ok {
			if !line.Manual {
				line.CalculatedAmount = line.Amount
			}
			line.Manual = true
			line.Amount = float64(cents) / 100
			expected--
		}
		p.TotalAmount = roundProcessingBillingMoney(p.TotalAmount + line.Amount)
	}
	if expected != 0 {
		return fmt.Errorf("费用明细已变化，请重新核对工单")
	}
	if p.TotalAmount >= 1e12 {
		return fmt.Errorf("加工费合计超出账单金额范围")
	}
	p.PreviewHash = ""
	hash, err := processingHash(*p, changes)
	p.PreviewHash = hash
	return err
}

func (r Repository) RepriceProcessing(ctx context.Context, cmd app.RepriceProcessingCommand, save bool) (app.ProcessingBillingPreview, error) {
	var empty app.ProcessingBillingPreview
	if err := cmd.Validate(save); err != nil {
		return empty, err
	}
	opt := pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead}
	if save {
		opt = pgx.TxOptions{}
	}
	tx, err := r.pool.BeginTx(ctx, opt)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback(ctx)
	id, customer := cmd.WorkOrderID, cmd.CustomerID
	ids := []int64{id}
	if save {
		// Same lock and order as final confirmation. An edit that waited for an
		// issue must recheck the standard bill before it may write.
		var lockedID int64
		if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT id FROM %s.work_orders WHERE id=$1 AND status='completed' FOR UPDATE", r.schema), id).Scan(&lockedID); err != nil {
			return empty, fmt.Errorf("请核对已完工工单: %w", err)
		}
	}
	current, changes, err := r.processingPricesTx(ctx, tx, customer, ids)
	if err != nil {
		return empty, err
	}
	if current == 0 && (cmd.Mode != "manual" || cmd.TemplateID <= 0) {
		return empty, fmt.Errorf("旧工单尚未锁价，请先选择已发布的费用模板")
	}
	if save && current == 0 {
		if _, err = tx.Exec(ctx, fmt.Sprintf("SELECT id FROM %s.outsource_templates WHERE id=$1 FOR SHARE", r.schema), cmd.TemplateID); err != nil {
			return empty, err
		}
	}
	template, rules, err := r.loadProcessingBillingTemplateTx(ctx, tx, cmd.TemplateID, current, current > 0)
	if err != nil {
		return empty, err
	}
	if cmd.TemplateID != 0 && cmd.TemplateID != template.ID {
		return empty, fmt.Errorf("此工单已有约定模板，不能改用其他模板")
	}
	previous, err := r.buildProcessingBillingPreviewTx(ctx, tx, customer, ids, template, rules, processingPreviewOptions{unpriced: current == 0, changes: changes})
	if err != nil {
		return empty, err
	}
	previousTemplate := template
	change := changes[id]
	if change.Revision == 0 {
		change.SourceVersion = current
	}
	if cmd.Mode == "latest" {
		if save {
			// Template publishing updates the parent row under an exclusive lock.
			if _, err = tx.Exec(ctx, fmt.Sprintf("SELECT id FROM %s.outsource_templates WHERE id=$1 FOR SHARE", r.schema), template.ID); err != nil {
				return empty, err
			}
		}
		template, rules, err = r.loadProcessingBillingTemplateTx(ctx, tx, template.ID, 0, false)
		if err != nil {
			return empty, err
		}
		change.Amounts = nil
	}
	if change.Amounts == nil {
		change.Amounts = map[int64]int64{}
	}
	change.Version = template.CurrentVersionID
	changes[id] = change
	candidate := previous
	if cmd.Mode == "latest" {
		candidate, err = r.buildProcessingBillingPreviewTx(ctx, tx, customer, ids, template, rules, processingPreviewOptions{unpriced: current == 0, changes: changes})
		if err != nil {
			return empty, err
		}
		if err = app.ValidateProcessingCoverage(previousTemplate, previous.Lines, template, candidate.Lines); err != nil {
			return empty, err
		}
	}
	if len(candidate.Lines) == 0 {
		return empty, fmt.Errorf("工单没有可更新的费用")
	}
	// The manual form opens on the current amounts. The token binds the
	// editable rule set and revision, not the user's as-yet unentered prices.
	token, err := processingHash(cmd.Mode, previous.PreviewHash, candidate.PreviewHash)
	if err != nil {
		return empty, err
	}
	if save && cmd.PreviewHash != token {
		return empty, fmt.Errorf("模板、工单或费用已变化，请重新预览")
	}
	for _, line := range cmd.Lines {
		change.Amounts[line.RuleID] = *line.AmountCents
	}
	change.Revision++
	change.Reason = cmd.Reason
	changes[id] = change
	if !save && len(cmd.Lines) == 0 {
		candidate.PreviewHash = token
		return candidate, nil
	}
	// Preserve the before-image for the operation log and apply exactly the
	// same quantities used to validate this request's preview.
	candidate.Lines = slices.Clone(candidate.Lines)
	if err = finalizeProcessingPreview(&candidate, changes); err != nil {
		return empty, err
	}
	if !save {
		candidate.PreviewHash = token
		return candidate, nil
	}
	result, err := tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.processing_billing_overrides AS prev(work_order_id,customer_id,source_version_id,template_version_id,amounts_json,revision,reason,updated_by)
 VALUES($1,$2,NULLIF($3::bigint,0),$4,$5,$6,$7,$8)
 ON CONFLICT(work_order_id) DO UPDATE SET template_version_id=EXCLUDED.template_version_id,amounts_json=EXCLUDED.amounts_json,
 revision=EXCLUDED.revision,reason=EXCLUDED.reason,updated_by=EXCLUDED.updated_by,updated_at=now()
 WHERE prev.customer_id=EXCLUDED.customer_id AND prev.revision=EXCLUDED.revision-1`, r.schema),
		id, customer, change.SourceVersion, change.Version, change.Amounts, change.Revision, cmd.Reason, cmd.Actor)
	if err != nil {
		return empty, err
	}
	if result.RowsAffected() != 1 {
		return empty, fmt.Errorf("工单费用已变化，请重新预览")
	}
	err = pg.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "customer_processing_bill", &id, "reprice", pg.StrPtr("total_amount"), pg.StrPtr(fmt.Sprintf("%.2f", previous.TotalAmount)), pg.StrPtr(fmt.Sprintf("%.2f", candidate.TotalAmount)), pg.AuditMeta{
		"customer_id": customer, "work_order_id": id, "work_order_no": candidate.WorkOrders[0].WorkOrderNo, "reason": cmd.Reason, "mode": cmd.Mode,
		"template_id": template.ID, "before_template_version_id": current, "template_version_id": change.Version, "revision": change.Revision,
		"before_lines": previous.Lines, "lines": candidate.Lines, "total_amount": candidate.TotalAmount,
	})
	if err != nil {
		return empty, err
	}
	if err = tx.Commit(ctx); err != nil {
		return empty, err
	}
	return candidate, nil
}
