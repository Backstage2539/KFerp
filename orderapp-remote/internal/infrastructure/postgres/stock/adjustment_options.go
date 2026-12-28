package stock

import (
	"context"
	"fmt"
	"strings"

	stockapp "orderapp/internal/application/stock"

	"github.com/jackc/pgx/v5"
)

func adjustmentWarehouseKindMatches(itemType, kind string) bool {
	return itemType == itemTypeFinishedProduct && kind == "finished" || itemType == itemTypeMaterial && kind != "finished"
}

func (r Repository) ListAdjustmentOptions(ctx context.Context, q stockapp.AdjustmentOptionsQuery) ([]stockapp.AdjustmentOption, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var kind string
	var owner int64
	err = tx.QueryRow(ctx, fmt.Sprintf("SELECT kind,customer_id FROM %s.warehouses WHERE code=$1 AND active", r.schema), q.Warehouse).Scan(&kind, &owner)
	if err == pgx.ErrNoRows {
		return nil, fmt.Errorf("盘点仓库不存在或已停用")
	}
	if err != nil {
		return nil, err
	}
	if !adjustmentWarehouseKindMatches(q.ItemType, kind) {
		return nil, fmt.Errorf("盘点对象类型与仓库不匹配")
	}
	row := stockapp.AdjustmentOption{ItemType: q.ItemType, Warehouse: q.Warehouse, OwnerCustomerID: owner}
	if q.ItemType == itemTypeMaterial {
		return r.materialAdjustmentOptionsTx(ctx, tx, row)
	}
	return r.finishedAdjustmentOptionsTx(ctx, tx, row)
}

// A legacy shipment may omit the owner. For both reads and writes, accept
// only a receipt of that exact lot and variant in the same warehouse.
const finishedAdjustmentLedgerOwnerSQL = `COALESCE(CASE WHEN b.owner_customer_id>0 AND b.ledger_owner=0
                  AND b.ledger_source='sales_order_shipment' AND b.ledger_units<0
  THEN (SELECT l.owner_customer_id FROM %[1]s.stock_ledger_entries l
        WHERE l.source_batch_code=b.batch_code AND l.item_type=b.item_type AND l.item_id=b.item_id
          AND l.bom_spec_id=b.bom_spec_id AND l.bom_variant_id=b.bom_variant_id AND l.spec_g=b.spec_g
          AND l.warehouse=b.ledger_warehouse AND l.qty_change_units>0 AND l.id<b.ledger_id
        ORDER BY l.id DESC LIMIT 1)
  ELSE b.ledger_owner END,0)`

// The count is physical book stock. As on material balances, quality holds
// reduce available_qty. Order and work reservations are checked at posting.
func adjustmentQuantities(row *stockapp.AdjustmentOption, frozenG, frozenUnits int64) {
	row.UnitCode = strings.TrimSpace(row.UnitCode)
	factor := stockWeightUnitGrams(row.UnitCode)
	row.IsWeight = factor > 0
	if row.IsWeight {
		row.BookQty = float64(row.BookG) / factor
		row.AvailableQty = float64(row.BookG-frozenG) / factor
		row.FrozenQty = float64(frozenG) / factor
	} else {
		row.BookQty = float64(row.BookUnits)
		row.AvailableQty = float64(row.BookUnits - frozenUnits)
		row.FrozenQty = float64(frozenUnits)
	}
}

func (r Repository) materialAdjustmentOptionsTx(ctx context.Context, tx pgx.Tx, base stockapp.AdjustmentOption) ([]stockapp.AdjustmentOption, error) {
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT m.id,COALESCE(m.code,''),m.name,COALESCE(m.unit,''),m.owner_customer_id,
		       SUM(l.qty_g)::bigint,SUM(l.qty_units)::bigint,
		       COALESCE(SUM(l.qty_g) FILTER (WHERE b.quality_status IN ('hold','reject')),0)::bigint,
		       COALESCE(SUM(l.qty_units) FILTER (WHERE b.quality_status IN ('hold','reject')),0)::bigint
		FROM %[1]s.material_batch_locations l
		JOIN %[1]s.materials m ON m.id=l.material_id
		LEFT JOIN %[1]s.material_batches b ON b.id=l.material_batch_id AND b.material_id=l.material_id
		WHERE l.warehouse=$1 AND ($2::bigint<=0 OR m.owner_customer_id=$2)
		GROUP BY m.id,m.code,m.name,m.unit,m.owner_customer_id
		HAVING BOOL_OR(b.owner_customer_id=m.owner_customer_id)
		  AND BOOL_AND(b.owner_customer_id IS NOT DISTINCT FROM m.owner_customer_id OR (l.qty_g=0 AND l.qty_units=0))
		ORDER BY m.name,m.id
	`, r.schema), base.Warehouse, base.OwnerCustomerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]stockapp.AdjustmentOption, 0)
	for rows.Next() {
		row := base
		var frozenG, frozenUnits int64
		if err := rows.Scan(&row.ItemID, &row.ItemCode, &row.ItemName, &row.UnitCode, &row.OwnerCustomerID,
			&row.BookG, &row.BookUnits, &frozenG, &frozenUnits); err != nil {
			return nil, err
		}
		adjustmentQuantities(&row, frozenG, frozenUnits)
		if row.UnitCode == "" {
			row.BlockedReason = "物料库存单位为空，请先完善物料档案"
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// Resolve warehouse from the last movement before filtering. Summaries and
// batches are joined at the stable spec, never the historical production version.
func (r Repository) finishedAdjustmentOptionsTx(ctx context.Context, tx pgx.Tx, base stockapp.AdjustmentOption) ([]stockapp.AdjustmentOption, error) {
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		WITH latest AS (
			SELECT DISTINCT ON (source_batch_code,item_id,bom_spec_id,spec_g)
			       source_batch_code,item_id,bom_spec_id,spec_g,id,warehouse,owner_customer_id,source_doc_type,qty_change_units
			FROM %[1]s.stock_ledger_entries WHERE item_type='finished_product'
			ORDER BY source_batch_code,item_id,bom_spec_id,spec_g,id DESC
		), lots AS (
			SELECT b.*,l.id ledger_id,l.warehouse ledger_warehouse,l.owner_customer_id ledger_owner,
			       l.source_doc_type ledger_source,l.qty_change_units ledger_units
			FROM %[1]s.stock_batches b
			LEFT JOIN latest l ON l.source_batch_code=b.batch_code AND l.item_id=b.item_id
			  AND l.bom_spec_id=b.bom_spec_id AND l.spec_g=b.spec_g
			WHERE b.item_type='finished_product' AND COALESCE(l.warehouse,'finished_goods')=$1
		), owned AS (
			SELECT b.*, b.owner_customer_id=$2 AND (`+finishedAdjustmentLedgerOwnerSQL+`)=$2 AS matches FROM lots b
		), batches AS (
			SELECT item_id AS product_id,bom_spec_id,spec_g,
			       BOOL_OR(matches) AS has_owned,
			       BOOL_OR(remaining_g>0 OR remaining_units>0) AS has_balance,
			       BOOL_OR(NOT matches AND (remaining_units<>0 OR remaining_g<>0)) AS conflict,
			       BOOL_OR(matches AND (
			         (BTRIM(source_doc_type)='' AND source_doc_id=0 AND BTRIM(source_batch_id)='' AND
			          ((qty_g<>0 AND remaining_g=0) OR (qty_units<>0 AND remaining_units=0))) OR
			         (BTRIM(source_doc_type)='manual_adjustment' AND (qty_g<0 OR qty_units<0)))) AS reconcile,
			       SUM(remaining_g)::bigint AS grams,SUM(remaining_units)::bigint AS units,
			       SUM(remaining_g) FILTER (WHERE quality_status IN ('hold','reject'))::bigint AS frozen_g,
			       SUM(remaining_units) FILTER (WHERE quality_status IN ('hold','reject'))::bigint AS frozen_units
			FROM owned GROUP BY item_id,bom_spec_id,spec_g
		), summary AS (
			SELECT * FROM %[1]s.finished_inventory WHERE warehouse=$1
		), counts AS (
			SELECT product_id,bom_spec_id,spec_g,
			       COALESCE(b.reconcile,false) OR (NOT COALESCE(b.has_balance,false)
			         AND (COALESCE(s.onhand_units,0)<>0 OR COALESCE(s.onhand_loose_g,0)<>0)) AS reconcile,
			       CASE WHEN b.has_balance THEN b.units ELSE COALESCE(s.onhand_units,0) END AS units,
			       CASE WHEN b.has_balance THEN b.grams ELSE COALESCE(s.onhand_units*s.spec_g+s.onhand_loose_g,0) END AS grams,
			       COALESCE(b.frozen_units,0) AS frozen_units,COALESCE(b.frozen_g,0) AS frozen_g
			FROM batches b FULL JOIN summary s USING(product_id,bom_spec_id,spec_g)
			WHERE (b.has_owned OR s.owner_customer_id=$2) AND NOT COALESCE(b.conflict,false)
			  AND (s.owner_customer_id IS NULL OR s.owner_customer_id=$2 OR (s.onhand_units=0 AND s.onhand_loose_g=0))
		)
		SELECT p.id,COALESCE(p.sku_code,''),p.name,c.bom_spec_id,c.spec_g,
		       COALESCE(v.id,0),COALESCE(NULLIF(v.spec_name_snapshot,''),sp.name,''),
		       COALESCE(NULLIF(v.inventory_unit,''),sp.inventory_unit,''),COALESCE(v.is_default,false),
		       c.grams,c.units,c.frozen_g,c.frozen_units,c.reconcile
		FROM counts c JOIN %[1]s.products p ON p.id=c.product_id
		LEFT JOIN %[1]s.production_bom_specs sp ON sp.id=c.bom_spec_id
		LEFT JOIN %[1]s.production_bom_output_bindings binding ON binding.output_type='product'
		  AND binding.output_id=p.id AND binding.is_default AND binding.bom_id=sp.bom_id
		LEFT JOIN %[1]s.production_bom_versions version ON version.id=binding.bom_version_id
		  AND version.bom_id=binding.bom_id AND version.status='published'
		LEFT JOIN %[1]s.production_bom_version_variants v ON v.version_id=version.id AND v.bom_spec_id=sp.id
		WHERE c.bom_spec_id=0 OR c.spec_g=0
		ORDER BY p.name,p.id,c.bom_spec_id,c.spec_g
	`, r.schema), base.Warehouse, base.OwnerCustomerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]stockapp.AdjustmentOption, 0)
	for rows.Next() {
		row := base
		var frozenG, frozenUnits int64
		var reconcile bool
		if err := rows.Scan(&row.ItemID, &row.ItemCode, &row.ItemName, &row.BomSpecID, &row.SpecG,
			&row.BomVariantID, &row.BomSpecName, &row.UnitCode, &row.IsDefault,
			&row.BookG, &row.BookUnits, &frozenG, &frozenUnits, &reconcile); err != nil {
			return nil, err
		}
		if row.BomSpecID == 0 {
			row.UnitCode = "件"
			row.LooseG = row.BookG - row.BookUnits*row.SpecG
		}
		adjustmentQuantities(&row, frozenG, frozenUnits)
		switch {
		case reconcile || row.LooseG < 0:
			row.BlockedReason = "请先核对成品批次与库存汇总"
		case row.BomSpecID > 0 && (row.BomVariantID == 0 || row.UnitCode == ""):
			row.BlockedReason = "该规格不在当前已发布的默认 BOM 中，请先核对"
		case row.BomSpecID > 0 && row.IsWeight:
			row.BlockedReason = "该规格按重量管理，不能用件数调整计重库存"
		case row.BomSpecID == 0 && row.SpecG == 0 && row.BookUnits == 0 && row.BookG == 0:
			row.BlockedReason = "历史 0g 规格仅支持清零，当前无余额"
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
