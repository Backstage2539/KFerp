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
	InputG      int64   `json:"roast_input_g"`
	OperationID int64   `json:"roast_operation_id"`
	PresetG     []int64 `json:"roast_preset_g,omitempty"`
	CustomG     int64   `json:"roast_custom_g,omitempty"`
}

func processingRoastPreset(item app.ProductionPlanItem) roastPreset {
	var p roastPreset
	if strings.Contains(item.SalesSpecSnapshotJSON, "roast_input_g") {
		_ = json.Unmarshal([]byte(item.SalesSpecSnapshotJSON), &p)
	}
	return p
}

// A single legacy preset has only roast_input_g. New requests specify one
// card per selected preset and at most one additional custom card. The custom
// card may weigh the same as a preset without being interchangeable with it.
func (p roastPreset) validateBatches(rows []app.ProductionPlanOperationSplit, complete bool) error {
	if len(p.PresetG) == 0 && p.CustomG == 0 {
		p.PresetG = []int64{p.InputG}
	}
	invalid := errors.New("客户烘焙的各批重量与确认总量不符，请核对工单")
	if p.CustomG < 0 || p.CustomG > p.InputG {
		return invalid
	}
	remaining := p.InputG - p.CustomG
	presets := make(map[int64]bool, len(p.PresetG))
	for _, g := range p.PresetG {
		if g <= 0 || g > remaining || presets[g] {
			return invalid
		}
		presets[g] = true
		remaining -= g
	}
	if remaining != 0 {
		return invalid
	}

	for _, row := range rows {
		unit := strings.ToLower(strings.TrimSpace(row.BatchSizeUnit))
		switch unit {
		case "kg", "千克", "公斤", "g", "克":
		default:
			return errors.New("客户烘焙须选择以克或千克计量的整批产能")
		}
		g := row.PlannedQtyG
		if row.SchedulingMode != "batch" || row.PlannedBatchCount != 1 || row.PlannedQty != row.BatchSizeQty || g <= 0 || math.Abs(row.BatchSizeQty*productionWeightUnitGrams(unit)-float64(g)) > 1e-6 {
			return errors.New("客户烘焙须按每个确认的重量各安排一批")
		}
		if row.CustomBatchSizeQty != nil {
			if p.CustomG != g || *row.CustomBatchSizeQty != row.BatchSizeQty {
				return errors.New("自定义烘焙数量与客户确认的批次不符")
			}
			p.CustomG = 0
		} else {
			if !presets[g] {
				return fmt.Errorf("客户未选择 %d g 烘焙档或该档已安排", g)
			}
			delete(presets, g)
		}
	}
	if complete && (len(presets) > 0 || p.CustomG > 0) {
		return errors.New("请补齐客户确认的所有烘焙批次")
	}
	return nil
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

// A confirmed customer request fixes the piece target and each roast batch. Flexible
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
		if roast {
			if err := p.validateBatches(matches, complete); err != nil {
				return err
			}
			continue
		}
		var assigned float64
		for _, s := range matches {
			s.OperationID = op.OperationID
			if err := validateProcessingSplit(item, s); err != nil {
				return err
			}
			assigned += s.PlannedQty
		}
		target := productionPlanItemCountTarget(item)
		if assigned > target || (complete && assigned != target) {
			return fmt.Errorf("工序“%s”须按代加工确认数量 %g 安排", op.Operation, target)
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
			// Saving a custom batch stores the actual batch size on the split.
			// Its base capacity still has to be an enabled, whole-gram roast preset.
			custom := op.OperationID == p.OperationID && p.CustomG > 0 && s.CustomBatchSizeQty != nil && s.PlannedQtyG == p.CustomG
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
