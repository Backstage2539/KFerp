package production

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/production"
	postgres "orderapp/internal/infrastructure/postgres"
)

// AutoPlanProcessingUpstreamTx runs inside the creation transaction. Scope the
// demand by the newly inserted line IDs, never by SKU, date, or customer alone.
func AutoPlanProcessingUpstreamTx(ctx context.Context, tx pgx.Tx, schema string, customerID int64, requestItemIDs []int64, operator string) error {
	if len(requestItemIDs) == 0 {
		return nil
	}
	if customerID <= 0 {
		return fmt.Errorf("自动排产缺少加工客户")
	}
	// A frozen recursive graph accounts for its own physical holds. Legacy
	// upstream orders must still have a reservation against an actual batch.
	rows, err := tx.Query(ctx, fmt.Sprintf(`
 SELECT i.id, coalesce(to_jsonb(p)->'roast_plan'->>'recursive','')='true' FROM %[1]s.processing_job_request_items i
 JOIN %[1]s.processing_job_requests p ON p.id=i.request_id AND p.customer_id=$1 AND p.material_reservation_validated
 WHERE i.id=ANY($2) AND i.status='awaiting_schedule' AND i.production_plan_id=0 AND i.linked_work_order_id=0
 AND (to_jsonb(p)->'roast_plan'->>'recursive'='true' OR EXISTS (
    SELECT 1 FROM %[1]s.customer_processing_supply_reservations b
    JOIN %[1]s.customer_processing_supply_batch_holds h ON h.reservation_id=b.id AND h.source_g>0 AND h.warehouse=b.source_warehouse
    JOIN %[1]s.materials raw ON raw.id=b.supplier_material_id AND raw.owner_customer_id=p.customer_id AND raw.is_customer_supplied AND raw.deprecated_at IS NULL
    JOIN %[1]s.materials output ON output.id=b.component_id AND output.owner_customer_id=p.customer_id AND output.is_semi_finished AND output.deprecated_at IS NULL
    WHERE b.consumer_request_item_id=i.id AND b.customer_id=p.customer_id AND b.status='reserved'
      AND b.component_type='material' AND b.supplier_request_item_id IS NULL AND b.required_g>0
 ))
 ORDER BY i.id FOR UPDATE OF i`, schema), customerID, requestItemIDs)
	if err != nil {
		return err
	}
	recursive := true
	locked, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (int64, error) {
		var id int64
		var frozen bool
		err := row.Scan(&id, &frozen)
		recursive = recursive && frozen
		return id, err
	})
	if err != nil {
		return err
	}
	if len(locked) != len(requestItemIDs) {
		return fmt.Errorf("代加工明细已排产或前道来料预约已变化，请重新试算")
	}
	demands, err := fetchCustomerProcessingProductionDemands(ctx, tx, schema, `d.customer_id=$1 AND d.request_item_id=ANY($2) AND d.status='planned' AND d.production_plan_id=0 AND d.linked_work_order_id=0 AND p.active`, []any{customerID, locked})
	if err != nil {
		return err
	}
	needs, err := finalizeUnproducedNeeds(ctx, tx, schema, demands)
	if err != nil {
		return err
	}
	selected := map[string]bool{}
	for i := range needs {
		needs[i].DemandStatus = "unplanned"
		selected[productionDemandSelectionID(needs[i])] = true
	}
	groups := groupStartNeedsForRuns(selectedProductionPlanStartNeeds(unprodRowsToApp(needs), selected), nil)
	if len(groups) != len(locked) {
		return fmt.Errorf("代加工需求与本次明细不一致，请重新试算")
	}
	// Roll back only the proposed production plan when the operator must
	// choose a workstation. Preserve the demand and its customer reservations.
	outer := tx
	if recursive {
		tx, err = outer.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
	}
	r := Repository{schema: schema}
	cmd := app.CreateProductionPlanCommand{CustomerID: customerID, Operator: operator, SourceType: "customer_processing"}
	plan, err := r.createProductionPlanForGroupsTx(ctx, tx, cmd, groups)
	if err != nil {
		return err
	}
	items, err := loadProductionPlanItemsTx(ctx, tx, schema, plan)
	if err != nil {
		return err
	}
	if len(items) < len(groups) || !recursive && len(items) == len(groups) {
		return fmt.Errorf("未能生成预约的前道加工任务，请核对生产配方")
	}
	var splits []app.ProductionPlanOperationSplit
	for _, item := range items {
		if recursive && !strings.Contains(item.SalesSpecSnapshotJSON, `"processing_recursive_request_id"`) {
			return fmt.Errorf("客户加工单缺少冻结的生产任务，请核对生产配方")
		}
		if item.CustomerID != customerID {
			return fmt.Errorf("前道加工货主与客户不符")
		}
		ops := operationsFromProcessSnapshot(item.ProcessSnapshotJSON)
		if len(ops) == 0 {
			return fmt.Errorf("%s 缺少有效工序", item.OutputName)
		}
		for _, op := range ops {
			split, err := autoProcessingSplitTx(ctx, tx, schema, item, op)
			if err != nil {
				if _, ok := err.(manualCapacityRequired); recursive && ok {
					if rollbackErr := tx.Rollback(ctx); rollbackErr != nil {
						return rollbackErr
					}
					return postgres.AuditInsertTx(ctx, outer, schema, operator, "processing_job_request_item", &locked[0], "defer_auto_schedule", nil, nil, nil, postgres.AuditMeta{
						"customer_id": customerID, "processing_request_item_ids": locked, "reason": err.Error(),
					})
				}
				return err
			}
			splits = append(splits, split)
		}
	}
	if splits, err = replaceProductionPlanOperationSplitsTx(ctx, tx, schema, plan, splits, false); err != nil {
		return err
	}
	result, err := r.releaseProductionPlanTx(ctx, tx, app.SubmitProductionPlanCommand{ID: plan, Operator: operator}, true)
	if err != nil {
		return err
	}
	assignments := make([]postgres.AuditMeta, 0, len(splits))
	for _, split := range splits {
		assignments = append(assignments, postgres.AuditMeta{
			"production_plan_item_id": split.ProductionPlanItemID, "operation": split.Operation,
			"workstation_id": split.WorkstationID, "workstation": split.Workstation, "capacity_id": split.WorkstationCapacityID,
			"planned_qty": split.PlannedQty, "unit": split.BatchSizeUnit,
		})
	}
	err = postgres.AuditInsertTx(ctx, tx, schema, operator, "production_plan", &plan, "auto_schedule", nil, nil, nil, postgres.AuditMeta{
		"customer_id": customerID, "processing_request_item_ids": locked,
		"work_order_count": len(result.WorkOrders), "job_card_count": len(result.JobCards), "operation_splits": assignments,
	})
	if err != nil || !recursive {
		return err
	}
	return tx.Commit(ctx)
}

type manualCapacityRequired string

func (e manualCapacityRequired) Error() string { return string(e) }

// Route snapshots intentionally omit cost/capacity defaults. Resolve the exact
// frozen step against its current active operation, station and capacity. When
// no capacity was configured, a unique compatible match is safe to infer.
func autoProcessingSplitTx(ctx context.Context, tx pgx.Tx, schema string, item app.ProductionPlanItem, op processSnapshotOperation) (app.ProductionPlanOperationSplit, error) {
	var split app.ProductionPlanOperationSplit
	var execution struct {
		ReportingType string `json:"reporting_type"`
	}
	if op.ExecutionJSON != "" {
		if err := json.Unmarshal([]byte(op.ExecutionJSON), &execution); err != nil {
			return split, err
		}
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
 SELECT c.id,c.batch_size_unit,c.scheduling_mode FROM %[1]s.process_route_operations step
 JOIN %[1]s.manufacturing_operations op ON op.id=step.operation_id AND op.status='active'
 JOIN %[1]s.manufacturing_workstation_operations link ON link.operation_id=op.id
 JOIN %[1]s.manufacturing_workstations station ON station.id=link.workstation_id AND station.status='active'
 JOIN %[1]s.manufacturing_workstation_capacities c ON c.workstation_id=station.id AND c.status='active'
 WHERE step.id=$1 AND step.route_id=$2 AND op.id=$3
 AND (step.workstation_id=0 OR step.workstation_id=station.id)
 AND c.id=COALESCE(NULLIF(step.workstation_capacity_id,0),NULLIF(step.standard_cost_capacity_id,0),c.id)
 ORDER BY c.id FOR SHARE OF step,op,link,station,c`, schema), op.StepID, item.ProcessRouteID, op.OperationID)
	if err != nil {
		return split, err
	}
	defer rows.Close()
	for rows.Next() {
		var capacity int64
		var unit, mode string
		if err = rows.Scan(&capacity, &unit, &mode); err != nil {
			return split, err
		}
		if validateSchedulingModeForReporting(execution.ReportingType, mode, unit) != nil {
			continue
		}
		var qty float64
		if grams := productionWeightUnitGrams(unit); grams > 0 {
			qty = float64(productionPlanItemTargetG(item)) / grams
		} else if productionCapacityUnitKind(unit) == "count" && productionCapacityUnitKind(item.OutputUnit) == "count" {
			qty = productionPlanItemCountTarget(item)
		}
		if qty <= 0 {
			continue
		}
		if split.WorkstationCapacityID != 0 {
			return split, manualCapacityRequired(fmt.Sprintf("工序「%s」有多档可用产能，请在工艺路线指定标准产能", op.Operation))
		}
		split = app.ProductionPlanOperationSplit{ProductionPlanItemID: item.ID, OperationID: op.OperationID, OperationSeq: op.Seq, Operation: op.Operation, WorkstationCapacityID: capacity, PlannedQty: qty}
	}
	if err = rows.Err(); err != nil {
		return split, err
	}
	if split.WorkstationCapacityID <= 0 {
		return split, manualCapacityRequired(fmt.Sprintf("工序「%s」无匹配的有效工位产能，请核对工艺路线和单位", op.Operation))
	}
	return split, nil
}
