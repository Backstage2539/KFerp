package sales

import (
	"context"
	"fmt"
	"strings"
	"time"

	salesapp "orderapp/internal/application/sales"

	"github.com/jackc/pgx/v5"
)

func (r Repository) CreateOrderShipment(ctx context.Context, cmd salesapp.CreateOrderShipmentCommand) (salesapp.OrderShipmentResult, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return salesapp.OrderShipmentResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	orderIDs := make([]int64, 0, len(cmd.Orders))
	for _, order := range cmd.Orders {
		if order.OrderID > 0 {
			orderIDs = append(orderIDs, order.OrderID)
		}
	}
	if err := lockShipmentOrdersTx(ctx, tx, r.schema, orderIDs); err != nil {
		return salesapp.OrderShipmentResult{}, err
	}
	for _, id := range orderIDs {
		if err := requireCourierOrderTx(ctx, tx, r.schema, id); err != nil {
			return salesapp.OrderShipmentResult{}, err
		}
	}
	if err := verifyShipmentOrderRevisionsTx(ctx, tx, r.schema, cmd.Orders); err != nil {
		return salesapp.OrderShipmentResult{}, err
	}

	if _, err := tx.Exec(ctx, fmt.Sprintf("LOCK TABLE %s.order_shipments IN SHARE ROW EXCLUSIVE MODE", r.schema)); err != nil {
		return salesapp.OrderShipmentResult{}, err
	}
	shipmentNo, err := nextShipmentNo(ctx, tx, r.schema)
	if err != nil {
		return salesapp.OrderShipmentResult{}, err
	}

	var shipmentID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.order_shipments(shipment_no, created_by, sender_id, file_url, status)
		VALUES ($1,$2,$3,$4,'excel_generated')
		RETURNING id
	`, r.schema), shipmentNo, cmd.Actor, nullInt(cmd.SenderID), cmd.FileURL).Scan(&shipmentID); err != nil {
		return salesapp.OrderShipmentResult{}, err
	}

	readyStatusID := lookupDefaultStatusID(ctx, tx, r.schema, "ship_statuses", "待发货")
	for _, order := range cmd.Orders {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.order_shipment_orders(shipment_id, order_id, sender_id)
			VALUES ($1,$2,$3)
			ON CONFLICT (shipment_id, order_id) DO UPDATE SET sender_id=EXCLUDED.sender_id
		`, r.schema), shipmentID, order.OrderID, nullInt(order.SenderID)); err != nil {
			return salesapp.OrderShipmentResult{}, err
		}
		if readyStatusID > 0 {
			if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.orders SET ship_status_id=$2 WHERE id=$1`, r.schema), order.OrderID, readyStatusID); err != nil {
				return salesapp.OrderShipmentResult{}, err
			}
			if err := r.insertShippingAuditTx(ctx, tx, cmd.Actor, order.OrderID, "ship_status_id", fmt.Sprintf("%d", readyStatusID)); err != nil {
				return salesapp.OrderShipmentResult{}, err
			}
		}
		if err := r.insertShippingAuditTx(ctx, tx, cmd.Actor, order.OrderID, "shipment_no", shipmentNo); err != nil {
			return salesapp.OrderShipmentResult{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return salesapp.OrderShipmentResult{}, err
	}
	return salesapp.OrderShipmentResult{ShipmentID: shipmentID, ShipmentNo: shipmentNo}, nil
}

func verifyShipmentOrderRevisionsTx(ctx context.Context, tx pgx.Tx, schema string, orders []salesapp.OrderShipmentOrderCommand) error {
	for _, order := range orders {
		expected := strings.TrimSpace(order.ExpectedRevision)
		if expected == "" {
			return salesapp.NewOrderEditConflictError("订单数据版本缺失，请重新生成发货单")
		}
		current, err := currentOrderEditRevisionTx(ctx, tx, schema, order.OrderID)
		if err != nil {
			return err
		}
		if current != expected {
			return salesapp.NewOrderEditConflictError("订单已被其他操作修改，请重新生成发货单")
		}
	}
	return nil
}

func lockShipmentOrdersTx(ctx context.Context, tx pgx.Tx, schema string, orderIDs []int64) error {
	if len(orderIDs) == 0 {
		return fmt.Errorf("orders required")
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT id
		FROM %s.orders
		WHERE id = ANY($1)
		ORDER BY id
		FOR UPDATE
	`, schema), orderIDs)
	if err != nil {
		return err
	}
	defer rows.Close()
	locked := make(map[int64]bool, len(orderIDs))
	for rows.Next() {
		var orderID int64
		if err := rows.Scan(&orderID); err != nil {
			return err
		}
		locked[orderID] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, orderID := range orderIDs {
		if !locked[orderID] {
			return fmt.Errorf("order %d not found", orderID)
		}
	}
	return nil
}

func (r Repository) lockShipmentOrdersAndFinishedIdentitiesTx(ctx context.Context, tx pgx.Tx, orderIDs []int64) error {
	if err := lockShipmentOrdersTx(ctx, tx, r.schema, orderIDs); err != nil {
		return err
	}
	return r.lockOrdersFinishedIdentitiesTx(ctx, tx, orderIDs)
}

func (r Repository) FillShipmentTracking(ctx context.Context, cmd salesapp.FillShipmentTrackingCommand) (salesapp.FillShipmentTrackingResult, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return salesapp.FillShipmentTrackingResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	shippedStatusID := lookupDefaultStatusID(ctx, tx, r.schema, "ship_statuses", "已发货")
	if shippedStatusID <= 0 {
		return salesapp.FillShipmentTrackingResult{}, fmt.Errorf("ship status 已发货 not found")
	}
	orderIDs := make([]int64, 0, len(cmd.Items))
	for _, item := range cmd.Items {
		if item.OrderID > 0 {
			orderIDs = append(orderIDs, item.OrderID)
		}
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT order_id FROM %s.order_shipment_orders
		WHERE shipment_id=$1 AND order_id=ANY($2::bigint[])
		ORDER BY order_id
	`, r.schema), cmd.ShipmentID, orderIDs)
	if err != nil {
		return salesapp.FillShipmentTrackingResult{}, err
	}
	impactedOrderIDs := make([]int64, 0, len(orderIDs))
	for rows.Next() {
		var orderID int64
		if err := rows.Scan(&orderID); err != nil {
			rows.Close()
			return salesapp.FillShipmentTrackingResult{}, err
		}
		impactedOrderIDs = append(impactedOrderIDs, orderID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return salesapp.FillShipmentTrackingResult{}, err
	}
	rows.Close()
	if err := r.lockShipmentOrdersAndFinishedIdentitiesTx(ctx, tx, impactedOrderIDs); err != nil {
		return salesapp.FillShipmentTrackingResult{}, err
	}

	updated := 0
	updatedOrderIDs := make([]int64, 0, len(cmd.Items))
	for _, item := range cmd.Items {
		tag, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.order_shipment_orders
			SET tracking_no=$3, shipped_at=now()
			WHERE shipment_id=$1 AND order_id=$2
		`, r.schema), cmd.ShipmentID, item.OrderID, item.TrackingNo)
		if err != nil {
			return salesapp.FillShipmentTrackingResult{}, err
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		summary, err := appendOrderTrackingNumbersTx(ctx, tx, r.schema, item.OrderID, item.TrackingNo, "shipment_batch", cmd.Actor)
		if err != nil {
			return salesapp.FillShipmentTrackingResult{}, err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.orders
			SET ship_status_id=$2
			WHERE id=$1
		`, r.schema), item.OrderID, shippedStatusID); err != nil {
			return salesapp.FillShipmentTrackingResult{}, err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s.order_shipment_orders
			SET tracking_no=$3
			WHERE shipment_id=$1 AND order_id=$2
		`, r.schema), cmd.ShipmentID, item.OrderID, summary); err != nil {
			return salesapp.FillShipmentTrackingResult{}, err
		}
		if err := r.insertShippingAuditTx(ctx, tx, cmd.Actor, item.OrderID, "ship_tracking_no", summary); err != nil {
			return salesapp.FillShipmentTrackingResult{}, err
		}
		if err := r.insertShippingAuditTx(ctx, tx, cmd.Actor, item.OrderID, "ship_status_id", fmt.Sprintf("%d", shippedStatusID)); err != nil {
			return salesapp.FillShipmentTrackingResult{}, err
		}
		if err := r.deductOrderAllocatedStockTx(ctx, tx, item.OrderID, cmd.Actor); err != nil {
			return salesapp.FillShipmentTrackingResult{}, err
		}
		if err := recordShipmentNotices(ctx, tx, r.schema, item.OrderID, cmd.ShipmentID, item.TrackingNo); err != nil {
			return salesapp.FillShipmentTrackingResult{}, err
		}
		updated++
		updatedOrderIDs = append(updatedOrderIDs, item.OrderID)
	}
	if updated > 0 {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.order_shipments SET status='shipped' WHERE id=$1`, r.schema), cmd.ShipmentID); err != nil {
			return salesapp.FillShipmentTrackingResult{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return salesapp.FillShipmentTrackingResult{}, err
	}
	return salesapp.FillShipmentTrackingResult{Updated: updated, Total: len(cmd.Items), OrderIDs: updatedOrderIDs}, nil
}

func (r Repository) FillShipmentTrackingByOrderNo(ctx context.Context, cmd salesapp.FillShipmentTrackingByOrderNoCommand) (salesapp.FillShipmentTrackingResult, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return salesapp.FillShipmentTrackingResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	shippedStatusID := lookupDefaultStatusID(ctx, tx, r.schema, "ship_statuses", "已发货")
	if shippedStatusID <= 0 {
		return salesapp.FillShipmentTrackingResult{}, fmt.Errorf("ship status 已发货 not found")
	}
	orderNos := make([]string, 0, len(cmd.Items))
	for _, item := range cmd.Items {
		if strings.TrimSpace(item.OrderNo) != "" {
			orderNos = append(orderNos, strings.TrimSpace(item.OrderNo))
		}
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT id FROM %s.orders
		WHERE order_no=ANY($1::text[]) AND COALESCE(is_void,false)=false AND ($2::bigint=0 OR customer_id=$2)
		ORDER BY id
	`, r.schema), orderNos, cmd.CustomerID)
	if err != nil {
		return salesapp.FillShipmentTrackingResult{}, err
	}
	impactedOrderIDs := make([]int64, 0, len(orderNos))
	for rows.Next() {
		var orderID int64
		if err := rows.Scan(&orderID); err != nil {
			rows.Close()
			return salesapp.FillShipmentTrackingResult{}, err
		}
		impactedOrderIDs = append(impactedOrderIDs, orderID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return salesapp.FillShipmentTrackingResult{}, err
	}
	rows.Close()
	if cmd.CustomerID > 0 && len(impactedOrderIDs) == 0 {
		return salesapp.FillShipmentTrackingResult{Total: len(cmd.Items)}, nil
	}
	if err := r.lockShipmentOrdersAndFinishedIdentitiesTx(ctx, tx, impactedOrderIDs); err != nil {
		return salesapp.FillShipmentTrackingResult{}, err
	}

	updated := 0
	updatedOrderIDs := make([]int64, 0, len(cmd.Items))
	updatedOrderNos := make([]string, 0, len(cmd.Items))
	for _, item := range cmd.Items {
		var orderID int64
		err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT id
			FROM %s.orders
			WHERE order_no=$1 AND COALESCE(is_void,false)=false AND ($2::bigint=0 OR customer_id=$2)
			FOR UPDATE
		`, r.schema), item.OrderNo, cmd.CustomerID).Scan(&orderID)
		if err == pgx.ErrNoRows {
			continue
		}
		if err != nil {
			return salesapp.FillShipmentTrackingResult{}, err
		}
		summary, err := appendOrderTrackingNumbersTx(ctx, tx, r.schema, orderID, item.TrackingNo, "tracking_excel", cmd.Actor)
		if err != nil {
			return salesapp.FillShipmentTrackingResult{}, err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.orders SET ship_status_id=$2 WHERE id=$1`, r.schema), orderID, shippedStatusID); err != nil {
			return salesapp.FillShipmentTrackingResult{}, err
		}

		var shipmentID int64
		err = tx.QueryRow(ctx, fmt.Sprintf(`
			WITH target AS (
				SELECT id
				FROM %s.order_shipment_orders
				WHERE order_id=$1
				ORDER BY id DESC
				LIMIT 1
			)
			UPDATE %s.order_shipment_orders oso
			SET tracking_no=$2, shipped_at=now()
			FROM target
			WHERE oso.id=target.id
			RETURNING oso.shipment_id
		`, r.schema, r.schema), orderID, summary).Scan(&shipmentID)
		if err != nil && err != pgx.ErrNoRows {
			return salesapp.FillShipmentTrackingResult{}, err
		}
		if shipmentID > 0 {
			if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.order_shipments SET status='shipped' WHERE id=$1`, r.schema), shipmentID); err != nil {
				return salesapp.FillShipmentTrackingResult{}, err
			}
		}
		if err := r.insertShippingAuditTx(ctx, tx, cmd.Actor, orderID, "ship_tracking_no", summary); err != nil {
			return salesapp.FillShipmentTrackingResult{}, err
		}
		if err := r.insertShippingAuditTx(ctx, tx, cmd.Actor, orderID, "ship_status_id", fmt.Sprintf("%d", shippedStatusID)); err != nil {
			return salesapp.FillShipmentTrackingResult{}, err
		}
		if err := r.deductOrderAllocatedStockTx(ctx, tx, orderID, cmd.Actor); err != nil {
			return salesapp.FillShipmentTrackingResult{}, err
		}
		if err := recordShipmentNotices(ctx, tx, r.schema, orderID, shipmentID, item.TrackingNo); err != nil {
			return salesapp.FillShipmentTrackingResult{}, err
		}
		updated++
		updatedOrderIDs = append(updatedOrderIDs, orderID)
		updatedOrderNos = append(updatedOrderNos, item.OrderNo)
	}
	if err := tx.Commit(ctx); err != nil {
		return salesapp.FillShipmentTrackingResult{}, err
	}
	return salesapp.FillShipmentTrackingResult{Updated: updated, Total: len(cmd.Items), OrderIDs: updatedOrderIDs, OrderNos: updatedOrderNos}, nil
}

func (r Repository) FillOrderTracking(ctx context.Context, cmd salesapp.FillOrderTrackingCommand) (salesapp.FillShipmentTrackingResult, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return salesapp.FillShipmentTrackingResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	shippedStatusID := lookupDefaultStatusID(ctx, tx, r.schema, "ship_statuses", "已发货")
	if shippedStatusID <= 0 {
		return salesapp.FillShipmentTrackingResult{}, fmt.Errorf("ship status 已发货 not found")
	}

	var orderID int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT id
		FROM %s.orders
		WHERE id=$1 AND COALESCE(is_void,false)=false
		FOR UPDATE
	`, r.schema), cmd.OrderID).Scan(&orderID)
	if err == pgx.ErrNoRows {
		if err := tx.Commit(ctx); err != nil {
			return salesapp.FillShipmentTrackingResult{}, err
		}
		return salesapp.FillShipmentTrackingResult{Updated: 0, Total: 1}, nil
	}
	if err != nil {
		return salesapp.FillShipmentTrackingResult{}, err
	}

	summary, err := appendOrderTrackingNumbersTx(ctx, tx, r.schema, orderID, cmd.TrackingNo, "order_drawer", cmd.Actor)
	if err != nil {
		return salesapp.FillShipmentTrackingResult{}, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.orders SET ship_status_id=$2 WHERE id=$1`, r.schema), orderID, shippedStatusID); err != nil {
		return salesapp.FillShipmentTrackingResult{}, err
	}

	var shipmentID int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		WITH target AS (
			SELECT id
			FROM %s.order_shipment_orders
			WHERE order_id=$1
			ORDER BY id DESC
			LIMIT 1
		)
		UPDATE %s.order_shipment_orders oso
		SET tracking_no=$2, shipped_at=now()
		FROM target
		WHERE oso.id=target.id
		RETURNING oso.shipment_id
	`, r.schema, r.schema), orderID, summary).Scan(&shipmentID)
	if err != nil && err != pgx.ErrNoRows {
		return salesapp.FillShipmentTrackingResult{}, err
	}
	if shipmentID > 0 {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.order_shipments SET status='shipped' WHERE id=$1`, r.schema), shipmentID); err != nil {
			return salesapp.FillShipmentTrackingResult{}, err
		}
	}
	if err := r.insertShippingAuditTx(ctx, tx, cmd.Actor, orderID, "ship_tracking_no", summary); err != nil {
		return salesapp.FillShipmentTrackingResult{}, err
	}
	if err := r.insertShippingAuditTx(ctx, tx, cmd.Actor, orderID, "ship_status_id", fmt.Sprintf("%d", shippedStatusID)); err != nil {
		return salesapp.FillShipmentTrackingResult{}, err
	}
	if err := r.deductOrderAllocatedStockTx(ctx, tx, orderID, cmd.Actor); err != nil {
		return salesapp.FillShipmentTrackingResult{}, err
	}
	if err := recordShipmentNotices(ctx, tx, r.schema, orderID, shipmentID, cmd.TrackingNo); err != nil {
		return salesapp.FillShipmentTrackingResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return salesapp.FillShipmentTrackingResult{}, err
	}
	return salesapp.FillShipmentTrackingResult{Updated: 1, Total: 1, OrderIDs: []int64{orderID}}, nil
}

func nextShipmentNo(ctx context.Context, tx pgx.Tx, schema string) (string, error) {
	prefix := "SHIP-" + time.Now().Format("20060102") + "-"
	var maxNo int
	q := fmt.Sprintf(`
		SELECT COALESCE(MAX(CAST(right(shipment_no,4) AS INT)), 0)
		FROM %s.order_shipments
		WHERE shipment_no LIKE $1
	`, schema)
	if err := tx.QueryRow(ctx, q, prefix+"%").Scan(&maxNo); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%04d", prefix, maxNo+1), nil
}
