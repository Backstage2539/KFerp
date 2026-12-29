package production

import (
	"context"
	"fmt"
)

// A legacy product/warehouse key can match another request that appeared
// after the page loaded. A v2 ID includes the status so compare it with the
// former selectable ID as well. Reject a stale selection as a whole.
func validateProcessingDemandSelection(rows []UnprodNeedRow, selected map[string]bool) error {
	seen := make(map[string]bool)
	for _, row := range rows {
		if row.ProcessingRequestItemID <= 0 {
			continue
		}
		if key := row.SelectionKey; key != "" && selected[key] {
			if seen[key] {
				return fmt.Errorf("同一规格有多条代加工申请，请刷新后按明细选择")
			}
			seen[key] = true
		}
		if row.DemandStatus == "unplanned" {
			continue
		}
		alreadySelected := selected[row.SelectionKey] || selected[productionDemandSelectionID(row)]
		row.DemandStatus = "unplanned"
		if alreadySelected || selected[productionDemandSelectionID(row)] {
			return fmt.Errorf("代加工申请明细 %d 已排产，请刷新后核对原计划 %s", row.ProcessingRequestItemID, row.ProductionPlanNo)
		}
	}
	return nil
}

// Processing requests have a stable line identity even for spec_g=0. Read both
// execution records directly: a newer draft may have replaced the back-link on
// the request while the original work order is still live.
func activeProcessingPlanStates(ctx context.Context, queryer productionDemandQueryer, schema string, requestItemIDs []int64, excludePlanID int64) (map[int64]productionDemandPlanState, error) {
	if len(requestItemIDs) == 0 {
		return nil, nil
	}
	rows, err := queryer.Query(ctx, fmt.Sprintf(`
 WITH items AS (
    SELECT id, processing_request_item_id, production_plan_id, replan_status
    FROM %[1]s.production_plan_items WHERE processing_request_item_id>0 AND processing_request_item_id=ANY($1)
 ), work AS (
    SELECT id, processing_request_item_id, production_plan_id, production_plan_item_id, work_order_no, status
    FROM %[1]s.work_orders WHERE processing_request_item_id>0 AND processing_request_item_id=ANY($1)
 )
 SELECT DISTINCT ON (request_item) COALESCE(i.processing_request_item_id,w.processing_request_item_id) AS request_item,
    COALESCE(p.id,0),COALESCE(p.plan_no,''),COALESCE(p.status,''),
    COALESCE(w.id,0),COALESCE(w.work_order_no,''),COALESCE(w.status,'')
 FROM items i FULL JOIN work w ON w.production_plan_item_id=i.id AND w.processing_request_item_id=i.processing_request_item_id
 LEFT JOIN %[1]s.production_plans p ON p.id=COALESCE(i.production_plan_id,w.production_plan_id)
 WHERE ($2::bigint=0 OR COALESCE(i.production_plan_id,w.production_plan_id)<>$2)
   AND COALESCE(i.replan_status,'active')<>'withdrawn'
   AND COALESCE(p.status,'') NOT IN ('cancelled','stopped')
   AND COALESCE(w.status,'') NOT IN ('cancelled','stopped')
 ORDER BY request_item, w.id DESC NULLS LAST, p.id DESC`, schema), requestItemIDs, excludePlanID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	states := make(map[int64]productionDemandPlanState)
	for rows.Next() {
		var id int64
		var state productionDemandPlanState
		var planStatus, workStatus string
		if err := rows.Scan(&id, &state.ProductionPlanID, &state.ProductionPlanNo, &planStatus, &state.WorkOrderID, &state.WorkOrderNo, &workStatus); err != nil {
			return nil, err
		}
		state.Status = productionDemandStatusFromPlan(planStatus, workStatus)
		if state.Status != "unplanned" {
			states[id] = state
		}
	}
	return states, rows.Err()
}
