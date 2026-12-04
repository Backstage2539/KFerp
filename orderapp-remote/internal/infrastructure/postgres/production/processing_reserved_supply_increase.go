package production

import (
	"context"
	"fmt"
	"math"
	"sort"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/production"
)

// The customer portal took its owner lock and reserved only the incremental
// materials. Reuse those exact sources. A proportional redistribution could
// take another customer's supply or count an already issued batch twice.
func attachIncreasedProcessingSupplyTx(ctx context.Context, tx pgx.Tx, schema string, planID, itemID, workID, requestItem, after int64) error {
	var root app.ProductionPlanItem
	root.ID, root.PlanID, root.ProcessingRequestItemID = itemID, planID, requestItem
	if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT customer_id,order_nos FROM %s.production_plan_items WHERE id=$1", schema), itemID).Scan(&root.CustomerID, &root.OrderNos); err != nil {
		return err
	}
	claims, err := loadProcessingPlanClaimsTx(ctx, tx, schema, []app.ProductionPlanItem{root})
	if err != nil {
		return err
	}
	groups := map[int64][]processingPlanClaim{}
	keys := []int64{}
	for _, c := range claims {
		if c.id <= after {
			continue
		}
		key := int64(0)
		if c.kind == "material" {
			key = c.component
		}
		if _, ok := groups[key]; !ok {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], c)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	for _, key := range keys {
		target, targetWO := itemID, workID
		if key > 0 {
			var g, n int64
			for _, c := range groups[key] {
				g += c.g
				n += c.n
			}
			target, targetWO, err = increaseProcessingIntermediateTx(ctx, tx, schema, root, workID, key, g, n)
			if err != nil {
				return err
			}
			if err = addProcessingDependencyTx(ctx, tx, schema, planID, itemID, workID, target, targetWO, "material", key, 0, 0, g, n); err != nil {
				return err
			}
		}
		for _, c := range groups[key] {
			if c.supplier == 0 {
				continue
			} // exact warehouse and customer are frozen on the physical booking.
			if c.supplierPlan <= 0 {
				return fmt.Errorf("请先排产预约的上游加工单明细 %d", c.supplier)
			}
			if c.customer != root.CustomerID {
				return fmt.Errorf("预约供应的货主不一致")
			}
			var sourcePlanID int64
			var specG int64
			if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT production_plan_id,spec_g FROM %s.production_plan_items WHERE id=$1 AND processing_request_item_id=$2 AND customer_id=$3`, schema), c.supplierPlan, c.supplier, root.CustomerID).Scan(&sourcePlanID, &specG); err != nil {
				return err
			}
			same := sourcePlanID == planID
			if c.supplierWork <= 0 && (!same || workID > 0) {
				return fmt.Errorf("请先发布预约的上游加工单明细 %d", c.supplier)
			}
			if c.supplierWork > 0 {
				var locked int64
				if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT id FROM %s.work_orders WHERE id=$1 AND processing_request_item_id=$2 AND customer_id=$3 AND status IN ('running','released') FOR SHARE`, schema), c.supplierWork, c.supplier, c.customer).Scan(&locked); err != nil {
					return fmt.Errorf("预约的上游工单已变化: %w", err)
				}
			}
			g, n := c.g, c.n
			if c.kind == "material" {
				units := math.Max(0, float64(c.g)/c.factor+float64(c.n)-c.received)
				g, n = canonicalFromManufacturingQty(units, c.unit)
			}
			if g <= 0 && n <= 0 {
				continue
			}
			if err := addProcessingDependencyTx(ctx, tx, schema, planID, target, targetWO, c.supplierPlan, c.supplierWork, "product", c.product, c.spec, specG, g, n); err != nil {
				return err
			}
			if !same {
				status := "proposed"
				if targetWO > 0 {
					status = "reserved"
				}
				if _, err := tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s.production_supply_allocations(production_plan_id,production_plan_item_id,work_order_id,supplier_work_order_id,supplier_plan_item_id,material_id,warehouse,owner_customer_id,required_g,required_units,status,processing_supplier_request_item_id,component_type) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,'product')
    ON CONFLICT(production_plan_item_id,supplier_work_order_id,material_id) DO UPDATE SET required_g=production_supply_allocations.required_g+excluded.required_g,required_units=production_supply_allocations.required_units+excluded.required_units`, schema), planID, target, targetWO, c.supplierWork, c.supplierPlan, c.product, c.warehouse, c.customer, g, n, status, c.supplier); err != nil {
					return err
				}
			}
		}
	}
	items, err := loadProductionPlanItemsTx(ctx, tx, schema, planID)
	if err != nil {
		return err
	}
	return syncProductionPlanComponentSourcesTx(ctx, tx, schema, planID, items)
}

func addProcessingDependencyTx(ctx context.Context, tx pgx.Tx, schema string, plan, item, work, supplierPlanItem, supplierWork int64, kind string, component, spec, specG, g, n int64) error {
	if err := insertProductionPlanItemDependencyTx(ctx, tx, schema, plan, item, supplierPlanItem, kind, component, spec, 0, specG, g, n); err != nil {
		return err
	}
	if work == 0 {
		return nil
	}
	if supplierWork == 0 {
		return fmt.Errorf("请先发布上游加工工单")
	}
	_, err := tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.work_order_dependencies(work_order_id,depends_on_work_order_id,material_id,component_type,component_id,component_bom_spec_id,component_spec_g,required_g,required_units)
 VALUES($1,$2,CASE WHEN $3='material' THEN $4::bigint ELSE 0 END,$3,$4,$5,$6,$7,$8)
 ON CONFLICT(work_order_id,depends_on_work_order_id,component_type,component_id,component_bom_spec_id,component_spec_g) DO UPDATE SET required_g=work_order_dependencies.required_g+excluded.required_g,required_units=work_order_dependencies.required_units+excluded.required_units`, schema), work, supplierWork, kind, component, spec, specG, g, n)
	return err
}

func increaseProcessingIntermediateTx(ctx context.Context, tx pgx.Tx, schema string, root app.ProductionPlanItem, consumerWork, material, g, n int64) (int64, int64, error) {
	scope := fmt.Sprintf("material:%d::processing:%d:material:%d", material, root.ProcessingRequestItemID, material)
	var item, work, oldG, oldN int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT i.id,COALESCE(w.id,0),i.planned_output_g,CASE WHEN i.output_unit IN ('kg','g') THEN 0 ELSE floor(i.output_qty)::bigint END FROM %[1]s.production_plan_items i LEFT JOIN %[1]s.work_orders w ON w.production_plan_item_id=i.id WHERE i.production_plan_id=$1 AND i.sales_spec_snapshot_json->>'processing_graph_key'=$2 AND i.customer_id=$3 FOR UPDATE OF i`, schema), root.PlanID, scope, root.CustomerID).Scan(&item, &work, &oldG, &oldN)
	if err == nil {
		before, delta := oldG, g
		if before <= 0 {
			before, delta = oldN, n
		}
		if before <= 0 || delta <= 0 {
			return 0, 0, fmt.Errorf("研磨工单的数量单位无法核对")
		}
		if err = IncreaseProcessingWorkOrderPlanTx(ctx, tx, schema, item, work, 0, float64(before), float64(before+delta)); err != nil {
			return 0, 0, err
		}
		return item, work, nil
	}
	if err != pgx.ErrNoRows {
		return 0, 0, err
	}
	bases, _, _, err := loadDefaultManufacturingOutputBOMsForPlanningTx(ctx, tx, schema, []materialConsumptionNeed{{MaterialID: material, DeductG: g, DeductUnits: n}})
	if err != nil {
		return 0, 0, err
	}
	basis, ok := bases[manufacturingItemIdentityKey("material", material, 0)]
	if !ok {
		return 0, 0, fmt.Errorf("预约的中间产品缺少可用制造配方")
	}
	child, err := insertManufacturingOutputProductionPlanItemTx(ctx, tx, schema, root.PlanID, basis, manufacturingQtyFromCanonical(g, n, basis.InventoryUnit), []app.ProductionPlanItem{root})
	if err != nil {
		return 0, 0, err
	}
	child.CustomerID = root.CustomerID
	if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_plan_items SET customer_id=$2,sales_spec_snapshot_json=sales_spec_snapshot_json||jsonb_build_object('processing_graph_key',$3::text,'processing_consumer_request_item_id',$4::bigint) WHERE id=$1`, schema), child.ID, root.CustomerID, scope, root.ProcessingRequestItemID); err != nil {
		return 0, 0, err
	}
	if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT sales_spec_snapshot_json::text FROM %s.production_plan_items WHERE id=$1", schema), child.ID).Scan(&child.SalesSpecSnapshotJSON); err != nil {
		return 0, 0, err
	}
	if consumerWork > 0 {
		wo, _, err := createReleasedWorkOrderForPlanItemTx(ctx, tx, schema, child, "", nil)
		if err != nil {
			return 0, 0, err
		}
		work = wo.ID
	}
	return child.ID, work, nil
}
