package production

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/production"
)

type roastPreset struct {
	RequestID   int64 `json:"roast_request_id"`
	InputG      int64 `json:"roast_input_g"`
	OperationID int64 `json:"roast_operation_id"`
	Custom      bool  `json:"roast_custom,omitempty"`
}

// A customer batch fixes the roast input and the final packed quantities. Use
// the frozen route for both old and new requests, even when stations change.
func confirmedRoastOperation(item app.ProductionPlanItem) (processSnapshotOperation, roastPreset, error) {
	var preset roastPreset
	var op processSnapshotOperation
	if !strings.Contains(item.SalesSpecSnapshotJSON, `"roast_input_g"`) && !strings.Contains(item.SalesSpecSnapshotJSON, `"roast_request_id"`) {
		return op, preset, nil
	}
	if err := json.Unmarshal([]byte(item.SalesSpecSnapshotJSON), &preset); err != nil {
		return op, preset, err
	}
	if preset.InputG > 0 {
		for _, step := range operationsFromProcessSnapshot(item.ProcessSnapshotJSON) {
			if step.OperationID > 0 && step.OperationID == preset.OperationID {
				return step, preset, nil
			}
		}
		return op, preset, errors.New("客户烘焙工序与冻结工艺路线不匹配")
	}
	if preset.RequestID <= 0 || item.OutputType != "product" {
		return op, preset, nil
	}
	for _, step := range operationsFromProcessSnapshot(item.ProcessSnapshotJSON) {
		if step.OperationID > 0 && step.Seq >= op.Seq {
			op = step
		}
	}
	if op.OperationID == 0 || productionCapacityUnitKind(item.InventoryUnit) != "count" {
		return op, preset, errors.New("客户包装工序或计件单位与冻结工艺路线不匹配")
	}
	return op, preset, nil
}

func validateProcessingSplit(p roastPreset, outputUnit string, row app.ProductionPlanOperationSplit) error {
	if p.InputG > 0 {
		switch strings.ToLower(strings.TrimSpace(row.BatchSizeUnit)) {
		case "g", "克", "kg", "千克", "公斤":
		default:
			return errors.New("客户烘焙须选择以克或千克计量的整批产能")
		}
		if p.Custom != (row.CustomBatchSizeQty != nil) || (p.Custom && *row.CustomBatchSizeQty != row.BatchSizeQty) {
			return errors.New("请保持客户确认的烘焙档或自定义重量")
		}
		if row.SchedulingMode != "batch" || row.PlannedBatchCount != 1 || row.PlannedQtyG != p.InputG ||
			row.PlannedQty != row.BatchSizeQty || math.Abs(row.BatchSizeQty*productionWeightUnitGrams(row.BatchSizeUnit)-float64(p.InputG)) > 1e-6 {
			return fmt.Errorf("客户烘焙须按确认的 %d g 整批安排 1 批", p.InputG)
		}
		return nil
	}
	unit := strings.ToLower(strings.TrimSpace(row.BatchSizeUnit))
	if row.SchedulingMode != "quantity" || productionCapacityUnitKind(unit) != "count" || (unit != outputUnit && (unit == "袋" || unit == "盒" || unit == "条" || unit == "包")) {
		return fmt.Errorf("代加工须选择按数量安排的 %s 产能", outputUnit)
	}
	if row.PlannedQty <= 0 || row.PlannedQty != math.Trunc(row.PlannedQty) {
		return errors.New("代加工数量必须按整件安排")
	}
	return nil
}

func validateProcessingAllocations(item app.ProductionPlanItem, splits []app.ProductionPlanOperationSplit, complete bool) error {
	op, p, err := confirmedRoastOperation(item)
	if err != nil || op.OperationID == 0 {
		return err
	}
	matches := operationSplitsForSnapshotOperation(op, splits)
	if p.InputG > 0 && len(matches) > 1 {
		return errors.New("客户烘焙须整批安排，不能拆分")
	}
	var assigned float64
	for _, s := range matches {
		if err := validateProcessingSplit(p, item.InventoryUnit, s); err != nil {
			return err
		}
		assigned += s.PlannedQty
	}
	if p.InputG == 0 {
		target := productionPlanItemCountTarget(item)
		if assigned > target || (complete && assigned != target) {
			return fmt.Errorf("工序“%s”须按代加工确认数量 %g 安排", op.Operation, target)
		}
	}
	return nil
}

func validateProcessingStationsTx(ctx context.Context, tx pgx.Tx, schema string, item app.ProductionPlanItem, splits []app.ProductionPlanOperationSplit) error {
	op, p, err := confirmedRoastOperation(item)
	if err != nil || op.OperationID == 0 {
		return err
	}
	for _, s := range operationSplitsForSnapshotOperation(op, splits) {
		// A custom split stores the customer weight rather than the reference
		// preset size. The reference must still be an active whole-gram capacity.
		custom := p.Custom && op.OperationID == p.OperationID && s.CustomBatchSizeQty != nil && s.PlannedQtyG == p.InputG
		var active bool
		err := tx.QueryRow(ctx, fmt.Sprintf(`
 SELECT true FROM %[1]s.manufacturing_workstation_capacities c
 JOIN %[1]s.manufacturing_workstations w ON w.id=c.workstation_id
 JOIN %[1]s.manufacturing_workstation_operations l ON l.workstation_id=w.id
 JOIN %[1]s.manufacturing_operations o ON o.id=l.operation_id
 WHERE c.status='active' AND w.status='active' AND o.status='active'
 AND c.id=$1 AND w.id=$2 AND o.id=$3 AND c.scheduling_mode=$4 AND c.batch_size_unit=$5
 AND (c.scheduling_mode='quantity' OR c.batch_size_qty=$6
      OR ($7::boolean AND c.batch_size_qty>0 AND c.batch_size_qty*$8=trunc(c.batch_size_qty*$8)))
 FOR SHARE OF w,c,l,o`, schema), s.WorkstationCapacityID, s.WorkstationID, op.OperationID, s.SchedulingMode, s.BatchSizeUnit, s.BatchSizeQty, custom, productionWeightUnitGrams(s.BatchSizeUnit)).Scan(&active)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("工位或工序产能已变更，请重新选择")
		}
		if err != nil {
			return err
		}
	}
	return nil
}
