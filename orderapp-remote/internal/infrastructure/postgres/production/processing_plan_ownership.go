package production

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

type processingPlanAction int

const (
	claimProcessingLine processingPlanAction = iota
	submitProcessingLines
	detachProcessingLines
)

// Lock the same application lines for plan creation, release and withdrawal.
// Do not rely on back-links alone: an older client may already have overwritten
// the plan ID while leaving an active work order on the previous plan.
func checkProcessingPlanOwnershipTx(ctx context.Context, tx pgx.Tx, schema string, planID int64, planItems []int64, action processingPlanAction) ([]int64, error) {
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT processing_request_item_id
 FROM %s.production_plan_items WHERE production_plan_id=$1 AND processing_request_item_id>0
 AND replan_status<>'withdrawn' AND ($2::bigint[] IS NULL OR id=ANY($2))
 ORDER BY processing_request_item_id`, schema), planID, planItems)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	// Take demand locks first, matching lockStartRefsTx. Keep this separate
	// from the check so a waiter sees the winner's committed plan.
	for _, query := range []string{
		"SELECT request_item_id FROM %s.customer_processing_production_demands WHERE request_item_id=ANY($1) ORDER BY request_item_id FOR UPDATE",
		"SELECT id FROM %s.processing_job_request_items WHERE id=ANY($1) ORDER BY id FOR UPDATE",
		"SELECT request_item_id FROM %s.customer_processing_material_reservations WHERE request_item_id=ANY($1) AND status='reserved' ORDER BY request_item_id FOR UPDATE",
	} {
		if _, err := tx.Exec(ctx, fmt.Sprintf(query, schema), ids); err != nil {
			return nil, err
		}
	}
	states, err := activeProcessingPlanStates(ctx, tx, schema, ids, planID)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if other, ok := states[id]; ok {
			return nil, fmt.Errorf("代加工申请明细 %d 已关联其他生产计划或工单（%s %s），请核对原计划", id, other.ProductionPlanNo, other.WorkOrderNo)
		}
	}
	// Only an unassigned request can be claimed. Recursive production can
	// reserve against a child stage, but never against a different plan.
	var conflict int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`
 WITH expected AS (
  SELECT processing_request_item_id AS request_item,customer_id,
    CASE WHEN $3 THEN 0 ELSE production_plan_id END AS plan_id,
    CASE WHEN $3 THEN 0 ELSE id END AS root_id
  FROM %[1]s.production_plan_items WHERE production_plan_id=$1 AND processing_request_item_id=ANY($2)
    AND replan_status<>'withdrawn'
 )
 SELECT x.request_item FROM expected x
 LEFT JOIN %[1]s.processing_job_request_items i ON i.id=x.request_item
 LEFT JOIN %[1]s.processing_job_requests q ON q.id=i.request_id AND q.customer_id=x.customer_id
 LEFT JOIN %[1]s.customer_processing_production_demands d ON d.request_item_id=x.request_item
 WHERE q.id IS NULL OR d.request_item_id IS NULL OR d.customer_id<>x.customer_id
 OR (i.production_plan_id,i.production_plan_item_id)<>(x.plan_id,x.root_id)
 OR (d.production_plan_id,d.production_plan_item_id)<>(x.plan_id,x.root_id)
 OR i.linked_work_order_id<>d.linked_work_order_id
 OR (i.linked_work_order_id<>0 AND NOT ($4 AND EXISTS(
    SELECT 1 FROM %[1]s.work_orders w WHERE w.id=i.linked_work_order_id AND w.production_plan_id=$1
    AND w.production_plan_item_id=x.root_id AND w.processing_request_item_id=i.id AND w.status='cancelled')))
 OR ($3 AND (i.status NOT IN ('awaiting_schedule','submitted','planned') OR d.status<>'planned'))
 OR EXISTS (
   SELECT 1 FROM %[1]s.customer_processing_material_reservations r
   WHERE r.request_item_id=x.request_item AND r.status='reserved' AND (
     r.customer_id<>x.customer_id OR r.production_plan_id<>x.plan_id OR
     (r.production_plan_item_id<>x.root_id AND ($3 OR NOT EXISTS(
       SELECT 1 FROM %[1]s.production_plan_items stage WHERE stage.id=r.production_plan_item_id AND stage.production_plan_id=$1
        AND stage.processing_request_item_id=0 AND stage.replan_status<>'withdrawn'))) OR
     (r.work_order_id<>0 AND NOT ($4 AND EXISTS(
       SELECT 1 FROM %[1]s.work_orders w WHERE w.id=r.work_order_id AND w.production_plan_id=$1
       AND w.production_plan_item_id=r.production_plan_item_id AND w.status='cancelled')))
   ))
 LIMIT 1`, schema), planID, ids, action == claimProcessingLine, action == detachProcessingLines).Scan(&conflict)
	if err == pgx.ErrNoRows {
		return ids, nil
	}
	if err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("代加工申请明细 %d 的计划、工单或预留归属不一致，请核对原计划", conflict)
}
