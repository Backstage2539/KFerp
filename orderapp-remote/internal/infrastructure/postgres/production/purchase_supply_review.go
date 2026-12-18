package production

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	infra "orderapp/internal/infrastructure/postgres"
	"sort"
	"strings"

	app "orderapp/internal/application/production"
	domain "orderapp/internal/domain/production"
)

func purchaseGrindingOrders(items []app.ProductionPlanItem) map[string]string {
	orders := map[string]string{}
	for _, item := range items {
		var identity productionQuantitySnapshot
		if json.Unmarshal([]byte(item.SalesSpecSnapshotJSON), &identity) == nil && identity.PurchaseSourceItemID > 0 {
			orders[fmt.Sprintf("purchase:%d", identity.PurchaseSourceItemID)] = item.OrderNos
		}
	}
	return orders
}

// Compare like quantities: the roast target, its component inputs and the
// portion of roast output assigned to each separately tracked grinding run.
func purchaseSupplyRows(previous, next domain.ManufacturingPlan, orders map[string]string) []app.SupplyReviewRow {
	type rowKey struct{ kind, consumer, material string }
	rows := map[rowKey]app.SupplyReviewRow{}
	for i, graph := range []domain.ManufacturingPlan{previous, next} {
		nodes := map[string]domain.ManufacturingPlanNode{}
		for _, node := range graph.Nodes {
			nodes[node.Item.Key()] = node
		}
		record := func(key rowKey, ref domain.ManufacturingItemRef, order string, qty float64) {
			row := rows[key]
			row.Kind = key.kind
			row.Name = ref.Name
			row.Unit = ref.Unit
			row.OrderNos = order
			if i == 0 {
				row.Before += qty
			} else {
				row.After += qty
			}
			rows[key] = row
		}
		roasted := map[string]bool{}
		for _, edge := range graph.Edges {
			powder := nodes[edge.ConsumerKey].Item
			order, isGrinding := orders[powder.Scope]
			if !isGrinding {
				continue
			}
			bean := nodes[edge.SupplierKey]
			ref := bean.Item
			ref.Scope = ""
			roasted[ref.Key()] = true
			if bean.Action == domain.ManufacturingSupplyManufacture {
				record(rowKey{"分给磨粉", edge.ConsumerKey, ref.Key()}, ref, order, edge.ShortageQty)
			}
		}
		for key := range roasted {
			node, exists := nodes[key]
			if exists && node.Action == domain.ManufacturingSupplyManufacture {
				record(rowKey{"烘焙产出", "", key}, node.Item, "", node.ShortageQty)
			}
		}
		for _, edge := range graph.Edges {
			if roasted[edge.ConsumerKey] {
				record(rowKey{"烘焙投料", edge.ConsumerKey, edge.SupplierKey}, nodes[edge.SupplierKey].Item, "", edge.RequiredQty)
			}
		}
	}
	keys := make([]rowKey, 0, len(rows))
	for key, row := range rows {
		if row.Before != row.After {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.kind != b.kind {
			return a.kind < b.kind
		}
		if a.consumer != b.consumer {
			return a.consumer < b.consumer
		}
		return a.material < b.material
	})
	out := make([]app.SupplyReviewRow, 0, len(keys))
	for _, key := range keys {
		out = append(out, rows[key])
	}
	return out
}

func purchaseSupplyPreviewToken(current app.ProductionPlanDetail, exp manufacturingExpansion) (string, error) {
	bytes, err := json.Marshal([]any{current.DraftToken, exp.Plan, exp.Bases, exp.Supplies, current.MaterialTransferDocuments})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(bytes)), nil
}

func isGrindingMaterial(scope string) bool {
	return strings.HasPrefix(scope, "purchase:") && scope != "purchase:factory-roasted"
}

func manufacturingSupplyReviewRows(before, after domain.ManufacturingPlan, includeManufactured bool) []app.SupplyReviewRow {
	rows := map[string]app.SupplyReviewRow{}
	for i, graph := range []domain.ManufacturingPlan{before, after} {
		for _, node := range graph.Nodes {
			if node.ShortageQty == 0 {
				continue
			}
			kind := "原料需求"
			if node.Action == domain.ManufacturingSupplyManufacture {
				if !includeManufactured {
					continue
				}
				kind = "计划产出"
			} else if node.Action != domain.ManufacturingSupplyPurchase {
				continue
			}
			key := kind + ":" + node.Item.Key()
			row := rows[key]
			row.Kind, row.Name, row.Unit = kind, node.Item.Name, node.Item.Unit
			if i == 0 {
				row.Before = node.ShortageQty
			} else {
				row.After = node.ShortageQty
			}
			rows[key] = row
		}
	}
	keys := make([]string, 0, len(rows))
	for key, row := range rows {
		if row.Before != row.After {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	var out []app.SupplyReviewRow
	for _, key := range keys {
		out = append(out, rows[key])
	}
	return out
}

// Re-read frozen recipe quantities without touching sources, allocations or
// stock during preview. The caller holds the draft lock through confirmation.
func reviewFrozenComponentDemandTx(ctx context.Context, tx pgx.Tx, schema string, current app.ProductionPlanDetail, operator, token string, checkOnly bool) (app.ProductionPlanSupplySyncResult, error) {
	result := app.ProductionPlanSupplySyncResult{Plan: current, Summary: "已按最新供应核对"}
	if current.PickingVersion == 0 {
		return result, nil
	}
	type sourceKey struct {
		item     int64
		identity string
	}
	gross := map[sourceKey]supplyAmounts{}
	for _, item := range current.Items {
		needs, err := productionPlanItemConsumptionNeeds(item)
		if err != nil {
			return result, err
		}
		for _, need := range needs {
			typ, id, spec := manufacturingNeedIdentity(need)
			bomSpec, _ := manufacturingNeedBOMSpecIdentity(need)
			g, n := manufacturingNeedCanonicalQuantities(need)
			gross[sourceKey{item.ID, manufacturingReservationIdentityKey(typ, id, bomSpec, spec)}] = supplyAmounts{g, n}
		}
	}
	for _, row := range current.ComponentSources {
		key := sourceKey{row.ProductionPlanItemID, manufacturingReservationIdentityKey(row.ComponentType, row.ComponentID, row.ComponentBOMSpecID, row.ComponentSpecG)}
		expected, ok := gross[key]
		if !ok || (row.UpstreamG == 0 && row.UpstreamUnits == 0) {
			continue
		}
		afterG, afterN := max(expected.G, row.UpstreamG), max(expected.Units, row.UpstreamUnits)
		if afterG == row.DemandG && afterN == row.DemandUnits {
			continue
		}
		result.Changes = append(result.Changes, app.SupplyReviewRow{Kind: "冻结配方用量", Name: row.ComponentName, Unit: row.Unit, Before: manufacturingQtyFromCanonical(row.DemandG, row.DemandUnits, row.Unit), After: manufacturingQtyFromCanonical(afterG, afterN, row.Unit)})
	}
	if len(result.Changes) == 0 {
		return result, nil
	}
	data, err := json.Marshal([]any{current.DraftToken, result.Changes})
	if err != nil {
		return result, err
	}
	result.PreviewToken = fmt.Sprintf("%x", sha256.Sum256(data))
	result.Changed = true
	result.Summary = "按冻结配方校正备料数量"
	if checkOnly {
		return result, nil
	}
	if result.PreviewToken != token {
		return result, fmt.Errorf("供应版本已变化，请重新预览")
	}
	if err = syncProductionPlanComponentSourcesTx(ctx, tx, schema, current.ID, current.Items); err != nil {
		return result, err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.production_plans SET revision=revision+1 WHERE id=$1", schema), current.ID); err != nil {
		return result, err
	}
	if err = infra.AuditInsertTx(ctx, tx, schema, operator, "production_plan", &current.ID, "recalculate_material_supply", nil, nil, nil, infra.AuditMeta{"preview_token": token, "supply_changes": result.Changes}); err != nil {
		return result, err
	}
	result.Plan, err = loadProductionPlanDetailTx(ctx, tx, schema, current.ID)
	if err != nil {
		return result, err
	}
	return result, tx.Commit(ctx)
}
