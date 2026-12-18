package production

import (
	"context"
	"fmt"
	"math"
	productionapp "orderapp/internal/application/production"
	stockdomain "orderapp/internal/domain/stock"
	postgresinfra "orderapp/internal/infrastructure/postgres"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func (r Repository) CreateStockEntry(ctx context.Context, cmd productionapp.StockEntryCommand) (productionapp.StockEntryDetail, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return productionapp.StockEntryDetail{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if cmd.WorkOrderID > 0 {
		if err := requireLegacyExecutionTx(ctx, tx, r.schema, cmd.WorkOrderID); err != nil {
			return productionapp.StockEntryDetail{}, err
		}
	}
	detail, err := createStockEntryRecordTx(ctx, tx, r.schema, cmd, true)
	if err != nil {
		return productionapp.StockEntryDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return productionapp.StockEntryDetail{}, err
	}
	return detail, nil
}

func (r Repository) ListStockEntries(ctx context.Context, query productionapp.StockEntryQuery) ([]productionapp.StockEntryRow, error) {
	where := []string{"1=1"}
	args := []any{}
	if query.EntryType != "" {
		args = append(args, query.EntryType)
		where = append(where, fmt.Sprintf("se.entry_type=$%d", len(args)))
	}
	if query.Status != "" {
		args = append(args, query.Status)
		where = append(where, fmt.Sprintf("se.status=$%d", len(args)))
	}
	if query.WorkOrderID > 0 {
		args = append(args, query.WorkOrderID)
		where = append(where, fmt.Sprintf("se.work_order_id=$%d", len(args)))
	}
	if query.JobCardID > 0 {
		args = append(args, query.JobCardID)
		where = append(where, fmt.Sprintf("se.job_card_id=$%d", len(args)))
	}
	args = append(args, query.Limit)
	limitArg := len(args)
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT se.id,se.entry_no,se.entry_type,se.status,se.work_order_id,se.job_card_id,se.running_item_id,
		       se.source_type,se.source_id,COUNT(si.id)::bigint,COALESCE(SUM(si.qty_g),0)::bigint,COALESCE(SUM(si.qty_units),0)::bigint,
		       COALESCE(SUM(si.total_cost),0)::float8,se.operator,se.note,to_char(se.created_at,'YYYY-MM-DD HH24:MI')
		FROM %s.stock_entries se
		LEFT JOIN %s.stock_entry_items si ON si.stock_entry_id=se.id
		WHERE %s
		GROUP BY se.id
		ORDER BY se.created_at DESC,se.id DESC
		LIMIT $%d
	`, r.schema, r.schema, strings.Join(where, " AND "), limitArg), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]productionapp.StockEntryRow, 0)
	for rows.Next() {
		var row productionapp.StockEntryRow
		if err := rows.Scan(&row.ID, &row.EntryNo, &row.EntryType, &row.Status, &row.WorkOrderID, &row.JobCardID, &row.RunningItemID, &row.SourceType, &row.SourceID, &row.ItemCount, &row.TotalQtyG, &row.TotalQtyUnits, &row.TotalCost, &row.Operator, &row.Note, &row.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r Repository) GetStockEntry(ctx context.Context, id int64) (productionapp.StockEntryDetail, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return productionapp.StockEntryDetail{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	detail, err := loadStockEntryDetailTx(ctx, tx, r.schema, id)
	if err != nil {
		return productionapp.StockEntryDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return productionapp.StockEntryDetail{}, err
	}
	return detail, nil
}

func (r Repository) ListWorkOrderLedgerEntries(ctx context.Context, query productionapp.WorkOrderLedgerQuery) ([]productionapp.WorkOrderLedgerEntryRow, error) {
	where, args := workOrderLedgerWhere(query)
	args = append(args, query.Limit)
	limitArg := len(args)
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT l.id,
		       COALESCE(se.id,0),
		       COALESCE(se.entry_no,''),
		       COALESCE(se.entry_type, CASE WHEN l.source_doc_type IN('production_run','production_operation_event','operation_completion') THEN 'finished_receipt' WHEN l.source_doc_type='production_input_return' THEN 'material_return' ELSE '' END),
		       l.item_type,l.item_id,l.item_name,l.spec_g,l.warehouse,
		       l.qty_change_g,l.qty_after_g,l.qty_change_units,l.qty_after_units,
		       l.source_doc_type,l.source_doc_id,l.source_batch_code,l.operator,
		       to_char(l.created_at,'YYYY-MM-DD HH24:MI')
		FROM %s.stock_ledger_entries l
		LEFT JOIN %s.stock_entries se ON se.id=l.source_doc_id AND l.source_doc_type='stock_entry'
		LEFT JOIN %s.work_orders wo ON (wo.running_item_id=l.source_doc_id AND l.source_doc_type='production_run') OR (l.source_doc_type IN('production_operation_event','operation_completion','operation_correction','production_input_return') AND EXISTS(SELECT 1 FROM %s.production_operation_events ev WHERE ev.id=l.source_doc_id AND ev.work_order_id=wo.id))
		WHERE %s
		ORDER BY l.created_at DESC,l.id DESC
		LIMIT $%d
	`, r.schema, r.schema, r.schema, r.schema, strings.Join(where, " AND "), limitArg), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]productionapp.WorkOrderLedgerEntryRow, 0)
	for rows.Next() {
		var row productionapp.WorkOrderLedgerEntryRow
		if err := rows.Scan(
			&row.ID, &row.StockEntryID, &row.EntryNo, &row.EntryType,
			&row.ItemType, &row.ItemID, &row.ItemName, &row.SpecG, &row.Warehouse,
			&row.QtyChangeG, &row.QtyAfterG, &row.QtyChangeUnits, &row.QtyAfterUnits,
			&row.SourceDocType, &row.SourceDocID, &row.SourceBatchCode, &row.Operator, &row.CreatedAt,
		); err != nil {
			return nil, err
		}
		row.Purpose = productionapp.StockEntryPurposeForType(row.EntryType)
		out = append(out, row)
	}
	return out, rows.Err()
}

func workOrderLedgerWhere(query productionapp.WorkOrderLedgerQuery) ([]string, []any) {
	args := []any{}
	where := []string{"1=1"}
	evidencePredicates := []string{}
	if query.WorkOrderID > 0 {
		args = append(args, query.WorkOrderID)
		evidencePredicates = append(evidencePredicates, fmt.Sprintf("(se.work_order_id=$%d OR wo.id=$%d)", len(args), len(args)))
	}
	if query.RunningItemID > 0 {
		args = append(args, query.RunningItemID)
		evidencePredicates = append(evidencePredicates, fmt.Sprintf("(se.running_item_id=$%d OR (l.source_doc_type='production_run' AND l.source_doc_id=$%d) OR wo.running_item_id=$%d)", len(args), len(args), len(args)))
	}
	if len(evidencePredicates) > 0 {
		where = append(where, "("+strings.Join(evidencePredicates, " OR ")+")")
	}
	return where, args
}

func createStockEntryRecordTx(ctx context.Context, tx pgx.Tx, schema string, cmd productionapp.StockEntryCommand, writeLedger bool) (productionapp.StockEntryDetail, error) {
	tempEntryNo := fmt.Sprintf("SE-TMP-%d", time.Now().UnixNano())
	var entryID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.stock_entries(
			entry_no,entry_type,purpose,is_return,status,work_order_id,job_card_id,running_item_id,
			source_type,source_id,return_source,operator,note,submitted_at,created_at,updated_at
		)
		VALUES($1,$2,$3,$4,'submitted',$5,$6,$7,$8,$9,$10,$11,$12,now(),now(),now())
		RETURNING id
	`, schema), tempEntryNo, cmd.EntryType, cmd.Purpose, cmd.IsReturn, cmd.WorkOrderID, cmd.JobCardID, cmd.RunningItemID, cmd.SourceType, cmd.SourceID, cmd.ReturnSource, cmd.Operator, cmd.Note).Scan(&entryID); err != nil {
		return productionapp.StockEntryDetail{}, err
	}
	entryNo := fmt.Sprintf("SE-%010d", entryID)
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.stock_entries SET entry_no=$2 WHERE id=$1`, schema), entryID, entryNo); err != nil {
		return productionapp.StockEntryDetail{}, err
	}
	for _, item := range cmd.Items {
		totalCost := item.UnitCost
		if item.QtyG > 0 {
			totalCost = (float64(item.QtyG) / 1000.0) * item.UnitCost
		} else if item.QtyUnits > 0 {
			totalCost = float64(item.QtyUnits) * item.UnitCost
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.stock_entry_items(
				stock_entry_id,material_id,product_id,bom_spec_id,bom_variant_id,item_type,item_name,spec_g,
				from_warehouse,to_warehouse,owner_customer_id,qty_g,qty_units,batch_code,unit_cost,total_cost
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
		`, schema), entryID, item.MaterialID, item.ProductID, item.BomSpecID, item.BomVariantID, item.ItemType, item.ItemName, item.SpecG, item.FromWarehouse, item.ToWarehouse, item.OwnerCustomerID, item.QtyG, item.QtyUnits, item.BatchCode, item.UnitCost, totalCost); err != nil {
			return productionapp.StockEntryDetail{}, err
		}
		if writeLedger {
			if err := insertStockEntryLedgerTx(ctx, tx, schema, entryID, entryNo, cmd, item); err != nil {
				return productionapp.StockEntryDetail{}, err
			}
		}
	}
	if err := reservePurchasedDripReceiptTx(ctx, tx, schema, cmd); err != nil {
		return productionapp.StockEntryDetail{}, err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, schema, cmd.Operator, "stock_entry", &entryID, "submit", postgresinfra.StrPtr("entry_type"), nil, postgresinfra.StrPtr(cmd.EntryType), postgresinfra.AuditMeta{"entry_no": entryNo, "purpose": cmd.Purpose, "is_return": cmd.IsReturn, "work_order_id": cmd.WorkOrderID, "job_card_id": cmd.JobCardID, "running_item_id": cmd.RunningItemID, "source_type": cmd.SourceType, "source_id": cmd.SourceID}); err != nil {
		return productionapp.StockEntryDetail{}, err
	}
	return loadStockEntryDetailTx(ctx, tx, schema, entryID)
}

func createProductCompletionStockEntryTx(
	ctx context.Context,
	tx pgx.Tx,
	schema string,
	workOrderID int64,
	run ProduceRunRow,
	warehouse string,
	finished InvQty,
	finishedTotalG int64,
	actualCost float64,
	operator string,
	note string,
) (productionapp.StockEntryDetail, error) {
	var linked bool
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT EXISTS(
			SELECT 1 FROM %s.work_orders
			WHERE id=$1 AND running_item_id=$2
		)
	`, schema), workOrderID, run.ID).Scan(&linked); err != nil {
		return productionapp.StockEntryDetail{}, err
	}
	if !linked {
		return productionapp.StockEntryDetail{}, fmt.Errorf("work order does not match running item")
	}
	unitCost := float64(0)
	if finishedTotalG > 0 {
		unitCost = actualCost / (float64(finishedTotalG) / 1000)
	} else if finished.Units > 0 {
		unitCost = actualCost / float64(finished.Units)
	}
	return createStockEntryRecordTx(ctx, tx, schema, productionapp.StockEntryCommand{
		EntryType:     "finished_receipt",
		Purpose:       "manufacture",
		WorkOrderID:   workOrderID,
		RunningItemID: run.ID,
		SourceType:    "work_order_complete",
		SourceID:      workOrderID,
		Operator:      operator,
		Note:          note,
		Items: []productionapp.StockEntryItemCommand{{
			ProductID: run.ProductID, ItemType: stockItemTypeFinishedProduct,
			BomSpecID: run.BomSpecID, BomVariantID: run.BomVariantID,
			ItemName: run.Product, SpecG: run.SpecG, ToWarehouse: warehouse,
			OwnerCustomerID: run.OwnerCustomerID,
			QtyG:            finishedTotalG, QtyUnits: finished.Units,
			BatchCode: finishedProductionBatchCode(run.ID), UnitCost: unitCost,
		}},
	}, false)
}

func insertStockEntryLedgerTx(ctx context.Context, tx pgx.Tx, schema string, entryID int64, entryNo string, cmd productionapp.StockEntryCommand, item productionapp.StockEntryItemCommand) error {
	itemID := item.MaterialID
	if item.ProductID > 0 {
		itemID = item.ProductID
	}
	itemName := item.ItemName
	qty := stockLedgerQty{ChangeG: item.QtyG, AfterG: item.QtyG, ChangeUnits: item.QtyUnits, AfterUnits: item.QtyUnits}
	if item.FromWarehouse != "" {
		fromQty := qty
		fromQty.ChangeG = -item.QtyG
		fromQty.AfterG = -item.QtyG
		fromQty.ChangeUnits = -item.QtyUnits
		fromQty.AfterUnits = -item.QtyUnits
		if err := insertStockLedgerEntryWithBomSpecOwnedTx(ctx, tx, schema, item.ItemType, itemID, itemName, item.BomSpecID, item.BomVariantID, item.OwnerCustomerID, item.SpecG, item.FromWarehouse, "stock_entry", entryID, item.BatchCode, entryNo, fromQty, cmd.Operator); err != nil {
			return err
		}
	}
	if item.ToWarehouse != "" {
		return insertStockLedgerEntryWithBomSpecOwnedTx(ctx, tx, schema, item.ItemType, itemID, itemName, item.BomSpecID, item.BomVariantID, item.OwnerCustomerID, item.SpecG, item.ToWarehouse, "stock_entry", entryID, item.BatchCode, entryNo, qty, cmd.Operator)
	}
	return nil
}

func loadStockEntryDetailTx(ctx context.Context, tx pgx.Tx, schema string, id int64) (productionapp.StockEntryDetail, error) {
	var detail productionapp.StockEntryDetail
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT id,entry_no,entry_type,status,work_order_id,job_card_id,running_item_id,source_type,source_id,operator,note,to_char(created_at,'YYYY-MM-DD HH24:MI')
		FROM %s.stock_entries
		WHERE id=$1
	`, schema), id).Scan(&detail.ID, &detail.EntryNo, &detail.EntryType, &detail.Status, &detail.WorkOrderID, &detail.JobCardID, &detail.RunningItemID, &detail.SourceType, &detail.SourceID, &detail.Operator, &detail.Note, &detail.CreatedAt)
	if err == pgx.ErrNoRows {
		return productionapp.StockEntryDetail{}, fmt.Errorf("stock entry not found")
	}
	if err != nil {
		return productionapp.StockEntryDetail{}, err
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT id,stock_entry_id,material_id,product_id,bom_spec_id,bom_variant_id,item_type,item_name,spec_g,from_warehouse,to_warehouse,COALESCE(owner_customer_id,0),qty_g,qty_units,batch_code,COALESCE(unit_cost,0)::float8,COALESCE(total_cost,0)::float8
		FROM %s.stock_entry_items
		WHERE stock_entry_id=$1
		ORDER BY id
	`, schema), id)
	if err != nil {
		return productionapp.StockEntryDetail{}, err
	}
	defer rows.Close()
	detail.Items = make([]productionapp.StockEntryItemRow, 0)
	for rows.Next() {
		var item productionapp.StockEntryItemRow
		if err := rows.Scan(&item.ID, &item.StockEntryID, &item.MaterialID, &item.ProductID, &item.BomSpecID, &item.BomVariantID, &item.ItemType, &item.ItemName, &item.SpecG, &item.FromWarehouse, &item.ToWarehouse, &item.OwnerCustomerID, &item.QtyG, &item.QtyUnits, &item.BatchCode, &item.UnitCost, &item.TotalCost); err != nil {
			return productionapp.StockEntryDetail{}, err
		}
		detail.Items = append(detail.Items, item)
	}
	return detail, rows.Err()
}

func (r Repository) TransitionJobCard(ctx context.Context, cmd productionapp.JobCardActionCommand) (productionapp.JobCardActionResult, error) {
	var policy string
	if err := r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT w.material_consumption_policy FROM %s.job_cards j JOIN %s.work_orders w ON w.id=j.work_order_id WHERE j.id=$1`, r.schema, r.schema), cmd.ID).Scan(&policy); err != nil {
		return productionapp.JobCardActionResult{}, err
	}
	if policy == "bom_start_v1" && cmd.Action == "start" {
		return r.startOperation(ctx, cmd)
	}
	var automatic bool
	if err := r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %[1]s.job_cards j JOIN %[1]s.work_orders w ON w.id=j.work_order_id CROSS JOIN LATERAL jsonb_array_elements(COALESCE(w.process_snapshot_json->'operations','[]'::jsonb)) op WHERE j.id=$1 AND (op->>'seq')::int=j.sequence_no AND NULLIF(op->>'execution_json','')::jsonb->>'version'='1')`, r.schema), cmd.ID).Scan(&automatic); err != nil {
		return productionapp.JobCardActionResult{}, err
	}
	if cmd.Action == "complete" && (policy == "bom_start_v1" || automatic || cmd.ExpectedVersion != "") {
		return r.completeOperation(ctx, cmd)
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return productionapp.JobCardActionResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Serialize start with roster save and handover before locking any task rows.
	if cmd.Action == "start" {
		week, _, dateErr := productionapp.NormalizeProductionRosterWeek(productionWorkDate(), nil)
		if dateErr != nil {
			return productionapp.JobCardActionResult{}, dateErr
		}
		if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, r.schema+":production_roster:"+week); err != nil {
			return productionapp.JobCardActionResult{}, err
		}
		if err = lockProductionFinancePeriodTx(ctx, tx, r.schema); err != nil {
			return productionapp.JobCardActionResult{}, err
		}
	}

	var workOrderID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT work_order_id FROM %s.job_cards WHERE id=$1`, r.schema), cmd.ID).Scan(&workOrderID); err != nil {
		if err == pgx.ErrNoRows {
			return productionapp.JobCardActionResult{}, fmt.Errorf("job card not found")
		}
		return productionapp.JobCardActionResult{}, err
	}
	if err := checkBOMStartWriteTx(ctx, tx, r.schema, workOrderID); err != nil {
		return productionapp.JobCardActionResult{}, err
	}
	var workOrderStatus string
	var runningItemID int64
	var inventoryQtyPerSalesUnit float64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT status,COALESCE(running_item_id,0),COALESCE(inventory_qty_per_sales_unit,0)::float8
		FROM %s.work_orders
		WHERE id=$1
		FOR UPDATE
	`, r.schema), workOrderID).Scan(&workOrderStatus, &runningItemID, &inventoryQtyPerSalesUnit); err != nil {
		if err == pgx.ErrNoRows {
			return productionapp.JobCardActionResult{}, fmt.Errorf("work order not found for job card")
		}
		return productionapp.JobCardActionResult{}, err
	}
	var currentStatus string
	var currentCostMethod string
	var workstationID int64
	var sequenceNo int
	var workstation string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT status,COALESCE(NULLIF(cost_method,''),'time'),COALESCE(workstation_id,0),COALESCE(NULLIF(workstation,''),NULLIF(work_center,''),''),sequence_no
		FROM %s.job_cards
		WHERE id=$1 AND work_order_id=$2
		FOR UPDATE
	`, r.schema), cmd.ID, workOrderID).Scan(&currentStatus, &currentCostMethod, &workstationID, &workstation, &sequenceNo); err != nil {
		if err == pgx.ErrNoRows {
			return productionapp.JobCardActionResult{}, fmt.Errorf("job card not found")
		}
		return productionapp.JobCardActionResult{}, err
	}
	if cmd.Action == "start" && !jobCardStartAllowedForWorkOrder(workOrderStatus, runningItemID) {
		return productionapp.JobCardActionResult{}, fmt.Errorf("work order must be running before job card start")
	}
	if !validJobCardTransition(currentStatus, cmd.Action) {
		return productionapp.JobCardActionResult{}, fmt.Errorf("invalid job card action %s from %s", cmd.Action, currentStatus)
	}
	if cmd.Action == "start" {
		owner, rosterEnabled, ownerErr := resolveProductionWorkstationOwnerTx(ctx, tx, r.schema, workstationID, workstation, productionWorkDate())
		if ownerErr != nil {
			return productionapp.JobCardActionResult{}, ownerErr
		}
		if rosterEnabled {
			if owner.EmployeeID <= 0 {
				return productionapp.JobCardActionResult{}, fmt.Errorf("今日该工位无人值班，请先完成排班")
			}
			if cmd.EmployeeID > 0 && cmd.EmployeeID != owner.EmployeeID {
				return productionapp.JobCardActionResult{}, fmt.Errorf("今日该工位负责人为%s，请由负责人登录后开工", owner.EmployeeName)
			}
			cmd.EmployeeID = owner.EmployeeID
			cmd.AssignedEmployeeName = owner.EmployeeName
		}
		if !automatic {
			if err := ensureJobCardTaskReadyTx(ctx, tx, r.schema, workOrderID, cmd.ID, cmd.AssignedEmployeeName, cmd.Operator); err != nil {
				return productionapp.JobCardActionResult{}, err
			}
		}
		if workOrderStatus == "released" && runningItemID <= 0 {
			started, err := r.startWorkOrderTx(ctx, tx, productionapp.WorkOrderStartCommand{ID: workOrderID, Operator: cmd.Operator}, false)
			if err != nil {
				return productionapp.JobCardActionResult{}, err
			}
			workOrderStatus = started.WorkOrder.Status
			runningItemID = started.RunningItemID
		}
	}
	if !automatic && (cmd.Action == "resume" || cmd.Action == "complete") {
		if err := ensureJobCardPredecessorCompletedTx(ctx, tx, r.schema, workOrderID, sequenceNo); err != nil {
			return productionapp.JobCardActionResult{}, err
		}
	}
	actualPieceQty := actualPieceQuantity(cmd.MetricsJSON, cmd.ActualOutputQty, inventoryQtyPerSalesUnit)
	if cmd.Action == "complete" && normalizeProductionCostMethod(currentCostMethod) == "piece" && actualPieceQty <= 0 {
		return productionapp.JobCardActionResult{}, fmt.Errorf("计件工序完成时必须填写成品件数，或提供可按冻结规格换算的实际产出数量")
	}
	nextStatus := nextJobCardStatus(cmd.Action)
	switch cmd.Action {
	case "start":
		_, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.job_cards SET status=$2,started_at=now(),operator=$3,assigned_employee_id=CASE WHEN $4>0 THEN $4 ELSE assigned_employee_id END,assigned_to=CASE WHEN $4>0 THEN $5 ELSE assigned_to END WHERE id=$1`, r.schema), cmd.ID, nextStatus, cmd.Operator, cmd.EmployeeID, cmd.AssignedEmployeeName)
	case "pause":
		if automatic {
			_, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.job_cards SET metrics_json=metrics_json||jsonb_build_object('timer_elapsed_seconds',COALESCE((metrics_json->>'timer_elapsed_seconds')::numeric,0)+GREATEST(0,EXTRACT(EPOCH FROM now()-COALESCE(resumed_at,started_at,now())))) WHERE id=$1`, r.schema), cmd.ID)
			if err != nil {
				return productionapp.JobCardActionResult{}, err
			}
		}
		_, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.job_cards SET status=$2,paused_at=now(),operator=$3 WHERE id=$1`, r.schema), cmd.ID, nextStatus, cmd.Operator)
	case "resume":
		_, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.job_cards SET status=$2,resumed_at=now(),operator=$3 WHERE id=$1`, r.schema), cmd.ID, nextStatus, cmd.Operator)
	case "complete":
		_, err = tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.job_cards
			SET status=$2,
			    completed_at=now(),
			    operator=$3,
			    actual_input_qty=$4,
			    actual_output_qty=$5,
			    actual_loss_qty=$6,
			    actual_loss_rate=$7,
			    loss_reason=$8,
			    exception_reason=$9,
			    metrics_json=$10::jsonb,
			    actual_minutes=$11,
			    actual_operation_cost=CASE
			        WHEN COALESCE(NULLIF(cost_method,''),'time')='piece'
			            THEN CASE WHEN $12 > 0
			                THEN ROUND($12::numeric * COALESCE(piece_rate,0), 4)
			                ELSE actual_operation_cost
			            END
			        WHEN $11 > 0 THEN ROUND(($11::numeric / 60.0) * COALESCE(hourly_rate,0), 4)
			        ELSE actual_operation_cost
			    END
			WHERE id=$1
		`, r.schema), cmd.ID, nextStatus, cmd.Operator, cmd.ActualInputQty, cmd.ActualOutputQty, cmd.ActualLossQty, cmd.ActualLossRate, cmd.LossReason, cmd.ExceptionReason, cmd.MetricsJSON, cmd.ActualMinutes, actualPieceQty)
	}
	if err != nil {
		return productionapp.JobCardActionResult{}, err
	}
	if cmd.Action == "start" {
		if err = checkSeenCustomerNotes(ctx, tx, r.schema, cmd.ID, cmd.SeenCustomerNoteRevisions); err != nil {
			return productionapp.JobCardActionResult{}, err
		}
	}
	summary, err := operationSummaryJSONForWorkOrderTx(ctx, tx, r.schema, workOrderID)
	if err != nil {
		return productionapp.JobCardActionResult{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.work_orders SET operation_summary_json=$2::jsonb WHERE id=$1`, r.schema), workOrderID, summary); err != nil {
		return productionapp.JobCardActionResult{}, err
	}
	if err := updateWorkOrderStatusFromJobCardsTx(ctx, tx, r.schema, workOrderID); err != nil {
		return productionapp.JobCardActionResult{}, err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Operator, "job_card", &cmd.ID, cmd.Action, postgresinfra.StrPtr("status"), postgresinfra.StrPtr(currentStatus), postgresinfra.StrPtr(nextStatus), postgresinfra.AuditMeta{"work_order_id": workOrderID, "employee_id": cmd.EmployeeID, "employee_name": cmd.AssignedEmployeeName, "actual_input_qty": cmd.ActualInputQty, "actual_output_qty": cmd.ActualOutputQty, "actual_piece_qty": actualPieceQty, "actual_loss_qty": cmd.ActualLossQty, "actual_loss_rate": cmd.ActualLossRate, "actual_minutes": cmd.ActualMinutes, "loss_reason": cmd.LossReason, "exception_reason": cmd.ExceptionReason}); err != nil {
		return productionapp.JobCardActionResult{}, err
	}
	card, err := loadJobCardRowTx(ctx, tx, r.schema, cmd.ID)
	if err != nil {
		return productionapp.JobCardActionResult{}, err
	}
	workOrder, err := loadWorkOrderExecutionRowTx(ctx, tx, r.schema, workOrderID)
	if err != nil {
		return productionapp.JobCardActionResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return productionapp.JobCardActionResult{}, err
	}
	return productionapp.JobCardActionResult{JobCard: card, WorkOrder: workOrder}, nil
}

func (r Repository) CompleteWorkOrder(ctx context.Context, cmd productionapp.WorkOrderCompleteCommand) (productionapp.WorkOrderCompleteResult, error) {
	wo, incomplete, err := r.workOrderCompletionPrecheck(ctx, cmd.ID)
	if err != nil {
		return productionapp.WorkOrderCompleteResult{}, err
	}
	var policy string
	if err = r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT material_consumption_policy FROM %s.work_orders WHERE id=$1`, r.schema), cmd.ID).Scan(&policy); err != nil {
		return productionapp.WorkOrderCompleteResult{}, err
	}
	if policy == "bom_start_v1" {
		return productionapp.WorkOrderCompleteResult{}, fmt.Errorf("请先确认用料并开工；请在工位完成或生产记录中更正")
	}
	if wo.RunningItemID <= 0 {
		return productionapp.WorkOrderCompleteResult{}, fmt.Errorf("work order has not started")
	}
	if wo.OutputType == "material" {
		return r.completeMaterialOutputWorkOrder(ctx, wo, cmd)
	}
	partial := cmd.CompletionMode == "partial"
	if incomplete > 0 && !partial {
		return productionapp.WorkOrderCompleteResult{}, fmt.Errorf("work order has unfinished job cards")
	}
	if wo.Status == "completed" && cmd.RequestID == "" {
		return productionapp.WorkOrderCompleteResult{}, fmt.Errorf("work order already completed")
	}
	if wo.OutputType == "material" {
		return r.completeMaterialOutputWorkOrder(ctx, wo, cmd)
	}
	completionWarehouse, err := completionWarehouseForWorkOrder(wo, cmd.Warehouse)
	if err != nil {
		return productionapp.WorkOrderCompleteResult{}, err
	}
	finished, err := r.Finish(ctx, productionapp.FinishCommand{
		ID: wo.RunningItemID, WorkOrderID: wo.ID, StockDocumentID: cmd.StockDocumentID,
		FinishedUnits: cmd.FinishedUnits, FinishedLooseG: cmd.FinishedLooseG, HasFinishedInput: true,
		Warehouse: completionWarehouse, Partial: partial, RequestID: cmd.RequestID, ExpectedReceiptVersion: cmd.ExpectedReceiptVersion,
		ConsumedInputG: cmd.ConsumedInputG, Operator: cmd.Operator, Note: cmd.Note,
	})
	if err != nil {
		return productionapp.WorkOrderCompleteResult{}, err
	}

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return productionapp.WorkOrderCompleteResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	stockEntryID := cmd.StockDocumentID
	if stockEntryID <= 0 {
		stockEntryID = finished.StockEntryID
	}
	if stockEntryID <= 0 {
		return productionapp.WorkOrderCompleteResult{}, fmt.Errorf("finished receipt was not created")
	}
	entry, err := loadStockEntryDetailTx(ctx, tx, r.schema, stockEntryID)
	if err != nil {
		return productionapp.WorkOrderCompleteResult{}, err
	}
	cost, err := loadBatchCostForRunningItemTx(ctx, tx, r.schema, wo.RunningItemID)
	if err != nil {
		return productionapp.WorkOrderCompleteResult{}, err
	}
	updated, err := loadWorkOrderExecutionRowTx(ctx, tx, r.schema, wo.ID)
	if err != nil {
		return productionapp.WorkOrderCompleteResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return productionapp.WorkOrderCompleteResult{}, err
	}
	return productionapp.WorkOrderCompleteResult{WorkOrder: updated, StockEntries: []productionapp.StockEntryRow{stockEntryRowFromDetail(entry)}, Cost: cost}, nil
}

func completionWarehouseForWorkOrder(wo productionapp.WorkOrderRow, requested string) (string, error) {
	requested = strings.TrimSpace(requested)
	target := strings.TrimSpace(wo.TargetWarehouse)
	if target == "" {
		if wo.ProcessingRequestItemID > 0 {
			return "", fmt.Errorf("customer processing target warehouse missing")
		}
		target = stockdomain.WarehouseFinishedGoods
	}
	if requested != "" && requested != target {
		return "", fmt.Errorf("production completion warehouse must match frozen work order target warehouse: %s", target)
	}
	return target, nil
}

func validJobCardTransition(current, action string) bool {
	switch action {
	case "start":
		return current == "pending" || current == "ready"
	case "pause":
		return current == "running"
	case "resume":
		return current == "paused"
	case "complete":
		return current == "running" || current == "paused"
	default:
		return false
	}
}

func jobCardStartAllowedForWorkOrder(status string, runningItemID int64) bool {
	if strings.TrimSpace(status) == "released" && runningItemID <= 0 {
		return true
	}
	if runningItemID <= 0 {
		return false
	}
	switch strings.TrimSpace(status) {
	case "running", "partially_completed":
		return true
	default:
		return false
	}
}

func ensureJobCardTaskReadyTx(ctx context.Context, tx pgx.Tx, schema string, workOrderID, jobCardID int64, resolvedOwner, actor string) error {
	var sequenceNo, minSequence int
	var assignedTo, workstation, workCenter string
	var plannedInput, sequenceInput float64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT jc.sequence_no,COALESCE(jc.assigned_to,''),COALESCE(jc.workstation,''),COALESCE(jc.work_center,''),
		       COALESCE(jc.planned_input_qty,0)::float8,
		       COALESCE((SELECT MIN(sequence_no) FROM %s.job_cards WHERE work_order_id=jc.work_order_id),jc.sequence_no),
		       COALESCE((SELECT SUM(planned_input_qty) FROM %s.job_cards WHERE work_order_id=jc.work_order_id AND sequence_no=jc.sequence_no AND status<>'cancelled'),0)::float8
		FROM %s.job_cards jc WHERE jc.id=$1 AND jc.work_order_id=$2 FOR UPDATE
	`, schema, schema, schema), jobCardID, workOrderID).Scan(&sequenceNo, &assignedTo, &workstation, &workCenter, &plannedInput, &minSequence, &sequenceInput); err != nil {
		return err
	}
	if strings.TrimSpace(assignedTo) == "" && strings.TrimSpace(resolvedOwner) == "" {
		return fmt.Errorf("本任务尚未分配执行人")
	}
	if strings.TrimSpace(firstNonEmpty(workstation, workCenter)) == "" {
		return fmt.Errorf("本任务尚未分配工位")
	}
	var qualityResult string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE((
			SELECT lower(COALESCE(qi.result,'')) FROM %s.quality_inspections qi
			JOIN %s.work_orders wo ON wo.id=$1
			WHERE qi.work_order_id=$1 OR qi.job_card_id=$2
			   OR (qi.work_order_id=0 AND qi.job_card_id=0 AND qi.reference_no IN (wo.work_order_no,$1::text,$2::text))
			ORDER BY qi.created_at DESC,qi.id DESC LIMIT 1
		),'')
	`, schema, schema), workOrderID, jobCardID).Scan(&qualityResult); err != nil && !strings.Contains(err.Error(), "quality_inspections") {
		return err
	}
	if taskQualityResultBlocks(qualityResult) {
		return fmt.Errorf("本任务仍被质检冻结，请先处理质检")
	}
	if sequenceNo > minSequence {
		return ensureJobCardPredecessorCompletedTx(ctx, tx, schema, workOrderID, sequenceNo)
	}
	if plannedInput <= 0 || sequenceInput <= 0 {
		return fmt.Errorf("本任务缺少冻结批次数量，请先确认工序拆分")
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT id,COALESCE(NULLIF(component_type,''),'material'),material_id,material_name,unit,
		       GREATEST(0,required_g),GREATEST(0,required_units),
	       COALESCE(NULLIF(source_warehouse,''),'wip'),COALESCE(source_owner_customer_id,0)
		FROM %s.work_order_material_reservations
		WHERE work_order_id=$1 AND status='reserved'
		ORDER BY id FOR UPDATE
	`, schema), workOrderID)
	if err != nil {
		return err
	}
	type reservation struct {
		id, materialID, requiredG, requiredUnits   int64
		ownerCustomerID                            int64
		componentType, name, unit, sourceWarehouse string
	}
	reservations := make([]reservation, 0)
	for rows.Next() {
		var row reservation
		if err := rows.Scan(&row.id, &row.componentType, &row.materialID, &row.name, &row.unit, &row.requiredG, &row.requiredUnits, &row.sourceWarehouse, &row.ownerCustomerID); err != nil {
			rows.Close()
			return err
		}
		reservations = append(reservations, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if len(reservations) == 0 {
		return fmt.Errorf("旧工单缺少可核对的冻结用料，请刷新计划或由调度确认")
	}
	type batchCard struct {
		id     int64
		input  float64
		status string
	}
	batchRows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT id,COALESCE(planned_input_qty,0)::float8,status
		FROM %s.job_cards
		WHERE work_order_id=$1 AND sequence_no=$2 AND status<>'cancelled'
		ORDER BY id FOR UPDATE
	`, schema), workOrderID, sequenceNo)
	if err != nil {
		return err
	}
	batches := make([]batchCard, 0)
	for batchRows.Next() {
		var batch batchCard
		if err := batchRows.Scan(&batch.id, &batch.input, &batch.status); err != nil {
			batchRows.Close()
			return err
		}
		batches = append(batches, batch)
	}
	if err := batchRows.Err(); err != nil {
		batchRows.Close()
		return err
	}
	batchRows.Close()
	for _, row := range reservations {
		var before float64
		var protectedG, protectedUnits, currentG, currentUnits int64
		for _, batch := range batches {
			input := batch.input
			if input <= 0 {
				input = 1
			}
			sliceG := taskQuantitySlice(row.requiredG, before, input, sequenceInput)
			sliceUnits := taskQuantitySlice(row.requiredUnits, before, input, sequenceInput)
			if batch.id == jobCardID {
				currentG, currentUnits = sliceG, sliceUnits
			} else if (batch.id < jobCardID && batch.status != "completed") || batch.status == "running" || batch.status == "paused" || batch.status == "in_progress" {
				protectedG += sliceG
				protectedUnits += sliceUnits
			}
			before += input
		}
		warehouse := firstNonEmpty(row.sourceWarehouse, "wip")
		availableG, availableUnits, err := taskReservationAvailableTx(ctx, tx, schema, row.id, row.componentType, warehouse)
		if err != nil {
			return err
		}
		needG := nonnegativeQuantity(protectedG + currentG - availableG)
		needUnits := nonnegativeQuantity(protectedUnits + currentUnits - availableUnits)
		if (needG > 0 || needUnits > 0) && normalizeBomComponentType(row.componentType) == "material" {
			otherUnboundG, otherUnboundUnits, unboundErr := unboundWorkOrderReservationQtyTx(ctx, tx, schema, row.id, row.materialID, warehouse, row.ownerCustomerID)
			if unboundErr != nil {
				return unboundErr
			}
			if otherUnboundG > 0 || otherUnboundUnits > 0 {
				return fmt.Errorf("%s尚有其他工单未分配批次的预留，请先刷新物料分配", warehouse)
			}
			free, freeErr := operationMaterialAvailableTx(ctx, tx, schema, row.id, warehouse, row.ownerCustomerID, row.unit)
			if freeErr != nil {
				return freeErr
			}
			factor := productionapp.OperationUnitFactor(row.unit)
			if factor > 0 {
				freeG := int64(math.Floor(free*factor + 1e-8))
				if freeG < needG {
					return jobCardMaterialShortageError(row.name, row.unit, protectedG+currentG, protectedUnits+currentUnits, freeG, int64(math.Floor(free+1e-8)), warehouse)
				}
			} else if int64(math.Floor(free+1e-8)) < needUnits {
				freeUnits := int64(math.Floor(free + 1e-8))
				return jobCardMaterialShortageError(row.name, row.unit, protectedG+currentG, protectedUnits+currentUnits, freeUnits, freeUnits, warehouse)
			}
			if err := bindMaterialReservationBatchesModeTx(ctx, tx, schema, row.id, workOrderID, row.materialID, warehouse, row.ownerCustomerID, needG, needUnits, true); err != nil {
				return jobCardMaterialShortageError(row.name, row.unit, protectedG+currentG, protectedUnits+currentUnits, availableG, availableUnits, warehouse)
			}
			if err := postgresinfra.AuditInsertTx(ctx, tx, schema, actor, "work_order_material_reservation", &row.id, "bind_batch_for_job_card_start", nil, nil, nil, postgresinfra.AuditMeta{
				"work_order_id": workOrderID, "job_card_id": jobCardID, "material_id": row.materialID,
				"warehouse": warehouse, "owner_customer_id": row.ownerCustomerID,
				"reserved_g": needG, "reserved_units": needUnits,
				"reason": "legacy reservation had no physical batch allocation; bind available stock before start",
			}); err != nil {
				return err
			}
			availableG, availableUnits, err = taskReservationAvailableTx(ctx, tx, schema, row.id, row.componentType, warehouse)
			if err != nil {
				return err
			}
		}
		if availableG < protectedG+currentG || availableUnits < protectedUnits+currentUnits {
			return jobCardMaterialShortageError(row.name, row.unit, protectedG+currentG, protectedUnits+currentUnits, availableG, availableUnits, warehouse)
		}
	}
	return nil
}

func taskQuantitySlice(total int64, before, current, denominator float64) int64 {
	if total <= 0 || current <= 0 || denominator <= 0 {
		return 0
	}
	start := int64(math.Ceil(float64(total) * math.Max(0, before) / denominator))
	end := int64(math.Ceil(float64(total) * math.Min(denominator, math.Max(0, before)+current) / denominator))
	return nonnegativeQuantity(end - start)
}

func taskQualityResultBlocks(result string) bool {
	switch strings.ToLower(strings.TrimSpace(result)) {
	case "hold", "reject", "failed", "fail", "blocked":
		return true
	default:
		return false
	}
}

func taskReservationAvailableTx(ctx context.Context, tx pgx.Tx, schema string, reservationID int64, componentType, warehouse string) (int64, int64, error) {
	var availableG, availableUnits int64
	if strings.EqualFold(componentType, "product") || strings.EqualFold(componentType, "finished_product") {
		err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT COALESCE(SUM(LEAST(GREATEST(0,b.reserved_g-b.consumed_g-b.returned_g),GREATEST(0,s.remaining_g))),0)::bigint,
			       COALESCE(SUM(LEAST(GREATEST(0,b.reserved_units-b.consumed_units-b.returned_units),GREATEST(0,s.remaining_units))),0)::bigint
			FROM %s.work_order_material_reservation_batches b
			JOIN %s.stock_batches s ON s.id=b.stock_batch_id
			WHERE b.reservation_id=$1 AND b.status='reserved' AND b.warehouse=$2
			  AND COALESCE(s.quality_status,'unchecked') NOT IN ('hold','reject')
		`, schema, schema), reservationID, warehouse).Scan(&availableG, &availableUnits)
		return availableG, availableUnits, err
	}
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(SUM(LEAST(GREATEST(0,b.reserved_g-b.consumed_g-b.returned_g),GREATEST(0,l.qty_g))),0)::bigint,
		       COALESCE(SUM(LEAST(GREATEST(0,b.reserved_units-b.consumed_units-b.returned_units),GREATEST(0,l.qty_units))),0)::bigint
		FROM %s.work_order_material_reservation_batches b
		JOIN %s.material_batches mb ON mb.id=b.material_batch_id
		JOIN %s.material_batch_locations l ON l.material_batch_id=mb.id AND l.warehouse=$2
		WHERE b.reservation_id=$1 AND b.status='reserved' AND b.warehouse=$2
		  AND COALESCE(mb.quality_status,'unchecked') NOT IN ('hold','reject')
	`, schema, schema, schema), reservationID, warehouse).Scan(&availableG, &availableUnits)
	return availableG, availableUnits, err
}

func unboundWorkOrderReservationQtyTx(ctx context.Context, tx pgx.Tx, schema string, reservationID, materialID int64, warehouse string, ownerCustomerID int64) (int64, int64, error) {
	var unboundG, unboundUnits int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(SUM(GREATEST(0,r.reserved_g-r.consumed_g-r.returned_g-COALESCE(bound.g,0))),0)::bigint,
		       COALESCE(SUM(GREATEST(0,r.reserved_units-r.consumed_units-r.returned_units-COALESCE(bound.units,0))),0)::bigint
		FROM %[1]s.work_order_material_reservations r
		JOIN %[1]s.work_orders wo ON wo.id=r.work_order_id
		LEFT JOIN LATERAL (
			SELECT SUM(GREATEST(0,b.reserved_g-b.consumed_g-b.returned_g)) g,
			       SUM(GREATEST(0,b.reserved_units-b.consumed_units-b.returned_units)) units
			FROM %[1]s.work_order_material_reservation_batches b
			WHERE b.reservation_id=r.id AND b.warehouse=$3 AND b.owner_customer_id=$4 AND b.status='reserved'
		) bound ON true
		WHERE r.id<>$1 AND r.material_id=$2 AND r.status='reserved'
		  AND COALESCE(NULLIF(r.source_warehouse,''),'wip')=$3
		  AND COALESCE(r.source_owner_customer_id,0)=$4
		  AND wo.status IN ('released','running','partially_completed','paused')
	`, schema), reservationID, materialID, warehouse, ownerCustomerID).Scan(&unboundG, &unboundUnits)
	return unboundG, unboundUnits, err
}

func jobCardMaterialShortageError(name, unit string, requiredG, requiredUnits, availableG, availableUnits int64, warehouse string) error {
	warehouseLabel := warehouse
	if warehouseLabel == "wip" || warehouseLabel == "" {
		warehouseLabel = "WIP"
	}
	if requiredG > 0 {
		return fmt.Errorf("本任务物料不足：%s，需求 %dg，%s 可用 %dg，缺口 %dg", name, requiredG, warehouseLabel, nonnegativeQuantity(availableG), nonnegativeQuantity(requiredG-availableG))
	}
	return fmt.Errorf("本任务物料不足：%s，需求 %d%s，%s 可用 %d%s，缺口 %d%s", name, requiredUnits, unit, warehouseLabel, nonnegativeQuantity(availableUnits), unit, nonnegativeQuantity(requiredUnits-availableUnits), unit)
}

// The work-order row is already locked by TransitionJobCard, serializing all
// operation transitions. Plans and reported quantities never gate handoff:
// each earlier active operation must have been completed, even on legacy routes.
func ensureJobCardPredecessorCompletedTx(ctx context.Context, tx pgx.Tx, schema string, workOrderID int64, sequenceNo int) error {
	var incomplete int
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*) FROM %s.job_cards
		WHERE work_order_id=$1 AND sequence_no<$2 AND status NOT IN ('completed','cancelled')
	`, schema), workOrderID, sequenceNo).Scan(&incomplete); err != nil {
		return err
	}
	if incomplete > 0 {
		return fmt.Errorf("前序工序未完成：仍有 %d 项任务，请先完成前序工序", incomplete)
	}
	return nil
}

func nextJobCardStatus(action string) string {
	switch action {
	case "pause":
		return "paused"
	case "complete":
		return "completed"
	default:
		return "running"
	}
}

func updateWorkOrderStatusFromJobCardsTx(ctx context.Context, tx pgx.Tx, schema string, workOrderID int64) error {
	var current string
	var total, completed, running, paused int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT wo.status,
		       COUNT(jc.id)::bigint,
		       COUNT(jc.id) FILTER (WHERE jc.status='completed')::bigint,
		       COUNT(jc.id) FILTER (WHERE jc.status='running')::bigint,
		       COUNT(jc.id) FILTER (WHERE jc.status='paused')::bigint
		FROM %s.work_orders wo
		LEFT JOIN %s.job_cards jc ON jc.work_order_id=wo.id
		WHERE wo.id=$1
		GROUP BY wo.id
	`, schema, schema), workOrderID).Scan(&current, &total, &completed, &running, &paused); err != nil {
		return err
	}
	if current == "completed" || current == "cancelled" {
		return nil
	}
	next := deriveWorkOrderStatusFromJobCardCounts(current, total, completed, running, paused)
	if next == current {
		return nil
	}
	_, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.work_orders SET status=$2 WHERE id=$1`, schema), workOrderID, next)
	return err
}

func deriveWorkOrderStatusFromJobCardCounts(current string, total, completed, running, paused int64) string {
	if completed > 0 {
		return "partially_completed"
	}
	if running > 0 {
		return "running"
	}
	if paused > 0 {
		return "paused"
	}
	if total > 0 && current == "released" {
		return "released"
	}
	return current
}

func loadJobCardRowTx(ctx context.Context, tx pgx.Tx, schema string, id int64) (productionapp.JobCardRow, error) {
	var row productionapp.JobCardRow
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT id,work_order_id,sequence_no,
		       COALESCE(operation_id,0),COALESCE(workstation_id,0),
		       operation,workstation,
		       COALESCE(workstation_capacity_id,0),COALESCE(workstation_capacity_name,''),
		       COALESCE(batch_size_qty,0)::float8,custom_batch_size_qty::float8,COALESCE(batch_size_unit,''),COALESCE(scheduling_mode,'batch'),COALESCE(throughput_per_hour,0)::float8,planned_seconds::float8,CASE WHEN planned_batch_count>0 THEN planned_minutes/planned_batch_count ELSE 0 END,
		       COALESCE(planned_batch_count,0),COALESCE(planned_minutes,0),
		       COALESCE(hourly_rate,0)::float8,COALESCE(NULLIF(cost_method,''),'time'),
		       COALESCE(piece_rate,0)::float8,COALESCE(planned_operation_cost,0)::float8,
		       COALESCE(actual_minutes,0),COALESCE(actual_operation_cost,0)::float8,
		       status,
		       COALESCE(to_char(started_at,'YYYY-MM-DD HH24:MI'),''),COALESCE(to_char(paused_at,'YYYY-MM-DD HH24:MI'),''),COALESCE(to_char(resumed_at,'YYYY-MM-DD HH24:MI'),''),COALESCE(to_char(completed_at,'YYYY-MM-DD HH24:MI'),''),operator,
		       COALESCE(planned_input_qty,0)::float8,
		       COALESCE(actual_input_qty,0)::float8,
		       COALESCE(actual_output_qty,0)::float8,
		       COALESCE(actual_loss_qty,0)::float8,
		       COALESCE(actual_loss_rate,0)::float8,
		       COALESCE(records_loss,false),
		       COALESCE(loss_reason,''),
		       COALESCE(exception_reason,''),
		       COALESCE(metrics_json,'{}'::jsonb)::text,
		       COALESCE(parameter_schema_json,'{}'::jsonb)::text
		FROM %s.job_cards
		WHERE id=$1
	`, schema), id).Scan(
		&row.ID, &row.WorkOrderID, &row.SequenceNo, &row.OperationID, &row.WorkstationID,
		&row.Operation, &row.Workstation, &row.WorkstationCapacityID, &row.WorkstationCapacityName,
		&row.BatchSizeQty, &row.CustomBatchSizeQty, &row.BatchSizeUnit, &row.SchedulingMode, &row.ThroughputPerHour, &row.PlannedSeconds, &row.StandardMinutes, &row.PlannedBatchCount, &row.PlannedMinutes,
		&row.HourlyRate, &row.CostMethod, &row.PieceRate, &row.PlannedOperationCost, &row.ActualMinutes, &row.ActualOperationCost,
		&row.Status, &row.StartedAt, &row.PausedAt, &row.ResumedAt, &row.CompletedAt, &row.Operator,
		&row.PlannedInputQty, &row.ActualInputQty, &row.ActualOutputQty, &row.ActualLossQty, &row.ActualLossRate,
		&row.RecordsLoss, &row.LossReason, &row.ExceptionReason, &row.MetricsJSON, &row.ParameterSchemaJSON,
	)
	if err == pgx.ErrNoRows {
		return productionapp.JobCardRow{}, fmt.Errorf("job card not found")
	}
	return row, err
}

func (r Repository) workOrderCompletionPrecheck(ctx context.Context, workOrderID int64) (productionapp.WorkOrderRow, int64, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return productionapp.WorkOrderRow{}, 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	wo, err := loadWorkOrderExecutionRowTx(ctx, tx, r.schema, workOrderID)
	if err != nil {
		return productionapp.WorkOrderRow{}, 0, err
	}
	var incomplete int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COUNT(1)::bigint FROM %s.job_cards WHERE work_order_id=$1 AND status NOT IN ('completed','cancelled')`, r.schema), workOrderID).Scan(&incomplete); err != nil {
		return productionapp.WorkOrderRow{}, 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return productionapp.WorkOrderRow{}, 0, err
	}
	return wo, incomplete, nil
}

func loadWorkOrderExecutionRowTx(ctx context.Context, tx pgx.Tx, schema string, id int64) (productionapp.WorkOrderRow, error) {
	var row productionapp.WorkOrderRow
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT id,work_order_no,running_item_id,production_plan_id,production_plan_item_id,batch_id,
		       COALESCE(NULLIF(output_type,''),'product'),output_product_id,output_material_id,output_name,output_qty::float8,output_unit,
		       product_id,bom_spec_id,bom_variant_id,product_name,spec_g,inventory_unit,planned_inventory_qty::float8,planned_g,COALESCE(NULLIF(planned_output_g,0),planned_g),status,
		       COALESCE(actual_cost,0)::float8,to_char(created_at,'YYYY-MM-DD HH24:MI'),COALESCE(to_char(completed_at,'YYYY-MM-DD HH24:MI'),''),
		       COALESCE(order_nos,''),COALESCE(bom_version_id,0),COALESCE(operation_template_id,0),COALESCE(process_template_id,0),COALESCE(process_template_name,''),
		       COALESCE(process_snapshot_json,'{}'::jsonb)::text,COALESCE(operation_summary_json,'[]'::jsonb)::text,
		       customer_id,target_warehouse,processing_request_item_id,
		       COALESCE((SELECT SUM(reserved_g)::bigint FROM %s.work_order_material_reservations WHERE work_order_id=work_orders.id),0),
		       COALESCE((SELECT SUM(consumed_g)::bigint FROM %s.work_order_material_reservations WHERE work_order_id=work_orders.id),0),
		       COALESCE((SELECT SUM(GREATEST(0,reserved_g-consumed_g-returned_g))::bigint FROM %s.work_order_material_reservations WHERE work_order_id=work_orders.id AND status='reserved'),0)
		FROM %s.work_orders
		WHERE id=$1
	`, schema, schema, schema, schema), id).Scan(&row.ID, &row.WorkOrderNo, &row.RunningItemID, &row.ProductionPlanID, &row.ProductionPlanItemID, &row.BatchID,
		&row.OutputType, &row.OutputProductID, &row.OutputMaterialID, &row.OutputName, &row.OutputQty, &row.OutputUnit,
		&row.ProductID, &row.BomSpecID, &row.BomVariantID, &row.ProductName, &row.SpecG, &row.InventoryUnit, &row.PlannedInventoryQty, &row.PlannedG, &row.PlannedOutputG, &row.Status, &row.ActualCost, &row.CreatedAt, &row.CompletedAt, &row.OrderNos, &row.BomVersionID, &row.OperationTemplateID, &row.ProcessTemplateID, &row.ProcessTemplateName, &row.ProcessSnapshotJSON, &row.OperationSummaryJSON, &row.CustomerID, &row.TargetWarehouse, &row.ProcessingRequestItemID, &row.WIPReservedG, &row.WIPConsumedG, &row.WIPRemainingReservedG)
	if err == pgx.ErrNoRows {
		return productionapp.WorkOrderRow{}, fmt.Errorf("work order not found")
	}
	return row, err
}

func loadBatchCostForRunningItemTx(ctx context.Context, tx pgx.Tx, schema string, runningItemID int64) (productionapp.BatchCostRow, error) {
	var row productionapp.BatchCostRow
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT id,running_item_id,batch_id,product_name,COALESCE(material_cost,0)::float8,COALESCE(operation_cost,0)::float8,COALESCE(total_cost,0)::float8,finished_g,COALESCE(unit_cost_per_kg,0)::float8,to_char(created_at,'YYYY-MM-DD HH24:MI')
		FROM %s.production_batch_costs
		WHERE running_item_id=$1
	`, schema), runningItemID).Scan(&row.ID, &row.RunningItemID, &row.BatchID, &row.ProductName, &row.MaterialCost, &row.OperationCost, &row.TotalCost, &row.FinishedG, &row.UnitCostPerKG, &row.CreatedAt)
	if err == pgx.ErrNoRows {
		return productionapp.BatchCostRow{RunningItemID: runningItemID}, nil
	}
	return row, err
}

func stockEntryRowFromDetail(detail productionapp.StockEntryDetail) productionapp.StockEntryRow {
	var qtyG int64
	var qtyUnits int64
	var totalCost float64
	for _, item := range detail.Items {
		qtyG += item.QtyG
		qtyUnits += item.QtyUnits
		totalCost += item.TotalCost
	}
	return productionapp.StockEntryRow{
		ID:            detail.ID,
		EntryNo:       detail.EntryNo,
		EntryType:     detail.EntryType,
		Purpose:       productionapp.StockEntryPurposeForType(detail.EntryType),
		Status:        detail.Status,
		WorkOrderID:   detail.WorkOrderID,
		JobCardID:     detail.JobCardID,
		RunningItemID: detail.RunningItemID,
		SourceType:    detail.SourceType,
		SourceID:      detail.SourceID,
		ItemCount:     int64(len(detail.Items)),
		TotalQtyG:     qtyG,
		TotalQtyUnits: qtyUnits,
		TotalCost:     totalCost,
		Operator:      detail.Operator,
		Note:          detail.Note,
		CreatedAt:     detail.CreatedAt,
	}
}
