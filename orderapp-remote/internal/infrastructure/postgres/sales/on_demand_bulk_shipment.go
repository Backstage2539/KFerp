package sales

import (
	"context"
	"fmt"
	"math/big"

	"orderapp/internal/domain/inventory"
	"orderapp/internal/domain/stock"
	postgresinfra "orderapp/internal/infrastructure/postgres"

	"github.com/jackc/pgx/v5"
)

// Convert the saved inventory quantity before rounding to integer grams.
// A fractional gram cannot be represented in the batch ledger.
func onDemandBulkGrams(qty, unit string) (int64, error) {
	value, ok := new(big.Rat).SetString(qty)
	if ok {
		value.Mul(value, big.NewRat(inventory.BulkWeightUnitGrams(unit), 1))
		if value.IsInt() && value.Sign() > 0 && value.Num().IsInt64() {
			return value.Num().Int64(), nil
		}
	}
	return 0, fmt.Errorf("称重成品数量必须能换算为正整数克")
}

type bulkDeliveryLine struct {
	orderStockDeductionAllocation
	id, scale int64
}

// Keep the order line for the allocation, including when two lines share one batch.
func (r Repository) onDemandBulkLines(ctx context.Context, tx pgx.Tx, orderID int64) ([]bulkDeliveryLine, error) {
	rows, err := tx.Query(ctx, fmt.Sprintf(`
 SELECT i.id,i.product_id,i.bom_spec_id,i.bom_variant_id,COALESCE(i.item_name,''),COALESCE(i.unit,''),
        (i.qty-COALESCE((to_jsonb(i)->>'resolution_closed_qty')::numeric,0))::text
 FROM %[1]s.order_items i
 WHERE i.order_id=$1 AND i.product_kind='generic' AND i.bom_spec_id>0 AND i.bom_variant_id>0
   AND i.qty>COALESCE((to_jsonb(i)->>'resolution_closed_qty')::numeric,0)
 ORDER BY i.product_id,i.bom_spec_id,i.bom_variant_id,i.id`, r.schema), orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []bulkDeliveryLine
	for rows.Next() {
		var l bulkDeliveryLine
		var qty, unit string
		if err = rows.Scan(&l.id, &l.ProductID, &l.BomSpecID, &l.BomVariantID, &l.ProductName, &unit, &qty); err != nil {
			return nil, err
		}
		l.scale = inventory.BulkWeightUnitGrams(unit)
		if l.scale == 0 {
			continue
		}
		l.AllocatedG, err = onDemandBulkGrams(qty, unit)
		if err != nil {
			return nil, err
		}
		l.RequireFactoryVariant = true
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r Repository) deductOnDemandBulkTx(ctx context.Context, tx pgx.Tx, orderID int64, lines []bulkDeliveryLine, actor string) error {
	holds, err := postgresinfra.FinishedBatchProductionHolds(ctx, tx, r.schema)
	if err != nil {
		return err
	}
	// Allocation rows retain the order line. Each batch gets exactly one deduction
	// and ledger movement per order, even for repeated specifications.
	var issues []orderStockDeductionAllocation
	positions := map[int64]int{}
	for _, line := range lines {
		var unit string
		err = tx.QueryRow(ctx, fmt.Sprintf("SELECT inventory_unit FROM %s.production_bom_version_variants WHERE id=$1 AND bom_spec_id=$2", r.schema), line.BomVariantID, line.BomSpecID).Scan(&unit)
		if err != nil {
			return err
		}
		if inventory.BulkWeightUnitGrams(unit) != line.scale {
			return fmt.Errorf("订单称重单位与原规格版本不一致，请核对后发货")
		}
		// Read reservations in a fresh statement after waiting for any competing allocation.
		if _, err = tx.Exec(ctx, fmt.Sprintf(`
   SELECT id FROM %s.stock_batches WHERE item_type='finished_product' AND item_id=$1 AND bom_spec_id=$2
    AND bom_variant_id=$3 AND spec_g=0 AND owner_customer_id=0 AND remaining_g>0 ORDER BY id FOR UPDATE`, r.schema), line.ProductID, line.BomSpecID, line.BomVariantID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, fmt.Sprintf(`
  SELECT b.id,b.batch_code,GREATEST(0,b.remaining_g-COALESCE((
    SELECT SUM(CASE WHEN grams>0 THEN grams ELSE units*$4::bigint END)
    FROM (SELECT a.allocated_units AS units,a.allocated_g AS grams
          FROM %[1]s.order_stock_batch_allocations a
          WHERE a.product_id=b.item_id AND a.bom_spec_id=b.bom_spec_id AND a.batch_code=b.batch_code
            AND NOT EXISTS (SELECT 1 FROM %[1]s.order_stock_deductions d WHERE d.order_id=a.order_id
              AND d.product_id=a.product_id AND d.bom_spec_id=a.bom_spec_id AND d.batch_code=a.batch_code)
          %[2]s) held),0))::bigint
  FROM %[1]s.stock_batches b
  WHERE b.item_type='finished_product' AND b.item_id=$1 AND b.bom_spec_id=$2 AND b.bom_variant_id=$3
    AND b.spec_g=0 AND b.owner_customer_id=0 AND b.remaining_g>0 AND b.remaining_units=0
    AND lower(btrim(b.quality_status)) NOT IN ('hold','held','frozen','blocked','rejected','reject','failed','冻结','冻结批次','不合格','拒收')
    AND (SELECT l.warehouse FROM %[1]s.stock_ledger_entries l WHERE l.source_batch_code=b.batch_code
      AND l.item_type=b.item_type AND l.item_id=b.item_id AND l.bom_spec_id=b.bom_spec_id
      AND l.bom_variant_id=b.bom_variant_id AND l.spec_g=0 AND l.owner_customer_id=0 ORDER BY l.id DESC LIMIT 1)='finished_goods'
  ORDER BY b.created_at,b.id`, r.schema, holds), line.ProductID, line.BomSpecID, line.BomVariantID, line.scale)
		if err != nil {
			return err
		}
		batches, err := pgx.CollectRows(rows, pgx.RowToStructByPos[stock.BatchAvailability])
		if err != nil {
			return err
		}
		selected, err := stock.AllocateFIFO(batches, line.AllocatedG)
		if err != nil {
			return fmt.Errorf("%s：同版本称重成品可用库存不足，需要 %d 克，请核对成品仓入库及预留", line.ProductName, line.AllocatedG)
		}
		for _, part := range selected {
			_, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.order_stock_batch_allocations
   (order_id,order_item_id,product_id,bom_spec_id,bom_variant_id,spec_g,need_g,batch_id,batch_code,allocated_g,warehouse,operator)
   VALUES ($1,$2,$3,$4,$5,0,$6,$7,$8,$9,'finished_goods',$10)`, r.schema), orderID, line.id, line.ProductID, line.BomSpecID, line.BomVariantID, line.AllocatedG, part.BatchID, part.BatchCode, part.QtyG, actor)
			if err != nil {
				return err
			}
			if idx, ok := positions[part.BatchID]; ok {
				issues[idx].AllocatedG += part.QtyG
			} else {
				issue := line.orderStockDeductionAllocation
				issue.BatchID, issue.BatchCode, issue.AllocatedG = part.BatchID, part.BatchCode, part.QtyG
				positions[part.BatchID] = len(issues)
				issues = append(issues, issue)
			}
		}
	}
	for _, issue := range issues {
		if err := r.deductBulkFinishedAllocationTx(ctx, tx, orderID, issue, "finished_goods", actor); err != nil {
			return err
		}
	}
	return nil
}
