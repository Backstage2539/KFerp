package production

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	productionapp "orderapp/internal/application/production"
	postgresinfra "orderapp/internal/infrastructure/postgres"
	customerstock "orderapp/internal/infrastructure/postgres/customerstock"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ProduceRunRow struct {
	ID                  int64
	BatchID             string
	OutputType          string
	OutputProductID     int64
	OutputMaterialID    int64
	OutputName          string
	OutputQty           float64
	OutputUnit          string
	TargetWarehouse     string
	Product             string
	ProductID           int64
	BomSpecID           int64
	BomVariantID        int64
	SpecG               int64
	NeedG               int64
	InputG              int64
	BomYieldRate        float64
	PlanUnits           int64
	PlanLooseG          int64
	OrderNos            string
	StartedBy           string
	StartedAt           string
	StartedAtTime       time.Time
	MaterialSnapshot    string
	OperationTemplateID int64
	OwnerCustomerID     int64
	Outputs             []ProduceRunOutputRow
}

func listRunningItems(ctx context.Context, pool *pgxpool.Pool, schema string) ([]ProduceRunRow, error) {
	rows, err := pool.Query(ctx, fmt.Sprintf(`SELECT id,batch_id,product_name,product_id,bom_spec_id,bom_variant_id,spec_g,need_g,COALESCE(input_g,0),COALESCE(bom_yield_rate,0.8),COALESCE(planned_units,0),COALESCE(planned_loose_g,0),order_nos,COALESCE(started_by,''),started_at,to_char(started_at,'YYYY-MM-DD HH24:MI'),COALESCE(material_snapshot,'[]'::jsonb)::text,COALESCE(operation_template_id,0) FROM %s.produce_running_items WHERE status='running' ORDER BY started_at DESC,id DESC`, schema))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ProduceRunRow, 0)
	for rows.Next() {
		var r ProduceRunRow
		if err := rows.Scan(&r.ID, &r.BatchID, &r.Product, &r.ProductID, &r.BomSpecID, &r.BomVariantID, &r.SpecG, &r.NeedG, &r.InputG, &r.BomYieldRate, &r.PlanUnits, &r.PlanLooseG, &r.OrderNos, &r.StartedBy, &r.StartedAtTime, &r.StartedAt, &r.MaterialSnapshot, &r.OperationTemplateID); err != nil {
			return nil, err
		}
		r.BomYieldRate = normalizeYieldRate(r.BomYieldRate)
		if r.InputG <= 0 {
			r.InputG = defaultProductionInputG(r.NeedG, r.BomYieldRate)
		}
		plan := runningInventoryPlan(r.SpecG, r.NeedG, r.InputG, r.BomYieldRate)
		if r.BomSpecID > 0 {
			plan = InvQty{Units: r.PlanUnits}
		}
		if r.BomSpecID == 0 && materialSnapshotUsesCurrentBomLoss([]byte(r.MaterialSnapshot)) {
			plan = plannedFinishedInventoryAddition(r.SpecG, r.NeedG)
			r.BomYieldRate = 1
		}
		r.PlanUnits = plan.Units
		r.PlanLooseG = plan.LooseG
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := attachRunningOutputs(ctx, pool, schema, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (repo Repository) Finish(ctx context.Context, cmd productionapp.FinishCommand) (productionapp.FinishResult, error) {
	id := cmd.ID
	schema := repo.schema
	operator := cmd.Operator
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return productionapp.FinishResult{}, err
	}
	defer tx.Rollback(ctx)
	if err := customerstock.LockRunningFulfillmentCustomersTx(ctx, tx, schema, id); err != nil {
		return productionapp.FinishResult{}, err
	}
	if err := lockProductionFinancePeriodTx(ctx, tx, schema); err != nil {
		return productionapp.FinishResult{}, err
	}
	// Resolve the owner work order even for legacy /finish callers.
	var receiptWorkOrderID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE((SELECT id FROM %s.work_orders WHERE running_item_id=$1 LIMIT 1),0)`, schema), id).Scan(&receiptWorkOrderID); err != nil {
		return productionapp.FinishResult{}, err
	}
	if receiptWorkOrderID > 0 {
		if err := requireLegacyExecutionTx(ctx, tx, schema, receiptWorkOrderID); err != nil {
			return productionapp.FinishResult{}, err
		}
		if err := lockReceiptWorkOrderTx(ctx, tx, schema, receiptWorkOrderID); err != nil {
			return productionapp.FinishResult{}, err
		}
		var automatic bool
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.work_orders w CROSS JOIN LATERAL jsonb_array_elements(COALESCE(w.process_snapshot_json->'operations','[]'::jsonb)) op WHERE w.id=$1 AND NULLIF(op->>'execution_json','')::jsonb->>'version'='1')`, schema), receiptWorkOrderID).Scan(&automatic); err != nil {
			return productionapp.FinishResult{}, err
		}
		if automatic {
			return productionapp.FinishResult{}, fmt.Errorf("本工单在完成工序时自动入库，请到工位完成或生产记录更正")
		}
	}

	replayID, replay, err := requestProductionKeyTx(ctx, tx, schema, "product_receipt", operator, cmd.RequestID, cmd)
	if err != nil {
		return productionapp.FinishResult{}, err
	}
	if replayID > 0 {
		var result productionapp.FinishResult
		err = json.Unmarshal(replay, &result)
		return result, err
	}

	var r ProduceRunRow
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT id,batch_id,product_name,product_id,bom_spec_id,bom_variant_id,spec_g,need_g,COALESCE(input_g,0),COALESCE(bom_yield_rate,0.8),COALESCE(planned_units,0),COALESCE(planned_loose_g,0),order_nos,COALESCE(started_by,''),started_at,to_char(started_at,'YYYY-MM-DD HH24:MI'),COALESCE(material_snapshot,'[]'::jsonb)::text,COALESCE(operation_template_id,0) FROM %s.produce_running_items WHERE id=$1 AND status='running' FOR UPDATE`, schema), id).Scan(&r.ID, &r.BatchID, &r.Product, &r.ProductID, &r.BomSpecID, &r.BomVariantID, &r.SpecG, &r.NeedG, &r.InputG, &r.BomYieldRate, &r.PlanUnits, &r.PlanLooseG, &r.OrderNos, &r.StartedBy, &r.StartedAtTime, &r.StartedAt, &r.MaterialSnapshot, &r.OperationTemplateID); err != nil {
		return productionapp.FinishResult{}, err
	}
	if receiptWorkOrderID > 0 {
		// Legacy gram reports remain compatible; inventory-unit reports always use the new guard.
		var hasUnitReport bool
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.job_cards WHERE work_order_id=$1 AND status='completed' AND metrics_json->>'quantity_basis'='inventory_unit')`, schema), receiptWorkOrderID).Scan(&hasUnitReport); err != nil {
			return productionapp.FinishResult{}, err
		}
		if cmd.ExpectedReceiptVersion != "" || hasUnitReport {
			var outputUnit string
			if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(NULLIF(output_unit,''),inventory_unit) FROM %s.work_orders WHERE id=$1`, schema), receiptWorkOrderID).Scan(&outputUnit); err != nil {
				return productionapp.FinishResult{}, err
			}
			qty := float64(cmd.FinishedUnits)
			if isCountReceipt(outputUnit) {
				if cmd.FinishedLooseG > 0 {
					return productionapp.FinishResult{}, fmt.Errorf("按袋/件入库不能附加散装余量")
				}
			} else {
				qty = receiptWeightQuantity(float64(r.SpecG)*float64(cmd.FinishedUnits)+float64(cmd.FinishedLooseG), outputUnit)
			}

			if err := validateReceiptQuantityTx(ctx, tx, schema, receiptWorkOrderID, cmd.ExpectedReceiptVersion, qty); err != nil {
				return productionapp.FinishResult{}, err
			}
		}
	}

	r.BomYieldRate = normalizeYieldRate(r.BomYieldRate)
	if r.InputG <= 0 {
		r.InputG = defaultProductionInputG(r.NeedG, r.BomYieldRate)
	}
	outputs, err := loadRunningOutputsForUpdateTx(ctx, tx, schema, r.ID)
	if err != nil {
		return productionapp.FinishResult{}, err
	}
	if len(outputs) > 0 {
		if cmd.StockDocumentID > 0 {
			return productionapp.FinishResult{}, fmt.Errorf("bound stock document does not support combined multi-spec output")
		}
		return repo.finishRunningOutputs(ctx, tx, r, outputs, cmd)
	}

	warehouse, err := finishWarehouseForRunningItemTx(ctx, tx, schema, r.ID, cmd.Warehouse)
	if err != nil {
		return productionapp.FinishResult{}, err
	}
	r.OwnerCustomerID, err = warehouseCustomerID(ctx, tx, schema, warehouse)
	if err != nil {
		return productionapp.FinishResult{}, err
	}
	unitsBefore, looseBefore, err := finishedInventoryQtyIdentityOwnedTx(ctx, tx, schema, r.ProductID, r.BomSpecID, r.SpecG, warehouse, r.OwnerCustomerID)
	if err != nil {
		return productionapp.FinishResult{}, err
	}
	cur := InvQty{Units: unitsBefore, LooseG: looseBefore}
	add := runningInventoryPlan(r.SpecG, r.NeedG, r.InputG, r.BomYieldRate)
	if r.BomSpecID > 0 {
		add = InvQty{Units: r.PlanUnits}
	}
	if r.BomSpecID == 0 && materialSnapshotUsesCurrentBomLoss([]byte(r.MaterialSnapshot)) {
		add = plannedFinishedInventoryAddition(r.SpecG, r.NeedG)
		r.BomYieldRate = 1
	}
	if cmd.HasFinishedInput {
		add, err = normalizeFinishedRunAddition(r, cmd.FinishedUnits, cmd.FinishedLooseG)
		if err != nil {
			return productionapp.FinishResult{}, err
		}
	}
	if add.Units <= 0 && add.LooseG <= 0 {
		return productionapp.FinishResult{}, fmt.Errorf("请填写完成件数或散装余量")
	}
	finishedTotal := finishedTotalG(r.SpecG, add.Units, add.LooseG)
	completionNo, err := nextCompletionNoForRunningItemTx(ctx, tx, schema, r.ID)
	if err != nil {
		return productionapp.FinishResult{}, err
	}
	consumedInputG, partial := int64(0), false
	actualYield := float64(1)
	if r.BomSpecID > 0 {
		consumedInputG, partial, err = resolveBOMSpecFinishInput(r, cmd, add)
		if err != nil {
			return productionapp.FinishResult{}, err
		}
		if r.PlanUnits > 0 {
			actualYield = math.Round((float64(add.Units)/float64(r.PlanUnits))*10000) / 10000
		}
	} else {
		consumedInputG, partial, err = resolveFinishConsumedInput(r, cmd, finishedTotal)
		if err != nil {
			return productionapp.FinishResult{}, err
		}
		if err := validateFinishedOutputWithinConsumedInput(finishedTotal, consumedInputG); err != nil {
			return productionapp.FinishResult{}, err
		}
		actualYield, err = actualYieldRate(r.SpecG, add.Units, add.LooseG, consumedInputG)
		if err != nil {
			return productionapp.FinishResult{}, err
		}
	}
	nowQty := InvQty{Units: cur.Units + add.Units, LooseG: cur.LooseG + add.LooseG}
	norm, err := normalizeFinishedRunAddition(r, nowQty.Units, nowQty.LooseG)
	if err != nil {
		return productionapp.FinishResult{}, err
	}
	if err := upsertFinishedInventoryIdentityOwnedTx(ctx, tx, schema, r.ProductID, r.BomSpecID, r.BomVariantID, r.SpecG, warehouse, norm.Units, norm.LooseG, r.OwnerCustomerID); err != nil {
		return productionapp.FinishResult{}, err
	}
	if err := recordFinishedProductStockMovementTx(ctx, tx, schema, r, cur, add, norm, finishedTotal, warehouse, operator); err != nil {
		return productionapp.FinishResult{}, err
	}
	outputQty := add.Units
	if outputQty <= 0 && r.SpecG > 0 {
		outputQty = finishedTotal / r.SpecG
	}
	if err := customerstock.ReceiveProductionWeightTx(ctx, tx, schema, r.ID, r.ProductID, r.BomSpecID, r.BomVariantID, r.SpecG, add.Units, add.LooseG, fmt.Sprintf("%d:%d:%d:%d:%d", r.ID, r.ProductID, r.BomSpecID, r.SpecG, completionNo), finishedProductionBatchCode(r.ID), warehouse, r.OrderNos, operator); err != nil {
		return productionapp.FinishResult{}, err
	}
	if err := allocateCustomerProcessingOutputReservationsTx(
		ctx, tx, schema, r.ID, r.ProductID, r.BomSpecID, r.BomVariantID, r.SpecG, outputQty,
		finishedProductionBatchCode(r.ID), warehouse, operator, finishedTotal,
	); err != nil {
		return productionapp.FinishResult{}, err
	}
	if err := allocateFinishedProductOutputToDownstreamReservationsTx(
		ctx, tx, schema, r.ID, r.ProductID, r.BomSpecID, r.BomVariantID,
		r.SpecG, finishedTotal, add.Units,
	); err != nil {
		return productionapp.FinishResult{}, err
	}
	consumeRun := r
	consumeRun.InputG = consumedInputG
	if partial {
		consumeRun.NeedG = finishedTotal
		consumeRun.PlanUnits = add.Units
		consumeRun.PlanLooseG = add.LooseG
	}
	if err := deductMaterialsForRunningItemTx(ctx, tx, schema, consumeRun, add, operator); err != nil {
		return productionapp.FinishResult{}, err
	}
	materialSummary, err := listMaterialConsumptionSummaryTx(ctx, tx, schema, r.ID)
	if err != nil {
		return productionapp.FinishResult{}, err
	}
	materialSummaryJSON, err := marshalMaterialConsumptionSummary(materialSummary)
	if err != nil {
		return productionapp.FinishResult{}, err
	}
	finishedAt := time.Now()
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.production_logs(
			running_item_id,completion_no,batch_id,product_id,bom_spec_id,bom_variant_id,product_name,spec_g,order_nos,
			planned_need_g,input_g,bom_yield_rate,
			finished_units,finished_loose_g,finished_total_g,actual_yield_rate,
			started_by,started_at,finished_by,finished_at,
			inventory_units_before,inventory_loose_g_before,
			inventory_units_after,inventory_loose_g_after,
			material_summary,created_at
		) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,now())
	`, schema),
		r.ID, completionNo, r.BatchID, r.ProductID, r.BomSpecID, r.BomVariantID, r.Product, r.SpecG, r.OrderNos,
		r.NeedG, consumedInputG, r.BomYieldRate,
		add.Units, add.LooseG, finishedTotal, actualYield,
		r.StartedBy, r.StartedAtTime, operator, finishedAt,
		unitsBefore, looseBefore, norm.Units, norm.LooseG,
		materialSummaryJSON,
	); err != nil {
		return productionapp.FinishResult{}, err
	}
	totalFinishedG, err := cumulativeFinishedTotalGForRunningItemTx(ctx, tx, schema, r.ID)
	if err != nil {
		return productionapp.FinishResult{}, err
	}
	actualCost, err := recordBatchCostForRunningItemTx(ctx, tx, schema, r, totalFinishedG)
	if err != nil {
		return productionapp.FinishResult{}, err
	}
	stockEntryID := cmd.StockDocumentID
	if cmd.StockDocumentID > 0 {
		if err := finalizeProductOutputStockDocumentTx(
			ctx, tx, schema,
			cmd.StockDocumentID, r.ID, r.ProductID, r.SpecG,
			r.Product, warehouse,
			add.Units, add.LooseG, finishedTotal,
			finishedProductionBatchCode(r.ID), operator, cmd.Note, actualCost,
		); err != nil {
			return productionapp.FinishResult{}, err
		}
	} else if cmd.WorkOrderID > 0 {
		entry, err := createProductCompletionStockEntryTx(
			ctx, tx, schema, cmd.WorkOrderID, r, warehouse, add, finishedTotal,
			actualCost, operator, cmd.Note,
		)
		if err != nil {
			return productionapp.FinishResult{}, err
		}
		stockEntryID = entry.ID
	}
	if partial {
		remainingInputG := maxInt64(0, r.InputG-consumedInputG)
		remainingNeedG := r.NeedG - finishedTotal
		remainingPlanUnits := r.PlanUnits - add.Units
		if r.BomSpecID > 0 {
			if _, err := tx.Exec(ctx, fmt.Sprintf(`
				UPDATE %s.produce_running_items
				SET input_g=$2,planned_units=$3
				WHERE id=$1
			`, schema), id, remainingInputG, remainingPlanUnits); err != nil {
				return productionapp.FinishResult{}, err
			}
		} else {
			remainingPlan := runningInventoryPlan(r.SpecG, remainingNeedG, remainingInputG, r.BomYieldRate)
			if materialSnapshotUsesCurrentBomLoss([]byte(r.MaterialSnapshot)) {
				remainingPlan = plannedFinishedInventoryAddition(r.SpecG, remainingNeedG)
			}
			if _, err := tx.Exec(ctx, fmt.Sprintf(`
				UPDATE %s.produce_running_items
				SET need_g=$2,input_g=$3,planned_units=$4,planned_loose_g=$5
				WHERE id=$1
			`, schema), id, remainingNeedG, remainingInputG, remainingPlan.Units, remainingPlan.LooseG); err != nil {
				return productionapp.FinishResult{}, err
			}
			if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.work_orders SET planned_g=$2 WHERE running_item_id=$1`, schema), id, remainingInputG); err != nil {
				return productionapp.FinishResult{}, err
			}
		}
		if cmd.WorkOrderID > 0 {
			var previousStatus string
			if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT status FROM %s.work_orders WHERE id=$1 FOR UPDATE`, schema), cmd.WorkOrderID).Scan(&previousStatus); err != nil {
				return productionapp.FinishResult{}, err
			}
			if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.work_orders SET status='partially_completed',actual_cost=$2 WHERE id=$1`, schema), cmd.WorkOrderID, actualCost); err != nil {
				return productionapp.FinishResult{}, err
			}
			if err := postgresinfra.AuditInsertTx(ctx, tx, schema, operator, "work_order", &cmd.WorkOrderID, "product_receipt", postgresinfra.StrPtr("status"), postgresinfra.StrPtr(previousStatus), postgresinfra.StrPtr("partially_completed"), postgresinfra.AuditMeta{"completion_mode": "partial", "finished_units": add.Units, "finished_loose_g": add.LooseG, "consumed_input_g": consumedInputG, "remaining_units": remainingPlanUnits, "remaining_input_g": remainingInputG, "stock_entry_id": stockEntryID, "warehouse": warehouse}); err != nil {
				return productionapp.FinishResult{}, err
			}
		}
		if err := postgresinfra.AuditInsertTx(ctx, tx, schema, operator, "produce_running", &id, "partial_finish", postgresinfra.StrPtr("material_consumption"), nil, postgresinfra.StrPtr("deducted"), postgresinfra.AuditMeta{"running_item_id": id, "product_id": r.ProductID, "bom_spec_id": r.BomSpecID, "spec_g": r.SpecG, "need_g": r.NeedG, "input_g": consumedInputG, "remaining_need_g": maxInt64(0, remainingNeedG), "remaining_units": maxInt64(0, remainingPlanUnits), "remaining_input_g": remainingInputG, "bom_yield_rate": r.BomYieldRate, "finished_units": add.Units, "finished_loose_g": add.LooseG, "finished_total_g": finishedTotal, "actual_yield_rate": actualYield, "stock_entry_id": stockEntryID}); err != nil {
			return productionapp.FinishResult{}, err
		}
		result := productionapp.FinishResult{RunningItemID: id, StockEntryID: stockEntryID}
		if err := finishProductionKeyTx(ctx, tx, schema, "product_receipt", operator, cmd.RequestID, id, result); err != nil {
			return productionapp.FinishResult{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return productionapp.FinishResult{}, err
		}
		return result, nil
	}
	if err := completeMaterialReservationsForRunningItemTx(ctx, tx, schema, r.ID); err != nil {
		return productionapp.FinishResult{}, err
	}
	if _, err := completeCustomerProcessingReservationsForRunningItemTx(ctx, tx, schema, r.ID, operator); err != nil {
		return productionapp.FinishResult{}, err
	}
	actualOutputQty := finishedTotal
	if r.BomSpecID > 0 {
		actualOutputQty = add.Units
	}
	if err := completeProductWorkOrderForRunningItemTx(ctx, tx, schema, r.ID, cmd.WorkOrderID, actualCost, consumedInputG, actualOutputQty, operator, cmd.Note); err != nil {
		return productionapp.FinishResult{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.produce_running_items SET status='done',finished_by=$2,finished_at=$3 WHERE id=$1`, schema), id, operator, finishedAt); err != nil {
		return productionapp.FinishResult{}, err
	}
	if err := markProcessingDemandsDoneTx(ctx, tx, schema, r.ID); err != nil {
		return productionapp.FinishResult{}, err
	}
	if err := markCustomerProcessingOutputShortfallsTx(ctx, tx, schema, r.ID, operator); err != nil {
		return productionapp.FinishResult{}, err
	}
	finishedOrders := make([]productionapp.FinishedOrder, 0)
	for _, no := range splitOrderNos(r.OrderNos) {
		order, changed, err := completeOrderIfAllRunningDone(ctx, tx, schema, no)
		if err != nil {
			return productionapp.FinishResult{}, err
		}
		if changed {
			finishedOrders = append(finishedOrders, order)
		}
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, schema, operator, "produce_running", &id, "finish", postgresinfra.StrPtr("material_consumption"), nil, postgresinfra.StrPtr("deducted"), postgresinfra.AuditMeta{"running_item_id": id, "product_id": r.ProductID, "spec_g": r.SpecG, "need_g": r.NeedG, "input_g": consumedInputG, "bom_yield_rate": r.BomYieldRate, "finished_units": add.Units, "finished_loose_g": add.LooseG, "finished_total_g": finishedTotal, "actual_yield_rate": actualYield}); err != nil {
		return productionapp.FinishResult{}, err
	}
	result := productionapp.FinishResult{RunningItemID: id, Completed: true, FinishedOrders: finishedOrders, StockEntryID: stockEntryID}
	if err := finishProductionKeyTx(ctx, tx, schema, "product_receipt", operator, cmd.RequestID, id, result); err != nil {
		return productionapp.FinishResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return productionapp.FinishResult{}, err
	}
	return result, nil
}

func (repo Repository) finishRunningOutputs(ctx context.Context, tx pgx.Tx, r ProduceRunRow, outputs []ProduceRunOutputRow, cmd productionapp.FinishCommand) (productionapp.FinishResult, error) {
	if cmd.Partial {
		return productionapp.FinishResult{}, fmt.Errorf("合并多规格生产暂不支持部分完工")
	}
	schema := repo.schema
	operator := cmd.Operator
	warehouse, err := finishWarehouseForRunningItemTx(ctx, tx, schema, r.ID, cmd.Warehouse)
	if err != nil {
		return productionapp.FinishResult{}, err
	}
	r.OwnerCustomerID, err = warehouseCustomerID(ctx, tx, schema, warehouse)
	if err != nil {
		return productionapp.FinishResult{}, err
	}
	finishedOutputs, totalFinishedG, err := normalizeFinishedOutputs(outputs, cmd.Outputs)
	if err != nil {
		return productionapp.FinishResult{}, err
	}
	consumedInputG := cmd.ConsumedInputG
	if consumedInputG <= 0 {
		consumedInputG = r.InputG
	}
	if consumedInputG <= 0 {
		return productionapp.FinishResult{}, fmt.Errorf("本次消耗投料必须大于0")
	}
	if err := validateFinishedOutputWithinConsumedInput(totalFinishedG, consumedInputG); err != nil {
		return productionapp.FinishResult{}, err
	}
	actualYield := math.Round((float64(totalFinishedG)/float64(consumedInputG))*10000) / 10000
	finishedAt := time.Now()
	completionNo, err := nextCompletionNoForRunningItemTx(ctx, tx, schema, r.ID)
	if err != nil {
		return productionapp.FinishResult{}, err
	}
	type outputInventoryLog struct {
		unitsBefore int64
		looseBefore int64
		unitsAfter  int64
		looseAfter  int64
	}
	inventoryBySpec := map[int64]outputInventoryLog{}

	for _, output := range finishedOutputs {
		unitsBefore, looseBefore, err := finishedInventoryQtyIdentityOwnedTx(ctx, tx, schema, output.ProductID, output.BomSpecID, output.SpecG, warehouse, r.OwnerCustomerID)
		if err != nil {
			return productionapp.FinishResult{}, err
		}
		cur := InvQty{Units: unitsBefore, LooseG: looseBefore}
		add := InvQty{Units: output.FinishedUnits, LooseG: output.FinishedLooseG}
		norm, err := invNormalize(output.SpecG, InvQty{Units: cur.Units + add.Units, LooseG: cur.LooseG + add.LooseG})
		if err != nil {
			return productionapp.FinishResult{}, err
		}
		finishedTotal := finishedTotalG(output.SpecG, add.Units, add.LooseG)
		if err := upsertFinishedInventoryIdentityOwnedTx(ctx, tx, schema, output.ProductID, output.BomSpecID, output.BomVariantID, output.SpecG, warehouse, norm.Units, norm.LooseG, r.OwnerCustomerID); err != nil {
			return productionapp.FinishResult{}, err
		}
		outputRun := r
		outputRun.ProductID = output.ProductID
		outputRun.BomSpecID = output.BomSpecID
		outputRun.BomVariantID = output.BomVariantID
		outputRun.Product = firstNonEmpty(output.Product, r.Product)
		outputRun.SpecG = output.SpecG
		outputRun.NeedG = output.NeedG
		outputRun.OrderNos = output.OrderNos
		if err := recordFinishedProductStockMovementWithBatchCodeTx(ctx, tx, schema, finishedProductionBatchCodeForSpec(r.ID, output.SpecG), outputRun, cur, add, norm, finishedTotal, warehouse, operator); err != nil {
			return productionapp.FinishResult{}, err
		}
		outputQty := add.Units
		if outputQty <= 0 && output.SpecG > 0 {
			outputQty = finishedTotal / output.SpecG
		}
		if err := customerstock.ReceiveProductionWeightTx(ctx, tx, schema, r.ID, output.ProductID, output.BomSpecID, output.BomVariantID, output.SpecG, add.Units, add.LooseG, fmt.Sprintf("%d:%d:%d:%d:%d", r.ID, output.ProductID, output.BomSpecID, output.SpecG, completionNo), finishedProductionBatchCodeForSpec(r.ID, output.SpecG), warehouse, output.OrderNos, operator); err != nil {
			return productionapp.FinishResult{}, err
		}
		if err := allocateCustomerProcessingOutputReservationsTx(
			ctx, tx, schema, r.ID, output.ProductID, output.BomSpecID, output.BomVariantID, output.SpecG, outputQty,
			finishedProductionBatchCodeForSpec(r.ID, output.SpecG), warehouse, operator, finishedTotal,
		); err != nil {
			return productionapp.FinishResult{}, err
		}
		if err := allocateFinishedProductOutputToDownstreamReservationsTx(
			ctx, tx, schema, r.ID, output.ProductID, output.BomSpecID, output.BomVariantID,
			output.SpecG, finishedTotal, add.Units,
		); err != nil {
			return productionapp.FinishResult{}, err
		}
		inventoryBySpec[output.SpecG] = outputInventoryLog{
			unitsBefore: unitsBefore,
			looseBefore: looseBefore,
			unitsAfter:  norm.Units,
			looseAfter:  norm.LooseG,
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.produce_running_outputs SET finished_units=$2,finished_loose_g=$3 WHERE id=$1`, schema), output.ID, output.FinishedUnits, output.FinishedLooseG); err != nil {
			return productionapp.FinishResult{}, err
		}
	}

	r.Outputs = finishedOutputs
	if err := deductMaterialsForRunOutputsTx(ctx, tx, schema, r, finishedOutputs, operator); err != nil {
		return productionapp.FinishResult{}, err
	}
	materialSummary, err := listMaterialConsumptionSummaryTx(ctx, tx, schema, r.ID)
	if err != nil {
		return productionapp.FinishResult{}, err
	}
	materialSummaryJSON, err := marshalMaterialConsumptionSummary(materialSummary)
	if err != nil {
		return productionapp.FinishResult{}, err
	}
	for _, output := range finishedOutputs {
		finishedTotal := finishedTotalG(output.SpecG, output.FinishedUnits, output.FinishedLooseG)
		inventoryLog := inventoryBySpec[output.SpecG]
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.production_logs(
				running_item_id,completion_no,batch_id,product_id,product_name,spec_g,order_nos,
				planned_need_g,input_g,bom_yield_rate,
				finished_units,finished_loose_g,finished_total_g,actual_yield_rate,
				started_by,started_at,finished_by,finished_at,
				inventory_units_before,inventory_loose_g_before,
				inventory_units_after,inventory_loose_g_after,
				material_summary,created_at
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,now())
		`, schema),
			r.ID, completionNo, r.BatchID, output.ProductID, firstNonEmpty(output.Product, r.Product), output.SpecG, output.OrderNos,
			output.NeedG, consumedInputG, r.BomYieldRate,
			output.FinishedUnits, output.FinishedLooseG, finishedTotal, actualYield,
			r.StartedBy, r.StartedAtTime, operator, finishedAt,
			inventoryLog.unitsBefore, inventoryLog.looseBefore, inventoryLog.unitsAfter, inventoryLog.looseAfter,
			materialSummaryJSON,
		); err != nil {
			return productionapp.FinishResult{}, err
		}
	}
	actualCost, err := recordBatchCostForRunningItemTx(ctx, tx, schema, r, totalFinishedG)
	if err != nil {
		return productionapp.FinishResult{}, err
	}
	if err := completeMaterialReservationsForRunningItemTx(ctx, tx, schema, r.ID); err != nil {
		return productionapp.FinishResult{}, err
	}
	if _, err := completeCustomerProcessingReservationsForRunningItemTx(ctx, tx, schema, r.ID, operator); err != nil {
		return productionapp.FinishResult{}, err
	}
	if err := completeProductWorkOrderForRunningItemTx(ctx, tx, schema, r.ID, cmd.WorkOrderID, actualCost, consumedInputG, totalFinishedG, operator, cmd.Note); err != nil {
		return productionapp.FinishResult{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.produce_running_items SET status='done',finished_by=$2,finished_at=$3 WHERE id=$1`, schema), r.ID, operator, finishedAt); err != nil {
		return productionapp.FinishResult{}, err
	}
	if err := markProcessingDemandsDoneTx(ctx, tx, schema, r.ID); err != nil {
		return productionapp.FinishResult{}, err
	}
	if err := markCustomerProcessingOutputShortfallsTx(ctx, tx, schema, r.ID, operator); err != nil {
		return productionapp.FinishResult{}, err
	}
	finishedOrders := make([]productionapp.FinishedOrder, 0)
	for _, no := range splitOrderNos(r.OrderNos) {
		order, changed, err := completeOrderIfAllRunningDone(ctx, tx, schema, no)
		if err != nil {
			return productionapp.FinishResult{}, err
		}
		if changed {
			finishedOrders = append(finishedOrders, order)
		}
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, schema, operator, "produce_running", &r.ID, "finish", postgresinfra.StrPtr("material_consumption"), nil, postgresinfra.StrPtr("deducted"), postgresinfra.AuditMeta{"running_item_id": r.ID, "product_id": r.ProductID, "spec_g": 0, "need_g": r.NeedG, "input_g": consumedInputG, "bom_yield_rate": r.BomYieldRate, "finished_total_g": totalFinishedG, "actual_yield_rate": actualYield}); err != nil {
		return productionapp.FinishResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return productionapp.FinishResult{}, err
	}
	return productionapp.FinishResult{RunningItemID: r.ID, Completed: true, FinishedOrders: finishedOrders}, nil
}

func completeProductWorkOrderForRunningItemTx(
	ctx context.Context,
	tx pgx.Tx,
	schema string,
	runningItemID int64,
	expectedWorkOrderID int64,
	actualCost float64,
	actualInputQty int64,
	actualOutputQty int64,
	operator string,
	note string,
) error {
	var workOrderID int64
	var status, outputType string
	var outputProductID, outputMaterialID int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT id,status,COALESCE(NULLIF(output_type,''),'product'),
		       COALESCE(output_product_id,product_id),COALESCE(output_material_id,0)
		FROM %s.work_orders
		WHERE running_item_id=$1
		FOR UPDATE
	`, schema), runningItemID).Scan(&workOrderID, &status, &outputType, &outputProductID, &outputMaterialID)
	if err != nil {
		if err == pgx.ErrNoRows && expectedWorkOrderID <= 0 {
			return completeWorkOrderForRunningItemTx(ctx, tx, schema, runningItemID, actualCost, actualInputQty, actualOutputQty, operator)
		}
		if err == pgx.ErrNoRows {
			return fmt.Errorf("work order not found for running item")
		}
		return err
	}
	if expectedWorkOrderID > 0 && workOrderID != expectedWorkOrderID {
		return fmt.Errorf("work order does not match running item")
	}
	if outputType == "material" {
		return fmt.Errorf("product output work order required")
	}
	if err := completeWorkOrderForRunningItemTx(ctx, tx, schema, runningItemID, actualCost, actualInputQty, actualOutputQty, operator); err != nil {
		return err
	}
	return postgresinfra.AuditInsertTx(
		ctx, tx, schema, operator, "work_order", &workOrderID, "complete",
		postgresinfra.StrPtr("status"), postgresinfra.StrPtr(status), postgresinfra.StrPtr("completed"),
		postgresinfra.AuditMeta{
			"running_item_id": runningItemID, "output_type": outputType,
			"output_product_id": outputProductID, "output_material_id": outputMaterialID,
			"actual_input_qty": actualInputQty, "actual_output_qty": actualOutputQty,
			"actual_cost": actualCost, "note": note,
		},
	)
}

func normalizeFinishedOutputs(outputs []ProduceRunOutputRow, commands []productionapp.FinishOutputCommand) ([]ProduceRunOutputRow, int64, error) {
	bySpec := map[int64]productionapp.FinishOutputCommand{}
	for _, cmd := range commands {
		if cmd.SpecG > 0 {
			bySpec[cmd.SpecG] = cmd
		}
	}
	out := make([]ProduceRunOutputRow, 0, len(outputs))
	total := int64(0)
	for _, output := range outputs {
		if output.SpecG <= 0 {
			continue
		}
		units := output.PlanUnits
		looseG := output.PlanLooseG
		if cmd, ok := bySpec[output.SpecG]; ok {
			units = cmd.FinishedUnits
			looseG = cmd.FinishedLooseG
		}
		norm, err := normalizeFinishedInventoryAddition(output.SpecG, units, looseG)
		if err != nil {
			return nil, 0, err
		}
		finishedTotal := finishedTotalG(output.SpecG, norm.Units, norm.LooseG)
		if finishedTotal <= 0 {
			return nil, 0, fmt.Errorf("请填写 %dg 完成件数或散装余量", output.SpecG)
		}
		output.FinishedUnits = norm.Units
		output.FinishedLooseG = norm.LooseG
		total += finishedTotal
		out = append(out, output)
	}
	if total <= 0 {
		return nil, 0, fmt.Errorf("请填写完成件数或散装余量")
	}
	return out, total, nil
}

func validateFinishedOutputWithinConsumedInput(finishedTotalG, consumedInputG int64) error {
	if finishedTotalG > consumedInputG {
		return fmt.Errorf("finished output cannot exceed consumed input")
	}
	return nil
}

func normalizeFinishedRunAddition(run ProduceRunRow, units, looseG int64) (InvQty, error) {
	if run.BomSpecID <= 0 {
		return normalizeFinishedInventoryAddition(run.SpecG, units, looseG)
	}
	if units < 0 || looseG < 0 {
		return InvQty{}, fmt.Errorf("完成件数和散装余量不能为负数")
	}
	if looseG != 0 {
		return InvQty{}, fmt.Errorf("BOM 规格库存不支持散装余量")
	}
	return InvQty{Units: units}, nil
}

func resolveFinishConsumedInput(r ProduceRunRow, cmd productionapp.FinishCommand, finishedTotal int64) (int64, bool, error) {
	partial := cmd.Partial && finishedTotal < r.NeedG
	if !partial {
		if cmd.ConsumedInputG > 0 {
			return cmd.ConsumedInputG, false, nil
		}
		if r.InputG > 0 {
			return r.InputG, false, nil
		}
		return 0, false, fmt.Errorf("投料数必须大于0")
	}

	consumedInputG := cmd.ConsumedInputG
	if consumedInputG <= 0 {
		if materialSnapshotUsesCurrentBomLoss([]byte(r.MaterialSnapshot)) && r.NeedG > 0 && r.InputG > 0 {
			consumedInputG = int64(math.Ceil(float64(finishedTotal) * float64(r.InputG) / float64(r.NeedG)))
		} else {
			consumedInputG = int64(math.Ceil(float64(finishedTotal) / r.BomYieldRate))
		}
	}
	if consumedInputG <= 0 {
		return 0, false, fmt.Errorf("本次消耗投料必须大于0")
	}
	if consumedInputG > r.InputG {
		return 0, false, fmt.Errorf("本次消耗投料不能大于工单剩余投料")
	}
	return consumedInputG, true, nil
}

func resolveBOMSpecFinishInput(r ProduceRunRow, cmd productionapp.FinishCommand, finished InvQty) (int64, bool, error) {
	if r.PlanUnits <= 0 {
		return 0, false, fmt.Errorf("工单剩余件数必须大于0")
	}
	if finished.Units <= 0 || finished.Units > r.PlanUnits {
		return 0, false, fmt.Errorf("本次完成件数不能超过工单剩余件数 %d", r.PlanUnits)
	}
	partial := cmd.Partial
	if partial && finished.Units >= r.PlanUnits {
		return 0, false, fmt.Errorf("部分入库数量必须小于工单剩余件数 %d", r.PlanUnits)
	}
	consumedInputG := cmd.ConsumedInputG
	if consumedInputG <= 0 && r.InputG > 0 {
		if finished.Units == r.PlanUnits {
			consumedInputG = r.InputG
		} else {
			consumedInputG = int64(math.Ceil(float64(r.InputG) * float64(finished.Units) / float64(r.PlanUnits)))
		}
	}
	if consumedInputG < 0 || (r.InputG > 0 && consumedInputG > r.InputG) {
		return 0, false, fmt.Errorf("本次消耗投料不能大于工单剩余投料")
	}
	return consumedInputG, partial, nil
}

func nextCompletionNoForRunningItemTx(ctx context.Context, tx pgx.Tx, schema string, runningItemID int64) (int64, error) {
	var completionNo int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(MAX(completion_no),0)+1 FROM %s.production_logs WHERE running_item_id=$1`, schema), runningItemID).Scan(&completionNo)
	if err != nil {
		return 0, err
	}
	if completionNo <= 0 {
		completionNo = 1
	}
	return completionNo, nil
}

func cumulativeFinishedTotalGForRunningItemTx(ctx context.Context, tx pgx.Tx, schema string, runningItemID int64) (int64, error) {
	var totalG int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(SUM(finished_total_g),0)::bigint FROM %s.production_logs WHERE running_item_id=$1`, schema), runningItemID).Scan(&totalG)
	if err != nil {
		return 0, err
	}
	return totalG, nil
}

func finishWarehouseForRunningItemTx(ctx context.Context, tx pgx.Tx, schema string, runningItemID int64, requested string) (string, error) {
	targetWarehouse, err := processingDemandTargetWarehouseForRunningItemTx(ctx, tx, schema, runningItemID)
	if err != nil {
		return "", err
	}
	warehouse, err := resolveRequestedFinishWarehouse(requested, targetWarehouse)
	if err != nil {
		return "", err
	}
	if warehouse == "" {
		warehouse = "finished_goods"
	}
	return warehouse, nil
}

func resolveRequestedFinishWarehouse(requested, frozenTarget string) (string, error) {
	requested = strings.TrimSpace(requested)
	frozenTarget = strings.TrimSpace(frozenTarget)
	if frozenTarget == "" {
		return requested, nil
	}
	if requested != "" && requested != frozenTarget {
		return "", fmt.Errorf("production completion warehouse is fixed to %s", frozenTarget)
	}
	return frozenTarget, nil
}

func processingDemandTargetWarehouseForRunningItemTx(ctx context.Context, tx pgx.Tx, schema string, runningItemID int64) (string, error) {
	warehouses := make([]string, 0, 2)
	hasFrozenTarget, err := schemaColumnExistsTx(ctx, tx, schema, "produce_running_items", "target_warehouse")
	if err != nil {
		return "", err
	}
	if hasFrozenTarget {
		var warehouse string
		err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT COALESCE(target_warehouse,'')
			FROM %s.produce_running_items
			WHERE id=$1
		`, schema), runningItemID).Scan(&warehouse)
		if err != nil && err != pgx.ErrNoRows {
			return "", err
		}
		if warehouse = strings.TrimSpace(warehouse); warehouse != "" {
			warehouses = append(warehouses, warehouse)
		}
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT DISTINCT COALESCE(target_warehouse,'')
		FROM %s.customer_processing_production_demands
		WHERE linked_running_item_id=$1
		  AND status='running'
	`, schema), runningItemID)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	for rows.Next() {
		var warehouse string
		if err := rows.Scan(&warehouse); err != nil {
			return "", err
		}
		warehouse = strings.TrimSpace(warehouse)
		if warehouse == "" {
			continue
		}
		warehouses = append(warehouses, warehouse)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	unique := map[string]bool{}
	for _, warehouse := range warehouses {
		unique[warehouse] = true
	}
	if len(unique) > 1 {
		return "", fmt.Errorf("production running item has multiple target warehouses")
	}
	if len(unique) == 0 {
		return "", nil
	}
	for warehouse := range unique {
		return warehouse, nil
	}
	return "", nil
}

func markProcessingDemandsDoneTx(ctx context.Context, tx pgx.Tx, schema string, runningItemID int64) error {
	hasRequestItems, err := schemaColumnExistsTx(ctx, tx, schema, "processing_job_request_items", "id")
	if err != nil {
		return err
	}
	hasRequestItemLink, err := schemaColumnExistsTx(ctx, tx, schema, "customer_processing_production_demands", "request_item_id")
	if err != nil {
		return err
	}
	if hasRequestItems && hasRequestItemLink {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.processing_job_request_items i
			SET status='completed',updated_at=now()
			FROM %s.customer_processing_production_demands d
			WHERE d.request_item_id=i.id AND d.linked_running_item_id=$1
		`, schema, schema), runningItemID); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.customer_processing_production_demands
		SET status='done',
		    updated_at=now()
		WHERE linked_running_item_id=$1
		  AND status='running'
	`, schema), runningItemID)
	return err
}

func markProcessingDemandsCancelledTx(ctx context.Context, tx pgx.Tx, schema string, runningItemID int64, operator string) (int64, error) {
	var workOrderID int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT id FROM %s.work_orders WHERE running_item_id=$1`, schema), runningItemID).Scan(&workOrderID)
	if err == pgx.ErrNoRows {
		workOrderID = 0
	} else if err != nil {
		return 0, err
	}
	released := int64(0)
	if workOrderID > 0 {
		released, err = settleCustomerProcessingReservationsForWorkOrderTx(ctx, tx, schema, workOrderID, true, operator)
		if err != nil {
			return 0, err
		}
	}
	hasRequestItems, err := schemaColumnExistsTx(ctx, tx, schema, "processing_job_request_items", "id")
	if err != nil {
		return 0, err
	}
	hasRequestItemLink, err := schemaColumnExistsTx(ctx, tx, schema, "customer_processing_production_demands", "request_item_id")
	if err != nil {
		return 0, err
	}
	if hasRequestItems && hasRequestItemLink {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.processing_job_request_items i
			SET status='cancelled',updated_at=now()
			FROM %s.customer_processing_production_demands d
			WHERE d.request_item_id=i.id AND d.linked_running_item_id=$1
		`, schema, schema), runningItemID); err != nil {
			return 0, err
		}
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.customer_processing_production_demands
		SET status='cancelled',
		    updated_at=now()
		WHERE linked_running_item_id=$1
		  AND status='running'
	`, schema), runningItemID)
	return released, err
}

func (repo Repository) Cancel(ctx context.Context, cmd productionapp.CancelCommand) error {
	id := cmd.ID
	schema := repo.schema
	operator := cmd.Operator
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var supplierID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT id FROM %s.work_orders WHERE running_item_id=$1`, schema), id).Scan(&supplierID); err != nil && err != pgx.ErrNoRows {
		return err
	}
	if supplierID > 0 {
		if err := lockReceiptWorkOrderTx(ctx, tx, schema, supplierID); err != nil {
			return err
		}
		var policy string
		var used bool
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT material_consumption_policy FROM %s.work_orders WHERE id=$1`, schema), supplierID).Scan(&policy); err != nil {
			return err
		}
		if policy == "bom_start_v1" {
			if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %[1]s.production_started_inputs WHERE work_order_id=$1 AND status='posted') OR EXISTS(SELECT 1 FROM %[1]s.production_started_handoffs h JOIN %[1]s.job_cards j ON j.id=h.job_card_id WHERE j.work_order_id=$1 AND h.status='posted')`, schema), supplierID).Scan(&used); err != nil {
				return err
			}
			if used {
				return fmt.Errorf("已开工工单不能直接取消，请先撤销未报工批次或通过生产记录更正")
			}
		}
		if err := guardSupplierCancellationTx(ctx, tx, schema, supplierID, 0); err != nil {
			return err
		}
	}
	var r ProduceRunRow
	var runningStatus string
	identitySelect := "0::bigint,0::bigint"
	hasBomSpec, err := schemaColumnExistsTx(ctx, tx, schema, "produce_running_items", "bom_spec_id")
	if err != nil {
		return err
	}
	hasBomVariant, err := schemaColumnExistsTx(ctx, tx, schema, "produce_running_items", "bom_variant_id")
	if err != nil {
		return err
	}
	if hasBomSpec && hasBomVariant {
		identitySelect = "bom_spec_id,bom_variant_id"
	}
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT id,batch_id,product_name,product_id,%s,spec_g,need_g,COALESCE(input_g,0),COALESCE(bom_yield_rate,0.8),COALESCE(planned_units,0),COALESCE(planned_loose_g,0),order_nos,COALESCE(started_by,''),started_at,to_char(started_at,'YYYY-MM-DD HH24:MI'),COALESCE(material_snapshot,'[]'::jsonb)::text,COALESCE(operation_template_id,0),status FROM %s.produce_running_items WHERE id=$1 AND status IN ('running','paused','partially_completed') FOR UPDATE`, identitySelect, schema), id).Scan(&r.ID, &r.BatchID, &r.Product, &r.ProductID, &r.BomSpecID, &r.BomVariantID, &r.SpecG, &r.NeedG, &r.InputG, &r.BomYieldRate, &r.PlanUnits, &r.PlanLooseG, &r.OrderNos, &r.StartedBy, &r.StartedAtTime, &r.StartedAt, &r.MaterialSnapshot, &r.OperationTemplateID, &runningStatus); err != nil {
		return err
	}
	outputs, err := loadRunningOutputsForUpdateTx(ctx, tx, schema, r.ID)
	if err != nil {
		return err
	}
	restoredG, err := restoreRunningAllocationTx(ctx, tx, schema, r, outputs)
	if err != nil {
		return err
	}
	cancelledAt := time.Now()
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.produce_running_items SET status='cancelled',finished_by=$2,finished_at=$3 WHERE id=$1`, schema), id, operator, cancelledAt); err != nil {
		return err
	}
	var workOrderID int64
	var workOrderStatus string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT id,status FROM %s.work_orders WHERE running_item_id=$1 FOR UPDATE
	`, schema), r.ID).Scan(&workOrderID, &workOrderStatus); err != nil && err != pgx.ErrNoRows {
		return err
	}
	if err := guardCustomerProcessingPromisedOutputTx(ctx, tx, schema, workOrderID); err != nil {
		return err
	}
	if err := cancelWorkOrderForRunningItemTx(ctx, tx, schema, r.ID, operator); err != nil {
		return err
	}
	if workOrderID > 0 {
		if err := postgresinfra.AuditInsertTx(ctx, tx, schema, operator, "work_order", &workOrderID, "cancel", postgresinfra.StrPtr("status"), postgresinfra.StrPtr(workOrderStatus), postgresinfra.StrPtr("cancelled"), postgresinfra.AuditMeta{"running_item_id": r.ID, "note": cmd.Note}); err != nil {
			return err
		}
	}
	releasedProcessingReservations, err := markProcessingDemandsCancelledTx(ctx, tx, schema, r.ID, operator)
	if err != nil {
		return err
	}
	for _, no := range splitOrderNos(r.OrderNos) {
		if err := resetOrderIfNoRunningItemsTx(ctx, tx, schema, no); err != nil {
			return err
		}
	}
	_ = releasedProcessingReservations // reservation settlement is audited atomically by the helper
	if err := postgresinfra.AuditInsertTx(ctx, tx, schema, operator, "produce_running", &id, "cancel", postgresinfra.StrPtr("status"), postgresinfra.StrPtr(runningStatus), postgresinfra.StrPtr("cancelled"), postgresinfra.AuditMeta{"running_item_id": id, "batch_id": r.BatchID, "product_id": r.ProductID, "bom_spec_id": r.BomSpecID, "bom_variant_id": r.BomVariantID, "spec_g": r.SpecG, "restored_g": restoredG, "note": cmd.Note}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return nil
}

func restoreRunningAllocationTx(ctx context.Context, tx pgx.Tx, schema string, r ProduceRunRow, outputs []ProduceRunOutputRow) (int64, error) {
	if len(outputs) > 0 {
		return restoreRunningOutputAllocationsTx(ctx, tx, schema, r, outputs)
	}
	var deductedG int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT deducted_g FROM %s.finished_allocation_logs WHERE batch_id=$1 AND product_id=$2 AND spec_g=$3 ORDER BY id DESC LIMIT 1`, schema), r.BatchID, r.ProductID, r.SpecG).Scan(&deductedG)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil
		}
		return 0, err
	}
	if deductedG <= 0 {
		return 0, nil
	}
	units, loose, err := finishedInventoryQtyIdentityTx(ctx, tx, schema, r.ProductID, r.BomSpecID, r.SpecG, "finished_goods")
	if err != nil {
		return 0, err
	}
	norm, err := restoreAllocatedInventory(r.SpecG, InvQty{Units: units, LooseG: loose}, deductedG)
	if err != nil {
		return 0, err
	}
	if err := upsertFinishedInventoryIdentityTx(ctx, tx, schema, r.ProductID, r.BomSpecID, r.BomVariantID, r.SpecG, "finished_goods", norm.Units, norm.LooseG); err != nil {
		return 0, err
	}
	return deductedG, nil
}

func restoreRunningOutputAllocationsTx(ctx context.Context, tx pgx.Tx, schema string, r ProduceRunRow, outputs []ProduceRunOutputRow) (int64, error) {
	totalRestoredG := int64(0)
	for _, output := range outputs {
		if output.ProductID <= 0 || (output.BomSpecID <= 0 && output.SpecG <= 0) {
			continue
		}
		var deductedG int64
		err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT deducted_g
			FROM %s.finished_allocation_logs
			WHERE batch_id=$1 AND product_id=$2 AND spec_g=$3
			ORDER BY id DESC
			LIMIT 1
		`, schema), r.BatchID, output.ProductID, output.SpecG).Scan(&deductedG)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			return 0, err
		}
		if deductedG <= 0 {
			continue
		}
		units, loose, err := finishedInventoryQtyIdentityTx(ctx, tx, schema, output.ProductID, output.BomSpecID, output.SpecG, "finished_goods")
		if err != nil {
			return 0, err
		}
		norm, err := restoreAllocatedInventory(output.SpecG, InvQty{Units: units, LooseG: loose}, deductedG)
		if err != nil {
			return 0, err
		}
		if err := upsertFinishedInventoryIdentityTx(ctx, tx, schema, output.ProductID, output.BomSpecID, output.BomVariantID, output.SpecG, "finished_goods", norm.Units, norm.LooseG); err != nil {
			return 0, err
		}
		totalRestoredG += deductedG
	}
	return totalRestoredG, nil
}

func splitOrderNos(v string) []string {
	out := make([]string, 0)
	seen := map[string]bool{}
	for _, x := range strings.Split(strings.TrimSpace(v), ",") {
		no := strings.TrimSpace(x)
		if no == "" || seen[no] {
			continue
		}
		seen[no] = true
		out = append(out, no)
	}
	return out
}

func completeOrderIfAllRunningDone(ctx context.Context, tx pgx.Tx, schema, orderNo string) (productionapp.FinishedOrder, bool, error) {
	if strings.TrimSpace(orderNo) == "" {
		return productionapp.FinishedOrder{}, false, nil
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf("SELECT id FROM %s.orders WHERE order_no=$1 FOR UPDATE", schema), orderNo); err != nil {
		return productionapp.FinishedOrder{}, false, err
	}
	var hasRunning bool
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %[1]s.produce_running_items WHERE status NOT IN ('done','completed','cancelled') AND $1 = ANY(string_to_array(replace(order_nos,' ',''),','))) OR EXISTS(SELECT 1 FROM %[1]s.work_orders WHERE status NOT IN ('completed','cancelled') AND $1 = ANY(string_to_array(replace(order_nos,' ',''),',')))`, schema), orderNo).Scan(&hasRunning); err != nil {
		return productionapp.FinishedOrder{}, false, err
	}
	if hasRunning {
		return productionapp.FinishedOrder{}, false, nil
	}
	hasGap, err := orderHasRemainingProductionGapTx(ctx, tx, schema, orderNo)
	if err != nil {
		return productionapp.FinishedOrder{}, false, err
	}
	if hasGap {
		return productionapp.FinishedOrder{}, false, nil
	}
	statusID, err := lookupProcessStatusIDTx(ctx, tx, schema, "生产完成", "已生产完成")
	if err != nil {
		return productionapp.FinishedOrder{}, false, err
	}
	if statusID <= 0 {
		return productionapp.FinishedOrder{}, false, nil
	}
	var order productionapp.FinishedOrder
	err = tx.QueryRow(ctx, fmt.Sprintf(`UPDATE %s.orders SET process_status_id=$2 WHERE order_no=$1 RETURNING id, order_no`, schema), orderNo, statusID).Scan(&order.OrderID, &order.OrderNo)
	if errors.Is(err, pgx.ErrNoRows) {
		return productionapp.FinishedOrder{}, false, nil
	}
	if err != nil {
		return productionapp.FinishedOrder{}, false, err
	}
	return order, true, nil
}

func orderHasRemainingProductionGapTx(ctx context.Context, tx pgx.Tx, schema, orderNo string) (bool, error) {
	// Canonical specs use inventory units; display names such as “袋” carry no weight.
	// Shared output is apportioned across its linked orders, so it cannot complete
	// every order independently with the same units.
	var canonicalGap bool
	err := tx.QueryRow(ctx, fmt.Sprintf(`
 WITH need AS (
   SELECT oi.product_id,oi.bom_spec_id,SUM(oi.qty) AS units,
     BOOL_OR(COALESCE(d.decision,'')='produce') AS force_produce
   FROM %[1]s.orders o JOIN %[1]s.order_items oi ON oi.order_id=o.id
   LEFT JOIN %[1]s.order_stock_decisions d ON d.order_id=o.id
   WHERE o.order_no=$1 AND NOT o.is_void AND COALESCE(to_jsonb(o)->>'resolution_status','open') NOT IN('closed','cancelled') AND NOT COALESCE((to_jsonb(o)->>'fulfillment_paused')::boolean,false) AND COALESCE(oi.bom_spec_id,0)>0
   GROUP BY oi.product_id,oi.bom_spec_id
 ), produced AS (
   SELECT p.product_id,p.bom_spec_id,SUM(p.finished_units::numeric * n.units / NULLIF(peers.units,0)) AS units
   FROM %[1]s.production_logs p JOIN need n USING(product_id,bom_spec_id)
   CROSS JOIN LATERAL (
     SELECT SUM(i.qty) AS units FROM %[1]s.orders o JOIN %[1]s.order_items i ON i.order_id=o.id
     WHERE o.order_no=ANY(string_to_array(replace(p.order_nos,' ',''),','))
       AND NOT o.is_void AND COALESCE(to_jsonb(o)->>'resolution_status','open') NOT IN('closed','cancelled') AND NOT COALESCE((to_jsonb(o)->>'fulfillment_paused')::boolean,false) AND i.product_id=p.product_id AND i.bom_spec_id=p.bom_spec_id
   ) peers
   WHERE $1=ANY(string_to_array(replace(p.order_nos,' ',''),','))
   GROUP BY p.product_id,p.bom_spec_id
 ), allocated AS (
   SELECT a.product_id,a.bom_spec_id,SUM(a.allocated_units) AS units
   FROM %[1]s.order_stock_batch_allocations a JOIN %[1]s.orders o ON o.id=a.order_id
   WHERE o.order_no=$1 GROUP BY a.product_id,a.bom_spec_id
 )
 SELECT EXISTS(SELECT 1 FROM need n LEFT JOIN produced p USING(product_id,bom_spec_id)
 LEFT JOIN allocated a USING(product_id,bom_spec_id)
 WHERE GREATEST(COALESCE(p.units,0),CASE WHEN n.force_produce THEN 0 ELSE COALESCE(a.units,0) END)<n.units)
 `, schema), orderNo).Scan(&canonicalGap)
	if err != nil || canonicalGap {
		return canonicalGap, err
	}
	q := fmt.Sprintf(`
		WITH target_order AS (
			SELECT id
			FROM %[1]s.orders
			WHERE order_no=$1
			  AND is_void=false
			LIMIT 1
		),
		need AS (
			SELECT
				oi.product_id,
				spec.spec_g,
				(SUM(GREATEST(0,COALESCE(oi.qty,0)-COALESCE((to_jsonb(oi)->>'resolution_closed_qty')::numeric,0)))::bigint * spec.spec_g)::bigint AS need_g,
				BOOL_OR(COALESCE(osd.decision,'') = 'produce') AS force_produce
			FROM %[1]s.order_items oi
			JOIN target_order o ON o.id=oi.order_id
			LEFT JOIN %[1]s.order_stock_decisions osd ON osd.order_id=o.id
			CROSS JOIN LATERAL (
				SELECT COALESCE(NULLIF(regexp_replace(COALESCE(oi.spec,''), '[^0-9]', '', 'g'), ''), '0')::bigint AS spec_g
			) spec
			WHERE COALESCE(oi.product_id,0) > 0
			  AND spec.spec_g > 0
			  AND COALESCE(oi.bom_spec_id,0) = 0
			  AND GREATEST(0,COALESCE(oi.qty,0)-COALESCE((to_jsonb(oi)->>'resolution_closed_qty')::numeric,0)) > 0
			GROUP BY oi.product_id, spec.spec_g
		),
		produced AS (
			SELECT
				pl.product_id,
				pl.spec_g,
				SUM(COALESCE(pl.finished_total_g,0))::bigint AS produced_g
			FROM %[1]s.production_logs pl
			WHERE $1 = ANY(string_to_array(replace(COALESCE(pl.order_nos,''),' ',''), ','))
			GROUP BY pl.product_id, pl.spec_g
		),
		reserved AS (
			SELECT
				a.product_id,
				a.spec_g,
				SUM(COALESCE(a.allocated_g,0))::bigint AS reserved_g
			FROM %[1]s.order_stock_batch_allocations a
			WHERE NOT EXISTS (
				SELECT 1
				FROM %[1]s.order_stock_deductions d
				WHERE d.order_id=a.order_id
				  AND d.product_id=a.product_id
				  AND d.spec_g=a.spec_g
				  AND d.batch_code=a.batch_code
			)
			GROUP BY a.product_id, a.spec_g
		)
		SELECT EXISTS (
			SELECT 1
			FROM need n
			LEFT JOIN produced p ON p.product_id=n.product_id AND p.spec_g=n.spec_g
			LEFT JOIN %[1]s.finished_inventory fi ON fi.product_id=n.product_id AND fi.spec_g=n.spec_g AND fi.warehouse='finished_goods'
			LEFT JOIN reserved r ON r.product_id=n.product_id AND r.spec_g=n.spec_g
			WHERE CASE
				WHEN n.force_produce THEN COALESCE(p.produced_g,0) < n.need_g
				ELSE GREATEST(
					COALESCE(p.produced_g,0),
					GREATEST(
						0,
						(COALESCE(fi.onhand_units,0) * n.spec_g + COALESCE(fi.onhand_loose_g,0)) - COALESCE(r.reserved_g,0)
					)
				) < n.need_g
			END
		)
	`, schema)
	var hasGap bool
	if err := tx.QueryRow(ctx, q, strings.TrimSpace(orderNo)).Scan(&hasGap); err != nil {
		return false, err
	}
	return hasGap, nil
}

func resetOrderIfNoRunningItemsTx(ctx context.Context, tx pgx.Tx, schema, orderNo string) error {
	if strings.TrimSpace(orderNo) == "" {
		return nil
	}
	var hasRunning bool
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.produce_running_items WHERE status='running' AND $1 = ANY(string_to_array(replace(order_nos,' ',''),',')))`, schema), orderNo).Scan(&hasRunning); err != nil {
		return err
	}
	if hasRunning {
		return nil
	}
	_, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.orders SET process_status_id=NULL WHERE order_no=$1`, schema), orderNo)
	return err
}

func lookupProcessStatusIDTx(ctx context.Context, tx pgx.Tx, schema string, names ...string) (int64, error) {
	for _, name := range names {
		var id int64
		err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT id FROM %s.order_process_statuses WHERE name=$1 ORDER BY id LIMIT 1`, schema), name).Scan(&id)
		if err == nil && id > 0 {
			return id, nil
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return 0, err
		}
	}
	return 0, nil
}

func setOrdersProcessStatusByNeeds(ctx context.Context, pool *pgxpool.Pool, schema string, rows []UnprodNeedRow, statusName string) error {
	statusID := int64(0)
	_ = pool.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(id,0) FROM %s.order_process_statuses WHERE name=$1 ORDER BY id LIMIT 1`, schema), statusName).Scan(&statusID)
	if statusID <= 0 {
		return nil
	}
	nos := map[string]bool{}
	for _, r := range rows {
		for _, x := range strings.Split(strings.TrimSpace(r.OrderNos), ",") {
			x = strings.TrimSpace(x)
			if x != "" {
				nos[x] = true
			}
		}
	}
	for no := range nos {
		_, _ = pool.Exec(ctx, fmt.Sprintf(`UPDATE %s.orders SET process_status_id=$2 WHERE order_no=$1`, schema), no, statusID)
	}
	return nil
}

func setOrdersProcessStatusByNeedsTx(ctx context.Context, tx pgx.Tx, schema string, rows []UnprodNeedRow, statusName string) error {
	statusID := int64(0)
	_ = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(id,0) FROM %s.order_process_statuses WHERE name=$1 ORDER BY id LIMIT 1`, schema), statusName).Scan(&statusID)
	if statusID <= 0 {
		return nil
	}
	nos := map[string]bool{}
	for _, r := range rows {
		for _, x := range strings.Split(strings.TrimSpace(r.OrderNos), ",") {
			x = strings.TrimSpace(x)
			if x != "" {
				nos[x] = true
			}
		}
	}
	for no := range nos {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.orders SET process_status_id=$2 WHERE order_no=$1`, schema), no, statusID); err != nil {
			return err
		}
	}
	return nil
}
