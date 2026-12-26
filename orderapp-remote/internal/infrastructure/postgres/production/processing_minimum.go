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
	InputG      int64 `json:"roast_input_g"`
	OperationID int64 `json:"roast_operation_id"`
	Custom      bool  `json:"roast_custom,omitempty"`
}

func processingRoastPreset(item app.ProductionPlanItem) roastPreset {
	var p roastPreset
	if strings.Contains(item.SalesSpecSnapshotJSON, "roast_input_g") {
		_ = json.Unmarshal([]byte(item.SalesSpecSnapshotJSON), &p)
	}
	return p
}

func processingOperation(item app.ProductionPlanItem, operationID int64) bool {
	for _, r := range item.ProcessingMinimums {
		if r.OperationID == operationID {
			return true
		}
	}
	return false
}

func validateProcessingSplit(item app.ProductionPlanItem, row app.ProductionPlanOperationSplit) error {
	p := processingRoastPreset(item)
	if p.InputG > 0 && p.OperationID == row.OperationID {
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
	}
	if !processingOperation(item, row.OperationID) {
		return nil
	}
	for _, r := range item.ProcessingMinimums {
		if r.OperationID != row.OperationID || r.WorkstationID != row.WorkstationID {
			continue
		}
		unit := strings.ToLower(strings.TrimSpace(row.BatchSizeUnit))
		if row.SchedulingMode != "quantity" || productionCapacityUnitKind(unit) != "count" || (unit != r.Unit && (unit == "袋" || unit == "盒" || unit == "条" || unit == "包")) {
			return fmt.Errorf("代加工须选择按数量安排的 %s 产能", r.Unit)
		}
		if row.PlannedQty < float64(r.MinimumQty) || row.PlannedQty != math.Trunc(row.PlannedQty) {
			return fmt.Errorf("工位“%s”每次最低生产量为 %d %s，请整件安排", row.Workstation, r.MinimumQty, r.Unit)
		}
		return nil
	}
	return fmt.Errorf("该工位不适用于本次代加工规格，请重新选择")
}

// A confirmed customer request fixes the piece target and roast quantity. Flexible
// over/under-allocation remains available for ordinary production tasks.
func validateProcessingAllocations(item app.ProductionPlanItem, splits []app.ProductionPlanOperationSplit, complete bool) error {
	p := processingRoastPreset(item)
	if len(item.ProcessingMinimums) == 0 && p.InputG == 0 {
		return nil
	}
	seen := map[int64]bool{}
	for _, op := range operationsFromProcessSnapshot(item.ProcessSnapshotJSON) {
		roast := p.InputG > 0 && p.OperationID == op.OperationID
		if !roast && !processingOperation(item, op.OperationID) {
			continue
		}
		seen[op.OperationID] = true
		matches := operationSplitsForSnapshotOperation(op, splits)
		if roast && len(matches) > 1 {
			return fmt.Errorf("客户烘焙须整批安排，不能拆分")
		}
		var assigned float64
		for _, s := range matches {
			s.OperationID = op.OperationID
			if err := validateProcessingSplit(item, s); err != nil {
				return err
			}
			assigned += s.PlannedQty
		}
		if !roast {
			target := productionPlanItemCountTarget(item)
			if assigned > target || (complete && assigned != target) {
				return fmt.Errorf("工序“%s”须按代加工确认数量 %g 安排", op.Operation, target)
			}
		}
	}
	if p.InputG > 0 && !seen[p.OperationID] {
		return fmt.Errorf("客户烘焙工序与冻结工艺路线不匹配")
	}
	for _, r := range item.ProcessingMinimums {
		if !seen[r.OperationID] {
			return fmt.Errorf("最低生产量工序与冻结工艺路线不匹配")
		}
	}
	return nil
}

// Only availability is live. Never reprice a frozen job with a new minimum.
func validateProcessingStationsTx(ctx context.Context, tx pgx.Tx, schema string, item app.ProductionPlanItem, splits []app.ProductionPlanOperationSplit) error {
	p := processingRoastPreset(item)
	if len(item.ProcessingMinimums) == 0 && p.InputG == 0 {
		return nil
	}
	for _, op := range operationsFromProcessSnapshot(item.ProcessSnapshotJSON) {
		if !processingOperation(item, op.OperationID) && !(p.InputG > 0 && p.OperationID == op.OperationID) {
			continue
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
	}
	return nil
}
