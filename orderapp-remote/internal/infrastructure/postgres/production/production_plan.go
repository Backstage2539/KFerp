package production

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	productionapp "orderapp/internal/application/production"
	productiondomain "orderapp/internal/domain/production"
	stockdomain "orderapp/internal/domain/stock"
	postgresinfra "orderapp/internal/infrastructure/postgres"

	"github.com/jackc/pgx/v5"
)

func productionPlanNo(id int64) string {
	return fmt.Sprintf("PP-%010d", id)
}

func releasedWorkOrderNo(planID, itemID int64) string {
	return fmt.Sprintf("WO-PP-%010d-%010d", planID, itemID)
}

func startRunGroupKey(group startRunGroup) string {
	return productionDemandScopedSelectionKey(group.ProductID, group.BomSpecID, group.SpecG, group.CustomerID, group.TargetWarehouse)
}

func (r Repository) CreateProductionPlan(ctx context.Context, cmd productionapp.CreateProductionPlanCommand) (productionapp.ProductionPlanDetail, error) {
	if err := cmd.ValidateSource(); err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	previousID, _, err := requestProductionKeyTx(ctx, tx, r.schema, "create_plan", cmd.Operator, cmd.RequestID, cmd)
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	if previousID > 0 {
		return loadProductionPlanDetailTx(ctx, tx, r.schema, previousID)
	}

	needs, err := r.productionPlanSelectedNeeds(ctx, tx, cmd)
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	if len(needs) == 0 {
		return productionapp.ProductionPlanDetail{}, fmt.Errorf("selected production items required")
	}
	refs := startNeedRefs(needs)
	if err := lockStartRefsTx(ctx, tx, r.schema, refs); err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	// A concurrent request may have planned the same source demand while this
	// transaction was waiting for the order/request row locks. Re-read every
	// demand and derived plan status through the current transaction after the
	// locks are held; never create a plan from the stale pre-lock selection.
	needs, err = r.productionPlanSelectedNeeds(ctx, tx, cmd)
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	if len(needs) == 0 {
		return productionapp.ProductionPlanDetail{}, fmt.Errorf("selected production items required")
	}

	groups := groupStartNeedsForRuns(needs, cmd.InputByKey)
	if len(groups) == 0 {
		return productionapp.ProductionPlanDetail{}, fmt.Errorf("selected production items required")
	}

	planID, err := r.createProductionPlanForGroupsTx(ctx, tx, cmd, groups)
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	if err := finishProductionKeyTx(ctx, tx, r.schema, "create_plan", cmd.Operator, cmd.RequestID, planID, nil); err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	return r.GetProductionPlan(ctx, planID)
}

func (r Repository) createProductionPlanForGroupsTx(ctx context.Context, tx pgx.Tx, cmd productionapp.CreateProductionPlanCommand, groups []startRunGroup) (int64, error) {
	tmpNo := fmt.Sprintf("PP-TMP-%d", time.Now().UnixNano())
	var planID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.production_plans(plan_no,source_type,status,from_date,to_date,customer_id,created_by,created_at,picking_version,semi_finished_stock_policy)
		VALUES($1,$2,'draft',NULLIF($3,'')::date,NULLIF($4,'')::date,$5,$6,now(),1,'manual')
		RETURNING id
	`, r.schema), tmpNo, firstNonEmpty(cmd.SourceType, "erp_order"), cmd.From, cmd.To, cmd.CustomerID, cmd.Operator).Scan(&planID); err != nil {
		return 0, err
	}
	planNo := productionPlanNo(planID)
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_plans SET plan_no=$2 WHERE id=$1`, r.schema), planID, planNo); err != nil {
		return 0, err
	}

	rootItems := make([]productionapp.ProductionPlanItem, 0, len(groups))
	for _, group := range groups {
		if group.NeedG <= 0 && group.PlannedInventoryQty <= 0 {
			continue
		}
		item, err := createProductionPlanItemForGroupTx(ctx, tx, r.schema, planID, group)
		if err != nil {
			return 0, err
		}
		rootItems = append(rootItems, item)
	}
	for index := range rootItems {
		root := &rootItems[index]
		root.OutputType = "product"
		root.OutputProductID = root.ProductID
		root.OutputMaterialID = 0
		root.OutputName = root.ProductName
		root.OutputQty = root.PlannedInventoryQty
		root.OutputUnit = root.InventoryUnit
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.production_plan_items
			SET output_type='product',output_product_id=product_id,output_material_id=0,
			    output_name=product_name,output_qty=planned_inventory_qty,output_unit=inventory_unit
			WHERE id=$1
		`, r.schema), root.ID); err != nil {
			return 0, err
		}
	}
	usesTypedOutputBindings, err := productionPlanUsesTypedOutputBindingsTx(ctx, tx, r.schema, planID)
	if err != nil {
		return 0, err
	}
	if usesTypedOutputBindings {
		if err := createMultilevelProductionPlanItemsTx(ctx, tx, r.schema, planID, rootItems); err != nil {
			return 0, err
		}
	}
	if cmd.SourceType == "customer_processing" {
		// This graph is released before staging. Keep the restriction on the
		// frozen order so picking and start can both identify its own receipts.
		if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_plan_items
   SET sales_spec_snapshot_json=sales_spec_snapshot_json||'{"processing_upstream_reserved":true}'::jsonb
   WHERE production_plan_id=$1`, r.schema), planID); err != nil {
			return 0, err
		}
	}
	allItems, err := loadProductionPlanItemsTx(ctx, tx, r.schema, planID)
	if err != nil {
		return 0, err
	}
	if err := syncProductionPlanComponentSourcesTx(ctx, tx, r.schema, planID, allItems); err != nil {
		return 0, err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Operator, "production_plan", &planID, "create", postgresinfra.StrPtr("status"), nil, postgresinfra.StrPtr("draft"), postgresinfra.AuditMeta{"source_type": cmd.SourceType}); err != nil {
		return 0, err
	}
	return planID, nil
}

func productionPlanDraftArrangementKey(item productionapp.ProductionPlanItem) string {
	outputType := firstNonEmpty(strings.TrimSpace(item.OutputType), "product")
	outputID := item.OutputProductID
	if outputType == "material" {
		outputID = item.OutputMaterialID
	} else if outputID <= 0 {
		outputID = item.ProductID
	}
	return fmt.Sprintf("%s:%d:%d:%d:%d:%d:%d", outputType, outputID, item.BomSpecID, item.BomVariantID, item.CustomerID, item.BomVersionID, item.ProcessRouteID)
}

func productionPlanDraftArrangementCompatible(oldItem, newItem productionapp.ProductionPlanItem) bool {
	return productionPlanDraftArrangementKey(oldItem) == productionPlanDraftArrangementKey(newItem) &&
		oldItem.PlannedG == newItem.PlannedG && oldItem.PlannedOutputG == newItem.PlannedOutputG &&
		math.Abs(oldItem.OutputQty-newItem.OutputQty) < 0.000001 &&
		math.Abs(oldItem.PlannedInventoryQty-newItem.PlannedInventoryQty) < 0.000001
}

func (r Repository) UpdateProductionPlan(ctx context.Context, cmd productionapp.UpdateProductionPlanCommand) (productionapp.ProductionPlanDetail, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	previousID, _, err := requestProductionKeyTx(ctx, tx, r.schema, "recalculate_plan", cmd.Operator, cmd.RequestID, cmd)
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	if previousID > 0 {
		return loadProductionPlanDetailTx(ctx, tx, r.schema, previousID)
	}

	var status, sourceType string
	var revision int64
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT status,source_type,revision FROM %s.production_plans WHERE id=$1 FOR UPDATE`, r.schema), cmd.ID).Scan(&status, &sourceType, &revision); err != nil {
		if err == pgx.ErrNoRows {
			return productionapp.ProductionPlanDetail{}, fmt.Errorf("production plan not found")
		}
		return productionapp.ProductionPlanDetail{}, err
	}
	if status != "draft" {
		return productionapp.ProductionPlanDetail{}, fmt.Errorf("仅草稿生产计划可返回修改需求")
	}
	if revision != cmd.Revision {
		return productionapp.ProductionPlanDetail{}, fmt.Errorf("草稿版本已变化，请刷新后重新核对")
	}
	if sourceType != cmd.SourceType {
		return productionapp.ProductionPlanDetail{}, fmt.Errorf("生产计划来源不可变更")
	}
	var workOrderCount int64
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM %s.work_orders WHERE production_plan_id=$1`, r.schema), cmd.ID).Scan(&workOrderCount); err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	if workOrderCount > 0 {
		return productionapp.ProductionPlanDetail{}, fmt.Errorf("已生成工单的生产计划不可修改")
	}

	// Rebuilding demand replaces plan item IDs and the supply graph. Keep
	// selected batches and linked transfer drafts from becoming orphaned.
	var pendingTransfer, selectedSemiFinished bool
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %[1]s.production_plan_material_transfer_links l JOIN %[1]s.stock_entries e ON e.id=l.stock_entry_id WHERE l.production_plan_id=$1 AND e.status='draft'), EXISTS(SELECT 1 FROM %[1]s.production_plan_semi_finished_selections s WHERE s.production_plan_id=$1)`, r.schema), cmd.ID).Scan(&pendingTransfer, &selectedSemiFinished); err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	if pendingTransfer {
		return productionapp.ProductionPlanDetail{}, fmt.Errorf("存在待确认的物料调拨单，请先确认或取消后再修改需求")
	}
	if selectedSemiFinished {
		return productionapp.ProductionPlanDetail{}, fmt.Errorf("已选择半成品库存，请先在半成品选择中清空已选数量，再修改需求")
	}

	oldItems, err := loadProductionPlanItemsTx(ctx, tx, r.schema, cmd.ID)
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	oldSplits, err := loadProductionPlanOperationSplitsTx(ctx, tx, r.schema, cmd.ID)
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	oldSources, err := loadProductionPlanComponentSourcesTx(ctx, tx, r.schema, cmd.ID)
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	oldByID := map[int64]productionapp.ProductionPlanItem{}
	oldByKey := map[string]productionapp.ProductionPlanItem{}
	for _, item := range oldItems {
		oldByID[item.ID] = item
		oldByKey[productionPlanDraftArrangementKey(item)] = item
	}

	// A new demand set needs fresh frozen recipes, not archived outputs from
	// the previous demand graph. This is in the same transaction as rebuild.
	if _, err = tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s.production_plan_frozen_manufacturing_outputs WHERE production_plan_id=$1`, r.schema), cmd.ID); err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	if err = unlinkProcessingRequestItemsFromCancelledPlanTx(ctx, tx, r.schema, cmd.ID); err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	for _, table := range []string{"production_supply_allocations", "production_plan_item_dependencies", "production_plan_supply_gaps", "production_plan_operation_splits", "production_plan_component_sources"} {
		if _, err = tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s.%s WHERE production_plan_id=$1`, r.schema, table), cmd.ID); err != nil {
			return productionapp.ProductionPlanDetail{}, err
		}
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s.production_plan_items WHERE production_plan_id=$1`, r.schema), cmd.ID); err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_plans SET from_date=NULLIF($2,'')::date,to_date=NULLIF($3,'')::date,customer_id=$4,supply_graph_json=NULL,revision=revision+1 WHERE id=$1`, r.schema), cmd.ID, cmd.From, cmd.To, cmd.CustomerID); err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}

	var roots []productionapp.ProductionPlanItem
	if cmd.SourceType == "stock" {
		roots, err = buildStockProductionRootsTx(ctx, tx, r.schema, cmd.ID, cmd.Items)
	} else {
		createCmd := productionapp.CreateProductionPlanCommand{From: cmd.From, To: cmd.To, CustomerID: cmd.CustomerID, SourceType: cmd.SourceType, Selected: cmd.Selected, InputByKey: cmd.InputByKey, Operator: cmd.Operator}
		needs, loadErr := r.productionPlanSelectedNeeds(ctx, tx, createCmd)
		if loadErr != nil {
			err = loadErr
		} else if len(needs) == 0 {
			err = fmt.Errorf("selected production items required")
		} else if loadErr = lockStartRefsTx(ctx, tx, r.schema, startNeedRefs(needs)); loadErr != nil {
			err = loadErr
		} else if needs, loadErr = r.productionPlanSelectedNeeds(ctx, tx, createCmd); loadErr != nil {
			err = loadErr
		} else {
			groups := groupStartNeedsForRuns(needs, cmd.InputByKey)
			for _, group := range groups {
				if group.NeedG <= 0 && group.PlannedInventoryQty <= 0 {
					continue
				}
				item, createErr := createProductionPlanItemForGroupTx(ctx, tx, r.schema, cmd.ID, group)
				if createErr != nil {
					err = createErr
					break
				}
				item.OutputType, item.OutputProductID, item.OutputName, item.OutputQty, item.OutputUnit = "product", item.ProductID, item.ProductName, item.PlannedInventoryQty, item.InventoryUnit
				if oldItem, ok := oldByKey[productionPlanDraftArrangementKey(item)]; ok && productionPlanDraftArrangementCompatible(oldItem, item) && strings.TrimSpace(oldItem.TargetWarehouse) != "" {
					item.TargetWarehouse = oldItem.TargetWarehouse
				}
				if _, createErr = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_plan_items SET output_type='product',output_product_id=product_id,output_material_id=0,output_name=product_name,output_qty=planned_inventory_qty,output_unit=inventory_unit,target_warehouse=$2 WHERE id=$1`, r.schema), item.ID, item.TargetWarehouse); createErr != nil {
					err = createErr
					break
				}
				roots = append(roots, item)
			}
		}
	}
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	if len(roots) == 0 {
		return productionapp.ProductionPlanDetail{}, fmt.Errorf("selected production items required")
	}
	if cmd.SourceType == "erp_order" {
		usesTyped, typedErr := productionPlanUsesTypedOutputBindingsTx(ctx, tx, r.schema, cmd.ID)
		if typedErr != nil {
			return productionapp.ProductionPlanDetail{}, typedErr
		}
		if usesTyped {
			if err = createMultilevelProductionPlanItemsTx(ctx, tx, r.schema, cmd.ID, roots); err != nil {
				return productionapp.ProductionPlanDetail{}, err
			}
		}
	} else {
		if _, err = createExpandedProductionItemsTx(ctx, tx, r.schema, cmd.ID, roots); err != nil {
			return productionapp.ProductionPlanDetail{}, err
		}
	}
	newItems, err := loadProductionPlanItemsTx(ctx, tx, r.schema, cmd.ID)
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	if err = syncProductionPlanComponentSourcesTx(ctx, tx, r.schema, cmd.ID, newItems); err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	newByKey := map[string]productionapp.ProductionPlanItem{}
	for _, item := range newItems {
		newByKey[productionPlanDraftArrangementKey(item)] = item
	}
	for _, split := range oldSplits {
		oldItem, ok := oldByID[split.ProductionPlanItemID]
		newItem, found := newByKey[productionPlanDraftArrangementKey(oldItem)]
		if !ok || !found || !productionPlanDraftArrangementCompatible(oldItem, newItem) {
			continue
		}
		split.ID, split.ProductionPlanID, split.ProductionPlanItemID = 0, cmd.ID, newItem.ID
		if err = insertProductionPlanOperationSplitTx(ctx, tx, r.schema, split); err != nil {
			return productionapp.ProductionPlanDetail{}, err
		}
	}
	for _, source := range oldSources {
		oldItem, ok := oldByID[source.ProductionPlanItemID]
		newItem, found := newByKey[productionPlanDraftArrangementKey(oldItem)]
		if !ok || !found || !productionPlanDraftArrangementCompatible(oldItem, newItem) || strings.TrimSpace(source.SourceWarehouse) == "" {
			continue
		}
		if source.PickingVersion > 0 && source.AllocationMode == "manual" {
			raw, _ := json.Marshal(source.ManualAllocations)
			if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_plan_component_sources SET allocation_mode='manual',allocations_json=$6 WHERE production_plan_item_id=$1 AND component_type=$2 AND component_id=$3 AND component_bom_spec_id=$4 AND component_spec_g=$5`, r.schema), newItem.ID, source.ComponentType, source.ComponentID, source.ComponentBOMSpecID, source.ComponentSpecG, raw); err != nil {
				return productionapp.ProductionPlanDetail{}, err
			}
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_plan_component_sources SET source_warehouse=$6,source_owner_customer_id=$7,available_g_snapshot=$8,available_units_snapshot=$9,selected_at=now(),selected_by=$10,updated_at=now() WHERE production_plan_item_id=$1 AND component_type=$2 AND component_id=$3 AND component_bom_spec_id=$4 AND component_spec_g=$5`, r.schema), newItem.ID, source.ComponentType, source.ComponentID, source.ComponentBOMSpecID, source.ComponentSpecG, source.SourceWarehouse, source.SourceOwnerCustomerID, source.AvailableGSnapshot, source.AvailableUnitsSnapshot, cmd.Operator); err != nil {
			return productionapp.ProductionPlanDetail{}, err
		}
	}
	if err = postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Operator, "production_plan", &cmd.ID, "recalculate", postgresinfra.StrPtr("revision"), postgresinfra.StrPtr(fmt.Sprintf("%d", revision)), postgresinfra.StrPtr(fmt.Sprintf("%d", revision+1)), postgresinfra.AuditMeta{"source_type": cmd.SourceType, "item_count": len(newItems)}); err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	if err = finishProductionKeyTx(ctx, tx, r.schema, "recalculate_plan", cmd.Operator, cmd.RequestID, cmd.ID, nil); err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	result, err := loadProductionPlanDetailTx(ctx, tx, r.schema, cmd.ID)
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	return result, nil
}

func (r Repository) productionPlanSelectedNeeds(ctx context.Context, tx pgx.Tx, cmd productionapp.CreateProductionPlanCommand) ([]productionapp.StartNeed, error) {
	rows, err := fetchUnproducedNeeds(ctx, tx, r.schema, cmd.From, cmd.To, cmd.CustomerID)
	if err != nil {
		return nil, err
	}
	rows, err = r.splitUnproducedNeedsByProductionPlanQuery(ctx, tx, rows)
	if err != nil {
		return nil, err
	}
	if err := validateProcessingDemandSelection(rows, cmd.Selected); err != nil {
		return nil, err
	}
	appRows := unprodRowsToApp(rows)
	if err := r.attachProductionDemandStatusesQuery(ctx, tx, appRows); err != nil {
		return nil, err
	}
	for _, row := range appRows {
		key := strings.TrimSpace(row.SelectionKey)
		if key == "" {
			key = productionDemandSelectionKey(row.ProductID, row.BomSpecID, row.SpecG)
		}
		if productionDemandIsSelected(row, cmd.Selected) &&
			strings.TrimSpace(row.BlockingReason) != "" {
			return nil, fmt.Errorf("%s", row.BlockingReason)
		}
	}
	return selectedProductionPlanStartNeeds(appRows, cmd.Selected), nil
}

func selectedProductionPlanStartNeeds(rows []productionapp.UnprodNeedRow, selected map[string]bool) []productionapp.StartNeed {
	out := make([]productionapp.StartNeed, 0)
	for _, row := range rows {
		key := strings.TrimSpace(row.SelectionKey)
		if key == "" {
			key = productionDemandSelectionKey(row.ProductID, row.BomSpecID, row.SpecG)
		}
		if !productionDemandIsSelected(row, selected) ||
			strings.TrimSpace(row.BlockingReason) != "" ||
			(row.GapG <= 0 && row.GapInventoryQty <= 0) ||
			row.DemandStatus != "unplanned" {
			continue
		}
		out = append(out, productionapp.StartNeed{
			OrderDetails: row.OrderDetails, SelectionID: row.SelectionID,
			ProductID:                row.ProductID,
			ParentProductID:          row.ParentProductID,
			BomSpecID:                row.BomSpecID,
			BomVariantID:             row.BomVariantID,
			ProductName:              row.Product,
			SpecLabel:                row.SpecLabel,
			SalesUnit:                row.SalesUnit,
			SpecG:                    row.SpecG,
			GapG:                     row.GapG,
			SalesSpecCount:           row.GapSalesSpecCount,
			InventoryQtyPerSalesUnit: row.InventoryQtyPerSalesUnit,
			InventoryUnit:            row.InventoryUnit,
			PlannedInventoryQty:      row.GapInventoryQty,
			SalesSpecSnapshotJSON:    row.SalesSpecSnapshotJSON,
			OrderNos:                 row.OrderNos,
			OperationTemplateID:      row.OperationTemplateID,
			CustomerID:               productionQuantitySnapshotCustomerID(row.SalesSpecSnapshotJSON),
			TargetWarehouse:          productionQuantitySnapshotTargetWarehouse(row.SalesSpecSnapshotJSON),
			ProcessingRequestItemID:  productionQuantitySnapshotRequestItemID(row.SalesSpecSnapshotJSON),
		})
	}
	return out
}

func productionQuantitySnapshotCustomerID(raw string) int64 {
	var snapshot productionQuantitySnapshot
	_ = json.Unmarshal([]byte(strings.TrimSpace(raw)), &snapshot)
	return snapshot.CustomerID
}

func productionQuantitySnapshotTargetWarehouse(raw string) string {
	var snapshot productionQuantitySnapshot
	_ = json.Unmarshal([]byte(strings.TrimSpace(raw)), &snapshot)
	return strings.TrimSpace(snapshot.TargetWarehouse)
}

func productionQuantitySnapshotRequestItemID(raw string) int64 {
	var snapshot productionQuantitySnapshot
	_ = json.Unmarshal([]byte(strings.TrimSpace(raw)), &snapshot)
	return snapshot.ProcessingRequestItemID
}

func freezeProductionPlanSalesSpecSnapshot(raw string, salesSpecCount, plannedInventoryQty float64) ([]byte, error) {
	snapshot := map[string]any{}
	raw = strings.TrimSpace(raw)
	if raw != "" && raw != "{}" && raw != "null" {
		if err := json.Unmarshal([]byte(raw), &snapshot); err != nil {
			return nil, fmt.Errorf("sales spec snapshot invalid: %w", err)
		}
	}
	snapshot["sales_spec_count"] = salesSpecCount
	snapshot["planned_inventory_qty"] = plannedInventoryQty
	return json.Marshal(snapshot)
}

func validateProductionDemandInventoryUnitAgainstBomOutput(group startRunGroup, bomRoute latestUsableBomRoute) error {
	inventoryUnit, inventoryDimension := normalizeProductionPlanQuantityDimension(group.InventoryUnit)
	if inventoryUnit == "" {
		// Legacy direct-production commands did not freeze an inventory unit.
		// Formal order demand always supplies it through the authoritative
		// production quantity snapshot or the current concrete SKU conversion.
		return nil
	}
	bomOutputUnit, bomOutputDimension := normalizeProductionPlanQuantityDimension(bomRoute.BomOutputUnit)
	if strings.EqualFold(strings.TrimSpace(inventoryUnit), strings.TrimSpace(bomOutputUnit)) {
		return nil
	}
	if group.BomSpecID > 0 {
		return fmt.Errorf(
			"production demand unit incompatible with BOM specification output: product %s / spec %s: inventory unit %s, BOM output unit %s",
			firstNonEmpty(group.ProductName, fmt.Sprintf("product#%d", group.ProductID)),
			firstNonEmpty(group.SpecLabel, "(unknown)"),
			firstNonEmpty(strings.TrimSpace(group.InventoryUnit), "(empty)"),
			firstNonEmpty(strings.TrimSpace(bomRoute.BomOutputUnit), "(empty)"),
		)
	}
	if inventoryDimension == "weight" && bomOutputDimension == "weight" {
		return nil
	}
	reason := "production demand unit incompatible with BOM output"
	if inventoryDimension == "count" {
		reason = "formal production planning requires a weight inventory unit"
	}
	return fmt.Errorf(
		"%s: order %s / product %s / spec %s: inventory unit %s, BOM output unit %s",
		reason,
		firstNonEmpty(group.OrderNos, "(unknown)"),
		firstNonEmpty(group.ProductName, fmt.Sprintf("product#%d", group.ProductID)),
		firstNonEmpty(group.SpecLabel, group.SalesUnit, "(unknown)"),
		firstNonEmpty(strings.TrimSpace(group.InventoryUnit), "(empty)"),
		firstNonEmpty(strings.TrimSpace(bomRoute.BomOutputUnit), "(empty)"),
	)
}

func normalizeProductionPlanQuantityDimension(unit string) (string, string) {
	if productionWeightUnitGrams(unit) > 0 {
		return strings.ToLower(strings.TrimSpace(unit)), "weight"
	}
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "unit", "units", "pc", "pcs", "件", "个":
		return "unit", "count"
	default:
		normalized := strings.ToLower(strings.TrimSpace(unit))
		if normalized == "" {
			return "", ""
		}
		return normalized, "named"
	}
}

type customerProcessingPlanBasis struct {
	BomRoute         latestUsableBomRoute
	BomVersionID     int64
	MaterialSnapshot string
}

func chooseCustomerProcessingPlanBasis(processingRequestItemID int64, current, frozen customerProcessingPlanBasis) customerProcessingPlanBasis {
	if processingRequestItemID > 0 {
		return frozen
	}
	return current
}

func loadCustomerProcessingPlanBasisTx(ctx context.Context, tx pgx.Tx, schema string, requestItemID int64, group startRunGroup) (customerProcessingPlanBasis, error) {
	var basis customerProcessingPlanBasis
	var productID, parentProductID, bomSpecID, bomVariantID, sourceProductID, specG, needG int64
	var targetQty float64
	var productName, specName, inventoryUnit string
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT i.product_id,i.parent_product_id,
		       COALESCE(NULLIF(to_jsonb(i)->>'bom_spec_id','')::bigint,0),
		       COALESCE(NULLIF(to_jsonb(i)->>'bom_variant_id','')::bigint,0),
		       i.bom_source_product_id,i.product_name,
		       COALESCE(to_jsonb(i)->>'spec_name',''),COALESCE(to_jsonb(i)->>'inventory_unit',''),
		       i.spec_g,COALESCE(NULLIF(to_jsonb(i)->>'target_qty','')::numeric,0),i.need_g,
		       i.bom_version_id,COALESCE(i.material_snapshot_json,'[]'::jsonb)::text,
		       pb.id,COALESCE(pb.code,''),COALESCE(pb.name,''),
		       COALESCE(v.version_no,''),COALESCE(v.process_route_id,0),COALESCE(pr.name,''),
		       1::float8,COALESCE(v.material_loss_rate,0)::float8,
		       COALESCE(NULLIF(v.output_qty,0),1)::float8,COALESCE(NULLIF(v.output_unit,''),'unit'),
		       i.bom_inherited
		FROM %s.processing_job_request_items i
		JOIN %s.production_bom_versions v ON v.id=i.bom_version_id AND v.status IN ('published','archived')
		JOIN %s.production_boms pb ON pb.id=v.bom_id AND pb.output_product_id=i.bom_source_product_id
		LEFT JOIN %s.process_routes pr ON pr.id=v.process_route_id AND pr.status='active'
		WHERE i.id=$1
	`, schema, schema, schema, schema), requestItemID).Scan(
		&productID, &parentProductID, &bomSpecID, &bomVariantID, &sourceProductID, &productName,
		&specName, &inventoryUnit, &specG, &targetQty, &needG,
		&basis.BomVersionID, &basis.MaterialSnapshot,
		&basis.BomRoute.BomID, &basis.BomRoute.BomCode, &basis.BomRoute.BomName,
		&basis.BomRoute.BomVersionNo, &basis.BomRoute.ProcessRouteID, &basis.BomRoute.ProcessRouteName,
		&basis.BomRoute.YieldRate, &basis.BomRoute.BomMaterialLossRate,
		&basis.BomRoute.BomOutputQty, &basis.BomRoute.BomOutputUnit, &basis.BomRoute.BomInherited,
	)
	if err == pgx.ErrNoRows {
		return customerProcessingPlanBasis{}, fmt.Errorf("customer processing frozen BOM snapshot unavailable")
	}
	if err != nil {
		return customerProcessingPlanBasis{}, err
	}
	// The PJ hold snapshot contains physical stock only. Production needs
	// the complete recipe, including components made by this same batch.
	if has, e := schemaColumnExistsTx(ctx, tx, schema, "processing_job_requests", "roast_plan"); e != nil {
		return basis, e
	} else if has {
		var raw []byte
		err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT node->'material_snapshot' FROM %[1]s.processing_job_request_items i JOIN %[1]s.processing_job_requests p ON p.id=i.request_id
  CROSS JOIN LATERAL jsonb_array_elements(p.roast_plan->'nodes') node
  WHERE i.id=$1 AND node->>'output_type'='product' AND (node->>'request_item_id')::bigint=i.id
    AND (node->>'output_id')::bigint=i.product_id AND (node->>'bom_spec_id')::bigint=i.bom_spec_id
    AND node->'material_snapshot' IS NOT NULL`, schema), requestItemID).Scan(&raw)
		if err != nil && err != pgx.ErrNoRows {
			return basis, err
		}
		if err == nil {
			basis.MaterialSnapshot = string(raw)
		}
	}
	if productID != group.ProductID || bomSpecID != group.BomSpecID || bomVariantID != group.BomVariantID ||
		specG != group.SpecG || needG != group.NeedG ||
		(bomSpecID > 0 && (math.Abs(float64(targetQty)-group.PlannedInventoryQty) > 0.000001 ||
			!strings.EqualFold(strings.TrimSpace(inventoryUnit), strings.TrimSpace(group.InventoryUnit)))) ||
		strings.TrimSpace(basis.MaterialSnapshot) == "" || strings.TrimSpace(basis.MaterialSnapshot) == "[]" {
		return customerProcessingPlanBasis{}, fmt.Errorf("customer processing frozen plan basis does not match request item")
	}
	basis.BomRoute.ProductID = productID
	basis.BomRoute.ParentProductID = parentProductID
	basis.BomRoute.BomSpecID = bomSpecID
	basis.BomRoute.BomVariantID = bomVariantID
	basis.BomRoute.BomSourceProductID = sourceProductID
	basis.BomRoute.ProductName = firstNonEmpty(strings.TrimSpace(productName), group.ProductName)
	basis.BomRoute.BomVersionID = basis.BomVersionID
	if bomSpecID > 0 {
		var selectedRouteID int64
		var selectedRouteName, selectedUnit string
		var selectedLoss float64
		err = tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT COALESCE(variant.process_route_id,0),COALESCE(route.name,''),
			       COALESCE(variant.material_loss_rate,0)::float8,
			       COALESCE(NULLIF(variant.inventory_unit,''),NULLIF(spec.inventory_unit,''),'')
			FROM %s.production_bom_specs spec
			JOIN %s.production_bom_version_variants variant
			  ON variant.id=$2 AND variant.bom_spec_id=spec.id AND variant.version_id=$3
			LEFT JOIN %s.process_routes route ON route.id=variant.process_route_id AND route.status='active'
			WHERE spec.id=$1 AND spec.bom_id=$4
		`, schema, schema, schema), bomSpecID, bomVariantID, basis.BomVersionID, basis.BomRoute.BomID).Scan(
			&selectedRouteID, &selectedRouteName, &selectedLoss, &selectedUnit,
		)
		if err == pgx.ErrNoRows {
			return customerProcessingPlanBasis{}, fmt.Errorf("customer processing frozen BOM specification is unavailable")
		}
		if err != nil {
			return customerProcessingPlanBasis{}, err
		}
		if !strings.EqualFold(strings.TrimSpace(selectedUnit), strings.TrimSpace(inventoryUnit)) {
			return customerProcessingPlanBasis{}, fmt.Errorf("customer processing frozen BOM specification unit mismatch")
		}
		basis.BomRoute.ProcessRouteID = selectedRouteID
		basis.BomRoute.ProcessRouteName = selectedRouteName
		basis.BomRoute.BomMaterialLossRate = selectedLoss
		basis.BomRoute.BomOutputQty = 1
		basis.BomRoute.BomOutputUnit = selectedUnit
		basis.BomRoute.ProductName = firstNonEmpty(strings.TrimSpace(productName+" "+specName), group.ProductName)
	}
	if basis.BomRoute.ProcessRouteID <= 0 || strings.TrimSpace(basis.BomRoute.ProcessRouteName) == "" {
		return customerProcessingPlanBasis{}, productionBomMissingRouteConfigurationError(basis.BomRoute, basis.BomRoute.ProductName)
	}
	return basis, nil
}

func createProductionPlanItemForGroupTx(ctx context.Context, tx pgx.Tx, schema string, planID int64, group startRunGroup) (productionapp.ProductionPlanItem, error) {
	var bomRoute latestUsableBomRoute
	frozenMaterialSnapshot := ""
	if group.ProcessingRequestItemID > 0 {
		frozenBasis, err := loadCustomerProcessingPlanBasisTx(ctx, tx, schema, group.ProcessingRequestItemID, group)
		if err != nil {
			return productionapp.ProductionPlanItem{
				DemandSources: group.OrderDetails}, err
		}
		basis := chooseCustomerProcessingPlanBasis(group.ProcessingRequestItemID, customerProcessingPlanBasis{}, frozenBasis)
		bomRoute = basis.BomRoute
		frozenMaterialSnapshot = basis.MaterialSnapshot
	} else {
		var err error
		bomRoute, err = resolveProductionBomForDemandProductSpecTx(
			ctx, tx, schema, group.ProductID, group.ParentProductID, group.ProductName,
			group.BomSpecID, group.BomVariantID, true,
		)
		if err != nil {
			return productionapp.ProductionPlanItem{}, err
		}
	}
	if err := validateProductionDemandInventoryUnitAgainstBomOutput(group, bomRoute); err != nil {
		return productionapp.ProductionPlanItem{}, err
	}
	bomMaterialLossRate := normalizeMaterialLossRate(bomRoute.BomMaterialLossRate)
	if !group.ManualInput {
		group.InputG = productionInputGFromBomMaterialLoss(group.NeedG, bomMaterialLossRate)
	}
	plan := plannedFinishedInventoryAddition(group.SpecG, group.NeedG)
	if group.BomSpecID > 0 || (group.PlannedInventoryQty > 0 && productionWeightUnitGrams(group.InventoryUnit) <= 0) {
		plan.Units = int64(math.Ceil(group.PlannedInventoryQty))
		plan.LooseG = 0
	}
	run := ProduceRunRow{
		Product:             group.ProductName,
		ProductID:           group.ProductID,
		SpecG:               group.SpecG,
		NeedG:               group.NeedG,
		InputG:              group.InputG,
		BomYieldRate:        1,
		PlanUnits:           plan.Units,
		PlanLooseG:          plan.LooseG,
		OrderNos:            group.OrderNos,
		OperationTemplateID: group.OperationTemplateID,
		Outputs:             group.Outputs,
	}
	materialSnapshot := []byte(strings.TrimSpace(frozenMaterialSnapshot))
	if len(materialSnapshot) == 0 {
		var err error
		materialSnapshot, err = buildMaterialSnapshotForBomVersionVariantTx(
			ctx,
			tx,
			schema,
			run,
			bomRoute.BomVersionID,
			group.BomVariantID,
			bomMaterialLossRate > 0,
		)
		if err != nil {
			return productionapp.ProductionPlanItem{}, err
		}
	}
	processSnapshot, processSnapshotJSON, err := loadProcessRouteSnapshotByIDTx(ctx, tx, schema, bomRoute.ProcessRouteID, group.ProductID)
	if err != nil {
		return productionapp.ProductionPlanItem{}, err
	}
	if processSnapshot == nil {
		return productionapp.ProductionPlanItem{}, fmt.Errorf("最新可用 BOM 版本未配置工艺路线: %s/%s/%s", bomRoute.BomName, bomRoute.BomVersionNo, bomRoute.ProductName)
	}
	if len(processSnapshotJSON) == 0 {
		processSnapshotJSON = []byte("{}")
	}
	processSnapshot.ProductID = group.ProductID
	processSnapshot.ProductName = group.ProductName
	processSnapshot.BomVersionID = bomRoute.BomVersionID
	processSnapshot.BomVersionNo = bomRoute.BomVersionNo
	processSnapshot.YieldRate = 1
	processSnapshot.RouteID = bomRoute.ProcessRouteID
	processSnapshot.RouteName = bomRoute.ProcessRouteName
	if group.ProcessingRequestItemID > 0 {
		if err = applyCustomerProcessingRouteTx(ctx, tx, schema, []int64{group.ProcessingRequestItemID}, processSnapshot, "product", group.ProductID, group.BomSpecID); err != nil {
			return productionapp.ProductionPlanItem{}, err
		}
	}
	processSnapshotJSON, err = json.Marshal(processSnapshot)
	if err != nil {
		return productionapp.ProductionPlanItem{}, err
	}
	processRouteID := bomRoute.ProcessRouteID
	productionConfigSnapshot, err := loadProductProductionConfigSnapshotForWorkOrderTx(ctx, tx, schema, bomRoute.BomSourceProductID)
	if err != nil {
		return productionapp.ProductionPlanItem{}, err
	}
	customerProductSnapshot, err := loadCustomerProductSnapshotByOrderNosTx(ctx, tx, schema, group.OrderNos, group.ProductID, group.SpecG)
	if err != nil {
		return productionapp.ProductionPlanItem{}, err
	}
	bomVersionID := bomRoute.BomVersionID
	salesSpecSnapshotJSON, err := freezeProductionPlanSalesSpecSnapshot(
		group.SalesSpecSnapshotJSON,
		group.SalesSpecCount,
		group.PlannedInventoryQty,
	)
	if err != nil {
		return productionapp.ProductionPlanItem{}, err
	}
	targetWarehouse := strings.TrimSpace(group.TargetWarehouse)
	if targetWarehouse == "" {
		targetWarehouse = stockdomain.WarehouseFinishedGoods
	}

	if planID == 0 {
		return productionapp.ProductionPlanItem{DemandSources: group.OrderDetails, ProductID: group.ProductID, ParentProductID: bomRoute.ParentProductID, BomSpecID: group.BomSpecID, BomVariantID: group.BomVariantID, BomSourceProductID: bomRoute.BomSourceProductID, ProductName: group.ProductName, SpecG: group.SpecG,
			SalesSpecCount: group.SalesSpecCount, InventoryQtyPerSalesUnit: group.InventoryQtyPerSalesUnit, InventoryUnit: group.InventoryUnit, PlannedInventoryQty: group.PlannedInventoryQty, SalesSpecSnapshotJSON: string(salesSpecSnapshotJSON), BomInherited: bomRoute.BomInherited,
			PlannedG: group.InputG, PlannedOutputG: group.NeedG, GapG: group.NeedG, OrderNos: group.OrderNos, BomVersionID: bomVersionID, OperationTemplateID: group.OperationTemplateID, ProcessRouteID: processRouteID,
			MaterialSnapshot: string(materialSnapshot), ProcessSnapshotJSON: string(processSnapshotJSON), ProductionConfigSnapshotJSON: string(productionConfigSnapshot), CustomerProductSnapshotJSON: string(customerProductSnapshot), CustomerID: group.CustomerID, TargetWarehouse: targetWarehouse, ProcessingRequestItemID: group.ProcessingRequestItemID,
			OutputType: "product", OutputProductID: group.ProductID, OutputName: group.ProductName, OutputQty: group.PlannedInventoryQty, OutputUnit: group.InventoryUnit}, nil
	}
	var item productionapp.ProductionPlanItem
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.production_plan_items(
			production_plan_id,product_id,parent_product_id,bom_spec_id,bom_variant_id,bom_source_product_id,product_name,spec_g,
			sales_spec_count,inventory_qty_per_sales_unit,inventory_unit,planned_inventory_qty,sales_spec_snapshot_json,bom_inherited,
			planned_g,planned_output_g,gap_g,order_nos,
			bom_version_id,operation_template_id,process_route_id,component_snapshot_json,process_route_snapshot_json,
			production_config_snapshot_json,customer_product_snapshot_json,
			customer_id,target_warehouse,processing_request_item_id,created_at
		)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::jsonb,$14,$15,$16,$17,$18,$19,$20,$21,$22::jsonb,$23::jsonb,$24::jsonb,$25::jsonb,$26,$27,$28,now())
		RETURNING id,production_plan_id,product_id,parent_product_id,bom_spec_id,bom_variant_id,bom_source_product_id,product_name,spec_g,
		          sales_spec_count::float8,inventory_qty_per_sales_unit::float8,inventory_unit,planned_inventory_qty::float8,
		          COALESCE(sales_spec_snapshot_json,'{}'::jsonb)::text,bom_inherited,
		          planned_g,planned_output_g,gap_g,order_nos,
		          bom_version_id,operation_template_id,process_route_id,
		          COALESCE(component_snapshot_json,'[]'::jsonb)::text,
		          COALESCE(process_route_snapshot_json,'{}'::jsonb)::text,
		          COALESCE(production_config_snapshot_json,'{}'::jsonb)::text,
		          COALESCE(customer_product_snapshot_json,'[]'::jsonb)::text,
		          customer_id,target_warehouse,processing_request_item_id
	`, schema),
		planID, group.ProductID, bomRoute.ParentProductID, group.BomSpecID, group.BomVariantID, bomRoute.BomSourceProductID, group.ProductName, group.SpecG,
		group.SalesSpecCount, group.InventoryQtyPerSalesUnit, group.InventoryUnit, group.PlannedInventoryQty, salesSpecSnapshotJSON, bomRoute.BomInherited,
		group.InputG, group.NeedG, group.NeedG, group.OrderNos, bomVersionID, group.OperationTemplateID, processRouteID,
		materialSnapshot, processSnapshotJSON, productionConfigSnapshot, customerProductSnapshot,
		group.CustomerID, targetWarehouse, group.ProcessingRequestItemID,
	).Scan(
		&item.ID, &item.PlanID, &item.ProductID, &item.ParentProductID, &item.BomSpecID, &item.BomVariantID, &item.BomSourceProductID, &item.ProductName, &item.SpecG,
		&item.SalesSpecCount, &item.InventoryQtyPerSalesUnit, &item.InventoryUnit, &item.PlannedInventoryQty, &item.SalesSpecSnapshotJSON, &item.BomInherited,
		&item.PlannedG, &item.PlannedOutputG, &item.GapG, &item.OrderNos,
		&item.BomVersionID, &item.OperationTemplateID, &item.ProcessRouteID, &item.MaterialSnapshot, &item.ProcessSnapshotJSON, &item.ProductionConfigSnapshotJSON, &item.CustomerProductSnapshotJSON,
		&item.CustomerID, &item.TargetWarehouse, &item.ProcessingRequestItemID,
	); err != nil {
		return productionapp.ProductionPlanItem{}, err
	}
	if err := linkProcessingRequestItemToPlanTx(ctx, tx, schema, item); err != nil {
		return productionapp.ProductionPlanItem{}, err
	}
	item.DemandSources = group.OrderDetails
	if err := savePlanDemandSourcesTx(ctx, tx, schema, item.ID, group.OrderDetails); err != nil {
		return item, err
	}
	return item, nil
}

func linkProcessingRequestItemToPlanTx(ctx context.Context, tx pgx.Tx, schema string, item productionapp.ProductionPlanItem) error {
	if item.ProcessingRequestItemID <= 0 {
		return nil
	}
	ids, err := checkProcessingPlanOwnershipTx(ctx, tx, schema, item.PlanID, []int64{item.ID}, claimProcessingLine)
	if err != nil {
		return err
	}
	if len(ids) != 1 || ids[0] != item.ProcessingRequestItemID {
		return fmt.Errorf("代加工申请与当前计划明细不一致，请刷新后核对")
	}
	tag, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.processing_job_request_items item
		SET production_plan_id=$2,production_plan_item_id=$3,status='planned',updated_at=now()
		WHERE item.id=$1 AND item.production_plan_id=0 AND item.production_plan_item_id=0 AND item.linked_work_order_id=0 AND EXISTS (
			SELECT 1 FROM %s.processing_job_requests request
			WHERE request.id=item.request_id AND request.customer_id=$4
		)
	`, schema, schema), item.ProcessingRequestItemID, item.PlanID, item.ID, item.CustomerID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("代加工申请已排产或不存在，请刷新后核对")
	}
	tag, err = tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.customer_processing_production_demands
		SET production_plan_id=$2,production_plan_item_id=$3,updated_at=now()
		WHERE request_item_id=$1 AND production_plan_id=0 AND production_plan_item_id=0 AND linked_work_order_id=0
	`, schema), item.ProcessingRequestItemID, item.PlanID, item.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("代加工需求已排产或不存在，请刷新后核对")
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.customer_processing_material_reservations
		SET production_plan_id=$2,production_plan_item_id=$3,updated_at=now()
		WHERE request_item_id=$1 AND status='reserved' AND production_plan_id=0 AND production_plan_item_id=0 AND work_order_id=0
	`, schema), item.ProcessingRequestItemID, item.PlanID, item.ID)
	return err
}

func createLegacyProductionPlanItemForGroupTx(
	ctx context.Context,
	tx pgx.Tx,
	schema string,
	planID int64,
	group startRunGroup,
) (productionapp.ProductionPlanItem, error) {
	item, err := createProductionPlanItemForGroupTx(ctx, tx, schema, planID, group)
	if err == nil {
		return item, nil
	}
	if !isProductionBomNotConfiguredError(err) {
		// A present-but-invalid child/default BOM must never be hidden by the
		// legacy compatibility path.
		return productionapp.ProductionPlanItem{}, err
	}
	var hasLegacyBom bool
	if scanErr := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT EXISTS (
			SELECT 1
			FROM %s.product_bom pb
			WHERE pb.product_id=$1
			  AND EXISTS (
			    SELECT 1 FROM %s.product_bom_items item WHERE item.product_id=pb.product_id
			  )
		)
	`, schema, schema), group.ProductID).Scan(&hasLegacyBom); scanErr != nil {
		return productionapp.ProductionPlanItem{}, scanErr
	}
	if !hasLegacyBom {
		return productionapp.ProductionPlanItem{}, err
	}

	if !group.ManualInput {
		group.InputG = group.NeedG
	}
	plan := plannedFinishedInventoryAddition(group.SpecG, group.NeedG)
	run := ProduceRunRow{
		Product:             group.ProductName,
		ProductID:           group.ProductID,
		SpecG:               group.SpecG,
		NeedG:               group.NeedG,
		InputG:              group.InputG,
		BomYieldRate:        1,
		PlanUnits:           plan.Units,
		PlanLooseG:          plan.LooseG,
		OrderNos:            group.OrderNos,
		OperationTemplateID: group.OperationTemplateID,
		Outputs:             group.Outputs,
	}
	materialSnapshot := []byte("[]")
	if group.SpecG > 0 {
		materialSnapshot, err = buildMaterialSnapshotForRunningItemTx(ctx, tx, schema, run)
		if err != nil {
			return productionapp.ProductionPlanItem{}, err
		}
	}
	productionConfigSnapshot, err := loadProductProductionConfigSnapshotForWorkOrderTx(ctx, tx, schema, group.ProductID)
	if err != nil {
		return productionapp.ProductionPlanItem{}, err
	}
	customerProductSnapshot, err := loadCustomerProductSnapshotByOrderNosTx(ctx, tx, schema, group.OrderNos, group.ProductID, group.SpecG)
	if err != nil {
		return productionapp.ProductionPlanItem{}, err
	}
	salesSpecSnapshotJSON, err := freezeProductionPlanSalesSpecSnapshot(
		group.SalesSpecSnapshotJSON,
		group.SalesSpecCount,
		group.PlannedInventoryQty,
	)
	if err != nil {
		return productionapp.ProductionPlanItem{}, err
	}

	var legacyItem productionapp.ProductionPlanItem
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.production_plan_items(
			production_plan_id,product_id,parent_product_id,product_name,spec_g,
			sales_spec_count,inventory_qty_per_sales_unit,inventory_unit,planned_inventory_qty,sales_spec_snapshot_json,
			planned_g,planned_output_g,gap_g,order_nos,
			component_snapshot_json,process_route_snapshot_json,production_config_snapshot_json,
			customer_product_snapshot_json,created_at
		)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb,$11,$12,$13,$14,$15::jsonb,'{}'::jsonb,$16::jsonb,$17::jsonb,now())
		RETURNING id,production_plan_id,product_id,parent_product_id,bom_source_product_id,product_name,spec_g,
		          sales_spec_count::float8,inventory_qty_per_sales_unit::float8,inventory_unit,planned_inventory_qty::float8,
		          COALESCE(sales_spec_snapshot_json,'{}'::jsonb)::text,bom_inherited,
		          planned_g,planned_output_g,gap_g,order_nos,bom_version_id,operation_template_id,process_route_id,
		          COALESCE(component_snapshot_json,'[]'::jsonb)::text,
		          COALESCE(process_route_snapshot_json,'{}'::jsonb)::text,
		          COALESCE(production_config_snapshot_json,'{}'::jsonb)::text,
		          COALESCE(customer_product_snapshot_json,'[]'::jsonb)::text
	`, schema),
		planID, group.ProductID, group.ParentProductID, group.ProductName, group.SpecG,
		group.SalesSpecCount, group.InventoryQtyPerSalesUnit, group.InventoryUnit, group.PlannedInventoryQty, salesSpecSnapshotJSON,
		group.InputG, group.NeedG, group.NeedG, group.OrderNos,
		materialSnapshot, productionConfigSnapshot, customerProductSnapshot,
	).Scan(
		&legacyItem.ID, &legacyItem.PlanID, &legacyItem.ProductID, &legacyItem.ParentProductID,
		&legacyItem.BomSourceProductID, &legacyItem.ProductName, &legacyItem.SpecG,
		&legacyItem.SalesSpecCount, &legacyItem.InventoryQtyPerSalesUnit, &legacyItem.InventoryUnit,
		&legacyItem.PlannedInventoryQty, &legacyItem.SalesSpecSnapshotJSON, &legacyItem.BomInherited,
		&legacyItem.PlannedG, &legacyItem.PlannedOutputG, &legacyItem.GapG, &legacyItem.OrderNos,
		&legacyItem.BomVersionID, &legacyItem.OperationTemplateID, &legacyItem.ProcessRouteID,
		&legacyItem.MaterialSnapshot, &legacyItem.ProcessSnapshotJSON,
		&legacyItem.ProductionConfigSnapshotJSON, &legacyItem.CustomerProductSnapshotJSON,
	); err != nil {
		return productionapp.ProductionPlanItem{}, err
	}
	return legacyItem, nil
}

func createLegacyProductionPlanForStartGroupsTx(ctx context.Context, tx pgx.Tx, schema string, groups []startRunGroup, operator string) (int64, map[string]int64, error) {
	if len(groups) == 0 {
		return 0, nil, nil
	}
	tmpNo := fmt.Sprintf("PP-LEGACY-TMP-%d", time.Now().UnixNano())
	var planID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.production_plans(plan_no,source_type,status,created_by,submitted_by,submitted_at,created_at)
		VALUES($1,'legacy_produce_start','in_progress',$2,$2,now(),now())
		RETURNING id
	`, schema), tmpNo, operator).Scan(&planID); err != nil {
		return 0, nil, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_plans SET plan_no=$2 WHERE id=$1`, schema), planID, productionPlanNo(planID)); err != nil {
		return 0, nil, err
	}
	itemIDs := map[string]int64{}
	for _, group := range groups {
		if group.NeedG <= 0 && group.PlannedInventoryQty <= 0 {
			continue
		}
		item, err := createLegacyProductionPlanItemForGroupTx(ctx, tx, schema, planID, group)
		if err != nil {
			return 0, nil, err
		}
		itemIDs[startRunGroupKey(group)] = item.ID
	}
	return planID, itemIDs, nil
}

func productionPlanTimeFieldColumn(field string) string {
	switch strings.TrimSpace(field) {
	case "submitted_at":
		return "pp.submitted_at"
	case "completed_at":
		return "pp.completed_at"
	default:
		return "pp.created_at"
	}
}

func (r Repository) ListProductionPlans(ctx context.Context, query productionapp.ProductionPlanQuery) ([]productionapp.ProductionPlanRow, error) {
	args := []any{}
	where := "1=1"
	partialView := "false"
	if query.CustomerID > 0 {
		args = append(args, query.CustomerID)
		where += " AND pi.customer_id=$1"
		partialView = fmt.Sprintf("EXISTS (SELECT 1 FROM %s.production_plan_items other WHERE other.production_plan_id=pp.id AND other.customer_id IS DISTINCT FROM $1)", r.schema)
	}
	if strings.TrimSpace(query.Status) != "" {
		args = append(args, strings.TrimSpace(query.Status))
		where += fmt.Sprintf(" AND pp.status=$%d", len(args))
	}
	timeColumn := productionPlanTimeFieldColumn(query.TimeField)
	if strings.TrimSpace(query.From) != "" {
		args = append(args, strings.TrimSpace(query.From))
		where += fmt.Sprintf(" AND %s >= NULLIF($%d,'')::date", timeColumn, len(args))
	}
	if strings.TrimSpace(query.To) != "" {
		args = append(args, strings.TrimSpace(query.To))
		where += fmt.Sprintf(" AND %s < (NULLIF($%d,'')::date + interval '1 day')", timeColumn, len(args))
	}
	args = append(args, query.Limit)
	limitArg := len(args)
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT pp.id,pp.plan_no,pp.source_type,pp.status,COUNT(pi.id)::bigint,%s,
		       pp.created_by,to_char(pp.created_at,'YYYY-MM-DD HH24:MI'),
		       pp.submitted_by,COALESCE(to_char(pp.submitted_at,'YYYY-MM-DD HH24:MI'),''),
		       COALESCE(to_char(pp.completed_at,'YYYY-MM-DD HH24:MI'),''),
		       COALESCE(to_char(pp.cancelled_at,'YYYY-MM-DD HH24:MI'),'')
		FROM %s.production_plans pp
		LEFT JOIN %s.production_plan_items pi ON pi.production_plan_id=pp.id
		WHERE %s
		GROUP BY pp.id
		ORDER BY pp.created_at DESC, pp.id DESC
		LIMIT $%d
	`, partialView, r.schema, r.schema, where, limitArg), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]productionapp.ProductionPlanRow, 0)
	for rows.Next() {
		var row productionapp.ProductionPlanRow
		if err := rows.Scan(
			&row.ID, &row.PlanNo, &row.SourceType, &row.Status, &row.ItemCount, &row.PartialView,
			&row.CreatedBy, &row.CreatedAt, &row.SubmittedBy, &row.SubmittedAt,
			&row.CompletedAt, &row.CancelledAt,
		); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r Repository) GetProductionPlan(ctx context.Context, id int64) (productionapp.ProductionPlanDetail, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	detail, err := loadProductionPlanDetailTx(ctx, tx, r.schema, id)
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	return detail, nil
}

func (r Repository) UpdateProductionPlanItemTargetWarehouse(ctx context.Context, cmd productionapp.UpdateProductionPlanItemTargetWarehouseCommand) (productionapp.ProductionPlanItem, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return productionapp.ProductionPlanItem{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var planStatus string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT status FROM %s.production_plans WHERE id=$1 FOR UPDATE`, r.schema), cmd.ProductionPlanID).Scan(&planStatus); err != nil {
		if err == pgx.ErrNoRows {
			return productionapp.ProductionPlanItem{}, fmt.Errorf("production plan not found")
		}
		return productionapp.ProductionPlanItem{}, err
	}
	if planStatus != "draft" {
		return productionapp.ProductionPlanItem{}, fmt.Errorf("仅草稿生产计划可调整目标仓库")
	}
	var oldWarehouse string
	var itemCustomerID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT target_warehouse,COALESCE(customer_id,0) FROM %s.production_plan_items
		WHERE id=$1 AND production_plan_id=$2 FOR UPDATE
	`, r.schema), cmd.ProductionPlanItemID, cmd.ProductionPlanID).Scan(&oldWarehouse, &itemCustomerID); err != nil {
		if err == pgx.ErrNoRows {
			return productionapp.ProductionPlanItem{}, fmt.Errorf("production plan item not found")
		}
		return productionapp.ProductionPlanItem{}, err
	}
	var warehouseActive bool
	var warehouseCustomerID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT active,COALESCE(customer_id,0) FROM %s.warehouses WHERE code=$1`, r.schema), cmd.TargetWarehouse).Scan(&warehouseActive, &warehouseCustomerID); err != nil {
		if err == pgx.ErrNoRows {
			return productionapp.ProductionPlanItem{}, fmt.Errorf("target warehouse not found: %s", cmd.TargetWarehouse)
		}
		return productionapp.ProductionPlanItem{}, err
	}
	if !warehouseActive {
		return productionapp.ProductionPlanItem{}, fmt.Errorf("target warehouse is inactive: %s", cmd.TargetWarehouse)
	}
	if warehouseCustomerID > 0 && warehouseCustomerID != itemCustomerID {
		return productionapp.ProductionPlanItem{}, fmt.Errorf("target warehouse belongs to another customer")
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.production_plan_items SET target_warehouse=$3
		WHERE id=$1 AND production_plan_id=$2
	`, r.schema), cmd.ProductionPlanItemID, cmd.ProductionPlanID, cmd.TargetWarehouse); err != nil {
		return productionapp.ProductionPlanItem{}, err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Operator, "production_plan_item", &cmd.ProductionPlanItemID,
		"update_target_warehouse", postgresinfra.StrPtr("target_warehouse"), postgresinfra.StrPtr(oldWarehouse), postgresinfra.StrPtr(cmd.TargetWarehouse),
		postgresinfra.AuditMeta{"production_plan_id": cmd.ProductionPlanID}); err != nil {
		return productionapp.ProductionPlanItem{}, err
	}
	items, err := loadProductionPlanItemsTx(ctx, tx, r.schema, cmd.ProductionPlanID)
	if err != nil {
		return productionapp.ProductionPlanItem{}, err
	}
	var updated productionapp.ProductionPlanItem
	for _, item := range items {
		if item.ID == cmd.ProductionPlanItemID {
			updated = item
			break
		}
	}
	if updated.ID <= 0 {
		return productionapp.ProductionPlanItem{}, fmt.Errorf("production plan item not found")
	}
	if err := tx.Commit(ctx); err != nil {
		return productionapp.ProductionPlanItem{}, err
	}
	return updated, nil
}

func loadProductionPlanDetailTx(ctx context.Context, tx pgx.Tx, schema string, id int64) (productionapp.ProductionPlanDetail, error) {
	var detail productionapp.ProductionPlanDetail
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT id,revision,plan_no,source_type,status,created_by,to_char(created_at,'YYYY-MM-DD HH24:MI'),
		       submitted_by,COALESCE(to_char(submitted_at,'YYYY-MM-DD HH24:MI'),''),
		       COALESCE(to_char(completed_at,'YYYY-MM-DD HH24:MI'),''),
		       COALESCE(to_char(cancelled_at,'YYYY-MM-DD HH24:MI'),''),
		       replanned_from_plan_id,replan_note
		FROM %s.production_plans
		WHERE id=$1
	`, schema), id).Scan(
		&detail.ID, &detail.Revision, &detail.PlanNo, &detail.SourceType, &detail.Status,
		&detail.CreatedBy, &detail.CreatedAt, &detail.SubmittedBy,
		&detail.SubmittedAt, &detail.CompletedAt, &detail.CancelledAt,
		&detail.ReplannedFromPlanID, &detail.ReplanNote,
	)
	if err == pgx.ErrNoRows {
		return productionapp.ProductionPlanDetail{}, fmt.Errorf("production plan not found")
	}
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	items, err := loadProductionPlanItemsTx(ctx, tx, schema, id)
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	detail.Items = items
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT supply_graph_json,picking_version FROM %s.production_plans WHERE id=$1`, schema), id).Scan(&detail.SupplyPlan, &detail.PickingVersion); err != nil {
		return detail, err
	}
	splits, err := loadProductionPlanOperationSplitsTx(ctx, tx, schema, id)
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	detail.OperationSplits = splits
	detail.MaterialSummary = aggregateProductionPlanMaterialSummary(items)
	supplyGaps, err := loadProductionPlanSupplyGapsTx(ctx, tx, schema, id)
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	detail.SupplyGaps = supplyGaps
	componentSources, err := loadProductionPlanComponentSourcesTx(ctx, tx, schema, id)
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	detail.ComponentSources = componentSources
	detail.MaterialTransferDocuments, err = loadPlanMaterialTransferDocumentsTx(ctx, tx, schema, id)
	if err != nil {
		return detail, err
	}
	detail.SupplyAllocations, err = loadProductionSupplyAllocationsTx(ctx, tx, schema, id)
	if err != nil {
		return detail, err
	}
	manufacturingPlan, err := loadProductionManufacturingPlanTx(ctx, tx, schema, items, supplyGaps)
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	detail.ManufacturingPlan = manufacturingPlan
	relatedWorkOrders, jobCardCount, err := loadProductionPlanRelatedWorkOrdersTx(ctx, tx, schema, id)
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	if len(relatedWorkOrders) > 0 {
		ids := make([]int64, len(relatedWorkOrders))
		for i, wo := range relatedWorkOrders {
			ids[i] = wo.ID
		}
		dependencies, err := loadWorkOrderDependenciesForIDs(ctx, tx, schema, ids)
		if err != nil {
			return detail, err
		}
		byOrder := map[int64][]productionapp.WorkOrderDependencyRow{}
		for _, dep := range dependencies {
			byOrder[dep.WorkOrderID] = append(byOrder[dep.WorkOrderID], dep)
		}
		for i, wo := range relatedWorkOrders {
			relatedWorkOrders[i].UpstreamDependencies = byOrder[wo.ID]
		}
	}
	detail.RelatedWorkOrders = relatedWorkOrders
	detail.JobCardCount = jobCardCount
	detail.Readiness = productionPlanReadiness(detail)
	detail.DraftToken = productionPlanDraftToken(detail)
	return detail, nil
}

func loadProductionPlanItemsTx(ctx context.Context, tx pgx.Tx, schema string, planID int64) ([]productionapp.ProductionPlanItem, error) {
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT id,production_plan_id,
		       COALESCE(NULLIF(output_type,''),'product'),output_product_id,output_material_id,output_name,output_qty::float8,output_unit,
		       product_id,parent_product_id,bom_spec_id,bom_variant_id,bom_source_product_id,product_name,spec_g,
		       sales_spec_count::float8,inventory_qty_per_sales_unit::float8,inventory_unit,planned_inventory_qty::float8,
		       COALESCE(sales_spec_snapshot_json,'{}'::jsonb)::text,bom_inherited,
		       planned_g,planned_output_g,gap_g,order_nos,
		       bom_version_id,operation_template_id,process_route_id,
		       COALESCE(component_snapshot_json,'[]'::jsonb)::text,
		       COALESCE(process_route_snapshot_json,'{}'::jsonb)::text,
		       COALESCE(production_config_snapshot_json,'{}'::jsonb)::text,
		       COALESCE(customer_product_snapshot_json,'[]'::jsonb)::text,
		       customer_id,target_warehouse,processing_request_item_id,demand_sources_json,
		       replan_status,replaced_by_plan_id,replan_reason
		FROM %s.production_plan_items
		WHERE production_plan_id=$1
		ORDER BY id
	`, schema), planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]productionapp.ProductionPlanItem, 0)
	for rows.Next() {
		var sources []byte
		var item productionapp.ProductionPlanItem
		if err := rows.Scan(
			&item.ID, &item.PlanID,
			&item.OutputType, &item.OutputProductID, &item.OutputMaterialID, &item.OutputName, &item.OutputQty, &item.OutputUnit,
			&item.ProductID, &item.ParentProductID, &item.BomSpecID, &item.BomVariantID, &item.BomSourceProductID, &item.ProductName, &item.SpecG,
			&item.SalesSpecCount, &item.InventoryQtyPerSalesUnit, &item.InventoryUnit, &item.PlannedInventoryQty,
			&item.SalesSpecSnapshotJSON, &item.BomInherited,
			&item.PlannedG, &item.PlannedOutputG, &item.GapG, &item.OrderNos, &item.BomVersionID,
			&item.OperationTemplateID, &item.ProcessRouteID, &item.MaterialSnapshot, &item.ProcessSnapshotJSON,
			&item.ProductionConfigSnapshotJSON, &item.CustomerProductSnapshotJSON,
			&item.CustomerID, &item.TargetWarehouse, &item.ProcessingRequestItemID, &sources,
			&item.ReplanStatus, &item.ReplacedByPlanID, &item.ReplanReason,
		); err != nil {
			return nil, err
		}
		if item.OutputType == "product" {
			if item.OutputProductID <= 0 {
				item.OutputProductID = item.ProductID
			}
			if strings.TrimSpace(item.OutputName) == "" {
				item.OutputName = item.ProductName
			}
		}
		if item.BomInherited {
			item.BomSource = "parent"
		} else {
			item.BomSource = "sku"
		}
		_ = json.Unmarshal(sources, &item.DemandSources)
		out = append(out, item)
	}
	return out, rows.Err()
}

func loadProductionPlanOperationSplitsTx(ctx context.Context, tx pgx.Tx, schema string, planID int64) ([]productionapp.ProductionPlanOperationSplit, error) {
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT id,production_plan_id,production_plan_item_id,operation_seq,operation_id,operation,
		       workstation_id,workstation,workstation_capacity_id,workstation_capacity_name,
		       COALESCE(batch_size_qty,0)::float8,COALESCE(batch_size_unit,''),standard_minutes,
		       COALESCE(hourly_rate,0)::float8,COALESCE(NULLIF(cost_method,''),'time'),
		       COALESCE(piece_rate,0)::float8,planned_batch_count,COALESCE(planned_qty,0)::float8,
		       planned_qty_g,planned_minutes,COALESCE(planned_operation_cost,0)::float8,note,COALESCE(scheduling_mode,'batch'),COALESCE(throughput_per_hour,0)::float8,planned_seconds,custom_batch_size_qty::float8
		FROM %s.production_plan_operation_splits
		WHERE production_plan_id=$1
		ORDER BY production_plan_item_id, operation_seq, id
	`, schema), planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]productionapp.ProductionPlanOperationSplit, 0)
	for rows.Next() {
		var row productionapp.ProductionPlanOperationSplit
		if err := rows.Scan(
			&row.ID, &row.ProductionPlanID, &row.ProductionPlanItemID, &row.OperationSeq, &row.OperationID, &row.Operation,
			&row.WorkstationID, &row.Workstation, &row.WorkstationCapacityID, &row.WorkstationCapacityName,
			&row.BatchSizeQty, &row.BatchSizeUnit, &row.StandardMinutes, &row.HourlyRate, &row.CostMethod, &row.PieceRate, &row.PlannedBatchCount, &row.PlannedQty,
			&row.PlannedQtyG, &row.PlannedMinutes, &row.PlannedOperationCost, &row.Note, &row.SchedulingMode, &row.ThroughputPerHour, &row.PlannedSeconds, &row.CustomBatchSizeQty,
		); err != nil {
			return nil, err
		}
		row.CostEstimateAvailable = row.SchedulingMode != "quantity" || row.CostMethod == "piece" || row.ThroughputPerHour > 0
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r Repository) SaveProductionPlanOperationSplits(ctx context.Context, cmd productionapp.SaveProductionPlanOperationSplitsCommand) ([]productionapp.ProductionPlanOperationSplit, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var status string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT status FROM %s.production_plans WHERE id=$1 FOR UPDATE`, r.schema), cmd.ID).Scan(&status); err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("production plan not found")
		}
		return nil, err
	}
	if status != "draft" {
		return nil, fmt.Errorf("production plan must be draft to edit operation splits")
	}
	out, err := replaceProductionPlanOperationSplitsTx(ctx, tx, r.schema, cmd.ID, cmd.Items, true)
	if err != nil {
		return nil, err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Operator, "production_plan", &cmd.ID, "save_operation_splits", postgresinfra.StrPtr("operation_splits"), nil, postgresinfra.StrPtr(fmt.Sprintf("%d", len(cmd.Items))), postgresinfra.AuditMeta{"split_count": len(cmd.Items), "operation_splits": out}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

func assignDefaultLeadsToPendingJobCardsTx(ctx context.Context, tx pgx.Tx, schema string, workOrderID int64) (map[int64]productionapp.ScheduleEmployee, error) {
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT DISTINCT ON (oe.operation_id) oe.operation_id,e.id,e.name,e.active
		FROM %s.manufacturing_operation_employees oe
		JOIN %s.manufacturing_operations o ON o.id=oe.operation_id AND o.status='active'
		JOIN %s.company_employees e ON e.id=oe.employee_id AND e.active=true
		WHERE oe.default_role='lead'
		ORDER BY oe.operation_id,e.id
	`, schema, schema, schema))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	leads := map[int64]productionapp.ScheduleEmployee{}
	for rows.Next() {
		var operationID int64
		var employee productionapp.ScheduleEmployee
		if err := rows.Scan(&operationID, &employee.ID, &employee.Name, &employee.Active); err != nil {
			return nil, err
		}
		leads[operationID] = employee
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for operationID, employee := range leads {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.job_cards
			SET assigned_employee_id=$3,assigned_to=$4,assigned_employee_name=$4
			WHERE work_order_id=$1 AND operation_id=$2 AND status IN ('pending','ready','released')
			  AND assigned_employee_id=0 AND COALESCE(assigned_to,'')=''
		`, schema), workOrderID, operationID, employee.ID, employee.Name); err != nil {
			return nil, err
		}
	}
	return leads, nil
}

func replaceProductionPlanOperationSplitsTx(ctx context.Context, tx pgx.Tx, schema string, planID int64, requested []productionapp.ProductionPlanOperationSplit, ackSupplyRecheck bool) ([]productionapp.ProductionPlanOperationSplit, error) {
	previous, err := loadProductionPlanOperationSplitsTx(ctx, tx, schema, planID)
	if err != nil {
		return nil, err
	}
	needsReview := map[int64]bool{}
	for _, row := range previous {
		if strings.Contains(row.Note, supplyRecheckMarker) {
			needsReview[row.ProductionPlanItemID] = true
		}
	}
	itemRows, err := loadProductionPlanItemsTx(ctx, tx, schema, planID)
	if err != nil {
		return nil, err
	}
	itemByID := map[int64]productionapp.ProductionPlanItem{}
	for _, item := range itemRows {
		itemByID[item.ID] = item
	}
	preparedItems := make([]productionapp.ProductionPlanOperationSplit, 0, len(requested))
	for _, item := range requested {
		item.Note = strings.ReplaceAll(item.Note, supplyRecheckMarker, "")
		if needsReview[item.ProductionPlanItemID] && !ackSupplyRecheck {
			item.Note += supplyRecheckMarker
		}
		planItem, ok := itemByID[item.ProductionPlanItemID]
		if !ok {
			return nil, fmt.Errorf("production_plan_item_id does not belong to production plan")
		}
		item, err = prepareOperationSplitForSaveTx(ctx, tx, schema, item, planID, item.ProductionPlanItemID, planItem.SpecG, planItem.SalesSpecCount, productionPlanItemOutputTargetG(planItem))
		if err != nil {
			return nil, err
		}
		preparedItems = append(preparedItems, item)
	}
	for itemID, splits := range productionPlanSplitsByItem(preparedItems) {
		if err := validateProductionPlanOperationSplitIdentities(itemByID[itemID], splits); err != nil {
			return nil, err
		}
		if err := validateProcessingStationsTx(ctx, tx, schema, itemByID[itemID], splits); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s.production_plan_operation_splits WHERE production_plan_id=$1`, schema), planID); err != nil {
		return nil, err
	}
	for _, item := range preparedItems {
		if err := insertProductionPlanOperationSplitTx(ctx, tx, schema, item); err != nil {
			return nil, err
		}
	}
	out, err := loadProductionPlanOperationSplitsTx(ctx, tx, schema, planID)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (r Repository) PreviewProductionPlanOperationSplits(ctx context.Context, cmd productionapp.PreviewProductionPlanOperationSplitsCommand) (productionapp.ProductionPlanOperationSplitPreview, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return productionapp.ProductionPlanOperationSplitPreview{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var exists int
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT 1 FROM %s.production_plans WHERE id=$1`, r.schema), cmd.ID).Scan(&exists); err != nil {
		if err == pgx.ErrNoRows {
			return productionapp.ProductionPlanOperationSplitPreview{}, fmt.Errorf("production plan not found")
		}
		return productionapp.ProductionPlanOperationSplitPreview{}, err
	}
	itemRows, err := loadProductionPlanItemsTx(ctx, tx, r.schema, cmd.ID)
	if err != nil {
		return productionapp.ProductionPlanOperationSplitPreview{}, err
	}
	itemByID := map[int64]productionapp.ProductionPlanItem{}
	for _, item := range itemRows {
		itemByID[item.ID] = item
	}
	splits := make([]productionapp.ProductionPlanOperationSplit, 0, len(cmd.Items))
	for _, item := range cmd.Items {
		planItem, ok := itemByID[item.ProductionPlanItemID]
		if !ok {
			return productionapp.ProductionPlanOperationSplitPreview{}, fmt.Errorf("production_plan_item_id does not belong to production plan")
		}
		prepared, err := prepareOperationSplitForSaveTx(ctx, tx, r.schema, item, cmd.ID, item.ProductionPlanItemID, planItem.SpecG, planItem.SalesSpecCount, productionPlanItemOutputTargetG(planItem))
		if err != nil {
			return productionapp.ProductionPlanOperationSplitPreview{}, err
		}
		splits = append(splits, prepared)
	}
	for itemID, itemSplits := range productionPlanSplitsByItem(splits) {
		if err := validateProductionPlanOperationSplitIdentities(itemByID[itemID], itemSplits); err != nil {
			return productionapp.ProductionPlanOperationSplitPreview{}, err
		}
	}
	return previewProductionPlanOperationSplits(itemRows, splits), nil
}

func (r Repository) SaveWorkOrderOperationSplits(ctx context.Context, cmd productionapp.SaveWorkOrderOperationSplitsCommand) (productionapp.WorkOrderOperationSplitsResult, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return productionapp.WorkOrderOperationSplitsResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockReceiptWorkOrderTx(ctx, tx, r.schema, cmd.ID); err != nil {
		return productionapp.WorkOrderOperationSplitsResult{}, err
	}
	wo, err := loadWorkOrderForOperationSplitTx(ctx, tx, r.schema, cmd.ID)
	if err != nil {
		return productionapp.WorkOrderOperationSplitsResult{}, err
	}
	if wo.Status != "released" || wo.RunningItemID > 0 {
		return productionapp.WorkOrderOperationSplitsResult{}, fmt.Errorf("work order must be released to edit operation splits")
	}
	var nonPendingCount int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM %s.job_cards WHERE work_order_id=$1 AND status<>'pending'`, r.schema), wo.ID).Scan(&nonPendingCount); err != nil {
		return productionapp.WorkOrderOperationSplitsResult{}, err
	}
	if nonPendingCount > 0 {
		return productionapp.WorkOrderOperationSplitsResult{}, fmt.Errorf("work order job cards must be pending to edit operation splits")
	}

	splits := make([]productionapp.ProductionPlanOperationSplit, 0, len(cmd.Items))
	for _, item := range cmd.Items {
		item, err = prepareOperationSplitForSaveTx(ctx, tx, r.schema, item, wo.ProductionPlanID, wo.ProductionPlanItemID, wo.SpecG, wo.SalesSpecCount, wo.PlannedOutputG)
		if err != nil {
			return productionapp.WorkOrderOperationSplitsResult{}, err
		}
		splits = append(splits, item)
	}
	basis := productionapp.ProductionPlanItem{
		ID:                  wo.ProductionPlanItemID,
		ProductName:         wo.ProductName,
		SalesSpecCount:      wo.SalesSpecCount,
		PlannedG:            wo.PlannedG,
		PlannedOutputG:      wo.PlannedOutputG,
		ProcessSnapshotJSON: wo.ProcessSnapshotJSON,
	}
	if basis.ID > 0 {
		if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT output_type,inventory_unit,sales_spec_snapshot_json::text FROM %s.production_plan_items WHERE id=$1", r.schema), basis.ID).Scan(&basis.OutputType, &basis.InventoryUnit, &basis.SalesSpecSnapshotJSON); err != nil {
			return productionapp.WorkOrderOperationSplitsResult{}, err
		}
		wo.OutputType, wo.InventoryUnit, wo.SalesSpecSnapshotJSON = basis.OutputType, basis.InventoryUnit, basis.SalesSpecSnapshotJSON
	}
	if err := validateProductionPlanOperationSplitCoverage(basis, splits); err != nil {
		return productionapp.WorkOrderOperationSplitsResult{}, err
	}
	if err := validateProcessingStationsTx(ctx, tx, r.schema, basis, splits); err != nil {
		return productionapp.WorkOrderOperationSplitsResult{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s.job_cards WHERE work_order_id=$1`, r.schema), wo.ID); err != nil {
		return productionapp.WorkOrderOperationSplitsResult{}, err
	}
	if wo.ProductionPlanID > 0 && wo.ProductionPlanItemID > 0 {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s.production_plan_operation_splits WHERE production_plan_id=$1 AND production_plan_item_id=$2`, r.schema), wo.ProductionPlanID, wo.ProductionPlanItemID); err != nil {
			return productionapp.WorkOrderOperationSplitsResult{}, err
		}
		for _, split := range splits {
			if err := insertProductionPlanOperationSplitTx(ctx, tx, r.schema, split); err != nil {
				return productionapp.WorkOrderOperationSplitsResult{}, err
			}
		}
	}
	cards, err := createPendingJobCardsForWorkOrderTx(ctx, tx, r.schema, wo.ID, wo.ProcessSnapshotJSON, wo.OperationTemplateID, wo.PlannedG, wo.SalesSpecCount, splits)
	if err != nil {
		return productionapp.WorkOrderOperationSplitsResult{}, err
	}
	summary := operationRowsJSON(cards)
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.work_orders SET operation_summary_json=$2::jsonb WHERE id=$1`, r.schema), wo.ID, summary); err != nil {
		return productionapp.WorkOrderOperationSplitsResult{}, err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Operator, "work_order", &wo.ID, "save_operation_splits", postgresinfra.StrPtr("operation_splits"), nil, postgresinfra.StrPtr(fmt.Sprintf("%d", len(splits))), postgresinfra.AuditMeta{"split_count": len(splits), "operation_splits": splits}); err != nil {
		return productionapp.WorkOrderOperationSplitsResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return productionapp.WorkOrderOperationSplitsResult{}, err
	}
	wo.OperationSummaryJSON = summary
	return productionapp.WorkOrderOperationSplitsResult{WorkOrder: wo, JobCards: cards}, nil
}

func loadWorkOrderForOperationSplitTx(ctx context.Context, tx pgx.Tx, schema string, id int64) (productionapp.WorkOrderRow, error) {
	var row productionapp.WorkOrderRow
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT id,work_order_no,running_item_id,production_plan_id,production_plan_item_id,batch_id,product_id,product_name,spec_g,
		       COALESCE(sales_spec_count,0)::float8,planned_g,planned_output_g,order_nos,status,bom_version_id,operation_template_id,process_template_id,process_template_name,
		       COALESCE(process_snapshot_json,'{}'::jsonb)::text
		FROM %s.work_orders
		WHERE id=$1
		FOR UPDATE
	`, schema), id).Scan(&row.ID, &row.WorkOrderNo, &row.RunningItemID, &row.ProductionPlanID, &row.ProductionPlanItemID, &row.BatchID, &row.ProductID, &row.ProductName, &row.SpecG, &row.SalesSpecCount, &row.PlannedG, &row.PlannedOutputG, &row.OrderNos, &row.Status, &row.BomVersionID, &row.OperationTemplateID, &row.ProcessTemplateID, &row.ProcessTemplateName, &row.ProcessSnapshotJSON)
	if err == pgx.ErrNoRows {
		return productionapp.WorkOrderRow{}, fmt.Errorf("work order not found")
	}
	return row, err
}

func prepareOperationSplitForSaveTx(ctx context.Context, tx pgx.Tx, schema string, item productionapp.ProductionPlanOperationSplit, productionPlanID int64, productionPlanItemID int64, specG int64, salesSpecCount float64, outputTargetG int64) (productionapp.ProductionPlanOperationSplit, error) {
	snapshot, err := loadWorkstationCapacitySnapshotForSplitTx(ctx, tx, schema, item.WorkstationCapacityID)
	if err != nil {
		return productionapp.ProductionPlanOperationSplit{}, err
	}
	item.ProductionPlanID = productionPlanID
	item.ProductionPlanItemID = productionPlanItemID
	item.WorkstationID = snapshot.WorkstationID
	item.Workstation = snapshot.Workstation
	item.WorkstationCapacityName = snapshot.WorkstationCapacityName
	item.SchedulingMode = snapshot.SchedulingMode
	item.ThroughputPerHour = snapshot.ThroughputPerHour
	item.BatchSizeQty = snapshot.BatchSizeQty
	if item.CustomBatchSizeQty != nil {
		customQty := *item.CustomBatchSizeQty
		if item.SchedulingMode != "batch" {
			return productionapp.ProductionPlanOperationSplit{}, fmt.Errorf("只有整批安排支持自定义每批数量")
		}
		if err := productionapp.ValidateCustomBatchSizeQty(customQty); err != nil {
			return productionapp.ProductionPlanOperationSplit{}, err
		}
		customQty = roundProductionPlanQuantity(customQty)
		if customQty <= 0 {
			return productionapp.ProductionPlanOperationSplit{}, fmt.Errorf("自定义每批数量必须大于零")
		}
		item.CustomBatchSizeQty = &customQty
		item.BatchSizeQty = customQty
		if item.PlannedBatchCount > 0 {
			// Explicit custom batches own their total, even when a reread includes an old projection.
			item.PlannedQty = 0
		}
	}
	item.BatchSizeUnit = snapshot.BatchSizeUnit
	item.StandardMinutes = snapshot.StandardMinutes
	item.HourlyRate = snapshot.HourlyRate
	item.CostMethod = snapshot.CostMethod
	item.PieceRate = snapshot.PieceRate
	item.PlannedOperationCost = 0
	if item.SchedulingMode != "quantity" && item.BatchSizeQty <= 0 {
		return productionapp.ProductionPlanOperationSplit{}, fmt.Errorf("产能每批数量必须大于零")
	}
	if item.PlannedQty < 0 || item.PlannedBatchCount < 0 || (item.PlannedQty <= 0 && item.PlannedBatchCount <= 0) {
		return productionapp.ProductionPlanOperationSplit{}, fmt.Errorf("产量或正整数批次数必填")
	}
	if item.SchedulingMode == "quantity" && (item.PlannedQty <= 0 || item.PlannedBatchCount != 0) {
		return productionapp.ProductionPlanOperationSplit{}, fmt.Errorf("按数量安排时必须填写正数数量")
	}
	{
		// Resolve the operation from the frozen task before validating current workstation applicability.
		operationID, operationName := item.OperationID, strings.TrimSpace(item.Operation)
		if productionPlanItemID > 0 {
			var raw string
			if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT process_route_snapshot_json::text FROM %s.production_plan_items WHERE id=$1", schema), productionPlanItemID).Scan(&raw); err != nil {
				return productionapp.ProductionPlanOperationSplit{}, err
			}
			for _, op := range operationsFromProcessSnapshot(raw) {
				if (item.OperationSeq > 0 && op.Seq == item.OperationSeq) || (item.OperationSeq == 0 && operationID > 0 && op.OperationID == operationID) || (item.OperationSeq == 0 && operationID == 0 && op.Operation == operationName) {
					operationID, operationName = op.OperationID, op.Operation
					var execution struct {
						ReportingType string `json:"reporting_type"`
					}
					if err := json.Unmarshal([]byte(op.ExecutionJSON), &execution); err != nil && op.ExecutionJSON != "" {
						return productionapp.ProductionPlanOperationSplit{}, fmt.Errorf("工序报工类型无效")
					}
					if err := validateSchedulingModeForReporting(execution.ReportingType, item.SchedulingMode, item.BatchSizeUnit); err != nil {
						return productionapp.ProductionPlanOperationSplit{}, err
					}
					break
				}
			}
		}
		var applicable bool
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(
            SELECT 1 FROM %s.manufacturing_workstation_operations wo JOIN %s.manufacturing_operations o ON o.id=wo.operation_id
            WHERE wo.workstation_id=$1 AND (($2::bigint>0 AND o.id=$2) OR ($2::bigint=0 AND o.name=$3)))`, schema, schema), item.WorkstationID, operationID, operationName).Scan(&applicable); err != nil {
			return productionapp.ProductionPlanOperationSplit{}, err
		}
		if !applicable {
			return productionapp.ProductionPlanOperationSplit{}, fmt.Errorf("工位已不适用于当前工序，请重新选择")
		}
		// Never trust client-provided capacity/quantity projections in batch mode.
		if item.SchedulingMode != "quantity" {
			item.PlannedQtyG = 0
		}
	}
	return plannedCapacitySplitMetricsWithBasis(item, specG, salesSpecCount, outputTargetG), nil
}

func validateSchedulingModeForReporting(reporting, mode, unit string) error {
	switch reporting {
	case "batch":
		if mode != "batch" {
			return fmt.Errorf("批次加工工序需要整批安排的产能")
		}
	case "incoming", "piece":
		if mode != "quantity" {
			return fmt.Errorf("来料或按件加工工序需要按数量安排的产能")
		}
		if reporting == "incoming" && productionCapacityUnitKind(unit) != "weight" {
			return fmt.Errorf("来料加工需要重量单位")
		}
		if reporting == "piece" && productionCapacityUnitKind(unit) != "count" {
			return fmt.Errorf("按件加工需要计数单位")
		}
	}
	return nil
}

func insertProductionPlanOperationSplitTx(ctx context.Context, tx pgx.Tx, schema string, item productionapp.ProductionPlanOperationSplit) error {
	_, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.production_plan_operation_splits(
			production_plan_id,production_plan_item_id,operation_seq,operation_id,operation,
			workstation_id,workstation,workstation_capacity_id,workstation_capacity_name,
			batch_size_qty,batch_size_unit,standard_minutes,hourly_rate,cost_method,piece_rate,
			planned_batch_count,planned_qty,planned_qty_g,planned_minutes,planned_operation_cost,note,scheduling_mode,throughput_per_hour,planned_seconds,custom_batch_size_qty,created_at,updated_at
		)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,now(),now())
	`, schema), item.ProductionPlanID, item.ProductionPlanItemID, item.OperationSeq, item.OperationID, item.Operation,
		item.WorkstationID, item.Workstation, item.WorkstationCapacityID, item.WorkstationCapacityName,
		item.BatchSizeQty, item.BatchSizeUnit, item.StandardMinutes, item.HourlyRate, item.CostMethod, item.PieceRate,
		item.PlannedBatchCount, item.PlannedQty, item.PlannedQtyG, item.PlannedMinutes, item.PlannedOperationCost, item.Note, item.SchedulingMode, item.ThroughputPerHour, item.PlannedSeconds, item.CustomBatchSizeQty)
	return err
}

type productionPlanCapacitySnapshot struct {
	SchedulingMode          string
	ThroughputPerHour       float64
	WorkstationID           int64
	Workstation             string
	WorkstationCapacityName string
	BatchSizeQty            float64
	BatchSizeUnit           string
	StandardMinutes         int
	HourlyRate              float64
	CostMethod              string
	PieceRate               float64
}

func loadWorkstationCapacitySnapshotForSplitTx(ctx context.Context, tx pgx.Tx, schema string, id int64) (productionPlanCapacitySnapshot, error) {
	var row productionPlanCapacitySnapshot
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT c.workstation_id,COALESCE(w.name,''),c.name,
		       COALESCE(c.batch_size_qty,0)::float8,COALESCE(c.batch_size_unit,''),
		       c.standard_minutes,COALESCE(NULLIF(w.hourly_rate,0), c.hourly_rate, 0)::float8,
		       COALESCE(NULLIF(c.cost_method,''),'time'),COALESCE(c.piece_rate,0)::float8,COALESCE(c.scheduling_mode,'batch'),COALESCE(c.throughput_per_hour,0)::float8
		FROM %s.manufacturing_workstation_capacities c
		LEFT JOIN %s.manufacturing_workstations w ON w.id=c.workstation_id
		WHERE c.id=$1 AND c.status='active' AND w.status='active'
	`, schema, schema), id).Scan(&row.WorkstationID, &row.Workstation, &row.WorkstationCapacityName, &row.BatchSizeQty, &row.BatchSizeUnit, &row.StandardMinutes, &row.HourlyRate, &row.CostMethod, &row.PieceRate, &row.SchedulingMode, &row.ThroughputPerHour)
	if err == pgx.ErrNoRows {
		return productionPlanCapacitySnapshot{}, fmt.Errorf("workstation capacity not found or inactive")
	}
	return row, err
}

func plannedCapacitySplitMetrics(split productionapp.ProductionPlanOperationSplit, specG ...int64) productionapp.ProductionPlanOperationSplit {
	itemSpecG := int64(0)
	if len(specG) > 0 {
		itemSpecG = specG[0]
	}
	return plannedCapacitySplitMetricsWithBasis(split, itemSpecG, 0, 0)
}

func plannedCapacitySplitMetricsWithBasis(split productionapp.ProductionPlanOperationSplit, itemSpecG int64, salesSpecCount float64, targetG int64) productionapp.ProductionPlanOperationSplit {
	if split.SchedulingMode == "quantity" {
		split.PlannedQty = roundProductionPlanQuantity(split.PlannedQty)
		split.PlannedQtyG = plannedCapacitySplitQtyProjection(split.PlannedQty, split.BatchSizeUnit, itemSpecG, salesSpecCount, targetG)
		split.PlannedBatchCount = 0
		split.PlannedMinutes = 0
		split.PlannedSeconds = nil
		split.CostEstimateAvailable = normalizeProductionCostMethod(split.CostMethod) == "piece" || split.ThroughputPerHour > 0
		split.PlannedOperationCost = 0
		if split.ThroughputPerHour > 0 {
			hours := split.PlannedQty / split.ThroughputPerHour
			seconds := math.Round(hours*3600*1000000) / 1000000
			split.PlannedSeconds = &seconds
			split.PlannedMinutes = int(math.Ceil(hours * 60))
			if normalizeProductionCostMethod(split.CostMethod) != "piece" {
				split.PlannedOperationCost = roundProductionPlanMoney(hours * split.HourlyRate)
			}
		}
		if normalizeProductionCostMethod(split.CostMethod) == "piece" {
			split.PlannedOperationCost = roundProductionPlanMoney(split.PlannedQty * split.PieceRate)
		}
		return split
	}

	if split.PlannedQty <= 0 && split.PlannedBatchCount > 0 && split.BatchSizeQty > 0 {
		split.PlannedQty = split.BatchSizeQty * float64(split.PlannedBatchCount)
	}
	if split.PlannedQty > 0 {
		split.PlannedQty = roundProductionPlanQuantity(split.PlannedQty)
		split.PlannedQtyG = plannedCapacitySplitQtyProjection(split.PlannedQty, split.BatchSizeUnit, itemSpecG, salesSpecCount, targetG)
	}
	if split.PlannedQty > 0 && split.BatchSizeQty > 0 {
		split.PlannedBatchCount = int(math.Ceil(split.PlannedQty/split.BatchSizeQty - 1e-9))
	}
	if split.PlannedBatchCount > 0 && split.StandardMinutes > 0 {
		split.PlannedMinutes = split.PlannedBatchCount * split.StandardMinutes
	}
	split.CostMethod = normalizeProductionCostMethod(split.CostMethod)
	if split.CostMethod == "piece" {
		split.PlannedOperationCost = 0
		if split.PlannedQty > 0 && split.PieceRate > 0 {
			split.PlannedOperationCost = roundProductionPlanMoney(split.PlannedQty * split.PieceRate)
		}
	} else if split.PlannedMinutes > 0 && split.HourlyRate > 0 {
		split.PlannedOperationCost = roundProductionPlanMoney(float64(split.PlannedMinutes) / 60 * split.HourlyRate)
	}
	return split
}

func normalizeProductionCostMethod(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), "piece") {
		return "piece"
	}
	return "time"
}

func plannedCapacitySplitQtyG(qty float64, unit string, specG ...int64) int64 {
	itemSpecG := int64(0)
	if len(specG) > 0 {
		itemSpecG = specG[0]
	}
	return plannedCapacitySplitQtyProjection(qty, unit, itemSpecG, 0, 0)
}

func plannedCapacitySplitQtyProjection(qty float64, unit string, itemSpecG int64, salesSpecCount float64, targetG int64) int64 {
	if factor := productionWeightUnitGrams(unit); factor > 0 {
		return int64(math.Round(qty * factor))
	}
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "件", "个", "袋", "盒", "包", "条", "unit", "units", "pc", "pcs", "piece", "pieces":
		if salesSpecCount > 0 && targetG > 0 {
			return int64(math.Round(qty * float64(targetG) / salesSpecCount))
		}
		if itemSpecG <= 0 {
			return 0
		}
		return int64(math.Round(qty * float64(itemSpecG)))
	default:
		return 0
	}
}

func productionCapacityUnitKind(unit string) string {
	if productionWeightUnitGrams(unit) > 0 {
		return "weight"
	}
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "件", "个", "袋", "盒", "包", "条", "unit", "units", "pc", "pcs", "piece", "pieces":
		return "count"
	default:
		return ""
	}
}

func roundProductionPlanMoney(v float64) float64 {
	return math.Round(v*100) / 100
}

func roundProductionPlanQuantity(v float64) float64 {
	return math.Round(v*10000) / 10000
}

func productionPlanSplitsByItem(splits []productionapp.ProductionPlanOperationSplit) map[int64][]productionapp.ProductionPlanOperationSplit {
	out := map[int64][]productionapp.ProductionPlanOperationSplit{}
	for _, split := range splits {
		out[split.ProductionPlanItemID] = append(out[split.ProductionPlanItemID], split)
	}
	return out
}

func previewProductionPlanOperationSplits(items []productionapp.ProductionPlanItem, splits []productionapp.ProductionPlanOperationSplit) productionapp.ProductionPlanOperationSplitPreview {
	splitsByItem := productionPlanSplitsByItem(splits)
	coverageRows := make([]productionapp.ProductionPlanOperationSplitCoverageRow, 0)
	itemFactors := map[int64]float64{}
	var requiredG int64
	var arrangedG int64
	for _, item := range items {
		itemInputRequiredG := productionPlanItemTargetG(item)
		requiredG += itemInputRequiredG
		itemSplits := splitsByItem[item.ID]
		ops := productionPlanPreviewOperations(item, itemSplits)
		itemFactor := 0.0
		if len(ops) > 0 {
			itemFactor = math.Inf(1)
			for _, op := range ops {
				opRequiredG, opArrangedG, opFactor := productionPlanPreviewOperationCoverage(item, op, itemSplits)
				opRequiredQty, opArrangedQty, opUnit := productionPlanPreviewOperationNativeCoverage(item, op, itemSplits, opRequiredG, opArrangedG)
				if opFactor < itemFactor {
					itemFactor = opFactor
				}
				coverageRows = append(coverageRows, productionapp.ProductionPlanOperationSplitCoverageRow{
					ProductionPlanItemID: item.ID,
					ProductName:          item.ProductName,
					OperationSeq:         op.Seq,
					OperationID:          op.OperationID,
					Operation:            strings.TrimSpace(op.Operation),
					RequiredG:            opRequiredG,
					ArrangedG:            opArrangedG,
					DiffG:                opArrangedG - opRequiredG,
					RequiredQty:          opRequiredQty,
					ArrangedQty:          opArrangedQty,
					DiffQty:              roundProductionPlanQuantity(opArrangedQty - opRequiredQty),
					Unit:                 opUnit,
					Status:               productionPlanPreviewQuantityStatus(opRequiredQty, opArrangedQty),
				})
			}
			if math.IsInf(itemFactor, 1) {
				itemFactor = 0
			}
		} else {
			allArrangedG := productionPlanPreviewAllSplitArrangedG(itemSplits)
			if itemInputRequiredG > 0 {
				itemFactor = float64(allArrangedG) / float64(itemInputRequiredG)
			}
		}
		itemArrangedG := int64(math.Round(float64(itemInputRequiredG) * itemFactor))
		arrangedG += itemArrangedG
		if itemInputRequiredG > 0 {
			itemFactors[item.ID] = itemFactor
		}
	}
	warnings := make([]string, 0)
	for _, row := range coverageRows {
		if warning := productionPlanCapacityVarianceWarning(row); warning != "" {
			warnings = append(warnings, warning)
		}
	}
	return productionapp.ProductionPlanOperationSplitPreview{
		CoverageSummary: productionapp.ProductionPlanOperationSplitCoverageSummary{
			RequiredG: requiredG,
			ArrangedG: arrangedG,
			DiffG:     arrangedG - requiredG,
			Status:    productionPlanPreviewStatus(requiredG, arrangedG),
		},
		OperationCoverage: coverageRows,
		MaterialSummary:   previewProductionPlanMaterialSummary(items, itemFactors),
		Warnings:          warnings,
	}
}

func productionPlanCapacityVarianceWarning(row productionapp.ProductionPlanOperationSplitCoverageRow) string {
	if row.ArrangedQty <= 0 || (row.Status != "short" && row.Status != "over") {
		return ""
	}
	direction := "不足"
	if row.Status == "over" {
		direction = "超排"
	}
	return fmt.Sprintf("%s · 工序“%s”%s%g%s，仅供核对，不影响继续", row.ProductName, row.Operation, direction, math.Abs(row.DiffQty), row.Unit)
}

func productionPlanItemTargetG(item productionapp.ProductionPlanItem) int64 {
	switch {
	case item.PlannedG > 0:
		return item.PlannedG
	case item.PlannedOutputG > 0:
		return item.PlannedOutputG
	case item.GapG > 0:
		return item.GapG
	default:
		return 0
	}
}

func productionPlanItemOutputTargetG(item productionapp.ProductionPlanItem) int64 {
	if item.PlannedOutputG > 0 {
		return item.PlannedOutputG
	}
	if item.PlannedInventoryQty > 0 {
		if grams := productiondomain.InventoryQuantityToLegacyGrams(item.PlannedInventoryQty, item.InventoryUnit); grams > 0 {
			return grams
		}
	}
	if item.SalesSpecCount > 0 && item.InventoryQtyPerSalesUnit > 0 {
		inventoryQty := productiondomain.SalesSpecCountToInventoryQuantity(item.SalesSpecCount, item.InventoryQtyPerSalesUnit)
		if grams := productiondomain.InventoryQuantityToLegacyGrams(inventoryQty, item.InventoryUnit); grams > 0 {
			return grams
		}
	}
	if item.SalesSpecCount > 0 && item.SpecG > 0 {
		return int64(math.Round(item.SalesSpecCount * float64(item.SpecG)))
	}
	return productionPlanItemTargetG(item)
}

func productionPlanPreviewOperations(item productionapp.ProductionPlanItem, splits []productionapp.ProductionPlanOperationSplit) []processSnapshotOperation {
	ops := operationsFromProcessSnapshot(item.ProcessSnapshotJSON)
	if len(ops) > 0 {
		return ops
	}
	seen := map[string]bool{}
	out := make([]processSnapshotOperation, 0)
	for _, split := range splits {
		key := fmt.Sprintf("%d:%d:%s", split.OperationSeq, split.OperationID, strings.TrimSpace(split.Operation))
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, processSnapshotOperation{Seq: split.OperationSeq, OperationID: split.OperationID, Operation: strings.TrimSpace(split.Operation)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Seq == out[j].Seq {
			return out[i].Operation < out[j].Operation
		}
		return out[i].Seq < out[j].Seq
	})
	return out
}

func productionPlanPreviewOperationCoverage(item productionapp.ProductionPlanItem, op processSnapshotOperation, splits []productionapp.ProductionPlanOperationSplit) (int64, int64, float64) {
	matches := operationSplitsForSnapshotOperation(op, splits)
	for _, split := range matches {
		if productionCapacityUnitKind(split.BatchSizeUnit) != "count" {
			continue
		}
		requiredG := productionPlanItemOutputTargetG(item)
		requiredCount := productionPlanItemCountTarget(item)
		if requiredCount <= 0 || requiredG <= 0 {
			return requiredG, 0, 0
		}
		arrangedCount := 0.0
		for _, row := range matches {
			if productionCapacityUnitKind(row.BatchSizeUnit) == "count" {
				arrangedCount += math.Max(0, row.PlannedQty)
			}
		}
		factor := arrangedCount / requiredCount
		return requiredG, int64(math.Round(float64(requiredG) * factor)), factor
	}
	requiredG := productionPlanItemTargetG(item)
	var arrangedG int64
	for _, split := range matches {
		if split.PlannedQtyG > 0 {
			arrangedG += split.PlannedQtyG
		}
	}
	factor := 0.0
	if requiredG > 0 {
		factor = float64(arrangedG) / float64(requiredG)
	}
	return requiredG, arrangedG, factor
}

func productionPlanPreviewOperationNativeCoverage(item productionapp.ProductionPlanItem, op processSnapshotOperation, splits []productionapp.ProductionPlanOperationSplit, requiredG, arrangedG int64) (float64, float64, string) {
	matches := operationSplitsForSnapshotOperation(op, splits)
	for _, split := range matches {
		if productionCapacityUnitKind(split.BatchSizeUnit) != "count" {
			continue
		}
		required := productionPlanItemCountTarget(item)
		arranged := 0.0
		for _, row := range matches {
			if productionCapacityUnitKind(row.BatchSizeUnit) == "count" {
				arranged += math.Max(0, row.PlannedQty)
			}
		}
		return roundProductionPlanQuantity(required), roundProductionPlanQuantity(arranged), productionPlanItemSalesUnit(item, split.BatchSizeUnit)
	}

	unit := "g"
	for _, split := range matches {
		if productionWeightUnitGrams(split.BatchSizeUnit) > 0 {
			unit = strings.TrimSpace(split.BatchSizeUnit)
			break
		}
	}
	if len(matches) == 0 && productionWeightUnitGrams(item.OutputUnit) > 0 {
		unit = strings.TrimSpace(item.OutputUnit)
	}
	factor := productionWeightUnitGrams(unit)
	if factor <= 0 {
		unit = "g"
		factor = 1
	}
	return roundProductionPlanQuantity(float64(requiredG) / factor), roundProductionPlanQuantity(float64(arrangedG) / factor), unit
}

func productionPlanItemSalesUnit(item productionapp.ProductionPlanItem, fallback string) string {
	for _, source := range item.DemandSources {
		if unit := strings.TrimSpace(source.SalesUnit); unit != "" {
			return unit
		}
	}
	var snapshot struct {
		SalesUnit string `json:"sales_unit"`
	}
	_ = json.Unmarshal([]byte(strings.TrimSpace(item.SalesSpecSnapshotJSON)), &snapshot)
	if unit := strings.TrimSpace(snapshot.SalesUnit); unit != "" {
		return unit
	}
	if productionCapacityUnitKind(item.OutputUnit) == "count" && strings.TrimSpace(item.OutputUnit) != "" {
		return strings.TrimSpace(item.OutputUnit)
	}
	if productionCapacityUnitKind(item.InventoryUnit) == "count" && strings.TrimSpace(item.InventoryUnit) != "" {
		return strings.TrimSpace(item.InventoryUnit)
	}
	if strings.TrimSpace(fallback) != "" {
		return strings.TrimSpace(fallback)
	}
	return "件"
}

func productionPlanPreviewQuantityStatus(required, arranged float64) string {
	const tolerance = 0.000001
	switch {
	case required <= tolerance && arranged <= tolerance:
		return "missing"
	case arranged <= tolerance:
		return "missing"
	case arranged < required-tolerance:
		return "short"
	case arranged > required+tolerance:
		return "over"
	default:
		return "matched"
	}
}

func productionPlanItemCountTarget(item productionapp.ProductionPlanItem) float64 {
	if item.SalesSpecCount > 0 {
		return item.SalesSpecCount
	}
	if item.PlannedInventoryQty > 0 && productionCapacityUnitKind(item.InventoryUnit) == "count" {
		return item.PlannedInventoryQty
	}
	if item.OutputQty > 0 && productionCapacityUnitKind(item.OutputUnit) == "count" {
		return item.OutputQty
	}
	return 0
}

func productionPlanPreviewAllSplitArrangedG(splits []productionapp.ProductionPlanOperationSplit) int64 {
	var total int64
	for _, split := range splits {
		if split.PlannedQtyG > 0 {
			total += split.PlannedQtyG
		}
	}
	return total
}

func productionPlanPreviewStatus(required, arranged int64) string {
	switch {
	case required <= 0 && arranged <= 0:
		return "missing"
	case arranged <= 0:
		return "missing"
	case arranged < required:
		return "short"
	case arranged > required:
		return "over"
	default:
		return "matched"
	}
}

func previewProductionPlanMaterialSummary(items []productionapp.ProductionPlanItem, itemFactors map[int64]float64) []productionapp.ProductionPlanOperationSplitMaterialPreview {
	required := aggregateProductionPlanMaterialSummary(items)
	scaledItems := make([]productionapp.ProductionPlanItem, 0, len(items))
	for _, item := range items {
		factor := itemFactors[item.ID]
		scaled := item
		scaled.PlannedG = int64(math.Round(float64(item.PlannedG) * factor))
		scaled.PlannedOutputG = int64(math.Round(float64(item.PlannedOutputG) * factor))
		scaled.GapG = int64(math.Round(float64(item.GapG) * factor))
		scaledItems = append(scaledItems, scaled)
	}
	arranged := aggregateProductionPlanMaterialSummary(scaledItems)
	type key struct {
		name string
		unit string
	}
	rows := map[key]productionapp.ProductionPlanOperationSplitMaterialPreview{}
	for _, item := range required {
		k := key{name: item.Name, unit: item.Unit}
		row := rows[k]
		row.Name = item.Name
		row.Unit = item.Unit
		row.RequiredQty = materialNeedDisplayQty(item)
		rows[k] = row
	}
	for _, item := range arranged {
		k := key{name: item.Name, unit: item.Unit}
		row := rows[k]
		row.Name = item.Name
		row.Unit = item.Unit
		row.ArrangedQty = materialNeedDisplayQty(item)
		rows[k] = row
	}
	out := make([]productionapp.ProductionPlanOperationSplitMaterialPreview, 0, len(rows))
	for _, row := range rows {
		row.DiffQty = row.ArrangedQty - row.RequiredQty
		row.Status = productionPlanMaterialPreviewStatus(row.RequiredQty, row.ArrangedQty)
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name == out[j].Name {
			return out[i].Unit < out[j].Unit
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func aggregateProductionPlanMaterialSummary(items []productionapp.ProductionPlanItem) []productionapp.MaterialNeed {
	type key struct {
		name              string
		unit              string
		componentType     string
		upstreamProductID int64
		upstreamShortageG int64
	}
	merged := map[key]productionapp.MaterialNeed{}
	for _, item := range items {
		if needs, err := productionPlanItemConsumptionNeeds(item); err == nil && len(needs) > 0 {
			for _, need := range needs {
				name := strings.TrimSpace(need.MaterialName)
				if name == "" {
					continue
				}
				unit := strings.TrimSpace(need.Unit)
				if unit == "" {
					unit = "g"
				}
				qty := need.QtyDecimal
				if qty <= 0 {
					qty = float64(need.Qty)
				}
				if qty <= 0 {
					continue
				}
				componentType := strings.TrimSpace(need.ComponentType)
				if componentType == "" {
					componentType = strings.TrimSpace(need.Source)
				}
				k := key{name: name, unit: unit, componentType: componentType, upstreamProductID: need.ComponentProductID}
				current := merged[k]
				if current.Name == "" {
					current = productionapp.MaterialNeed{Name: name, Unit: unit, ComponentType: componentType, UpstreamProductID: need.ComponentProductID}
				}
				current.ExactQty += qty
				current.Qty = int64(math.Ceil(current.ExactQty))
				merged[k] = current
			}
			continue
		}
		raw := strings.TrimSpace(item.MaterialSnapshot)
		if raw == "" || raw == "[]" || raw == "null" {
			continue
		}
		var rows []materialSnapshotRow
		if err := json.Unmarshal([]byte(raw), &rows); err != nil {
			continue
		}
		for _, row := range rows {
			name := strings.TrimSpace(row.MaterialName)
			if name == "" {
				continue
			}
			unit := strings.TrimSpace(row.Unit)
			if unit == "" {
				unit = "g"
			}
			qty := productionPlanMaterialSnapshotQty(item, row, unit)
			if qty <= 0 {
				continue
			}
			componentType := strings.TrimSpace(row.ComponentType)
			if componentType == "" {
				componentType = strings.TrimSpace(row.Source)
			}
			k := key{
				name:              name,
				unit:              unit,
				componentType:     componentType,
				upstreamProductID: row.ComponentProductID,
			}
			current := merged[k]
			if current.Name == "" {
				current = productionapp.MaterialNeed{
					Name:              name,
					Unit:              unit,
					ComponentType:     componentType,
					UpstreamProductID: row.ComponentProductID,
				}
			}
			current.ExactQty += qty
			current.Qty = int64(math.Ceil(current.ExactQty))
			merged[k] = current
		}
	}
	out := make([]productionapp.MaterialNeed, 0, len(merged))
	for _, item := range merged {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name == out[j].Name {
			return out[i].Unit < out[j].Unit
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func materialNeedDisplayQty(item productionapp.MaterialNeed) float64 {
	if item.ExactQty > 0 {
		return item.ExactQty
	}
	return float64(item.Qty)
}

func productionPlanMaterialSnapshotQty(item productionapp.ProductionPlanItem, row materialSnapshotRow, unit string) float64 {
	source := strings.TrimSpace(row.Source)
	if source == "" {
		source = "bom"
	}
	rawG := item.PlannedG
	if rawG <= 0 {
		rawG = item.GapG
	}
	outputG := item.PlannedOutputG
	if outputG <= 0 {
		outputG = item.GapG
	}
	packedUnits := productionPlanOutputUnits(item)
	if source == "packaging" {
		if row.QtyPerUnit > 0 && packedUnits > 0 {
			return math.Ceil(float64(packedUnits) * row.QtyPerUnit)
		}
		return float64(packedUnits)
	}
	ratioPct := row.RatioPct
	if normalizeBomConsumeUnit(row.ConsumeUnit) == "ratio_pct" && !isWeightMaterialUnit(unit) && ratioPct <= 0 {
		ratioPct = 100
	}
	materialLossRate := row.MaterialLossRate
	lossCalculationMode := strings.TrimSpace(row.LossCalculationMode)
	if lossCalculationMode == "" {
		lossCalculationMode = legacyMaterialLossCalculationMode
	}
	if row.InputIncludesMaterialLoss {
		materialLossRate = 0
	}
	if isWeightMaterialUnit(unit) {
		grams := componentConsumptionWeightGramsWithMaterialLossMode(
			row.ConsumeUnit, row.QtyPerUnit, ratioPct, unit, rawG, outputG,
			packedUnits, 0, row.OutputQty, row.OutputUnit, materialLossRate, lossCalculationMode,
		)
		return float64(grams) / productionWeightUnitGrams(unit)
	}
	return float64(componentConsumptionQtyWithMaterialLossMode(row.ConsumeUnit, row.QtyPerUnit, ratioPct, unit, rawG, outputG, packedUnits, 0, row.OutputQty, row.OutputUnit, materialLossRate, lossCalculationMode))
}

func productionPlanMaterialPreviewStatus(required, arranged float64) string {
	switch {
	case required <= 0 && arranged <= 0:
		return "missing"
	case arranged <= 0:
		return "missing"
	case arranged+0.000000001 < required:
		return "short"
	case arranged > required+0.000000001:
		return "over"
	default:
		return "matched"
	}
}

func productionPlanOutputUnits(item productionapp.ProductionPlanItem) int64 {
	if item.SalesSpecCount > 0 {
		return int64(math.Ceil(item.SalesSpecCount))
	}
	if strings.EqualFold(strings.TrimSpace(item.OutputType), "material") {
		_, units := canonicalFromManufacturingQty(item.OutputQty, item.OutputUnit)
		if units > 0 {
			return units
		}
	}
	if item.PlannedInventoryQty > 0 && productionWeightUnitGrams(item.InventoryUnit) <= 0 {
		return int64(math.Ceil(item.PlannedInventoryQty))
	}
	if item.SpecG > 0 && item.PlannedOutputG > 0 {
		return ceilDiv64(item.PlannedOutputG, item.SpecG)
	}
	if item.PlannedOutputG > 0 {
		return item.PlannedOutputG
	}
	if item.GapG > 0 && item.SpecG > 0 {
		return ceilDiv64(item.GapG, item.SpecG)
	}
	return 0
}

func loadProductionPlanRelatedWorkOrdersTx(ctx context.Context, tx pgx.Tx, schema string, planID int64) ([]productionapp.ProductionPlanRelatedWorkOrder, int64, error) {
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT wo.id,wo.work_order_no,wo.running_item_id,wo.production_plan_id,wo.production_plan_item_id,
		       COALESCE(NULLIF(wo.output_type,''),'product'),wo.output_product_id,wo.output_material_id,
		       COALESCE(NULLIF(wo.output_name,''),wo.product_name),wo.output_qty::float8,wo.output_unit,wo.target_warehouse,
		       wo.product_name,wo.spec_g,
		       wo.planned_g,COALESCE(NULLIF(wo.planned_output_g,0),wo.planned_g),wo.status,
		       to_char(wo.created_at,'YYYY-MM-DD HH24:MI'),COALESCE(to_char(wo.completed_at,'YYYY-MM-DD HH24:MI'),''),
		       COUNT(jc.id)::bigint,wo.replan_status,wo.replaced_by_plan_id,wo.replan_reason
		FROM %s.work_orders wo
		LEFT JOIN %s.job_cards jc ON jc.work_order_id=wo.id
		WHERE wo.production_plan_id=$1
		GROUP BY wo.id
		ORDER BY wo.id
	`, schema, schema), planID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]productionapp.ProductionPlanRelatedWorkOrder, 0)
	var totalJobCards int64
	for rows.Next() {
		var row productionapp.ProductionPlanRelatedWorkOrder
		if err := rows.Scan(
			&row.ID, &row.WorkOrderNo, &row.RunningItemID, &row.ProductionPlanID, &row.ProductionPlanItemID,
			&row.OutputType, &row.OutputProductID, &row.OutputMaterialID, &row.OutputName, &row.OutputQty, &row.OutputUnit,
			&row.TargetWarehouse,
			&row.ProductName, &row.SpecG,
			&row.PlannedG, &row.PlannedOutputG, &row.Status, &row.CreatedAt, &row.CompletedAt, &row.JobCardCount,
			&row.ReplanStatus, &row.ReplacedByPlanID, &row.ReplanReason,
		); err != nil {
			return nil, 0, err
		}
		totalJobCards += row.JobCardCount
		out = append(out, row)
	}
	return out, totalJobCards, rows.Err()
}

func (r Repository) SubmitProductionPlan(ctx context.Context, cmd productionapp.SubmitProductionPlanCommand) (productionapp.ProductionPlanSubmitResult, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return productionapp.ProductionPlanSubmitResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	result, err := r.submitProductionPlanTx(ctx, tx, cmd)
	if err != nil {
		return result, err
	}
	return result, tx.Commit(ctx)
}

func (r Repository) submitProductionPlanTx(ctx context.Context, tx pgx.Tx, cmd productionapp.SubmitProductionPlanCommand) (productionapp.ProductionPlanSubmitResult, error) {
	return r.releaseProductionPlanTx(ctx, tx, cmd, false)
}

// Only the just-created customer processing graph can bind its earmarked
// batches before transfer. Manual plans still require staging before release.
// The same physical WIP and dependency guards apply at operation start.
func (r Repository) releaseProductionPlanTx(ctx context.Context, tx pgx.Tx, cmd productionapp.SubmitProductionPlanCommand, reservedProcessing bool) (productionapp.ProductionPlanSubmitResult, error) {
	var status string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT status FROM %s.production_plans WHERE id=$1 FOR UPDATE`, r.schema), cmd.ID).Scan(&status); err != nil {
		if err == pgx.ErrNoRows {
			return productionapp.ProductionPlanSubmitResult{}, fmt.Errorf("production plan not found")
		}
		return productionapp.ProductionPlanSubmitResult{}, err
	}
	if status == "submitted" {
		plan, err := loadProductionPlanDetailTx(ctx, tx, r.schema, cmd.ID)
		return productionapp.ProductionPlanSubmitResult{Plan: plan}, err
	}
	if status != "draft" {
		return productionapp.ProductionPlanSubmitResult{}, fmt.Errorf("production plan must be draft to submit")
	}
	if _, err := checkProcessingPlanOwnershipTx(ctx, tx, r.schema, cmd.ID, nil, submitProcessingLines); err != nil {
		return productionapp.ProductionPlanSubmitResult{}, err
	}
	if cmd.DraftToken != "" {
		current, err := loadProductionPlanDetailTx(ctx, tx, r.schema, cmd.ID)
		if err != nil {
			return productionapp.ProductionPlanSubmitResult{}, err
		}
		if current.DraftToken != cmd.DraftToken {
			return productionapp.ProductionPlanSubmitResult{}, fmt.Errorf("草稿版本已变化，请重新核对生产安排")
		}
	}
	changed, err := productionPlanSupplyChangesTx(ctx, tx, r.schema, cmd.ID)
	if err != nil {
		return productionapp.ProductionPlanSubmitResult{}, err
	}
	if changed {
		return productionapp.ProductionPlanSubmitResult{}, fmt.Errorf("供应已变化，草稿已保留，请重新核对生产安排")
	}
	if err := validateLinkedReplenishmentAtSubmitTx(ctx, tx, r.schema, cmd.ID); err != nil {
		return productionapp.ProductionPlanSubmitResult{}, err
	}
	items, err := loadProductionPlanItemsTx(ctx, tx, r.schema, cmd.ID)
	if err != nil {
		return productionapp.ProductionPlanSubmitResult{}, err
	}
	if len(items) == 0 {
		return productionapp.ProductionPlanSubmitResult{}, fmt.Errorf("production plan has no items")
	}
	if err := syncProductionPlanComponentSourcesTx(ctx, tx, r.schema, cmd.ID, items); err != nil {
		return productionapp.ProductionPlanSubmitResult{}, err
	}
	if err := validateInflightSupplyAtSubmitTx(ctx, tx, r.schema, cmd.ID); err != nil {
		return productionapp.ProductionPlanSubmitResult{}, err
	}
	if err := validateInflightOrderNotesTx(ctx, tx, r.schema, cmd.ID); err != nil {
		return productionapp.ProductionPlanSubmitResult{}, err
	}
	if err := validateProductionPlanComponentSourcesAtSubmitTx(ctx, tx, r.schema, cmd.ID, items); err != nil {
		return productionapp.ProductionPlanSubmitResult{}, err
	}
	// Batch and in-flight locks can block while another transaction changes
	// supply. Read the graph again after acquiring those locks so the plan
	// cannot be submitted using the earlier snapshot.
	changed, err = productionPlanSupplyChangesTx(ctx, tx, r.schema, cmd.ID)
	if err != nil {
		return productionapp.ProductionPlanSubmitResult{}, err
	}
	if changed {
		return productionapp.ProductionPlanSubmitResult{}, fmt.Errorf("供应已变化，草稿已保留，请重新核对生产安排")
	}
	unresolvedSupplyGaps, err := countBlockingProductionPlanSupplyGapsTx(ctx, tx, r.schema, cmd.ID)
	if err != nil {
		return productionapp.ProductionPlanSubmitResult{}, err
	}
	if unresolvedSupplyGaps > 0 {
		return productionapp.ProductionPlanSubmitResult{}, fmt.Errorf("生产计划存在未解决的采购/备料缺口，不能提交")
	}
	preflight, err := loadProductionPlanDetailTx(ctx, tx, r.schema, cmd.ID)
	if err != nil {
		return productionapp.ProductionPlanSubmitResult{}, err
	}
	if !reservedProcessing {
		if err := requirePlanMaterialsInWIP(preflight.ComponentSources); err != nil {
			return productionapp.ProductionPlanSubmitResult{}, err
		}
	}
	if err := requireNoPendingPlanTransfersTx(ctx, tx, r.schema, cmd.ID); err != nil {
		return productionapp.ProductionPlanSubmitResult{}, err
	}
	if !preflight.Readiness.CanSubmit {
		for _, issue := range preflight.Readiness.Issues {
			if issue.Severity == "blocking" {
				return productionapp.ProductionPlanSubmitResult{}, fmt.Errorf("提交前核对未通过：%s", issue.Message)
			}
		}
		return productionapp.ProductionPlanSubmitResult{}, fmt.Errorf("提交前核对未通过")
	}
	usesTypedOutputBindings, err := productionPlanUsesTypedOutputBindingsTx(ctx, tx, r.schema, cmd.ID)
	if err != nil {
		return productionapp.ProductionPlanSubmitResult{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_plans SET status='submitted', submitted_by=$2, submitted_at=now() WHERE id=$1`, r.schema), cmd.ID, cmd.Operator); err != nil {
		return productionapp.ProductionPlanSubmitResult{}, err
	}
	planSplits, err := loadProductionPlanOperationSplitsTx(ctx, tx, r.schema, cmd.ID)
	if err != nil {
		return productionapp.ProductionPlanSubmitResult{}, err
	}
	splitsByItem := productionPlanSplitsByItem(planSplits)
	workOrders := make([]productionapp.WorkOrderRow, 0, len(items))
	jobCards := make([]productionapp.JobCardRow, 0)
	workOrderByPlanItem := make(map[int64]int64, len(items))
	for _, item := range items {
		splits := splitsByItem[item.ID]
		if err := validateProductionPlanOperationSplitCoverage(item, splits); err != nil {
			return productionapp.ProductionPlanSubmitResult{}, err
		}
		if err := validateProcessingStationsTx(ctx, tx, r.schema, item, splits); err != nil {
			return productionapp.ProductionPlanSubmitResult{}, err
		}
		wo, cards, err := createReleasedWorkOrderForPlanItemTx(ctx, tx, r.schema, item, cmd.Operator, splits)
		if err != nil {
			return productionapp.ProductionPlanSubmitResult{}, err
		}
		workOrders = append(workOrders, wo)
		workOrderByPlanItem[item.ID] = wo.ID
		jobCards = append(jobCards, cards...)
	}
	dependencyCount, err := createWorkOrderDependenciesForProductionPlanTx(ctx, tx, r.schema, cmd.ID, workOrderByPlanItem)
	if err != nil {
		return productionapp.ProductionPlanSubmitResult{}, err
	}
	if err := createLinkedReplenishmentWorkOrderDependenciesTx(ctx, tx, r.schema, cmd.ID, workOrderByPlanItem); err != nil {
		return productionapp.ProductionPlanSubmitResult{}, err
	}
	if dependencyCount > 0 || usesTypedOutputBindings || preflight.PickingVersion > 0 {
		if err := createMultilevelWorkOrderReservationsTx(ctx, tx, r.schema, items, workOrderByPlanItem); err != nil {
			return productionapp.ProductionPlanSubmitResult{}, err
		}
	}
	itemsByID := make(map[int64]productionapp.ProductionPlanItem, len(items))
	for _, item := range items {
		itemsByID[item.ID] = item
	}
	for i := range workOrders {
		item := itemsByID[workOrders[i].ProductionPlanItemID]
		outputType := firstNonEmpty(item.OutputType, "product")
		outputID := item.OutputMaterialID
		if outputType == "product" {
			outputID = firstPositiveInt64(item.OutputProductID, item.ProductID)
		}
		orders, err := freezeWorkOrderRelatedOrdersTx(ctx, tx, r.schema, workOrders[i].ID, outputType, outputID, item.BomSpecID, item.BomVariantID, item.ProcessRouteID)
		if err != nil {
			return productionapp.ProductionPlanSubmitResult{}, err
		}
		workOrders[i].RelatedOrders = orders
	}
	for _, wo := range workOrders {
		if err := validateFrozenOperationBindingsTx(ctx, tx, r.schema, wo.ID); err != nil {
			return productionapp.ProductionPlanSubmitResult{}, err
		}
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Operator, "production_plan", &cmd.ID, "submit", postgresinfra.StrPtr("status"), postgresinfra.StrPtr("draft"), postgresinfra.StrPtr("submitted"), postgresinfra.AuditMeta{"work_order_count": len(workOrders)}); err != nil {
		return productionapp.ProductionPlanSubmitResult{}, err
	}
	plan, err := loadProductionPlanDetailTx(ctx, tx, r.schema, cmd.ID)
	if err != nil {
		return productionapp.ProductionPlanSubmitResult{}, err
	}
	return productionapp.ProductionPlanSubmitResult{Plan: plan, WorkOrders: workOrders, JobCards: jobCards}, nil
}

func countBlockingProductionPlanSupplyGapsTx(ctx context.Context, tx pgx.Tx, schema string, planID int64) (int64, error) {
	var count int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*)::bigint
		FROM %s.production_plan_supply_gaps gap
		WHERE gap.production_plan_id=$1 AND gap.status='unresolved'
		  AND NOT EXISTS (
			SELECT 1
			FROM %s.production_plan_component_sources source
			WHERE source.production_plan_id=gap.production_plan_id
			  AND source.production_plan_item_id=gap.production_plan_item_id
			  AND lower(trim(source.component_type))=lower(trim(gap.item_type))
			  AND source.component_id=gap.item_id
		  )
	`, schema, schema), planID).Scan(&count)
	return count, err
}

func (r Repository) CancelProductionPlan(ctx context.Context, cmd productionapp.CancelProductionPlanCommand) (productionapp.ProductionPlanDetail, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	defer tx.Rollback(ctx)
	out, err := r.CancelProductionPlanTx(ctx, tx, cmd)
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

// CancelProductionPlanTx shares the caller's transaction for atomic order dispositions.
func (r Repository) CancelProductionPlanTx(ctx context.Context, tx pgx.Tx, cmd productionapp.CancelProductionPlanCommand) (productionapp.ProductionPlanDetail, error) {
	var planNo, status string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT plan_no,status
		FROM %s.production_plans
		WHERE id=$1
		FOR UPDATE
	`, r.schema), cmd.ID).Scan(&planNo, &status); err != nil {
		if err == pgx.ErrNoRows {
			return productionapp.ProductionPlanDetail{}, fmt.Errorf("production plan not found")
		}
		return productionapp.ProductionPlanDetail{}, err
	}
	if status == "cancelled" {
		detail, err := loadProductionPlanDetailTx(ctx, tx, r.schema, cmd.ID)
		if err != nil {
			return productionapp.ProductionPlanDetail{}, err
		}
		return detail, nil
	}
	if status == "submitted" {
		usesTypedOutputBindings, err := productionPlanUsesTypedOutputBindingsTx(ctx, tx, r.schema, cmd.ID)
		if err != nil {
			return productionapp.ProductionPlanDetail{}, err
		}
		if !usesTypedOutputBindings {
			return productionapp.ProductionPlanDetail{}, fmt.Errorf("production plan must be draft to cancel")
		}
		detail, err := cancelSubmittedUnstartedProductionPlanTx(ctx, tx, r.schema, cmd, planNo)
		if err != nil {
			return productionapp.ProductionPlanDetail{}, err
		}
		return detail, nil
	}
	if status != "draft" {
		return productionapp.ProductionPlanDetail{}, fmt.Errorf("production plan must be draft to cancel")
	}

	var workOrderCount, itemCount int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT
			(
				SELECT COUNT(*)::bigint
				FROM %s.work_orders wo
				WHERE wo.production_plan_id=$1
				   OR EXISTS (
						SELECT 1
						FROM %s.production_plan_items pi
						WHERE pi.id=wo.production_plan_item_id
						  AND pi.production_plan_id=$1
				   )
			),
			(SELECT COUNT(*)::bigint FROM %s.production_plan_items WHERE production_plan_id=$1)
	`, r.schema, r.schema, r.schema), cmd.ID).Scan(&workOrderCount, &itemCount); err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	if workOrderCount > 0 {
		return productionapp.ProductionPlanDetail{}, fmt.Errorf("production plan with work order cannot be cancelled as draft")
	}
	if err := unlinkProcessingRequestItemsFromCancelledPlanTx(ctx, tx, r.schema, cmd.ID); err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.production_plans
		SET status='cancelled',cancelled_at=now()
		WHERE id=$1
	`, r.schema), cmd.ID); err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	if err := postgresinfra.AuditInsertTx(
		ctx,
		tx,
		r.schema,
		cmd.Operator,
		"production_plan",
		&cmd.ID,
		"cancel",
		postgresinfra.StrPtr("status"),
		postgresinfra.StrPtr("draft"),
		postgresinfra.StrPtr("cancelled"),
		postgresinfra.AuditMeta{
			"plan_no":    planNo,
			"item_count": itemCount,
			"note":       cmd.Note,
		},
	); err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	detail, err := loadProductionPlanDetailTx(ctx, tx, r.schema, cmd.ID)
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	return detail, nil
}

func cancelSubmittedUnstartedProductionPlanTx(ctx context.Context, tx pgx.Tx, schema string, cmd productionapp.CancelProductionPlanCommand, planNo string) (productionapp.ProductionPlanDetail, error) {
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT id,status,running_item_id
		FROM %s.work_orders
		WHERE production_plan_id=$1
		ORDER BY id
		FOR UPDATE
	`, schema), cmd.ID)
	if err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	type planWorkOrder struct {
		id, runningItemID int64
		status            string
	}
	workOrders := make([]planWorkOrder, 0)
	for rows.Next() {
		var row planWorkOrder
		if err := rows.Scan(&row.id, &row.status, &row.runningItemID); err != nil {
			rows.Close()
			return productionapp.ProductionPlanDetail{}, err
		}
		if row.runningItemID > 0 || (row.status != "released" && row.status != "cancelled") {
			rows.Close()
			return productionapp.ProductionPlanDetail{}, fmt.Errorf("已提交生产计划只有全部工单未开工时才能取消")
		}
		workOrders = append(workOrders, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return productionapp.ProductionPlanDetail{}, err
	}
	rows.Close()
	for _, row := range workOrders {
		if err := guardSupplierCancellationTx(ctx, tx, schema, row.id, cmd.ID); err != nil {
			return productionapp.ProductionPlanDetail{}, err
		}
	}
	for _, row := range workOrders {
		if row.status == "cancelled" {
			continue
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.work_orders SET status='cancelled',completed_at=now() WHERE id=$1
		`, schema), row.id); err != nil {
			return productionapp.ProductionPlanDetail{}, err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.job_cards
			SET status='cancelled',completed_at=now(),operator=COALESCE(NULLIF(operator,''),$2)
			WHERE work_order_id=$1 AND status NOT IN ('completed','cancelled')
		`, schema), row.id, cmd.Operator); err != nil {
			return productionapp.ProductionPlanDetail{}, err
		}
		if err := releaseMaterialReservationsForWorkOrderTx(ctx, tx, schema, row.id); err != nil {
			return productionapp.ProductionPlanDetail{}, err
		}
		if err := postgresinfra.AuditInsertTx(ctx, tx, schema, cmd.Operator, "work_order", &row.id, "cancel", postgresinfra.StrPtr("status"), postgresinfra.StrPtr("released"), postgresinfra.StrPtr("cancelled"), postgresinfra.AuditMeta{"note": cmd.Note, "production_plan_id": cmd.ID}); err != nil {
			return productionapp.ProductionPlanDetail{}, err
		}
	}
	if err := unlinkProcessingRequestItemsFromCancelledPlanTx(ctx, tx, schema, cmd.ID); err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.production_plans SET status='cancelled',cancelled_at=now() WHERE id=$1
	`, schema), cmd.ID); err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, schema, cmd.Operator, "production_plan", &cmd.ID, "cancel", postgresinfra.StrPtr("status"), postgresinfra.StrPtr("submitted"), postgresinfra.StrPtr("cancelled"), postgresinfra.AuditMeta{
		"plan_no": planNo, "work_order_count": len(workOrders), "note": cmd.Note,
	}); err != nil {
		return productionapp.ProductionPlanDetail{}, err
	}
	return loadProductionPlanDetailTx(ctx, tx, schema, cmd.ID)
}

func unlinkProcessingRequestItemsFromCancelledPlanTx(ctx context.Context, tx pgx.Tx, schema string, planID int64) error {
	return unlinkProcessingPlanItemsTx(ctx, tx, schema, planID, nil)
}

func unlinkProcessingPlanItemsTx(ctx context.Context, tx pgx.Tx, schema string, planID int64, planItems []int64) error {
	ids, err := checkProcessingPlanOwnershipTx(ctx, tx, schema, planID, planItems, detachProcessingLines)
	if err != nil || len(ids) == 0 {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
      UPDATE %s.processing_job_request_items SET production_plan_id=0,production_plan_item_id=0,linked_work_order_id=0,status='awaiting_schedule',updated_at=now()
      WHERE production_plan_id=$1 AND id=ANY($2)`, schema), planID, ids); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
      UPDATE %s.customer_processing_production_demands SET production_plan_id=0,production_plan_item_id=0,linked_work_order_id=0,updated_at=now()
      WHERE production_plan_id=$1 AND request_item_id=ANY($2)`, schema), planID, ids); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`
      UPDATE %s.customer_processing_material_reservations SET production_plan_id=0,production_plan_item_id=0,work_order_id=0,updated_at=now()
      WHERE production_plan_id=$1 AND request_item_id=ANY($2) AND status='reserved'`, schema), planID, ids)
	return err
}

func validateProductionPlanOperationSplitCoverage(item productionapp.ProductionPlanItem, splits []productionapp.ProductionPlanOperationSplit) error {
	for _, split := range splits {
		if strings.Contains(split.Note, supplyRecheckMarker) {
			return fmt.Errorf("供应数量已变化，请重新核对工位安排")
		}
	}
	if err := validateProductionPlanOperationSplitIdentities(item, splits); err != nil {
		return err
	}
	ops := productionPlanPreviewOperations(item, splits)
	if len(ops) == 0 {
		return nil
	}
	for _, op := range ops {
		label := strings.TrimSpace(op.Operation)
		if label == "" {
			label = fmt.Sprintf("序号%d", op.Seq)
		}
		matches := operationSplitsForSnapshotOperation(op, splits)
		if len(matches) == 0 {
			return fmt.Errorf("工序“%s”尚未选择工位产能", label)
		}
		kind := ""
		for _, split := range matches {
			rowKind := productionCapacityUnitKind(split.BatchSizeUnit)
			if rowKind == "" {
				return fmt.Errorf("工序“%s”的产能单位 %s 无法换算", label, split.BatchSizeUnit)
			}
			if kind != "" && rowKind != kind {
				return fmt.Errorf("工序“%s”不能同时使用重量和件数产能单位", label)
			}
			kind = rowKind
			if math.IsNaN(split.PlannedQty) || math.IsInf(split.PlannedQty, 0) || split.PlannedQty < 0 ||
				(rowKind == "count" && split.PlannedQty <= 0) || (rowKind == "weight" && split.PlannedQtyG <= 0) {
				return fmt.Errorf("工序“%s”的安排数量必须大于零", label)
			}
		}
		if kind == "count" {
			requiredCount := productionPlanItemCountTarget(item)
			if requiredCount <= 0 {
				return fmt.Errorf("工序“%s”缺少冻结销售规格件数，无法校验计件产能", label)
			}
		}
	}
	return validateProcessingAllocations(item, splits, true)
}

func validateProductionPlanOperationSplitIdentities(item productionapp.ProductionPlanItem, splits []productionapp.ProductionPlanOperationSplit) error {
	ops := operationsFromProcessSnapshot(item.ProcessSnapshotJSON)
	if len(ops) == 0 {
		return validateProcessingAllocations(item, splits, false)
	}
	for _, split := range splits {
		candidates := make([]int, len(ops))
		for index := range ops {
			candidates[index] = index
		}
		provided := false
		filter := func(field string, enabled bool, matches func(processSnapshotOperation) bool) error {
			if !enabled {
				return nil
			}
			provided = true
			next := make([]int, 0, len(candidates))
			for _, index := range candidates {
				if matches(ops[index]) {
					next = append(next, index)
				}
			}
			if len(next) == 0 {
				return fmt.Errorf("工序拆分身份冲突或无法匹配冻结工艺路线：%s=%s", field, operationSplitIdentityValue(split, field))
			}
			candidates = next
			return nil
		}
		if err := filter("工序序号", split.OperationSeq > 0, func(op processSnapshotOperation) bool {
			return op.Seq == split.OperationSeq
		}); err != nil {
			return err
		}
		if err := filter("工序ID", split.OperationID > 0, func(op processSnapshotOperation) bool {
			return op.OperationID == split.OperationID
		}); err != nil {
			return err
		}
		operationName := strings.TrimSpace(split.Operation)
		if err := filter("工序名称", operationName != "", func(op processSnapshotOperation) bool {
			return strings.TrimSpace(op.Operation) == operationName
		}); err != nil {
			return err
		}
		if !provided {
			return fmt.Errorf("工序拆分缺少工序身份")
		}
		if len(candidates) != 1 {
			return fmt.Errorf("工序拆分身份不唯一：请提供冻结工序序号或工序ID")
		}
	}
	return validateProcessingAllocations(item, splits, false)
}

func operationSplitIdentityValue(split productionapp.ProductionPlanOperationSplit, field string) string {
	switch field {
	case "工序序号":
		return fmt.Sprintf("%d", split.OperationSeq)
	case "工序ID":
		return fmt.Sprintf("%d", split.OperationID)
	default:
		return strings.TrimSpace(split.Operation)
	}
}

func createReleasedWorkOrderForPlanItemTx(ctx context.Context, tx pgx.Tx, schema string, item productionapp.ProductionPlanItem, operator string, splits []productionapp.ProductionPlanOperationSplit) (productionapp.WorkOrderRow, []productionapp.JobCardRow, error) {
	if err := requireBOMStartEnabled(); err != nil {
		return productionapp.WorkOrderRow{}, nil, err
	}
	if issues := newWorkOrderBOMIssues(item.BomVersionID, item.MaterialSnapshot); len(issues) > 0 {
		return productionapp.WorkOrderRow{}, nil, fmt.Errorf("%s", issues[0].Message)
	}
	frozenRoute, routeErr := freezeBOMRouteForExecution(item.ProcessSnapshotJSON, firstNonEmpty(item.OutputUnit, item.InventoryUnit), item.TargetWarehouse, strings.Contains(item.SalesSpecSnapshotJSON, `"processing_recursive_request_id"`))
	if routeErr != nil {
		return productionapp.WorkOrderRow{}, nil, routeErr
	}
	item.ProcessSnapshotJSON = frozenRoute

	processTemplateID, processTemplateName := processTemplateFieldsFromSnapshot(item.ProcessSnapshotJSON)
	var id int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.work_orders(
			work_order_no,running_item_id,production_plan_id,production_plan_item_id,batch_id,
			product_id,parent_product_id,bom_spec_id,bom_variant_id,bom_source_product_id,product_name,spec_g,
			sales_spec_count,inventory_qty_per_sales_unit,inventory_unit,planned_inventory_qty,sales_spec_snapshot_json,bom_inherited,
			planned_g,planned_output_g,order_nos,status,material_snapshot,bom_version_id,operation_template_id,
			process_template_id,process_template_name,process_snapshot_json,production_config_snapshot_json,customer_product_snapshot_json,
			customer_id,target_warehouse,processing_request_item_id,material_consumption_policy,created_at
		)
		VALUES($1,0,$2,$3,'',$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15::jsonb,$16,
		       $17,$18,$19,'released',$20::jsonb,$21,$22,$23,$24,$25::jsonb,$26::jsonb,$27::jsonb,$28,$29,$30,'bom_start_v1',now())
		RETURNING id
	`, schema),
		releasedWorkOrderNo(item.PlanID, item.ID), item.PlanID, item.ID,
		item.ProductID, item.ParentProductID, item.BomSpecID, item.BomVariantID, item.BomSourceProductID, item.ProductName, item.SpecG,
		item.SalesSpecCount, item.InventoryQtyPerSalesUnit, item.InventoryUnit, item.PlannedInventoryQty,
		defaultJSONObject(item.SalesSpecSnapshotJSON), item.BomInherited,
		item.PlannedG, item.PlannedOutputG, item.OrderNos, defaultJSONArray(item.MaterialSnapshot),
		item.BomVersionID, item.OperationTemplateID, processTemplateID, processTemplateName,
		defaultJSONObject(item.ProcessSnapshotJSON), defaultJSONObject(item.ProductionConfigSnapshotJSON),
		defaultJSONArray(item.CustomerProductSnapshotJSON), item.CustomerID, strings.TrimSpace(item.TargetWarehouse), item.ProcessingRequestItemID,
	).Scan(&id); err != nil {
		return productionapp.WorkOrderRow{}, nil, err
	}
	if err := bindPurchaseProcessingJobTx(ctx, tx, schema, id, item.ProductID, item.BomVersionID, item.BomVariantID, item.PlannedInventoryQty, []byte(defaultJSONObject(item.SalesSpecSnapshotJSON))); err != nil {
		return productionapp.WorkOrderRow{}, nil, err
	}
	cards, err := createPendingJobCardsForWorkOrderTx(ctx, tx, schema, id, item.ProcessSnapshotJSON, item.OperationTemplateID, item.PlannedG, item.SalesSpecCount, splits)
	if err != nil {
		return productionapp.WorkOrderRow{}, nil, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.work_orders SET operation_material_bindings=COALESCE((SELECT bindings FROM %[1]s.production_bom_operation_bindings WHERE bom_version_id=$2 AND bom_variant_id=$3),'{}'::jsonb) WHERE id=$1`, schema), id, item.BomVersionID, item.BomVariantID); err != nil {
		return productionapp.WorkOrderRow{}, nil, err
	}
	wo := productionapp.WorkOrderRow{
		ID:                       id,
		WorkOrderNo:              releasedWorkOrderNo(item.PlanID, item.ID),
		RunningItemID:            0,
		ProductionPlanID:         item.PlanID,
		ProductionPlanItemID:     item.ID,
		OutputType:               item.OutputType,
		OutputProductID:          item.OutputProductID,
		OutputMaterialID:         item.OutputMaterialID,
		OutputName:               item.OutputName,
		OutputQty:                item.OutputQty,
		OutputUnit:               item.OutputUnit,
		ProductID:                item.ProductID,
		ParentProductID:          item.ParentProductID,
		BomSpecID:                item.BomSpecID,
		BomVariantID:             item.BomVariantID,
		BomSourceProductID:       item.BomSourceProductID,
		BomSource:                item.BomSource,
		BomInherited:             item.BomInherited,
		ProductName:              item.ProductName,
		SpecG:                    item.SpecG,
		SalesSpecCount:           item.SalesSpecCount,
		InventoryQtyPerSalesUnit: item.InventoryQtyPerSalesUnit,
		InventoryUnit:            item.InventoryUnit,
		PlannedInventoryQty:      item.PlannedInventoryQty,
		SalesSpecSnapshotJSON:    item.SalesSpecSnapshotJSON,
		PlannedG:                 item.PlannedG,
		PlannedOutputG:           item.PlannedOutputG,
		Status:                   "released",
		OrderNos:                 item.OrderNos,
		BomVersionID:             item.BomVersionID,
		OperationTemplateID:      item.OperationTemplateID,
		ProcessTemplateID:        processTemplateID,
		ProcessTemplateName:      processTemplateName,
		ProcessSnapshotJSON:      defaultJSONObject(item.ProcessSnapshotJSON),
		MaterialSummary:          formatMaterialSnapshotSummary(item.MaterialSnapshot),
		OperationSummaryJSON:     operationRowsJSON(cards),
		ExpectedYieldRate:        0,
		ExpectedLossRate:         0,
		SuggestedInputG:          item.PlannedG,
		WIPRemainingReservedG:    0,
		CustomerID:               item.CustomerID,
		TargetWarehouse:          item.TargetWarehouse,
		ProcessingRequestItemID:  item.ProcessingRequestItemID,
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.work_orders
		SET output_type=$2,output_product_id=$3,output_material_id=$4,
		    output_name=$5,output_qty=$6,output_unit=$7
		WHERE id=$1
	`, schema), id, firstNonEmpty(item.OutputType, "product"), item.OutputProductID, item.OutputMaterialID, firstNonEmpty(item.OutputName, item.ProductName), item.OutputQty, item.OutputUnit); err != nil {
		return productionapp.WorkOrderRow{}, nil, err
	}
	if err := linkProcessingRequestItemToWorkOrderTx(ctx, tx, schema, item, id); err != nil {
		return productionapp.WorkOrderRow{}, nil, err
	}
	return wo, cards, nil
}

func linkProcessingRequestItemToWorkOrderTx(ctx context.Context, tx pgx.Tx, schema string, item productionapp.ProductionPlanItem, workOrderID int64) error {
	if item.ProcessingRequestItemID <= 0 {
		if strings.Contains(item.SalesSpecSnapshotJSON, `"roast_request_id"`) || strings.Contains(item.SalesSpecSnapshotJSON, `"processing_recursive_request_id"`) {
			_, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_processing_material_reservations
				SET work_order_id=$2,updated_at=now()
				WHERE production_plan_item_id=$1 AND production_plan_id=$3 AND work_order_id=0 AND status='reserved'`, schema), item.ID, workOrderID, item.PlanID)
			return err
		}
		return nil
	}
	tag, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.processing_job_request_items
		SET linked_work_order_id=$2,status='released',updated_at=now()
		WHERE id=$1 AND production_plan_item_id=$3 AND production_plan_id=$4 AND linked_work_order_id=0
	`, schema), item.ProcessingRequestItemID, workOrderID, item.ID, item.PlanID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("代加工申请与当前计划不一致，工单未下达")
	}
	tag, err = tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.customer_processing_production_demands
		SET linked_work_order_id=$2,updated_at=now()
		WHERE request_item_id=$1 AND production_plan_id=$3 AND production_plan_item_id=$4 AND linked_work_order_id=0
	`, schema), item.ProcessingRequestItemID, workOrderID, item.PlanID, item.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("代加工需求与当前计划不一致，工单未下达")
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.customer_processing_material_reservations
		SET work_order_id=$2,updated_at=now()
		WHERE request_item_id=$1 AND production_plan_id=$4 AND work_order_id=0 AND status='reserved' AND (production_plan_item_id=0 OR production_plan_item_id=$3)
	`, schema), item.ProcessingRequestItemID, workOrderID, item.ID, item.PlanID)
	return err
}

func createPendingJobCardsForWorkOrderTx(ctx context.Context, tx pgx.Tx, schema string, workOrderID int64, processSnapshotJSON string, operationTemplateID int64, plannedG int64, salesSpecCount float64, splits []productionapp.ProductionPlanOperationSplit) ([]productionapp.JobCardRow, error) {
	ops := operationsFromProcessSnapshot(processSnapshotJSON)
	if len(ops) == 0 {
		steps, err := loadOperationTemplateStepsTx(ctx, tx, schema, operationTemplateID)
		if err != nil {
			return nil, err
		}
		if len(steps) == 0 {
			steps = defaultOperationTemplateSteps()
		}
		for _, step := range steps {
			ops = append(ops, processSnapshotOperation{Seq: step.Position, Operation: step.Operation, Workstation: step.Workstation, RecordsLoss: true, ParameterSchemaJSON: "{}", DefaultMinutes: 0})
		}
	}
	out := make([]productionapp.JobCardRow, 0, len(ops))
	for _, op := range ops {
		matchedSplits := operationSplitsForSnapshotOperation(op, splits)
		if len(matchedSplits) > 0 {
			for _, split := range matchedSplits {
				card, err := insertPendingJobCardForOperationSplitTx(ctx, tx, schema, workOrderID, op, split, plannedG)
				if err != nil {
					return nil, err
				}
				out = append(out, card)
			}
			continue
		}
		var id int64
		metrics := plannedJobCardMetrics(op, plannedG, salesSpecCount)
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			INSERT INTO %s.job_cards(
				work_order_id,sequence_no,operation_id,workstation_id,operation,workstation,
				workstation_capacity_id,workstation_capacity_name,batch_size_qty,batch_size_unit,
				planned_batch_count,planned_minutes,hourly_rate,cost_method,piece_rate,planned_operation_cost,
				status,planned_input_qty,records_loss,parameter_schema_json
			)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,'pending',$17,$18,$19::jsonb)
			RETURNING id
		`, schema), workOrderID, op.Seq, op.OperationID, op.WorkstationID, op.Operation, op.Workstation, op.WorkstationCapacityID, op.WorkstationCapacityName, op.BatchSizeQty, op.BatchSizeUnit, metrics.PlannedBatchCount, metrics.PlannedMinutes, op.HourlyRate, normalizeProductionCostMethod(op.CostMethod), op.PieceRate, metrics.PlannedOperationCost, plannedG, op.RecordsLoss, defaultJSONObject(op.ParameterSchemaJSON)).Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, productionapp.JobCardRow{
			ID:                      id,
			WorkOrderID:             workOrderID,
			SequenceNo:              op.Seq,
			OperationID:             op.OperationID,
			WorkstationID:           op.WorkstationID,
			Operation:               op.Operation,
			Workstation:             op.Workstation,
			WorkstationCapacityID:   op.WorkstationCapacityID,
			WorkstationCapacityName: op.WorkstationCapacityName,
			BatchSizeQty:            op.BatchSizeQty,
			BatchSizeUnit:           op.BatchSizeUnit,
			PlannedBatchCount:       metrics.PlannedBatchCount,
			PlannedMinutes:          metrics.PlannedMinutes,
			HourlyRate:              op.HourlyRate,
			CostMethod:              normalizeProductionCostMethod(op.CostMethod),
			PieceRate:               op.PieceRate,
			PlannedOperationCost:    metrics.PlannedOperationCost,
			Status:                  "pending",
			PlannedInputQty:         float64(plannedG),
			RecordsLoss:             op.RecordsLoss,
			ParameterSchemaJSON:     defaultJSONObject(op.ParameterSchemaJSON),
		})
	}
	var orderOutputUnit, orderInventoryUnit, policy string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(output_unit,''),COALESCE(inventory_unit,''),COALESCE(material_consumption_policy,'legacy') FROM %s.work_orders WHERE id=$1`, schema), workOrderID).Scan(&orderOutputUnit, &orderInventoryUnit, &policy); err != nil {
		return nil, err
	}
	if policy == "bom_start_v1" {
		// New batch-mode tasks receive stable execution records at release. The
		// frozen route determines units; incompatible legacy configurations remain
		// available through the explicit initialization workflow.
		for _, card := range out {
			if card.SchedulingMode != "batch" || card.PlannedBatchCount <= 0 {
				continue
			}
			var op processSnapshotOperation
			for _, candidate := range operationsFromProcessSnapshot(processSnapshotJSON) {
				if candidate.Seq == card.SequenceNo {
					op = candidate
					break
				}
			}
			cfg, _, decodeErr := decodeFrozenOperationExecution(op.ExecutionJSON)
			if decodeErr != nil || cfg.ReportingType == "piece" || cfg.ReportingType == "incoming" {
				continue
			}
			defaultUnit := firstNonEmpty(orderOutputUnit, orderInventoryUnit)
			inputUnit, unitOK := frozenExecutionInputUnit(operationsFromProcessSnapshot(processSnapshotJSON), card.SequenceNo, defaultUnit)
			if !unitOK {
				continue
			}
			inputFactor := productionapp.OperationUnitFactor(inputUnit)
			sizeFactor := productionapp.OperationUnitFactor(card.BatchSizeUnit)
			if inputFactor <= 0 || sizeFactor <= 0 {
				continue
			}
			size := card.BatchSizeQty
			if card.CustomBatchSizeQty != nil && *card.CustomBatchSizeQty > 0 {
				size = *card.CustomBatchSizeQty
			}
			plan, planErr := productionapp.ExecutionBatchPlan(card.PlannedInputQty/inputFactor, size*sizeFactor/inputFactor, card.PlannedBatchCount)
			if planErr != nil {
				continue
			}
			for batchNo, qty := range plan {
				if _, err := tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.production_execution_batches(job_card_id,batch_no,planned_input_qty,input_unit,init_request_id) VALUES($1,$2,$3,$4,'automatic')`, schema), card.ID, batchNo+1, qty, inputUnit); err != nil {
					return nil, err
				}
			}
			if err := (Repository{schema: schema}).freezeExecutionBatchDefaultsTx(ctx, tx, card.ID); err != nil {
				return nil, err
			}
		}
	}
	leads, err := assignDefaultLeadsToPendingJobCardsTx(ctx, tx, schema, workOrderID)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if lead, ok := leads[out[i].OperationID]; ok {
			out[i].AssignedEmployeeID = lead.ID
			out[i].AssignedTo = lead.Name
		}
	}
	return out, nil
}

func operationSplitsForSnapshotOperation(op processSnapshotOperation, splits []productionapp.ProductionPlanOperationSplit) []productionapp.ProductionPlanOperationSplit {
	out := make([]productionapp.ProductionPlanOperationSplit, 0)
	for _, split := range splits {
		switch {
		case split.OperationSeq > 0:
			if split.OperationSeq == op.Seq {
				out = append(out, split)
			}
		case split.OperationID > 0:
			if split.OperationID == op.OperationID {
				out = append(out, split)
			}
		case strings.TrimSpace(split.Operation) != "":
			if strings.TrimSpace(split.Operation) == strings.TrimSpace(op.Operation) {
				out = append(out, split)
			}
		}
	}
	return out
}

func insertPendingJobCardForOperationSplitTx(ctx context.Context, tx pgx.Tx, schema string, workOrderID int64, op processSnapshotOperation, split productionapp.ProductionPlanOperationSplit, plannedG int64) (productionapp.JobCardRow, error) {
	var id int64
	plannedInputQty := jobCardPlannedInputQty(split, plannedG)
	operation := firstNonEmpty(strings.TrimSpace(split.Operation), op.Operation)
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.job_cards(
			work_order_id,sequence_no,operation_id,workstation_id,operation,workstation,
			workstation_capacity_id,workstation_capacity_name,batch_size_qty,batch_size_unit,
			planned_batch_count,planned_minutes,hourly_rate,cost_method,piece_rate,planned_operation_cost,
			status,planned_input_qty,records_loss,parameter_schema_json,scheduling_mode,throughput_per_hour,planned_seconds,custom_batch_size_qty
		)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,'pending',$17,$18,$19::jsonb,$20,$21,$22,$23)
		RETURNING id
	`, schema), workOrderID, op.Seq, firstPositiveInt64(split.OperationID, op.OperationID), split.WorkstationID, operation, split.Workstation, split.WorkstationCapacityID, split.WorkstationCapacityName, split.BatchSizeQty, split.BatchSizeUnit, split.PlannedBatchCount, split.PlannedMinutes, split.HourlyRate, normalizeProductionCostMethod(split.CostMethod), split.PieceRate, split.PlannedOperationCost, plannedInputQty, op.RecordsLoss, defaultJSONObject(op.ParameterSchemaJSON), split.SchedulingMode, split.ThroughputPerHour, split.PlannedSeconds, split.CustomBatchSizeQty).Scan(&id); err != nil {
		return productionapp.JobCardRow{}, err
	}
	return productionapp.JobCardRow{
		ID:                      id,
		WorkOrderID:             workOrderID,
		SequenceNo:              op.Seq,
		OperationID:             firstPositiveInt64(split.OperationID, op.OperationID),
		WorkstationID:           split.WorkstationID,
		Operation:               operation,
		Workstation:             split.Workstation,
		WorkstationCapacityID:   split.WorkstationCapacityID,
		WorkstationCapacityName: split.WorkstationCapacityName,
		BatchSizeQty:            split.BatchSizeQty,
		CustomBatchSizeQty:      split.CustomBatchSizeQty,
		StandardMinutes:         split.StandardMinutes,
		SchedulingMode:          split.SchedulingMode,
		ThroughputPerHour:       split.ThroughputPerHour,
		PlannedSeconds:          split.PlannedSeconds,
		BatchSizeUnit:           split.BatchSizeUnit,
		PlannedBatchCount:       split.PlannedBatchCount,
		PlannedMinutes:          split.PlannedMinutes,
		HourlyRate:              split.HourlyRate,
		CostMethod:              normalizeProductionCostMethod(split.CostMethod),
		PieceRate:               split.PieceRate,
		PlannedOperationCost:    split.PlannedOperationCost,
		Status:                  "pending",
		PlannedInputQty:         plannedInputQty,
		RecordsLoss:             op.RecordsLoss,
		ParameterSchemaJSON:     defaultJSONObject(op.ParameterSchemaJSON),
	}, nil
}

func jobCardPlannedInputQty(split productionapp.ProductionPlanOperationSplit, plannedG int64) float64 {
	if split.SchedulingMode == "quantity" && productionCapacityUnitKind(split.BatchSizeUnit) == "count" {
		return split.PlannedQty
	}
	if split.PlannedQtyG > 0 {
		return float64(split.PlannedQtyG)
	}
	if split.PlannedQty > 0 {
		return split.PlannedQty
	}
	return float64(plannedG)
}

func firstPositiveInt64(values ...int64) int64 {
	for _, value := range values {
		if value > 0 {
			return value
		}
	}
	return 0
}

func (r Repository) StartWorkOrder(ctx context.Context, cmd productionapp.WorkOrderStartCommand) (productionapp.WorkOrderStartResult, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return productionapp.WorkOrderStartResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockProductionFinancePeriodTx(ctx, tx, r.schema); err != nil {
		return productionapp.WorkOrderStartResult{}, err
	}
	result, err := r.startWorkOrderTx(ctx, tx, cmd, true)
	if err != nil {
		return productionapp.WorkOrderStartResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return productionapp.WorkOrderStartResult{}, err
	}
	return result, nil
}

func (r Repository) startWorkOrderTx(ctx context.Context, tx pgx.Tx, cmd productionapp.WorkOrderStartCommand, requireWholeOrderReady bool, deferMaterialReservations ...bool) (productionapp.WorkOrderStartResult, error) {
	if err := checkBOMStartWriteTx(ctx, tx, r.schema, cmd.ID); err != nil {
		return productionapp.WorkOrderStartResult{}, err
	}
	wo, materialSnapshot, err := loadReleasedWorkOrderForStartTx(ctx, tx, r.schema, cmd.ID)
	if err != nil {
		return productionapp.WorkOrderStartResult{}, err
	}
	if wo.Status != "released" || wo.RunningItemID > 0 {
		return productionapp.WorkOrderStartResult{}, fmt.Errorf("work order already started")
	}
	if err := ensureRoastBatchReadyTx(ctx, tx, r.schema, wo.ID, wo.SalesSpecSnapshotJSON); err != nil {
		return productionapp.WorkOrderStartResult{}, err
	}
	refs := splitOrderNos(wo.OrderNos)
	if wo.ProcessingRequestItemID > 0 {
		var lockedID int64
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT id FROM %s.processing_job_request_items
			WHERE id=$1 AND linked_work_order_id=$2
			FOR UPDATE
		`, r.schema), wo.ProcessingRequestItemID, wo.ID).Scan(&lockedID); err != nil {
			return productionapp.WorkOrderStartResult{}, fmt.Errorf("customer processing request item unavailable")
		}
	} else {
		if err := lockStartRefsTx(ctx, tx, r.schema, refs); err != nil {
			return productionapp.WorkOrderStartResult{}, err
		}
		// This explicit work order is the execution identity. Other work orders
		// for the same sales order may run independently; the locked row above
		// still prevents duplicate starts of this exact work order.
	}

	batchID := newBatchID()
	yieldRate := frozenProductionPlanYieldRate(wo.ProcessSnapshotJSON)
	if yieldRate <= 0 {
		yieldRate, err = loadFrozenBomVersionYieldRateTx(ctx, tx, r.schema, wo.BomVersionID)
		if err != nil {
			return productionapp.WorkOrderStartResult{}, err
		}
	}
	yieldRate = normalizeYieldRate(yieldRate)
	plannedOutputG := wo.PlannedOutputG
	if plannedOutputG <= 0 {
		plannedOutputG = wo.PlannedG
	}
	plan := runningInventoryPlan(wo.SpecG, plannedOutputG, wo.PlannedG, yieldRate)
	if wo.BomSpecID > 0 || (wo.PlannedInventoryQty > 0 && productionWeightUnitGrams(wo.InventoryUnit) <= 0) {
		plan.Units = int64(math.Ceil(wo.PlannedInventoryQty))
		plan.LooseG = 0
	}
	if wo.BomSpecID == 0 && materialSnapshotUsesCurrentBomLoss(materialSnapshot) {
		plan = plannedFinishedInventoryAddition(wo.SpecG, plannedOutputG)
		yieldRate = 1
	}
	run := ProduceRunRow{
		BatchID:             batchID,
		OutputType:          wo.OutputType,
		OutputProductID:     wo.OutputProductID,
		OutputMaterialID:    wo.OutputMaterialID,
		OutputName:          wo.OutputName,
		OutputQty:           wo.OutputQty,
		OutputUnit:          wo.OutputUnit,
		TargetWarehouse:     wo.TargetWarehouse,
		Product:             wo.ProductName,
		ProductID:           wo.ProductID,
		BomSpecID:           wo.BomSpecID,
		BomVariantID:        wo.BomVariantID,
		SpecG:               wo.SpecG,
		NeedG:               plannedOutputG,
		InputG:              wo.PlannedG,
		BomYieldRate:        yieldRate,
		PlanUnits:           plan.Units,
		PlanLooseG:          plan.LooseG,
		OrderNos:            wo.OrderNos,
		OperationTemplateID: wo.OperationTemplateID,
		MaterialSnapshot:    string(materialSnapshot),
	}
	deferReservations := len(deferMaterialReservations) > 0 && deferMaterialReservations[0]
	var needs []materialConsumptionNeed
	if !deferReservations {
		needs, err = runningItemWorkOrderMaterialNeedsTx(ctx, tx, r.schema, wo.ID, run, materialSnapshot)
		if err != nil {
			return productionapp.WorkOrderStartResult{}, err
		}
	}
	if requireWholeOrderReady {
		if err := ensureWorkOrderDependenciesCompletedTx(ctx, tx, r.schema, wo.ID); err != nil {
			return productionapp.WorkOrderStartResult{}, err
		}
	}
	automatic := false
	var route processTemplateSnapshot
	if json.Unmarshal([]byte(wo.ProcessSnapshotJSON), &route) == nil {
		for _, op := range route.Operations {
			var config productionapp.OperationExecution
			if json.Unmarshal([]byte(op.ExecutionJSON), &config) == nil && config.Version == 1 {
				automatic = true
				break
			}
		}
	}
	issuedProcessingReservations := int64(0)
	if wo.ProcessingRequestItemID > 0 && !automatic {
		issuedProcessingReservations, err = issueCustomerProcessingReservationsToWIPTx(ctx, tx, r.schema, wo.ID, cmd.Operator)
		if err != nil {
			return productionapp.WorkOrderStartResult{}, err
		}
	}
	if requireWholeOrderReady {
		if err := ensureWIPStockForWorkOrderNeedsTx(ctx, tx, r.schema, wo.ID, needs); err != nil {
			return productionapp.WorkOrderStartResult{}, err
		}
	}
	workOrderTag, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.work_orders
		SET batch_id=$2
		WHERE id=$1 AND status='released' AND running_item_id=0
	`, r.schema), wo.ID, batchID)
	if err != nil {
		return productionapp.WorkOrderStartResult{}, err
	}
	if workOrderTag.RowsAffected() != 1 {
		return productionapp.WorkOrderStartResult{}, fmt.Errorf("work order already started")
	}

	var runningItemID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.produce_running_items(
			batch_id,product_id,bom_spec_id,bom_variant_id,product_name,spec_g,need_g,order_nos,status,started_by,started_at,
			input_g,bom_yield_rate,planned_units,planned_loose_g,material_snapshot,operation_template_id,
			output_type,output_product_id,output_material_id,output_name,output_qty,output_unit,target_warehouse
		)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,'running',$9,now(),$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22)
		RETURNING id
	`, r.schema), batchID, wo.ProductID, wo.BomSpecID, wo.BomVariantID, wo.ProductName, wo.SpecG, plannedOutputG, wo.OrderNos, cmd.Operator, wo.PlannedG, yieldRate, plan.Units, plan.LooseG, materialSnapshot, wo.OperationTemplateID,
		firstNonEmpty(wo.OutputType, "product"), wo.OutputProductID, wo.OutputMaterialID, firstNonEmpty(wo.OutputName, wo.ProductName), wo.OutputQty, wo.OutputUnit, strings.TrimSpace(wo.TargetWarehouse)).Scan(&runningItemID); err != nil {
		return productionapp.WorkOrderStartResult{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.work_orders
		SET running_item_id=$2,status='running'
		WHERE id=$1 AND status='released' AND running_item_id=0 AND batch_id=$3
	`, r.schema), wo.ID, runningItemID, batchID); err != nil {
		return productionapp.WorkOrderStartResult{}, err
	}
	if !deferReservations {
		if err := createMaterialReservationsForRunningItemTx(ctx, tx, r.schema, wo.ID, runningItemID, needs); err != nil {
			return productionapp.WorkOrderStartResult{}, err
		}
		if err := attachTypedProductReservationsToRunningItemTx(ctx, tx, r.schema, wo.ID, runningItemID); err != nil {
			return productionapp.WorkOrderStartResult{}, err
		}
	}
	if err := markProcessingWorkOrderRunningTx(ctx, tx, r.schema, wo, batchID, runningItemID); err != nil {
		return productionapp.WorkOrderStartResult{}, err
	}
	if err := setOrdersProcessStatusByNeedsTx(ctx, tx, r.schema, []UnprodNeedRow{{ProductID: wo.ProductID, Product: wo.ProductName, SpecG: wo.SpecG, OrderNos: wo.OrderNos}}, "生产中"); err != nil {
		return productionapp.WorkOrderStartResult{}, err
	}
	if wo.ProductionPlanID > 0 {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.production_plans SET status='in_progress' WHERE id=$1 AND status='submitted'`, r.schema), wo.ProductionPlanID); err != nil {
			return productionapp.WorkOrderStartResult{}, err
		}
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Operator, "work_order", &wo.ID, "start", postgresinfra.StrPtr("status"), postgresinfra.StrPtr("released"), postgresinfra.StrPtr("running"), postgresinfra.AuditMeta{"running_item_id": runningItemID, "batch_id": batchID}); err != nil {
		return productionapp.WorkOrderStartResult{}, err
	}
	if issuedProcessingReservations > 0 {
		if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Operator, "customer_processing_material_reservation", &wo.ID, "issue_to_wip_for_work_order_start", postgresinfra.StrPtr("material_batch_id"), nil, postgresinfra.StrPtr("bound"), postgresinfra.AuditMeta{"work_order_id": wo.ID, "reservation_count": issuedProcessingReservations, "status": "reserved"}); err != nil {
			return productionapp.WorkOrderStartResult{}, err
		}
	}
	wo.RunningItemID = runningItemID
	wo.BatchID = batchID
	wo.Status = "running"
	return productionapp.WorkOrderStartResult{BatchID: batchID, RunningItemID: runningItemID, WorkOrder: wo}, nil
}

func markProcessingWorkOrderRunningTx(ctx context.Context, tx pgx.Tx, schema string, wo productionapp.WorkOrderRow, batchID string, runningItemID int64) error {
	if wo.ProcessingRequestItemID <= 0 {
		var snapshot struct {
			Consumer int64 `json:"processing_consumer_request_item_id"`
		}
		_ = json.Unmarshal([]byte(wo.SalesSpecSnapshotJSON), &snapshot)
		if snapshot.Consumer > 0 {
			return nil
		}
		return markProcessingDemandsRunningTx(ctx, tx, schema, wo.OrderNos, batchID, runningItemID, wo.ID)
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.customer_processing_production_demands
		SET status='running',linked_batch_id=$2,linked_running_item_id=$3,linked_work_order_id=$4,updated_at=now()
		WHERE request_item_id=$1 AND status='planned'
	`, schema), wo.ProcessingRequestItemID, batchID, runningItemID, wo.ID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.processing_job_request_items
		SET status='running',linked_work_order_id=$2,updated_at=now()
		WHERE id=$1
	`, schema), wo.ProcessingRequestItemID, wo.ID)
	return err
}

func loadReleasedWorkOrderForStartTx(ctx context.Context, tx pgx.Tx, schema string, id int64) (productionapp.WorkOrderRow, []byte, error) {
	var row productionapp.WorkOrderRow
	var materialSnapshot string
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT id,work_order_no,running_item_id,production_plan_id,production_plan_item_id,batch_id,
		       COALESCE(NULLIF(output_type,''),'product'),output_product_id,output_material_id,output_name,output_qty::float8,output_unit,
		       product_id,parent_product_id,bom_spec_id,bom_variant_id,bom_source_product_id,product_name,spec_g,
		       sales_spec_count::float8,inventory_qty_per_sales_unit::float8,inventory_unit,planned_inventory_qty::float8,
		       COALESCE(sales_spec_snapshot_json,'{}'::jsonb)::text,bom_inherited,
		       planned_g,planned_output_g,order_nos,status,bom_version_id,operation_template_id,process_template_id,process_template_name,
		       COALESCE(process_snapshot_json,'{}'::jsonb)::text,COALESCE(material_snapshot,'[]'::jsonb)::text,
		       customer_id,target_warehouse,processing_request_item_id
		FROM %s.work_orders
		WHERE id=$1
		FOR UPDATE
	`, schema), id).Scan(
		&row.ID, &row.WorkOrderNo, &row.RunningItemID, &row.ProductionPlanID, &row.ProductionPlanItemID, &row.BatchID,
		&row.OutputType, &row.OutputProductID, &row.OutputMaterialID, &row.OutputName, &row.OutputQty, &row.OutputUnit,
		&row.ProductID, &row.ParentProductID, &row.BomSpecID, &row.BomVariantID, &row.BomSourceProductID, &row.ProductName, &row.SpecG,
		&row.SalesSpecCount, &row.InventoryQtyPerSalesUnit, &row.InventoryUnit, &row.PlannedInventoryQty,
		&row.SalesSpecSnapshotJSON, &row.BomInherited,
		&row.PlannedG, &row.PlannedOutputG, &row.OrderNos, &row.Status, &row.BomVersionID,
		&row.OperationTemplateID, &row.ProcessTemplateID, &row.ProcessTemplateName, &row.ProcessSnapshotJSON, &materialSnapshot,
		&row.CustomerID, &row.TargetWarehouse, &row.ProcessingRequestItemID,
	)
	if err == pgx.ErrNoRows {
		return productionapp.WorkOrderRow{}, nil, fmt.Errorf("work order not found")
	}
	if err != nil {
		return productionapp.WorkOrderRow{}, nil, err
	}
	return row, []byte(defaultJSONArray(materialSnapshot)), nil
}

func loadFrozenBomVersionYieldRateTx(ctx context.Context, tx pgx.Tx, schema string, bomVersionID int64) (float64, error) {
	if bomVersionID <= 0 {
		return 0, fmt.Errorf("work order has no frozen production BOM version")
	}
	var yieldRate float64
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(NULLIF(yield_rate,0),1)::float8
		FROM %s.production_bom_versions
		WHERE id=$1
	`, schema), bomVersionID).Scan(&yieldRate)
	if err == pgx.ErrNoRows {
		return 0, fmt.Errorf("frozen production BOM version not found")
	}
	return yieldRate, err
}

func frozenProductionPlanYieldRate(raw string) float64 {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" || raw == "null" {
		return 0
	}
	var snapshot struct {
		YieldRate float64 `json:"yield_rate"`
	}
	if err := json.Unmarshal([]byte(raw), &snapshot); err != nil {
		return 0
	}
	return snapshot.YieldRate
}

func loadCustomerProductSnapshotByOrderNosTx(ctx context.Context, tx pgx.Tx, schema string, orderNos string, productID int64, _ int64) ([]byte, error) {
	refs := splitOrderNos(orderNos)
	if len(refs) == 0 {
		return []byte("[]"), nil
	}
	var raw string
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		WITH lines AS (
			SELECT DISTINCT
			       o.order_no,
			       COALESCE(o.customer_id,0) AS customer_id,
			       COALESCE(oi.customer_product_alias_id,0) AS customer_product_alias_id,
			       COALESCE(oi.customer_product_display_name_snapshot,'') AS customer_product_display_name_snapshot,
			       COALESCE(oi.customer_item_code_snapshot,'') AS customer_item_code_snapshot,
			       COALESCE(oi.product_code_snapshot,'') AS product_code_snapshot,
			       COALESCE(oi.product_name_snapshot,'') AS product_name_snapshot
			FROM %[1]s.order_items oi
			JOIN %[1]s.orders o ON o.id=oi.order_id
			WHERE o.order_no = ANY($1)
			  AND COALESCE(oi.product_id,0)=$2
		)
		SELECT COALESCE(jsonb_agg(jsonb_build_object(
			'order_no', order_no,
			'customer_id', customer_id,
			'customer_product_alias_id', customer_product_alias_id,
			'customer_product_display_name_snapshot', customer_product_display_name_snapshot,
			'customer_item_code_snapshot', customer_item_code_snapshot,
			'product_code_snapshot', product_code_snapshot,
			'product_name_snapshot', product_name_snapshot
		)), '[]'::jsonb)::text
		FROM lines
	`, schema), refs, productID).Scan(&raw)
	if err != nil {
		if strings.Contains(err.Error(), "customer_product_alias_id") || strings.Contains(err.Error(), "customer_product_display_name_snapshot") {
			return []byte("[]"), nil
		}
		return nil, err
	}
	return []byte(raw), nil
}

func operationsFromProcessSnapshot(raw string) []processSnapshotOperation {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" || raw == "null" {
		return nil
	}
	var snapshot processTemplateSnapshot
	if err := json.Unmarshal([]byte(raw), &snapshot); err != nil {
		return nil
	}
	return snapshot.Operations
}

func processTemplateFieldsFromSnapshot(raw string) (int64, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" || raw == "null" {
		return 0, ""
	}
	var snapshot processTemplateSnapshot
	if err := json.Unmarshal([]byte(raw), &snapshot); err != nil {
		return 0, ""
	}
	name := firstNonEmpty(snapshot.Name, snapshot.RouteName)
	return snapshot.ID, name
}

func defaultJSONArray(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return "[]"
	}
	var arr []any
	if err := json.Unmarshal([]byte(raw), &arr); err != nil {
		return "[]"
	}
	return raw
}

func operationRowsJSON(cards []productionapp.JobCardRow) string {
	rows := make([]map[string]any, 0, len(cards))
	for _, card := range cards {
		rows = append(rows, map[string]any{
			"id":                        card.ID,
			"sequence_no":               card.SequenceNo,
			"operation_id":              card.OperationID,
			"workstation_id":            card.WorkstationID,
			"operation":                 card.Operation,
			"workstation":               card.Workstation,
			"workstation_capacity_id":   card.WorkstationCapacityID,
			"workstation_capacity_name": card.WorkstationCapacityName,
			"batch_size_qty":            card.BatchSizeQty,
			"custom_batch_size_qty":     card.CustomBatchSizeQty,
			"standard_minutes":          card.StandardMinutes,
			"scheduling_mode":           card.SchedulingMode,
			"throughput_per_hour":       card.ThroughputPerHour,
			"planned_seconds":           card.PlannedSeconds,
			"batch_size_unit":           card.BatchSizeUnit,
			"planned_batch_count":       card.PlannedBatchCount,
			"planned_minutes":           card.PlannedMinutes,
			"hourly_rate":               card.HourlyRate,
			"cost_method":               normalizeProductionCostMethod(card.CostMethod),
			"piece_rate":                card.PieceRate,
			"planned_operation_cost":    card.PlannedOperationCost,
			"actual_minutes":            card.ActualMinutes,
			"actual_operation_cost":     card.ActualOperationCost,
			"status":                    card.Status,
			"records_loss":              card.RecordsLoss,
			"planned_input_qty":         card.PlannedInputQty,
		})
	}
	b, err := json.Marshal(rows)
	if err != nil {
		return "[]"
	}
	return string(b)
}
