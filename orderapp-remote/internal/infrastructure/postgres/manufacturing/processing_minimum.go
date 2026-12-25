package manufacturing

import (
	"context"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/manufacturing"
)

type ProcessingSpec = app.ProcessingSpec
type ProcessingMinimum = app.ProcessingMinimum

// Only enabled persistent batch presets on the requested operation can be sold as roast sizes.
func RoastCapacityGrams(ctx context.Context, tx pgx.Tx, schema string, operationID int64) ([]int64, error) {
	const query = `WITH preset AS (
 SELECT c.batch_size_qty*(CASE lower(trim(c.batch_size_unit)) WHEN 'kg' THEN 1000 WHEN '公斤' THEN 1000 WHEN '千克' THEN 1000 WHEN 'g' THEN 1 WHEN '克' THEN 1 ELSE 0 END) AS grams
 FROM %[1]s.manufacturing_workstation_capacities c
 JOIN %[1]s.manufacturing_workstations w ON w.id=c.workstation_id
 JOIN %[1]s.manufacturing_workstation_operations l ON l.workstation_id=w.id
 JOIN %[1]s.manufacturing_operations o ON o.id=l.operation_id
 WHERE o.id=$1 AND o.status='active' AND c.status='active' AND w.status='active' AND c.scheduling_mode='batch')
 SELECT DISTINCT grams::bigint FROM preset WHERE grams>0 AND grams=trunc(grams) ORDER BY 1`
	rows, err := tx.Query(ctx, fmt.Sprintf(query, schema), operationID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// An empty result means no configured station may accept the requested specification.
// Keep every eligible machine's threshold for the frozen processing request and its plan.
func ProcessingMinimums(ctx context.Context, tx pgx.Tx, schema string, operationID int64, spec ProcessingSpec) ([]ProcessingMinimum, error) {
	if !spec.Valid() {
		return nil, fmt.Errorf("缺少有效的加工规格或生产单位")
	}
	const query = `SELECT w.id,w.minimum_rules FROM %[1]s.manufacturing_workstations w
 JOIN %[1]s.manufacturing_workstation_operations l ON l.workstation_id=w.id
 JOIN %[1]s.manufacturing_operations o ON o.id=l.operation_id
 WHERE w.status='active' AND o.status='active' AND o.id=$1 AND EXISTS(
 SELECT 1 FROM %[1]s.manufacturing_workstation_capacities c
 WHERE c.workstation_id=w.id AND c.status='active' AND c.scheduling_mode='quantity'
 AND lower(trim(c.batch_size_unit)) IN ($2,'件','个','unit','units','pcs','pc','piece','pieces'))
 ORDER BY w.id`
	rows, err := tx.Query(ctx, fmt.Sprintf(query, schema), operationID, spec.Unit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProcessingMinimum{}
	for rows.Next() {
		var id int64
		var rules []app.MinimumRule
		if err := rows.Scan(&id, &rules); err != nil {
			return nil, err
		}
		if n := app.ResolveMinimum(rules, operationID, spec); n > 0 {
			out = append(out, ProcessingMinimum{WorkstationID: id, OperationID: operationID, MinimumQty: n, Unit: spec.Unit})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].MinimumQty < out[j].MinimumQty })
	return out, rows.Err()
}

// FreezePlanMinimums is called in the same transaction that creates each piece task.
func FreezePlanMinimums(ctx context.Context, tx pgx.Tx, schema string, planItemID int64, rules []ProcessingMinimum) error {
	if len(rules) == 0 {
		return fmt.Errorf("代加工计划缺少工位最低生产量快照")
	}
	for _, r := range rules {
		if r.OperationID <= 0 || r.WorkstationID <= 0 || r.MinimumQty <= 0 {
			return fmt.Errorf("代加工计划工位最低生产量快照无效")
		}
	}
	tag, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_plan_items SET processing_minimums_json=$2::jsonb WHERE id=$1 AND (processing_minimums_json='[]'::jsonb OR processing_minimums_json=$2::jsonb)`, schema), planItemID, rules)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("生产计划行不存在或工位最低生产量快照冲突")
	}
	return nil
}
