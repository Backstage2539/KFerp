package production

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/production"
)

type replenishmentProductInput struct {
	ProductID         int64  `json:"product_id"`
	SpecID            int64  `json:"bom_spec_id"`
	VariantID         int64  `json:"bom_variant_id"`
	OwnerID           int64  `json:"customer_id"`
	Warehouse         string `json:"warehouse"`
	SupplierWarehouse string `json:"supplier_warehouse,omitempty"`
	SupplierPlan      int64  `json:"supplier_plan_id,omitempty"`
	SupplierItem      int64  `json:"supplier_plan_item_id,omitempty"`
}

func replenishmentProductInputs(item app.ProductionPlanItem) map[string]replenishmentProductInput {
	var snapshot struct {
		Inputs map[string]replenishmentProductInput `json:"replenishment_product_inputs"`
	}
	_ = json.Unmarshal([]byte(item.SalesSpecSnapshotJSON), &snapshot)
	return snapshot.Inputs
}

// The original material work order may have consumed a customer-owned product in shared WIP.
// Keep its exact source and any producing task when calculating the supplementary draft.
func freezeReplenishmentProductInputsTx(ctx context.Context, tx pgx.Tx, schema string, source linkedReplenishmentSource, root *app.ProductionPlanItem) error {
	if source.OwnerID <= 0 {
		return nil
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT DISTINCT w.customer_id,COALESCE(d.depends_on_work_order_id,0),r.component_id,r.component_bom_spec_id,r.component_bom_variant_id,r.source_owner_customer_id,r.source_warehouse,
 COALESCE(s.production_plan_id,0),COALESCE(s.production_plan_item_id,0),COALESCE(s.target_warehouse,'')
 FROM %[1]s.work_order_material_reservations r JOIN %[1]s.work_orders w ON w.id=r.work_order_id
 LEFT JOIN %[1]s.work_order_dependencies d ON d.work_order_id=w.id AND d.component_type IN ('product','finished_product') AND d.component_id=r.component_id AND d.component_bom_spec_id=r.component_bom_spec_id AND d.component_bom_variant_id=r.component_bom_variant_id
 LEFT JOIN %[1]s.work_orders s ON s.id=d.depends_on_work_order_id AND s.customer_id=r.source_owner_customer_id AND COALESCE(NULLIF(s.output_product_id,0),(to_jsonb(s)->>'product_id')::bigint)=r.component_id AND s.bom_spec_id=r.component_bom_spec_id AND s.bom_variant_id=r.component_bom_variant_id
 WHERE w.id=$1 AND r.component_type IN ('product','finished_product')`, schema), source.ID)
	if err != nil {
		return err
	}
	inputs := map[string]replenishmentProductInput{}
	for rows.Next() {
		var v replenishmentProductInput
		var workOwner, upstream int64
		if err = rows.Scan(&workOwner, &upstream, &v.ProductID, &v.SpecID, &v.VariantID, &v.OwnerID, &v.Warehouse, &v.SupplierPlan, &v.SupplierItem, &v.SupplierWarehouse); err != nil {
			rows.Close()
			return err
		}
		key := manufacturingItemIdentityKey("product", v.ProductID, v.SpecID)
		if (workOwner > 0 && workOwner != source.OwnerID) || (v.OwnerID > 0 && v.OwnerID != source.OwnerID) || (upstream > 0 && v.SupplierItem <= 0) || v.Warehouse == "" {
			rows.Close()
			return fmt.Errorf("原工单半成品的货主或来源仓不匹配")
		}
		if prior, ok := inputs[key]; ok && prior != v {
			rows.Close()
			return fmt.Errorf("原工单的半成品存在多个来源，请核对后补产")
		}
		inputs[key] = v
	}
	err = rows.Err()
	rows.Close()
	if err != nil || len(inputs) == 0 {
		return err
	}
	raw, err := json.Marshal(inputs)
	if err != nil {
		return err
	}
	return tx.QueryRow(ctx, fmt.Sprintf(`UPDATE %s.production_plan_items SET sales_spec_snapshot_json=COALESCE(sales_spec_snapshot_json,'{}'::jsonb)||jsonb_build_object('replenishment_product_inputs',$2::jsonb) WHERE id=$1 RETURNING sales_spec_snapshot_json::text`, schema), root.ID, raw).Scan(&root.SalesSpecSnapshotJSON)
}
