package production

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/production"
)

// A request edit and the first workstation start take the same work-order lock.
// Also lock the pending cards for legacy station actions and batch initialization.
func LockProcessingWorkOrderTx(ctx context.Context, tx pgx.Tx, schema string, id int64) error {
	if err := lockReceiptWorkOrderTx(ctx, tx, schema, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf("SELECT id FROM %s.work_orders WHERE id=$1 FOR UPDATE", schema), id); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, fmt.Sprintf("SELECT id FROM %s.job_cards WHERE work_order_id=$1 ORDER BY id FOR UPDATE", schema), id)
	return err
}

func IncreaseProcessingWorkOrderPlanTx(ctx context.Context, tx pgx.Tx, schema string, planItemID, workID, requestItemID int64, oldQty, newQty float64, previousSupplyID ...int64) error {
	if oldQty <= 0 || newQty <= oldQty {
		return fmt.Errorf("新数量必须大于原数量")
	}
	return resizeProcessingPlanTx(ctx, tx, schema, planItemID, workID, requestItemID, oldQty, newQty, previousSupplyID...)
}

func resizeProcessingPlanTx(ctx context.Context, tx pgx.Tx, schema string, planItemID, workID, requestItemID int64, oldQty, newQty float64, previousSupplyID ...int64) error {
	if planItemID <= 0 {
		if workID > 0 {
			return fmt.Errorf("工单缺少生产计划关联，请核对")
		}
		return nil
	}
	var runID int64
	if workID > 0 {
		if err := LockProcessingWorkOrderTx(ctx, tx, schema, workID); err != nil {
			return err
		}
		var editable bool
		err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT running_item_id,status IN ('released','running')
  AND NOT EXISTS(SELECT 1 FROM %[1]s.job_cards WHERE work_order_id=w.id AND (started_at IS NOT NULL OR status IN ('running','paused','completed') OR actual_input_qty<>0 OR actual_output_qty<>0))
  AND NOT EXISTS(SELECT 1 FROM %[1]s.production_started_inputs WHERE work_order_id=w.id)
  AND NOT EXISTS(SELECT 1 FROM %[1]s.production_operation_events WHERE work_order_id=w.id)
  AND NOT EXISTS(SELECT 1 FROM %[1]s.job_cards j JOIN %[1]s.production_execution_batches b ON b.job_card_id=j.id WHERE j.work_order_id=w.id AND (b.status<>'pending' OR b.actual_input_qty IS NOT NULL OR b.actual_output_qty IS NOT NULL OR b.event_id IS NOT NULL))
  AND NOT EXISTS(SELECT 1 FROM %[1]s.work_order_material_reservations WHERE work_order_id=w.id AND (consumed_g>0 OR consumed_units>0))
  FROM %[1]s.work_orders w WHERE w.id=$1 AND w.production_plan_item_id=$2 AND w.processing_request_item_id=$3`, schema), workID, planItemID, requestItemID).Scan(&runID, &editable)
		if err != nil {
			return err
		}
		if !editable {
			return fmt.Errorf("工序已经开始或工单已结束，数量已锁定")
		}
	}
	var planID int64
	var planStatus string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT p.id,p.status FROM %[1]s.production_plans p JOIN %[1]s.production_plan_items i ON i.production_plan_id=p.id WHERE i.id=$1 AND i.processing_request_item_id=$2 FOR UPDATE OF p,i`, schema), planItemID, requestItemID).Scan(&planID, &planStatus); err != nil {
		return err
	}
	if planStatus == "cancelled" || planStatus == "completed" || planStatus == "stopped" {
		return fmt.Errorf("生产计划已结束")
	}
	// Preserve the frozen sales-to-inventory conversion. An order box may
	// represent several inventory units. Keep the original specification metadata.
	const quantities = `sales_spec_count=sales_spec_count*$2::numeric/$3,planned_inventory_qty=planned_inventory_qty*$2::numeric/$3,output_qty=output_qty*$2::numeric/$3,
 planned_g=ceil(planned_g*$2::numeric/$3),planned_output_g=ceil(planned_output_g*$2::numeric/$3),
 sales_spec_snapshot_json=sales_spec_snapshot_json||jsonb_build_object('sales_spec_count',sales_spec_count*$2::numeric/$3,'planned_inventory_qty',planned_inventory_qty*$2::numeric/$3)`
	var item app.ProductionPlanItem
	err := tx.QueryRow(ctx, fmt.Sprintf(`UPDATE %[1]s.production_plan_items SET `+quantities+`,gap_g=ceil(gap_g*$2::numeric/$3)
 WHERE id=$1 RETURNING id,spec_g,sales_spec_count::float8,planned_g,planned_output_g`, schema), planItemID, newQty, oldQty).Scan(&item.ID, &item.SpecG, &item.SalesSpecCount, &item.PlannedG, &item.PlannedOutputG)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.production_plans SET revision=revision+1 WHERE id=$1", schema), planID); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_processing_material_reservations SET work_order_id=$1,production_plan_id=$2,production_plan_item_id=$3,updated_at=now()
 WHERE $4::bigint>0 AND request_item_id=$4 AND work_order_id=0 AND status='reserved'`, schema), workID, planID, planItemID, requestItemID); err != nil {
		return err
	}
	splits, err := loadProductionPlanOperationSplitsTx(ctx, tx, schema, planID)
	if err != nil {
		return err
	}
	factor := float64(newQty) / float64(oldQty)
	var itemSplits []app.ProductionPlanOperationSplit
	for _, s := range splits {
		if s.ProductionPlanItemID != item.ID {
			continue
		}
		// The effective capacity is already frozen at release, including a planner's custom size.
		if s.CustomBatchSizeQty != nil && *s.CustomBatchSizeQty > 0 {
			s.BatchSizeQty = *s.CustomBatchSizeQty
		}
		if s.PlannedQty <= 0 && s.PlannedBatchCount > 0 {
			s.PlannedQty = float64(s.PlannedBatchCount) * s.BatchSizeQty
		}
		s.PlannedQty *= factor
		if newQty < oldQty && s.SchedulingMode == "batch" && s.CustomBatchSizeQty != nil {
			s.BatchSizeQty = roundProductionPlanQuantity(s.BatchSizeQty * factor)
			s.CustomBatchSizeQty = &s.BatchSizeQty
			if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.production_plan_operation_splits SET custom_batch_size_qty=$2 WHERE id=$1", schema), s.ID, s.BatchSizeQty); err != nil {
				return err
			}
		}
		s = plannedCapacitySplitMetricsWithBasis(s, item.SpecG, item.SalesSpecCount, item.PlannedOutputG)
		if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_plan_operation_splits SET planned_qty=$2,planned_qty_g=$3,planned_batch_count=$4,planned_minutes=$5,planned_seconds=$6,planned_operation_cost=$7,updated_at=now() WHERE id=$1`, schema), s.ID, s.PlannedQty, s.PlannedQtyG, s.PlannedBatchCount, s.PlannedMinutes, s.PlannedSeconds, s.PlannedOperationCost); err != nil {
			return err
		}
		itemSplits = append(itemSplits, s)
	}
	if newQty < oldQty {
		if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT output_type,sales_spec_snapshot_json::text,process_route_snapshot_json::text,planned_inventory_qty::float8,inventory_unit FROM %s.production_plan_items WHERE id=$1`, schema), item.ID).Scan(&item.OutputType, &item.SalesSpecSnapshotJSON, &item.ProcessSnapshotJSON, &item.PlannedInventoryQty, &item.InventoryUnit); err != nil {
			return err
		}
		if err = validateProcessingAllocations(item, itemSplits, true); err != nil {
			return err
		}
	}
	if len(previousSupplyID) > 0 && requestItemID > 0 {
		if err = attachIncreasedProcessingSupplyTx(ctx, tx, schema, planID, planItemID, workID, requestItemID, previousSupplyID[0]); err != nil {
			return err
		}
	}
	if workID <= 0 {
		return nil
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.work_orders SET "+quantities+" WHERE id=$1", schema), workID, newQty, oldQty); err != nil {
		return err
	}
	if err = resizeProcessingJobCards(ctx, tx, schema, workID, item, itemSplits, factor); err != nil {
		return err
	}
	// Required quantities change, issued physical batches and any released or
	// returned quantities retain their original quantities and ownership.
	if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.work_order_material_reservations SET required_g=ceil(required_g*$2::numeric/$3),required_units=ceil(required_units*$2::numeric/$3),updated_at=now() WHERE work_order_id=$1 AND status='reserved'`, schema), workID, newQty, oldQty); err != nil {
		return err
	}
	if runID == 0 {
		return nil
	}
	const runPlan = `need_g=ceil(need_g*$2::numeric/$3),planned_units=CASE WHEN planned_loose_g>0 AND spec_g>0 THEN floor(ceil((planned_units*spec_g+planned_loose_g)*$2::numeric/$3)/spec_g) ELSE ceil(planned_units*$2::numeric/$3) END,
 planned_loose_g=CASE WHEN planned_loose_g>0 AND spec_g>0 THEN mod(ceil((planned_units*spec_g+planned_loose_g)*$2::numeric/$3),spec_g) ELSE ceil(planned_loose_g*$2::numeric/$3) END`
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.produce_running_items SET "+runPlan+",input_g=ceil(input_g*$2::numeric/$3),output_qty=output_qty*$2::numeric/$3 WHERE id=$1", schema), runID, newQty, oldQty); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.produce_running_outputs SET "+runPlan+" WHERE running_item_id=$1", schema), runID, newQty, oldQty)
	return err
}

// Split and card insertion both preserve sequence, workstation and insertion
// order. Multiple stations performing the same operation keep their own share.
func resizeProcessingJobCards(ctx context.Context, tx pgx.Tx, schema string, workID int64, item app.ProductionPlanItem, splits []app.ProductionPlanOperationSplit, factor float64) error {
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT id,sequence_no,operation_id,workstation_id,workstation_capacity_id,planned_input_qty::float8,COALESCE(NULLIF(custom_batch_size_qty,0),batch_size_qty)::float8,batch_size_unit,planned_batch_count,planned_minutes,hourly_rate::float8,cost_method,piece_rate::float8 FROM %s.job_cards WHERE work_order_id=$1 AND status<>'cancelled' ORDER BY sequence_no,id`, schema), workID)
	if err != nil {
		return err
	}
	type card struct {
		id, operation, station, capacity int64
		seq                              int
		input                            float64
		frozen                           processSnapshotOperation
	}
	cards, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (card, error) {
		var c card
		err := row.Scan(&c.id, &c.seq, &c.operation, &c.station, &c.capacity, &c.input, &c.frozen.BatchSizeQty, &c.frozen.BatchSizeUnit, &c.frozen.PlannedBatchCount, &c.frozen.PlannedMinutes, &c.frozen.HourlyRate, &c.frozen.CostMethod, &c.frozen.PieceRate)
		return c, err
	})
	if err != nil {
		return err
	}
	prior := map[int]float64{}
	for _, c := range cards {
		var s *app.ProductionPlanOperationSplit
		for i := range splits {
			candidate := &splits[i]
			if candidate.ID > 0 && candidate.OperationSeq == c.seq && candidate.WorkstationID == c.station && candidate.WorkstationCapacityID == c.capacity && (candidate.OperationID == 0 || candidate.OperationID == c.operation) {
				s = candidate
				break
			}
		}
		nextInput := roundProductionPlanQuantity(c.input * factor)
		if s == nil {
			// A route can assign capacity directly to a card without a plan split.
			op := c.frozen
			if op.PlannedBatchCount > 0 {
				op.StandardMinutes = op.PlannedMinutes / op.PlannedBatchCount
				op.PlannedBatchCount = 0
				op.PlannedMinutes = 0
			}
			metrics := plannedJobCardMetrics(op, int64(nextInput), item.SalesSpecCount)
			s = &app.ProductionPlanOperationSplit{BatchSizeQty: op.BatchSizeQty, BatchSizeUnit: op.BatchSizeUnit, PlannedBatchCount: metrics.PlannedBatchCount, PlannedMinutes: metrics.PlannedMinutes, PlannedOperationCost: metrics.PlannedOperationCost}
		} else {
			s.ID = 0 // mark the station split as assigned
			nextInput = jobCardPlannedInputQty(*s, item.PlannedG)
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.job_cards SET planned_input_qty=$2,planned_batch_count=$3,planned_minutes=$4,planned_operation_cost=$5,planned_seconds=$6 WHERE id=$1`, schema), c.id, nextInput, s.PlannedBatchCount, s.PlannedMinutes, s.PlannedOperationCost, s.PlannedSeconds); err != nil {
			return err
		}
		if factor < 1 && s.CustomBatchSizeQty != nil {
			if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.job_cards SET custom_batch_size_qty=$2 WHERE id=$1", schema), c.id, *s.CustomBatchSizeQty); err != nil {
				return err
			}
		}
		if err := resizeProcessingBatches(ctx, tx, schema, c.id, *s, nextInput, prior[c.seq], item); err != nil {
			return err
		}
		prior[c.seq] += nextInput
	}
	return nil
}

func resizeProcessingBatches(ctx context.Context, tx pgx.Tx, schema string, cardID int64, s app.ProductionPlanOperationSplit, inputG, priorG float64, item app.ProductionPlanItem) error {
	var inputUnit, outputUnit, key, version string
	var known bool
	var oldCount int
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT input_unit,output_unit,init_request_id,init_expected_version,planned_output_qty IS NOT NULL,(SELECT count(*) FROM %[1]s.production_execution_batches WHERE job_card_id=$1) FROM %[1]s.production_execution_batches WHERE job_card_id=$1 ORDER BY batch_no LIMIT 1`, schema), cardID).Scan(&inputUnit, &outputUnit, &key, &version, &known, &oldCount)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	inputFactor := app.OperationUnitFactor(inputUnit)
	sizeFactor := app.OperationUnitFactor(s.BatchSizeUnit)
	if inputFactor <= 0 || sizeFactor <= 0 {
		return fmt.Errorf("原批次投入单位无法换算")
	}
	plan, err := app.ExecutionBatchPreviewPlan(inputG/inputFactor, s.BatchSizeQty*sizeFactor/inputFactor, s.PlannedBatchCount, inputUnit, outputUnit, s.PlannedMinutes, item.PlannedG, item.PlannedOutputG, known, priorG/inputFactor)
	if err != nil {
		return err
	}
	if len(plan) < oldCount {
		return fmt.Errorf("新增数量与原批次容量不一致")
	}
	for _, b := range plan {
		_, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.production_execution_batches(job_card_id,batch_no,planned_input_qty,input_unit,planned_output_qty,output_unit,planned_minutes,init_request_id,init_expected_version)
  VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(job_card_id,batch_no) DO UPDATE SET planned_input_qty=EXCLUDED.planned_input_qty,planned_output_qty=EXCLUDED.planned_output_qty,planned_minutes=EXCLUDED.planned_minutes`, schema), cardID, b.BatchNo, b.PlannedInputQty, inputUnit, b.PlannedOutputQty, outputUnit, b.PlannedMinutes, key, version)
		if err != nil {
			return err
		}
	}
	return nil
}
