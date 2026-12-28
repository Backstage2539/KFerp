package stock

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	stockapp "orderapp/internal/application/stock"
	postgresinfra "orderapp/internal/infrastructure/postgres"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

func (r Repository) CreateStockDocumentDraft(ctx context.Context, cmd stockapp.StockDocumentCommand) (stockapp.StockDocumentDetail, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	detail, err := r.createStockDocumentDraftTx(ctx, tx, cmd)
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	return detail, nil
}

// CreatePlanStockDocumentDraftTx uses the existing draft and audit path inside
// the production-plan transaction. The caller must validate all plan identities.
func (r Repository) CreatePlanStockDocumentDraftTx(ctx context.Context, tx pgx.Tx, cmd stockapp.StockDocumentCommand) (stockapp.StockDocumentDetail, error) {
	if cmd.SourceType != planMaterialTransferSource || cmd.SourceID <= 0 || cmd.Purpose != stockapp.PurposeMaterialTransfer {
		return stockapp.StockDocumentDetail{}, fmt.Errorf("invalid production plan transfer")
	}
	return r.createStockDocumentDraftTx(ctx, tx, cmd)
}

// CreateWorkstationReplenishmentDraftTx participates in the caller's atomic draft group.
func (r Repository) CreateWorkstationReplenishmentDraftTx(ctx context.Context, tx pgx.Tx, cmd stockapp.StockDocumentCommand) (stockapp.StockDocumentDetail, error) {
	if cmd.ReturnSource != "workstation_replenishment" || cmd.Purpose != stockapp.PurposeMaterialTransferForManufacture || cmd.JobCardID <= 0 {
		return stockapp.StockDocumentDetail{}, fmt.Errorf("invalid workstation replenishment")
	}
	return r.createStockDocumentDraftTx(ctx, tx, cmd)
}

// SubmitWorkstationReplenishmentTx may only be used after the production service revalidates the full draft group.
func (r Repository) SubmitWorkstationReplenishmentTx(ctx context.Context, tx pgx.Tx, id int64, actor string, allowFreeSource ...bool) (stockapp.StockDocumentDetail, error) {
	var source string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(return_source,'') FROM %s.stock_entries WHERE id=$1`, r.schema), id).Scan(&source); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if source != "workstation_replenishment" {
		return stockapp.StockDocumentDetail{}, fmt.Errorf("非工位补料单")
	}
	if len(allowFreeSource) > 0 && allowFreeSource[0] {
		ctx = context.WithValue(ctx, workstationFreeSourceKey{}, true)
	}
	return r.submitStockDocumentGuardedTx(ctx, tx, id, actor, true)
}

// CancelWorkstationReplenishmentDraftTx cancels only an unposted replenishment draft.
func (r Repository) CancelWorkstationReplenishmentDraftTx(ctx context.Context, tx pgx.Tx, id int64, actor string) error {
	status, err := r.lockStockDocumentStatusTx(ctx, tx, id)
	if err != nil {
		return err
	}
	detail, err := r.loadStockDocumentDetailTx(ctx, tx, id)
	if err != nil {
		return err
	}
	if detail.ReturnSource != "workstation_replenishment" {
		return fmt.Errorf("非工位补料单")
	}
	if status == "cancelled" {
		return nil
	}
	if status != "draft" {
		return fmt.Errorf("补料单已过账，不能取消草稿")
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.stock_entries SET status='cancelled',cancelled_at=now(),updated_at=now() WHERE id=$1`, r.schema), id); err != nil {
		return err
	}
	return postgresinfra.AuditInsertTx(ctx, tx, r.schema, actor, "stock_entry", &id, "cancel_draft", postgresinfra.StrPtr("status"), postgresinfra.StrPtr("draft"), postgresinfra.StrPtr("cancelled"), postgresinfra.AuditMeta{"source": "workstation_replenishment"})
}

func (r Repository) UpdateStockDocumentDraft(ctx context.Context, id int64, cmd stockapp.StockDocumentCommand) (stockapp.StockDocumentDetail, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var status string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT status FROM %s.stock_entries WHERE id=$1 FOR UPDATE`, r.schema), id).Scan(&status); err != nil {
		if err == pgx.ErrNoRows {
			return stockapp.StockDocumentDetail{}, fmt.Errorf("stock document not found")
		}
		return stockapp.StockDocumentDetail{}, err
	}
	if status != "draft" {
		return stockapp.StockDocumentDetail{}, fmt.Errorf("only draft stock document can be edited")
	}
	var sourceType, returnSource string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(source_type,''),COALESCE(return_source,'') FROM %s.stock_entries WHERE id=$1`, r.schema), id).Scan(&sourceType, &returnSource); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if returnSource == "workstation_replenishment" {
		return stockapp.StockDocumentDetail{}, fmt.Errorf("工位补料单不能直接修改")
	}
	if sourceType == planMaterialTransferSource {
		return stockapp.StockDocumentDetail{}, fmt.Errorf("生产计划调拨单请回到生产计划重新核对，不能直接修改")
	}
	if strings.TrimSpace(cmd.SourceType) == "order_resolution_return" || strings.TrimSpace(cmd.SourceType) == "order_resolution_ownership_return_out" || strings.TrimSpace(cmd.SourceType) == "order_resolution_company_scrap" {
		return stockapp.StockDocumentDetail{}, fmt.Errorf("订单库存处置须从订单处理单完成仓库确认")
	}
	if err := r.resolveStockDocumentWorkOrderContextTx(ctx, tx, &cmd); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := r.validateTypedManufactureCommandTx(ctx, tx, cmd); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := r.validateOrdinaryMaterialReceiptCommandTx(ctx, tx, cmd); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := r.resolveOrdinaryFinishedStockDocumentCommandTx(ctx, tx, &cmd); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := r.validateStockDocumentMaterialOwnershipCommandTx(ctx, tx, cmd); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.stock_entries
		SET entry_type=$2,purpose=$3,is_return=$4,work_order_id=$5,job_card_id=$6,running_item_id=$7,
		    source_type=$8,source_id=$9,return_source=$10,operator=$11,note=$12,idempotency_key=$13,updated_at=now()
		WHERE id=$1
	`, r.schema), id, cmd.EntryType, cmd.Purpose, cmd.IsReturn, cmd.WorkOrderID, cmd.JobCardID, cmd.RunningItemID,
		cmd.SourceType, cmd.SourceID, cmd.ReturnSource, cmd.Operator, cmd.Note, cmd.IdempotencyKey); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		DELETE FROM %s.stock_entry_batch_allocations
		WHERE stock_entry_item_id IN (SELECT id FROM %s.stock_entry_items WHERE stock_entry_id=$1)
	`, r.schema, r.schema), id); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s.stock_entry_items WHERE stock_entry_id=$1`, r.schema), id); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := r.insertStockDocumentItemsTx(ctx, tx, id, cmd.Items); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Operator, "stock_entry", &id, "update_draft", postgresinfra.StrPtr("purpose"), nil, postgresinfra.StrPtr(cmd.Purpose), postgresinfra.AuditMeta{"work_order_id": cmd.WorkOrderID, "is_return": cmd.IsReturn}); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	detail, err := r.loadStockDocumentDetailTx(ctx, tx, id)
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	return detail, nil
}

func (r Repository) SubmitStockDocument(ctx context.Context, id int64, actor string) (stockapp.StockDocumentDetail, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	detail, err := r.submitStockDocumentTx(ctx, tx, id, actor)
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	return detail, nil
}

func (r Repository) CreateAndSubmitStockDocument(ctx context.Context, cmd stockapp.StockDocumentCommand) (stockapp.StockDocumentDetail, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	draft, err := r.createStockDocumentDraftTx(ctx, tx, cmd)
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if draft.Status == "submitted" {
		if err := tx.Commit(ctx); err != nil {
			return stockapp.StockDocumentDetail{}, err
		}
		return draft, nil
	}
	detail, err := r.submitStockDocumentTx(ctx, tx, draft.ID, cmd.Operator)
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	return detail, nil
}

// CreateAndSubmitStockDocumentTx lets another bounded business transaction,
// such as purchase receiving, reuse the canonical Stock Entry posting path.
// The caller owns commit and rollback.
func (r Repository) CreateAndSubmitStockDocumentTx(ctx context.Context, tx pgx.Tx, cmd stockapp.StockDocumentCommand) (stockapp.StockDocumentDetail, error) {
	draft, err := r.createStockDocumentDraftTx(ctx, tx, cmd)
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if draft.Status == "submitted" {
		return draft, nil
	}
	return r.submitStockDocumentTx(ctx, tx, draft.ID, cmd.Operator)
}

func (r Repository) CancelStockDocument(ctx context.Context, id int64, actor string) (stockapp.StockDocumentDetail, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := r.lockPlanMaterialTransferOwnerTx(ctx, tx, id); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	status, err := r.lockStockDocumentStatusTx(ctx, tx, id)
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if status == "cancelled" {
		detail, err := r.loadStockDocumentDetailTx(ctx, tx, id)
		if err != nil {
			return stockapp.StockDocumentDetail{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return stockapp.StockDocumentDetail{}, err
		}
		return detail, nil
	}
	if status == "draft" {
		draft, err := r.loadStockDocumentDetailTx(ctx, tx, id)
		if err != nil {
			return stockapp.StockDocumentDetail{}, err
		}
		if draft.SourceType != planMaterialTransferSource {
			return stockapp.StockDocumentDetail{}, fmt.Errorf("only submitted stock document can be cancelled")
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.stock_entries SET status='cancelled',cancelled_at=now(),updated_at=now() WHERE id=$1`, r.schema), id); err != nil {
			return stockapp.StockDocumentDetail{}, err
		}
		if err = postgresinfra.AuditInsertTx(ctx, tx, r.schema, actor, "stock_entry", &id, "cancel_draft", postgresinfra.StrPtr("status"), postgresinfra.StrPtr("draft"), postgresinfra.StrPtr("cancelled"), postgresinfra.AuditMeta{"production_plan_id": draft.SourceID}); err != nil {
			return stockapp.StockDocumentDetail{}, err
		}
		draft, err = r.loadStockDocumentDetailTx(ctx, tx, id)
		if err != nil {
			return stockapp.StockDocumentDetail{}, err
		}
		if err = tx.Commit(ctx); err != nil {
			return stockapp.StockDocumentDetail{}, err
		}
		return draft, nil
	}
	if status != "submitted" {
		return stockapp.StockDocumentDetail{}, fmt.Errorf("only submitted stock document can be cancelled")
	}
	detail, err := r.loadStockDocumentDetailTx(ctx, tx, id)
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if detail.ReturnSource == "workstation_replenishment" {
		return stockapp.StockDocumentDetail{}, fmt.Errorf("工位补料已过账，不能单独撤销")
	}
	if err := lockStockDocumentWorkOrderAndFinishedIdentitiesTx(ctx, tx, r.schema, detail); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if detail.SourceType == "operation_completion" || detail.SourceType == "operation_correction" || detail.SourceType == "operation_start" || detail.SourceType == "operation_material_add" {
		return stockapp.StockDocumentDetail{}, fmt.Errorf("此单据属于工序完成记录，请从生产记录统一更正")
	}
	materialIDs := make([]int64, 0, len(detail.Items))
	for _, item := range detail.Items {
		if item.ItemType == itemTypeMaterial {
			materialIDs = append(materialIDs, item.MaterialID)
		}
	}
	if err := lockStockDocumentWorkOrderMaterialsTx(ctx, tx, r.schema, detail.WorkOrderID, materialIDs); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if detail.Purpose == stockapp.PurposeManufacture && detail.WorkOrderID > 0 {
		output, hasTypedOutput, err := r.loadTypedStockManufactureOutputTx(ctx, tx, detail.WorkOrderID)
		if err != nil {
			return stockapp.StockDocumentDetail{}, err
		}
		if err := validateTypedManufactureCancellationRoute(detail.Purpose, detail.WorkOrderID, hasTypedOutput, output.OutputType); err != nil {
			return stockapp.StockDocumentDetail{}, err
		}
	}
	if detail.Purpose == stockapp.PurposeMaterialTransferForManufacture && detail.WorkOrderID > 0 {
		modern, err := automaticPickingWorkOrderTx(ctx, tx, r.schema, detail.WorkOrderID)
		if err != nil {
			return stockapp.StockDocumentDetail{}, err
		}
		if modern {
			if err := validatePickingSnapshotCancellationTx(ctx, tx, r.schema, detail); err != nil {
				return stockapp.StockDocumentDetail{}, err
			}
		}
	}
	for i := len(detail.Items) - 1; i >= 0; i-- {
		if err := r.reverseStockDocumentItemTx(ctx, tx, detail, detail.Items[i], actor); err != nil {
			return stockapp.StockDocumentDetail{}, err
		}
	}
	if err := r.updateWorkOrderStockStatsTx(ctx, tx, detail, -1); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.stock_entries SET status='cancelled',cancelled_at=now(),updated_at=now(),operator=$2 WHERE id=$1
	`, r.schema), id, actor); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	auditMeta := postgresinfra.AuditMeta{"entry_no": detail.EntryNo, "purpose": detail.Purpose, "work_order_id": detail.WorkOrderID}
	quantities, err := pickingAuditQuantitiesTx(ctx, tx, r.schema, detail)
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	for key, value := range quantities {
		auditMeta[key] = value
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, actor, "stock_entry", &id, "cancel", postgresinfra.StrPtr("status"), postgresinfra.StrPtr("submitted"), postgresinfra.StrPtr("cancelled"), auditMeta); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	result, err := r.loadStockDocumentDetailTx(ctx, tx, id)
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	return result, nil
}

func (r Repository) ListStockDocuments(ctx context.Context, query stockapp.StockDocumentQuery) (stockapp.StockDocumentResult, error) {
	where := []string{"1=1"}
	args := []any{query.CustomerID}
	add := func(expr string, value any) {
		args = append(args, value)
		where = append(where, fmt.Sprintf(expr, len(args)))
	}
	if query.Q != "" {
		add("(d.entry_no ILIKE $%[1]d OR d.note ILIKE $%[1]d)", "%"+query.Q+"%")
	}
	if query.Purpose != "" {
		add("d.purpose=$%d", query.Purpose)
	}
	if query.Status != "" {
		add("d.status=$%d", query.Status)
	}
	if query.WorkOrderID > 0 {
		add("d.work_order_id=$%d", query.WorkOrderID)
	}
	if query.JobCardID > 0 {
		add("d.job_card_id=$%d", query.JobCardID)
	}
	documentsCTE := fmt.Sprintf(`
		WITH documents AS (
			SELECT se.id,se.entry_no,se.entry_type,se.purpose,se.is_return,se.status,
			       se.work_order_id,COALESCE(wo.work_order_no,'') AS work_order_no,se.job_card_id,se.running_item_id,se.source_type,se.source_id,se.return_source,
			       COUNT(si.id)::bigint AS item_count,COALESCE(SUM(si.qty_g),0)::bigint AS total_qty_g,
			       COALESCE(SUM(si.qty_units),0)::bigint AS total_qty_units,
			       COALESCE(SUM(si.total_cost),0)::float8 AS total_cost,se.operator,se.note,se.legacy,
			       se.created_at,se.updated_at
			FROM %[1]s.stock_entries se
			LEFT JOIN %[1]s.stock_entry_items si ON si.stock_entry_id=se.id
			LEFT JOIN %[1]s.work_orders wo ON wo.id=se.work_order_id
			WHERE $1::bigint=0 OR si.owner_customer_id=$1 OR si.target_owner_customer_id=$1
			GROUP BY se.id,wo.work_order_no

			UNION ALL

			SELECT -(1000000000000::bigint+mr.id),
			       concat('MR-HIST-',lpad(mr.id::text,10,'0')),
			       'material_receipt','material_receipt',false,mr.status,
			       0,'',0,0,'material_receipt',mr.id,'',
			       1,mr.qty_g,mr.qty_units,
			       (CASE WHEN mr.qty_g>0 THEN mr.qty_g::numeric/1000 ELSE mr.qty_units::numeric END*mr.unit_cost)::float8,
			       mr.operator,mr.note,true,mr.created_at,mr.created_at
			FROM %[1]s.material_receipts mr WHERE $1::bigint=0

			UNION ALL

			SELECT -(2000000000000::bigint+mt.id),mt.transfer_no,
			       'material_transfer','material_transfer',false,mt.status,
			       0,'',0,0,'material_transfer',mt.id,'',
			       1,mt.qty_g,0::bigint,0::float8,mt.operator,mt.note,true,mt.created_at,mt.created_at
			FROM %[1]s.material_transfers mt WHERE $1::bigint=0

			UNION ALL

			SELECT -(3000000000000::bigint+ft.id),ft.transfer_no,
			       'finished_transfer','material_transfer',false,ft.status,
			       0,'',0,0,'finished_product_transfer',ft.id,'',
			       1,ft.qty_g,ft.qty_units,0::float8,ft.operator,ft.note,true,ft.created_at,ft.created_at
			FROM %[1]s.finished_product_transfers ft WHERE $1::bigint=0
		)
	`, r.schema)
	var total int
	if err := r.pool.QueryRow(ctx, documentsCTE+fmt.Sprintf(`SELECT count(*)::int FROM documents d WHERE %s`, strings.Join(where, " AND ")), args...).Scan(&total); err != nil {
		return stockapp.StockDocumentResult{}, err
	}
	args = append(args, query.Limit+1, query.Offset)
	rows, err := r.pool.Query(ctx, documentsCTE+fmt.Sprintf(`
		SELECT d.id,d.entry_no,d.entry_type,d.purpose,d.is_return,d.status,d.work_order_id,d.work_order_no,d.job_card_id,d.running_item_id,
		       d.source_type,d.source_id,d.return_source,d.item_count,d.total_qty_g,d.total_qty_units,d.total_cost,d.operator,d.note,d.legacy,
		       to_char(d.created_at,'YYYY-MM-DD HH24:MI'),to_char(d.updated_at,'YYYY-MM-DD HH24:MI')
		FROM documents d
		WHERE %s
		ORDER BY d.created_at DESC,d.id DESC
		LIMIT $%d OFFSET $%d
	`, strings.Join(where, " AND "), len(args)-1, len(args)), args...)
	if err != nil {
		return stockapp.StockDocumentResult{}, err
	}
	defer rows.Close()
	out := make([]stockapp.StockDocumentRow, 0)
	for rows.Next() {
		var row stockapp.StockDocumentRow
		if err := rows.Scan(&row.ID, &row.EntryNo, &row.EntryType, &row.Purpose, &row.IsReturn, &row.Status, &row.WorkOrderID, &row.WorkOrderNo, &row.JobCardID, &row.RunningItemID,
			&row.SourceType, &row.SourceID, &row.ReturnSource, &row.ItemCount, &row.TotalQtyG, &row.TotalQtyUnits, &row.TotalCost, &row.Operator, &row.Note, &row.Legacy, &row.CreatedAt, &row.UpdatedAt); err != nil {
			return stockapp.StockDocumentResult{}, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return stockapp.StockDocumentResult{}, err
	}
	rows.Close()
	ids := make([]int64, 0, len(out))
	for _, row := range out {
		if row.ID > 0 {
			ids = append(ids, row.ID)
		}
	}
	flags, err := stockDocumentUnknownCostItems(ctx, r.pool, r.schema, ids, query.CustomerID)
	if err != nil {
		return stockapp.StockDocumentResult{}, err
	}
	for i := range out {
		out[i].CostUnavailable = flags[out[i].ID]
	}
	hasNext := len(out) > query.Limit
	if hasNext {
		out = out[:query.Limit]
	}
	return stockapp.StockDocumentResult{Rows: out, Total: total, HasNext: hasNext, Limit: query.Limit, Offset: query.Offset}, nil
}

func (r Repository) GetStockDocument(ctx context.Context, id int64) (stockapp.StockDocumentDetail, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	detail, err := r.loadStockDocumentDetailTx(ctx, tx, id)
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	return detail, nil
}

func (r Repository) createStockDocumentDraftTx(ctx context.Context, tx pgx.Tx, cmd stockapp.StockDocumentCommand) (stockapp.StockDocumentDetail, error) {
	if cmd.IdempotencyKey != "" {
		if cmd.SourceType == "customer_material_delivery" {
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", cmd.IdempotencyKey); err != nil {
				return stockapp.StockDocumentDetail{}, err
			}
		}
		var id int64
		err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT id FROM %s.stock_entries WHERE idempotency_key=$1 FOR UPDATE`, r.schema), cmd.IdempotencyKey).Scan(&id)
		if err == nil {
			existing, err := r.loadStockDocumentDetailTx(ctx, tx, id)
			if err == nil && cmd.SourceType == "customer_material_delivery" {
				if len(existing.Items) != 1 || len(cmd.Items) != 1 {
					return stockapp.StockDocumentDetail{}, fmt.Errorf("来料收货凭证不一致")
				}
				old, next := existing.Items[0], cmd.Items[0]
				if existing.SourceType != cmd.SourceType || existing.Note != cmd.Note || old.OwnerCustomerID != cmd.CustomerID || old.MaterialID != next.MaterialID || old.ToWarehouse != next.ToWarehouse || old.QtyG != next.QtyG || old.QtyUnits != next.QtyUnits || old.InventoryUnit != next.InventoryUnit {
					return stockapp.StockDocumentDetail{}, fmt.Errorf("该来料收货请求已使用，原数量、批号或仓库已变化")
				}
			}
			return existing, err
		}
		if err != pgx.ErrNoRows {
			return stockapp.StockDocumentDetail{}, err
		}
	}
	if cmd.SourceType == "customer_material_delivery" {
		if cmd.Purpose != stockapp.PurposeCustomerReceipt || len(cmd.Items) != 1 {
			return stockapp.StockDocumentDetail{}, fmt.Errorf("客户来料单须包含一条客户物料")
		}
		// Lock before inserting any referencing rows. Concurrent FK checks
		// otherwise both hold KEY SHARE and subsequently upgrade to FOR UPDATE.
		var ownerID int64
		if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT owner_customer_id FROM %s.materials WHERE id=$1 AND owner_customer_id=$2 FOR UPDATE", r.schema), cmd.Items[0].MaterialID, cmd.CustomerID).Scan(&ownerID); err != nil {
			if err == pgx.ErrNoRows {
				return stockapp.StockDocumentDetail{}, fmt.Errorf("客户与来料货权不匹配")
			}
			return stockapp.StockDocumentDetail{}, err
		}
	}
	if strings.TrimSpace(cmd.SourceType) == "order_resolution_return" || strings.TrimSpace(cmd.SourceType) == "order_resolution_ownership_return_out" || strings.TrimSpace(cmd.SourceType) == "order_resolution_company_scrap" {
		return stockapp.StockDocumentDetail{}, fmt.Errorf("订单库存处置须从订单处理单完成仓库确认")
	}
	if err := r.resolveStockDocumentWorkOrderContextTx(ctx, tx, &cmd); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := r.validateTypedManufactureCommandTx(ctx, tx, cmd); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := r.validateOrdinaryMaterialReceiptCommandTx(ctx, tx, cmd); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := r.resolveOrdinaryFinishedStockDocumentCommandTx(ctx, tx, &cmd); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if cmd.Purpose == stockapp.PurposeMaterialTransfer {
		ids := []int64{}
		for _, item := range cmd.Items {
			if item.ItemType == itemTypeMaterial {
				ids = append(ids, item.MaterialID)
			}
		}
		if err := lockOrdinaryTransferMaterialsTx(ctx, tx, r.schema, ids); err != nil {
			return stockapp.StockDocumentDetail{}, err
		}
	}
	if err := r.validateStockDocumentMaterialOwnershipCommandTx(ctx, tx, cmd); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	var id int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.stock_entries(
			entry_no,entry_type,purpose,is_return,status,work_order_id,job_card_id,running_item_id,
			source_type,source_id,return_source,operator,note,idempotency_key,legacy,created_at,updated_at
		) VALUES(concat('SE-TMP-',txid_current(),'-',floor(extract(epoch from clock_timestamp())*1000000)::bigint),$1,$2,$3,'draft',$4,$5,$6,$7,$8,$9,$10,$11,$12,false,now(),now())
		RETURNING id
	`, r.schema), cmd.EntryType, cmd.Purpose, cmd.IsReturn, cmd.WorkOrderID, cmd.JobCardID, cmd.RunningItemID,
		cmd.SourceType, cmd.SourceID, cmd.ReturnSource, cmd.Operator, cmd.Note, cmd.IdempotencyKey).Scan(&id); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	entryNo := fmt.Sprintf("SE-%010d", id)
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.stock_entries SET entry_no=$2 WHERE id=$1`, r.schema), id, entryNo); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := r.insertStockDocumentItemsTx(ctx, tx, id, cmd.Items); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Operator, "stock_entry", &id, "create_draft", postgresinfra.StrPtr("purpose"), nil, postgresinfra.StrPtr(cmd.Purpose), postgresinfra.AuditMeta{"entry_no": entryNo, "work_order_id": cmd.WorkOrderID, "is_return": cmd.IsReturn}); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	return r.loadStockDocumentDetailTx(ctx, tx, id)
}

func (r Repository) resolveStockDocumentWorkOrderContextTx(ctx context.Context, tx pgx.Tx, cmd *stockapp.StockDocumentCommand) error {
	if cmd == nil || cmd.WorkOrderID <= 0 {
		return nil
	}
	switch cmd.Purpose {
	case stockapp.PurposeMaterialTransferForManufacture, stockapp.PurposeMaterialConsumption, stockapp.PurposeManufacture, stockapp.PurposeMaterialIssue:
	default:
		return fmt.Errorf("stock document purpose cannot be linked to work order")
	}
	materialIDs := make([]int64, 0, len(cmd.Items))
	for _, item := range cmd.Items {
		if item.ItemType == itemTypeMaterial {
			materialIDs = append(materialIDs, item.MaterialID)
		}
	}
	if err := lockStockDocumentWorkOrderMaterialsTx(ctx, tx, r.schema, cmd.WorkOrderID, materialIDs); err != nil {
		return err
	}
	var runningItemID, targetOwnerCustomerID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(wo.running_item_id,0),COALESCE(warehouse.customer_id,0)
		FROM %s.work_orders wo
		LEFT JOIN %s.warehouses warehouse ON warehouse.code=wo.target_warehouse AND warehouse.active=true
		WHERE wo.id=$1
	`, r.schema, r.schema), cmd.WorkOrderID).Scan(&runningItemID, &targetOwnerCustomerID); err != nil {
		if err == pgx.ErrNoRows {
			return fmt.Errorf("work order not found")
		}
		return err
	}
	cmd.RunningItemID = runningItemID
	if cmd.Purpose == stockapp.PurposeManufacture {
		for index := range cmd.Items {
			cmd.Items[index].OwnerCustomerID = targetOwnerCustomerID
		}
	}
	if cmd.JobCardID > 0 {
		var belongs bool
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.job_cards WHERE id=$1 AND work_order_id=$2)`, r.schema), cmd.JobCardID, cmd.WorkOrderID).Scan(&belongs); err != nil {
			return err
		}
		if !belongs {
			return fmt.Errorf("job card does not belong to work order")
		}
	}
	if cmd.SourceType == "" {
		cmd.SourceType = "work_order"
	}
	if cmd.SourceID <= 0 {
		cmd.SourceID = cmd.WorkOrderID
	}
	return nil
}

type typedStockManufactureOutput struct {
	OutputType       string
	OutputProductID  int64
	OutputMaterialID int64
	BomSpecID        int64
	BomVariantID     int64
	SpecG            int64
	OutputUnit       string
	TargetWarehouse  string
}

func (r Repository) validateTypedManufactureCommandTx(ctx context.Context, tx pgx.Tx, cmd stockapp.StockDocumentCommand) error {
	if cmd.Purpose != stockapp.PurposeManufacture || cmd.WorkOrderID <= 0 {
		return nil
	}
	output, typed, err := r.loadTypedStockManufactureOutputTx(ctx, tx, cmd.WorkOrderID)
	if err != nil || !typed {
		return err
	}
	if err := validateTypedStockManufactureCommand(
		cmd, output.OutputType, output.OutputProductID, output.OutputMaterialID,
		output.SpecG, output.OutputUnit, output.TargetWarehouse,
	); err != nil {
		return err
	}
	if output.OutputType == "product" && output.BomSpecID > 0 {
		item := cmd.Items[0]
		if item.BomSpecID != output.BomSpecID || item.BomVariantID != output.BomVariantID || item.SpecG != 0 {
			return fmt.Errorf("manufacture output identity must match frozen BOM specification")
		}
	}
	return nil
}

func (r Repository) loadTypedStockManufactureOutputTx(ctx context.Context, tx pgx.Tx, workOrderID int64) (typedStockManufactureOutput, bool, error) {
	hasTypedOutput, err := stockSchemaColumnExistsTx(ctx, tx, r.schema, "work_orders", "output_type")
	if err != nil || !hasTypedOutput {
		return typedStockManufactureOutput{}, false, err
	}
	var output typedStockManufactureOutput
	hasBomSpec, err := stockSchemaColumnExistsTx(ctx, tx, r.schema, "work_orders", "bom_spec_id")
	if err != nil {
		return typedStockManufactureOutput{}, true, err
	}
	if hasBomSpec {
		err = tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT lower(COALESCE(NULLIF(output_type,''),'product')),
			       COALESCE(output_product_id,0),COALESCE(output_material_id,0),
			       COALESCE(bom_spec_id,0),COALESCE(bom_variant_id,0),
			       COALESCE(spec_g,0),COALESCE(output_unit,''),COALESCE(target_warehouse,'')
			FROM %s.work_orders WHERE id=$1
		`, r.schema), workOrderID).Scan(
			&output.OutputType, &output.OutputProductID, &output.OutputMaterialID, &output.BomSpecID, &output.BomVariantID,
			&output.SpecG, &output.OutputUnit, &output.TargetWarehouse,
		)
	} else {
		err = tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT lower(COALESCE(NULLIF(output_type,''),'product')),
			       COALESCE(output_product_id,0),COALESCE(output_material_id,0),
			       COALESCE(spec_g,0),COALESCE(output_unit,''),COALESCE(target_warehouse,'')
			FROM %s.work_orders WHERE id=$1
		`, r.schema), workOrderID).Scan(
			&output.OutputType, &output.OutputProductID, &output.OutputMaterialID,
			&output.SpecG, &output.OutputUnit, &output.TargetWarehouse,
		)
	}
	if err != nil {
		if err == pgx.ErrNoRows {
			return typedStockManufactureOutput{}, true, fmt.Errorf("work order not found")
		}
		return typedStockManufactureOutput{}, true, err
	}
	if output.OutputType == "material" {
		if output.OutputMaterialID <= 0 {
			return typedStockManufactureOutput{}, true, fmt.Errorf("work order material output identity missing")
		}
		if strings.TrimSpace(output.TargetWarehouse) == "" {
			output.TargetWarehouse = "wip"
		}
	} else {
		output.OutputType = "product"
		if output.OutputProductID <= 0 {
			if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(product_id,0) FROM %s.work_orders WHERE id=$1`, r.schema), workOrderID).Scan(&output.OutputProductID); err != nil {
				return typedStockManufactureOutput{}, true, err
			}
		}
		if strings.TrimSpace(output.TargetWarehouse) == "" {
			output.TargetWarehouse = "finished_goods"
		}
	}
	return output, true, nil
}

func validateTypedStockManufactureCommand(
	cmd stockapp.StockDocumentCommand,
	outputType string,
	outputProductID, outputMaterialID, specG int64,
	outputUnit, targetWarehouse string,
) error {
	if cmd.Purpose != stockapp.PurposeManufacture {
		return nil
	}
	if len(cmd.Items) != 1 {
		return fmt.Errorf("manufacture stock document must contain exactly one frozen output item")
	}
	item := cmd.Items[0]
	outputType = strings.ToLower(strings.TrimSpace(outputType))
	if outputType == "material" {
		if item.ItemType != itemTypeMaterial || item.MaterialID != outputMaterialID || item.ProductID != 0 {
			return fmt.Errorf("manufacture output identity must match frozen material output")
		}
		if strings.TrimSpace(item.InventoryUnit) == "" || !sameFrozenInventoryDimension(item.InventoryUnit, outputUnit) {
			return fmt.Errorf("manufacture output inventory unit must match frozen work order output unit")
		}
		if stockWeightUnitGrams(outputUnit) > 0 {
			if item.QtyG <= 0 || item.QtyUnits != 0 {
				return fmt.Errorf("manufacture material output must use one weight quantity in its frozen inventory unit")
			}
		} else if item.QtyUnits <= 0 || item.QtyG != 0 {
			return fmt.Errorf("manufacture material output must use one count quantity in its frozen inventory unit")
		}
	} else {
		if item.ItemType != itemTypeFinishedProduct || item.ProductID != outputProductID || item.MaterialID != 0 {
			return fmt.Errorf("manufacture output identity must match frozen product output")
		}
		if specG > 0 && item.SpecG != specG {
			return fmt.Errorf("manufacture output identity must match frozen product specification")
		}
	}
	if strings.TrimSpace(item.FromWarehouse) != "" {
		return fmt.Errorf("manufacture output source warehouse must remain empty")
	}
	if strings.TrimSpace(item.ToWarehouse) != strings.TrimSpace(targetWarehouse) {
		return fmt.Errorf("manufacture target warehouse must match frozen work order target warehouse: %s", targetWarehouse)
	}
	return nil
}

func (r Repository) insertStockDocumentItemsTx(ctx context.Context, tx pgx.Tx, stockEntryID int64, items []stockapp.StockDocumentItemCommand) error {
	for _, item := range items {
		totalCost := float64(item.QtyUnits) * item.UnitCost
		if item.QtyG > 0 {
			totalCost = float64(item.QtyG) / 1000 * item.UnitCost
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.stock_entry_items(
				stock_entry_id,material_id,product_id,item_type,item_name,owner_customer_id,target_owner_customer_id,spec_g,bom_spec_id,bom_variant_id,inventory_unit,
				from_warehouse,to_warehouse,qty_g,qty_units,batch_code,unit_cost,total_cost,
				supplier,crop_season,origin,producer_flavor_description
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22)
		`, r.schema), stockEntryID, item.MaterialID, item.ProductID, item.ItemType, item.ItemName, item.OwnerCustomerID, item.TargetOwnerCustomerID, item.SpecG, item.BomSpecID, item.BomVariantID, item.InventoryUnit,
			item.FromWarehouse, item.ToWarehouse, item.QtyG, item.QtyUnits, item.BatchCode, item.UnitCost, totalCost,
			item.Supplier, item.CropSeason, item.Origin, item.ProducerFlavorDescription); err != nil {
			return err
		}
	}
	return nil
}

func (r Repository) resolveOrdinaryFinishedStockDocumentCommandTx(ctx context.Context, tx pgx.Tx, cmd *stockapp.StockDocumentCommand) error {
	if cmd != nil && isOperationConsumption(ctx, cmd.WorkOrderID) {
		return nil
	}

	if cmd == nil || cmd.Purpose == stockapp.PurposeManufacture {
		return nil
	}
	if cmd.Purpose == stockapp.PurposeMaterialTransferForManufacture {
		modern, err := automaticPickingWorkOrderTx(ctx, tx, r.schema, cmd.WorkOrderID)
		if err != nil {
			return err
		}
		if modern {
			return nil
		}
	} // Frozen identities are validated against reservations at submit.
	for index := range cmd.Items {
		item := &cmd.Items[index]
		if item.TargetOwnerCustomerID > 0 && (cmd.Purpose != stockapp.PurposeMaterialTransfer || item.ItemType != itemTypeFinishedProduct || item.BomSpecID <= 0) {
			return fmt.Errorf("仅支持指定规格的成品转仓确认客户货权")
		}
		if item.ItemType != itemTypeFinishedProduct || item.ProductID <= 0 || item.BomSpecID <= 0 {
			continue
		}
		var identity finishedProductBomSpecIdentity
		var err error
		if cmd.Purpose == stockapp.PurposeMaterialTransfer {
			identity, err = resolveTransferBatchIdentityTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.BomVariantID, item.OwnerCustomerID, item.BatchCode, item.InventoryUnit)
		} else {
			identity, err = resolveFinishedProductBomSpecIdentityTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.BomVariantID, item.InventoryUnit)
		}
		if err != nil {
			return err
		}
		if item.BomSpecID > 0 {
			item.BomVariantID = identity.BomVariantID
			item.InventoryUnit = identity.InventoryUnit
		}
	}
	return nil
}

func (r Repository) resolveOrdinaryFinishedStockDocumentDetailTx(ctx context.Context, tx pgx.Tx, detail *stockapp.StockDocumentDetail) error {
	if detail != nil && isOperationConsumption(ctx, detail.WorkOrderID) {
		return nil
	}

	if detail == nil || detail.Purpose == stockapp.PurposeManufacture {
		return nil
	}
	if detail.Purpose == stockapp.PurposeMaterialTransferForManufacture {
		modern, err := automaticPickingWorkOrderTx(ctx, tx, r.schema, detail.WorkOrderID)
		if err != nil {
			return err
		}
		if modern {
			return nil
		}
	}
	for index := range detail.Items {
		item := &detail.Items[index]
		if item.ItemType != itemTypeFinishedProduct || item.ProductID <= 0 || item.BomSpecID <= 0 {
			continue
		}
		var identity finishedProductBomSpecIdentity
		var err error
		if detail.Purpose == stockapp.PurposeMaterialTransfer {
			identity, err = resolveTransferBatchIdentityTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.BomVariantID, item.OwnerCustomerID, item.BatchCode, item.InventoryUnit)
		} else {
			identity, err = resolveFinishedProductBomSpecIdentityTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.BomVariantID, item.InventoryUnit)
		}
		if err != nil {
			return err
		}
		if item.BomSpecID <= 0 {
			continue
		}
		item.BomVariantID = identity.BomVariantID
		item.InventoryUnit = identity.InventoryUnit
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.stock_entry_items
			SET bom_variant_id=$2,inventory_unit=$3
			WHERE id=$1
		`, r.schema), item.ID, item.BomVariantID, item.InventoryUnit); err != nil {
			return err
		}
	}
	return nil
}

func (r Repository) submitStockDocumentTx(ctx context.Context, tx pgx.Tx, id int64, actor string) (stockapp.StockDocumentDetail, error) {
	return r.submitStockDocumentGuardedTx(ctx, tx, id, actor, false)
}
func (r Repository) submitStockDocumentGuardedTx(ctx context.Context, tx pgx.Tx, id int64, actor string, allowReplenishment bool) (stockapp.StockDocumentDetail, error) {
	if err := r.lockPlanMaterialTransferOwnerTx(ctx, tx, id); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	status, err := r.lockStockDocumentStatusTx(ctx, tx, id)
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if status == "submitted" {
		return r.loadStockDocumentDetailTx(ctx, tx, id)
	}
	if status != "draft" {
		return stockapp.StockDocumentDetail{}, fmt.Errorf("only draft stock document can be submitted")
	}
	detail, err := r.loadStockDocumentDetailTx(ctx, tx, id)
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if detail.ReturnSource == "workstation_replenishment" && !allowReplenishment {
		return stockapp.StockDocumentDetail{}, fmt.Errorf("工位补料单请回到工位确认")
	}
	if err := r.validatePlanMaterialTransferDocumentTx(ctx, tx, detail); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if detail.Purpose == stockapp.PurposeMaterialTransfer {
		for i, item := range detail.Items {
			if strings.TrimSpace(item.BatchCode) == "" {
				return stockapp.StockDocumentDetail{}, fmt.Errorf("第 %d 行请选择来源批次", i+1)
			}
		}
	}
	if err := r.resolveOrdinaryFinishedStockDocumentDetailTx(ctx, tx, &detail); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := lockStockDocumentWorkOrderAndFinishedIdentitiesTx(ctx, tx, r.schema, detail); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := lockStockDocumentPostingTx(ctx, tx, r.schema, detail); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := r.validatePlanMaterialTransferWIPTx(ctx, tx, detail); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := r.validateOrdinaryMaterialReceiptDetailTx(ctx, tx, detail); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := r.validateStockDocumentMaterialOwnershipDetailTx(ctx, tx, detail); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := r.validateStockDocumentWorkOrderTx(ctx, tx, detail); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	transferLines := make([]map[string]any, 0, len(detail.Items))
	for i := range detail.Items {
		sourceBatch := detail.Items[i].BatchCode
		if err := r.postStockDocumentItemTx(ctx, tx, detail, &detail.Items[i], actor); err != nil {
			if detail.Purpose == stockapp.PurposeMaterialTransfer {
				return stockapp.StockDocumentDetail{}, fmt.Errorf("第 %d 行：%w", i+1, err)
			}
			return stockapp.StockDocumentDetail{}, err
		}
		if detail.Purpose == stockapp.PurposeMaterialTransfer {
			item := detail.Items[i]
			transferLines = append(transferLines, map[string]any{"item_type": item.ItemType, "material_id": item.MaterialID, "product_id": item.ProductID, "bom_spec_id": item.BomSpecID, "spec_g": item.SpecG, "owner_customer_id": item.OwnerCustomerID, "target_owner_customer_id": effectiveTransferOwner(item), "from_warehouse": item.FromWarehouse, "to_warehouse": item.ToWarehouse, "source_batch_code": sourceBatch, "target_batch_code": item.BatchCode, "qty_g": item.QtyG, "qty_units": item.QtyUnits})
		}
	}
	if err := r.validatePurchaseConsumptionTx(ctx, tx, detail); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if err := r.updateWorkOrderStockStatsTx(ctx, tx, detail, 1); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.stock_entries SET status='submitted',submitted_at=now(),updated_at=now(),operator=$2 WHERE id=$1
	`, r.schema), id, actor); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	auditMeta := postgresinfra.AuditMeta{"entry_no": detail.EntryNo, "purpose": detail.Purpose, "is_return": detail.IsReturn, "work_order_id": detail.WorkOrderID}
	if detail.Purpose == stockapp.PurposeMaterialTransfer {
		auditMeta["transfer_lines"] = transferLines
	}
	quantities, err := pickingAuditQuantitiesTx(ctx, tx, r.schema, detail)
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	for key, value := range quantities {
		auditMeta[key] = value
	}
	if len(detail.Items) == 1 && detail.Items[0].ItemType == itemTypeFinishedProduct && detail.Items[0].BomSpecID > 0 {
		auditMeta["product_id"] = detail.Items[0].ProductID
		auditMeta["bom_spec_id"] = detail.Items[0].BomSpecID
		auditMeta["bom_variant_id"] = detail.Items[0].BomVariantID
		auditMeta["inventory_unit"] = detail.Items[0].InventoryUnit
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, actor, "stock_entry", &id, "submit", postgresinfra.StrPtr("status"), postgresinfra.StrPtr("draft"), postgresinfra.StrPtr("submitted"), auditMeta); err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	return r.loadStockDocumentDetailTx(ctx, tx, id)
}

func (r Repository) validateStockDocumentMaterialOwnershipCommandTx(ctx context.Context, tx pgx.Tx, cmd stockapp.StockDocumentCommand) error {
	for _, item := range cmd.Items {
		if item.ItemType != itemTypeMaterial || item.MaterialID <= 0 {
			continue
		}
		if err := r.validateMaterialOwnerAndWarehousesTx(ctx, tx, item.MaterialID, item.OwnerCustomerID, item.FromWarehouse, item.ToWarehouse); err != nil {
			return err
		}
	}
	return nil
}

func (r Repository) validateStockDocumentMaterialOwnershipDetailTx(ctx context.Context, tx pgx.Tx, detail stockapp.StockDocumentDetail) error {
	for _, item := range detail.Items {
		if item.ItemType != itemTypeMaterial || item.MaterialID <= 0 {
			continue
		}
		if err := r.validateMaterialOwnerAndWarehousesTx(ctx, tx, item.MaterialID, item.OwnerCustomerID, item.FromWarehouse, item.ToWarehouse); err != nil {
			return err
		}
	}
	return nil
}

func (r Repository) validateMaterialOwnerAndWarehousesTx(ctx context.Context, tx pgx.Tx, materialID, itemOwnerCustomerID int64, warehouses ...string) error {
	var materialOwnerCustomerID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(owner_customer_id,0) FROM %s.materials WHERE id=$1 FOR SHARE`, r.schema), materialID).Scan(&materialOwnerCustomerID); err != nil {
		if err == pgx.ErrNoRows {
			return fmt.Errorf("material not found or inactive: %d", materialID)
		}
		return err
	}
	if itemOwnerCustomerID != materialOwnerCustomerID {
		return fmt.Errorf("物料 %d 的归属与库存货主不一致：物料归属 %d，单据货主 %d", materialID, materialOwnerCustomerID, itemOwnerCustomerID)
	}
	for _, warehouse := range warehouses {
		warehouse = strings.TrimSpace(warehouse)
		if warehouse == "" {
			continue
		}
		var warehouseCustomerID int64
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(customer_id,0) FROM %s.warehouses WHERE code=$1 AND active=true`, r.schema), warehouse).Scan(&warehouseCustomerID); err != nil {
			if err == pgx.ErrNoRows {
				return fmt.Errorf("warehouse not found or inactive: %s", warehouse)
			}
			return err
		}
		if warehouseCustomerID > 0 && warehouseCustomerID != materialOwnerCustomerID {
			return fmt.Errorf("物料归属客户与仓库客户不一致：仓库 %s 归属客户 %d", warehouse, warehouseCustomerID)
		}
	}
	return nil
}

func (r Repository) validateOrdinaryMaterialReceiptCommandTx(ctx context.Context, tx pgx.Tx, cmd stockapp.StockDocumentCommand) error {
	if cmd.Purpose != stockapp.PurposeMaterialReceipt {
		return nil
	}
	for _, item := range cmd.Items {
		if item.ItemType == itemTypeMaterial && item.MaterialID > 0 {
			if err := r.assertMaterialCanUseOrdinaryReceiptTx(ctx, tx, item.MaterialID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r Repository) validateOrdinaryMaterialReceiptDetailTx(ctx context.Context, tx pgx.Tx, detail stockapp.StockDocumentDetail) error {
	if detail.Purpose != stockapp.PurposeMaterialReceipt {
		return nil
	}
	for _, item := range detail.Items {
		if item.ItemType == itemTypeMaterial && item.MaterialID > 0 {
			if err := r.assertMaterialCanUseOrdinaryReceiptTx(ctx, tx, item.MaterialID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r Repository) assertMaterialCanUseOrdinaryReceiptTx(ctx context.Context, tx pgx.Tx, materialID int64) error {
	hasColumn, err := stockSchemaColumnExistsTx(ctx, tx, r.schema, "materials", "is_semi_finished")
	if err != nil || !hasColumn {
		return err
	}
	var isSemiFinished, customerSupplied bool
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(m.is_semi_finished,false), COALESCE((to_jsonb(m)->>'is_customer_supplied')::boolean,false)
		FROM %s.materials m WHERE id=$1 FOR UPDATE
	`, r.schema), materialID).Scan(&isSemiFinished, &customerSupplied); err != nil {
		if err == pgx.ErrNoRows {
			return fmt.Errorf("material not found")
		}
		return err
	}
	if customerSupplied {
		return fmt.Errorf("客户提供的物料请选择客户来料入库")
	}
	if isSemiFinished {
		return fmt.Errorf("半成品只能通过生产入库，不能采购或普通物料入库")
	}
	return nil
}

func (r Repository) lockStockDocumentStatusTx(ctx context.Context, tx pgx.Tx, id int64) (string, error) {
	var status string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT status FROM %s.stock_entries WHERE id=$1 FOR UPDATE`, r.schema), id).Scan(&status); err != nil {
		if err == pgx.ErrNoRows {
			return "", fmt.Errorf("stock document not found")
		}
		return "", err
	}
	return status, nil
}

type stockUnknownCostQueryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func stockDocumentUnknownCostByItem(ctx context.Context, q stockUnknownCostQueryer, schema string, ids []int64) (map[int64]bool, error) {
	flags := map[int64]bool{}
	if len(ids) == 0 {
		return flags, nil
	}
	rows, err := q.Query(ctx, fmt.Sprintf(`SELECT i.id,(
 EXISTS(SELECT 1 FROM %[1]s.material_batches b WHERE b.batch_code=i.batch_code AND COALESCE((to_jsonb(b)->>'cost_unavailable')::boolean,false)) OR
 EXISTS(SELECT 1 FROM %[1]s.stock_batches b WHERE b.batch_code=i.batch_code AND COALESCE((to_jsonb(b)->>'cost_unavailable')::boolean,false)) OR
 EXISTS(SELECT 1 FROM %[1]s.stock_entry_batch_allocations a LEFT JOIN %[1]s.material_batches mb ON mb.id=a.material_batch_id LEFT JOIN %[1]s.stock_batches sb ON sb.id=a.stock_batch_id WHERE a.stock_entry_item_id=i.id AND (COALESCE((to_jsonb(mb)->>'cost_unavailable')::boolean,false) OR COALESCE((to_jsonb(sb)->>'cost_unavailable')::boolean,false))) OR
 EXISTS(SELECT 1 FROM %[1]s.stock_entry_finished_batch_moves m JOIN %[1]s.stock_batches sb ON sb.batch_code IN (m.source_batch_code,m.target_batch_code) WHERE m.stock_entry_item_id=i.id AND COALESCE((to_jsonb(sb)->>'cost_unavailable')::boolean,false))
 ) FROM %[1]s.stock_entry_items i WHERE i.stock_entry_id=ANY($1::bigint[])`, schema), ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var flag bool
		if err = rows.Scan(&id, &flag); err != nil {
			return nil, err
		}
		flags[id] = flag
	}
	return flags, rows.Err()
}
func stockDocumentUnknownCostItems(ctx context.Context, q stockUnknownCostQueryer, schema string, ids []int64, customerID int64) (map[int64]bool, error) {
	flags := map[int64]bool{}
	if len(ids) == 0 {
		return flags, nil
	}
	itemFlags, err := stockDocumentUnknownCostByItem(ctx, q, schema, ids)
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, fmt.Sprintf(`SELECT id,stock_entry_id FROM %s.stock_entry_items WHERE stock_entry_id=ANY($1::bigint[]) AND ($2::bigint=0 OR owner_customer_id=$2 OR target_owner_customer_id=$2)`, schema), ids, customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, docID int64
		if err = rows.Scan(&id, &docID); err != nil {
			return nil, err
		}
		flags[docID] = flags[docID] || itemFlags[id]
	}
	return flags, rows.Err()
}

func (r Repository) loadStockDocumentDetailTx(ctx context.Context, tx pgx.Tx, id int64) (stockapp.StockDocumentDetail, error) {
	var out stockapp.StockDocumentDetail
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT se.id,se.entry_no,se.entry_type,se.purpose,se.is_return,se.status,se.work_order_id,COALESCE(wo.work_order_no,''),se.job_card_id,se.running_item_id,
		       se.source_type,se.source_id,se.return_source,se.operator,se.note,se.legacy,
		       to_char(se.created_at,'YYYY-MM-DD HH24:MI'),to_char(se.updated_at,'YYYY-MM-DD HH24:MI')
		FROM %s.stock_entries se
		LEFT JOIN %s.work_orders wo ON wo.id=se.work_order_id
		WHERE se.id=$1
	`, r.schema, r.schema), id).Scan(&out.ID, &out.EntryNo, &out.EntryType, &out.Purpose, &out.IsReturn, &out.Status, &out.WorkOrderID, &out.WorkOrderNo, &out.JobCardID, &out.RunningItemID,
		&out.SourceType, &out.SourceID, &out.ReturnSource, &out.Operator, &out.Note, &out.Legacy, &out.CreatedAt, &out.UpdatedAt)
	if err == pgx.ErrNoRows {
		return stockapp.StockDocumentDetail{}, fmt.Errorf("stock document not found")
	}
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT id,stock_entry_id,material_id,product_id,item_type,item_name,COALESCE(owner_customer_id,0),COALESCE(target_owner_customer_id,0),spec_g,bom_spec_id,bom_variant_id,inventory_unit,
		       from_warehouse,to_warehouse,qty_g,qty_units,batch_code,COALESCE(unit_cost,0)::float8,
		       COALESCE(total_cost,0)::float8,supplier,crop_season,origin,producer_flavor_description
		FROM %s.stock_entry_items WHERE stock_entry_id=$1 ORDER BY id
	`, r.schema), id)
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	out.Items = make([]stockapp.StockDocumentItemRow, 0)
	for rows.Next() {
		var item stockapp.StockDocumentItemRow
		if err := rows.Scan(&item.ID, &item.StockEntryID, &item.MaterialID, &item.ProductID, &item.ItemType, &item.ItemName, &item.OwnerCustomerID, &item.TargetOwnerCustomerID, &item.SpecG, &item.BomSpecID, &item.BomVariantID, &item.InventoryUnit,
			&item.FromWarehouse, &item.ToWarehouse, &item.QtyG, &item.QtyUnits, &item.BatchCode, &item.UnitCost, &item.TotalCost,
			&item.Supplier, &item.CropSeason, &item.Origin, &item.ProducerFlavorDescription); err != nil {
			rows.Close()
			return stockapp.StockDocumentDetail{}, err
		}
		out.Items = append(out.Items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return stockapp.StockDocumentDetail{}, err
	}
	rows.Close()
	unknownItems, err := stockDocumentUnknownCostItems(ctx, tx, r.schema, []int64{id}, 0)
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	out.CostUnavailable = unknownItems[id]
	itemFlags, err := stockDocumentUnknownCostByItem(ctx, tx, r.schema, []int64{id})
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	for i := range out.Items {
		out.Items[i].CostUnavailable = itemFlags[out.Items[i].ID]
	}
	automatic, err := automaticPickingWorkOrderTx(ctx, tx, r.schema, out.WorkOrderID)
	if err != nil {
		return stockapp.StockDocumentDetail{}, err
	}
	for i := range out.Items {
		out.Items[i].FrozenPicking = automatic
		allocRows, err := tx.Query(ctx, fmt.Sprintf(`
			SELECT material_batch_id,batch_code,qty_g,qty_units,COALESCE(unit_cost,0)::float8
			FROM %s.stock_entry_batch_allocations WHERE stock_entry_item_id=$1 ORDER BY id
		`, r.schema), out.Items[i].ID)
		if err != nil {
			return stockapp.StockDocumentDetail{}, err
		}
		out.Items[i].Allocations = make([]stockapp.StockDocumentBatchAllocation, 0)
		for allocRows.Next() {
			var alloc stockapp.StockDocumentBatchAllocation
			if err := allocRows.Scan(&alloc.MaterialBatchID, &alloc.BatchCode, &alloc.QtyG, &alloc.QtyUnits, &alloc.UnitCost); err != nil {
				allocRows.Close()
				return stockapp.StockDocumentDetail{}, err
			}
			out.Items[i].Allocations = append(out.Items[i].Allocations, alloc)
		}
		if err := allocRows.Err(); err != nil {
			allocRows.Close()
			return stockapp.StockDocumentDetail{}, err
		}
		allocRows.Close()
		if out.Purpose == stockapp.PurposeMaterialTransfer && out.Items[i].ItemType == itemTypeFinishedProduct {
			moveRows, err := tx.Query(ctx, fmt.Sprintf(`SELECT source_batch_code,target_batch_code,qty_g,qty_units FROM %s.stock_entry_finished_batch_moves WHERE stock_entry_item_id=$1 ORDER BY id`, r.schema), out.Items[i].ID)
			if err != nil {
				return stockapp.StockDocumentDetail{}, err
			}
			for moveRows.Next() {
				var move stockapp.StockDocumentFinishedBatchMove
				if err := moveRows.Scan(&move.SourceBatchCode, &move.TargetBatchCode, &move.QtyG, &move.QtyUnits); err != nil {
					moveRows.Close()
					return stockapp.StockDocumentDetail{}, err
				}
				out.Items[i].TransferBatchMoves = append(out.Items[i].TransferBatchMoves, move)
			}
			if err := moveRows.Err(); err != nil {
				moveRows.Close()
				return stockapp.StockDocumentDetail{}, err
			}
			moveRows.Close()
		}
	}
	out.ItemCount = int64(len(out.Items))
	for _, item := range out.Items {
		out.TotalQtyG += item.QtyG
		out.TotalQtyUnits += item.QtyUnits
		out.TotalCost += item.TotalCost
	}
	return out, nil
}

func (r Repository) validateStockDocumentWorkOrderTx(ctx context.Context, tx pgx.Tx, detail stockapp.StockDocumentDetail) error {
	requiresWorkOrder := detail.Purpose == stockapp.PurposeMaterialTransferForManufacture ||
		detail.Purpose == stockapp.PurposeMaterialConsumption ||
		detail.Purpose == stockapp.PurposeManufacture
	if detail.WorkOrderID <= 0 {
		if requiresWorkOrder {
			return fmt.Errorf("work_order_id required")
		}
		return nil
	}
	if !requiresWorkOrder && detail.Purpose != stockapp.PurposeMaterialIssue {
		return fmt.Errorf("stock document purpose cannot be linked to work order")
	}
	if !isOperationConsumption(ctx, detail.WorkOrderID) && (detail.Purpose == stockapp.PurposeMaterialConsumption || detail.Purpose == stockapp.PurposeManufacture) {
		has, err := stockSchemaColumnExistsTx(ctx, tx, r.schema, "work_orders", "operation_material_bindings")
		if err != nil {
			return err
		}
		if has {
			var automatic bool
			if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.work_orders w CROSS JOIN LATERAL jsonb_array_elements(COALESCE(w.process_snapshot_json->'operations','[]'::jsonb)) o WHERE w.id=$1 AND COALESCE(NULLIF(o->>'execution_json',''),'{}')::jsonb->>'version'='1')`, r.schema), detail.WorkOrderID).Scan(&automatic); err != nil {
				return err
			}
			if automatic {
				return fmt.Errorf("本单已启用完成自动记账，请在工位完成或生产记录中更正")
			}
		}
	}
	if has, e := stockSchemaColumnExistsTx(ctx, tx, r.schema, "work_orders", "material_consumption_policy"); e != nil {
		return e
	} else if has {
		var policy string
		if e = tx.QueryRow(ctx, fmt.Sprintf(`SELECT material_consumption_policy FROM %s.work_orders WHERE id=$1`, r.schema), detail.WorkOrderID).Scan(&policy); e != nil {
			return e
		}
		if policy == "bom_start_v1" && os.Getenv("KFERP_BOM_START_READ_ONLY") == "1" {
			return fmt.Errorf("新策略工单已暂停写入，请待开工扣料版本恢复后继续")
		}
		if policy == "bom_start_v1" && !isOperationConsumption(ctx, detail.WorkOrderID) && (detail.Purpose == stockapp.PurposeMaterialConsumption || detail.Purpose == stockapp.PurposeMaterialIssue || detail.Purpose == stockapp.PurposeManufacture) {
			return fmt.Errorf("请先确认用料并开工；请在工位报工或用料调整中记账")
		}
	}

	expectedItemType := itemTypeMaterial
	var manufactureOutput typedStockManufactureOutput
	hasTypedManufactureOutput := false
	if detail.Purpose == stockapp.PurposeManufacture {
		loadedOutput, typedOutput, loadErr := r.loadTypedStockManufactureOutputTx(ctx, tx, detail.WorkOrderID)
		if loadErr != nil {
			return loadErr
		}
		manufactureOutput, hasTypedManufactureOutput = loadedOutput, typedOutput
		if hasTypedManufactureOutput {
			cmd := stockapp.StockDocumentCommand{Purpose: detail.Purpose, WorkOrderID: detail.WorkOrderID}
			cmd.Items = make([]stockapp.StockDocumentItemCommand, 0, len(detail.Items))
			for _, item := range detail.Items {
				cmd.Items = append(cmd.Items, stockapp.StockDocumentItemCommand{
					MaterialID: item.MaterialID, ProductID: item.ProductID, ItemType: item.ItemType,
					SpecG: item.SpecG, BomSpecID: item.BomSpecID, BomVariantID: item.BomVariantID, InventoryUnit: item.InventoryUnit,
					FromWarehouse: item.FromWarehouse, ToWarehouse: item.ToWarehouse,
					QtyG: item.QtyG, QtyUnits: item.QtyUnits,
				})
			}
			if err := validateTypedStockManufactureCommand(
				cmd, manufactureOutput.OutputType, manufactureOutput.OutputProductID, manufactureOutput.OutputMaterialID,
				manufactureOutput.SpecG, manufactureOutput.OutputUnit, manufactureOutput.TargetWarehouse,
			); err != nil {
				return err
			}
			var targetOwnerCustomerID int64
			if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(customer_id,0) FROM %s.warehouses WHERE code=$1 AND active=true`, r.schema), manufactureOutput.TargetWarehouse).Scan(&targetOwnerCustomerID); err != nil {
				if err == pgx.ErrNoRows {
					return fmt.Errorf("manufacture target warehouse not found or inactive")
				}
				return err
			}
			for _, item := range detail.Items {
				if item.OwnerCustomerID != targetOwnerCustomerID {
					return fmt.Errorf("manufacture target owner must match frozen target warehouse")
				}
			}
			if manufactureOutput.OutputType == "product" && manufactureOutput.BomSpecID > 0 {
				item := cmd.Items[0]
				if item.BomSpecID != manufactureOutput.BomSpecID || item.BomVariantID != manufactureOutput.BomVariantID || item.SpecG != 0 {
					return fmt.Errorf("manufacture output identity must match frozen BOM specification")
				}
			}
			if manufactureOutput.OutputType == "material" {
				expectedItemType = itemTypeMaterial
			} else {
				expectedItemType = itemTypeFinishedProduct
			}
		} else {
			expectedItemType = itemTypeFinishedProduct
		}
	}
	modernPicking, err := automaticPickingWorkOrderTx(ctx, tx, r.schema, detail.WorkOrderID)
	if err != nil {
		return err
	}
	for index, item := range detail.Items {
		if isOperationConsumption(ctx, detail.WorkOrderID) && detail.Purpose == stockapp.PurposeMaterialConsumption && (item.ItemType == itemTypeMaterial || item.ItemType == itemTypeFinishedProduct) {
			continue
		}
		if modernPicking && detail.Purpose == stockapp.PurposeMaterialTransferForManufacture && (item.ItemType == itemTypeMaterial || item.ItemType == itemTypeFinishedProduct) {
			continue
		}
		if item.ItemType != expectedItemType {
			return fmt.Errorf("item %d item type must be %s for work order purpose %s", index+1, expectedItemType, detail.Purpose)
		}
	}
	var status string
	var plannedG, plannedOutputG, plannedUnits int64
	var materialSnapshot string
	hasSnapshot, err := stockSchemaColumnExistsTx(ctx, tx, r.schema, "work_orders", "material_snapshot")
	if err != nil {
		return err
	}
	if hasSnapshot {
		err = tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT status,COALESCE(planned_g,0),COALESCE(planned_output_g,0),CEIL(COALESCE(sales_spec_count,0))::bigint,
			       COALESCE(material_snapshot,'[]'::jsonb)::text
			FROM %s.work_orders WHERE id=$1 FOR UPDATE
		`, r.schema), detail.WorkOrderID).Scan(&status, &plannedG, &plannedOutputG, &plannedUnits, &materialSnapshot)
	} else {
		err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT status FROM %s.work_orders WHERE id=$1 FOR UPDATE`, r.schema), detail.WorkOrderID).Scan(&status)
	}
	if err != nil {
		if err == pgx.ErrNoRows {
			return fmt.Errorf("work order not found")
		}
		return err
	}
	if status == "cancelled" || status == "completed" {
		return fmt.Errorf("work order is not open")
	}
	if modernPicking && detail.Purpose == stockapp.PurposeMaterialConsumption && !isOperationConsumption(ctx, detail.WorkOrderID) {
		for _, item := range detail.Items {
			if item.FromWarehouse != "wip" {
				return fmt.Errorf("生产耗用必须来自 WIP，先按领料建议转入现场")
			}
		}
	}
	if err := r.validateFrozenWorkOrderMaterialSourceTx(ctx, tx, detail); err != nil {
		return err
	}
	if detail.Purpose == stockapp.PurposeManufacture {
		var incompleteJobCards int
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT count(*)::int
			FROM %s.job_cards
			WHERE work_order_id=$1 AND status NOT IN ('completed','cancelled')
		`, r.schema), detail.WorkOrderID).Scan(&incompleteJobCards); err != nil {
			return err
		}
		if incompleteJobCards > 0 {
			return fmt.Errorf("work order has incomplete job cards")
		}
		var remainingG, remainingUnits int64
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT COALESCE(SUM(GREATEST(0,reserved_g-consumed_g-returned_g)),0)::bigint,
			       COALESCE(SUM(GREATEST(0,reserved_units-consumed_units-returned_units)),0)::bigint
			FROM %s.work_order_material_reservations
			WHERE work_order_id=$1
		`, r.schema), detail.WorkOrderID).Scan(&remainingG, &remainingUnits); err != nil {
			return err
		}
		if remainingG > 0 || remainingUnits > 0 {
			return fmt.Errorf("work order still has unconsumed or unreturned material")
		}
		if err := validateTypedManufactureSubmissionRoute(detail.Purpose, hasTypedManufactureOutput, manufactureOutput.OutputType); err != nil {
			return err
		}
	}
	frozenRequirements, err := stockFrozenMaterialRequirements(materialSnapshot, plannedG, plannedOutputG, plannedUnits)
	if err != nil {
		return err
	}
	type validatedMaterialRequirement struct {
		name        string
		requirement stockFrozenMaterialRequirement
		currentG    int64
		currentUnit int64
	}
	validatedRequirements := make(map[int64]validatedMaterialRequirement)
	validatedMaterialIDs := make([]int64, 0, len(detail.Items))
	for _, item := range detail.Items {
		if item.MaterialID <= 0 {
			continue
		}
		validated, alreadyValidated := validatedRequirements[item.MaterialID]
		if !alreadyValidated {
			validatedMaterialIDs = append(validatedMaterialIDs, item.MaterialID)
			reservationRequirement, reservationMember, err := stockReservationMaterialRequirementTx(
				ctx, tx, r.schema, detail.WorkOrderID, item.MaterialID,
			)
			if err != nil {
				return err
			}
			requirement, frozenMember := frozenRequirements[item.MaterialID]
			if !frozenMember && reservationMember {
				requirement = reservationRequirement
			}
			requirementMember := frozenMember || reservationMember
			if !requirementMember {
				return fmt.Errorf("material does not belong to work order")
			}
			if err := tx.QueryRow(ctx, fmt.Sprintf(`
				SELECT COALESCE(name,'') FROM %s.materials WHERE id=$1
			`, r.schema), item.MaterialID).Scan(&validated.name); err != nil {
				if err == pgx.ErrNoRows {
					return fmt.Errorf("material not found")
				}
				return err
			}
			validated.requirement = requirement
		}
		requirement := validated.requirement
		if item.InventoryUnit != "" && requirement.InventoryUnit != "" && !sameFrozenInventoryDimension(item.InventoryUnit, requirement.InventoryUnit) {
			return fmt.Errorf("material inventory unit does not match frozen work order requirement")
		}
		if requirement.RequiredG > 0 && requirement.RequiredUnits <= 0 && item.QtyUnits > 0 {
			return fmt.Errorf("物料“%s”的工单需求按重量计量，请填写重量数量", validated.name)
		}
		if requirement.RequiredUnits > 0 && requirement.RequiredG <= 0 && item.QtyG > 0 {
			return fmt.Errorf("物料“%s”的工单需求按计数计量，请填写计数数量", validated.name)
		}
		validated.currentG += item.QtyG
		validated.currentUnit += item.QtyUnits
		validatedRequirements[item.MaterialID] = validated
	}
	if detail.Purpose == stockapp.PurposeMaterialConsumption && !isOperationConsumption(ctx, detail.WorkOrderID) {
		consumptionErrors := make([]string, 0)
		for _, materialID := range validatedMaterialIDs {
			validated := validatedRequirements[materialID]
			var submittedConsumedG, submittedConsumedUnits int64
			if err := tx.QueryRow(ctx, fmt.Sprintf(`
				SELECT COALESCE(SUM(i.qty_g),0)::bigint,COALESCE(SUM(i.qty_units),0)::bigint
				FROM %s.stock_entry_items i
				JOIN %s.stock_entries e ON e.id=i.stock_entry_id
				WHERE e.work_order_id=$1
				  AND e.purpose=$2
				  AND e.status='submitted'
				  AND i.material_id=$3
			`, r.schema, r.schema), detail.WorkOrderID, stockapp.PurposeMaterialConsumption, materialID).Scan(&submittedConsumedG, &submittedConsumedUnits); err != nil {
				return err
			}
			var reservationConsumedG, reservationConsumedUnits int64
			if err := tx.QueryRow(ctx, fmt.Sprintf(`
				SELECT COALESCE(SUM(consumed_g),0)::bigint,COALESCE(SUM(consumed_units),0)::bigint
				FROM %s.work_order_material_reservations
				WHERE work_order_id=$1 AND material_id=$2
			`, r.schema), detail.WorkOrderID, materialID).Scan(&reservationConsumedG, &reservationConsumedUnits); err != nil {
				return err
			}
			// Unified Stock Entry posting also updates reservation consumption.
			// Take the larger projection so historical reservation-only usage is
			// honored without counting newly unified consumption twice.
			consumedG := maxInt64(submittedConsumedG, reservationConsumedG)
			consumedUnits := maxInt64(submittedConsumedUnits, reservationConsumedUnits)
			remainingG := maxInt64(0, validated.requirement.RequiredG-consumedG)
			remainingUnits := maxInt64(0, validated.requirement.RequiredUnits-consumedUnits)
			if validated.currentG > remainingG || validated.currentUnit > remainingUnits {
				currentLabel := stockQuantityLabel(validated.currentG, validated.currentUnit, validated.requirement.InventoryUnit)
				remainingLabel := stockQuantityLabel(remainingG, remainingUnits, validated.requirement.InventoryUnit)
				consumptionErrors = append(consumptionErrors, fmt.Sprintf(
					"%s，本次消耗%s，剩余可消耗%s",
					validated.name, currentLabel, remainingLabel,
				))
			}
		}
		if len(consumptionErrors) > 0 {
			return fmt.Errorf("生产消耗数量超过工单剩余需求：%s", strings.Join(consumptionErrors, "；"))
		}
	}
	return nil
}

func (r Repository) validateFrozenWorkOrderMaterialSourceTx(ctx context.Context, tx pgx.Tx, detail stockapp.StockDocumentDetail) error {
	if detail.WorkOrderID > 0 && detail.Purpose == stockapp.PurposeMaterialTransferForManufacture {
		modern, err := automaticPickingWorkOrderTx(ctx, tx, r.schema, detail.WorkOrderID)
		if err != nil {
			return err
		}
		if modern {
			return validateAutomaticPickingTx(ctx, tx, r.schema, detail)
		}
	}
	if detail.WorkOrderID <= 0 || detail.Purpose != stockapp.PurposeMaterialTransferForManufacture || detail.IsReturn {
		return nil
	}
	hasSources, err := stockSchemaColumnExistsTx(ctx, tx, r.schema, "production_plan_component_sources", "source_warehouse")
	if err != nil || !hasSources {
		return err
	}
	var frozen bool
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT EXISTS(
			SELECT 1 FROM %s.work_orders wo
			JOIN %s.production_plan_component_sources source ON source.production_plan_item_id=wo.production_plan_item_id
			WHERE wo.id=$1
		)
	`, r.schema, r.schema), detail.WorkOrderID).Scan(&frozen); err != nil || !frozen {
		return err
	}
	type sourceKey struct {
		materialID, ownerCustomerID int64
		batchCode, warehouse        string
	}
	wanted := map[sourceKey][2]int64{}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT reservation.material_id,COALESCE(binding.owner_customer_id,0),binding.batch_code,binding.warehouse,
		       COALESCE(SUM(GREATEST(0,binding.reserved_g-binding.consumed_g-binding.returned_g)),0)::bigint,
		       COALESCE(SUM(GREATEST(0,binding.reserved_units-binding.consumed_units-binding.returned_units)),0)::bigint
		FROM %s.work_order_material_reservation_batches binding
		JOIN %s.work_order_material_reservations reservation ON reservation.id=binding.reservation_id
		WHERE binding.work_order_id=$1 AND binding.status='reserved' AND reservation.status='reserved'
		  AND binding.component_type='material' AND binding.material_batch_id>0
		  AND COALESCE(NULLIF(binding.warehouse,''),'wip')<>'wip'
		GROUP BY reservation.material_id,binding.owner_customer_id,binding.batch_code,binding.warehouse
		HAVING SUM(GREATEST(0,binding.reserved_g-binding.consumed_g-binding.returned_g))>0
		    OR SUM(GREATEST(0,binding.reserved_units-binding.consumed_units-binding.returned_units))>0
	`, r.schema, r.schema), detail.WorkOrderID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var key sourceKey
		var qty [2]int64
		if err := rows.Scan(&key.materialID, &key.ownerCustomerID, &key.batchCode, &key.warehouse, &qty[0], &qty[1]); err != nil {
			rows.Close()
			return err
		}
		wanted[key] = qty
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	actual := map[sourceKey][2]int64{}
	for _, item := range detail.Items {
		if item.ItemType != itemTypeMaterial || item.MaterialID <= 0 || strings.TrimSpace(item.BatchCode) == "" {
			return fmt.Errorf("冻结来源的领料行必须保留物料和批次身份")
		}
		if strings.TrimSpace(item.ToWarehouse) != "wip" {
			return fmt.Errorf("冻结来源领料的目标仓必须是在制仓")
		}
		key := sourceKey{materialID: item.MaterialID, ownerCustomerID: item.OwnerCustomerID, batchCode: item.BatchCode, warehouse: item.FromWarehouse}
		qty := actual[key]
		qty[0] += item.QtyG
		qty[1] += item.QtyUnits
		actual[key] = qty
	}
	if len(actual) != len(wanted) {
		return fmt.Errorf("领料单必须完整使用生产计划冻结的来源仓、货主和批次")
	}
	for key, qty := range wanted {
		if actual[key] != qty {
			return fmt.Errorf("领料单与冻结来源不一致：物料%d / %s / 货主%d / 批次%s", key.materialID, key.warehouse, key.ownerCustomerID, key.batchCode)
		}
	}
	return nil
}

func validateTypedManufactureSubmissionRoute(purpose string, hasTypedOutput bool, outputType string) error {
	if purpose != stockapp.PurposeManufacture || !hasTypedOutput {
		return nil
	}
	return fmt.Errorf("%s output manufacture must be posted through typed work order completion", strings.TrimSpace(outputType))
}

func validateTypedManufactureCancellationRoute(purpose string, workOrderID int64, hasTypedOutput bool, outputType string) error {
	if purpose != stockapp.PurposeManufacture || workOrderID <= 0 || !hasTypedOutput {
		return nil
	}
	return fmt.Errorf("已绑定工单的 %s 产出完成单不能直接取消；请走生产冲销或更正流程", strings.TrimSpace(outputType))
}

func stockReservationMaterialRequirementTx(ctx context.Context, tx pgx.Tx, schema string, workOrderID, materialID int64) (stockFrozenMaterialRequirement, bool, error) {
	var exists bool
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT EXISTS(
			SELECT 1 FROM %s.work_order_material_reservations
			WHERE work_order_id=$1 AND material_id=$2
		)
	`, schema), workOrderID, materialID).Scan(&exists); err != nil || !exists {
		return stockFrozenMaterialRequirement{}, exists, err
	}
	hasRequiredG, err := stockSchemaColumnExistsTx(ctx, tx, schema, "work_order_material_reservations", "required_g")
	if err != nil {
		return stockFrozenMaterialRequirement{}, false, err
	}
	hasRequiredUnits, err := stockSchemaColumnExistsTx(ctx, tx, schema, "work_order_material_reservations", "required_units")
	if err != nil {
		return stockFrozenMaterialRequirement{}, false, err
	}
	hasUnit, err := stockSchemaColumnExistsTx(ctx, tx, schema, "work_order_material_reservations", "unit")
	if err != nil {
		return stockFrozenMaterialRequirement{}, false, err
	}
	requiredGExpr := "COALESCE(SUM(reserved_g),0)::bigint"
	if hasRequiredG {
		requiredGExpr = "COALESCE(SUM(CASE WHEN required_g>0 THEN required_g ELSE reserved_g END),0)::bigint"
	}
	requiredUnitsExpr := "COALESCE(SUM(reserved_units),0)::bigint"
	if hasRequiredUnits {
		requiredUnitsExpr = "COALESCE(SUM(CASE WHEN required_units>0 THEN required_units ELSE reserved_units END),0)::bigint"
	}
	var requirement stockFrozenMaterialRequirement
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT %s,%s
		FROM %s.work_order_material_reservations
		WHERE work_order_id=$1 AND material_id=$2
	`, requiredGExpr, requiredUnitsExpr, schema), workOrderID, materialID).Scan(&requirement.RequiredG, &requirement.RequiredUnits); err != nil {
		return stockFrozenMaterialRequirement{}, false, err
	}
	if hasUnit {
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT COALESCE(NULLIF(MAX(unit),''),'')
			FROM %s.work_order_material_reservations
			WHERE work_order_id=$1 AND material_id=$2
		`, schema), workOrderID, materialID).Scan(&requirement.InventoryUnit); err != nil {
			return stockFrozenMaterialRequirement{}, false, err
		}
	}
	if strings.TrimSpace(requirement.InventoryUnit) == "" {
		if requirement.RequiredUnits > 0 && requirement.RequiredG <= 0 {
			requirement.InventoryUnit = "个"
		} else {
			requirement.InventoryUnit = "g"
		}
	}
	return requirement, true, nil
}

type stockFrozenMaterialRequirement struct {
	InventoryUnit string
	RequiredG     int64
	RequiredUnits int64
}

type stockFrozenMaterialSnapshotRow struct {
	MaterialID                int64   `json:"material_id"`
	Unit                      string  `json:"unit"`
	RatioPct                  float64 `json:"ratio_pct"`
	MaterialLossRate          float64 `json:"material_loss_rate"`
	InputIncludesMaterialLoss bool    `json:"input_includes_material_loss"`
	Source                    string  `json:"source"`
	ConsumeUnit               string  `json:"consume_unit"`
	QtyPerUnit                float64 `json:"qty_per_unit"`
	OutputQty                 float64 `json:"output_qty"`
	OutputUnit                string  `json:"output_unit"`
}

func stockFrozenMaterialRequirements(raw string, plannedG, plannedOutputG, plannedUnits int64) (map[int64]stockFrozenMaterialRequirement, error) {
	out := map[int64]stockFrozenMaterialRequirement{}
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "[]" || raw == "null" {
		return out, nil
	}
	var rows []stockFrozenMaterialSnapshotRow
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return nil, fmt.Errorf("invalid frozen work order material snapshot: %w", err)
	}
	if plannedOutputG <= 0 {
		plannedOutputG = plannedG
	}
	for _, row := range rows {
		if row.MaterialID <= 0 {
			continue
		}
		unit := strings.TrimSpace(row.Unit)
		if unit == "" {
			unit = "g"
		}
		weightFactor := stockWeightUnitGrams(unit)
		requiredG, requiredUnits := int64(0), int64(0)
		source := strings.ToLower(strings.TrimSpace(row.Source))
		consumeUnit := strings.ToLower(strings.TrimSpace(row.ConsumeUnit))
		if source == "packaging" {
			requiredUnits = plannedUnits
		} else if consumeUnit == "" || consumeUnit == "ratio_pct" {
			ratio := row.RatioPct
			if ratio <= 0 && weightFactor == 0 {
				ratio = 100
			}
			base := float64(plannedG) * ratio / 100
			loss := row.MaterialLossRate
			if loss > 1 {
				loss /= 100
			}
			if row.InputIncludesMaterialLoss {
				loss = 0
			}
			if loss > 0 && loss < 1 {
				base /= 1 - loss
			}
			if weightFactor > 0 {
				requiredG = int64(math.Ceil(base))
			} else {
				requiredUnits = int64(math.Ceil(base))
			}
		} else {
			outputQty := row.OutputQty
			if outputQty <= 0 {
				outputQty = 1
			}
			outputFactor := float64(plannedOutputG)
			if outputWeightFactor := stockWeightUnitGrams(row.OutputUnit); outputWeightFactor > 0 {
				outputFactor /= outputWeightFactor
			}
			outputFactor /= outputQty
			if weightFactor > 0 {
				grams := row.QtyPerUnit * outputFactor * weightFactor
				if consumeWeightFactor := stockWeightUnitGrams(consumeUnit); consumeWeightFactor > 0 {
					grams = row.QtyPerUnit * outputFactor * consumeWeightFactor
				} else {
					switch consumeUnit {
					case "g_per_bag":
						grams = row.QtyPerUnit * float64(plannedUnits)
					case "unit_per_bag":
						grams = row.QtyPerUnit * float64(plannedUnits) * weightFactor
					case "unit_per_box":
						grams = 0
					}
				}
				requiredG = int64(math.Ceil(grams))
			} else {
				qty := row.QtyPerUnit * outputFactor
				switch consumeUnit {
				case "unit_per_bag", "g_per_bag":
					qty = row.QtyPerUnit * float64(plannedUnits)
				case "unit_per_box":
					qty = 0
				}
				requiredUnits = int64(math.Ceil(qty))
			}
		}
		current := out[row.MaterialID]
		current.InventoryUnit = unit
		current.RequiredG += requiredG
		current.RequiredUnits += requiredUnits
		out[row.MaterialID] = current
	}
	return out, nil
}

func stockWeightUnitGrams(unit string) float64 {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "g", "gram", "grams", "克":
		return 1
	case "kg", "kilogram", "kilograms", "千克", "公斤":
		return 1000
	case "lb", "lbs", "pound", "pounds", "磅":
		return 453.59237
	case "oz", "ounce", "ounces", "盎司":
		return 28.349523125
	default:
		return 0
	}
}

func stockQuantityLabel(qtyG, qtyUnits int64, unit string) string {
	unit = strings.TrimSpace(unit)
	if qtyUnits > 0 && qtyG <= 0 {
		if unit == "" {
			unit = "件"
		}
		return strconv.FormatInt(qtyUnits, 10) + unit
	}
	if factor := stockWeightUnitGrams(unit); factor > 0 {
		return strconv.FormatFloat(float64(qtyG)/factor, 'f', -1, 64) + unit
	}
	if unit == "" {
		unit = "g"
	}
	if qtyG > 0 || qtyUnits <= 0 {
		return strconv.FormatInt(qtyG, 10) + unit
	}
	return strconv.FormatInt(qtyUnits, 10) + unit
}

func stockWarehouseLabel(code string) string {
	switch strings.TrimSpace(code) {
	case "raw_materials":
		return "原料仓"
	case "wip":
		return "WIP在制仓"
	case "finished_goods":
		return "成品仓"
	default:
		if strings.TrimSpace(code) == "" {
			return "来源仓"
		}
		return code
	}
}

func stockMaterialDisplayNameTx(ctx context.Context, tx pgx.Tx, schema string, materialID int64, fallback string) (string, error) {
	name := strings.TrimSpace(fallback)
	var storedName string
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(name,'') FROM %s.materials WHERE id=$1`, schema), materialID).Scan(&storedName)
	if err != nil && err != pgx.ErrNoRows {
		return "", err
	}
	if strings.TrimSpace(storedName) != "" {
		name = strings.TrimSpace(storedName)
	}
	if name == "" {
		name = fmt.Sprintf("物料#%d", materialID)
	}
	return name, nil
}

func sameInventoryUnit(a, b string) bool {
	a = strings.ToLower(strings.TrimSpace(a))
	b = strings.ToLower(strings.TrimSpace(b))
	if a == b {
		return true
	}
	aliases := map[string]string{
		"gram": "g", "grams": "g", "克": "g",
		"kilogram": "kg", "kilograms": "kg", "千克": "kg", "公斤": "kg",
		"lbs": "lb", "pound": "lb", "pounds": "lb", "磅": "lb",
		"ounce": "oz", "ounces": "oz", "盎司": "oz",
	}
	if alias := aliases[a]; alias != "" {
		a = alias
	}
	if alias := aliases[b]; alias != "" {
		b = alias
	}
	return a == b
}

func sameFrozenInventoryDimension(currentUnit, frozenUnit string) bool {
	if sameInventoryUnit(currentUnit, frozenUnit) {
		return true
	}
	// Historical work orders freeze the unit text that was current when they
	// were released. Weight quantities themselves are frozen and posted in
	// canonical grams, so g/kg/lb labels remain execution-compatible without
	// rewriting either the work order snapshot or its reservation.
	return stockWeightUnitGrams(currentUnit) > 0 && stockWeightUnitGrams(frozenUnit) > 0
}

func validateMaterialReceiptUnitAndQuantity(materialName, materialUnit, explicitUnit string, qtyG, qtyUnits int64) error {
	materialUnit = strings.TrimSpace(materialUnit)
	explicitUnit = strings.TrimSpace(explicitUnit)
	if materialUnit == "" {
		return fmt.Errorf("物料“%s”的库存单位为空，请先完善物料档案", materialName)
	}
	if explicitUnit != "" && !sameInventoryUnit(explicitUnit, materialUnit) {
		return fmt.Errorf("物料“%s”的入库库存单位必须与物料档案一致：%s", materialName, materialUnit)
	}
	if stockWeightUnitGrams(materialUnit) > 0 {
		if qtyG <= 0 || qtyUnits != 0 {
			return fmt.Errorf("物料“%s”按重量计量，请填写重量数量", materialName)
		}
		return nil
	}
	if qtyUnits <= 0 || qtyG != 0 {
		return fmt.Errorf("物料“%s”按计数计量，请填写计数数量", materialName)
	}
	return nil
}

func eligibleWIPBalanceForWorkOrderTx(ctx context.Context, tx pgx.Tx, schema string, workOrderID, materialID int64) (int64, int64, int64, int64, error) {
	var wipG, wipUnits int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(SUM(l.qty_g),0)::bigint,COALESCE(SUM(l.qty_units),0)::bigint
		FROM %s.material_batch_locations l
		JOIN %s.material_batches b ON b.id=l.material_batch_id
		WHERE l.material_id=$1 AND l.warehouse='wip'
		  AND (l.qty_g>0 OR l.qty_units>0)
		  AND b.status='active'
		  AND (b.remaining_g>0 OR b.remaining_units>0)
		  AND COALESCE(b.quality_status,'unchecked') NOT IN ('hold','reject')
	`, schema, schema), materialID).Scan(&wipG, &wipUnits); err != nil {
		return 0, 0, 0, 0, err
	}
	var reservedG, reservedUnits int64
	hasWorkOrderStatus, err := stockSchemaColumnExistsTx(ctx, tx, schema, "work_orders", "status")
	if err != nil {
		return 0, 0, 0, 0, err
	}
	if hasWorkOrderStatus {
		err = tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT COALESCE(SUM(GREATEST(0,r.reserved_g-r.consumed_g-r.returned_g)),0)::bigint,
			       COALESCE(SUM(GREATEST(0,r.reserved_units-r.consumed_units-r.returned_units)),0)::bigint
			FROM %s.work_order_material_reservations r
			JOIN %s.work_orders wo ON wo.id=r.work_order_id
			WHERE r.material_id=$1 AND r.status='reserved' AND r.work_order_id<>$2
			  AND wo.status IN ('released','running','partially_completed','paused')
		`, schema, schema), materialID, workOrderID).Scan(&reservedG, &reservedUnits)
	} else {
		err = tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT COALESCE(SUM(GREATEST(0,reserved_g-consumed_g-returned_g)),0)::bigint,
			       COALESCE(SUM(GREATEST(0,reserved_units-consumed_units-returned_units)),0)::bigint
			FROM %s.work_order_material_reservations
			WHERE material_id=$1 AND status='reserved' AND work_order_id<>$2
		`, schema), materialID, workOrderID).Scan(&reservedG, &reservedUnits)
	}
	if err != nil {
		return 0, 0, 0, 0, err
	}
	var consumedG, consumedUnits int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(SUM(consumed_g),0)::bigint,COALESCE(SUM(consumed_units),0)::bigint
		FROM %s.work_order_material_reservations
		WHERE work_order_id=$1 AND material_id=$2
	`, schema), workOrderID, materialID).Scan(&consumedG, &consumedUnits); err != nil {
		return 0, 0, 0, 0, err
	}
	return nonnegativeStockQty(wipG - reservedG), nonnegativeStockQty(wipUnits - reservedUnits), consumedG, consumedUnits, nil
}

func nonnegativeStockQty(value int64) int64 {
	if value < 0 {
		return 0
	}
	return value
}

func stockSchemaColumnExistsTx(ctx context.Context, tx pgx.Tx, schema, table, column string) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM information_schema.columns
			WHERE table_schema=$1 AND table_name=$2 AND column_name=$3
		)
	`, schema, table, column).Scan(&exists)
	return exists, err
}

func finishedInventoryQtyIdentityOwnedStockTx(ctx context.Context, tx pgx.Tx, schema string, productID, bomSpecID, specG int64, warehouse string, ownerCustomerID int64) (int64, int64, error) {
	hasOwner, err := stockSchemaColumnExistsTx(ctx, tx, schema, "finished_inventory", "owner_customer_id")
	if err != nil {
		return 0, 0, err
	}
	if hasOwner {
		var units, loose int64
		err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT onhand_units,onhand_loose_g FROM %s.finished_inventory WHERE product_id=$1 AND bom_spec_id=$2 AND spec_g=$3 AND warehouse=$4 AND owner_customer_id=$5 FOR UPDATE`, schema), productID, bomSpecID, specG, warehouse, ownerCustomerID).Scan(&units, &loose)
		if err == pgx.ErrNoRows {
			return 0, 0, nil
		}
		return units, loose, err
	}
	return finishedInventoryIdentityQtyTx(ctx, tx, schema, productID, bomSpecID, specG, warehouse)
}

func upsertFinishedInventoryIdentityOwnedStockTx(ctx context.Context, tx pgx.Tx, schema string, productID, bomSpecID, bomVariantID, specG int64, warehouse string, units, looseG, ownerCustomerID int64) error {
	hasOwner, err := stockSchemaColumnExistsTx(ctx, tx, schema, "finished_inventory", "owner_customer_id")
	if err != nil {
		return err
	}
	if hasOwner {
		_, err = tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.finished_inventory(product_id,bom_spec_id,bom_variant_id,spec_g,warehouse,owner_customer_id,onhand_units,onhand_loose_g,updated_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,now())
			ON CONFLICT (product_id,bom_spec_id,spec_g,warehouse) DO UPDATE SET bom_variant_id=excluded.bom_variant_id,owner_customer_id=excluded.owner_customer_id,onhand_units=excluded.onhand_units,onhand_loose_g=excluded.onhand_loose_g,updated_at=now()
		`, schema), productID, bomSpecID, bomVariantID, specG, warehouse, ownerCustomerID, units, looseG)
		return err
	}
	return upsertFinishedInventoryIdentityTx(ctx, tx, schema, productID, bomSpecID, bomVariantID, specG, warehouse, units, looseG)
}

func (r Repository) postStockDocumentItemTx(ctx context.Context, tx pgx.Tx, detail stockapp.StockDocumentDetail, item *stockapp.StockDocumentItemRow, actor string) error {
	for _, warehouse := range []string{item.FromWarehouse, item.ToWarehouse} {
		if warehouse == "" {
			continue
		}
		if err := r.ensureWarehouseExistsTx(ctx, tx, warehouse); err != nil {
			return err
		}
	}
	if item.ItemType == itemTypeMaterial {
		if detail.Purpose == stockapp.PurposeMaterialReceipt || detail.Purpose == stockapp.PurposeCustomerReceipt {
			return r.postMaterialReceiptItemTx(ctx, tx, detail, item, actor)
		}
		return r.postMaterialMovementItemTx(ctx, tx, detail, item, actor)
	}
	return r.postFinishedItemTx(ctx, tx, detail, item, actor)
}

func (r Repository) postMaterialReceiptItemTx(ctx context.Context, tx pgx.Tx, detail stockapp.StockDocumentDetail, item *stockapp.StockDocumentItemRow, actor string) error {
	isCustomerReceipt := detail.Purpose == stockapp.PurposeCustomerReceipt
	if isCustomerReceipt {
		// Older drafts can contain a cost even though customer-owned material is
		// received on custody and does not become a purchased factory asset.
		item.UnitCost = 0
	}
	if isCustomerReceipt && item.OwnerCustomerID <= 0 {
		return fmt.Errorf("customer receipt owner required")
	}
	if isCustomerReceipt {
		var warehouseCustomerID int64
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(customer_id,0) FROM %s.warehouses WHERE code=$1 AND active=true`, r.schema), item.ToWarehouse).Scan(&warehouseCustomerID); err != nil {
			return err
		}
		if warehouseCustomerID != item.OwnerCustomerID {
			return fmt.Errorf("customer receipt warehouse is not bound to owner customer")
		}
	}
	var materialName, unit string
	var onhandG, onhandUnits int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(name,''),COALESCE(unit,''),onhand_g,onhand_units FROM %s.materials WHERE id=$1 FOR UPDATE`, r.schema), item.MaterialID).
		Scan(&materialName, &unit, &onhandG, &onhandUnits); err != nil {
		if err == pgx.ErrNoRows {
			return fmt.Errorf("material not found")
		}
		return err
	}
	if err := validateMaterialReceiptUnitAndQuantity(materialName, unit, item.InventoryUnit, item.QtyG, item.QtyUnits); err != nil {
		return err
	}
	beforeG, beforeUnits, err := materialWarehouseBalanceTx(ctx, tx, r.schema, item.MaterialID, item.ToWarehouse)
	if err != nil {
		return err
	}
	if !isCustomerReceipt {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.materials SET onhand_g=$2,onhand_units=$3,updated_at=now() WHERE id=$1`, r.schema),
			item.MaterialID, onhandG+item.QtyG, onhandUnits+item.QtyUnits); err != nil {
			return err
		}
	}
	batchCode := fmt.Sprintf("MB-SE-%010d-%03d", detail.ID, item.ID%1000)
	var batchID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.material_batches(
			batch_code,material_id,material_name,supplier,receipt_id,qty_g,qty_units,received_g,
			remaining_g,remaining_units,unit_cost,crop_season,origin,producer_flavor_description,
			status,quality_status,note,received_at,created_at,owner_customer_id
		) VALUES($1,$2,$3,$4,0,$5,$6,$5,$5,$6,$7,$8,$9,$10,'active','unchecked',$11,now(),now(),$12)
		RETURNING id
	`, r.schema), batchCode, item.MaterialID, materialName, item.Supplier, item.QtyG, item.QtyUnits, item.UnitCost,
		item.CropSeason, item.Origin, item.ProducerFlavorDescription, detail.Note, item.OwnerCustomerID).Scan(&batchID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.material_batch_locations(material_batch_id,batch_code,material_id,warehouse,qty_g,qty_units,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,now())
	`, r.schema), batchID, batchCode, item.MaterialID, item.ToWarehouse, item.QtyG, item.QtyUnits); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.stock_batches(
			batch_code,item_type,item_id,item_name,owner_customer_id,spec_g,source_doc_type,source_doc_id,source_batch_id,
			qty_g,qty_units,remaining_g,remaining_units,unit_cost,operator,created_at
		) VALUES($1,$2,$3,$4,$5,0,'stock_entry_item',$6,$7,$8,$9,$8,$9,$10,$11,now())
	`, r.schema), batchCode, itemTypeMaterial, item.MaterialID, materialName, item.OwnerCustomerID, item.ID, detail.EntryNo, item.QtyG, item.QtyUnits, item.UnitCost, actor); err != nil {
		return err
	}
	if err := r.insertStockDocumentAllocationTx(ctx, tx, item.ID, stockapp.StockDocumentBatchAllocation{MaterialBatchID: batchID, BatchCode: batchCode, QtyG: item.QtyG, QtyUnits: item.QtyUnits, UnitCost: item.UnitCost}); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.stock_entry_items SET item_name=$2,inventory_unit=$3,batch_code=$4,total_cost=$5,unit_cost=$6 WHERE id=$1
	`, r.schema), item.ID, materialName, unit, batchCode, stockItemTotalCost(item.QtyG, item.QtyUnits, item.UnitCost), item.UnitCost); err != nil {
		return err
	}
	return insertLedgerTx(ctx, tx, r.schema, ledgerEntry{
		ItemType: itemTypeMaterial, ItemID: item.MaterialID, ItemName: materialName, OwnerCustomerID: item.OwnerCustomerID, Warehouse: item.ToWarehouse,
		SourceDocType: "stock_entry", SourceDocID: detail.ID, SourceBatchCode: batchCode, SourceBatchID: detail.EntryNo,
		BeforeG: beforeG, ChangeG: item.QtyG, AfterG: beforeG + item.QtyG,
		BeforeUnits: beforeUnits, ChangeUnits: item.QtyUnits, AfterUnits: beforeUnits + item.QtyUnits, Operator: actor,
	})
}

type materialMoveAvailability struct {
	BatchID      int64
	BatchCode    string
	AvailableG   int64
	AvailableQty int64
	UnitCost     float64
	Quality      string
}

func (r Repository) postMaterialMovementItemTx(ctx context.Context, tx pgx.Tx, detail stockapp.StockDocumentDetail, item *stockapp.StockDocumentItemRow, actor string) error {
	var materialName, unit string
	var onhandG, onhandUnits int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(name,''),COALESCE(unit,''),onhand_g,onhand_units FROM %s.materials WHERE id=$1 FOR UPDATE`, r.schema), item.MaterialID).
		Scan(&materialName, &unit, &onhandG, &onhandUnits); err != nil {
		if err == pgx.ErrNoRows {
			return fmt.Errorf("material not found")
		}
		return err
	}
	if detail.Purpose == stockapp.PurposeMaterialTransfer {
		if err := validateMaterialReceiptUnitAndQuantity(materialName, unit, item.InventoryUnit, item.QtyG, item.QtyUnits); err != nil {
			return err
		}
	}
	available, blockedG, blockedUnits, err := r.materialMoveAvailabilityTx(ctx, tx, detail, *item)
	if err != nil {
		return err
	}
	requiredG, requiredUnits := item.QtyG, item.QtyUnits
	availableG, availableUnits := int64(0), int64(0)
	for _, row := range available {
		availableG += row.AvailableG
		availableUnits += row.AvailableQty
	}
	allocations := make([]stockapp.StockDocumentBatchAllocation, 0)
	for _, row := range available {
		if requiredG <= 0 && requiredUnits <= 0 {
			break
		}
		takeG := minInt64(requiredG, row.AvailableG)
		takeUnits := minInt64(requiredUnits, row.AvailableQty)
		if takeG <= 0 && takeUnits <= 0 {
			continue
		}
		allocations = append(allocations, stockapp.StockDocumentBatchAllocation{
			MaterialBatchID: row.BatchID, BatchCode: row.BatchCode, QtyG: takeG, QtyUnits: takeUnits, UnitCost: row.UnitCost,
		})
		requiredG -= takeG
		requiredUnits -= takeUnits
	}
	if requiredG > 0 || requiredUnits > 0 {
		warehouseLabel := stockWarehouseLabel(item.FromWarehouse)
		requiredLabel := stockQuantityLabel(item.QtyG, item.QtyUnits, unit)
		availableLabel := stockQuantityLabel(availableG, availableUnits, unit)
		shortageLabel := stockQuantityLabel(
			nonnegativeStockQty(item.QtyG-availableG),
			nonnegativeStockQty(item.QtyUnits-availableUnits),
			unit,
		)
		blockedCanCover := item.QtyG <= availableG+blockedG && item.QtyUnits <= availableUnits+blockedUnits
		if blockedCanCover && (blockedG > 0 || blockedUnits > 0) {
			return fmt.Errorf(
				"%s存在质检冻结且合格库存不足：%s，需领用%s，可用合格库存%s，缺口%s；请先处理质检或更换合格批次",
				warehouseLabel, materialName, requiredLabel, availableLabel, shortageLabel,
			)
		}
		blockedNote := ""
		if blockedG > 0 || blockedUnits > 0 {
			blockedNote = fmt.Sprintf(
				"；另有质检冻结库存%s，解除后仍不足",
				stockQuantityLabel(blockedG, blockedUnits, unit),
			)
		}
		return fmt.Errorf(
			"%s库存不足：%s，需领用%s，可用%s，缺口%s%s",
			warehouseLabel, materialName, requiredLabel, availableLabel, shortageLabel, blockedNote,
		)
	}
	isConsumption := detail.Purpose == stockapp.PurposeMaterialIssue || detail.Purpose == stockapp.PurposeMaterialConsumption
	var weightedCost float64
	for _, alloc := range allocations {
		beforeFromG, beforeFromUnits, err := materialBatchLocationBalanceTx(ctx, tx, r.schema, alloc.MaterialBatchID, item.FromWarehouse)
		if err != nil {
			return err
		}
		if beforeFromG < alloc.QtyG || beforeFromUnits < alloc.QtyUnits {
			return fmt.Errorf(
				"%s库存不足：%s，批次%s需领用%s，当前可用%s",
				stockWarehouseLabel(item.FromWarehouse),
				materialName,
				alloc.BatchCode,
				stockQuantityLabel(alloc.QtyG, alloc.QtyUnits, unit),
				stockQuantityLabel(beforeFromG, beforeFromUnits, unit),
			)
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.material_batch_locations SET qty_g=$3,qty_units=$4,updated_at=now()
			WHERE material_batch_id=$1 AND warehouse=$2
		`, r.schema), alloc.MaterialBatchID, item.FromWarehouse, beforeFromG-alloc.QtyG, beforeFromUnits-alloc.QtyUnits); err != nil {
			return err
		}
		if err := insertLedgerTx(ctx, tx, r.schema, ledgerEntry{
			ItemType: itemTypeMaterial, ItemID: item.MaterialID, ItemName: materialName, OwnerCustomerID: item.OwnerCustomerID, Warehouse: item.FromWarehouse,
			SourceDocType: "stock_entry", SourceDocID: detail.ID, SourceBatchCode: alloc.BatchCode, SourceBatchID: detail.EntryNo,
			BeforeG: beforeFromG, ChangeG: -alloc.QtyG, AfterG: beforeFromG - alloc.QtyG,
			BeforeUnits: beforeFromUnits, ChangeUnits: -alloc.QtyUnits, AfterUnits: beforeFromUnits - alloc.QtyUnits, Operator: actor,
		}); err != nil {
			return err
		}
		if item.ToWarehouse != "" {
			beforeToG, beforeToUnits, err := materialBatchLocationBalanceTx(ctx, tx, r.schema, alloc.MaterialBatchID, item.ToWarehouse)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, fmt.Sprintf(`
				INSERT INTO %s.material_batch_locations(material_batch_id,batch_code,material_id,warehouse,qty_g,qty_units,updated_at)
				VALUES($1,$2,$3,$4,$5,$6,now())
				ON CONFLICT (material_batch_id,warehouse) DO UPDATE SET
					qty_g=material_batch_locations.qty_g+excluded.qty_g,
					qty_units=material_batch_locations.qty_units+excluded.qty_units,
					updated_at=now()
			`, r.schema), alloc.MaterialBatchID, alloc.BatchCode, item.MaterialID, item.ToWarehouse, alloc.QtyG, alloc.QtyUnits); err != nil {
				return err
			}
			if err := insertLedgerTx(ctx, tx, r.schema, ledgerEntry{
				ItemType: itemTypeMaterial, ItemID: item.MaterialID, ItemName: materialName, OwnerCustomerID: item.OwnerCustomerID, Warehouse: item.ToWarehouse,
				SourceDocType: "stock_entry", SourceDocID: detail.ID, SourceBatchCode: alloc.BatchCode, SourceBatchID: detail.EntryNo,
				BeforeG: beforeToG, ChangeG: alloc.QtyG, AfterG: beforeToG + alloc.QtyG,
				BeforeUnits: beforeToUnits, ChangeUnits: alloc.QtyUnits, AfterUnits: beforeToUnits + alloc.QtyUnits, Operator: actor,
			}); err != nil {
				return err
			}
		}
		if isConsumption && isOperationConsumption(ctx, detail.WorkOrderID) {
			if err := consumeOperationProcessingReservationTx(ctx, tx, r.schema, detail.WorkOrderID, alloc.MaterialBatchID, item.MaterialID, item.OwnerCustomerID, item.FromWarehouse, alloc.QtyG, alloc.QtyUnits, false); err != nil {
				return err
			}
		}
		if isConsumption {
			if _, err := tx.Exec(ctx, fmt.Sprintf(`
				UPDATE %s.material_batches
				SET remaining_g=remaining_g-$2,remaining_units=remaining_units-$3,
				    status=CASE WHEN remaining_g-$2<=0 AND remaining_units-$3<=0 THEN 'consumed' ELSE status END
				WHERE id=$1 AND remaining_g >= $2 AND remaining_units >= $3
			`, r.schema), alloc.MaterialBatchID, alloc.QtyG, alloc.QtyUnits); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, fmt.Sprintf(`
				UPDATE %s.stock_batches SET remaining_g=GREATEST(0,remaining_g-$2),remaining_units=GREATEST(0,remaining_units-$3)
				WHERE item_type=$4 AND batch_code=$1
			`, r.schema), alloc.BatchCode, alloc.QtyG, alloc.QtyUnits, itemTypeMaterial); err != nil {
				return err
			}
		}
		if err := r.insertStockDocumentAllocationTx(ctx, tx, item.ID, alloc); err != nil {
			return err
		}
		weightedCost += stockItemTotalCost(alloc.QtyG, alloc.QtyUnits, alloc.UnitCost)
	}
	if isConsumption && (!isOperationConsumption(ctx, detail.WorkOrderID) || item.OwnerCustomerID == 0) {
		if onhandG < item.QtyG || onhandUnits < item.QtyUnits {
			return fmt.Errorf("material onhand insufficient")
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.materials SET onhand_g=$2,onhand_units=$3,updated_at=now() WHERE id=$1`, r.schema),
			item.MaterialID, onhandG-item.QtyG, onhandUnits-item.QtyUnits); err != nil {
			return err
		}
	}
	batchCode := ""
	if len(allocations) == 1 {
		batchCode = allocations[0].BatchCode
	}
	unitCost := item.UnitCost
	if item.QtyG > 0 {
		unitCost = weightedCost / (float64(item.QtyG) / 1000)
	} else if item.QtyUnits > 0 {
		unitCost = weightedCost / float64(item.QtyUnits)
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.stock_entry_items SET item_name=$2,inventory_unit=$3,batch_code=$4,unit_cost=$5,total_cost=$6 WHERE id=$1
	`, r.schema), item.ID, materialName, unit, batchCode, unitCost, weightedCost)
	return err
}

func (r Repository) materialMoveAvailabilityTx(ctx context.Context, tx pgx.Tx, detail stockapp.StockDocumentDetail, item stockapp.StockDocumentItemRow) ([]materialMoveAvailability, int64, int64, error) {
	if detail.Purpose == stockapp.PurposeMaterialTransfer {
		unbound, err := hasUnboundTransferReservationTx(ctx, tx, r.schema, item.MaterialID, item.OwnerCustomerID, item.FromWarehouse, false)
		if err != nil {
			return nil, 0, 0, err
		}
		if unbound {
			return nil, 0, 0, fmt.Errorf("存在未绑定批次的预留，请先核对")
		}
	}
	modern, err := automaticPickingWorkOrderTx(ctx, tx, r.schema, detail.WorkOrderID)
	if err != nil {
		return nil, 0, 0, err
	}
	args := []any{item.MaterialID, item.FromWarehouse}
	args = append(args, item.OwnerCustomerID)
	batchFilter := fmt.Sprintf(" AND COALESCE(b.owner_customer_id,0)=$%d", len(args))
	if item.BatchCode != "" {
		args = append(args, item.BatchCode)
		batchFilter += fmt.Sprintf(" AND b.batch_code=$%d", len(args))
	}
	workFilter := ""
	if detail.WorkOrderID > 0 && !isOperationConsumption(ctx, detail.WorkOrderID) && (detail.IsReturn || detail.Purpose == stockapp.PurposeMaterialConsumption) {
		args = append(args, detail.WorkOrderID)
		workFilter = fmt.Sprintf(`
			AND l.material_batch_id IN (
				SELECT a.material_batch_id
				FROM %s.stock_entry_batch_allocations a
				JOIN %s.stock_entry_items si ON si.id=a.stock_entry_item_id
				JOIN %s.stock_entries se ON se.id=si.stock_entry_id
				WHERE se.work_order_id=$%d AND se.status='submitted' AND si.material_id=$1
				GROUP BY a.material_batch_id
				HAVING SUM(CASE WHEN se.purpose='material_transfer_for_manufacture' AND se.is_return=false THEN a.qty_g ELSE 0 END)
				     - SUM(CASE WHEN (se.purpose='material_transfer_for_manufacture' AND se.is_return=true)
				                    OR se.purpose='material_consumption_for_manufacture' THEN a.qty_g ELSE 0 END) > 0
				    OR SUM(CASE WHEN se.purpose='material_transfer_for_manufacture' AND se.is_return=false THEN a.qty_units ELSE 0 END)
				     - SUM(CASE WHEN (se.purpose='material_transfer_for_manufacture' AND se.is_return=true)
				                    OR se.purpose='material_consumption_for_manufacture' THEN a.qty_units ELSE 0 END) > 0
			)
		`, r.schema, r.schema, r.schema, len(args))
	}
	if modern && detail.WorkOrderID > 0 && !isOperationConsumption(ctx, detail.WorkOrderID) && (detail.IsReturn || detail.Purpose == stockapp.PurposeMaterialConsumption) {
		workFilter = fmt.Sprintf(`AND EXISTS(SELECT 1 FROM %s.work_order_material_reservation_batches rb WHERE rb.work_order_id=$%d AND rb.material_batch_id=b.id AND rb.warehouse=l.warehouse AND rb.owner_customer_id=b.owner_customer_id AND rb.status='reserved')`, r.schema, len(args))
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT b.id,b.batch_code,l.qty_g,l.qty_units,COALESCE(b.unit_cost,0)::float8,COALESCE(b.quality_status,'unchecked')
		FROM %s.material_batch_locations l
		JOIN %s.material_batches b ON b.id=l.material_batch_id
		WHERE l.material_id=$1 AND l.warehouse=$2
		  AND (l.qty_g>0 OR l.qty_units>0) AND b.status='active'
		  %s %s
		ORDER BY b.received_at,b.id
		FOR UPDATE OF l,b
	`, r.schema, r.schema, batchFilter, workFilter), args...)
	if err != nil {
		return nil, 0, 0, err
	}
	defer rows.Close()
	out := make([]materialMoveAvailability, 0)
	blockedRows := make([]materialMoveAvailability, 0)
	for rows.Next() {
		var row materialMoveAvailability
		if err := rows.Scan(&row.BatchID, &row.BatchCode, &row.AvailableG, &row.AvailableQty, &row.UnitCost, &row.Quality); err != nil {
			return nil, 0, 0, err
		}
		if row.Quality == "hold" || row.Quality == "reject" {
			blockedRows = append(blockedRows, row)
			continue
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, 0, err
	}
	// pgx cannot execute another statement on the same transaction connection
	// while this result set is still open. Material return/consumption needs a
	// second query to cap each batch by what the same work order actually
	// received, so close the FIFO cursor before calculating those caps.
	rows.Close()
	if detail.Purpose == stockapp.PurposeMaterialTransfer {
		processingItem, err := processingPlanTransferItemTx(ctx, tx, r.schema, detail, item)
		if err != nil {
			return nil, 0, 0, err
		}
		for index := range out {
			g, n, err := transferReservedTx(ctx, tx, r.schema, out[index].BatchID, item.MaterialID, item.OwnerCustomerID, item.FromWarehouse, false, processingItem)
			if err != nil {
				return nil, 0, 0, err
			}
			out[index].AvailableG = nonnegativeStockQty(out[index].AvailableG - g)
			out[index].AvailableQty = nonnegativeStockQty(out[index].AvailableQty - n)
		}
	}
	if (modern && detail.WorkOrderID > 0 && detail.Purpose == stockapp.PurposeMaterialTransferForManufacture && !detail.IsReturn) || isOperationConsumption(ctx, detail.WorkOrderID) {
		var limits map[int64]RoastBatchLimit
		if isOperationConsumption(ctx, detail.WorkOrderID) {
			limits, err = RoastBatchLimitsTx(ctx, tx, r.schema, detail.WorkOrderID, "material", item.MaterialID, item.OwnerCustomerID, item.FromWarehouse)
			if err != nil {
				return nil, 0, 0, err
			}
		}
		for index := range out {
			var reservedG, reservedUnits int64
			if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(SUM(GREATEST(0,b.reserved_g-b.consumed_g-b.returned_g)),0)::bigint,
 COALESCE(SUM(GREATEST(0,b.reserved_units-b.consumed_units-b.returned_units)),0)::bigint
 FROM %[1]s.work_order_material_reservation_batches b JOIN %[1]s.work_order_material_reservations r ON r.id=b.reservation_id
 WHERE b.material_batch_id=$1 AND b.warehouse=$2 AND b.owner_customer_id=$3 AND b.work_order_id<>$4 AND b.status='reserved' AND r.status='reserved'`, r.schema), out[index].BatchID, item.FromWarehouse, item.OwnerCustomerID, detail.WorkOrderID).Scan(&reservedG, &reservedUnits); err != nil {
				return nil, 0, 0, err
			}
			if isOperationConsumption(ctx, detail.WorkOrderID) {
				cpG, cpN, e := operationOtherProcessingReservedTx(ctx, tx, r.schema, detail.WorkOrderID, out[index].BatchID, item.MaterialID, item.OwnerCustomerID, item.FromWarehouse, false)
				if e != nil {
					return nil, 0, 0, e
				}
				reservedG += cpG
				reservedUnits += cpN
			}
			out[index].AvailableG = nonnegativeStockQty(out[index].AvailableG - reservedG)
			out[index].AvailableQty = nonnegativeStockQty(out[index].AvailableQty - reservedUnits)
			if limits != nil {
				limit := limits[out[index].BatchID]
				out[index].AvailableG = min(out[index].AvailableG, limit.G)
				out[index].AvailableQty = min(out[index].AvailableQty, limit.Units)
			}
		}
	}
	if detail.WorkOrderID > 0 && !isOperationConsumption(ctx, detail.WorkOrderID) && (detail.IsReturn || detail.Purpose == stockapp.PurposeMaterialConsumption) {
		capToWorkOrderBalance := func(row *materialMoveAvailability) error {
			var allowedG, allowedUnits int64
			if modern {
				if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(SUM(GREATEST(0,reserved_g-consumed_g-returned_g)),0)::bigint,COALESCE(SUM(GREATEST(0,reserved_units-consumed_units-returned_units)),0)::bigint FROM %s.work_order_material_reservation_batches WHERE work_order_id=$1 AND material_batch_id=$2 AND warehouse=$3 AND owner_customer_id=$4 AND status='reserved'`, r.schema), detail.WorkOrderID, row.BatchID, item.FromWarehouse, item.OwnerCustomerID).Scan(&allowedG, &allowedUnits); err != nil {
					return err
				}
				row.AvailableG = minInt64(row.AvailableG, allowedG)
				row.AvailableQty = minInt64(row.AvailableQty, allowedUnits)
				return nil
			}
			if err := tx.QueryRow(ctx, fmt.Sprintf(`
				SELECT
					COALESCE(SUM(CASE WHEN se.purpose='material_transfer_for_manufacture' AND se.is_return=false THEN a.qty_g ELSE 0 END),0)
					- COALESCE(SUM(CASE WHEN (se.purpose='material_transfer_for_manufacture' AND se.is_return=true)
					                        OR se.purpose='material_consumption_for_manufacture' THEN a.qty_g ELSE 0 END),0),
					COALESCE(SUM(CASE WHEN se.purpose='material_transfer_for_manufacture' AND se.is_return=false THEN a.qty_units ELSE 0 END),0)
					- COALESCE(SUM(CASE WHEN (se.purpose='material_transfer_for_manufacture' AND se.is_return=true)
					                        OR se.purpose='material_consumption_for_manufacture' THEN a.qty_units ELSE 0 END),0)
				FROM %s.stock_entry_batch_allocations a
				JOIN %s.stock_entry_items si ON si.id=a.stock_entry_item_id
				JOIN %s.stock_entries se ON se.id=si.stock_entry_id
				WHERE se.work_order_id=$1 AND se.status='submitted' AND si.material_id=$2 AND a.material_batch_id=$3
			`, r.schema, r.schema, r.schema), detail.WorkOrderID, item.MaterialID, row.BatchID).Scan(&allowedG, &allowedUnits); err != nil {
				return err
			}
			row.AvailableG = minInt64(row.AvailableG, allowedG)
			row.AvailableQty = minInt64(row.AvailableQty, allowedUnits)
			return nil
		}
		for index := range out {
			if err := capToWorkOrderBalance(&out[index]); err != nil {
				return nil, 0, 0, err
			}
		}
		for index := range blockedRows {
			if err := capToWorkOrderBalance(&blockedRows[index]); err != nil {
				return nil, 0, 0, err
			}
		}
	}
	var blockedG, blockedUnits int64
	if isOperationConsumption(ctx, detail.WorkOrderID) {
		reserved, free := []materialMoveAvailability{}, []materialMoveAvailability{}
		for _, row := range out {
			var ownG, ownN int64
			if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(SUM(GREATEST(0,reserved_g-consumed_g-returned_g)),0)::bigint,COALESCE(SUM(GREATEST(0,reserved_units-consumed_units-returned_units)),0)::bigint FROM %s.work_order_material_reservation_batches WHERE work_order_id=$1 AND material_batch_id=$2 AND warehouse=$3 AND owner_customer_id=$4 AND status='reserved'`, r.schema), detail.WorkOrderID, row.BatchID, item.FromWarehouse, item.OwnerCustomerID).Scan(&ownG, &ownN); err != nil {
				return nil, 0, 0, err
			}
			first := row
			first.AvailableG = minInt64(ownG, row.AvailableG)
			first.AvailableQty = minInt64(ownN, row.AvailableQty)
			if first.AvailableG > 0 || first.AvailableQty > 0 {
				reserved = append(reserved, first)
			}
			row.AvailableG -= first.AvailableG
			row.AvailableQty -= first.AvailableQty
			if row.AvailableG > 0 || row.AvailableQty > 0 {
				free = append(free, row)
			}
		}
		out = append(reserved, free...)
	}
	for _, row := range blockedRows {
		blockedG += row.AvailableG
		blockedUnits += row.AvailableQty
	}
	return out, blockedG, blockedUnits, nil
}

func (r Repository) postFinishedItemTx(ctx context.Context, tx pgx.Tx, detail stockapp.StockDocumentDetail, item *stockapp.StockDocumentItemRow, actor string) error {
	if isOperationConsumption(ctx, detail.WorkOrderID) && detail.Purpose == stockapp.PurposeMaterialConsumption {
		return r.consumeOperationProductTx(ctx, tx, detail, item, actor)
	}
	if detail.Purpose == stockapp.PurposeMaterialTransferForManufacture {
		modern, err := automaticPickingWorkOrderTx(ctx, tx, r.schema, detail.WorkOrderID)
		if err != nil {
			return err
		}
		if modern {
			return r.postSelectedProductTransferTx(ctx, tx, detail, item, actor, 1)
		}
	}
	ownerCustomerID := item.OwnerCustomerID
	targetOwnerCustomerID := ownerCustomerID
	if detail.Purpose == stockapp.PurposeMaterialTransfer {
		targetOwnerCustomerID = effectiveTransferOwner(*item)
	}
	if detail.WorkOrderID > 0 {
		if hasCustomer, err := stockSchemaColumnExistsTx(ctx, tx, r.schema, "work_orders", "customer_id"); err != nil {
			return err
		} else if hasCustomer {
			_ = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(customer_id,0) FROM %s.work_orders WHERE id=$1`, r.schema), detail.WorkOrderID).Scan(&ownerCustomerID)
		}
	}
	var productName string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(name,'') FROM %s.products WHERE id=$1`, r.schema), item.ProductID).Scan(&productName); err != nil {
		if err == pgx.ErrNoRows {
			return fmt.Errorf("product not found")
		}
		return err
	}
	canonical := item.BomSpecID > 0
	if err := postgresinfra.LockFinishedInventoryIdentityTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.SpecG); err != nil {
		return err
	}
	if detail.Purpose == stockapp.PurposeMaterialTransfer {
		processingItem, err := processingPlanTransferItemTx(ctx, tx, r.schema, detail, *item)
		if err != nil {
			return err
		}
		convertGreen, err := isCustomerGreenTransferTx(ctx, tx, r.schema, item.ProductID, item.OwnerCustomerID, item.FromWarehouse, item.ToWarehouse)
		if err != nil {
			return err
		}
		if err := validateFinishedTransferBatchTx(ctx, tx, r.schema, *item, convertGreen, processingItem); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT set_config('kferp.stock_transfer_item_id', $1, true)", fmt.Sprint(item.ID)); err != nil {
			return err
		}
		defer func() { _, _ = tx.Exec(ctx, "SELECT set_config('kferp.stock_transfer_item_id', '', true)") }()
		if convertGreen {
			return r.postGreenTransferTx(ctx, tx, detail, item, actor)
		}
	}
	if detail.Purpose == stockapp.PurposeMaterialTransfer && canonical && stockWeightUnitGrams(item.InventoryUnit) > 0 {
		return r.postSelectedProductTransferTx(ctx, tx, detail, item, actor, 1)
	}
	totalG, units, looseG := int64(0), item.QtyUnits, item.QtyG
	if !canonical {
		specG := item.SpecG
		if specG <= 0 {
			return fmt.Errorf("finished product specification required")
		}
		totalG = item.QtyUnits*specG + item.QtyG
		if detail.Purpose != stockapp.PurposeMaterialTransfer {
			units, looseG = totalG/specG, totalG%specG
		}
	}
	if detail.Purpose == stockapp.PurposeCustomerReceipt {
		ownerCustomerID := item.OwnerCustomerID
		if ownerCustomerID <= 0 {
			return fmt.Errorf("customer receipt owner required")
		}
		var warehouseCustomerID int64
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(customer_id,0) FROM %s.warehouses WHERE code=$1 AND active=true`, r.schema), item.ToWarehouse).Scan(&warehouseCustomerID); err != nil {
			return err
		}
		if warehouseCustomerID != ownerCustomerID {
			return fmt.Errorf("customer receipt warehouse is not bound to owner customer")
		}
		beforeUnits, beforeLoose, err := finishedInventoryQtyIdentityOwnedStockTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.SpecG, item.ToWarehouse, ownerCustomerID)
		if err != nil {
			return err
		}
		afterUnits, afterLoose := beforeUnits+units, int64(0)
		if !canonical {
			afterUnits, afterLoose, _, err = normalizeFinishedQty(item.SpecG, beforeUnits+units, beforeLoose+looseG)
			if err != nil {
				return err
			}
		}
		if err := upsertFinishedInventoryIdentityOwnedStockTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.BomVariantID, item.SpecG, item.ToWarehouse, afterUnits, afterLoose, ownerCustomerID); err != nil {
			return err
		}
		batchCode := fmt.Sprintf("FP-SE-%010d-%03d", detail.ID, item.ID%1000)
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.stock_batches(
				batch_code,item_type,item_id,item_name,owner_customer_id,spec_g,bom_spec_id,bom_variant_id,source_doc_type,source_doc_id,source_batch_id,
				qty_g,qty_units,remaining_g,remaining_units,unit_cost,operator,created_at
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'stock_entry_item',$9,$10,$11,$12,$11,$12,$13,$14,now())
		`, r.schema), batchCode, itemTypeFinishedProduct, item.ProductID, productName, ownerCustomerID, item.SpecG, item.BomSpecID, item.BomVariantID, item.ID, detail.EntryNo, totalG, units, item.UnitCost, actor); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.stock_entry_items SET item_name=$2,batch_code=$3,total_cost=$4 WHERE id=$1`, r.schema), item.ID, productName, batchCode, stockItemTotalCost(totalG, units, item.UnitCost)); err != nil {
			return err
		}
		beforeG, afterG := beforeUnits*item.SpecG+beforeLoose, afterUnits*item.SpecG+afterLoose
		if canonical {
			beforeG, afterG = 0, 0
		}
		return insertLedgerTx(ctx, tx, r.schema, ledgerEntry{
			ItemType: itemTypeFinishedProduct, ItemID: item.ProductID, ItemName: productName, OwnerCustomerID: ownerCustomerID, SpecG: item.SpecG, BomSpecID: item.BomSpecID, BomVariantID: item.BomVariantID, Warehouse: item.ToWarehouse,
			SourceDocType: "stock_entry", SourceDocID: detail.ID, SourceBatchCode: batchCode, SourceBatchID: detail.EntryNo,
			BeforeG: beforeG, ChangeG: totalG, AfterG: afterG, BeforeUnits: beforeUnits, ChangeUnits: afterUnits - beforeUnits, AfterUnits: afterUnits, Operator: actor,
		})
	}
	if detail.Purpose == stockapp.PurposeManufacture {
		var woProductID, woSpecG, woBomSpecID, woBomVariantID int64
		hasBomSpec, err := stockSchemaColumnExistsTx(ctx, tx, r.schema, "work_orders", "bom_spec_id")
		if err != nil {
			return err
		}
		if hasBomSpec {
			err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT product_id,spec_g,bom_spec_id,bom_variant_id FROM %s.work_orders WHERE id=$1 FOR UPDATE`, r.schema), detail.WorkOrderID).Scan(&woProductID, &woSpecG, &woBomSpecID, &woBomVariantID)
		} else {
			err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT product_id,spec_g FROM %s.work_orders WHERE id=$1 FOR UPDATE`, r.schema), detail.WorkOrderID).Scan(&woProductID, &woSpecG)
		}
		if err != nil {
			return err
		}
		if woProductID != item.ProductID || woBomSpecID != item.BomSpecID || woBomVariantID != item.BomVariantID || (woBomSpecID == 0 && woSpecG > 0 && item.SpecG > 0 && woSpecG != item.SpecG) {
			return fmt.Errorf("finished product does not match work order")
		}
		beforeUnits, beforeLoose, err := finishedInventoryQtyIdentityOwnedStockTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.SpecG, item.ToWarehouse, ownerCustomerID)
		if err != nil {
			return err
		}
		afterUnits, afterLoose := beforeUnits+units, int64(0)
		if !canonical {
			afterUnits, afterLoose, _, err = normalizeFinishedQty(item.SpecG, beforeUnits+units, beforeLoose+looseG)
			if err != nil {
				return err
			}
		}
		if err := upsertFinishedInventoryIdentityOwnedStockTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.BomVariantID, item.SpecG, item.ToWarehouse, afterUnits, afterLoose, ownerCustomerID); err != nil {
			return err
		}
		batchCode := fmt.Sprintf("FP-SE-%010d-%03d", detail.ID, item.ID%1000)
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.stock_batches(
				batch_code,item_type,item_id,item_name,owner_customer_id,spec_g,bom_spec_id,bom_variant_id,source_doc_type,source_doc_id,source_batch_id,
				qty_g,qty_units,remaining_g,remaining_units,unit_cost,operator,created_at
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'stock_entry_item',$9,$10,$11,$12,$11,$12,$13,$14,now())
		`, r.schema), batchCode, itemTypeFinishedProduct, item.ProductID, productName, ownerCustomerID, item.SpecG, item.BomSpecID, item.BomVariantID, item.ID, detail.EntryNo, totalG, units, item.UnitCost, actor); err != nil {
			return err
		}
		unknownCost, err := r.workOrderCostUnavailableTx(ctx, tx, detail.WorkOrderID)
		if err != nil {
			return err
		}
		if unknownCost {
			if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.stock_batches SET cost_unavailable=true WHERE batch_code=$1`, r.schema), batchCode); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.stock_entry_items SET item_name=$2,batch_code=$3,total_cost=$4 WHERE id=$1`, r.schema),
			item.ID, productName, batchCode, stockItemTotalCost(totalG, units, item.UnitCost)); err != nil {
			return err
		}
		beforeG, afterG := beforeUnits*item.SpecG+beforeLoose, afterUnits*item.SpecG+afterLoose
		if canonical {
			beforeG, afterG = 0, 0
		}
		if err := insertLedgerTx(ctx, tx, r.schema, ledgerEntry{
			ItemType: itemTypeFinishedProduct, ItemID: item.ProductID, ItemName: productName, OwnerCustomerID: ownerCustomerID, SpecG: item.SpecG, BomSpecID: item.BomSpecID, BomVariantID: item.BomVariantID, Warehouse: item.ToWarehouse,
			SourceDocType: "stock_entry", SourceDocID: detail.ID, SourceBatchCode: batchCode, SourceBatchID: detail.EntryNo,
			BeforeG: beforeG, ChangeG: totalG, AfterG: afterG,
			BeforeUnits: beforeUnits, ChangeUnits: afterUnits - beforeUnits, AfterUnits: afterUnits, Operator: actor,
		}); err != nil {
			return err
		}
		return nil
	}
	if item.FromWarehouse == "" || item.ToWarehouse == "" {
		return fmt.Errorf("finished product transfer requires from/to warehouse")
	}
	beforeFromUnits, beforeFromLoose, err := finishedInventoryQtyIdentityOwnedStockTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.SpecG, item.FromWarehouse, ownerCustomerID)
	if err != nil {
		return err
	}
	if !canonical {
		batchUnits, batchG, err := finishedInventoryBatchQtyTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.SpecG, item.FromWarehouse)
		if err != nil {
			return err
		}
		if batchUnits > 0 || batchG > 0 {
			summaryG := beforeFromUnits*item.SpecG + beforeFromLoose
			if batchG != summaryG {
				return fmt.Errorf("finished stock batch balance does not match summary in %s", item.FromWarehouse)
			}
			beforeFromUnits = batchUnits
			beforeFromLoose = batchG - batchUnits*item.SpecG
			if beforeFromLoose < 0 {
				return fmt.Errorf("finished stock batch grams are below packed-unit grams in %s", item.FromWarehouse)
			}
		}
	}
	beforeFromG := beforeFromUnits*item.SpecG + beforeFromLoose
	if (canonical && beforeFromUnits < units) || (!canonical && beforeFromG < totalG) {
		return fmt.Errorf("finished product stock insufficient in %s", item.FromWarehouse)
	}
	afterFromUnits, afterFromLoose := beforeFromUnits-units, int64(0)
	if !canonical {
		afterFromUnits, afterFromLoose = beforeFromUnits-units, beforeFromLoose-looseG
	}
	beforeToUnits, beforeToLoose, err := finishedInventoryQtyIdentityOwnedStockTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.SpecG, item.ToWarehouse, targetOwnerCustomerID)
	if err != nil {
		return err
	}
	if !canonical {
		batchUnits, batchG, err := finishedInventoryBatchQtyTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.SpecG, item.ToWarehouse)
		if err != nil {
			return err
		}
		if batchUnits > 0 || batchG > 0 {
			summaryG := beforeToUnits*item.SpecG + beforeToLoose
			if batchG != summaryG {
				return fmt.Errorf("finished stock batch balance does not match summary in %s", item.ToWarehouse)
			}
			beforeToUnits = batchUnits
			beforeToLoose = batchG - batchUnits*item.SpecG
			if beforeToLoose < 0 {
				return fmt.Errorf("finished stock batch grams are below packed-unit grams in %s", item.ToWarehouse)
			}
		}
	}
	afterToUnits, afterToLoose := beforeToUnits+units, int64(0)
	if !canonical {
		afterToUnits, afterToLoose = beforeToUnits+units, beforeToLoose+looseG
	}
	if err := upsertFinishedInventoryIdentityOwnedStockTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.BomVariantID, item.SpecG, item.FromWarehouse, afterFromUnits, afterFromLoose, ownerCustomerID); err != nil {
		return err
	}
	if err := upsertFinishedInventoryIdentityOwnedStockTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.BomVariantID, item.SpecG, item.ToWarehouse, afterToUnits, afterToLoose, targetOwnerCustomerID); err != nil {
		return err
	}
	if canonical {
		batchCode, err := r.moveCanonicalFinishedBatchesTx(ctx, tx, detail, *item, productName, units, beforeFromUnits, beforeToUnits, targetOwnerCustomerID, actor)
		if err != nil {
			return err
		}
		item.BatchCode = batchCode
		return nil
	}
	beforeToG := beforeToUnits*item.SpecG + beforeToLoose
	batchCode, err := r.moveLegacyFinishedBatchesTx(ctx, tx, detail, *item, productName, ownerCustomerID,
		totalG, units, beforeFromUnits, beforeToUnits, beforeFromG, beforeToG, actor)
	if err != nil {
		return err
	}
	item.BatchCode = batchCode
	return nil
}

type canonicalFinishedBatchMove struct {
	SourceBatchID   int64
	SourceBatchCode string
	TargetBatchID   int64
	TargetBatchCode string
	BomVariantID    int64
	QtyUnits        int64
	UnitCost        float64
	QualityStatus   string
}

type legacyFinishedBatchMove struct {
	SourceBatchID   int64
	SourceBatchCode string
	TargetBatchID   int64
	TargetBatchCode string
	BomVariantID    int64
	RemainingG      int64
	RemainingUnits  int64
	QtyG            int64
	QtyUnits        int64
	UnitCost        float64
	QualityStatus   string
}

func (r Repository) moveCanonicalFinishedBatchesTx(
	ctx context.Context,
	tx pgx.Tx,
	detail stockapp.StockDocumentDetail,
	item stockapp.StockDocumentItemRow,
	productName string,
	units int64,
	beforeFromUnits int64,
	beforeToUnits int64,
	targetOwnerCustomerID int64,
	actor string,
) (string, error) {
	selectedBatch := ""
	if detail.Purpose == stockapp.PurposeMaterialTransfer {
		selectedBatch = item.BatchCode
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT b.id,b.batch_code,b.bom_variant_id,b.remaining_units,COALESCE(b.unit_cost,0)::float8,
		       COALESCE(b.quality_status,'unchecked')
		FROM %s.stock_batches b
		LEFT JOIN LATERAL (
			SELECT l.warehouse
			FROM %s.stock_ledger_entries l
			WHERE l.source_batch_code=b.batch_code
			  AND l.item_type=b.item_type
			  AND l.item_id=b.item_id
			  AND l.bom_spec_id=b.bom_spec_id
			ORDER BY l.id DESC
			LIMIT 1
		) last_ledger ON true
		WHERE b.item_type='finished_product'
		  AND b.item_id=$1 AND b.bom_spec_id=$2 AND b.spec_g=0
		  AND b.remaining_units>0
		  AND COALESCE(b.quality_status,'unchecked') NOT IN ('hold','reject')
		  AND COALESCE(last_ledger.warehouse,'finished_goods')=$3
		  AND ($4='' OR b.batch_code=$4) AND b.owner_customer_id=$5
		ORDER BY b.created_at,b.id
		FOR UPDATE OF b
	`, r.schema, r.schema), item.ProductID, item.BomSpecID, item.FromWarehouse, selectedBatch, item.OwnerCustomerID)
	if err != nil {
		return "", err
	}
	moves := make([]canonicalFinishedBatchMove, 0)
	remaining := units
	for rows.Next() && remaining > 0 {
		var source canonicalFinishedBatchMove
		var available int64
		if err := rows.Scan(&source.SourceBatchID, &source.SourceBatchCode, &source.BomVariantID, &available, &source.UnitCost, &source.QualityStatus); err != nil {
			rows.Close()
			return "", err
		}
		source.QtyUnits = minInt64(available, remaining)
		remaining -= source.QtyUnits
		moves = append(moves, source)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return "", err
	}
	rows.Close()
	if remaining > 0 {
		return "", fmt.Errorf("finished product stock is blocked by quality status or batch location in %s", item.FromWarehouse)
	}

	sourceRolling, targetRolling := beforeFromUnits, beforeToUnits
	firstTargetBatchCode := ""
	weightedCost := float64(0)
	for index := range moves {
		move := &moves[index]
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.stock_batches
			SET remaining_units=remaining_units-$2
			WHERE id=$1 AND remaining_units>=$2
		`, r.schema), move.SourceBatchID, move.QtyUnits); err != nil {
			return "", err
		}
		var moveID int64
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			INSERT INTO %s.stock_entry_finished_batch_moves(
				stock_entry_id,stock_entry_item_id,source_batch_id,source_batch_code,
				bom_spec_id,bom_variant_id,spec_g,qty_g,qty_units
			) VALUES($1,$2,$3,$4,$5,$6,0,0,$7)
			RETURNING id
		`, r.schema), detail.ID, item.ID, move.SourceBatchID, move.SourceBatchCode,
			item.BomSpecID, move.BomVariantID, move.QtyUnits).Scan(&moveID); err != nil {
			return "", err
		}
		move.TargetBatchCode = fmt.Sprintf("FP-MOVE-%010d", moveID)
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			INSERT INTO %s.stock_batches(
				batch_code,item_type,item_id,item_name,bom_spec_id,bom_variant_id,spec_g,owner_customer_id,
				source_doc_type,source_doc_id,source_batch_id,qty_g,qty_units,remaining_g,remaining_units,
				unit_cost,quality_status,operator,created_at
			) VALUES($1,'finished_product',$2,$3,$4,$5,0,$12,'stock_entry_transfer',$6,$7,0,$8,0,$8,$9,$10,$11,now())
			RETURNING id
		`, r.schema), move.TargetBatchCode, item.ProductID, productName, item.BomSpecID, move.BomVariantID,
			moveID, move.SourceBatchCode, move.QtyUnits, move.UnitCost, move.QualityStatus, actor, targetOwnerCustomerID).Scan(&move.TargetBatchID); err != nil {
			return "", err
		}
		if err := r.copyStockBatchCostAvailabilityTx(ctx, tx, move.SourceBatchID, move.TargetBatchID); err != nil {
			return "", err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.stock_entry_finished_batch_moves
			SET target_batch_id=$2,target_batch_code=$3
			WHERE id=$1
		`, r.schema), moveID, move.TargetBatchID, move.TargetBatchCode); err != nil {
			return "", err
		}
		if firstTargetBatchCode == "" {
			firstTargetBatchCode = move.TargetBatchCode
		}
		if err := insertLedgerTx(ctx, tx, r.schema, ledgerEntry{
			ItemType: itemTypeFinishedProduct, ItemID: item.ProductID, ItemName: productName, OwnerCustomerID: item.OwnerCustomerID,
			BomSpecID: item.BomSpecID, BomVariantID: item.BomVariantID, Warehouse: item.FromWarehouse,
			SourceDocType: "stock_entry", SourceDocID: detail.ID, SourceBatchCode: move.SourceBatchCode, SourceBatchID: detail.EntryNo,
			BeforeUnits: sourceRolling, ChangeUnits: -move.QtyUnits, AfterUnits: sourceRolling - move.QtyUnits, Operator: actor,
		}); err != nil {
			return "", err
		}
		sourceRolling -= move.QtyUnits
		if err := insertLedgerTx(ctx, tx, r.schema, ledgerEntry{
			ItemType: itemTypeFinishedProduct, ItemID: item.ProductID, ItemName: productName, OwnerCustomerID: targetOwnerCustomerID,
			BomSpecID: item.BomSpecID, BomVariantID: item.BomVariantID, Warehouse: item.ToWarehouse,
			SourceDocType: "stock_entry", SourceDocID: detail.ID, SourceBatchCode: move.TargetBatchCode, SourceBatchID: detail.EntryNo,
			BeforeUnits: targetRolling, ChangeUnits: move.QtyUnits, AfterUnits: targetRolling + move.QtyUnits, Operator: actor,
		}); err != nil {
			return "", err
		}
		targetRolling += move.QtyUnits
		weightedCost += float64(move.QtyUnits) * move.UnitCost
	}
	unitCost := float64(0)
	if units > 0 {
		unitCost = weightedCost / float64(units)
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.stock_entry_items
		SET item_name=$2,batch_code=$3,unit_cost=$4,total_cost=$5
		WHERE id=$1
	`, r.schema), item.ID, productName, firstTargetBatchCode, unitCost, weightedCost); err != nil {
		return "", err
	}
	return firstTargetBatchCode, nil
}

func (r Repository) moveLegacyFinishedBatchesTx(
	ctx context.Context,
	tx pgx.Tx,
	detail stockapp.StockDocumentDetail,
	item stockapp.StockDocumentItemRow,
	productName string,
	ownerCustomerID int64,
	totalG, units int64,
	beforeFromUnits, beforeToUnits int64,
	beforeFromG, beforeToG int64,
	actor string,
) (string, error) {
	selectedBatch := ""
	if detail.Purpose == stockapp.PurposeMaterialTransfer {
		selectedBatch = item.BatchCode
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT b.id,b.batch_code,b.bom_variant_id,b.remaining_g,b.remaining_units,
		       COALESCE(b.unit_cost,0)::float8,COALESCE(b.quality_status,'unchecked')
		FROM %s.stock_batches b
		LEFT JOIN LATERAL (
			SELECT l.warehouse
			FROM %s.stock_ledger_entries l
			WHERE l.source_batch_code=b.batch_code
			  AND l.item_type=b.item_type AND l.item_id=b.item_id
			  AND l.bom_spec_id=b.bom_spec_id AND l.spec_g=b.spec_g
			ORDER BY l.id DESC LIMIT 1
		) last_ledger ON true
		WHERE b.item_type='finished_product' AND b.item_id=$1 AND b.bom_spec_id=0 AND b.spec_g=$2
		  AND (b.remaining_g>0 OR b.remaining_units>0)
		  AND COALESCE(b.quality_status,'unchecked') NOT IN ('hold','reject')
		  AND COALESCE(last_ledger.warehouse,'finished_goods')=$3
		  AND ($4='' OR b.batch_code=$4)
		ORDER BY b.created_at,b.id
		FOR UPDATE OF b
	`, r.schema, r.schema), item.ProductID, item.SpecG, item.FromWarehouse, selectedBatch)
	if err != nil {
		return "", err
	}
	moves := make([]legacyFinishedBatchMove, 0)
	for rows.Next() {
		var move legacyFinishedBatchMove
		if err := rows.Scan(&move.SourceBatchID, &move.SourceBatchCode, &move.BomVariantID,
			&move.RemainingG, &move.RemainingUnits, &move.UnitCost, &move.QualityStatus); err != nil {
			rows.Close()
			return "", err
		}
		moves = append(moves, move)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return "", err
	}
	rows.Close()
	if detail.Purpose == stockapp.PurposeMaterialTransfer && len(moves) == 0 {
		return "", fmt.Errorf("来源批次不存在、无可用库存或需核对")
	}
	if len(moves) == 0 && (beforeFromG > 0 || beforeFromUnits > 0) {
		var hasExistingBatchBalance bool
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT EXISTS(
				SELECT 1 FROM %s.stock_batches b
				LEFT JOIN LATERAL (
					SELECT l.warehouse
					FROM %s.stock_ledger_entries l
					WHERE l.source_batch_code=b.batch_code
					  AND l.item_type=b.item_type AND l.item_id=b.item_id
					  AND l.bom_spec_id=b.bom_spec_id AND l.spec_g=b.spec_g
					ORDER BY l.id DESC LIMIT 1
				) last_ledger ON true
				WHERE b.item_type='finished_product' AND b.item_id=$1 AND b.bom_spec_id=0 AND b.spec_g=$2
				  AND (b.remaining_g>0 OR b.remaining_units>0)
				  AND COALESCE(last_ledger.warehouse,'finished_goods')=$3
			)
		`, r.schema, r.schema), item.ProductID, item.SpecG, item.FromWarehouse).Scan(&hasExistingBatchBalance); err != nil {
			return "", err
		}
		if hasExistingBatchBalance {
			return "", fmt.Errorf("finished product stock is blocked by quality status or batch location in %s", item.FromWarehouse)
		}
		openingBatchCode := fmt.Sprintf("FP-OPENING-SE-%010d-%03d", detail.ID, item.ID%1000)
		var openingBatchID int64
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			INSERT INTO %s.stock_batches(
				batch_code,item_type,item_id,item_name,owner_customer_id,bom_spec_id,bom_variant_id,spec_g,
				source_doc_type,source_doc_id,source_batch_id,qty_g,qty_units,remaining_g,remaining_units,
				unit_cost,quality_status,operator,created_at
			) VALUES($1,'finished_product',$2,$3,$4,0,0,$5,'stock_entry_transfer_opening',$6,$7,$8,$9,$8,$9,0,'unchecked',$10,now())
			RETURNING id
		`, r.schema), openingBatchCode, item.ProductID, productName, ownerCustomerID, item.SpecG,
			item.ID, detail.EntryNo, beforeFromG, beforeFromUnits, actor).Scan(&openingBatchID); err != nil {
			return "", err
		}
		if err := insertLedgerTx(ctx, tx, r.schema, ledgerEntry{
			ItemType: itemTypeFinishedProduct, ItemID: item.ProductID, ItemName: productName,
			SpecG: item.SpecG, Warehouse: item.FromWarehouse, SourceDocType: "stock_entry", SourceDocID: detail.ID,
			SourceBatchCode: openingBatchCode, SourceBatchID: detail.EntryNo,
			ChangeG: beforeFromG, AfterG: beforeFromG, ChangeUnits: beforeFromUnits, AfterUnits: beforeFromUnits, Operator: actor,
		}); err != nil {
			return "", err
		}
		moves = append(moves, legacyFinishedBatchMove{
			SourceBatchID: openingBatchID, SourceBatchCode: openingBatchCode,
			RemainingG: beforeFromG, RemainingUnits: beforeFromUnits, QualityStatus: "unchecked",
		})
	}
	if beforeToG > 0 || beforeToUnits > 0 {
		batchUnits, batchG, err := finishedInventoryBatchQtyTx(ctx, tx, r.schema, item.ProductID, 0, item.SpecG, item.ToWarehouse)
		if err != nil {
			return "", err
		}
		if batchUnits == 0 && batchG == 0 {
			if detail.Purpose == stockapp.PurposeMaterialTransfer {
				return "", fmt.Errorf("目标仓历史库存缺少批次，请先核对")
			}
			var hasExistingBatchBalance bool
			if err := tx.QueryRow(ctx, fmt.Sprintf(`
				SELECT EXISTS(
					SELECT 1
					FROM %s.stock_batches b
					LEFT JOIN LATERAL (
						SELECT l.warehouse FROM %s.stock_ledger_entries l
						WHERE l.source_batch_code=b.batch_code AND l.item_type=b.item_type AND l.item_id=b.item_id
						  AND l.bom_spec_id=b.bom_spec_id AND l.spec_g=b.spec_g
						ORDER BY l.id DESC LIMIT 1
					) last_ledger ON true
					WHERE b.item_type='finished_product' AND b.item_id=$1 AND b.bom_spec_id=0 AND b.spec_g=$2
					  AND (b.remaining_g>0 OR b.remaining_units>0)
					  AND COALESCE(last_ledger.warehouse,'finished_goods')=$3
				)
			`, r.schema, r.schema), item.ProductID, item.SpecG, item.ToWarehouse).Scan(&hasExistingBatchBalance); err != nil {
				return "", err
			}
			if hasExistingBatchBalance {
				return "", fmt.Errorf("finished stock batch balance does not match summary in %s", item.ToWarehouse)
			}
			openingBatchCode := fmt.Sprintf("FP-OPENING-TO-SE-%010d-%03d", detail.ID, item.ID%1000)
			var openingBatchID int64
			if err := tx.QueryRow(ctx, fmt.Sprintf(`
				INSERT INTO %s.stock_batches(
					batch_code,item_type,item_id,item_name,owner_customer_id,bom_spec_id,bom_variant_id,spec_g,
					source_doc_type,source_doc_id,source_batch_id,qty_g,qty_units,remaining_g,remaining_units,
					unit_cost,quality_status,operator,created_at
				) VALUES($1,'finished_product',$2,$3,$4,0,0,$5,'stock_entry_transfer_destination_opening',$6,$7,$8,$9,$8,$9,0,'unchecked',$10,now())
				RETURNING id
			`, r.schema), openingBatchCode, item.ProductID, productName, ownerCustomerID, item.SpecG,
				item.ID, detail.EntryNo, beforeToG, beforeToUnits, actor).Scan(&openingBatchID); err != nil {
				return "", err
			}
			if err := insertLedgerTx(ctx, tx, r.schema, ledgerEntry{
				ItemType: itemTypeFinishedProduct, ItemID: item.ProductID, ItemName: productName,
				OwnerCustomerID: ownerCustomerID, SpecG: item.SpecG, Warehouse: item.ToWarehouse,
				SourceDocType: "stock_entry", SourceDocID: detail.ID, SourceBatchCode: openingBatchCode,
				SourceBatchID: detail.EntryNo, ChangeG: beforeToG, AfterG: beforeToG,
				ChangeUnits: beforeToUnits, AfterUnits: beforeToUnits, Operator: actor,
			}); err != nil {
				return "", err
			}
		}
	}

	remainingUnits := units
	for index := range moves {
		move := &moves[index]
		takeUnits := minInt64(move.RemainingUnits, remainingUnits)
		packedG := takeUnits * item.SpecG
		if move.RemainingG < packedG {
			return "", fmt.Errorf("finished stock batch %s has fewer grams than its packed units", move.SourceBatchCode)
		}
		move.QtyUnits = takeUnits
		move.QtyG = packedG
		move.RemainingUnits -= takeUnits
		move.RemainingG -= packedG
		remainingUnits -= takeUnits
	}
	remainingLooseG := totalG - units*item.SpecG
	if remainingLooseG < 0 {
		return "", fmt.Errorf("finished product transfer quantity is invalid")
	}
	for index := range moves {
		move := &moves[index]
		looseG := move.RemainingG - move.RemainingUnits*item.SpecG
		if looseG < 0 {
			return "", fmt.Errorf("finished stock batch %s has an invalid loose-gram balance", move.SourceBatchCode)
		}
		takeG := minInt64(looseG, remainingLooseG)
		move.QtyG += takeG
		move.RemainingG -= takeG
		remainingLooseG -= takeG
	}
	if remainingUnits > 0 || remainingLooseG > 0 {
		return "", fmt.Errorf("finished product stock is blocked by quality status or batch location in %s", item.FromWarehouse)
	}

	sourceRollingG, targetRollingG := beforeFromG, beforeToG
	sourceRollingUnits, targetRollingUnits := beforeFromUnits, beforeToUnits
	firstTargetBatchCode := ""
	weightedCost := float64(0)
	for index := range moves {
		move := &moves[index]
		if move.QtyG == 0 && move.QtyUnits == 0 {
			continue
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.stock_batches SET remaining_g=$2,remaining_units=$3 WHERE id=$1
		`, r.schema), move.SourceBatchID, move.RemainingG, move.RemainingUnits); err != nil {
			return "", err
		}
		var moveID int64
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			INSERT INTO %s.stock_entry_finished_batch_moves(
				stock_entry_id,stock_entry_item_id,source_batch_id,source_batch_code,
				bom_spec_id,bom_variant_id,spec_g,qty_g,qty_units
			) VALUES($1,$2,$3,$4,0,$5,$6,$7,$8)
			RETURNING id
		`, r.schema), detail.ID, item.ID, move.SourceBatchID, move.SourceBatchCode,
			move.BomVariantID, item.SpecG, move.QtyG, move.QtyUnits).Scan(&moveID); err != nil {
			return "", err
		}
		move.TargetBatchCode = fmt.Sprintf("FP-MOVE-%010d", moveID)
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			INSERT INTO %s.stock_batches(
				batch_code,item_type,item_id,item_name,owner_customer_id,bom_spec_id,bom_variant_id,spec_g,
				source_doc_type,source_doc_id,source_batch_id,qty_g,qty_units,remaining_g,remaining_units,
				unit_cost,quality_status,operator,created_at
			) VALUES($1,'finished_product',$2,$3,$4,0,$5,$6,'stock_entry_transfer',$7,$8,$9,$10,$9,$10,$11,$12,$13,now())
			RETURNING id
		`, r.schema), move.TargetBatchCode, item.ProductID, productName, ownerCustomerID, move.BomVariantID, item.SpecG,
			moveID, move.SourceBatchCode, move.QtyG, move.QtyUnits, move.UnitCost, move.QualityStatus, actor).Scan(&move.TargetBatchID); err != nil {
			return "", err
		}
		if err := r.copyStockBatchCostAvailabilityTx(ctx, tx, move.SourceBatchID, move.TargetBatchID); err != nil {
			return "", err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.stock_entry_finished_batch_moves SET target_batch_id=$2,target_batch_code=$3 WHERE id=$1
		`, r.schema), moveID, move.TargetBatchID, move.TargetBatchCode); err != nil {
			return "", err
		}
		if firstTargetBatchCode == "" {
			firstTargetBatchCode = move.TargetBatchCode
		}
		if err := insertLedgerTx(ctx, tx, r.schema, ledgerEntry{
			ItemType: itemTypeFinishedProduct, ItemID: item.ProductID, ItemName: productName, OwnerCustomerID: ownerCustomerID,
			SpecG: item.SpecG, BomVariantID: move.BomVariantID, Warehouse: item.FromWarehouse,
			SourceDocType: "stock_entry", SourceDocID: detail.ID, SourceBatchCode: move.SourceBatchCode, SourceBatchID: detail.EntryNo,
			BeforeG: sourceRollingG, ChangeG: -move.QtyG, AfterG: sourceRollingG - move.QtyG,
			BeforeUnits: sourceRollingUnits, ChangeUnits: -move.QtyUnits, AfterUnits: sourceRollingUnits - move.QtyUnits, Operator: actor,
		}); err != nil {
			return "", err
		}
		sourceRollingG -= move.QtyG
		sourceRollingUnits -= move.QtyUnits
		if err := insertLedgerTx(ctx, tx, r.schema, ledgerEntry{
			ItemType: itemTypeFinishedProduct, ItemID: item.ProductID, ItemName: productName, OwnerCustomerID: ownerCustomerID,
			SpecG: item.SpecG, BomVariantID: move.BomVariantID, Warehouse: item.ToWarehouse,
			SourceDocType: "stock_entry", SourceDocID: detail.ID, SourceBatchCode: move.TargetBatchCode, SourceBatchID: detail.EntryNo,
			BeforeG: targetRollingG, ChangeG: move.QtyG, AfterG: targetRollingG + move.QtyG,
			BeforeUnits: targetRollingUnits, ChangeUnits: move.QtyUnits, AfterUnits: targetRollingUnits + move.QtyUnits, Operator: actor,
		}); err != nil {
			return "", err
		}
		targetRollingG += move.QtyG
		targetRollingUnits += move.QtyUnits
		weightedCost += stockItemTotalCost(move.QtyG, move.QtyUnits, move.UnitCost)
	}
	if firstTargetBatchCode == "" {
		return "", fmt.Errorf("finished product transfer found no available source batch")
	}
	unitCost := float64(0)
	if totalG > 0 {
		unitCost = weightedCost / (float64(totalG) / 1000)
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.stock_entry_items SET item_name=$2,batch_code=$3,unit_cost=$4,total_cost=$5 WHERE id=$1
	`, r.schema), item.ID, productName, firstTargetBatchCode, unitCost, weightedCost); err != nil {
		return "", err
	}
	return firstTargetBatchCode, nil
}

func (r Repository) insertStockDocumentAllocationTx(ctx context.Context, tx pgx.Tx, itemID int64, alloc stockapp.StockDocumentBatchAllocation) error {
	_, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.stock_entry_batch_allocations(stock_entry_item_id,material_batch_id,batch_code,qty_g,qty_units,unit_cost)
		VALUES($1,$2,$3,$4,$5,$6)
	`, r.schema), itemID, alloc.MaterialBatchID, alloc.BatchCode, alloc.QtyG, alloc.QtyUnits, alloc.UnitCost)
	return err
}

func (r Repository) updateWorkOrderStockStatsTx(ctx context.Context, tx pgx.Tx, detail stockapp.StockDocumentDetail, direction int64) error {
	if detail.WorkOrderID <= 0 {
		return nil
	}
	if detail.Purpose == stockapp.PurposeManufacture {
		if direction > 0 {
			_, err := tx.Exec(ctx, fmt.Sprintf(`
				UPDATE %s.work_orders SET status='completed',completed_at=now() WHERE id=$1
			`, r.schema), detail.WorkOrderID)
			return err
		}
		_, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.work_orders SET status='running',completed_at=NULL WHERE id=$1 AND status='completed'
		`, r.schema), detail.WorkOrderID)
		return err
	}
	if detail.Purpose == stockapp.PurposeMaterialTransferForManufacture {
		modern, err := automaticPickingWorkOrderTx(ctx, tx, r.schema, detail.WorkOrderID)
		if err != nil {
			return err
		}
		if modern {
			for _, item := range detail.Items {
				if err := movePickingReservationTx(ctx, tx, r.schema, detail.WorkOrderID, item, direction); err != nil {
					return err
				}
			}
			return nil
		}
	}
	if detail.Purpose == stockapp.PurposeMaterialTransferForManufacture && !detail.IsReturn {
		hasFrozenBindings, err := stockSchemaColumnExistsTx(ctx, tx, r.schema, "work_order_material_reservation_batches", "owner_customer_id")
		if err != nil {
			return err
		}
		if hasFrozenBindings {
			for _, item := range detail.Items {
				if item.MaterialID <= 0 || strings.TrimSpace(item.BatchCode) == "" {
					continue
				}
				currentWarehouse, nextWarehouse := item.FromWarehouse, item.ToWarehouse
				if direction < 0 {
					currentWarehouse, nextWarehouse = item.ToWarehouse, item.FromWarehouse
				}
				tag, err := tx.Exec(ctx, fmt.Sprintf(`
					UPDATE %s.work_order_material_reservation_batches binding
					SET warehouse=$6,updated_at=now()
					FROM %s.work_order_material_reservations reservation
					WHERE binding.reservation_id=reservation.id AND binding.work_order_id=$1
					  AND reservation.material_id=$2 AND binding.batch_code=$3
					  AND COALESCE(binding.owner_customer_id,0)=$4 AND binding.warehouse=$5
				`, r.schema, r.schema), detail.WorkOrderID, item.MaterialID, item.BatchCode, item.OwnerCustomerID, currentWarehouse, nextWarehouse)
				if err != nil {
					return err
				}
				if direction > 0 && tag.RowsAffected() == 0 {
					return fmt.Errorf("冻结来源批次在领料时已发生变化")
				}
			}
		}
		return nil
	}
	if detail.Purpose == stockapp.PurposeMaterialConsumption {
		modern, err := automaticPickingWorkOrderTx(ctx, tx, r.schema, detail.WorkOrderID)
		if err != nil {
			return err
		}
		if modern || isOperationConsumption(ctx, detail.WorkOrderID) {
			if err := recordPickingConsumptionTx(ctx, tx, r.schema, detail, direction); err != nil {
				return err
			}
		}
	}
	column := ""
	if detail.Purpose == stockapp.PurposeMaterialConsumption {
		column = "consumed"
	} else if detail.Purpose == stockapp.PurposeMaterialTransferForManufacture && detail.IsReturn {
		column = "returned"
	}
	if column == "" {
		return nil
	}
	for _, item := range detail.Items {
		if item.MaterialID <= 0 {
			continue
		}
		query := fmt.Sprintf(`
			UPDATE %s.work_order_material_reservations
			SET %s_g=GREATEST(0,%s_g+$3),%s_units=GREATEST(0,%s_units+$4),updated_at=now()
			WHERE work_order_id=$1 AND material_id=$2
		`, r.schema, column, column, column, column)
		args := []any{detail.WorkOrderID, item.MaterialID, direction * item.QtyG, direction * item.QtyUnits}
		if isOperationConsumption(ctx, detail.WorkOrderID) {
			query += " AND source_owner_customer_id=$5"
			args = append(args, item.OwnerCustomerID)
		}
		if _, err := tx.Exec(ctx, query, args...); err != nil {
			return err
		}
	}
	return nil
}

func (r Repository) reverseStockDocumentItemTx(ctx context.Context, tx pgx.Tx, detail stockapp.StockDocumentDetail, item stockapp.StockDocumentItemRow, actor string) error {
	if item.ItemType == itemTypeFinishedProduct {
		return r.reverseFinishedStockDocumentItemTx(ctx, tx, detail, item, actor)
	}
	isReceipt := detail.Purpose == stockapp.PurposeMaterialReceipt || detail.Purpose == stockapp.PurposeCustomerReceipt
	isConsumption := detail.Purpose == stockapp.PurposeMaterialIssue || detail.Purpose == stockapp.PurposeMaterialConsumption
	for _, alloc := range item.Allocations {
		if isReceipt {
			beforeG, beforeUnits, err := materialBatchLocationBalanceTx(ctx, tx, r.schema, alloc.MaterialBatchID, item.ToWarehouse)
			if err != nil {
				return err
			}
			if beforeG != alloc.QtyG || beforeUnits != alloc.QtyUnits {
				return fmt.Errorf("received batch has been consumed; create a correction document instead")
			}
			if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.material_batch_locations SET qty_g=0,qty_units=0,updated_at=now() WHERE material_batch_id=$1 AND warehouse=$2`, r.schema), alloc.MaterialBatchID, item.ToWarehouse); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.material_batches SET remaining_g=0,remaining_units=0,status='cancelled' WHERE id=$1`, r.schema), alloc.MaterialBatchID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, fmt.Sprintf(`
				UPDATE %s.stock_batches SET remaining_g=0,remaining_units=0
				WHERE source_doc_type='stock_entry_item' AND source_doc_id=$1
			`, r.schema), item.ID); err != nil {
				return err
			}
			if item.OwnerCustomerID <= 0 {
				if err := r.adjustMaterialOnhandTx(ctx, tx, item.MaterialID, -alloc.QtyG, -alloc.QtyUnits); err != nil {
					return err
				}
			}
			if err := insertLedgerTx(ctx, tx, r.schema, ledgerEntry{ItemType: itemTypeMaterial, ItemID: item.MaterialID, ItemName: item.ItemName, Warehouse: item.ToWarehouse, SourceDocType: "stock_entry_cancel", SourceDocID: detail.ID, SourceBatchCode: alloc.BatchCode, SourceBatchID: detail.EntryNo, BeforeG: beforeG, ChangeG: -alloc.QtyG, AfterG: 0, BeforeUnits: beforeUnits, ChangeUnits: -alloc.QtyUnits, AfterUnits: 0, Operator: actor}); err != nil {
				return err
			}
			continue
		}
		if isConsumption && item.OwnerCustomerID <= 0 {
			beforeFromG, beforeFromUnits, err := materialBatchLocationBalanceTx(ctx, tx, r.schema, alloc.MaterialBatchID, item.FromWarehouse)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, fmt.Sprintf(`
				INSERT INTO %s.material_batch_locations(material_batch_id,batch_code,material_id,warehouse,qty_g,qty_units,updated_at)
				VALUES($1,$2,$3,$4,$5,$6,now())
				ON CONFLICT (material_batch_id,warehouse) DO UPDATE SET qty_g=material_batch_locations.qty_g+excluded.qty_g,qty_units=material_batch_locations.qty_units+excluded.qty_units,updated_at=now()
			`, r.schema), alloc.MaterialBatchID, alloc.BatchCode, item.MaterialID, item.FromWarehouse, alloc.QtyG, alloc.QtyUnits); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.material_batches SET remaining_g=remaining_g+$2,remaining_units=remaining_units+$3,status='active' WHERE id=$1`, r.schema), alloc.MaterialBatchID, alloc.QtyG, alloc.QtyUnits); err != nil {
				return err
			}
			if err := r.adjustMaterialOnhandTx(ctx, tx, item.MaterialID, alloc.QtyG, alloc.QtyUnits); err != nil {
				return err
			}
			if err := insertLedgerTx(ctx, tx, r.schema, ledgerEntry{ItemType: itemTypeMaterial, ItemID: item.MaterialID, ItemName: item.ItemName, Warehouse: item.FromWarehouse, SourceDocType: "stock_entry_cancel", SourceDocID: detail.ID, SourceBatchCode: alloc.BatchCode, SourceBatchID: detail.EntryNo, BeforeG: beforeFromG, ChangeG: alloc.QtyG, AfterG: beforeFromG + alloc.QtyG, BeforeUnits: beforeFromUnits, ChangeUnits: alloc.QtyUnits, AfterUnits: beforeFromUnits + alloc.QtyUnits, Operator: actor}); err != nil {
				return err
			}
			continue
		}
		beforeToG, beforeToUnits, err := materialBatchLocationBalanceTx(ctx, tx, r.schema, alloc.MaterialBatchID, item.ToWarehouse)
		if err != nil {
			return err
		}
		if beforeToG < alloc.QtyG || beforeToUnits < alloc.QtyUnits {
			return fmt.Errorf("transferred stock has been consumed; create a correction document instead")
		}
		beforeFromG, beforeFromUnits, err := materialBatchLocationBalanceTx(ctx, tx, r.schema, alloc.MaterialBatchID, item.FromWarehouse)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.material_batch_locations SET qty_g=qty_g-$3,qty_units=qty_units-$4,updated_at=now() WHERE material_batch_id=$1 AND warehouse=$2`, r.schema), alloc.MaterialBatchID, item.ToWarehouse, alloc.QtyG, alloc.QtyUnits); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.material_batch_locations(material_batch_id,batch_code,material_id,warehouse,qty_g,qty_units,updated_at)
			VALUES($1,$2,$3,$4,$5,$6,now())
			ON CONFLICT (material_batch_id,warehouse) DO UPDATE SET qty_g=material_batch_locations.qty_g+excluded.qty_g,qty_units=material_batch_locations.qty_units+excluded.qty_units,updated_at=now()
		`, r.schema), alloc.MaterialBatchID, alloc.BatchCode, item.MaterialID, item.FromWarehouse, alloc.QtyG, alloc.QtyUnits); err != nil {
			return err
		}
		for _, ledger := range []ledgerEntry{
			{ItemType: itemTypeMaterial, ItemID: item.MaterialID, ItemName: item.ItemName, OwnerCustomerID: item.OwnerCustomerID, Warehouse: item.ToWarehouse, SourceDocType: "stock_entry_cancel", SourceDocID: detail.ID, SourceBatchCode: alloc.BatchCode, SourceBatchID: detail.EntryNo, BeforeG: beforeToG, ChangeG: -alloc.QtyG, AfterG: beforeToG - alloc.QtyG, BeforeUnits: beforeToUnits, ChangeUnits: -alloc.QtyUnits, AfterUnits: beforeToUnits - alloc.QtyUnits, Operator: actor},
			{ItemType: itemTypeMaterial, ItemID: item.MaterialID, ItemName: item.ItemName, OwnerCustomerID: item.OwnerCustomerID, Warehouse: item.FromWarehouse, SourceDocType: "stock_entry_cancel", SourceDocID: detail.ID, SourceBatchCode: alloc.BatchCode, SourceBatchID: detail.EntryNo, BeforeG: beforeFromG, ChangeG: alloc.QtyG, AfterG: beforeFromG + alloc.QtyG, BeforeUnits: beforeFromUnits, ChangeUnits: alloc.QtyUnits, AfterUnits: beforeFromUnits + alloc.QtyUnits, Operator: actor},
		} {
			if err := insertLedgerTx(ctx, tx, r.schema, ledger); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r Repository) reverseFinishedStockDocumentItemTx(ctx context.Context, tx pgx.Tx, detail stockapp.StockDocumentDetail, item stockapp.StockDocumentItemRow, actor string) error {
	if detail.Purpose == stockapp.PurposeMaterialTransferForManufacture {
		modern, err := automaticPickingWorkOrderTx(ctx, tx, r.schema, detail.WorkOrderID)
		if err != nil {
			return err
		}
		if modern {
			return r.postSelectedProductTransferTx(ctx, tx, detail, &item, actor, -1)
		}
	}
	canonical := item.BomSpecID > 0
	if detail.Purpose == stockapp.PurposeMaterialTransfer {
		if _, err := tx.Exec(ctx, "SELECT set_config('kferp.stock_transfer_item_id', $1, true)", fmt.Sprint(item.ID)); err != nil {
			return err
		}
		defer func() { _, _ = tx.Exec(ctx, "SELECT set_config('kferp.stock_transfer_item_id', '', true)") }()
	}
	if err := postgresinfra.LockFinishedInventoryIdentityTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.SpecG); err != nil {
		return err
	}
	if detail.Purpose == stockapp.PurposeMaterialTransfer {
		handled, err := r.reverseGreenTransferTx(ctx, tx, detail, item, actor)
		if err != nil || handled {
			return err
		}
	}
	if detail.Purpose == stockapp.PurposeMaterialTransfer && canonical && stockWeightUnitGrams(item.InventoryUnit) > 0 {
		return r.postSelectedProductTransferTx(ctx, tx, detail, &item, actor, -1)
	}
	var hasBatchMoves bool
	if detail.Purpose != stockapp.PurposeManufacture {
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT EXISTS(SELECT 1 FROM %s.stock_entry_finished_batch_moves WHERE stock_entry_id=$1 AND stock_entry_item_id=$2)
		`, r.schema), detail.ID, item.ID).Scan(&hasBatchMoves); err != nil {
			return err
		}
	}
	totalG := item.QtyUnits*item.SpecG + item.QtyG
	if canonical {
		totalG = 0
	}
	if detail.Purpose == stockapp.PurposeManufacture {
		beforeUnits, beforeLoose, err := finishedInventoryIdentityQtyTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.SpecG, item.ToWarehouse)
		if err != nil {
			return err
		}
		beforeG := beforeUnits*item.SpecG + beforeLoose
		if (canonical && beforeUnits < item.QtyUnits) || (!canonical && beforeG < totalG) {
			return fmt.Errorf("manufactured stock has been consumed; create a correction document instead")
		}
		afterUnits, afterLoose := beforeUnits-item.QtyUnits, int64(0)
		if !canonical {
			afterUnits, afterLoose, _, err = normalizeFinishedQty(item.SpecG, 0, beforeG-totalG)
			if err != nil {
				return err
			}
		}
		if err := upsertFinishedInventoryIdentityTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.BomVariantID, item.SpecG, item.ToWarehouse, afterUnits, afterLoose); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.stock_batches SET remaining_g=0,remaining_units=0
			WHERE source_doc_type='stock_entry_item' AND source_doc_id=$1
		`, r.schema), item.ID); err != nil {
			return err
		}
		if canonical {
			beforeG = 0
		}
		return insertLedgerTx(ctx, tx, r.schema, ledgerEntry{ItemType: itemTypeFinishedProduct, ItemID: item.ProductID, ItemName: item.ItemName, SpecG: item.SpecG, BomSpecID: item.BomSpecID, BomVariantID: item.BomVariantID, Warehouse: item.ToWarehouse, SourceDocType: "stock_entry_cancel", SourceDocID: detail.ID, SourceBatchCode: item.BatchCode, SourceBatchID: detail.EntryNo, BeforeG: beforeG, ChangeG: -totalG, AfterG: beforeG - totalG, BeforeUnits: beforeUnits, ChangeUnits: afterUnits - beforeUnits, AfterUnits: afterUnits, Operator: actor})
	}
	beforeToUnits, beforeToLoose, err := finishedInventoryQtyIdentityOwnedStockTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.SpecG, item.ToWarehouse, effectiveTransferOwner(item))
	if err != nil {
		return err
	}
	beforeToG := beforeToUnits*item.SpecG + beforeToLoose
	beforeFromUnits, beforeFromLoose, err := finishedInventoryQtyIdentityOwnedStockTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.SpecG, item.FromWarehouse, item.OwnerCustomerID)
	if err != nil {
		return err
	}
	if !canonical && hasBatchMoves {
		summaryFromG := beforeFromUnits*item.SpecG + beforeFromLoose
		summaryToG := beforeToUnits*item.SpecG + beforeToLoose
		var beforeFromG int64
		beforeFromUnits, beforeFromG, err = finishedInventoryBatchQtyTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.SpecG, item.FromWarehouse)
		if err != nil {
			return err
		}
		beforeToUnits, beforeToG, err = finishedInventoryBatchQtyTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.SpecG, item.ToWarehouse)
		if err != nil {
			return err
		}
		if beforeFromG != summaryFromG {
			return fmt.Errorf("finished stock batch balance does not match summary in %s", item.FromWarehouse)
		}
		if beforeToG != summaryToG {
			return fmt.Errorf("finished stock batch balance does not match summary in %s", item.ToWarehouse)
		}
		beforeFromLoose = beforeFromG - beforeFromUnits*item.SpecG
		beforeToLoose = beforeToG - beforeToUnits*item.SpecG
		if beforeFromLoose < 0 || beforeToLoose < 0 {
			return fmt.Errorf("finished stock batch grams are below packed-unit grams")
		}
	}
	if (canonical && beforeToUnits < item.QtyUnits) || (!canonical && beforeToG < totalG) {
		return fmt.Errorf("transferred finished stock has been consumed; create a correction document instead")
	}
	afterToUnits, afterToLoose := beforeToUnits-item.QtyUnits, int64(0)
	afterFromUnits, afterFromLoose := beforeFromUnits+item.QtyUnits, int64(0)
	if !canonical {
		if hasBatchMoves {
			afterToUnits, afterToLoose = beforeToUnits-item.QtyUnits, beforeToLoose-item.QtyG
			afterFromUnits, afterFromLoose = beforeFromUnits+item.QtyUnits, beforeFromLoose+item.QtyG
		} else {
			afterToUnits, afterToLoose, _, err = normalizeFinishedQty(item.SpecG, 0, beforeToG-totalG)
			if err != nil {
				return err
			}
			afterFromUnits, afterFromLoose, _, err = normalizeFinishedQty(item.SpecG, 0, beforeFromUnits*item.SpecG+beforeFromLoose+totalG)
			if err != nil {
				return err
			}
		}
	}
	if !canonical && hasBatchMoves {
		if err := r.reverseFinishedBatchMovesTx(ctx, tx, detail, item,
			beforeFromUnits, beforeToUnits, beforeFromLoose, beforeToLoose, actor); err != nil {
			return err
		}
	}
	if err := upsertFinishedInventoryIdentityOwnedStockTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.BomVariantID, item.SpecG, item.ToWarehouse, afterToUnits, afterToLoose, effectiveTransferOwner(item)); err != nil {
		return err
	}
	if err := upsertFinishedInventoryIdentityOwnedStockTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.BomVariantID, item.SpecG, item.FromWarehouse, afterFromUnits, afterFromLoose, item.OwnerCustomerID); err != nil {
		return err
	}
	if canonical {
		return r.reverseFinishedBatchMovesTx(ctx, tx, detail, item,
			beforeFromUnits, beforeToUnits, beforeFromLoose, beforeToLoose, actor)
	}
	if hasBatchMoves {
		return nil
	}
	for _, ledger := range []ledgerEntry{
		{ItemType: itemTypeFinishedProduct, ItemID: item.ProductID, ItemName: item.ItemName, SpecG: item.SpecG, BomSpecID: item.BomSpecID, BomVariantID: item.BomVariantID, Warehouse: item.ToWarehouse, SourceDocType: "stock_entry_cancel", SourceDocID: detail.ID, SourceBatchID: detail.EntryNo, BeforeG: beforeToG, ChangeG: -totalG, AfterG: beforeToG - totalG, BeforeUnits: beforeToUnits, ChangeUnits: afterToUnits - beforeToUnits, AfterUnits: afterToUnits, Operator: actor},
		{ItemType: itemTypeFinishedProduct, ItemID: item.ProductID, ItemName: item.ItemName, SpecG: item.SpecG, BomSpecID: item.BomSpecID, BomVariantID: item.BomVariantID, Warehouse: item.FromWarehouse, SourceDocType: "stock_entry_cancel", SourceDocID: detail.ID, SourceBatchID: detail.EntryNo, BeforeG: beforeFromUnits*item.SpecG + beforeFromLoose, ChangeG: totalG, AfterG: afterFromUnits*item.SpecG + afterFromLoose, BeforeUnits: beforeFromUnits, ChangeUnits: afterFromUnits - beforeFromUnits, AfterUnits: afterFromUnits, Operator: actor},
	} {
		if err := insertLedgerTx(ctx, tx, r.schema, ledger); err != nil {
			return err
		}
	}
	return nil
}

func finishedInventoryBatchQtyTx(ctx context.Context, tx pgx.Tx, schema string, productID, bomSpecID, specG int64, warehouse string) (int64, int64, error) {
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT b.remaining_units,b.remaining_g
		FROM %s.stock_batches b
		LEFT JOIN LATERAL (
			SELECT l.warehouse FROM %s.stock_ledger_entries l
			WHERE l.source_batch_code=b.batch_code AND l.item_type=b.item_type AND l.item_id=b.item_id
			  AND l.bom_spec_id=b.bom_spec_id AND l.spec_g=b.spec_g
			ORDER BY l.id DESC LIMIT 1
		) last_ledger ON true
		WHERE b.item_type=$1 AND b.item_id=$2 AND b.bom_spec_id=$3 AND b.spec_g=$4
		  AND COALESCE(last_ledger.warehouse,'finished_goods')=$5
		ORDER BY b.created_at,b.id
		FOR UPDATE OF b
	`, schema, schema), itemTypeFinishedProduct, productID, bomSpecID, specG, warehouse)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()
	var units, grams int64
	for rows.Next() {
		var batchUnits, batchGrams int64
		if err := rows.Scan(&batchUnits, &batchGrams); err != nil {
			return 0, 0, err
		}
		units += batchUnits
		grams += batchGrams
	}
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	return units, grams, nil
}

type stockDocumentFinishedIdentity struct {
	productID int64
	bomSpecID int64
	specG     int64
}

func lockStockDocumentFinishedIdentitiesTx(ctx context.Context, tx pgx.Tx, schema string, detail stockapp.StockDocumentDetail) error {
	identities := make([]stockDocumentFinishedIdentity, 0, len(detail.Items))
	seen := make(map[stockDocumentFinishedIdentity]struct{}, len(detail.Items))
	for _, item := range detail.Items {
		if item.ItemType != itemTypeFinishedProduct || item.ProductID <= 0 {
			continue
		}
		identity := stockDocumentFinishedIdentity{productID: item.ProductID, bomSpecID: item.BomSpecID, specG: item.SpecG}
		if _, ok := seen[identity]; ok {
			continue
		}
		seen[identity] = struct{}{}
		identities = append(identities, identity)
	}
	sort.Slice(identities, func(i, j int) bool {
		if identities[i].productID != identities[j].productID {
			return identities[i].productID < identities[j].productID
		}
		if identities[i].bomSpecID != identities[j].bomSpecID {
			return identities[i].bomSpecID < identities[j].bomSpecID
		}
		return identities[i].specG < identities[j].specG
	})
	for _, identity := range identities {
		if err := postgresinfra.LockFinishedInventoryIdentityTx(ctx, tx, schema, identity.productID, identity.bomSpecID, identity.specG); err != nil {
			return err
		}
	}
	return nil
}

func lockStockDocumentWorkOrderAndFinishedIdentitiesTx(ctx context.Context, tx pgx.Tx, schema string, detail stockapp.StockDocumentDetail) error {
	if err := lockGreenTransferCustomersTx(ctx, tx, detail); err != nil {
		return err
	}
	if detail.WorkOrderID > 0 {
		if err := lockStockDocumentWorkOrderMaterialsTx(ctx, tx, schema, detail.WorkOrderID, nil); err != nil {
			return err
		}
	}
	return lockStockDocumentFinishedIdentitiesTx(ctx, tx, schema, detail)
}

func (r Repository) reverseFinishedBatchMovesTx(
	ctx context.Context,
	tx pgx.Tx,
	detail stockapp.StockDocumentDetail,
	item stockapp.StockDocumentItemRow,
	beforeFromUnits int64,
	beforeToUnits int64,
	beforeFromLoose int64,
	beforeToLoose int64,
	actor string,
) error {
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT move.source_batch_id,move.source_batch_code,move.target_batch_id,move.target_batch_code,
		       move.bom_variant_id,move.qty_g,move.qty_units,
		       source.remaining_g,source.remaining_units,target.remaining_g,target.remaining_units
		FROM %s.stock_entry_finished_batch_moves move
		JOIN %s.stock_batches source ON source.id=move.source_batch_id
		JOIN %s.stock_batches target ON target.id=move.target_batch_id
		WHERE move.stock_entry_id=$1 AND move.stock_entry_item_id=$2
		ORDER BY move.id
		FOR UPDATE OF source,target
	`, r.schema, r.schema, r.schema), detail.ID, item.ID)
	if err != nil {
		return err
	}
	type reversalRow struct {
		sourceID, targetID                                                             int64
		sourceCode, targetCode                                                         string
		bomVariantID, qtyG, qtyUnits                                                   int64
		sourceRemainingG, sourceRemainingUnits, targetRemainingG, targetRemainingUnits int64
	}
	moves := make([]reversalRow, 0)
	for rows.Next() {
		var move reversalRow
		if err := rows.Scan(
			&move.sourceID, &move.sourceCode, &move.targetID, &move.targetCode,
			&move.bomVariantID, &move.qtyG, &move.qtyUnits,
			&move.sourceRemainingG, &move.sourceRemainingUnits, &move.targetRemainingG, &move.targetRemainingUnits,
		); err != nil {
			rows.Close()
			return err
		}
		moves = append(moves, move)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if len(moves) == 0 {
		return fmt.Errorf("finished product transfer batch trace is missing")
	}
	for _, move := range moves {
		if move.targetRemainingG < move.qtyG || move.targetRemainingUnits < move.qtyUnits {
			return fmt.Errorf("transferred finished stock batch %s has been consumed; create a correction document instead", move.targetCode)
		}
	}

	sourceRollingG := beforeFromUnits*item.SpecG + beforeFromLoose
	targetRollingG := beforeToUnits*item.SpecG + beforeToLoose
	sourceRollingUnits, targetRollingUnits := beforeFromUnits, beforeToUnits
	for _, move := range moves {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.stock_batches SET remaining_g=remaining_g+$2,remaining_units=remaining_units+$3 WHERE id=$1`, r.schema), move.sourceID, move.qtyG, move.qtyUnits); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.stock_batches SET remaining_g=remaining_g-$2,remaining_units=remaining_units-$3 WHERE id=$1`, r.schema), move.targetID, move.qtyG, move.qtyUnits); err != nil {
			return err
		}
		if err := insertLedgerTx(ctx, tx, r.schema, ledgerEntry{
			ItemType: itemTypeFinishedProduct, ItemID: item.ProductID, ItemName: item.ItemName, OwnerCustomerID: effectiveTransferOwner(item),
			SpecG: item.SpecG, BomSpecID: item.BomSpecID, BomVariantID: move.bomVariantID, Warehouse: item.ToWarehouse,
			SourceDocType: "stock_entry_cancel", SourceDocID: detail.ID, SourceBatchCode: move.targetCode, SourceBatchID: detail.EntryNo,
			BeforeG: targetRollingG, ChangeG: -move.qtyG, AfterG: targetRollingG - move.qtyG,
			BeforeUnits: targetRollingUnits, ChangeUnits: -move.qtyUnits, AfterUnits: targetRollingUnits - move.qtyUnits, Operator: actor,
		}); err != nil {
			return err
		}
		targetRollingG -= move.qtyG
		targetRollingUnits -= move.qtyUnits
		if err := insertLedgerTx(ctx, tx, r.schema, ledgerEntry{
			ItemType: itemTypeFinishedProduct, ItemID: item.ProductID, ItemName: item.ItemName, OwnerCustomerID: item.OwnerCustomerID,
			SpecG: item.SpecG, BomSpecID: item.BomSpecID, BomVariantID: move.bomVariantID, Warehouse: item.FromWarehouse,
			SourceDocType: "stock_entry_cancel", SourceDocID: detail.ID, SourceBatchCode: move.sourceCode, SourceBatchID: detail.EntryNo,
			BeforeG: sourceRollingG, ChangeG: move.qtyG, AfterG: sourceRollingG + move.qtyG,
			BeforeUnits: sourceRollingUnits, ChangeUnits: move.qtyUnits, AfterUnits: sourceRollingUnits + move.qtyUnits, Operator: actor,
		}); err != nil {
			return err
		}
		sourceRollingG += move.qtyG
		sourceRollingUnits += move.qtyUnits
	}
	return nil
}

func (r Repository) adjustMaterialOnhandTx(ctx context.Context, tx pgx.Tx, materialID, changeG, changeUnits int64) error {
	var beforeG, beforeUnits int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT onhand_g,onhand_units FROM %s.materials WHERE id=$1 FOR UPDATE`, r.schema), materialID).Scan(&beforeG, &beforeUnits); err != nil {
		return err
	}
	if beforeG+changeG < 0 || beforeUnits+changeUnits < 0 {
		return fmt.Errorf("material onhand insufficient")
	}
	_, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.materials SET onhand_g=$2,onhand_units=$3,updated_at=now() WHERE id=$1`, r.schema), materialID, beforeG+changeG, beforeUnits+changeUnits)
	return err
}

func materialWarehouseBalanceTx(ctx context.Context, tx pgx.Tx, schema string, materialID int64, warehouse string) (int64, int64, error) {
	var qtyG, qtyUnits int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(SUM(qty_g),0)::bigint,COALESCE(SUM(qty_units),0)::bigint
		FROM %s.material_batch_locations WHERE material_id=$1 AND warehouse=$2
	`, schema), materialID, warehouse).Scan(&qtyG, &qtyUnits)
	return qtyG, qtyUnits, err
}

func materialBatchLocationBalanceTx(ctx context.Context, tx pgx.Tx, schema string, batchID int64, warehouse string) (int64, int64, error) {
	var qtyG, qtyUnits int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT qty_g,qty_units FROM %s.material_batch_locations
		WHERE material_batch_id=$1 AND warehouse=$2 FOR UPDATE
	`, schema), batchID, warehouse).Scan(&qtyG, &qtyUnits)
	if err == pgx.ErrNoRows {
		return 0, 0, nil
	}
	return qtyG, qtyUnits, err
}

func stockItemTotalCost(qtyG, qtyUnits int64, unitCost float64) float64 {
	if qtyG > 0 {
		return math.Round((float64(qtyG)/1000*unitCost)*10000) / 10000
	}
	return math.Round((float64(qtyUnits)*unitCost)*10000) / 10000
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
