package customerportal

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"math"
	app "orderapp/internal/application/customerportal"
	infra "orderapp/internal/infrastructure/postgres"
	prod "orderapp/internal/infrastructure/postgres/production"
)

func (r Repository) IncreaseProcessingRequest(ctx context.Context, cmd app.ProcessingIncreaseCommand) (app.ProcessingRequest, error) {
	var empty app.ProcessingRequest
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, fmt.Sprintf("mini-direct-ship:%d", cmd.CustomerID)); err != nil {
		return empty, err
	}
	var isRoast, pairedProduction bool
	var workID int64
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT i.linked_work_order_id, r.roast_plan IS NOT NULL OR to_jsonb(r)->>'dynamic_plan' IS NOT NULL,
 EXISTS(SELECT 1 FROM %[1]s.production_plans p WHERE p.id=i.production_plan_id AND p.source_type='customer_processing') FROM %[1]s.processing_job_request_items i JOIN %[1]s.processing_job_requests r ON r.id=i.request_id AND r.customer_id=$1 WHERE r.id=$2 AND i.id=$3`, r.schema), cmd.CustomerID, cmd.RequestID, cmd.ItemID).Scan(&workID, &isRoast, &pairedProduction); err != nil {
		if err == pgx.ErrNoRows {
			return empty, fmt.Errorf("找不到这张客户工单")
		}
		return empty, err
	}
	// The original quantity binds both the downstream order and the source
	// lots of the preceding operation. A downstream-only edit would split them.
	if pairedProduction {
		return empty, app.ProcessingQuantityError("已联动安排前道加工，请为新增数量另提工单")
	}
	if isRoast {
		return empty, app.ProcessingQuantityError("不能单独增加此订单的数量，请按整单调整或另行下单")
	}
	if workID > 0 {
		if err = prod.LockProcessingWorkOrderTx(ctx, tx, r.schema, workID); err != nil {
			return empty, err
		}
	}
	var previousOld, previousNew float64
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT old_qty,new_qty FROM %s.customer_processing_increases WHERE customer_id=$1 AND item_id=$2 AND request_key=$3`, r.schema), cmd.CustomerID, cmd.ItemID, cmd.IdempotencyKey).Scan(&previousOld, &previousNew)
	if err == nil {
		if previousOld != cmd.ExpectedQty || previousNew != cmd.Qty {
			return empty, app.ErrProcessingRequestIdempotency
		}
		if err = tx.Commit(ctx); err != nil {
			return empty, err
		}
		return r.GetProcessingRequest(ctx, cmd.CustomerID, cmd.RequestID)
	}
	if err != pgx.ErrNoRows {
		return empty, err
	}
	var started bool
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %[1]s.job_cards WHERE work_order_id=$1 AND (started_at IS NOT NULL OR status IN ('running','paused','completed')))`, r.schema), workID).Scan(&started); err != nil {
		return empty, err
	}
	if started {
		return empty, fmt.Errorf("工序已经开始，工单已锁定")
	}
	// Lock all lines because the frozen quote covers every line in this request.
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT i.id,i.line_no,i.product_id,i.bom_spec_id,i.bom_variant_id,i.spec_g,i.target_qty,i.need_g,i.inventory_unit,i.product_name,i.target_warehouse,i.bom_version_id,i.material_snapshot_json,i.operation_selection,i.production_plan_item_id,i.linked_work_order_id,i.status
 FROM %[1]s.processing_job_request_items i JOIN %[1]s.processing_job_requests r ON r.id=i.request_id AND r.customer_id=$1 WHERE i.request_id=$2 ORDER BY i.line_no FOR UPDATE OF i,r`, r.schema), cmd.CustomerID, cmd.RequestID)
	if err != nil {
		return empty, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (app.ProcessingRequestItem, error) {
		var v app.ProcessingRequestItem
		var snap []byte
		e := row.Scan(&v.ID, &v.LineNo, &v.ProductID, &v.BomSpecID, &v.BomVariantID, &v.SpecG, &v.Qty, &v.NeedG, &v.InventoryUnit, &v.ProductName, &v.TargetWarehouse, &v.BomVersionID, &snap, &v.Operations, &v.ProductionPlanItemID, &v.LinkedWorkOrderID, &v.Status)
		v.MaterialSnapshot = string(snap)
		for _, op := range v.Operations {
			v.OperationStepIDs = append(v.OperationStepIDs, op.StepID)
		}
		return v, e
	})
	if err != nil {
		return empty, err
	}
	prepared := preparedProcessingRequest{Identities: map[int]portalProcessingOutputIdentity{}, SourcesByKey: map[string][]processingAvailabilitySource{}}
	var target app.ProcessingRequestItem
	var added prod.CustomerProcessingResolvedItem
	for _, v := range items {
		oldQty := v.Qty
		if v.ID == cmd.ItemID {
			if v.LinkedWorkOrderID != workID {
				return empty, fmt.Errorf("工单排产已变化，请刷新")
			}
			if oldQty != cmd.ExpectedQty || cmd.Qty <= v.Qty {
				return empty, fmt.Errorf("工单数量已变化，请重新核对")
			}
			if v.Status == "cancelled" || v.Status == "completed" {
				return empty, fmt.Errorf("工单已结束")
			}
			if err := validateProcessingQuantity(cmd.Qty, v.InventoryUnit); err != nil {
				return empty, err
			}
			v.Qty = cmd.Qty
			v.NeedG = int64(math.Ceil(float64(v.NeedG)*float64(v.Qty)/float64(oldQty) - 1e-8))
			target = v
		}
		full := prod.CustomerProcessingResolvedItem{ProductID: v.ProductID, LineNo: v.LineNo, Qty: v.Qty, NeedG: v.NeedG}
		var snapshot []portalProcessingMaterialSnapshotRow
		if err = json.Unmarshal([]byte(v.MaterialSnapshot), &snapshot); err != nil || len(snapshot) == 0 {
			return empty, fmt.Errorf("历史工单缺少可核对的配方快照")
		}
		for _, line := range snapshot {
			if line.WorkOrderMeasure != nil {
				prepared.TypeMeasure = line.WorkOrderMeasure
			}
			if v.ID == cmd.ItemID && line.ComponentBomSpecID > 0 && line.ComponentBomVariantID == 0 {
				// Older application snapshots omitted the component variant. Recover it only
				// from the reservation, physical batch or supplier order on this exact line.
				e := tx.QueryRow(ctx, fmt.Sprintf(`SELECT CASE WHEN min(variant)=max(variant) THEN min(variant) ELSE 0 END FROM (
				 SELECT COALESCE(NULLIF(r.bom_variant_id,0),b.bom_variant_id) AS variant FROM %[1]s.customer_processing_material_reservations r
				 LEFT JOIN %[1]s.stock_batches b ON b.id=r.finished_stock_batch_id AND b.item_id=$2 AND b.bom_spec_id=$3 AND b.owner_customer_id=r.source_customer_id
				 WHERE r.request_item_id=$1 AND r.component_product_id=$2 AND r.component_bom_spec_id=$3
				 UNION ALL SELECT i.bom_variant_id FROM %[1]s.customer_processing_supply_reservations s
				 JOIN %[1]s.processing_job_request_items i ON i.id=s.supplier_request_item_id AND i.product_id=$2 AND i.bom_spec_id=$3
				 WHERE s.consumer_request_item_id=$1 AND s.component_type='finished_product' AND s.component_id=$2 AND s.component_bom_spec_id=$3
				) frozen WHERE variant>0`, r.schema), v.ID, line.ComponentProductID, line.ComponentBomSpecID).Scan(&line.ComponentBomVariantID)
				if e != nil {
					return empty, e
				}
				if line.ComponentBomVariantID <= 0 {
					return empty, fmt.Errorf("历史工单缺少半成品组件的冻结版本")
				}
			}
			g, n, e := portalProcessingFixedMaterialNeed(line, v.Qty)
			if e != nil {
				return empty, e
			}
			need := prod.CustomerProcessingNeed{MaterialID: line.MaterialID, MaterialName: line.MaterialName, Unit: line.Unit, ComponentType: firstNonEmpty(line.ComponentType, "material"), ComponentProductID: line.ComponentProductID, ComponentBOMSpecID: line.ComponentBomSpecID, ComponentBOMVariantID: line.ComponentBomVariantID, ComponentSpecG: line.ComponentSpecG, RequiredG: g, RequiredUnits: n}
			full.Materials = append(full.Materials, need)
			if v.ID == cmd.ItemID {
				oldG, oldN, e := portalProcessingFixedMaterialNeed(line, oldQty)
				if e != nil {
					return empty, e
				}
				need.RequiredG -= oldG
				need.RequiredUnits -= oldN
				added.Materials = append(added.Materials, need)
				key := processingComponentKey(need.ComponentType, need.MaterialID, need.ComponentSpecG, need.ComponentBOMSpecID)
				if _, ok := prepared.SourcesByKey[key]; !ok {
					var sources []processingAvailabilitySource
					if line.StockSource != nil {
						sources, _, e = r.processingStockSupplyTx(ctx, tx, cmd.CustomerID, need, processingStockBinding{Source: *line.StockSource, Grounded: line.StockGrounded}, true)
					} else if line.OwnerType != "" {
						sources, _, e = r.processingOwnerScopedSupplyTx(ctx, tx, cmd.CustomerID, need.MaterialID, need.ComponentType, need.ComponentBOMSpecID, need.ComponentSpecG, true, line.OwnerType)
					} else if len(v.Operations) > 0 || need.ComponentBOMSpecID > 0 {
						sources, _, e = r.processingScopedSupplyTx(ctx, tx, cmd.CustomerID, need.MaterialID, need.ComponentType, need.ComponentBOMSpecID, need.ComponentSpecG, true)
					} else {
						sources, _, e = r.processingAvailabilityTx(ctx, tx, cmd.CustomerID, need.MaterialID, need.ComponentType, need.ComponentSpecG, true)
					}
					if e != nil {
						return empty, e
					}
					prepared.SourcesByKey[key] = sources
				}
			}
		}
		v.Materials, err = privateMaterialDetails(v.MaterialSnapshot, v.Qty)
		if err != nil {
			return empty, err
		}
		prepared.PrivateProduct = prepared.PrivateProduct || len(v.Materials) > 0
		prepared.Preview.Materials = append(prepared.Preview.Materials, v.Materials...)
		prepared.Preview.Items = append(prepared.Preview.Items, v)
		prepared.Resolved = append(prepared.Resolved, full)
		var outputGrams float64
		if len(snapshot) > 0 {
			outputGrams = snapshot[0].OutputGrams
		}
		prepared.Identities[v.LineNo] = portalProcessingOutputIdentity{OutputGrams: outputGrams, ProductID: v.ProductID, BomSpecID: v.BomSpecID, BomVariantID: v.BomVariantID, InventoryUnit: v.InventoryUnit}
	}
	if target.ID == 0 {
		return empty, fmt.Errorf("找不到工单明细")
	}
	var previousSupplyID int64
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(MAX(id),0) FROM %s.customer_processing_supply_reservations WHERE consumer_request_item_id=$1`, r.schema), cmd.ItemID).Scan(&previousSupplyID); err != nil {
		return empty, err
	}
	if err = r.reserveProcessingItemTx(ctx, tx, cmd.CustomerID, cmd.RequestID, cmd.ItemID, added, prepared); err != nil {
		return empty, err
	}
	if err = prod.IncreaseProcessingWorkOrderPlanTx(ctx, tx, r.schema, target.ProductionPlanItemID, workID, cmd.ItemID, cmd.ExpectedQty, cmd.Qty, previousSupplyID); err != nil {
		return empty, err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.processing_job_request_items SET target_qty=$2,need_g=$3,updated_at=now() WHERE id=$1`, r.schema), cmd.ItemID, target.Qty, target.NeedG); err != nil {
		return empty, err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_processing_production_demands SET target_qty=$2,need_g=$3,updated_at=now() WHERE request_item_id=$1`, r.schema), cmd.ItemID, target.Qty, target.NeedG); err != nil {
		return empty, err
	}
	if target.LineNo == 1 {
		if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.processing_job_requests SET target_qty=$2 WHERE id=$1`, r.schema), cmd.RequestID, target.Qty); err != nil {
			return empty, err
		}
	}
	prepared, err = r.pricePreparedProcessingRequestTx(ctx, tx, app.CreateProcessingRequestCommand{CustomerID: cmd.CustomerID, PricingRequestID: cmd.RequestID}, prepared)
	if err != nil {
		return empty, err
	}
	if err = r.refreshProcessingRequestQuoteTx(ctx, tx, cmd.CustomerID, cmd.RequestID, prepared); err != nil {
		return empty, err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.customer_processing_increases(customer_id,item_id,request_key,old_qty,new_qty) VALUES($1,$2,$3,$4,$5)`, r.schema), cmd.CustomerID, cmd.ItemID, cmd.IdempotencyKey, cmd.ExpectedQty, cmd.Qty); err != nil {
		return empty, err
	}
	if err = infra.AuditInsertTx(ctx, tx, r.schema, cmd.Operator, "processing_job_request", &cmd.RequestID, "increase_quantity", infra.StrPtr("target_qty"), infra.StrPtr(fmt.Sprint(cmd.ExpectedQty)), infra.StrPtr(fmt.Sprint(cmd.Qty)), infra.AuditMeta{"item_id": cmd.ItemID, "customer_id": cmd.CustomerID}); err != nil {
		return empty, err
	}
	if err = tx.Commit(ctx); err != nil {
		return empty, err
	}
	return r.GetProcessingRequest(ctx, cmd.CustomerID, cmd.RequestID)
}
