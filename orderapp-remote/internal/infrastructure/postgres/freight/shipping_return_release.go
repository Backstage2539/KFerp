package freight

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// A corrected return can be posted again, including as part of a group. Retain
// the original entry and request key. Only a committed release advances the key.
func (r *Repository) shippingReturnKeys(ctx context.Context, tx pgx.Tx, ids []int64) (map[int64]string, error) {
	keys := make(map[int64]string, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, fmt.Errorf("寄件行无效")
		}
		keys[id] = fmt.Sprintf("shipping-return:%d", id)
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT released_return_row_id,max(id)
 FROM %s.freight_actual_shipments WHERE released_at IS NOT NULL AND released_return_row_id=ANY($1)
 GROUP BY released_return_row_id`, r.schema), ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var rowID, last int64
		if err = rows.Scan(&rowID, &last); err != nil {
			return nil, err
		}
		keys[rowID] += fmt.Sprintf(":after:%d", last)
	}
	return keys, rows.Err()
}

// ReleaseShippingReturnTx runs under the caller's freight-posting and order
// locks, before detaching the applied row. Only a single original, unsettled
// posting can be released. All history stays with the original customer.
func (r *Repository) ReleaseShippingReturnTx(ctx context.Context, tx pgx.Tx, orderID, customerID, carrierID, rowID int64, tracking, reason, actor string) error {
	if orderID <= 0 || customerID <= 0 || carrierID <= 0 || strings.TrimSpace(tracking) == "" || strings.TrimSpace(reason) == "" || strings.TrimSpace(actor) == "" {
		return fmt.Errorf("请核对原订单、运单、操作人和更正原因")
	}
	keys, err := r.shippingReturnKeys(ctx, tx, []int64{rowID})
	if err != nil {
		return err
	}
	var shipmentID, entryID, delta int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT s.id,e.id,e.delta_cents
 FROM %[1]s.freight_actual_shipments s
 JOIN %[1]s.freight_actual_entries e ON e.shipment_id=s.id
 JOIN %[1]s.orders o ON o.id=s.order_id AND o.customer_id=s.customer_id AND o.logistics_company_id=s.carrier_id
 JOIN %[1]s.shipping_return_rows rr ON rr.id=$4 AND rr.status='applied' AND rr.selected_order_id=s.order_id
 JOIN %[1]s.shipping_return_batches b ON b.id=rr.batch_id
 WHERE s.order_id=$1 AND s.customer_id=$2 AND s.carrier_id=$3 AND s.tracking_no=$5
 AND b.template->>'carrier_id'=s.carrier_id::text AND rr.payload->>'tracking_no'=s.tracking_no
 AND rr.payload->>'actual_cents'=e.actual_cents::text
 AND s.released_at IS NULL AND s.revision=1 AND NOT s.legacy
 AND e.request_key=$6 AND e.batch_id IS NULL AND e.reverses_id IS NULL AND e.shipping_return_group_id IS NULL
 AND e.previous_actual_cents=0 AND e.previous_billed_cents=0 AND e.actual_cents=s.actual_cents
 AND e.target_cents=s.billed_cents AND e.delta_cents=s.billed_cents
 AND NOT EXISTS(SELECT 1 FROM %[1]s.freight_actual_entries other WHERE other.shipment_id=s.id AND other.id<>e.id)
 AND NOT EXISTS(SELECT 1 FROM %[1]s.freight_actual_shipments other WHERE other.order_id=s.order_id AND other.released_at IS NULL AND other.id<>s.id)
 FOR UPDATE OF s,e,rr`, r.schema), orderID, customerID, carrierID, rowID, tracking, keys[rowID]).Scan(&shipmentID, &entryID, &delta)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("实际运费已修订、存在多票或与原寄件不一致，请财务核对")
	}
	if err != nil {
		return err
	}
	if err = r.lockShipmentFees(ctx, tx, shipmentID); err != nil {
		return err
	}
	var valid bool
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT count(*)=CASE WHEN $3::bigint=0 THEN 0 ELSE 1 END AND
 COALESCE(bool_and(f.customer_id=$2 AND f.fee_type='shipping' AND round(f.amount*100)=$3
 AND f.status='unsettled' AND f.settlement_batch_id=0 AND f.resolution_credit_cents=0
 AND NOT f.resolution_cash_tracked AND f.resolution_cash_received_cents=0 AND f.resolution_settled_out_cents=0
 AND NOT EXISTS (SELECT 1 FROM %[1]s.customer_settlement_lines l
 WHERE l.source_type='customer_fee_item' AND l.source_id=f.id AND l.reversed_at IS NULL)),true)
 FROM %[1]s.customer_fee_items f WHERE f.source_type='freight_actual' AND f.source_id=$1`, r.schema), entryID, customerID, delta).Scan(&valid)
	if err != nil {
		return err
	}
	if !valid {
		return fmt.Errorf("实际运费已结算、已调整或费用明细不一致，请财务核对")
	}
	if err = r.reverseEntryTx(ctx, tx, entryID, fmt.Sprintf("release-shipping-return:%d", entryID), reason, actor); err != nil {
		return err
	}
	// The settlement picker considers positive fees individually. A balancing
	// negative line alone cannot prevent the old positive fee being billed.
	if delta != 0 {
		updated, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.customer_fee_items f SET status='reversed'
 FROM %[1]s.freight_actual_entries e WHERE f.source_type='freight_actual' AND f.source_id=e.id
 AND e.shipment_id=$1 AND f.customer_id=$2 AND f.status='unsettled' AND f.settlement_batch_id=0`, r.schema), shipmentID, customerID)
		if err != nil {
			return err
		}
		if updated.RowsAffected() != 2 {
			return fmt.Errorf("原费用与冲回记录不一致，请财务核对")
		}
	}
	tag, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.freight_actual_shipments SET released_at=now(),released_return_row_id=$2
 WHERE id=$1 AND released_at IS NULL AND actual_cents=0 AND billed_cents=0 AND revision=2`, r.schema), shipmentID, rowID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("实际运费未完整冲回，请财务核对")
	}
	return nil
}
