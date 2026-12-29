package customerstock

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

var ErrProcessingPlanReservationConflict = errors.New("该物料的代加工预留与当前计划或工单不一致，请核对原计划后再调拨")

// The same request can appear in an old work order and a duplicate draft.
// Check the work order independently because the draft may have overwritten
// both plan columns on the reservation. Scope this to the affected component.
func ProcessingReservationConflictTx(ctx context.Context, tx pgx.Tx, schema string, planID, requestItemID int64, kind string, componentID, specID int64) (bool, error) {
	if requestItemID <= 0 || planID <= 0 {
		return false, nil
	}
	if kind == "product" {
		kind = "finished_product"
	}
	var exists bool
	if err := tx.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", schema+".customer_processing_material_reservations").Scan(&exists); err != nil || !exists {
		return false, err
	}
	var conflict bool
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS (
 SELECT 1 FROM %[1]s.customer_processing_material_reservations r
 WHERE r.request_item_id=$1 AND r.status='reserved' AND r.component_type=$2
 AND CASE WHEN $2='finished_product' THEN COALESCE(NULLIF(r.component_product_id,0),r.material_id) ELSE r.material_id END=$3
 AND COALESCE((to_jsonb(r)->>'component_bom_spec_id')::bigint,0)=$4
 AND (
   COALESCE((to_jsonb(r)->>'production_plan_id')::bigint,0) NOT IN (0,$5)
   OR ((to_jsonb(r)->>'production_plan_item_id')::bigint>0 AND NOT EXISTS (
     SELECT 1 FROM %[1]s.production_plan_items p WHERE p.id=(to_jsonb(r)->>'production_plan_item_id')::bigint AND p.production_plan_id=$5))
   OR (r.work_order_id>0 AND NOT EXISTS (
     SELECT 1 FROM %[1]s.work_orders w JOIN %[1]s.production_plan_items p ON p.id=w.production_plan_item_id
     WHERE w.id=r.work_order_id AND p.production_plan_id=$5 AND COALESCE((to_jsonb(w)->>'production_plan_id')::bigint,$5)=$5))
 ))`, schema), requestItemID, kind, componentID, specID, planID).Scan(&conflict)
	return conflict, err
}
