package customerstock

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"
	"orderapp/internal/domain/inventory"
	pg "orderapp/internal/infrastructure/postgres"
)

// Packed receipts allocate complete packages. Bulk receipts preserve grams,
// including partial receipts smaller than a sales unit.
func retainedRawQuantity(loose, units, outstanding, unitG int64) (int64, int64, error) {
	if outstanding <= 0 {
		return 0, 0, nil
	}
	if unitG <= 0 {
		return 0, 0, fmt.Errorf("留厂生豆销售行缺少冻结的单位净重")
	}
	if units == 0 {
		return min(loose, outstanding), 0, nil
	}
	count := min(units, outstanding/unitG)
	if count > math.MaxInt64/unitG {
		return 0, 0, fmt.Errorf("生豆收货重量超出范围")
	}
	return count * unitG, count, nil
}

type rawEntitlement struct {
	id, customer, order, promised, closed, received, rawG, variant, frozenG int64
	unit, orderNo                                                           string
}
type greenReceiptBatch struct {
	id, owner, grams int64
	quality, name    string
}

// Reclassify only the actual batch just posted by production in this same
// transaction. A sales promise never creates material stock.
func receiveRetainedGreenTx(ctx context.Context, tx pgx.Tx, schema string, run, product, spec, variant, specG, units, loose int64, key, code, warehouse, nos, actor string) (bool, error) {
	var eligible bool
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %[1]s.products p JOIN %[1]s.warehouses w ON w.code=$2 AND w.active AND w.customer_id>0 AND w.is_virtual AND w.kind IN ('raw','raw_materials') WHERE p.id=$1 AND to_jsonb(p)->>'product_kind'='green_bean')`, schema), product, warehouse).Scan(&eligible)
	if err != nil || !eligible {
		return false, err
	}
	var already bool
	if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %s.customer_green_receipts WHERE receipt_key=$1)", schema), key).Scan(&already); err != nil || already {
		return true, err
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT e.id,e.customer_id,o.id,e.promised_qty,COALESCE((to_jsonb(e)->>'closed_qty')::bigint,0),e.received_qty,e.raw_received_g,e.bom_variant_id,%[1]s.customer_stock_frozen_spec_g(to_jsonb(i)),COALESCE(NULLIF(v.inventory_unit,''),i.unit,''),o.order_no
FROM %[1]s.customer_stock_entitlements e JOIN %[1]s.orders o ON o.id=e.source_order_id JOIN %[1]s.order_items i ON i.id=e.source_order_item_id
LEFT JOIN %[1]s.production_bom_version_variants v ON v.id=e.bom_variant_id
WHERE e.status='active' AND NOT o.is_void AND COALESCE(to_jsonb(o)->>'resolution_status','open') NOT IN ('closed','cancelled') AND NOT COALESCE((to_jsonb(o)->>'fulfillment_paused')::boolean,false)
AND e.product_id=$1 AND e.bom_spec_id=$2 AND e.spec_g=$3 AND e.warehouse_code=$4 AND o.order_no=ANY(string_to_array(replace($5,' ',''),','))
ORDER BY e.created_at,e.id FOR UPDATE OF e`, schema), product, spec, specG, warehouse, nos)
	if err != nil {
		return true, err
	}
	lines, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (rawEntitlement, error) {
		var r rawEntitlement
		err := row.Scan(&r.id, &r.customer, &r.order, &r.promised, &r.closed, &r.received, &r.rawG, &r.variant, &r.frozenG, &r.unit, &r.orderNo)
		return r, err
	})
	if err != nil || len(lines) == 0 {
		return false, err
	}
	var b greenReceiptBatch
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT id,owner_customer_id,remaining_g,quality_status,item_name FROM %s.stock_batches WHERE batch_code=$1 AND item_type='finished_product' AND item_id=$2 AND bom_spec_id=$3 AND bom_variant_id=$4 AND spec_g=$5 FOR UPDATE`, schema), code, product, spec, variant, specG).Scan(&b.id, &b.owner, &b.grams, &b.quality, &b.name)
	if err != nil {
		return true, err
	}
	for _, e := range lines {
		if e.variant != variant || e.customer != b.owner {
			return true, fmt.Errorf("留厂原料货主或销售冻结规格不符")
		}
		per := inventory.BulkWeightUnitGrams(e.unit)
		if per == 0 {
			per = e.frozenG
		}
		if per == 0 {
			per = specG
		}
		if per <= 0 || e.promised > math.MaxInt64/per {
			return true, fmt.Errorf("生豆规格缺少有效净重")
		}
		// Stock received under the older finished-stock rule is already accounted for.
		done := max(e.rawG, e.received*per)
		g, n, err := retainedRawQuantity(loose, units, (e.promised-e.closed)*per-done, per)
		if err != nil {
			return true, err
		}
		if g == 0 {
			continue
		}
		if err = postGreenMaterialTx(ctx, tx, schema, b, e, run, product, spec, variant, specG, g, n, key, code, warehouse, actor); err != nil {
			return true, err
		}
		units -= n
		if n == 0 {
			loose -= g
		}
		_, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.customer_stock_entitlements SET raw_received_g=$2,received_qty=$3,updated_at=now() WHERE id=$1", schema), e.id, done+g, (done+g)/per)
		if err != nil {
			return true, err
		}
		_, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.orders SET delivery_status=CASE WHEN EXISTS(SELECT 1 FROM %[1]s.customer_stock_entitlements WHERE source_order_id=$1 AND status='active' AND received_qty<promised_qty-COALESCE((to_jsonb(customer_stock_entitlements)->>'closed_qty')::bigint,0)) THEN 'partially_received' ELSE 'received' END WHERE id=$1`, schema), e.order)
		if err != nil {
			return true, err
		}
	}
	return true, nil
}

func greenSaleMaterial(ctx context.Context, tx pgx.Tx, schema string, owner, product int64, name, actor string) (int64, error) {
	var id int64
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", fmt.Sprintf("green-sale/%d/%d", owner, product)); err != nil {
		return 0, err
	}
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT m.id FROM %[1]s.customer_green_sale_materials l JOIN %[1]s.materials m ON m.id=l.material_id AND m.owner_customer_id=l.customer_id AND NOT m.is_semi_finished AND m.deprecated_at IS NULL WHERE l.customer_id=$1 AND l.product_id=$2 FOR UPDATE OF m`, schema), owner, product).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	id, code, err := pg.NextMaterialIdentity(ctx, tx, schema, owner)
	if err != nil {
		return 0, err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("INSERT INTO %s.materials(id,code,name,kind,unit,cost_unit,owner_customer_id,is_customer_supplied) VALUES($1,$2,$3,'green_bean','kg','kg',$4,true)", schema), id, code, name, owner); err != nil {
		return 0, err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("INSERT INTO %s.customer_green_sale_materials(customer_id,product_id,material_id) VALUES($1,$2,$3)", schema), owner, product, id); err != nil {
		return 0, fmt.Errorf("留厂生豆物料已停用或映射失效：%w", err)
	}
	return id, pg.AuditInsertTx(ctx, tx, schema, actor, "material", &id, "create_retained_green_material", nil, nil, nil, pg.AuditMeta{"product_id": product, "customer_id": owner})
}

func postGreenMaterialTx(ctx context.Context, tx pgx.Tx, schema string, b greenReceiptBatch, e rawEntitlement, run, product, spec, variant, specG, g, n int64, key, sourceCode, warehouse, actor string) error {
	var held bool
	if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %s.customer_stock_supply_reservations WHERE entitlement_id=$1 AND reserved_qty>released_qty)", schema), e.id).Scan(&held); err != nil {
		return err
	}
	if held {
		return fmt.Errorf("该笔留厂生豆已有成品预订，请先处理关联预订")
	}
	material, err := greenSaleMaterial(ctx, tx, schema, e.customer, product, b.name, actor)
	if err != nil {
		return err
	}
	var receipt int64
	if err = tx.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s.customer_green_receipts(entitlement_id,receipt_key,running_item_id,stock_batch_id,material_id,quantity_g) VALUES($1,$2,$3,$4,$5,$6) RETURNING id", schema), e.id, key, run, b.id, material, g).Scan(&receipt); err != nil {
		return err
	}
	batchCode := fmt.Sprintf("GR-%010d", receipt)
	loose := int64(0)
	if n == 0 {
		loose = g
	}
	var afterN, afterLoose int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`UPDATE %s.finished_inventory SET onhand_units=onhand_units-$1,onhand_loose_g=onhand_loose_g-$2,updated_at=now() WHERE product_id=$3 AND bom_spec_id=$4 AND spec_g=$5 AND warehouse=$6 AND owner_customer_id=$7 AND onhand_units >= $1 AND onhand_loose_g >= $2 RETURNING onhand_units,onhand_loose_g`, schema), n, loose, product, spec, specG, warehouse, e.customer).Scan(&afterN, &afterLoose)
	if err != nil {
		return fmt.Errorf("留厂收货实物余额不足：%w", err)
	}
	batchG := g
	if n > 0 && specG == 0 && b.grams == 0 {
		batchG = 0
	}
	tag, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s.stock_batches SET remaining_g=remaining_g-$1,remaining_units=remaining_units-$2 WHERE id=$3 AND remaining_g >= $1 AND remaining_units >= $2", schema), batchG, n, b.id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("留厂收货批次实物不足")
	}
	var mid, afterMaterial int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.material_batches(batch_code,material_id,material_name,owner_customer_id,supplier,received_g,qty_g,remaining_g,quality_status,note,received_at) VALUES($1,$2,$3,$4,'retained_green_sale',$5,$5,$5,$6,$7,now()) RETURNING id`, schema), batchCode, material, b.name, e.customer, g, b.quality, "留厂购豆 "+e.orderNo+" · 原收货批次 "+sourceCode).Scan(&mid)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("INSERT INTO %s.material_batch_locations(material_batch_id,batch_code,material_id,warehouse,qty_g,qty_units) VALUES($1,$2,$3,$4,$5,0)", schema), mid, batchCode, material, warehouse, g); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("INSERT INTO %s.stock_batches(batch_code,item_type,item_id,item_name,owner_customer_id,qty_g,remaining_g,source_doc_type,source_doc_id,source_batch_id,operator,quality_status) VALUES($1,'material',$2,$3,$4,$5,$5,'retained_green_sale',$6,$7,$8,$9)", schema), batchCode, material, b.name, e.customer, g, receipt, sourceCode, actor, b.quality); err != nil {
		return err
	}
	if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT COALESCE(sum(qty_g),0) FROM %s.material_batch_locations WHERE material_id=$1 AND warehouse=$2", schema), material, warehouse).Scan(&afterMaterial); err != nil {
		return err
	}
	var afterStockG = afterLoose + afterN*specG
	changeStockG := loose + n*specG
	_, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.stock_ledger_entries(item_type,item_id,item_name,owner_customer_id,bom_spec_id,bom_variant_id,spec_g,warehouse,source_doc_type,source_doc_id,source_batch_code,source_batch_id,qty_before_g,qty_change_g,qty_after_g,qty_before_units,qty_change_units,qty_after_units,operator)
VALUES ('finished_product',$1,$2,$3,$4,$5,$6,$7,'retained_green_sale',$8,$9,$9,$10::bigint+$11::bigint,-$11::bigint,$10,$12::bigint+$13::bigint,-$13::bigint,$12,$14),
('material',$15,$2,$3,0,0,0,$7,'retained_green_sale',$8,$16,$9,$17::bigint-$18::bigint,$18,$17,0,0,0,$14)`, schema), product, b.name, e.customer, spec, variant, specG, warehouse, receipt, sourceCode, afterStockG, changeStockG, afterN, n, actor, material, batchCode, afterMaterial, g)
	if err != nil {
		return err
	}
	return pg.AuditInsertTx(ctx, tx, schema, actor, "customer_stock_entitlement", &e.id, "receive_green_material", nil, nil, nil, pg.AuditMeta{"order_id": e.order, "material_id": material, "material_batch": batchCode, "stock_batch": sourceCode, "qty_g": g})
}
