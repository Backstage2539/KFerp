package stock

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/stock"
)

// Called after batch allocation and before committing the stock document. The sales
// line serializes concurrent consumption and a failed check rolls back the ledger.
func (r Repository) validatePurchaseConsumptionTx(ctx context.Context, tx pgx.Tx, detail app.StockDocumentDetail) error {
	if detail.WorkOrderID <= 0 || detail.Purpose != app.PurposeMaterialConsumption {
		return nil
	}
	var source int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE((to_jsonb(w)->'sales_spec_snapshot_json'->>'purchase_source_item_id')::bigint,0) FROM %s.work_orders w WHERE id=$1`, r.schema), detail.WorkOrderID).Scan(&source)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil || source == 0 {
		return err
	}
	var bean, powder, limit int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT (quote->'route'->>'bean_material_id')::bigint,(quote->'route'->>'powder_material_id')::bigint,input_grams FROM %s.order_purchase_processing WHERE source_item_id=$1 FOR UPDATE`, r.schema), source).Scan(&bean, &powder, &limit)
	if err != nil {
		return err
	}
	var total int64
	var foreign, wrongPowder bool
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT coalesce(sum(CASE WHEN i.material_id=$3 THEN (CASE WHEN e.is_return THEN -i.qty_g ELSE i.qty_g END) ELSE 0 END),0)::bigint,
 COALESCE(bool_or(i.owner_customer_id<>0),false),
 COALESCE(bool_or(i.material_id=$4 AND NOT e.is_return AND (
 NOT EXISTS(SELECT 1 FROM %[1]s.stock_entry_batch_allocations a WHERE a.stock_entry_item_id=i.id)
 OR EXISTS(SELECT 1 FROM %[1]s.stock_entry_batch_allocations a WHERE a.stock_entry_item_id=i.id AND NOT EXISTS(
  SELECT 1 FROM %[1]s.production_material_receipts rec JOIN %[1]s.work_orders upstream ON upstream.id=rec.work_order_id
  WHERE rec.material_batch_id=a.material_batch_id AND (upstream.sales_spec_snapshot_json->>'purchase_source_item_id')::bigint=$1)))),false)
 FROM %[1]s.stock_entries e JOIN %[1]s.stock_entry_items i ON i.stock_entry_id=e.id
 JOIN %[1]s.work_orders w ON w.id=e.work_order_id
 WHERE (w.sales_spec_snapshot_json->>'purchase_source_item_id')::bigint=$1 AND e.purpose='material_consumption_for_manufacture' AND (e.status='submitted' OR e.id=$2)`, r.schema), source, detail.ID, bean, powder).Scan(&total, &foreign, &wrongPowder)
	if err != nil {
		return err
	}
	if foreign || wrongPowder {
		return fmt.Errorf("购豆加工须使用本单研磨批次及工厂物料")
	}
	if total < 0 || total > limit {
		return fmt.Errorf("累计熟豆投入 %dg 超出订单约定的 %dg，请重新确认加工数量", total, limit)
	}
	return nil
}
