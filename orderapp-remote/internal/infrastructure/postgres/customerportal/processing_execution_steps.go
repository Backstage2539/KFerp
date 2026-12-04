package customerportal

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"strings"

	app "orderapp/internal/application/customerportal"
)

// Use exactly the quantities and units reported on the customer operations ledger.
// Only fetch job cards when displaying one authorized request.
func (r Repository) LoadProcessingExecutionSteps(ctx context.Context, request *app.ProcessingRequest) error {
	items := map[int64]*app.ProcessingRequestItem{}
	for i := range request.Items {
		item := &request.Items[i]
		if item.ProductionPlanItemID > 0 || item.LinkedWorkOrderID > 0 {
			items[item.ID] = item
		}
	}
	if len(items) == 0 {
		return nil
	}
	source := strings.ReplaceAll(processingOperationsSQL(true), "@.", r.schema+".")
	rows, err := r.pool.Query(ctx, `SELECT request_item_id,work_order_id,work_order_no,sequence_no,operation,status,
  (cells->>9)::float8,COALESCE(cells->>10,''),(cells->>11)::float8,COALESCE(cells->>12,'')
  FROM (`+source+`) cards ORDER BY request_item_id,final_order,work_order_id,sequence_no,id`, request.CustomerID, request.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var step app.ProcessingExecutionStep
		if err = rows.Scan(&id, &step.WorkOrderID, &step.WorkOrderNo, &step.Sequence, &step.Operation, &step.Status, &step.ActualInputQty, &step.InputUnit, &step.ActualOutputQty, &step.OutputUnit); err != nil {
			return err
		}
		if item := items[id]; item != nil {
			item.ProductionSteps = append(item.ProductionSteps, step)
		}
	}
	return rows.Err()
}

func (r Repository) ProcessingRequestIDByWorkOrder(ctx context.Context, customerID, workID int64) (int64, error) {
	var id int64
	query := strings.ReplaceAll(`SELECT r.id FROM @.work_orders w
 JOIN @.processing_job_request_items i ON i.linked_work_order_id=w.id OR i.id=w.processing_request_item_id OR i.id::text=w.sales_spec_snapshot_json->>'processing_consumer_request_item_id'
 JOIN @.processing_job_requests r ON r.id=i.request_id AND r.customer_id=$1
 WHERE w.id=$2 AND w.customer_id=$1`, "@.", r.schema+".")
	err := r.pool.QueryRow(ctx, query, customerID, workID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return id, err
}
