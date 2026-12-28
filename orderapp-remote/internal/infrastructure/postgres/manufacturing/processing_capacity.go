package manufacturing

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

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

// HasProcessingCapacity checks that the final operation can run on an
// enabled piece workstation. Generic piece capacities accept any packaging unit.
func HasProcessingCapacity(ctx context.Context, tx pgx.Tx, schema string, operationID int64, unit string) (bool, error) {
	switch unit {
	case "袋", "包", "条", "盒":
	default:
		return false, nil
	}
	const query = `SELECT EXISTS (
 SELECT 1 FROM %[1]s.manufacturing_workstation_capacities c
 JOIN %[1]s.manufacturing_workstations w ON w.id=c.workstation_id
 JOIN %[1]s.manufacturing_workstation_operations l ON l.workstation_id=w.id
 JOIN %[1]s.manufacturing_operations o ON o.id=l.operation_id
 WHERE o.id=$1 AND o.status='active' AND w.status='active' AND c.status='active'
 AND c.scheduling_mode='quantity'
 AND lower(trim(c.batch_size_unit)) IN ($2,'件','个','unit','units','pcs','pc','piece','pieces'))`
	var available bool
	err := tx.QueryRow(ctx, fmt.Sprintf(query, schema), operationID, unit).Scan(&available)
	return available, err
}
