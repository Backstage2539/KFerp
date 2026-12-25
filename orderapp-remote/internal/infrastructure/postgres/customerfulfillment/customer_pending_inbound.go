package customerfulfillment

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"

	app "orderapp/internal/application/customerfulfillment"
	inventorydomain "orderapp/internal/domain/inventory"
	"orderapp/internal/infrastructure/postgres/customerstock"
)

// Pending receipts belong to sales. A warehouse row exists only after a stock
// movement posts; a reservation can use the remaining sales entitlement sooner.
func (r *Repository) ListCustomerPendingInbound(ctx context.Context, customerID int64) ([]app.CustomerPendingInbound, error) {
	rows := []app.CustomerPendingInbound{}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	supplies, err := customerstock.ListSupply(ctx, tx, r.schema, customerID, "", false)
	if err != nil || len(supplies) == 0 {
		return rows, err
	}
	locations, err := tx.Query(ctx, fmt.Sprintf(`SELECT code,name,kind IN ('finished','customer_finished','customer_processing','customer') FROM %s.warehouses WHERE customer_id=$1 AND active AND is_virtual`, r.schema), customerID)
	if err != nil {
		return nil, err
	}
	type location struct {
		name    string
		canShip bool
	}
	warehouses := map[string]location{}
	for locations.Next() {
		var code string
		var loc location
		if err = locations.Scan(&code, &loc.name, &loc.canShip); err != nil {
			locations.Close()
			return nil, err
		}
		warehouses[code] = loc
	}
	if err = locations.Err(); err != nil {
		locations.Close()
		return nil, err
	}
	locations.Close()
	settings, err := r.loadFulfillmentSettings(ctx, tx, customerID, false)
	if err != nil {
		return nil, err
	}
	warehouse := ""
	for _, mode := range settings.Modes {
		if mode.Mode == "stock" && mode.Enabled && warehouses[mode.WarehouseCode].canShip {
			warehouse = mode.WarehouseCode
			break
		}
	}
	physical := make(map[string][]miniStockCandidate)
	if warehouse != "" {
		stock, err := r.loadMiniCustomerFinishedStock(ctx, tx, customerID, false, map[string]bool{warehouse: true})
		if err != nil {
			return nil, err
		}
		for _, batch := range stock.Candidates {
			key := miniStockKey(batch.ProductID, batch.BomSpecID, batch.SpecG)
			physical[key] = append(physical[key], batch)
		}
	}
	for _, s := range supplies {
		loc, ok := warehouses[s.Warehouse]
		if !ok {
			continue
		}
		row := app.CustomerPendingInbound{
			EntitlementID: s.ID, OrderID: s.OrderID, OrderNo: s.OrderNo, ProductID: s.ProductID, ItemName: s.ProductName,
			BomSpecID: s.BomSpecID, BomVariantID: s.BomVariantID, SpecG: s.SpecG,
			Spec: s.BomSpecName, Unit: s.InventoryUnit, WarehouseCode: s.Warehouse, WarehouseName: loc.name,
			PendingInboundQty: s.PendingNativeQty, PendingReservedQty: s.ReservedNativeQty,
		}
		if warehouse == s.Warehouse && !inventorydomain.IsLooseRoastedStock(s.ProductKind, s.InventoryUnit) {
			item := app.MiniDirectShipItemCommand{ProductID: s.ProductID, BomSpecID: s.BomSpecID, SpecG: s.SpecG}
			_, _, available := allocatePhysicalItem(item, physical[miniStockKey(s.ProductID, s.BomSpecID, s.SpecG)])
			row.AvailableToReserveQty = s.AvailableQty
			row.OrderableQty = available + s.AvailableQty
			row.CanReserveDispatch = s.AvailableQty > 0
		}
		rows = append(rows, row)
	}
	return rows, tx.Commit(ctx)
}
