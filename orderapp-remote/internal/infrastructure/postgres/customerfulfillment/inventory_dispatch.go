package customerfulfillment

import (
	"context"
	"fmt"

	app "orderapp/internal/application/customerfulfillment"
)

func (r *Repository) ListInventoryDispatchAvailable(ctx context.Context, customerID int64, items []app.MiniDirectShipItemCommand) ([]int64, error) {
	quantities := make([]int64, len(items))
	if customerID <= 0 || len(items) == 0 {
		return quantities, nil
	}
	settings, err := r.loadFulfillmentSettings(ctx, r.pool, customerID, false)
	if err != nil {
		return nil, err
	}
	var warehouse string
	for _, mode := range settings.Modes {
		if mode.Mode == "stock" && mode.Enabled {
			warehouse = mode.WarehouseCode
			break
		}
	}
	if warehouse == "" {
		return quantities, nil
	}
	var valid bool
	err = r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.warehouses
		WHERE code=$1 AND customer_id=$2 AND active=true AND kind IN ('finished','customer_finished','customer_processing','customer'))`, r.schema),
		warehouse, customerID).Scan(&valid)
	if err != nil || !valid {
		return quantities, err
	}
	snapshot, err := r.loadMiniCustomerFinishedStock(ctx, r.pool, customerID, false, map[string]bool{warehouse: true})
	if err != nil {
		return nil, err
	}
	availableBySpec := make(map[string]int64, len(snapshot.Candidates))
	for _, candidate := range snapshot.Candidates {
		if candidate.BulkGrams == 0 && candidate.BomSpecID > 0 {
			key := miniStockKey(candidate.ProductID, candidate.BomSpecID, candidate.SpecG)
			availableBySpec[key] += candidate.AvailableQty
		}
	}
	for i, item := range items {
		quantities[i] = availableBySpec[miniStockKey(item.ProductID, item.BomSpecID, item.SpecG)]
	}
	return quantities, nil
}

func (r *Repository) planInventoryDispatch(ctx context.Context, q miniDirectShipQuerier, cmd app.MiniDirectShipCommand, lock bool) ([]miniPlannedAllocation, int64, []app.MiniDirectShipShortage, error) {
	if cmd.FulfillmentMode != "stock" || len(cmd.Items) != 1 || cmd.Items[0].BomSpecID <= 0 {
		return nil, 0, nil, fmt.Errorf("从库存发起的代发场景只支持一个成品规格")
	}
	warehouse, err := r.modeWarehouse(ctx, q, cmd.CustomerID, "stock", lock)
	if err != nil {
		return nil, 0, nil, err
	}
	snapshot, err := r.loadMiniCustomerFinishedStock(ctx, q, cmd.CustomerID, lock, map[string]bool{warehouse: true})
	if err != nil {
		return nil, 0, nil, err
	}
	candidates := snapshot.Candidates[:0]
	for _, candidate := range snapshot.Candidates {
		if candidate.BulkGrams == 0 && candidate.BomSpecID > 0 {
			candidates = append(candidates, candidate)
		}
	}
	item := cmd.Items[0]
	allocations, remaining, available := allocatePhysicalItem(item, candidates)
	if remaining > 0 {
		shortages := []app.MiniDirectShipShortage{{
			ProductID: item.ProductID, BomSpecID: item.BomSpecID, BomVariantID: item.BomVariantID, SpecG: item.SpecG,
			Qty: item.Qty, StockAvailableQty: available, AvailableQty: available, Blocking: true,
			BlockingReason: "成品现货不足，请调整寄出数量",
		}}
		return allocations, available, shortages, nil
	}
	return allocations, available, nil, nil
}
