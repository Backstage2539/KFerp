package customerstock

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"
	"orderapp/internal/domain/inventory"
	postgresinfra "orderapp/internal/infrastructure/postgres"
)

// A sale is ordered in whole sales units. Keep grams from a partial bulk
// receipt on the sale (and on any reservation) until the next unit is complete.
func matchReceipt(units, looseG, pending, previousG, unitG int64) (credited, grams, remainder int64, err error) {
	if pending <= 0 {
		return 0, 0, previousG, nil
	}
	if looseG == 0 {
		if previousG > 0 {
			pending--
		}
		return min(units, pending), 0, previousG, nil
	}
	if unitG <= 0 || pending > math.MaxInt64/unitG || previousG < 0 || previousG >= unitG {
		return 0, 0, 0, fmt.Errorf("留厂销售冻结净重无效，无法核算散装收货")
	}
	grams = min(looseG, pending*unitG-previousG)
	return (previousG + grams) / unitG, grams, (previousG + grams) % unitG, nil
}

func ReceiveProductionTx(ctx context.Context, tx pgx.Tx, schema string, runningID, productID, bomSpecID, bomVariantID, specG, qty int64, receiptKey, batchCode, warehouse, orderNos, actor string) error {
	return ReceiveProductionWeightTx(ctx, tx, schema, runningID, productID, bomSpecID, bomVariantID, specG, qty, 0, receiptKey, batchCode, warehouse, orderNos, actor)
}

// Reconcile only the sale lines on the originating work order and keep the
// actual receiving warehouse on the receipt. Only dispatchable batches can
// convert a pending reservation into a physical allocation.
func ReceiveProductionWeightTx(ctx context.Context, tx pgx.Tx, schema string, runningID, productID, bomSpecID, bomVariantID, specG, qty, looseG int64, receiptKey, batchCode, warehouse, orderNos, actor string) error {
	if (qty <= 0 && looseG <= 0) || strings.TrimSpace(orderNos) == "" {
		return nil
	}
	var exists bool
	if err := tx.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", schema+".customer_stock_entitlements").Scan(&exists); err != nil || !exists {
		return err
	}
	if err := LockFulfillmentCustomersTx(ctx, tx, schema, orderNos); err != nil {
		return err
	}
	var prior bool
	if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %s.customer_stock_entitlement_receipts WHERE receipt_key=$1)", schema), receiptKey).Scan(&prior); err != nil || prior {
		return err
	}
	type source struct {
		id, customer, order, pending, variant, remainder, frozenG int64
		unit, whKind                                              string
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
 SELECT e.id,e.customer_id,e.source_order_id,e.promised_qty-e.closed_qty-e.received_qty,e.bom_variant_id,e.receipt_remainder_g,
        COALESCE(NULLIF(e.receipt_unit_g,0),NULLIF(round((to_jsonb(i)->>'material_unit_weight_g')::numeric)::bigint,0),%[1]s.customer_stock_frozen_spec_g(to_jsonb(i)),0),
        COALESCE(NULLIF(v.inventory_unit,''),i.unit,''),w.kind
 FROM %[1]s.customer_stock_entitlements e JOIN %[1]s.orders o ON o.id=e.source_order_id
 JOIN %[1]s.order_items i ON i.id=e.source_order_item_id
 JOIN %[1]s.warehouses w ON w.code=$4 AND w.active AND w.is_virtual AND w.customer_id=e.customer_id
 LEFT JOIN %[1]s.production_bom_version_variants v ON v.id=e.bom_variant_id
 WHERE e.status='active' AND NOT o.is_void AND o.confirmation_status='accepted'
 AND COALESCE(to_jsonb(o)->>'resolution_status','open') NOT IN('closed','cancelled') AND NOT COALESCE((to_jsonb(o)->>'fulfillment_paused')::boolean,false)
 AND e.product_id=$1 AND e.bom_spec_id=$2 AND e.spec_g=$3 AND o.order_no=ANY(string_to_array(replace($5,' ',''),','))
 AND e.promised_qty-e.closed_qty>e.received_qty
 ORDER BY (e.warehouse_code=w.code) DESC,e.created_at,e.id FOR UPDATE OF e`, schema), productID, bomSpecID, specG, warehouse, orderNos)
	if err != nil {
		return err
	}
	sources, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (source, error) {
		var s source
		err := row.Scan(&s.id, &s.customer, &s.order, &s.pending, &s.variant, &s.remainder, &s.frozenG, &s.unit, &s.whKind)
		return s, err
	})
	if err != nil || len(sources) == 0 {
		return err
	}
	var batchID, owner int64
	var quality string
	if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT id,owner_customer_id,quality_status FROM %s.stock_batches WHERE batch_code=$1 AND item_type='finished_product' AND item_id=$2 AND bom_spec_id=$3 AND spec_g=$4 AND ($3=0 OR bom_variant_id=$5) FOR UPDATE", schema), batchCode, productID, bomSpecID, specG, bomVariantID).Scan(&batchID, &owner, &quality); err != nil {
		return err
	}
	// A receipt has a single physical budget shared by all its sales lines.
	// Normalize a mixed legacy batch once before dividing it between lines.
	if looseG > 0 {
		first := sources[0]
		unit := inventory.BulkWeightUnitGrams(first.unit)
		if unit > 0 || strings.EqualFold(first.unit, "lb") || first.unit == "磅" {
			gramsPerUnit := first.frozenG
			if gramsPerUnit <= 0 {
				gramsPerUnit = unit
			}
			if qty > 0 {
				if gramsPerUnit <= 0 || qty > (math.MaxInt64-looseG)/gramsPerUnit {
					return fmt.Errorf("留厂销售冻结净重无效，无法核算混合收货")
				}
				looseG += qty * gramsPerUnit
			}
			qty = 0
		} else {
			if qty == 0 && specG > 0 {
				qty = looseG / specG
			}
			looseG = 0
		}
	}
	for _, s := range sources {
		if qty <= 0 && looseG <= 0 {
			break
		}
		if bomSpecID > 0 && s.variant != bomVariantID {
			return fmt.Errorf("留厂生产规格版本与原销售冻结版本不符，不能交付入库")
		}
		if s.customer != owner {
			return fmt.Errorf("留厂生产入库货权不符")
		}
		weight := int64(0)
		if looseG > 0 && (inventory.BulkWeightUnitGrams(s.unit) > 0 || strings.EqualFold(s.unit, "lb") || s.unit == "磅") {
			weight = looseG
			if s.frozenG <= 0 {
				s.frozenG = inventory.BulkWeightUnitGrams(s.unit)
			}
		}
		credited, g, remainder, err := matchReceipt(qty, weight, s.pending, s.remainder, s.frozenG)
		if err != nil {
			return err
		}
		if credited == 0 && g == 0 {
			continue
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf("INSERT INTO %s.customer_stock_entitlement_receipts(entitlement_id,receipt_key,running_item_id,stock_batch_id,batch_code,warehouse_code,quantity,loose_g)VALUES($1,$2,$3,$4,$5,$6,$7,$8)", schema), s.id, receiptKey, runningID, batchID, batchCode, warehouse, credited, g); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.customer_stock_entitlements SET received_qty=received_qty+$2,receipt_remainder_g=$3,receipt_unit_g=CASE WHEN $4::bigint>0 THEN $4 ELSE receipt_unit_g END,updated_at=now() WHERE id=$1", schema), s.id, credited, remainder, s.frozenG); err != nil {
			return err
		}
		if dispatchWarehouse(s.whKind) && inventory.DispatchQualityAvailable(quality) {
			if err = convertReservationsTx(ctx, tx, schema, s.id, s.customer, productID, bomSpecID, bomVariantID, specG, credited, g, s.frozenG, batchID, batchCode, warehouse, actor); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.orders SET delivery_status=CASE WHEN EXISTS(SELECT 1 FROM %[1]s.customer_stock_entitlements WHERE source_order_id=$1 AND status='active' AND received_qty<promised_qty-closed_qty) THEN 'partially_received' ELSE 'received' END WHERE id=$1`, schema), s.order); err != nil {
			return err
		}
		if err = postgresinfra.AuditInsertTx(ctx, tx, schema, actor, "customer_stock_entitlement", &s.id, "production_receive", nil, nil, nil, postgresinfra.AuditMeta{"source_order_id": s.order, "quantity": credited, "loose_g": g, "receipt_key": receiptKey, "batch_code": batchCode, "warehouse": warehouse}); err != nil {
			return err
		}
		if g > 0 {
			looseG -= g
		} else {
			qty -= credited
		}
	}
	return nil
}

func dispatchWarehouse(kind string) bool {
	switch kind {
	case "finished", "customer_finished", "customer_processing", "customer":
		return true
	default:
		return false
	}
}
