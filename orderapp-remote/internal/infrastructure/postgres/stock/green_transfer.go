package stock

import (
	"context"
	"fmt"
	"math"
	"sort"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/stock"
	pg "orderapp/internal/infrastructure/postgres"
)

func isCustomerGreenTransferTx(ctx context.Context, tx pgx.Tx, s string, product, owner int64, from, to string) (bool, error) {
	if owner <= 0 || from == "" || to == "" || from == to {
		return false, nil
	}
	var yes bool
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %[1]s.products p, %[1]s.warehouses f, %[1]s.warehouses t WHERE p.id=$1 AND to_jsonb(p)->>'product_kind'='green_bean' AND f.code=$3 AND t.code=$4 AND f.active AND t.active AND f.customer_id=$2 AND t.customer_id=f.customer_id AND f.kind IN ('finished','finished_goods') AND t.kind IN ('raw','raw_materials'))`, s), product, owner, from, to).Scan(&yes)
	return yes, err
}

func lockGreenTransferCustomersTx(ctx context.Context, tx pgx.Tx, doc app.StockDocumentDetail) error {
	if doc.Purpose != app.PurposeMaterialTransfer {
		return nil
	}
	owners := map[int64]bool{}
	for _, item := range doc.Items {
		if item.ItemType != itemTypeFinishedProduct || item.OwnerCustomerID <= 0 {
			continue
		}
		// Include reversals even if warehouse or catalog attributes changed after posting.
		owners[item.OwnerCustomerID] = true
	}
	ids := []int64{}
	for owner := range owners {
		ids = append(ids, owner)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, owner := range ids {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", fmt.Sprintf("mini-direct-ship:%d", owner)); err != nil {
			return err
		}
	}
	return nil
}

// Older dropship holds on bulk beans recorded sales units. Translate each
// order line with its own frozen net weight before subtracting shipped grams.
// The fulfillment allocation and sales allocation can represent the same hold.
func greenTransferReservedTx(ctx context.Context, tx pgx.Tx, s string, batch, g, n int64, bulk bool) (int64, int64, error) {
	sg, sn, _, err := transferSalesReservedTx(ctx, tx, s, batch)
	if err != nil {
		return 0, 0, err
	}
	alloc := `SELECT 0::bigint order_id,0::numeric hold WHERE false`
	direct, deduct := alloc, alloc
	// With a legacy unit-only hold and no evidence of the sales unit weight,
	// protect the entire source batch until the hold is reconciled.
	weight := "b.qty_g::numeric"
	join := ""
	hasItems, err := stockSchemaRelationExistsTx(ctx, tx, s, "order_items")
	if err != nil {
		return 0, 0, err
	}
	if bulk && hasItems {
		join = fmt.Sprintf("LEFT JOIN %s.order_items i ON i.id=COALESCE((to_jsonb(a)->>'order_item_id')::bigint,0)", s)
		weight = "COALESCE(NULLIF((to_jsonb(i)->>'material_unit_weight_g')::numeric,0),NULLIF((to_jsonb(i)->'weight_snapshot_json'->>'material_unit_weight_g')::numeric,0),b.qty_g::numeric)"
	}
	allocated, directAllocated, deducted := "a.allocated_units", "GREATEST(a.allocated_units,a.allocated_qty)", "d.deducted_units"
	if bulk {
		allocated = "CASE WHEN a.allocated_g>0 THEN a.allocated_g ELSE a.allocated_units*" + weight + " END"
		directAllocated = "CASE WHEN a.allocated_g>0 THEN a.allocated_g ELSE GREATEST(a.allocated_units,a.allocated_qty)*" + weight + " END"
		deducted = "d.deducted_g"
	}
	has, err := stockSchemaRelationExistsTx(ctx, tx, s, "order_stock_batch_allocations")
	if err != nil {
		return 0, 0, err
	}
	if has {
		alloc = fmt.Sprintf(`SELECT a.order_id,SUM(%s) hold FROM %s.order_stock_batch_allocations a JOIN b ON (a.batch_id=b.id OR a.batch_code=b.batch_code) %s GROUP BY a.order_id`, allocated, s, join)
	}
	has, err = stockSchemaRelationExistsTx(ctx, tx, s, "customer_direct_ship_request_allocations")
	if err != nil {
		return 0, 0, err
	}
	if has {
		direct = fmt.Sprintf(`SELECT a.order_id,SUM(%s) hold FROM %s.customer_direct_ship_request_allocations a JOIN b ON (a.batch_id=b.id OR a.batch_code=b.batch_code) %s WHERE a.status='reserved' GROUP BY a.order_id`, directAllocated, s, join)
	}
	has, err = stockSchemaRelationExistsTx(ctx, tx, s, "order_stock_deductions")
	if err != nil {
		return 0, 0, err
	}
	if has {
		deduct = fmt.Sprintf(`SELECT d.order_id,SUM(%s) hold FROM %s.order_stock_deductions d JOIN b ON (d.batch_id=b.id OR d.batch_code=b.batch_code) GROUP BY d.order_id`, deducted, s)
	}
	var outstanding int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`WITH b AS (SELECT id,batch_code,qty_g FROM %s.stock_batches WHERE id=$1), a AS(%s), d AS(%s), live AS(%s)
 SELECT COALESCE(SUM(GREATEST(COALESCE(a.hold,0)-COALESCE(d.hold,0),COALESCE(live.hold,0),0)),0)::bigint FROM a FULL JOIN live USING(order_id) LEFT JOIN d ON d.order_id=COALESCE(a.order_id,live.order_id) `, s, alloc, deduct, direct), batch).Scan(&outstanding)
	if bulk {
		return g - sg + outstanding, n - sn, err
	}
	return g, n - sn + outstanding, err
}

func greenMaterialTx(ctx context.Context, tx pgx.Tx, s string, owner, product int64, name, actor string) (int64, string, error) {
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", fmt.Sprintf("green-sale/%d/%d", owner, product)); err != nil {
		return 0, "", err
	}
	var id int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT material_id FROM %s.customer_green_sale_materials WHERE customer_id=$1 AND product_id=$2 FOR UPDATE`, s), owner, product).Scan(&id)
	if err != nil && err != pgx.ErrNoRows {
		return 0, "", err
	}
	if id == 0 {
		has, err := stockSchemaRelationExistsTx(ctx, tx, s, "customer_green_receipts")
		if err != nil {
			return 0, "", err
		}
		if has {
			var multiple bool
			err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(MIN(r.material_id),0),COUNT(DISTINCT r.material_id)>1 FROM %[1]s.customer_green_receipts r JOIN %[1]s.customer_stock_entitlements e ON e.id=r.entitlement_id WHERE e.customer_id=$1 AND e.product_id=$2`, s), owner, product).Scan(&id, &multiple)
			if err != nil {
				return 0, "", err
			}
			if multiple {
				return 0, "", fmt.Errorf("同款生豆关联多个客户原料，请先核对物料映射")
			}
		}
		if id == 0 {
			var code string
			id, code, err = pg.NextMaterialIdentity(ctx, tx, s, owner)
			if err != nil {
				return 0, "", err
			}
			if _, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.materials(id,code,name,kind,unit,cost_unit,owner_customer_id,is_customer_supplied) VALUES($1,$2,$3,'bean','kg','kg',$4,true)`, s), id, code, name, owner); err != nil {
				return 0, "", err
			}
			if err = pg.AuditInsertTx(ctx, tx, s, actor, "material", &id, "create_customer_green_material", nil, nil, nil, pg.AuditMeta{"customer_id": owner, "product_id": product}); err != nil {
				return 0, "", err
			}
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.customer_green_sale_materials(customer_id,product_id,material_id) VALUES($1,$2,$3)`, s), owner, product, id); err != nil {
			return 0, "", err
		}
	}
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT id,name FROM %s.materials WHERE id=$1 AND owner_customer_id=$2 AND kind IN ('bean','raw_bean','raw-bean','green_bean','green-bean') AND unit='kg' AND deprecated_at IS NULL AND NOT is_semi_finished FOR UPDATE`, s), id, owner).Scan(&id, &name)
	if err == pgx.ErrNoRows {
		return 0, "", fmt.Errorf("该生豆关联的客户原料已停用或归属、单位不符，请先核对")
	}
	return id, name, err
}

func greenPackageGrams(ctx context.Context, tx pgx.Tx, s string, batch int64) (int64, error) {
	has, err := stockSchemaRelationExistsTx(ctx, tx, s, "customer_stock_entitlement_receipts")
	if err != nil {
		return 0, err
	}
	if has {
		var grams int64
		var distinct int
		err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(MIN(weight),0),COUNT(DISTINCT weight) FROM (SELECT COALESCE(NULLIF((to_jsonb(i)->>'material_unit_weight_g')::numeric,0),NULLIF((to_jsonb(i)->'weight_snapshot_json'->>'material_unit_weight_g')::numeric,0),0) weight FROM %[1]s.customer_stock_entitlement_receipts r JOIN %[1]s.customer_stock_entitlements e ON e.id=r.entitlement_id JOIN %[1]s.order_items i ON i.id=e.source_order_item_id WHERE r.stock_batch_id=$1) src`, s), batch).Scan(&grams, &distinct)
		if err != nil {
			return 0, err
		}
		if distinct == 1 && grams > 0 {
			return grams, nil
		}
	}
	return 0, fmt.Errorf("来源批次缺少唯一的冻结单位净重，不能将件数换算为客户原料")
}

func (r Repository) postGreenTransferTx(ctx context.Context, tx pgx.Tx, doc app.StockDocumentDetail, item *app.StockDocumentItemRow, actor string) error {
	var id, originalG, originalUnits int64
	var name, quality string
	var cost float64
	var unavailable bool
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT id,item_name,qty_g,qty_units,quality_status,unit_cost,cost_unavailable FROM %s.stock_batches WHERE batch_code=$1 FOR UPDATE`, r.schema), item.BatchCode).Scan(&id, &name, &originalG, &originalUnits, &quality, &cost, &unavailable)
	if err != nil {
		return err
	}
	if name == "" {
		if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT name FROM %s.products WHERE id=$1", r.schema), item.ProductID).Scan(&name); err != nil {
			return err
		}
	}
	grams := item.QtyG
	sourceGrams := grams
	if item.QtyUnits > 0 {
		per := item.SpecG
		if per == 0 && originalG > 0 && originalUnits > 0 && originalG%originalUnits == 0 {
			per = originalG / originalUnits
		}
		if per == 0 {
			per, err = greenPackageGrams(ctx, tx, r.schema, id)
			if err != nil {
				return err
			}
		}
		if item.QtyUnits > math.MaxInt64/per {
			return fmt.Errorf("转仓重量过大")
		}
		grams = item.QtyUnits * per
		sourceGrams = grams
		if originalG == 0 {
			sourceGrams = 0
			cost = cost * 1000 / float64(per)
		} else if originalUnits <= 0 || originalG/originalUnits != per || originalG%originalUnits != 0 {
			return fmt.Errorf("批次件数与冻结净重不符")
		}
	}
	if grams <= 0 {
		return fmt.Errorf("转入客户原料的重量必须大于零")
	}
	mat, materialName, err := greenMaterialTx(ctx, tx, r.schema, item.OwnerCustomerID, item.ProductID, name, actor)
	if err != nil {
		return err
	}
	targetCode := fmt.Sprintf("GR-TR-%010d", item.ID)
	mb, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.stock_batches SET remaining_g=remaining_g-$2,remaining_units=remaining_units-$3 WHERE id=$1 AND remaining_g>=$2 AND remaining_units>=$3`, r.schema), id, sourceGrams, item.QtyUnits)
	if err != nil {
		return err
	}
	if mb.RowsAffected() != 1 {
		return fmt.Errorf("原成品批次可转数量不足")
	}
	var materialBatch, mirror int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.material_batches(batch_code,material_id,material_name,owner_customer_id,supplier,received_g,qty_g,remaining_g,unit_cost,cost_unavailable,status,quality_status,note,received_at) VALUES($1,$2,$3,$4,'green_material_transfer',$5,$5,$5,$6,$7,'active',$8,$9,now()) RETURNING id`, r.schema), targetCode, mat, materialName, item.OwnerCustomerID, grams, cost, unavailable, quality, doc.EntryNo+" · "+item.BatchCode).Scan(&materialBatch)
	if err != nil {
		return err
	}
	before, _, err := materialWarehouseBalanceTx(ctx, tx, r.schema, mat, item.ToWarehouse)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.material_batch_locations(material_batch_id,batch_code,material_id,warehouse,qty_g) VALUES($1,$2,$3,$4,$5)`, r.schema), materialBatch, targetCode, mat, item.ToWarehouse, grams); err != nil {
		return err
	}
	err = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.stock_batches(batch_code,item_type,item_id,item_name,owner_customer_id,qty_g,remaining_g,quality_status,unit_cost,cost_unavailable,source_doc_type,source_doc_id,source_batch_id,operator) VALUES($1,'material',$2,$3,$4,$5,$5,$6,$7,$8,'green_material_transfer',$9,$10,$11) RETURNING id`, r.schema), targetCode, mat, materialName, item.OwnerCustomerID, grams, quality, cost, unavailable, item.ID, item.BatchCode, actor).Scan(&mirror)
	if err != nil {
		return err
	}
	ledgerGrams := sourceGrams
	if item.BomSpecID > 0 && item.QtyUnits > 0 {
		ledgerGrams = 0
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.stock_entry_finished_batch_moves(stock_entry_id,stock_entry_item_id,source_batch_id,source_batch_code,target_batch_id,target_batch_code,bom_spec_id,bom_variant_id,spec_g,qty_g,qty_units) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, r.schema), doc.ID, item.ID, id, item.BatchCode, mirror, targetCode, item.BomSpecID, item.BomVariantID, item.SpecG, ledgerGrams, item.QtyUnits); err != nil {
		return err
	}
	if err = r.greenTransferLedgerTx(ctx, tx, doc, *item, name, materialName, actor, mat, targetCode, sourceGrams, item.QtyUnits, grams, before, false); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.stock_entry_items SET item_name=$2,unit_cost=$3,total_cost=$4 WHERE id=$1`, r.schema), item.ID, name, cost, float64(grams)*cost/1000); err != nil {
		return err
	}
	item.BatchCode = targetCode
	return nil
}

// The finished side retains its frozen product identity. Only the material side
// of the movement has a kg inventory balance, including packed sources.
func (r Repository) greenTransferLedgerTx(ctx context.Context, tx pgx.Tx, doc app.StockDocumentDetail, item app.StockDocumentItemRow, name, materialName, actor string, mat int64, target string, sourceG, n, grams, materialBefore int64, reverse bool) error {
	sourceType := "stock_entry"
	sign := int64(1)
	if reverse {
		sourceType = "stock_entry_cancel"
		sign = -1
	}
	priorN, priorLoose, err := finishedInventoryQtyIdentityOwnedStockTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.SpecG, item.FromWarehouse, item.OwnerCustomerID)
	if err != nil {
		return err
	}
	looseG := item.QtyG
	nextN, nextLoose := priorN-sign*n, priorLoose-sign*looseG
	if nextN < 0 || nextLoose < 0 {
		return fmt.Errorf("来源仓库余额不足")
	}
	if err = upsertFinishedInventoryIdentityOwnedStockTx(ctx, tx, r.schema, item.ProductID, item.BomSpecID, item.BomVariantID, item.SpecG, item.FromWarehouse, nextN, nextLoose, item.OwnerCustomerID); err != nil {
		return err
	}
	priorG := priorLoose + priorN*item.SpecG
	if item.BomSpecID > 0 && n > 0 {
		priorG = 0
		sourceG = 0
	}
	if err = insertLedgerTx(ctx, tx, r.schema, ledgerEntry{ItemType: itemTypeFinishedProduct, ItemID: item.ProductID, ItemName: name, OwnerCustomerID: item.OwnerCustomerID, SpecG: item.SpecG, BomSpecID: item.BomSpecID, BomVariantID: item.BomVariantID, Warehouse: item.FromWarehouse, SourceDocType: sourceType, SourceDocID: doc.ID, SourceBatchCode: item.BatchCode, SourceBatchID: doc.EntryNo, BeforeG: priorG, ChangeG: -sign * sourceG, AfterG: priorG - sign*sourceG, BeforeUnits: priorN, ChangeUnits: -sign * n, AfterUnits: nextN, Operator: actor}); err != nil {
		return err
	}
	return insertLedgerTx(ctx, tx, r.schema, ledgerEntry{ItemType: itemTypeMaterial, ItemID: mat, ItemName: materialName, OwnerCustomerID: item.OwnerCustomerID, Warehouse: item.ToWarehouse, SourceDocType: sourceType, SourceDocID: doc.ID, SourceBatchCode: target, SourceBatchID: doc.EntryNo, BeforeG: materialBefore, ChangeG: sign * grams, AfterG: materialBefore + sign*grams, Operator: actor})
}

func (r Repository) reverseGreenTransferTx(ctx context.Context, tx pgx.Tx, doc app.StockDocumentDetail, item app.StockDocumentItemRow, actor string) (bool, error) {
	var sourceID, mirror, mat, mb, grams, srcG, n, remaining, mbRemaining, locG int64
	var sourceCode, target, name, quality string
	// Ordinary material consumption locks the master before its batch/location.
	// Follow the same order when reversing, then check the locked balances.
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT m.id FROM %[1]s.stock_batches b JOIN %[1]s.materials m ON m.id=b.item_id AND m.owner_customer_id=b.owner_customer_id
      WHERE b.source_doc_type='green_material_transfer' AND b.source_doc_id=$1 AND b.item_type='material' FOR UPDATE OF m`, r.schema), item.ID).Scan(&mat)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return true, err
	}
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT m.source_batch_id,m.source_batch_code,b.id,b.batch_code,b.item_id,b.item_name,mb.id,b.qty_g,m.qty_g,m.qty_units,b.remaining_g,mb.remaining_g,loc.qty_g,mb.quality_status
 FROM %[1]s.stock_entry_finished_batch_moves m JOIN %[1]s.stock_batches b ON b.id=m.target_batch_id AND b.item_type='material' AND b.source_doc_type='green_material_transfer' AND b.source_doc_id=m.stock_entry_item_id
 JOIN %[1]s.material_batches mb ON mb.batch_code=b.batch_code AND mb.material_id=b.item_id AND mb.owner_customer_id=b.owner_customer_id
 JOIN %[1]s.material_batch_locations loc ON loc.material_batch_id=mb.id AND loc.warehouse=$2
 WHERE m.stock_entry_item_id=$1 AND b.owner_customer_id=$3 FOR UPDATE OF b,mb,loc`, r.schema), item.ID, item.ToWarehouse, item.OwnerCustomerID).Scan(&sourceID, &sourceCode, &mirror, &target, &mat, &name, &mb, &grams, &srcG, &n, &remaining, &mbRemaining, &locG, &quality)
	if err == pgx.ErrNoRows {
		return true, fmt.Errorf("客户原料已转出或批次记录缺失，无法撤销该转仓单")
	}
	if err != nil {
		return true, err
	}
	if remaining != grams || mbRemaining != grams || locG != grams {
		return true, fmt.Errorf("该批客户原料已领用或移位，不能撤销转仓")
	}
	unbound, err := hasUnboundTransferReservationTx(ctx, tx, r.schema, mat, item.OwnerCustomerID, item.ToWarehouse, false)
	if err != nil {
		return true, err
	}
	reservedG, reservedN, err := transferReservedTx(ctx, tx, r.schema, mb, mat, item.OwnerCustomerID, item.ToWarehouse, false)
	if err != nil {
		return true, err
	}
	if unbound || reservedG > 0 || reservedN > 0 {
		return true, fmt.Errorf("客户原料已有预留，不能撤销转仓")
	}
	var originalQuality string
	var originalG int64
	err = tx.QueryRow(ctx, fmt.Sprintf("SELECT quality_status,qty_g FROM %s.stock_batches WHERE id=$1 FOR UPDATE", r.schema), sourceID).Scan(&originalQuality, &originalG)
	if err != nil {
		return true, err
	}
	if originalQuality != quality {
		return true, fmt.Errorf("转仓后批次质检状态已变更，请先核对")
	}
	before, _, err := materialWarehouseBalanceTx(ctx, tx, r.schema, mat, item.ToWarehouse)
	if err != nil {
		return true, err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.material_batch_locations SET qty_g=0,updated_at=now() WHERE material_batch_id=$1 AND warehouse=$2", r.schema), mb, item.ToWarehouse); err != nil {
		return true, err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.material_batches SET remaining_g=0 WHERE id=$1", r.schema), mb); err != nil {
		return true, err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.stock_batches SET remaining_g=0 WHERE id=$1", r.schema), mirror); err != nil {
		return true, err
	}
	restoreG := srcG
	if n > 0 && item.BomSpecID > 0 && originalG > 0 {
		restoreG = grams
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.stock_batches SET remaining_g=remaining_g+$2,remaining_units=remaining_units+$3 WHERE id=$1", r.schema), sourceID, restoreG, n); err != nil {
		return true, err
	}
	item.BatchCode = sourceCode
	return true, r.greenTransferLedgerTx(ctx, tx, doc, item, item.ItemName, name, actor, mat, target, srcG, n, grams, before, true)
}
