package production

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"orderapp/internal/domain/inventory"
	postgresinfra "orderapp/internal/infrastructure/postgres"

	"github.com/jackc/pgx/v5"
)

type customerProcessingOutputReservationRow struct {
	ID                      int64
	CustomerID              int64
	RequestID               int64
	RequestItemID           int64
	OrderID                 int64
	OrderItemID             int64
	ProcessingRequestItemID int64
	ProductID               int64
	BomSpecID               int64
	BomVariantID            int64
	SpecG                   int64
	ReservedQty             int64
	CreatedAt               time.Time
	ConvertedNativeQty      float64
	ConvertedQty            int64
	ReleasedQty             int64
}

type processingWeightedTake struct{ quantity, grams, units int64 }

// Track grams across receipts. Only whole ordered units count as converted
// quantities, while every measured gram retains its actual stock batch.
func processingOutputTake(total, converted, previousGrams, availableG, factor int64) processingWeightedTake {
	if factor <= 0 || total <= 0 || total > math.MaxInt64/factor || availableG <= 0 {
		return processingWeightedTake{}
	}
	previousGrams = max(previousGrams, converted*factor)
	grams := min(availableG, max(int64(0), total*factor-previousGrams))
	return processingWeightedTake{quantity: (previousGrams+grams)/factor - converted, grams: grams}
}
func allocateCustomerProcessingOutputReservationsTx(
	ctx context.Context,
	tx pgx.Tx,
	schema string,
	runningItemID, productID, bomSpecID, bomVariantID, specG, producedQty int64,
	batchCode, warehouse, operator string, producedGrams ...int64,
) error {
	return allocateProcessingBatchTx(ctx, tx, schema, runningItemID, productID, bomSpecID, bomVariantID, specG, producedQty, batchCode, warehouse, operator, nil, producedGrams...)
}
func allocateProcessingBatchTx(ctx context.Context, tx pgx.Tx, schema string, runningItemID, productID, bomSpecID, bomVariantID, specG, producedQty int64, batchCode, warehouse, operator string, recoveryCutoff *time.Time, producedGrams ...int64) error {
	if (producedQty <= 0 && (len(producedGrams) == 0 || producedGrams[0] <= 0)) || runningItemID <= 0 {
		return nil
	}
	hasReservations, err := schemaColumnExistsTx(ctx, tx, schema, "customer_processing_output_reservations", "id")
	if err != nil || !hasReservations {
		return err
	}
	var processingRequestItemID, customerID int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT d.request_item_id,d.customer_id
		FROM %s.customer_processing_production_demands d
		WHERE d.linked_running_item_id=$1 AND d.product_id=$2
		  AND COALESCE(d.bom_spec_id,0)=$3 AND d.spec_g=$4
		  AND COALESCE((to_jsonb(d)->>'bom_variant_id')::bigint,$5)=$5 AND d.request_item_id>0
		ORDER BY d.id LIMIT 1
	`, schema), runningItemID, productID, bomSpecID, specG, bomVariantID).Scan(&processingRequestItemID, &customerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var nativeFactor, sourceWorkID int64
	if bomSpecID > 0 && len(producedGrams) > 0 && producedGrams[0] > 0 {
		var unit string
		if e := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(to_jsonb(i)->>'inventory_unit',''),COALESCE((to_jsonb(i)->>'linked_work_order_id')::bigint,0) FROM %s.processing_job_request_items i WHERE id=$1`, schema), processingRequestItemID).Scan(&unit, &sourceWorkID); e != nil {
			return e
		}
		nativeFactor = inventory.BulkWeightUnitGrams(unit)
	}
	if producedQty <= 0 && nativeFactor == 0 {
		return nil
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, fmt.Sprintf("mini-direct-ship:%d", customerID)); err != nil {
		return err
	}
	var batchID, batchOwnerCustomerID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT id,COALESCE(owner_customer_id,0)
		FROM %s.stock_batches b
		WHERE batch_code=$1 AND item_type='finished_product' AND item_id=$2
		  AND COALESCE(bom_spec_id,0)=$3 AND spec_g=$4 AND COALESCE((to_jsonb(b)->>'bom_variant_id')::bigint,$5)=$5
		ORDER BY id DESC LIMIT 1
	`, schema), batchCode, productID, bomSpecID, specG, bomVariantID).Scan(&batchID, &batchOwnerCustomerID); err != nil {
		return err
	}
	if customerID <= 0 || batchOwnerCustomerID != customerID {
		return fmt.Errorf("customer processing output owner mismatch")
	}
	eligibility := ""
	if recoveryCutoff != nil {
		eligibility = fmt.Sprintf(` AND EXISTS(SELECT 1 FROM %s.orders o WHERE o.id=r.order_id AND NOT o.is_void AND o.customer_id=r.customer_id) `, schema)
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT id,customer_id,request_id,request_item_id,order_id,order_item_id,
		       processing_request_item_id,product_id,bom_spec_id,bom_variant_id,spec_g,
		       reserved_qty,converted_qty,released_qty,COALESCE((to_jsonb(r)->>'converted_native_qty')::float8,0),created_at
		FROM %s.customer_processing_output_reservations r
		WHERE processing_request_item_id=$1 AND customer_id=$2
		  AND product_id=$3 AND bom_spec_id=$4 AND spec_g=$5
		  AND bom_variant_id=$6 AND (status IN ('reserved','partially_converted') OR ($7::timestamptz IS NOT NULL AND status='shortfall'))
          AND ($7::timestamptz IS NULL OR created_at<=$7) %s
		  AND reserved_qty>converted_qty+released_qty
		ORDER BY created_at,id
		FOR UPDATE
	`, schema, eligibility), processingRequestItemID, customerID, productID, bomSpecID, specG, bomVariantID, recoveryCutoff)
	if err != nil {
		return err
	}
	reservations := make([]customerProcessingOutputReservationRow, 0)
	for rows.Next() {
		var row customerProcessingOutputReservationRow
		if err := rows.Scan(&row.ID, &row.CustomerID, &row.RequestID, &row.RequestItemID, &row.OrderID, &row.OrderItemID,
			&row.ProcessingRequestItemID, &row.ProductID, &row.BomSpecID, &row.BomVariantID, &row.SpecG,
			&row.ReservedQty, &row.ConvertedQty, &row.ReleasedQty, &row.ConvertedNativeQty, &row.CreatedAt); err != nil {
			rows.Close()
			return err
		}
		reservations = append(reservations, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	remaining := producedQty
	if nativeFactor > 0 {
		remaining = producedGrams[0]
	}

	orderNos := map[string]bool{}
	for _, reservation := range reservations {
		if remaining <= 0 {
			break
		}
		outstanding := reservation.ReservedQty - reservation.ConvertedQty - reservation.ReleasedQty
		take := minInt64(outstanding, remaining)
		allocatedG, allocatedUnits := take*specG, int64(0)
		if bomSpecID > 0 {
			allocatedG, allocatedUnits = 0, take
		}
		credit := take
		if nativeFactor > 0 {
			// Earlier grinding commitments and earlier sales share this receipt
			// in booking order, including when production falls short.
			if err = recordCustomerProcessingSupplyBeforeTx(ctx, tx, schema, sourceWorkID, batchID, customerID, warehouse, &reservation.CreatedAt); err != nil {
				return err
			}

			var freeG int64
			if err = tx.QueryRow(ctx, fmt.Sprintf(`
        SELECT greatest(0,b.qty_g
            - COALESCE((SELECT sum(a.allocated_g) FROM %[1]s.order_stock_batch_allocations a WHERE a.batch_id=b.id),0)
            - COALESCE((SELECT sum(h.source_g) FROM %[1]s.customer_processing_supply_batch_holds h
                  JOIN %[1]s.customer_processing_supply_reservations s ON s.id=h.reservation_id
                  WHERE h.stock_batch_id=b.id AND s.status<>'released'),0))::bigint
        FROM %[1]s.stock_batches b WHERE b.id=$1 FOR UPDATE OF b
        `, schema), batchID).Scan(&freeG); err != nil {
				return err
			}
			remaining = min(remaining, freeG)

			weighted := processingOutputTake(reservation.ReservedQty-reservation.ReleasedQty, reservation.ConvertedQty, int64(math.Round(reservation.ConvertedNativeQty*float64(nativeFactor))), remaining, nativeFactor)
			take, allocatedG, allocatedUnits, credit = weighted.quantity, weighted.grams, 0, weighted.grams
			if credit > 0 {
				if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_processing_output_reservations SET converted_native_qty=greatest(converted_native_qty,converted_qty)+$2::numeric/$3 WHERE id=$1`, schema), reservation.ID, allocatedG, nativeFactor); err != nil {
					return err
				}
			}
		}
		if credit <= 0 {
			continue
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.customer_processing_output_conversions(
				output_reservation_id,processing_request_item_id,order_id,order_item_id,
				stock_batch_id,batch_code,warehouse,converted_qty
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8)
			ON CONFLICT(output_reservation_id,stock_batch_id,batch_code)
			DO UPDATE SET converted_qty=%s.customer_processing_output_conversions.converted_qty+EXCLUDED.converted_qty
		`, schema, schema), reservation.ID, processingRequestItemID, reservation.OrderID, reservation.OrderItemID,
			batchID, batchCode, warehouse, take); err != nil {
			return err
		}
		newConverted := reservation.ConvertedQty + take
		status := "partially_converted"
		if newConverted+reservation.ReleasedQty >= reservation.ReservedQty {
			status = "converted"
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.customer_processing_output_reservations
			SET converted_qty=$2,converted_stock_batch_id=$3,converted_batch_code=$4,status=$5,updated_at=now()
			WHERE id=$1
		`, schema), reservation.ID, newConverted, batchID, batchCode, status); err != nil {
			return err
		}
		if recoveryCutoff != nil {
			if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_processing_output_reservations SET shortfall_qty=greatest(0,reserved_qty-converted_qty-released_qty),shortfall_reason=CASE WHEN converted_qty+released_qty>=reserved_qty THEN '' ELSE '完工数量不足承诺' END,status=CASE WHEN converted_qty+released_qty>=reserved_qty THEN 'converted' ELSE 'shortfall' END WHERE id=$1`, schema), reservation.ID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.order_stock_batch_allocations(
				order_id,order_item_id,product_id,bom_spec_id,bom_variant_id,spec_g,need_g,need_units,
				batch_id,batch_code,allocated_g,allocated_units,warehouse,request_id,operator
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$7,$11,$12,$13,$14)
		`, schema), reservation.OrderID, reservation.OrderItemID, productID, bomSpecID, bomVariantID,
			specG, allocatedG, allocatedUnits, batchID, batchCode, allocatedUnits, warehouse, reservation.RequestID, operator); err != nil {
			return err
		}
		var requestOrderID int64
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT id FROM %s.customer_direct_ship_request_orders WHERE request_id=$1 AND order_id=$2`, schema), reservation.RequestID, reservation.OrderID).Scan(&requestOrderID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.customer_direct_ship_request_allocations(
				request_id,request_item_id,request_order_id,order_id,order_item_id,
				product_id,bom_spec_id,bom_variant_id,spec_g,warehouse_code,batch_id,batch_code,
				allocated_qty,allocated_units,allocated_g,status
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,'reserved')
		`, schema), reservation.RequestID, reservation.RequestItemID, requestOrderID, reservation.OrderID, reservation.OrderItemID,
			productID, bomSpecID, bomVariantID, specG, warehouse, batchID, batchCode, take, allocatedUnits, allocatedG); err != nil {
			return err
		}
		var orderNo string
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT order_no FROM %s.orders WHERE id=$1`, schema), reservation.OrderID).Scan(&orderNo); err != nil {
			return err
		}
		orderNos[orderNo] = true
		if err := postgresinfra.AuditInsertTx(ctx, tx, schema, operator, "customer_processing_output_reservation", &reservation.ID, "processing_output_convert", postgresinfra.StrPtr("status"), nil, postgresinfra.StrPtr(status), postgresinfra.AuditMeta{
			"customer_id": customerID, "processing_request_item_id": processingRequestItemID,
			"order_id": reservation.OrderID, "order_item_id": reservation.OrderItemID,
			"stock_batch_id": batchID, "batch_code": batchCode, "converted_qty": take, "allocated_g": allocatedG,
		}); err != nil {
			return err
		}
		remaining -= credit
	}
	keys := make([]string, 0, len(orderNos))
	for orderNo := range orderNos {
		keys = append(keys, orderNo)
	}
	sort.Strings(keys)
	for _, orderNo := range keys {
		if _, _, err := completeOrderIfAllRunningDone(ctx, tx, schema, orderNo); err != nil {
			return err
		}
	}
	return nil
}

func markCustomerProcessingOutputShortfallsTx(ctx context.Context, tx pgx.Tx, schema string, runningItemID int64, operator string) error {
	hasReservations, err := schemaColumnExistsTx(ctx, tx, schema, "customer_processing_output_reservations", "id")
	if err != nil || !hasReservations {
		return err
	}
	if has, e := schemaColumnExistsTx(ctx, tx, schema, "customer_processing_supply_reservations", "source_received_qty"); e != nil {
		return e
	} else if has {
		var workID int64
		if e = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(MAX(id),0) FROM %s.work_orders WHERE running_item_id=$1`, schema), runningItemID).Scan(&workID); e != nil {
			return e
		}
		if workID > 0 {
			if e = closeCustomerProcessingSupplyTx(ctx, tx, schema, workID, operator); e != nil {
				return e
			}
		}
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		UPDATE %s.customer_processing_output_reservations r
		SET shortfall_qty=GREATEST(0,r.reserved_qty-r.converted_qty-r.released_qty),
		    shortfall_reason='完工数量不足承诺',status='shortfall',updated_at=now()
		FROM %s.customer_processing_production_demands d
		WHERE d.linked_running_item_id=$1 AND d.request_item_id=r.processing_request_item_id
		  AND r.status IN ('reserved','partially_converted')
		  AND r.reserved_qty>r.converted_qty+r.released_qty
		RETURNING r.id,r.customer_id,r.order_id,r.shortfall_qty
	`, schema, schema), runningItemID)
	if err != nil {
		return err
	}
	type shortfallRow struct {
		reservationID int64
		customerID    int64
		orderID       int64
		qty           int64
	}
	shortfalls := make([]shortfallRow, 0)
	for rows.Next() {
		var row shortfallRow
		if err := rows.Scan(&row.reservationID, &row.customerID, &row.orderID, &row.qty); err != nil {
			rows.Close()
			return err
		}
		shortfalls = append(shortfalls, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, row := range shortfalls {
		reservationID := row.reservationID
		if err := postgresinfra.AuditInsertTx(ctx, tx, schema, operator, "customer_processing_output_reservation", &reservationID, "processing_output_shortfall", postgresinfra.StrPtr("status"), nil, postgresinfra.StrPtr("shortfall"), postgresinfra.AuditMeta{
			"customer_id": row.customerID, "order_id": row.orderID, "shortfall_qty": row.qty,
		}); err != nil {
			return err
		}
	}
	return nil
}

func guardCustomerProcessingPromisedOutputTx(ctx context.Context, tx pgx.Tx, schema string, workOrderID int64) error {
	if workOrderID <= 0 {
		return nil
	}
	hasReservations, err := schemaColumnExistsTx(ctx, tx, schema, "customer_processing_output_reservations", "id")
	if err != nil || !hasReservations {
		return err
	}
	if has, e := schemaColumnExistsTx(ctx, tx, schema, "customer_processing_supply_reservations", "id"); e != nil {
		return e
	} else if has {
		var active bool
		if e = tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %[1]s.customer_processing_supply_reservations s JOIN %[1]s.processing_job_request_items i ON i.id=s.supplier_request_item_id WHERE i.linked_work_order_id=$1 AND s.status IN ('reserved','partially_converted'))`, schema), workOrderID).Scan(&active); e != nil {
			return e
		}
		if active {
			return fmt.Errorf("该工单的预计产出已被下游加工工单预订")
		}
	}
	var promised bool
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT EXISTS(
			SELECT 1 FROM %s.work_orders wo
			JOIN %s.customer_processing_output_reservations r ON r.processing_request_item_id=wo.processing_request_item_id
			WHERE wo.id=$1 AND r.status IN ('reserved','partially_converted')
			  AND r.reserved_qty>r.converted_qty+r.released_qty
		)
	`, schema, schema), workOrderID).Scan(&promised)
	if err != nil {
		return err
	}
	if promised {
		return fmt.Errorf("该代加工工单已有订单预订产出，不能取消或缩减")
	}
	return nil
}
