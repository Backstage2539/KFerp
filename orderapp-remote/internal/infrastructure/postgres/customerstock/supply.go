package customerstock

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	postgresinfra "orderapp/internal/infrastructure/postgres"
)

type Querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}
type Supply struct {
	PendingNativeQty, ReservedNativeQty                                                                                    float64
	ID, OrderID, OrderItemID, CustomerID, ProductID, BomSpecID, BomVariantID, SpecG, PendingQty, ReservedQty, AvailableQty int64
	Warehouse, ProductName, BomSpecName, BomSpecKey, InventoryUnit, SKUCode                                                string
	ProductKind, OrderNo                                                                                                   string
}

// The order takes integral sales units; inventory can receive and reserve loose grams.
func (s *Supply) applyRemainders(receivedG, reservedG, unitG int64) {
	s.PendingNativeQty = float64(s.PendingQty)
	s.ReservedNativeQty = float64(s.ReservedQty)
	s.AvailableQty = s.PendingQty - s.ReservedQty
	if unitG > 0 {
		s.PendingNativeQty -= float64(receivedG) / float64(unitG)
		s.ReservedNativeQty -= float64(reservedG) / float64(unitG)
		delta := reservedG - receivedG
		s.AvailableQty += delta / unitG
		if delta%unitG < 0 {
			s.AvailableQty--
		}
	}
	s.AvailableQty = max(0, s.AvailableQty)
}

type PurchaseTotal struct {
	HistoryComplete                                                                   bool
	ProductID, BomSpecID, BomVariantID, SpecG, PurchasedQty, ReceivedQty, ReturnedQty int64
	Warehouse, ProductName, BomSpecName, BomSpecKey, InventoryUnit, SKUCode           string
}

// ListPurchaseTotals counts linked accepted retained purchases and their actual
// receipts net of posted ownership returns. ReturnedQty separately explains
// the reduction; shipment allocations do not reduce these quantities.
func ListPurchaseTotals(ctx context.Context, q Querier, schema string, customerID int64, warehouse string) ([]PurchaseTotal, error) {
	var exists bool
	if err := q.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, schema+".customer_stock_entitlements").Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}
	rows, err := q.Query(ctx, fmt.Sprintf(`SELECT e.product_id,e.bom_spec_id,MAX(e.bom_variant_id),e.spec_g,e.warehouse_code,SUM(e.promised_qty-COALESCE((to_jsonb(e)->>'closed_qty')::bigint,0)-COALESCE((to_jsonb(e)->>'returned_qty')::bigint,0))::bigint,SUM(e.received_qty-COALESCE((to_jsonb(e)->>'returned_qty')::bigint,0))::bigint,SUM(COALESCE((to_jsonb(e)->>'returned_qty')::bigint,0))::bigint,COALESCE(p.name,''),COALESCE(s.name,''),COALESCE(s.spec_key,''),COALESCE(s.inventory_unit,''),COALESCE(NULLIF(s.code,''),p.sku_code,''), NOT EXISTS(
 SELECT 1 FROM %[1]s.orders old_order JOIN %[1]s.order_items old_item ON old_item.order_id=old_order.id
 WHERE old_order.customer_id=$1 AND old_order.delivery_mode='customer_stock' AND old_order.delivery_warehouse_code=e.warehouse_code
 AND NOT old_order.is_void AND COALESCE(to_jsonb(old_order)->>'confirmation_status','accepted')='accepted' AND old_item.product_id=e.product_id
 AND NOT EXISTS(SELECT 1 FROM %[1]s.customer_stock_entitlements linked WHERE linked.source_order_item_id=old_item.id AND linked.status='active')
 AND (COALESCE((to_jsonb(old_item)->>'bom_spec_id')::bigint,0)=e.bom_spec_id
 OR COALESCE((to_jsonb(old_item)->>'bom_spec_id')::bigint,0)=0)
 )
FROM %[1]s.customer_stock_entitlements e JOIN %[1]s.orders o ON o.id=e.source_order_id JOIN %[1]s.products p ON p.id=e.product_id AND p.active=true LEFT JOIN %[1]s.production_bom_specs s ON s.id=e.bom_spec_id
WHERE e.customer_id=$1 AND ($2='' OR e.warehouse_code=$2) AND e.status='active' AND NOT o.is_void AND COALESCE(to_jsonb(o)->>'confirmation_status','accepted')='accepted'
GROUP BY e.product_id,e.bom_spec_id,e.spec_g,e.warehouse_code,p.name,s.name,s.spec_key,s.inventory_unit,s.code,p.sku_code ORDER BY e.product_id,e.bom_spec_id,e.spec_g`, schema), customerID, warehouse)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PurchaseTotal
	for rows.Next() {
		var v PurchaseTotal
		if err := rows.Scan(&v.ProductID, &v.BomSpecID, &v.BomVariantID, &v.SpecG, &v.Warehouse, &v.PurchasedQty, &v.ReceivedQty, &v.ReturnedQty, &v.ProductName, &v.BomSpecName, &v.BomSpecKey, &v.InventoryUnit, &v.SKUCode, &v.HistoryComplete); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func ListSupply(ctx context.Context, q Querier, schema string, customerID int64, warehouse string, lock bool) ([]Supply, error) {
	var exists bool
	if err := q.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, schema+".customer_stock_entitlements").Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return []Supply{}, nil
	}
	suffix := ""
	if lock {
		suffix = " FOR UPDATE OF e FOR SHARE OF o"
	}
	rows, err := q.Query(ctx, fmt.Sprintf(`SELECT e.id,e.source_order_id,e.source_order_item_id,e.customer_id,e.product_id,e.bom_spec_id,e.bom_variant_id,e.spec_g,e.warehouse_code,
 GREATEST(0,e.promised_qty-COALESCE((to_jsonb(e)->>'closed_qty')::bigint,0)-e.received_qty),COALESCE(r.qty,0),e.receipt_remainder_g,COALESCE(r.grams,0),e.receipt_unit_g,COALESCE(p.name,''),
 COALESCE(NULLIF(v.spec_name_snapshot,''),NULLIF(s.name,''),i.spec,''),COALESCE(s.spec_key,''),COALESCE(NULLIF(v.inventory_unit,''),NULLIF(s.inventory_unit,''),i.unit,''),COALESCE(NULLIF(s.code,''),p.sku_code,''),o.order_no,COALESCE(p.product_kind,'')
 FROM %[1]s.customer_stock_entitlements e JOIN %[1]s.orders o ON o.id=e.source_order_id JOIN %[1]s.products p ON p.id=e.product_id AND p.active=true
 JOIN %[1]s.order_items i ON i.id=e.source_order_item_id
 LEFT JOIN %[1]s.production_bom_version_variants v ON v.id=e.bom_variant_id
 LEFT JOIN %[1]s.production_bom_specs s ON s.id=e.bom_spec_id
 LEFT JOIN LATERAL(SELECT SUM(reserved_qty-converted_qty-released_qty)::bigint qty,SUM(allocated_remainder_g)::bigint grams FROM %[1]s.customer_stock_supply_reservations WHERE entitlement_id=e.id AND status IN('reserved','partially_converted'))r ON true
 WHERE e.customer_id=$1 AND ($2='' OR e.warehouse_code=$2) AND e.status='active' AND NOT o.is_void AND COALESCE(to_jsonb(o)->>'resolution_status','open') NOT IN('closed','cancelled') AND NOT COALESCE((to_jsonb(o)->>'fulfillment_paused')::boolean,false) AND COALESCE(to_jsonb(o)->>'confirmation_status','accepted')='accepted'
 AND e.promised_qty-COALESCE((to_jsonb(e)->>'closed_qty')::bigint,0)>e.received_qty ORDER BY e.created_at,e.id%[2]s`, schema, suffix), customerID, warehouse)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Supply{}
	for rows.Next() {
		var s Supply
		var receivedG, reservedG, unitG int64
		if err = rows.Scan(&s.ID, &s.OrderID, &s.OrderItemID, &s.CustomerID, &s.ProductID, &s.BomSpecID, &s.BomVariantID, &s.SpecG, &s.Warehouse, &s.PendingQty, &s.ReservedQty, &receivedG, &reservedG, &unitG, &s.ProductName, &s.BomSpecName, &s.BomSpecKey, &s.InventoryUnit, &s.SKUCode, &s.OrderNo, &s.ProductKind); err != nil {
			return nil, err
		}
		s.applyRemainders(receivedG, reservedG, unitG)
		out = append(out, s)
	}
	return out, rows.Err()
}

func ReserveTx(ctx context.Context, tx pgx.Tx, schema string, supplyID, customerID, requestID, requestItemID, orderID, orderItemID, qty int64) error {
	var s Supply
	var receivedG, reservedG, unitG int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT e.promised_qty-e.closed_qty-e.received_qty,COALESCE(r.qty,0),e.receipt_remainder_g,COALESCE(r.grams,0),e.receipt_unit_g
	FROM %[1]s.customer_stock_entitlements e JOIN %[1]s.orders o ON o.id=e.source_order_id
	LEFT JOIN LATERAL(SELECT SUM(reserved_qty-converted_qty-released_qty) qty,SUM(allocated_remainder_g) grams FROM %[1]s.customer_stock_supply_reservations WHERE entitlement_id=e.id AND status IN('reserved','partially_converted')) r ON true
	WHERE e.id=$1 AND e.customer_id=$2 AND e.status='active' AND NOT o.is_void AND COALESCE(to_jsonb(o)->>'resolution_status','open') NOT IN('closed','cancelled') AND NOT COALESCE((to_jsonb(o)->>'fulfillment_paused')::boolean,false) AND COALESCE(to_jsonb(o)->>'confirmation_status','accepted')='accepted' FOR UPDATE OF e FOR SHARE OF o`, schema), supplyID, customerID).Scan(&s.PendingQty, &s.ReservedQty, &receivedG, &reservedG, &unitG)
	if err != nil {
		return err
	}
	s.applyRemainders(receivedG, reservedG, unitG)
	if qty <= 0 || s.AvailableQty < qty {
		return fmt.Errorf("客户已购库存权益不足，请先补购")
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.customer_stock_supply_reservations(entitlement_id,customer_id,request_id,request_item_id,order_id,order_item_id,reserved_qty)VALUES($1,$2,$3,$4,$5,$6,$7)`, schema), supplyID, customerID, requestID, requestItemID, orderID, orderItemID, qty)
	return err
}

func convertReservationsTx(ctx context.Context, tx pgx.Tx, schema string, entitlementID, customerID, productID, bomSpecID, bomVariantID, specG, qty, looseG, unitG, batchID int64, batchCode, warehouse, actor string) error {
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT r.id,r.request_id,r.request_item_id,r.order_id,r.order_item_id,r.reserved_qty-r.converted_qty-r.released_qty,r.allocated_remainder_g
 FROM %[1]s.customer_stock_supply_reservations r JOIN %[1]s.orders o ON o.id=r.order_id
 JOIN %[1]s.customer_stock_entitlements e ON e.id=r.entitlement_id
 WHERE r.entitlement_id=$1 AND r.status IN('reserved','partially_converted')
 AND COALESCE(NULLIF(to_jsonb(o)->>'source_warehouse',''),e.warehouse_code)=$2
 ORDER BY r.created_at,r.id FOR UPDATE OF r`, schema), entitlementID, warehouse)
	if err != nil {
		return err
	}
	type reservation struct{ id, request, item, order, orderItem, pending, remainder int64 }
	all := []reservation{}
	for rows.Next() {
		var r reservation
		if err = rows.Scan(&r.id, &r.request, &r.item, &r.order, &r.orderItem, &r.pending, &r.remainder); err != nil {
			rows.Close()
			return err
		}
		all = append(all, r)
	}
	rows.Close()
	if rows.Err() != nil {
		return rows.Err()
	}
	// For a bulk receipt qty is the credited equivalent of the very same
	// grams. Using both would reserve the receipt twice across requests.
	if looseG > 0 {
		qty = 0
	}
	for _, r := range all {
		if qty == 0 && looseG == 0 {
			break
		}
		take, grams, remainder, weightErr := matchReceipt(qty, looseG, r.pending, r.remainder, unitG)
		if weightErr != nil {
			return weightErr
		}
		if take == 0 && grams == 0 {
			continue
		}
		g, u := take*specG, int64(0)
		if grams > 0 {
			g = grams
		} else if bomSpecID > 0 {
			g, u = 0, take
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.order_stock_batch_allocations(order_id,order_item_id,product_id,bom_spec_id,bom_variant_id,spec_g,need_g,need_units,batch_id,batch_code,allocated_g,allocated_units,warehouse,request_id,operator)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$7,$8,$11,$12,$13)`, schema), r.order, r.orderItem, productID, bomSpecID, bomVariantID, specG, g, u, batchID, batchCode, warehouse, r.request, actor); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s.customer_direct_ship_request_allocations(request_id,request_item_id,request_order_id,order_id,order_item_id,product_id,bom_spec_id,bom_variant_id,spec_g,warehouse_code,batch_id,batch_code,allocated_qty,allocated_units,allocated_g,status)SELECT $1,$2,ro.id,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,'reserved' FROM %[1]s.customer_direct_ship_request_orders ro WHERE ro.request_id=$1 AND ro.order_id=$3`, schema), r.request, r.item, r.order, r.orderItem, productID, bomSpecID, bomVariantID, specG, warehouse, batchID, batchCode, take, u, g); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_stock_supply_reservations SET converted_qty=converted_qty+$2,allocated_remainder_g=$3,status=CASE WHEN converted_qty+$2+released_qty>=reserved_qty THEN 'converted' ELSE 'partially_converted' END,updated_at=now() WHERE id=$1`, schema), r.id, take, remainder); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.orders o SET process_status_id=(SELECT id FROM %[1]s.order_process_statuses WHERE name='库存待发货' ORDER BY id LIMIT 1) WHERE o.id=$1 AND NOT EXISTS(SELECT 1 FROM %[1]s.order_items i WHERE i.order_id=o.id AND COALESCE((SELECT SUM(a.allocated_qty)FROM %[1]s.customer_direct_ship_request_allocations a WHERE a.order_item_id=i.id AND a.status='reserved'),0)<i.qty)`, schema), r.order); err != nil {
			return err
		}
		if err = postgresinfra.AuditInsertTx(ctx, tx, schema, actor, "customer_stock_supply_reservation", &r.id, "production_output_convert", nil, nil, nil, postgresinfra.AuditMeta{"customer_id": customerID, "order_id": r.order, "quantity": take, "stock_batch_id": batchID}); err != nil {
			return err
		}
		if grams > 0 {
			looseG -= grams
		} else {
			qty -= take
		}
	}
	return nil
}
