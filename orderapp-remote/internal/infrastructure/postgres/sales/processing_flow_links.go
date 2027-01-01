package sales

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Use the same ownership proof for display and repricing. A request can have
// several finished products, so the request number alone never defines a flow.
func (r Repository) legacyProcessingFlowTx(ctx context.Context, tx pgx.Tx, customerID, finalID int64) ([]int64, error) {
	flows, err := r.legacyProcessingFlowsTx(ctx, tx, customerID, []int64{finalID})
	if err != nil {
		return nil, err
	}
	if len(flows[finalID]) < 2 {
		return nil, fmt.Errorf("加工流程已变化或无法确认工单归属，请刷新费用列表")
	}
	return flows[finalID], nil
}

func (r Repository) legacyProcessingFlowsTx(ctx context.Context, tx pgx.Tx, customerID int64, finals []int64) (map[int64][]int64, error) {
	if len(finals) == 0 || !relationExistsTx(ctx, tx, r.schema+".processing_job_request_items") {
		return nil, nil
	}
	excludePurchase := ""
	if relationExistsTx(ctx, tx, r.schema+".order_purchase_processing_jobs") {
		excludePurchase = fmt.Sprintf("AND NOT EXISTS (SELECT 1 FROM %s.order_purchase_processing_jobs j WHERE j.work_order_id=w.id)", r.schema)
	}
	// Include all members before testing eligibility. Filtering out a billed
	// or incomplete sibling here would allow an edit of only part of a flow.
	rows, err := tx.Query(ctx, fmt.Sprintf(`WITH finals AS (
 SELECT wo.id final_id,i.id item_id,p.id request_id,
   COALESCE(d.linked_work_order_id,0) demand_work_id,COALESCE(to_jsonb(i)->>'linked_work_order_id','0') item_work_id
 FROM %[1]s.customer_processing_production_demands d
 JOIN %[1]s.processing_job_requests p ON p.id=d.request_id AND p.customer_id=d.customer_id
 JOIN %[1]s.processing_job_request_items i ON i.id=d.request_item_id AND i.request_id=p.id
 JOIN %[1]s.work_orders wo ON `+processingWorkDemandJoin+`
 WHERE d.customer_id=$1 AND wo.customer_id=$1 AND wo.id=ANY($2::bigint[]) AND i.id>0
  AND COALESCE(to_jsonb(p)->>'dynamic_parent_id','0')='0'
  AND COALESCE(to_jsonb(p)->>'replaced_by_request_id','0')='0'
  AND COALESCE(to_jsonb(p)->>'status','')<>'cancelled'
  AND COALESCE(to_jsonb(i)->>'status','')<>'cancelled'
  AND COALESCE(to_jsonb(d)->>'status','')<>'cancelled'
  AND COALESCE(p.pricing_quote->>'dynamic_processing','false')='false'
  AND p.pricing_quote->>'template_version_id' ~ '^[1-9][0-9]*$'
  AND wo.product_id>0
  AND COALESCE(to_jsonb(i)->>'product_id','0') IN ('0',wo.product_id::text)
  AND COALESCE(to_jsonb(i)->>'bom_spec_id','0') IN ('0',wo.bom_spec_id::text)
  AND COALESCE(to_jsonb(i)->>'bom_variant_id','0') IN ('0',wo.bom_variant_id::text)
  AND COALESCE(wo.processing_request_item_id,0) IN (0,i.id)
  AND COALESCE(wo.sales_spec_snapshot_json->>'processing_consumer_request_item_id','0')='0'
  AND COALESCE(to_jsonb(d)->>'product_id','0') IN ('0',wo.product_id::text)
  AND COALESCE(to_jsonb(d)->>'bom_spec_id','0') IN ('0',wo.bom_spec_id::text)
  AND COALESCE(to_jsonb(d)->>'bom_variant_id','0') IN ('0',wo.bom_variant_id::text)
  AND NOT EXISTS (SELECT 1 FROM %[1]s.customer_processing_production_demands other
    WHERE other.id<>d.id AND (other.request_item_id=i.id OR other.linked_work_order_id=wo.id))
 )
 SELECT f.final_id,array_agg(w.id ORDER BY w.id)
 FROM finals f JOIN %[1]s.work_orders w ON w.customer_id=$1 AND (
    w.id=f.final_id OR w.processing_request_item_id=f.item_id
    OR w.sales_spec_snapshot_json->>'processing_request_item_id'=f.item_id::text
    OR w.sales_spec_snapshot_json->>'processing_consumer_request_item_id'=f.item_id::text)
 GROUP BY f.final_id
 HAVING count(*)>1 AND count(*)=count(DISTINCT w.id)
 AND bool_or(f.demand_work_id IN (0,w.id)) AND bool_or(f.item_work_id IN ('0',w.id::text))
 AND bool_and(COALESCE(w.status,'')='completed' AND w.completed_at IS NOT NULL
    AND COALESCE(to_jsonb(w)->>'replan_status','')<>'withdrawn'
    AND COALESCE(to_jsonb(w)->>'replaced_by_plan_id','0')='0'
    AND w.sales_spec_snapshot_json->>'processing_recursive_request_id' IS NULL
    AND COALESCE(w.sales_spec_snapshot_json->>'roast_request_id',f.request_id::text)=f.request_id::text
    AND (w.id=f.final_id OR (COALESCE(w.processing_request_item_id,0)=0
       AND COALESCE(w.sales_spec_snapshot_json->>'processing_request_item_id','0')='0'
       AND COALESCE(w.sales_spec_snapshot_json->>'processing_consumer_request_item_id','')=f.item_id::text))
    AND EXISTS (SELECT 1 FROM %[1]s.job_cards j WHERE j.work_order_id=w.id AND j.status='completed')
    AND NOT EXISTS (SELECT 1 FROM %[1]s.processing_billing_work_orders b WHERE b.work_order_id=w.id AND b.run_kind='standard')
    %[2]s)`, r.schema, excludePurchase), customerID, finals)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	flows := make(map[int64][]int64)
	for rows.Next() {
		var final int64
		var works []int64
		if err := rows.Scan(&final, &works); err != nil {
			return nil, err
		}
		flows[final] = works
	}
	return flows, rows.Err()
}

// The list can include a review row beside a priced row. Never expose a
// partial group to the editor, even if only one operation failed to price.
func assignLegacyProcessingFlows(items []UnbilledProcessingItem, flows map[int64][]int64) {
	if len(flows) == 0 {
		return
	}
	byID := make(map[int64]*UnbilledProcessingItem, len(items))
	for i := range items {
		byID[items[i].WorkOrderID] = &items[i]
	}
nextFlow:
	for final, members := range flows {
		root := byID[final]
		if root == nil || root.OutputDemandID == 0 || root.TemplateID == 0 || root.RequestID == 0 {
			continue
		}
		priced := false
		for _, id := range members {
			w := byID[id]
			if w == nil || w.NeedsReview || w.VersionID == 0 || w.TemplateID != root.TemplateID || w.RequestID != root.RequestID {
				continue nextFlow
			}
			priced = priced || len(w.Lines) > 0
		}
		if priced {
			for _, id := range members {
				byID[id].FlowWorkOrderID = final
			}
		}
	}
}
