package production

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	domain "orderapp/internal/domain/production"
	stockdomain "orderapp/internal/domain/stock"
	postgresinfra "orderapp/internal/infrastructure/postgres"
)

// The finished_inventory total is shared by every version of a stable spec.
// Only a physical factory batch proves which frozen variant can be shipped.
func factoryDemandKey(product, spec, variant int64, warehouse string) string {
	return fmt.Sprintf("factory:%d:%d:%d:%s", product, spec, variant, warehouse)
}

func loadFactoryDemandStock(ctx context.Context, q productionDemandQueryer, schema string, productIDs []int64, availability map[string]*finishedInventoryAvailability) error {
	hasBatches, err := productionDemandColumnExists(ctx, q, schema, "stock_batches", "bom_variant_id")
	if err != nil || !hasBatches {
		return err
	}
	extra, err := postgresinfra.FinishedBatchProductionHolds(ctx, q, schema)
	if err != nil {
		return err
	}
	holds := fmt.Sprintf(`
       SELECT a.allocated_units AS units,a.allocated_g AS grams
       FROM %[1]s.order_stock_batch_allocations a
       WHERE a.batch_code=b.batch_code AND a.product_id=b.item_id AND a.bom_spec_id=b.bom_spec_id
         AND NOT EXISTS (
           SELECT 1 FROM %[1]s.order_stock_deductions d
           WHERE d.order_id=a.order_id AND d.product_id=a.product_id
             AND d.bom_spec_id=a.bom_spec_id AND d.batch_code=a.batch_code
         )`, schema)
	holds += extra
	// Deduct holds on each physical lot before aggregating. A completed deduction
	// is already reflected in remaining_units, so its reservation is no longer live.
	rows, err := q.Query(ctx, fmt.Sprintf(`
 SELECT b.item_id,b.bom_spec_id,b.bom_variant_id,
        COALESCE(location.warehouse,'finished_goods'),
        SUM(b.remaining_units)::bigint,
        SUM(LEAST(b.remaining_units,held.units))::bigint,
        SUM(b.remaining_g)::bigint,
        SUM(LEAST(b.remaining_g,held.grams))::bigint
 FROM %[1]s.stock_batches b
 LEFT JOIN LATERAL (
   SELECT l.warehouse FROM %[1]s.stock_ledger_entries l
   WHERE l.source_batch_code=b.batch_code AND l.item_type=b.item_type
     AND l.item_id=b.item_id AND l.bom_spec_id=b.bom_spec_id AND l.spec_g=b.spec_g AND l.owner_customer_id=b.owner_customer_id
   ORDER BY l.id DESC LIMIT 1
 ) location ON true
 CROSS JOIN LATERAL (
   SELECT COALESCE(SUM(units),0) AS units,COALESCE(SUM(grams),0) AS grams
   FROM (%[2]s) holds
 ) held
 WHERE b.item_type='finished_product' AND b.item_id=ANY($1) AND b.bom_spec_id>0 AND b.bom_variant_id>0 AND b.spec_g=0
   AND (b.remaining_units>0 OR b.remaining_g>0) AND b.owner_customer_id=0
   AND lower(btrim(COALESCE(b.quality_status,''))) NOT IN ('hold','held','frozen','blocked','rejected','reject','failed','冻结','冻结批次','不合格','拒收')
 GROUP BY 1,2,3,4`, schema, holds), productIDs)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var product, spec, variant int64
		var warehouse string
		var stock finishedInventoryAvailability
		if err := rows.Scan(&product, &spec, &variant, &warehouse, &stock.units, &stock.reservedUnits, &stock.looseG, &stock.reservedG); err != nil {
			return err
		}
		availability[factoryDemandKey(product, spec, variant, warehouse)] = &stock
	}
	return rows.Err()
}

func (row UnprodNeedRow) factoryDemandStockKey() string {
	warehouse := strings.TrimSpace(row.sourceWarehouse)
	if warehouse == "" {
		warehouse = stockdomain.WarehouseFinishedGoods
	}
	return factoryDemandKey(row.ProductID, row.BomSpecID, row.BomVariantID, warehouse)
}

// Splitting a snapshot by plan can move its earliest order into a historical
// group. Only the remaining unplanned groups compete for *unreserved* stock.
func applyFactoryDemandBudget(rows []UnprodNeedRow) {
	var pending []*UnprodNeedRow
	for i := range rows {
		row := &rows[i]
		if row.factoryStock == nil || row.BlockingReason != "" {
			continue
		}
		if row.DemandStatus != "unplanned" {
			row.AvailableInventoryQty = 0
			row.AvailableG = 0
			continue
		}
		pending = append(pending, row)
	}
	sort.SliceStable(pending, func(i, j int) bool { return pending[i].OrderNos < pending[j].OrderNos })
	consumed := map[string]finishedInventoryAvailability{}
	for _, row := range pending {
		key := row.factoryDemandStockKey()
		stock, used := row.factoryStock, consumed[key]
		row.AvailableG = max(int64(0), stock.looseG-stock.reservedG-used.looseG)
		freeUnits := max(int64(0), stock.units-stock.reservedUnits-used.units)
		row.AvailableInventoryQty = manufacturingQtyFromCanonical(row.AvailableG, freeUnits, row.InventoryUnit)
		forced := 0.0
		for _, d := range row.OrderDetails {
			if d.ForceProduce {
				forced += d.Quantity
			}
		}
		normal := domain.SalesSpecCountToInventoryQuantity(math.Max(0, row.SalesSpecCount-forced), row.InventoryQtyPerSalesUnit)
		coverage := math.Min(normal, row.AvailableInventoryQty)
		grams, units := canonicalFromManufacturingQty(coverage, row.InventoryUnit)
		used.looseG += grams
		used.units += units
		consumed[key] = used
		row.GapInventoryQty = math.Max(0, row.NeedInventoryQty-coverage)
		if row.InventoryQtyPerSalesUnit > 0 {
			row.GapSalesSpecCount = row.GapInventoryQty / row.InventoryQtyPerSalesUnit
		}
		row.GapG = domain.InventoryQuantityToLegacyGrams(row.GapInventoryQty, row.InventoryUnit)
		row.DemandSelectable = productionDemandHasGap(*row)
	}
}
