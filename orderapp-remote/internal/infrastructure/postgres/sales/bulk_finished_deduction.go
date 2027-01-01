package sales

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Bulk BOM specifications keep the physical balance in grams, independently of pieces.
func (r Repository) deductBulkFinishedAllocationTx(ctx context.Context, tx pgx.Tx, order int64, a orderStockDeductionAllocation, wh, actor string) error {
	var summary, owner int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT onhand_loose_g,owner_customer_id FROM %s.finished_inventory WHERE product_id=$1 AND bom_spec_id=$2 AND spec_g=$3 AND warehouse=$4 FOR UPDATE`, r.schema), a.ProductID, a.BomSpecID, a.SpecG, wh).Scan(&summary, &owner); err != nil {
		return err
	}
	if a.RequireFactoryVariant && owner != 0 {
		return fmt.Errorf("称重成品不属于工厂库存")
	}
	if summary < a.AllocatedG {
		return fmt.Errorf("散装成品库存克数不足")
	}
	before := summary
	if a.BatchID > 0 {
		var batchOwner, batchVariant int64
		err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT b.remaining_g,b.owner_customer_id,COALESCE(b.bom_variant_id,0) FROM %[1]s.stock_batches b WHERE b.id=$1 AND b.batch_code=$2 AND b.item_type='finished_product' AND b.item_id=$3 AND b.bom_spec_id=$4 AND b.spec_g=$5 AND lower(b.quality_status) NOT IN ('hold','held','frozen','blocked','rejected','reject','failed','冻结','冻结批次','不合格','拒收')
 AND (SELECT l.warehouse FROM %[1]s.stock_ledger_entries l WHERE l.item_type=b.item_type AND l.item_id=b.item_id AND l.bom_spec_id=b.bom_spec_id AND l.source_batch_code=b.batch_code ORDER BY l.id DESC LIMIT 1)=$6 FOR UPDATE OF b`, r.schema), a.BatchID, a.BatchCode, a.ProductID, a.BomSpecID, a.SpecG, wh).Scan(&before, &batchOwner, &batchVariant)
		if err != nil || before < a.AllocatedG {
			return fmt.Errorf("散装成品批次位置、质量或剩余克数不满足出库要求")
		}
		if a.RequireFactoryVariant && (batchOwner != 0 || batchVariant != a.BomVariantID) {
			return errReservedVariantMismatch
		}
		if a.BomVariantID > 0 && batchVariant > 0 && a.BomVariantID != batchVariant {
			return fmt.Errorf("%w：%s", errReservedVariantMismatch, a.BatchCode)
		}
		if a.BomVariantID == 0 {
			a.BomVariantID = batchVariant
		}
		owner = batchOwner
		if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.stock_batches SET remaining_g=remaining_g-$2 WHERE id=$1", r.schema), a.BatchID, a.AllocatedG); err != nil {
			return err
		}
	}
	if a.OwnerCustomerID > 0 && a.OwnerCustomerID != owner {
		return fmt.Errorf("成品货主已变化")
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.finished_inventory SET onhand_loose_g=onhand_loose_g-$5,updated_at=now() WHERE product_id=$1 AND bom_spec_id=$2 AND spec_g=$3 AND warehouse=$4`, r.schema), a.ProductID, a.BomSpecID, a.SpecG, wh, a.AllocatedG); err != nil {
		return err
	}
	a.OwnerCustomerID = owner
	return r.recordOrderStockDeductionTx(ctx, tx, order, a, a.ProductName, wh, before, -a.AllocatedG, before-a.AllocatedG, 0, 0, 0, actor)
}
