package sales

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/sales"
	fd "orderapp/internal/domain/freight"
	pg "orderapp/internal/infrastructure/postgres"
	"orderapp/internal/infrastructure/postgres/freight"
	"orderapp/internal/infrastructure/postgres/orderreview"
)

// A pending correction points to the released freight shipment, never to a
// mutable tracking string. Only this shipped order can be rebound without a
// physical dispatch. Ordinary shipped orders remain excluded from matching.
type shippingCorrectionState struct {
	app.ShippingCorrection
	customer, request, carrier, row, shipment int64
}

func (r Repository) ShippingCorrection(ctx context.Context, id int64) (app.ShippingCorrection, error) {
	v, err := r.shippingCorrectionState(ctx, r.pool, id, false)
	return v.ShippingCorrection, err
}

func (r Repository) shippingCorrectionState(ctx context.Context, q orderEditabilityQueryer, id int64, lock bool) (shippingCorrectionState, error) {
	var v shippingCorrectionState
	scope, err := orderreview.StartupScope(ctx, q, r.schema)
	if err != nil {
		return v, err
	}
	suffix := ""
	if lock {
		suffix = " FOR UPDATE OF o,d,ro"
	}
	// Pin the request and ticket generation as well as the current order. A
	// stale form must not release a later association of the very same number.
	query := fmt.Sprintf(`SELECT o.id,o.customer_id,d.id,coalesce(o.logistics_company_id,0),
 coalesce(o.receiver_name,''),coalesce(o.receiver_phone,''),coalesce(o.receiver_address,''),coalesce(o.receiver_company,''),
 coalesce(o.ship_tracking_no,''),coalesce(rr.id,0),coalesce(f.id,0),coalesce(f.actual_cents,0),coalesce(f.billed_cents,0),
 md5(jsonb_build_array(o,d,t.id,rr.id,f.id,f.revision)::text), (%[2]s)
 FROM %[1]s.orders o JOIN %[1]s.ship_statuses ss ON ss.id=o.ship_status_id
 JOIN %[1]s.customer_direct_ship_request_orders ro ON ro.order_id=o.id
 JOIN %[1]s.customer_direct_ship_requests d ON d.id=ro.request_id AND d.customer_id=o.customer_id AND d.fulfillment_mode=o.fulfillment_mode
 LEFT JOIN %[1]s.order_shipping_trackings t ON t.order_id=o.id
 LEFT JOIN %[1]s.shipping_return_rows rr ON rr.selected_order_id=o.id AND rr.status='applied'
 LEFT JOIN %[1]s.freight_actual_shipments f ON f.order_id=o.id AND f.released_at IS NULL
 WHERE o.id=$1 AND NOT o.is_void AND ss.name='已发货' AND o.portal_service_code='direct_ship'
 AND o.fulfillment_mode IN ('stock','on_demand') AND o.confirmation_status='accepted' AND NOT o.confirmation_required
 AND coalesce(o.confirmation_pending,'null'::jsonb)='null'::jsonb
 AND coalesce(to_jsonb(o)->>'delivery_mode','ship')='ship'
 AND coalesce(to_jsonb(o)->>'ship_method','') NOT IN ('pickup','self_pickup','local_delivery')
 AND coalesce(to_jsonb(o)->>'fulfillment_paused','false')='false'
 AND coalesce(to_jsonb(o)->>'resolution_status','open')='open'
 AND d.status NOT IN ('cancelled','canceled','rejected','void')
 AND NOT EXISTS(SELECT 1 FROM %[1]s.customer_direct_ship_request_orders x WHERE (x.request_id=d.id AND x.order_id<>o.id) OR (x.order_id=o.id AND x.request_id<>d.id))
 AND NOT EXISTS(SELECT 1 FROM %[1]s.customer_processing_parcels p WHERE p.order_id=o.id)
 AND NOT EXISTS(SELECT 1 FROM %[1]s.order_shipment_orders h WHERE h.order_id=o.id AND coalesce(h.tracking_no,'') NOT IN ('',coalesce(o.ship_tracking_no,'')))
 AND (SELECT count(*) FROM %[1]s.order_shipment_orders h WHERE h.order_id=o.id)<=1
 AND (
  (o.shipping_correction_id IS NULL AND t.source='shipping_return' AND t.tracking_no=o.ship_tracking_no AND t.tracking_no<>''
    AND rr.payload->>'tracking_no'=t.tracking_no AND f.tracking_no=t.tracking_no AND f.customer_id=o.customer_id AND f.carrier_id=o.logistics_company_id
    AND NOT EXISTS(SELECT 1 FROM %[1]s.order_shipping_trackings ot WHERE ot.order_id=o.id AND ot.id<>t.id)
    AND NOT EXISTS(SELECT 1 FROM %[1]s.shipping_return_rows other WHERE other.status='applied' AND other.selected_order_id=o.id AND other.id<>rr.id)
    AND NOT EXISTS(SELECT 1 FROM %[1]s.freight_actual_shipments other WHERE other.released_at IS NULL AND other.order_id=o.id AND other.id<>f.id))
  OR (o.shipping_correction_id IS NOT NULL AND coalesce(o.ship_tracking_no,'')='' AND t.id IS NULL AND rr.id IS NULL AND f.id IS NULL
    AND EXISTS(SELECT 1 FROM %[1]s.freight_actual_shipments old WHERE old.id=o.shipping_correction_id AND old.order_id=o.id AND old.customer_id=o.customer_id AND old.released_at IS NOT NULL))
 )%[3]s`, r.schema, scope.Order, suffix)
	var mutable bool
	err = q.QueryRow(ctx, query, id).Scan(&v.OrderID, &v.customer, &v.request, &v.carrier, &v.ReceiverName, &v.ReceiverPhone, &v.ReceiverAddress, &v.ReceiverCompany, &v.TrackingNo, &v.row, &v.shipment, &v.ActualCents, &v.BilledCents, &v.Version, &mutable)
	if err == pgx.ErrNoRows {
		return v, app.ShippingReturnConflict("仅支持已发货、单票寄件回填且关联一致的代发订单，请核对订单及发货记录")
	}
	if err == nil && !mutable {
		return v, app.ShippingReturnConflict("此单已对账、已结账或有待处理更正，请先联系财务")
	}
	return v, err
}

func (r Repository) CorrectShipping(ctx context.Context, actor string, id int64, c app.ShippingCorrectionCommand) error {
	if err := c.Validate(); err != nil {
		return err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = freight.LockOrderFreight(ctx, tx); err != nil {
		return err
	}
	if err = orderreview.Lock(ctx, tx, r.schema); err != nil {
		return err
	}
	v, err := r.shippingCorrectionState(ctx, tx, id, true)
	if err != nil {
		return err
	}
	if v.Version != c.Version || v.TrackingNo != c.TrackingNo {
		return app.ShippingReturnConflict("订单或原运单已变化，请重新打开核对")
	}
	if !c.RemoveTracking && v.ShippingRecipient == c.ShippingRecipient {
		return app.ShippingReturnConflict("收件信息未变化，请修改后再保存")
	}
	if c.RemoveTracking {
		if err = freight.NewRepository(r.pool, r.schema).ReleaseShippingReturnTx(ctx, tx, id, v.customer, v.carrier, v.row, v.TrackingNo, c.Reason, actor); err != nil {
			return err
		}
		// Keep the original shipment time, batch and inventory movement.
		for _, stmt := range []struct {
			sql  string
			args []any
		}{
			{"DELETE FROM %s.order_shipping_trackings WHERE order_id=$1 AND tracking_no=$2 AND source='shipping_return'", []any{id, v.TrackingNo}},
			{"UPDATE %s.shipping_return_rows SET selected_order_id=NULL,status='pending',result='' WHERE id=$1 AND selected_order_id=$2 AND status='applied'", []any{v.row, id}},
			{"UPDATE %s.orders SET ship_tracking_no='',shipping_correction_id=$2 WHERE id=$1", []any{id, v.shipment}},
		} {
			tag, e := tx.Exec(ctx, fmt.Sprintf(stmt.sql, r.schema), stmt.args...)
			if e != nil {
				return e
			}
			if tag.RowsAffected() != 1 {
				return app.ShippingReturnConflict("寄件关联已变化，请刷新后重试")
			}
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.order_shipment_orders SET tracking_no='' WHERE order_id=$1 AND tracking_no=$2", r.schema), id, v.TrackingNo); err != nil {
			return err
		}
		// Suppress an unprocessed notice for the exact incorrect ticket only.
		// Already sent messages and other parcels keep their history.
		if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.message_business_events
 SET processed_at=now(),payload='{}'::jsonb,snapshot_pending=false,failure_reason='运单关联已更正，停止发送旧单号'
 WHERE order_id=$1 AND event_type='shipment_created' AND source_key=$2 AND processed_at IS NULL`, r.schema), id, shipmentNoticeSourceKey(id, 0, v.TrackingNo)); err != nil {
			return err
		}
		if relationExistsTx(ctx, tx, r.schema+".delivery_note_forms") {
			if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.delivery_note_forms SET tracking_no='',updated_at=now(),updated_by=$3 WHERE order_id=$1 AND tracking_no=$2", r.schema), id, v.TrackingNo, actor); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf("DELETE FROM %s.shipping_return_candidates WHERE row_id=$1 OR order_id=$2", r.schema), v.row, id); err != nil {
			return err
		}
	}
	if v.ShippingRecipient != c.ShippingRecipient {
		if err = r.correctRecipientTx(ctx, tx, v, c.ShippingRecipient); err != nil {
			return err
		}
	}
	if err = invalidateConfirmedOrderDocumentsTx(ctx, tx, r.schema, id); err != nil {
		return err
	}
	next := v.ShippingCorrection
	next.ShippingRecipient = c.ShippingRecipient
	if c.RemoveTracking {
		next.TrackingNo = ""
		next.ActualCents = 0
		next.BilledCents = 0
	}
	next.Version = ""
	before, _ := json.Marshal(v.ShippingCorrection)
	after, _ := json.Marshal(next)
	if _, err = tx.Exec(ctx, fmt.Sprintf("INSERT INTO %s.order_audit_logs(order_id,actor,field,old_value,new_value) VALUES($1,$2,'shipping_correction',$3,$4)", r.schema), id, actor, string(before), string(after)); err != nil {
		return err
	}
	if err = pg.AuditInsertTx(ctx, tx, r.schema, actor, "order", &id, "update", pg.StrPtr("shipping_correction"), pg.StrPtr(string(before)), pg.StrPtr(string(after)), pg.AuditMeta{"reason": c.Reason, "removed": c.RemoveTracking, "return_row_id": v.row, "freight_shipment_id": v.shipment, "request_id": v.request}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r Repository) correctRecipientTx(ctx context.Context, tx pgx.Tx, v shippingCorrectionState, next app.ShippingRecipient) error {
	if _, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s.orders SET receiver_name=$2,receiver_phone=$3,receiver_address=$4,receiver_company=$5 WHERE id=$1", r.schema), v.OrderID, next.ReceiverName, next.ReceiverPhone, next.ReceiverAddress, next.ReceiverCompany); err != nil {
		return err
	}
	// Do not overwrite the address book or recompute the quote for a parcel
	// that already left the warehouse. Keep the request's structured address.
	args := []any{v.request, next.ReceiverName, next.ReceiverPhone, next.ReceiverCompany}
	fields := "recipient_name=$2,recipient_phone=$3,recipient_company=$4"
	if next.ReceiverAddress != v.ReceiverAddress {
		resolved := fd.ResolveAddress(next.ReceiverAddress)
		if resolved.Status != "resolved" {
			return app.ShippingReturnConflict("收件地区无法确定，请填写完整省市区和详细地址")
		}
		d := resolved.Destination
		detail := next.ReceiverAddress
		for _, part := range []string{d.Province, d.City, d.District} {
			detail = strings.TrimSpace(strings.TrimPrefix(detail, part))
		}
		if detail == "" {
			return app.ShippingReturnConflict("请补充街道和门牌等详细地址")
		}
		fields += ",province=$5,city=$6,district=$7,detail_address=$8"
		args = append(args, d.Province, d.City, d.District, detail)
	}
	_, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s.customer_direct_ship_requests SET %s WHERE id=$1", r.schema, fields), args...)
	return err
}

// Only the reviewed single-ticket selection may consume a correction.
// No new shipment is created, published, or deducted.
func (r Repository) prepareShippingRebind(ctx context.Context, tx pgx.Tx, id, carrier int64) error {
	if err := orderreview.Lock(ctx, tx, r.schema); err != nil {
		return err
	}
	v, err := r.shippingCorrectionState(ctx, tx, id, true)
	if err != nil {
		return err
	}
	if v.TrackingNo != "" || carrier != v.carrier {
		return app.ShippingReturnConflict("请核对原快递公司与更正状态")
	}
	_, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.orders SET shipping_correction_id=NULL WHERE id=$1", r.schema), id)
	return err
}

func (r Repository) finishShippingRebind(ctx context.Context, tx pgx.Tx, actor string, id int64, group shippingReturnSelection) (app.FillShipmentTrackingResult, error) {
	var out app.FillShipmentTrackingResult
	item := group.items[0]
	reason, err := freight.NewRepository(r.pool, r.schema).ConfirmShippingReturnCostsTx(ctx, tx, id, group.carrierID, group.items, actor)
	if err != nil {
		return out, err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.order_shipment_orders SET tracking_no=$2 WHERE order_id=$1", r.schema), id, item.TrackingNo); err != nil {
		return out, err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.shipping_return_rows SET status='applied',selected_order_id=$2,result=$3 WHERE id=$1", r.schema), item.ID, id, "更正运单 · "+reason); err != nil {
		return out, err
	}
	if err = invalidateConfirmedOrderDocumentsTx(ctx, tx, r.schema, id); err != nil {
		return out, err
	}
	if err = r.insertShippingAuditTx(ctx, tx, actor, id, "shipping_correction", "更正运单 · "+item.TrackingNo+" · "+reason); err != nil {
		return out, err
	}
	if err = tx.Commit(ctx); err != nil {
		return out, err
	}
	return app.FillShipmentTrackingResult{Updated: 1, Total: 1}, nil
}
