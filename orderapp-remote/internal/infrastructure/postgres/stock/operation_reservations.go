package stock

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"orderapp/internal/infrastructure/postgres/customerstock"
)

// Count exact customer reservations only to the extent they have not also
// been recorded by the production work order for that batch.
func operationOtherProcessingReservedTx(ctx context.Context, tx pgx.Tx, schema string, workID, batchID, itemID, owner int64, warehouse string, product bool, processingItemID ...int64) (int64, int64, error) {
	has, err := stockSchemaColumnExistsTx(ctx, tx, schema, "customer_processing_material_reservations", "id")
	if err != nil || !has {
		return 0, 0, err
	}
	kind, batchColumn, itemColumn, bindingColumn := "material", "material_batch_id", "material_id", "material_batch_id"
	var spec int64
	if product {
		kind, batchColumn, itemColumn, bindingColumn = "finished_product", "finished_stock_batch_id", "component_product_id", "stock_batch_id"
		if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT bom_spec_id FROM %s.stock_batches WHERE id=$1", schema), batchID).Scan(&spec); err != nil {
			return 0, 0, err
		}
	}
	excludeItem := planProcessingItem(processingItemID)
	holds, err := customerstock.ProcessingWarehouseHoldRowsTx(ctx, tx, schema, kind, itemID, spec, owner, warehouse, excludeItem, workID)
	if err != nil {
		return 0, 0, err
	}
	// The normal path with no unassigned warehouse hold needs only the requested lot.
	lots := "SELECT $1::bigint id, now() received, 0::bigint g, 0::bigint n"
	var totalG, totalN int64
	type quantity struct{ g, n int64 }
	targeted := map[int64]quantity{}
	for _, h := range holds {
		if h.BatchID == 0 {
			totalG += h.G
			totalN += h.Units
		} else {
			p := targeted[h.BatchID]
			targeted[h.BatchID] = quantity{p.g + h.G, p.n + h.Units}
		}
	}
	if totalG > 0 || totalN > 0 {
		lots = fmt.Sprintf(`SELECT b.id,b.received_at received,l.qty_g g,l.qty_units n FROM %[1]s.material_batch_locations l
 JOIN %[1]s.material_batches b ON b.id=l.material_batch_id WHERE l.material_id=$2 AND l.warehouse=$4 AND b.owner_customer_id=$5 AND b.status='active'
 AND COALESCE(b.quality_status,'unchecked') NOT IN('hold','reject') AND (l.qty_g>0 OR l.qty_units>0)`, schema)
		if product {
			lots = fmt.Sprintf(`SELECT b.id,b.created_at received,b.remaining_g g,b.remaining_units n FROM %[1]s.stock_batches b
 LEFT JOIN LATERAL(SELECT l.warehouse FROM %[1]s.stock_ledger_entries l WHERE l.item_type=b.item_type AND l.item_id=b.item_id AND l.source_batch_code=b.batch_code AND l.owner_customer_id=b.owner_customer_id AND COALESCE(l.bom_spec_id,0)=b.bom_spec_id ORDER BY l.id DESC LIMIT 1) last_move ON true
 WHERE b.item_type='finished_product' AND b.item_id=$2 AND COALESCE(last_move.warehouse,'finished_goods')=$4 AND b.owner_customer_id=$5
 AND (b.bom_spec_id,b.spec_g)=(SELECT target.bom_spec_id,target.spec_g FROM %[1]s.stock_batches target WHERE target.id=$1)
 AND COALESCE(b.quality_status,'unchecked') NOT IN('hold','reject') AND (b.remaining_g>0 OR b.remaining_units>0)`, schema)
		}
	}
	// Unspecified reservations draw from the unprotected remainder of each lot
	// once, in receipt order. Specific production and sales bookings keep priority.
	rows, err := tx.Query(ctx, fmt.Sprintf(`WITH lots AS(%[2]s),fixed AS (
 SELECT lot.id,lot.received,lot.g,lot.n,COALESCE(SUM(t.bg+t.extra_g),0) taken_g,COALESCE(SUM(t.bn+t.extra_n),0) taken_n,
   COALESCE(SUM(t.extra_g) FILTER(WHERE $3::bigint<=0 OR t.work<>$3),0) held_g,COALESCE(SUM(t.extra_n) FILTER(WHERE $3<=0 OR t.work<>$3),0) held_n
 FROM lots lot LEFT JOIN LATERAL (
   SELECT work,COALESCE(b.g,0) bg,COALESCE(b.n,0) bn,GREATEST(0,COALESCE(c.g,0)-COALESCE(b.g,0)) extra_g,GREATEST(0,COALESCE(c.n,0)-COALESCE(b.n,0)) extra_n
   FROM (SELECT rb.work_order_id work,SUM(GREATEST(0,rb.reserved_g-rb.consumed_g-rb.returned_g)) g,SUM(GREATEST(0,rb.reserved_units-rb.consumed_units-rb.returned_units)) n
      FROM %[1]s.work_order_material_reservation_batches rb JOIN %[1]s.work_order_material_reservations r ON r.id=rb.reservation_id AND r.status='reserved'
      WHERE rb.%[3]s=lot.id AND rb.warehouse=$4 AND rb.owner_customer_id=$5 AND rb.status='reserved' GROUP BY rb.work_order_id) b
   FULL JOIN (SELECT cr.work_order_id work,SUM(GREATEST(0,cr.reserved_g-cr.consumed_g-cr.returned_g)) g,SUM(GREATEST(0,cr.reserved_units-cr.consumed_units-cr.returned_units)) n
      FROM %[1]s.customer_processing_material_reservations cr WHERE cr.%[4]s=lot.id AND cr.%[5]s=$2 AND cr.status='reserved'
      AND COALESCE(NULLIF(to_jsonb(cr)->>'consumption_warehouse_code',''),cr.source_warehouse_code)=$4
      AND CASE WHEN cr.source_owner_type='customer' THEN cr.source_customer_id ELSE 0 END=$5
      AND ($6::bigint=0 OR COALESCE((to_jsonb(cr)->>'request_item_id')::bigint,0)<>$6) GROUP BY cr.work_order_id) c USING(work)
 ) t ON true GROUP BY lot.id,lot.received,lot.g,lot.n)
 SELECT id,GREATEST(0,g-taken_g)::bigint,GREATEST(0,n-taken_n)::bigint,held_g::bigint,held_n::bigint FROM fixed
 WHERE id=$1 OR $7::boolean ORDER BY received,id`, schema, lots, bindingColumn, batchColumn, itemColumn), batchID, itemID, workID, warehouse, owner, excludeItem, totalG > 0 || totalN > 0)
	if err != nil {
		return 0, 0, err
	}
	type lot struct{ id, freeG, freeN, heldG, heldN int64 }
	candidates, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (lot, error) {
		var l lot
		e := row.Scan(&l.id, &l.freeG, &l.freeN, &l.heldG, &l.heldN)
		return l, e
	})
	if err != nil {
		return 0, 0, err
	}
	for _, l := range candidates {
		frozen := targeted[l.id]
		if product && (totalG > 0 || totalN > 0) {
			retained, e := transferBatchRetainedTx(ctx, tx, schema, l.id)
			if e != nil {
				return 0, 0, e
			}
			if retained {
				l.freeG, l.freeN = 0, 0
			} else {
				sg, sn, _, e := transferSalesReservedTx(ctx, tx, schema, l.id)
				if e != nil {
					return 0, 0, e
				}
				l.freeG -= sg
				l.freeN -= sn
			}
		}
		g := minInt64(totalG, nonnegativeStockQty(l.freeG-frozen.g))
		n := minInt64(totalN, nonnegativeStockQty(l.freeN-frozen.n))
		if l.id == batchID {
			return l.heldG + frozen.g + g, l.heldN + frozen.n + n, nil
		}
		totalG -= g
		totalN -= n
	}
	return 0, 0, nil
}

// OperationOtherProcessingReservedTx exposes the reservation-aware availability
// calculation to production previews so they use the same customer-processing
// protection as the stock posting path.
func OperationOtherProcessingReservedTx(ctx context.Context, tx pgx.Tx, schema string, workID, batchID, itemID, owner int64, warehouse string, product bool) (int64, int64, error) {
	return operationOtherProcessingReservedTx(ctx, tx, schema, workID, batchID, itemID, owner, warehouse, product)
}

func consumeOperationProcessingReservationTx(ctx context.Context, tx pgx.Tx, schema string, workID, batchID, itemID, owner int64, warehouse string, g, n int64, product bool) error {
	has, err := stockSchemaColumnExistsTx(ctx, tx, schema, "customer_processing_material_reservations", "id")
	if err != nil || !has {
		return err
	}
	batchColumn, itemColumn := "material_batch_id", "material_id"
	if product {
		batchColumn, itemColumn = "finished_stock_batch_id", "component_product_id"
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT id,GREATEST(0,reserved_g-consumed_g-returned_g),GREATEST(0,reserved_units-consumed_units-returned_units) FROM %s.customer_processing_material_reservations WHERE work_order_id=$1 AND %s=$2 AND %s=$3 AND source_warehouse_code=$4 AND CASE WHEN source_owner_type='customer' THEN source_customer_id ELSE 0 END=$5 AND status='reserved' ORDER BY id FOR UPDATE`, schema, batchColumn, itemColumn), workID, batchID, itemID, warehouse, owner)
	if err != nil {
		return err
	}
	type balance struct{ id, g, n int64 }
	balances := []balance{}
	for rows.Next() {
		var b balance
		if err = rows.Scan(&b.id, &b.g, &b.n); err != nil {
			rows.Close()
			return err
		}
		balances = append(balances, b)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, b := range balances {
		tg, tn := minInt64(g, b.g), minInt64(n, b.n)
		g -= tg
		n -= tn
		if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_processing_material_reservations SET consumed_g=consumed_g+$2,consumed_units=consumed_units+$3,status=CASE WHEN consumed_g+$2+returned_g>=reserved_g AND consumed_units+$3+returned_units>=reserved_units THEN 'consumed' ELSE status END,updated_at=now() WHERE id=$1`, schema), b.id, tg, tn); err != nil {
			return err
		}
	}
	if g <= 0 && n <= 0 {
		return nil
	}
	return consumeIssuedProcessingReservationTx(ctx, tx, schema, workID, batchID, itemID, owner, warehouse, g, n, product)
}
