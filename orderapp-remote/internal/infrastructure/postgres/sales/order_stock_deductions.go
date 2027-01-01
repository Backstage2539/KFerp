package sales

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	inventorydomain "orderapp/internal/domain/inventory"
	postgresinfra "orderapp/internal/infrastructure/postgres"

	"github.com/jackc/pgx/v5"
)

const salesOrderShipmentStockSource = inventorydomain.ShipmentStockDeductionSource

type orderStockDeductionAllocation struct {
	RequireFactoryVariant     bool
	OwnerCustomerID, ParcelID int64
	ProductID                 int64
	BomSpecID                 int64
	BomVariantID              int64
	ProductName               string
	SpecG                     int64
	BatchID                   int64
	BatchCode                 string
	AllocatedG                int64
	AllocatedUnits            int64
}

type finishedInventoryIdentity struct {
	productID int64
	bomSpecID int64
	specG     int64
}

// Shipment deductions lock batches before summaries; serialize with transfers
// and adjustments first, and acquire multiple identities in a stable order.
func lockFinishedInventoryIdentitiesTx(ctx context.Context, tx pgx.Tx, schema string, allocations []orderStockDeductionAllocation) error {
	identities := make([]finishedInventoryIdentity, 0, len(allocations))
	seen := make(map[finishedInventoryIdentity]struct{}, len(allocations))
	for _, alloc := range allocations {
		if alloc.ProductID <= 0 {
			continue
		}
		identity := finishedInventoryIdentity{productID: alloc.ProductID, bomSpecID: alloc.BomSpecID, specG: alloc.SpecG}
		if _, ok := seen[identity]; ok {
			continue
		}
		seen[identity] = struct{}{}
		identities = append(identities, identity)
	}
	sort.Slice(identities, func(i, j int) bool {
		if identities[i].productID != identities[j].productID {
			return identities[i].productID < identities[j].productID
		}
		if identities[i].bomSpecID != identities[j].bomSpecID {
			return identities[i].bomSpecID < identities[j].bomSpecID
		}
		return identities[i].specG < identities[j].specG
	})
	for _, identity := range identities {
		if err := postgresinfra.LockFinishedInventoryIdentityTx(ctx, tx, schema, identity.productID, identity.bomSpecID, identity.specG); err != nil {
			return err
		}
	}
	return nil
}

func (r Repository) lockOrdersFinishedIdentitiesTx(ctx context.Context, tx pgx.Tx, orderIDs []int64) error {
	uniqueOrderIDs := make([]int64, 0, len(orderIDs))
	seenOrderIDs := make(map[int64]struct{}, len(orderIDs))
	for _, orderID := range orderIDs {
		if orderID <= 0 {
			continue
		}
		if _, ok := seenOrderIDs[orderID]; ok {
			continue
		}
		seenOrderIDs[orderID] = struct{}{}
		uniqueOrderIDs = append(uniqueOrderIDs, orderID)
	}
	if len(uniqueOrderIDs) == 0 {
		return nil
	}
	sort.Slice(uniqueOrderIDs, func(i, j int) bool { return uniqueOrderIDs[i] < uniqueOrderIDs[j] })

	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT oi.product_id,
		       COALESCE(oi.bom_spec_id,0)::bigint,
		       MAX(COALESCE(oi.bom_variant_id,0))::bigint,
		       CASE WHEN COALESCE(oi.bom_spec_id,0)>0 THEN 0
		            ELSE COALESCE(NULLIF(regexp_replace(COALESCE(oi.spec,''), '[^0-9]', '', 'g'), ''), '0')::bigint
		       END AS spec_g,
		       SUM(GREATEST(0,COALESCE(oi.qty,0)-COALESCE((to_jsonb(oi)->>'resolution_closed_qty')::numeric,0)))::bigint AS units
		FROM %s.order_items oi
		WHERE oi.order_id=ANY($1::bigint[]) AND oi.qty>COALESCE((to_jsonb(oi)->>'resolution_closed_qty')::numeric,0) AND oi.product_id>0
		GROUP BY oi.order_id,oi.product_id,oi.bom_spec_id,
		         CASE WHEN COALESCE(oi.bom_spec_id,0)>0 THEN 0
		              ELSE COALESCE(NULLIF(regexp_replace(COALESCE(oi.spec,''), '[^0-9]', '', 'g'), ''), '0')::bigint
		         END
	`, r.schema), uniqueOrderIDs)
	if err != nil {
		return err
	}
	items := make([]orderStockItem, 0)
	for rows.Next() {
		var item orderStockItem
		if err := rows.Scan(&item.ProductID, &item.BomSpecID, &item.BomVariantID, &item.SpecG, &item.Units); err != nil {
			rows.Close()
			return err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	rows, err = tx.Query(ctx, fmt.Sprintf(`
		SELECT product_id,COALESCE(bom_spec_id,0)::bigint,COALESCE(bom_variant_id,0)::bigint,
		       COALESCE(spec_g,0)::bigint,COALESCE(allocated_g,0)::bigint,
		       GREATEST(1,COALESCE(allocated_units,0))::bigint
		FROM %s.order_stock_batch_allocations
		WHERE order_id=ANY($1::bigint[]) AND product_id>0
	`, r.schema), uniqueOrderIDs)
	if err != nil {
		return err
	}
	for rows.Next() {
		var item orderStockItem
		if err := rows.Scan(&item.ProductID, &item.BomSpecID, &item.BomVariantID, &item.SpecG, &item.NeedG, &item.Units); err != nil {
			rows.Close()
			return err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if len(items) == 0 {
		return nil
	}
	items, err = r.canonicalizeOrderStockItems(ctx, tx, items)
	if err != nil {
		return err
	}
	allocations := make([]orderStockDeductionAllocation, 0, len(items))
	for _, item := range items {
		allocations = append(allocations, orderStockDeductionAllocation{
			ProductID: item.ProductID, BomSpecID: item.BomSpecID, BomVariantID: item.BomVariantID, SpecG: item.SpecG,
			AllocatedG: item.NeedG, AllocatedUnits: item.Units,
		})
	}
	return lockFinishedInventoryIdentitiesTx(ctx, tx, r.schema, allocations)
}

func orderStockAllocationUsesUnits(alloc orderStockDeductionAllocation) bool {
	return alloc.BomSpecID > 0 || (alloc.BomSpecID == 0 && alloc.SpecG == 0 && alloc.AllocatedUnits > 0)
}

func (r Repository) deductOrderAllocatedStockTx(ctx context.Context, tx pgx.Tx, orderID int64, actor string) error {
	if orderID <= 0 {
		return nil
	}
	var pending, purchased bool
	if relationExistsTx(ctx, tx, r.schema+".order_purchase_processing") {
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT count(*)>0,coalesce(bool_or(i.processing_planned_units>0),false) FROM %[1]s.order_purchase_processing a JOIN %[1]s.order_items i ON i.id=a.delivery_item_id WHERE a.order_id=$1`, r.schema), orderID).Scan(&purchased, &pending); err != nil {
			return err
		}
		if pending {
			return fmt.Errorf("挂耳加工尚未全部完工，请在确认实际交付数量后发货")
		}
	}
	var alreadyDeducted bool
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.order_stock_deductions WHERE order_id=$1)`, r.schema), orderID).Scan(&alreadyDeducted); err != nil {
		return err
	}
	if alreadyDeducted {
		return nil
	}
	if relationExistsTx(ctx, tx, r.schema+".customer_processing_parcels") {
		var open bool
		if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %s.customer_processing_parcels WHERE order_id=$1)", r.schema), orderID).Scan(&open); err != nil {
			return err
		}
		if open {
			return fmt.Errorf("本单已分批出库，请在客户履约的分批发货入口登记剩余实发数量")
		}
	}
	warehouse, err := orderSourceWarehouseTx(ctx, tx, r.schema, orderID)
	if err != nil {
		return err
	}

	rows, err := tx.Query(ctx, fmt.Sprintf(`
		WITH locked AS (
			SELECT *
			FROM %s.order_stock_batch_allocations
			WHERE order_id=$1
			FOR UPDATE
		)
		SELECT a.product_id,
		       a.bom_spec_id,
		       MAX(a.bom_variant_id)::bigint AS bom_variant_id,
		       COALESCE(NULLIF(p.name,''),'') AS product_name,
		       a.spec_g,
		       a.batch_id,
		       a.batch_code,
		       SUM(a.allocated_g)::bigint AS allocated_g,
		       SUM(a.allocated_units)::bigint AS allocated_units
		FROM locked a
		LEFT JOIN %s.products p ON p.id=a.product_id
		GROUP BY a.product_id, a.bom_spec_id, p.name, a.spec_g, a.batch_id, a.batch_code
		ORDER BY MIN(a.id)
	`, r.schema, r.schema), orderID)
	if err != nil {
		return err
	}
	defer rows.Close()

	allocations := make([]orderStockDeductionAllocation, 0)
	for rows.Next() {
		var alloc orderStockDeductionAllocation
		if err := rows.Scan(
			&alloc.ProductID, &alloc.BomSpecID, &alloc.BomVariantID, &alloc.ProductName,
			&alloc.SpecG, &alloc.BatchID, &alloc.BatchCode, &alloc.AllocatedG, &alloc.AllocatedUnits,
		); err != nil {
			return err
		}
		validQuantity := (orderStockAllocationUsesUnits(alloc) && alloc.AllocatedUnits > 0) || (!orderStockAllocationUsesUnits(alloc) && alloc.SpecG > 0 && alloc.AllocatedG > 0)
		if alloc.ProductID > 0 && validQuantity && strings.TrimSpace(alloc.BatchCode) != "" {
			alloc.RequireFactoryVariant = purchased
			allocations = append(allocations, alloc)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := lockFinishedInventoryIdentitiesTx(ctx, tx, r.schema, allocations); err != nil {
		return err
	}
	for _, alloc := range allocations {
		if alloc.BatchID > 0 {
			if err := r.deductFinishedBatchAllocationTx(ctx, tx, orderID, alloc, warehouse, actor); err != nil {
				return err
			}
			continue
		}
		if err := r.deductLegacyFinishedInventoryAllocationTx(ctx, tx, orderID, alloc, warehouse, actor); err != nil {
			return err
		}
	}
	if purchased {
		var missing bool
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %[1]s.order_items i WHERE i.order_id=$1 AND i.processing_source_item_id IS NOT NULL AND i.qty<>(SELECT coalesce(sum(a.allocated_units),0) FROM %[1]s.order_stock_batch_allocations a WHERE a.order_item_id=i.id AND a.order_id=i.order_id AND a.batch_id>0 AND a.bom_variant_id=i.bom_variant_id))`, r.schema), orderID).Scan(&missing); err != nil {
			return err
		}
		if missing {
			return fmt.Errorf("挂耳实发批次与工单入库不一致，请核对后发货")
		}
		return r.deductRemainingDeliveryTx(ctx, tx, orderID, warehouse, actor, true, allocations...)
	}
	if len(allocations) == 0 {
		return r.deductOrderSourceWarehouseItemsTx(ctx, tx, orderID, warehouse, actor)
	}
	return nil
}

func orderSourceWarehouseTx(ctx context.Context, tx pgx.Tx, schema string, orderID int64) (string, error) {
	var warehouse string
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(NULLIF(source_warehouse,''),'finished_goods')
		FROM %s.orders
		WHERE id=$1
	`, schema), orderID).Scan(&warehouse)
	if err != nil {
		return "", err
	}
	warehouse = strings.TrimSpace(warehouse)
	if warehouse == "" {
		warehouse = "finished_goods"
	}
	return warehouse, nil
}

func (r Repository) deductFinishedBatchAllocationTx(ctx context.Context, tx pgx.Tx, orderID int64, alloc orderStockDeductionAllocation, sourceWarehouse string, actor string) error {
	if alloc.BomSpecID > 0 && alloc.AllocatedG > 0 && alloc.AllocatedUnits == 0 {
		return r.deductBulkFinishedAllocationTx(ctx, tx, orderID, alloc, sourceWarehouse, actor)
	}
	if orderStockAllocationUsesUnits(alloc) {
		return r.deductBOMSpecFinishedBatchAllocationTx(ctx, tx, orderID, alloc, sourceWarehouse, actor)
	}
	sourceWarehouse = strings.TrimSpace(sourceWarehouse)
	if sourceWarehouse == "" {
		sourceWarehouse = "finished_goods"
	}
	var beforeG, beforeUnits int64
	var itemName, qualityStatus, warehouse string
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT b.remaining_g,
		       b.remaining_units,
		       COALESCE(NULLIF(b.item_name,''), NULLIF(p.name,''), '') AS item_name,
		       COALESCE(b.quality_status,'unchecked') AS quality_status,
		       COALESCE(last_ledger.warehouse,'finished_goods') AS warehouse
		FROM %s.stock_batches b
		LEFT JOIN %s.products p ON p.id=b.item_id
		LEFT JOIN LATERAL (
			SELECT l.warehouse
			FROM %s.stock_ledger_entries l
			WHERE l.source_batch_code=b.batch_code
			  AND l.item_type=b.item_type
			  AND l.item_id=b.item_id
			  AND l.spec_g=b.spec_g
			ORDER BY l.id DESC
			LIMIT 1
		) last_ledger ON true
		WHERE b.id=$1
		  AND b.batch_code=$2
		  AND b.item_type='finished_product'
		  AND b.item_id=$3
		  AND b.spec_g=$4
		FOR UPDATE OF b
	`, r.schema, r.schema, r.schema), alloc.BatchID, alloc.BatchCode, alloc.ProductID, alloc.SpecG).Scan(&beforeG, &beforeUnits, &itemName, &qualityStatus, &warehouse)
	if err != nil {
		if err == pgx.ErrNoRows {
			return fmt.Errorf("finished stock batch not found: %s", alloc.BatchCode)
		}
		return err
	}
	if qualityStatus == "hold" || qualityStatus == "reject" {
		return fmt.Errorf("finished stock batch is not releasable: %s", alloc.BatchCode)
	}
	if warehouse != sourceWarehouse {
		return fmt.Errorf("finished stock batch is not in %s: %s", sourceWarehouse, alloc.BatchCode)
	}
	if beforeG < alloc.AllocatedG {
		return fmt.Errorf("finished stock batch insufficient: %s", alloc.BatchCode)
	}
	if err := r.deductTraceableFinishedInventoryAggregateTx(ctx, tx, alloc, warehouse); err != nil {
		return err
	}
	afterG := beforeG - alloc.AllocatedG
	afterUnits := afterG / alloc.SpecG
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.stock_batches
		SET remaining_g=$2,
		    remaining_units=$3
		WHERE id=$1
	`, r.schema), alloc.BatchID, afterG, afterUnits); err != nil {
		return err
	}
	return r.recordOrderStockDeductionTx(ctx, tx, orderID, alloc, itemName, warehouse, beforeG, -alloc.AllocatedG, afterG, beforeUnits, afterUnits-beforeUnits, afterUnits, actor)
}

func (r Repository) deductBOMSpecFinishedBatchAllocationTx(ctx context.Context, tx pgx.Tx, orderID int64, alloc orderStockDeductionAllocation, sourceWarehouse string, actor string) error {
	sourceWarehouse = strings.TrimSpace(sourceWarehouse)
	if sourceWarehouse == "" {
		sourceWarehouse = "finished_goods"
	}
	var beforeUnits, batchVariantID int64
	var itemName, qualityStatus, warehouse string
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT b.remaining_units,
		       COALESCE(b.bom_variant_id,0),
		       COALESCE(NULLIF(b.item_name,''), NULLIF(p.name,''), '') AS item_name,
		       COALESCE(b.quality_status,'unchecked') AS quality_status,
		       COALESCE(last_ledger.warehouse,'finished_goods') AS warehouse
		FROM %s.stock_batches b
		LEFT JOIN %s.products p ON p.id=b.item_id
		LEFT JOIN LATERAL (
			SELECT l.warehouse
			FROM %s.stock_ledger_entries l
			WHERE l.source_batch_code=b.batch_code
			  AND l.item_type=b.item_type
			  AND l.item_id=b.item_id
			  AND l.bom_spec_id=b.bom_spec_id
			ORDER BY l.id DESC
			LIMIT 1
		) last_ledger ON true
		WHERE b.id=$1
		  AND b.batch_code=$2
		  AND b.item_type='finished_product'
		  AND b.item_id=$3
		  AND b.bom_spec_id=$4 AND (NOT $5 OR (COALESCE((to_jsonb(b)->>'owner_customer_id')::bigint,0)=0 AND b.bom_variant_id=$6))
        FOR UPDATE OF b
	`, r.schema, r.schema, r.schema), alloc.BatchID, alloc.BatchCode, alloc.ProductID, alloc.BomSpecID, alloc.RequireFactoryVariant, alloc.BomVariantID).Scan(
		&beforeUnits, &batchVariantID, &itemName, &qualityStatus, &warehouse,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return fmt.Errorf("finished BOM spec stock batch not found: %s", alloc.BatchCode)
		}
		return err
	}
	if qualityStatus == "hold" || qualityStatus == "reject" {
		return fmt.Errorf("finished stock batch is not releasable: %s", alloc.BatchCode)
	}
	if warehouse != sourceWarehouse {
		return fmt.Errorf("finished stock batch is not in %s: %s", sourceWarehouse, alloc.BatchCode)
	}
	if beforeUnits < alloc.AllocatedUnits {
		return fmt.Errorf("finished BOM spec stock batch insufficient: %s", alloc.BatchCode)
	}
	if alloc.BomVariantID > 0 && batchVariantID > 0 && alloc.BomVariantID != batchVariantID {
		return fmt.Errorf("%w：%s", errReservedVariantMismatch, alloc.BatchCode)
	}
	if alloc.BomVariantID <= 0 {
		alloc.BomVariantID = batchVariantID
	}
	if err := r.deductBOMSpecFinishedInventoryAggregateTx(ctx, tx, alloc, warehouse); err != nil {
		return err
	}
	afterUnits := beforeUnits - alloc.AllocatedUnits
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.stock_batches
		SET remaining_units=$2
		WHERE id=$1
	`, r.schema), alloc.BatchID, afterUnits); err != nil {
		return err
	}
	return r.recordOrderStockDeductionTx(
		ctx, tx, orderID, alloc, itemName, warehouse,
		0, 0, 0, beforeUnits, -alloc.AllocatedUnits, afterUnits, actor,
	)
}

func (r Repository) deductBOMSpecFinishedInventoryAggregateTx(ctx context.Context, tx pgx.Tx, alloc orderStockDeductionAllocation, warehouse string) error {
	var beforeUnits int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT onhand_units
		FROM %s.finished_inventory
		WHERE product_id=$1 AND bom_spec_id=$2 AND spec_g=0 AND warehouse=$3 AND (NOT $4 OR COALESCE((to_jsonb(finished_inventory)->>'owner_customer_id')::bigint,0)=0)
		FOR UPDATE
	`, r.schema), alloc.ProductID, alloc.BomSpecID, warehouse, alloc.RequireFactoryVariant).Scan(&beforeUnits)
	if err != nil {
		if err == pgx.ErrNoRows {
			return fmt.Errorf("finished BOM spec inventory not found: %s", alloc.BatchCode)
		}
		return err
	}
	if beforeUnits < alloc.AllocatedUnits {
		return fmt.Errorf("finished BOM spec inventory insufficient: %s", alloc.BatchCode)
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.finished_inventory
		SET onhand_units=$4,
		    updated_at=now()
		WHERE product_id=$1 AND bom_spec_id=$2 AND spec_g=0 AND warehouse=$3 AND (NOT $5 OR COALESCE((to_jsonb(finished_inventory)->>'owner_customer_id')::bigint,0)=0)
	`, r.schema), alloc.ProductID, alloc.BomSpecID, warehouse, beforeUnits-alloc.AllocatedUnits, alloc.RequireFactoryVariant)
	return err
}

func (r Repository) deductTraceableFinishedInventoryAggregateTx(ctx context.Context, tx pgx.Tx, alloc orderStockDeductionAllocation, warehouse string) error {
	var beforeUnits, beforeLooseG int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT onhand_units,onhand_loose_g
		FROM %s.finished_inventory
		WHERE product_id=$1 AND bom_spec_id=0 AND spec_g=$2 AND warehouse=$3
		FOR UPDATE
	`, r.schema), alloc.ProductID, alloc.SpecG, warehouse).Scan(&beforeUnits, &beforeLooseG)
	if err != nil {
		if err == pgx.ErrNoRows {
			return fmt.Errorf("finished inventory not found: %s", alloc.BatchCode)
		}
		return err
	}

	afterQty, deductedG, gapG, err := inventorydomain.Deduct(
		alloc.SpecG,
		inventorydomain.Quantity{Units: beforeUnits, LooseG: beforeLooseG},
		alloc.AllocatedG,
	)
	if err != nil {
		return err
	}
	if gapG > 0 || deductedG != alloc.AllocatedG {
		return fmt.Errorf("finished inventory insufficient: %s", alloc.BatchCode)
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.finished_inventory
		SET onhand_units=$4,
		    onhand_loose_g=$5,
		    updated_at=now()
		WHERE product_id=$1 AND bom_spec_id=0 AND spec_g=$2 AND warehouse=$3
	`, r.schema), alloc.ProductID, alloc.SpecG, warehouse, afterQty.Units, afterQty.LooseG)
	return err
}

func (r Repository) deductLegacyFinishedInventoryAllocationTx(ctx context.Context, tx pgx.Tx, orderID int64, alloc orderStockDeductionAllocation, warehouse string, actor string) error {
	if alloc.BomSpecID > 0 && alloc.AllocatedG > 0 && alloc.AllocatedUnits == 0 {
		return r.deductBulkFinishedAllocationTx(ctx, tx, orderID, alloc, warehouse, actor)
	}
	if orderStockAllocationUsesUnits(alloc) {
		return r.deductBOMSpecFinishedInventoryAllocationTx(ctx, tx, orderID, alloc, warehouse, actor)
	}
	warehouse = strings.TrimSpace(warehouse)
	if warehouse == "" {
		warehouse = "finished_goods"
	}
	productName := strings.TrimSpace(alloc.ProductName)
	if productName == "" {
		_ = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(name,'') FROM %s.products WHERE id=$1`, r.schema), alloc.ProductID).Scan(&productName)
	}

	var beforeUnits, beforeLooseG int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT onhand_units,onhand_loose_g
		FROM %s.finished_inventory
		WHERE product_id=$1 AND bom_spec_id=0 AND spec_g=$2 AND warehouse=$3
		FOR UPDATE
	`, r.schema), alloc.ProductID, alloc.SpecG, warehouse).Scan(&beforeUnits, &beforeLooseG)
	if err != nil && err != pgx.ErrNoRows {
		return err
	}
	beforeQty := inventorydomain.Quantity{Units: beforeUnits, LooseG: beforeLooseG}
	beforeG, err := inventorydomain.TotalGrams(alloc.SpecG, beforeQty)
	if err != nil {
		return err
	}
	afterQty, deductedG, gapG, err := inventorydomain.Deduct(alloc.SpecG, beforeQty, alloc.AllocatedG)
	if err != nil {
		return err
	}
	if gapG > 0 || deductedG != alloc.AllocatedG {
		return fmt.Errorf("finished inventory insufficient: %s", alloc.BatchCode)
	}
	afterG, err := inventorydomain.TotalGrams(alloc.SpecG, afterQty)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.finished_inventory(product_id,bom_spec_id,bom_variant_id,spec_g,warehouse,onhand_units,onhand_loose_g,updated_at)
		VALUES($1,0,0,$2,$3,$4,$5,now())
		ON CONFLICT (product_id,bom_spec_id,spec_g,warehouse) DO UPDATE
		SET onhand_units=excluded.onhand_units,
		    onhand_loose_g=excluded.onhand_loose_g,
		    updated_at=now()
	`, r.schema), alloc.ProductID, alloc.SpecG, warehouse, afterQty.Units, afterQty.LooseG); err != nil {
		return err
	}
	return r.recordOrderStockDeductionTx(ctx, tx, orderID, alloc, productName, warehouse, beforeG, -alloc.AllocatedG, afterG, beforeUnits, afterQty.Units-beforeUnits, afterQty.Units, actor)
}

func (r Repository) deductBOMSpecFinishedInventoryAllocationTx(ctx context.Context, tx pgx.Tx, orderID int64, alloc orderStockDeductionAllocation, warehouse string, actor string) error {
	warehouse = strings.TrimSpace(warehouse)
	if warehouse == "" {
		warehouse = "finished_goods"
	}
	productName := strings.TrimSpace(alloc.ProductName)
	if productName == "" {
		_ = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(name,'') FROM %s.products WHERE id=$1`, r.schema), alloc.ProductID).Scan(&productName)
	}
	var beforeUnits, inventoryVariantID int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT onhand_units,COALESCE(bom_variant_id,0)
		FROM %s.finished_inventory
		WHERE product_id=$1 AND bom_spec_id=$2 AND spec_g=0 AND warehouse=$3
		FOR UPDATE
	`, r.schema), alloc.ProductID, alloc.BomSpecID, warehouse).Scan(&beforeUnits, &inventoryVariantID)
	if err != nil && err != pgx.ErrNoRows {
		return err
	}
	if beforeUnits < alloc.AllocatedUnits {
		return fmt.Errorf("finished BOM spec inventory insufficient: %s", alloc.BatchCode)
	}
	if alloc.BomVariantID <= 0 {
		alloc.BomVariantID = inventoryVariantID
	}
	afterUnits := beforeUnits - alloc.AllocatedUnits
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.finished_inventory(
			product_id,bom_spec_id,bom_variant_id,spec_g,warehouse,onhand_units,onhand_loose_g,updated_at
		) VALUES($1,$2,$3,0,$4,$5,0,now())
		ON CONFLICT (product_id,bom_spec_id,spec_g,warehouse) DO UPDATE
		SET bom_variant_id=CASE
				WHEN %s.finished_inventory.bom_variant_id>0 THEN %s.finished_inventory.bom_variant_id
				ELSE excluded.bom_variant_id
			END,
		    onhand_units=excluded.onhand_units,
		    updated_at=now()
	`, r.schema, r.schema, r.schema), alloc.ProductID, alloc.BomSpecID, alloc.BomVariantID, warehouse, afterUnits); err != nil {
		return err
	}
	return r.recordOrderStockDeductionTx(
		ctx, tx, orderID, alloc, productName, warehouse,
		0, 0, 0, beforeUnits, -alloc.AllocatedUnits, afterUnits, actor,
	)
}

func (r Repository) deductOrderSourceWarehouseItemsTx(ctx context.Context, tx pgx.Tx, orderID int64, warehouse string, actor string) error {
	return r.deductRemainingDeliveryTx(ctx, tx, orderID, warehouse, actor, false)
}

const ordinaryFactorySale = `COALESCE(NULLIF(o.source_warehouse,''),'finished_goods')='finished_goods'
	AND COALESCE(to_jsonb(o)->>'fulfillment_mode','')=''
	AND COALESCE(to_jsonb(o)->>'delivery_mode','ship')='ship'`

var errFactoryVariantShortage = errors.New("订单同版本的可用成品批次不足，请核对成品仓库存和其他订单预留")
var errReservedVariantMismatch = errors.New("实际成品批次与预留的规格版本不符")

func (r Repository) deductRemainingDeliveryTx(ctx context.Context, tx pgx.Tx, orderID int64, warehouse, actor string, purchase bool, already ...orderStockDeductionAllocation) error {
	// Existing reservations are handled separately and retain their batch identity.
	// For an unreserved factory sale constrain FIFO before choosing any batches.
	var ordinary, onDemand bool
	if !purchase && warehouse == "finished_goods" {
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT `+ordinaryFactorySale+`,
  COALESCE(to_jsonb(o)->>'fulfillment_mode','')='on_demand'
  AND COALESCE(to_jsonb(o)->>'portal_service_code','')='direct_ship'
  AND COALESCE(to_jsonb(o)->>'delivery_mode','ship')='ship'
 FROM %s.orders o WHERE o.id=$1`, r.schema), orderID).Scan(&ordinary, &onDemand); err != nil {
			return err
		}
	}
	var bulk []bulkDeliveryLine
	bulkIDs := []int64{} // A NULL array would also filter out ordinary order lines.
	if onDemand {
		var err error
		bulk, err = r.onDemandBulkLines(ctx, tx, orderID)
		if err != nil {
			return err
		}
		for _, l := range bulk {
			bulkIDs = append(bulkIDs, l.id)
		}
	}
	requireVariant := func(spec, variant int64) bool {
		return purchase || (ordinary && spec > 0 && variant > 0)
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT oi.product_id,
		       COALESCE(oi.bom_spec_id,0)::bigint AS bom_spec_id,
		       MAX(COALESCE(oi.bom_variant_id,0))::bigint AS bom_variant_id,
		       COALESCE(NULLIF(oi.item_name,''), NULLIF(p.name,''), '') AS product_name,
		       CASE WHEN COALESCE(oi.bom_spec_id,0)>0 THEN 0
		            ELSE COALESCE(NULLIF(regexp_replace(COALESCE(oi.spec,''), '[^0-9]', '', 'g'), ''), '0')::bigint
		       END AS spec_g,
		       SUM(GREATEST(0,COALESCE(oi.qty,0)-COALESCE((to_jsonb(oi)->>'resolution_closed_qty')::numeric,0)))::bigint AS units
		FROM %s.order_items oi
		LEFT JOIN %s.products p ON p.id=oi.product_id
		WHERE oi.order_id=$1 AND oi.id <> ALL($2::bigint[]) AND oi.qty>COALESCE((to_jsonb(oi)->>'resolution_closed_qty')::numeric,0)
		GROUP BY oi.product_id, oi.bom_spec_id, oi.bom_variant_id, oi.item_name, p.name,
		         CASE WHEN COALESCE(oi.bom_spec_id,0)>0 THEN 0
		              ELSE COALESCE(NULLIF(regexp_replace(COALESCE(oi.spec,''), '[^0-9]', '', 'g'), ''), '0')::bigint
		         END
	`, r.schema, r.schema), orderID, bulkIDs)
	if err != nil {
		return err
	}
	defer rows.Close()

	items := make([]orderStockItem, 0)
	for rows.Next() {
		var alloc orderStockDeductionAllocation
		var units int64
		if err := rows.Scan(&alloc.ProductID, &alloc.BomSpecID, &alloc.BomVariantID, &alloc.ProductName, &alloc.SpecG, &units); err != nil {
			return err
		}
		if alloc.ProductID <= 0 || units <= 0 {
			continue
		}
		items = append(items, orderStockItem{
			RequireFactoryVariant: requireVariant(alloc.BomSpecID, alloc.BomVariantID),
			ProductID:             alloc.ProductID,
			BomSpecID:             alloc.BomSpecID,
			BomVariantID:          alloc.BomVariantID,
			ProductName:           alloc.ProductName,
			SpecG:                 alloc.SpecG,
			Units:                 units,
			NeedG:                 alloc.AllocatedG,
		})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	items, err = r.canonicalizeOrderStockItems(ctx, tx, items)
	if err != nil {
		return err
	}
	if len(already) > 0 {
		// The reserved batches have been deducted above. Use ordinary stock only for the remaining delivery.
		for _, a := range already {
			g, n := a.AllocatedG, a.AllocatedUnits
			for i := range items {
				item := &items[i]
				if item.ProductID != a.ProductID || item.BomSpecID != a.BomSpecID || item.BomVariantID != a.BomVariantID || item.BomSpecID == 0 && item.SpecG != a.SpecG {
					continue
				}
				if orderStockItemUsesUnits(*item) {
					take := min(n, item.Units)
					n -= take
					item.Units -= take
				} else {
					take := min(g, item.NeedG)
					g -= take
					item.NeedG -= take
				}
			}
		}
		rest := items[:0]
		for _, i := range items {
			if orderStockItemUsesUnits(i) && i.Units > 0 || !orderStockItemUsesUnits(i) && i.NeedG > 0 {
				rest = append(rest, i)
			}
		}
		items = rest
	}
	allocations := make([]orderStockDeductionAllocation, 0, len(items))
	for _, item := range items {
		alloc := orderStockDeductionAllocation{
			ProductID:    item.ProductID,
			BomSpecID:    item.BomSpecID,
			BomVariantID: item.BomVariantID,
			ProductName:  item.ProductName,
			SpecG:        item.SpecG,
			BatchCode:    "SOURCE-WH:" + warehouse,
		}
		if orderStockItemUsesUnits(item) {
			alloc.AllocatedUnits = item.Units
		} else {
			alloc.AllocatedG = item.NeedG
		}
		allocations = append(allocations, alloc)
	}
	identities := allocations
	for _, l := range bulk {
		identities = append(identities, l.orderStockDeductionAllocation)
	}
	if err := lockFinishedInventoryIdentitiesTx(ctx, tx, r.schema, identities); err != nil {
		return err
	}

	if len(bulk) > 0 {
		if err := r.deductOnDemandBulkTx(ctx, tx, orderID, bulk, actor); err != nil {
			return err
		}
	}
	if len(items) > 0 {
		preview, err := r.previewOrderStockBatches(ctx, tx, items, orderID, true, warehouse)
		if err != nil {
			return err
		}
		if !preview.Sufficient {
			for _, line := range preview.Lines {
				if ordinary && !line.Sufficient && requireVariant(line.BomSpecID, line.BomVariantID) {
					return errFactoryVariantShortage
				}
			}
			return fmt.Errorf("finished stock batch insufficient")
		}
		batchAllocations := make([]orderStockDeductionAllocation, 0)
		for _, line := range preview.Lines {
			for _, batch := range line.Allocations {
				if (batch.AllocatedG <= 0 && batch.AllocatedUnits <= 0) || strings.TrimSpace(batch.BatchCode) == "" {
					continue
				}
				batchAllocations = append(batchAllocations, orderStockDeductionAllocation{
					RequireFactoryVariant: requireVariant(line.BomSpecID, line.BomVariantID),
					ProductID:             line.ProductID,
					BomSpecID:             line.BomSpecID,
					BomVariantID:          line.BomVariantID,
					ProductName:           line.ProductName,
					SpecG:                 line.SpecG,
					BatchID:               batch.BatchID,
					BatchCode:             batch.BatchCode,
					AllocatedG:            batch.AllocatedG,
					AllocatedUnits:        batch.AllocatedUnits,
				})
			}
		}
		if len(batchAllocations) > 0 {
			for _, alloc := range batchAllocations {
				if alloc.RequireFactoryVariant && alloc.BatchID > 0 && alloc.BomSpecID > 0 {
					if err := r.recordFactoryShipmentAllocationTx(ctx, tx, orderID, warehouse, actor, alloc); err != nil {
						return err
					}
				}
			}
			for _, alloc := range batchAllocations {
				if alloc.BatchID > 0 {
					if err := r.deductFinishedBatchAllocationTx(ctx, tx, orderID, alloc, warehouse, actor); err != nil {
						return err
					}
					continue
				}
				if err := r.deductLegacyFinishedInventoryAllocationTx(ctx, tx, orderID, alloc, warehouse, actor); err != nil {
					return err
				}
			}
			return nil
		}
	}

	for _, alloc := range allocations {
		if err := r.deductLegacyFinishedInventoryAllocationTx(ctx, tx, orderID, alloc, warehouse, actor); err != nil {
			return err
		}
	}
	return nil
}

func (r Repository) recordOrderStockDeductionTx(ctx context.Context, tx pgx.Tx, orderID int64, alloc orderStockDeductionAllocation, itemName, warehouse string, beforeG, changeG, afterG, beforeUnits, changeUnits, afterUnits int64, actor string) error {
	if alloc.ParcelID > 0 {
		_, err := tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.stock_ledger_entries(item_type,item_id,item_name,owner_customer_id,bom_spec_id,bom_variant_id,spec_g,warehouse,source_doc_type,source_doc_id,source_batch_code,qty_before_g,qty_change_g,qty_after_g,qty_before_units,qty_change_units,qty_after_units,operator)
  VALUES('finished_product',$1,$2,$3,$4,$5,$6,$7,'customer_processing_parcel',$8,$9,$10,$11,$12,$13,$14,$15,$16)`, r.schema), alloc.ProductID, itemName, alloc.OwnerCustomerID, alloc.BomSpecID, alloc.BomVariantID, alloc.SpecG, warehouse, alloc.ParcelID, alloc.BatchCode, beforeG, changeG, afterG, beforeUnits, changeUnits, afterUnits, actor)
		return err
	}
	warehouse = strings.TrimSpace(warehouse)
	if warehouse == "" {
		warehouse = "finished_goods"
	}
	args := []any{alloc.ProductID, itemName, alloc.BomSpecID, alloc.BomVariantID, alloc.SpecG, warehouse,
		salesOrderShipmentStockSource, orderID, alloc.BatchCode,
		beforeG, changeG, afterG,
		beforeUnits, changeUnits, afterUnits,
		actor}
	ownerColumn, ownerValue := "", ""
	if alloc.OwnerCustomerID > 0 {
		ownerColumn = ",owner_customer_id"
		ownerValue = ",$17"
		args = append(args, alloc.OwnerCustomerID)
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.stock_ledger_entries(
			item_type,item_id,item_name,bom_spec_id,bom_variant_id,spec_g,warehouse,
			source_doc_type,source_doc_id,source_batch_code,source_batch_id,
			qty_before_g,qty_change_g,qty_after_g,
			qty_before_units,qty_change_units,qty_after_units,
			operator,created_at%s
		) VALUES('finished_product',$1,$2,$3,$4,$5,$6,$7,$8,$9,'',$10,$11,$12,$13,$14,$15,$16,now()%s)
	`, r.schema, ownerColumn, ownerValue), args...); err != nil {
		return err
	}
	deductionSource := salesOrderShipmentStockSource
	if alloc.BatchID > 0 {
		deductionSource = inventorydomain.TraceableShipmentAggregateSyncSource
	}
	_, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.order_stock_deductions(
			order_id,product_id,bom_spec_id,bom_variant_id,spec_g,batch_id,batch_code,deducted_g,deducted_units,
			source_doc_type,source_doc_id,operator,created_at
		) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,now())
		ON CONFLICT(order_id,product_id,bom_spec_id,batch_code) DO NOTHING
	`, r.schema),
		orderID, alloc.ProductID, alloc.BomSpecID, alloc.BomVariantID, alloc.SpecG,
		alloc.BatchID, alloc.BatchCode, alloc.AllocatedG, alloc.AllocatedUnits,
		deductionSource, orderID, actor,
	)
	return err
}

// Saving a newly shipped status is an inventory action, just like tracking fill.
// Unchanged historical shipping states never trigger retroactive deductions.
func (r Repository) applySavedOrderShipmentTx(ctx context.Context, tx pgx.Tx, orderID, previousStatusID, nextStatusID int64, actor string) error {
	if nextStatusID <= 0 || previousStatusID == nextStatusID {
		return nil
	}
	next, err := lookupStatusName(ctx, tx, r.schema, "ship_statuses", nextStatusID)
	if err != nil {
		return err
	}
	isShipped := func(s string) bool {
		switch strings.TrimSpace(s) {
		case "已发货", "已出库", "已签收", "已收货", "已完成":
			return true
		}
		return false
	}
	if !isShipped(next) {
		return nil
	}
	previous := ""
	if previousStatusID > 0 {
		previous, err = lookupStatusName(ctx, tx, r.schema, "ship_statuses", previousStatusID)
		if err != nil {
			return err
		}
		if isShipped(previous) {
			return nil
		}
	}
	if err = r.deductOrderAllocatedStockTx(ctx, tx, orderID, actor); err != nil {
		return err
	}
	if savedShipmentNotice(previous, next) {
		var tracking string
		if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(ship_tracking_no,'') FROM %s.orders WHERE id=$1`, r.schema), orderID).Scan(&tracking); err != nil {
			return err
		}
		if err = recordShipmentNotices(ctx, tx, r.schema, orderID, 0, tracking); err != nil {
			return err
		}
	}
	return nil
}
