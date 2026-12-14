package production

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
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
