package freight

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	domain "orderapp/internal/domain/freight"
	salesdomain "orderapp/internal/domain/sales"
	"strings"
)

// ReceivableState counts each existing shipping charge once, irrespective of order type.
type ReceivableState struct {
	Current, Paid, Surcharge    int64
	Free, Unknown, KeepOriginal bool
}

// Use the same decision for import previews, single shipments and grouped returns.
func (s ReceivableState) confirmActual(cost int64) (domain.ActualReceivableDecision, error) {
	return domain.ConfirmActualReceivable(domain.ActualReceivableInput{
		Actual: cost, Surcharge: s.Surcharge, Current: s.Current, Paid: s.Paid,
		Free: s.Free, UnknownPayment: s.Unknown, KeepOriginal: s.KeepOriginal,
	})
}

// KeepsOriginalShipping identifies a sale corrected to prepaid stock dispatch.
// The credit cancels the goods only. Both fee records must still refer to the
// same original freight charge, even on a legacy order without an order ID in
// the quote. Normal stock orders use deferred freight and do not qualify.
func (r *Repository) KeepsOriginalShipping(ctx context.Context, tx Queryer, oid int64) (bool, error) {
	var available bool
	if err := tx.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL AND to_regclass($2) IS NOT NULL`,
		r.schema+".order_freight_snapshots", r.schema+".fulfillment_order_fee_snapshots").Scan(&available); err != nil || !available {
		return false, err
	}
	var keep bool
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS (
		SELECT 1 FROM %[1]s.orders o
		JOIN %[1]s.order_freight_snapshots f ON f.order_id=o.id AND f.customer_id=o.customer_id
		JOIN %[1]s.fulfillment_order_fee_snapshots s ON s.order_id=o.id AND s.customer_id=o.customer_id
		WHERE o.id=$1 AND to_jsonb(o)->>'portal_service_code'='direct_ship' AND to_jsonb(o)->>'fulfillment_mode'='stock'
		  AND o.shipping_amount>0 AND (to_jsonb(o)->>'resolution_shipping_credit_cents')::bigint=0
		  AND (to_jsonb(o)->>'resolution_credit_cents')::bigint>0
		  AND (to_jsonb(o)->>'resolution_credit_cents')::bigint=round(((to_jsonb(o)->>'grand_total')::numeric-o.shipping_amount)*100)
		  AND f.snapshot_json->>'protocol'=$2 AND f.snapshot_json->'policy'->>'scene'='sale'
		  AND f.snapshot_json->'policy'->>'customer_id'=o.customer_id::text
		  AND COALESCE(f.snapshot_json->>'order_id',o.id::text)=o.id::text
		  AND COALESCE(s.quote_json->'freight'->>'order_id',o.id::text)=o.id::text
		  AND f.snapshot_json->>'current_receivable_cents'=round(o.shipping_amount*100)::bigint::text
		  AND s.mode='stock' AND s.quote_json->>'fulfillment_mode'='stock' AND s.quote_json->>'customer_id'=o.customer_id::text
		  AND s.quote_json->>'shipping_fee_cents'=f.snapshot_json->>'current_receivable_cents'
		  AND s.quote_json->'freight'->>'current_receivable_cents'=f.snapshot_json->>'current_receivable_cents'
		  AND s.quote_json->'freight'->>'token'=NULLIF(f.snapshot_json->>'token','')
	)`, r.schema), oid, domain.OrderProtocol).Scan(&keep)
	return keep, err
}

func (r *Repository) ReceivableState(ctx context.Context, tx interface {
	Queryer
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, oid int64) (ReceivableState, error) {
	var s ReceivableState
	var raw []byte
	var base, prepay, goods int64
	var status string
	var stock bool
	e := tx.QueryRow(ctx, fmt.Sprintf(`SELECT round(coalesce(o.shipping_amount,0)*100)::bigint,round(coalesce(o.payment_shipping_amount,0)*100)::bigint,round(coalesce((to_jsonb(o)->>'prepayment_amount')::numeric,0)*100)::bigint,round(coalesce(o.payment_goods_amount,0)*100)::bigint,coalesce(p.name,''),coalesce(f.snapshot_json,'{}'),
 coalesce(to_jsonb(o)->>'portal_service_code'='direct_ship' AND to_jsonb(o)->>'fulfillment_mode'='stock',false)
 FROM %[1]s.orders o LEFT JOIN %[1]s.pay_statuses p ON p.id=o.pay_status_id LEFT JOIN %[1]s.order_freight_snapshots f ON f.order_id=o.id WHERE o.id=$1`, r.schema), oid).Scan(&base, &s.Paid, &prepay, &goods, &status, &raw, &stock)
	if e != nil {
		return s, e
	}
	var q domain.Snapshot
	if e = json.Unmarshal(raw, &q); e != nil {
		return s, e
	}
	s.Current = base
	s.Surcharge = q.SurchargeCents
	s.Free = q.Policy.FreeShipping || q.ChargeMode == "free" || (q.ChargeMode == "manual_current" && q.ManualAmountCents != nil && *q.ManualAmountCents == 0)
	if stock && base > 0 && q.Protocol == domain.OrderProtocol {
		s.KeepOriginal, e = r.KeepsOriginalShipping(ctx, tx, oid)
		if e != nil {
			return s, e
		}
	}
	if q.Protocol == "" {
		s.Free = base == 0
		e = tx.QueryRow(ctx, fmt.Sprintf(`SELECT coalesce(p.surcharge_cents,sys.surcharge_cents,0) FROM %[1]s.orders o LEFT JOIN %[1]s.customer_shipping_policies p ON p.customer_id=o.customer_id AND p.scene=CASE WHEN coalesce(to_jsonb(o)->>'fulfillment_mode','') IN ('stock','on_demand') THEN to_jsonb(o)->>'fulfillment_mode' ELSE 'sale' END LEFT JOIN %[1]s.system_shipping_policy sys ON sys.singleton=true WHERE o.id=$1`, r.schema), oid).Scan(&s.Surcharge)
		if e != nil {
			return s, e
		}
	}
	// A legacy full payment covers the freight already included in that order, never deferred charges.
	if salesdomain.IsFullyPaid(status) && base > 0 && goods == 0 && s.Paid == 0 {
		s.Paid = base
	}
	s.Unknown = prepay > goods+s.Paid
	rows, e := tx.Query(ctx, fmt.Sprintf(`SELECT f.source_type,f.source_id,round(f.amount*100)::bigint,coalesce(b.status,''),b.paid_at IS NOT NULL,coalesce(f.status,'unsettled') FROM %[1]s.customer_fee_items f LEFT JOIN %[1]s.freight_actual_entries e ON f.source_type='freight_actual' AND e.id=f.source_id LEFT JOIN %[1]s.freight_actual_shipments a ON a.id=e.shipment_id LEFT JOIN %[1]s.customer_settlement_batches b ON b.id=f.settlement_batch_id AND b.customer_id=f.customer_id WHERE f.customer_id=(SELECT customer_id FROM %[1]s.orders WHERE id=$1) AND f.fee_type='shipping' AND ((f.source_type='order' AND f.source_id=$1) OR (a.order_id=$1 AND a.released_at IS NULL)) ORDER BY f.id`, r.schema), oid)
	if e != nil {
		return s, e
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var source, status, feeStatus string
		var id, amount int64
		var paid bool
		if e = rows.Scan(&source, &id, &amount, &status, &paid, &feeStatus); e != nil {
			return s, e
		}
		key := fmt.Sprintf("%s:%d", source, id)
		if seen[key] {
			continue
		}
		seen[key] = true
		duplicatePrincipal := source == "order" && base != 0
		if !duplicatePrincipal {
			s.Current += amount
		}
		if status == "paid" || (paid && status != "reversed") {
			if duplicatePrincipal {
				s.Paid = max(s.Paid, amount)
			} else {
				s.Paid += amount
			}
		}
		if (status == "settled" || (status == "" && feeStatus != "unsettled")) && !paid {
			s.Unknown = true
		}
	}
	if q.Protocol == "" && base == 0 && s.Current > 0 {
		s.Free = false
	}
	return s, rows.Err()
}
func (r *Repository) ConfirmActualCostTx(ctx context.Context, tx pgx.Tx, oid, carrier int64, tracking string, actual int64, key, actor string) (string, error) {
	var priorGroup int64
	var same bool
	e := tx.QueryRow(ctx, fmt.Sprintf(`SELECT coalesce(e.shipping_return_group_id,0),
 s.released_at IS NULL AND s.order_id=$2 AND s.carrier_id=$3 AND s.tracking_no=$4 AND e.actual_cents=$5
 FROM %[1]s.freight_actual_entries e JOIN %[1]s.freight_actual_shipments s ON s.id=e.shipment_id
 WHERE e.request_key=$1`, r.schema), key, oid, carrier, tracking, actual).Scan(&priorGroup, &same)
	if e == nil {
		if priorGroup > 0 {
			return "", fmt.Errorf("多票寄件须按原组合核对")
		}
		if !same {
			return "", fmt.Errorf("原运费凭证与本次订单或运单不一致，请核对")
		}
		return "已处理", nil
	}
	if e != pgx.ErrNoRows {
		return "", e
	}
	posting, e := r.prepareActualPosting(ctx, tx, oid, carrier, actual, actor)
	if e != nil {
		return "", e
	}
	e = r.recordActualCostTx(ctx, tx, posting, tracking, actual, key, posting.decision.TargetCents-posting.state.Current)
	return posting.decision.Reason, e
}

type actualPosting struct {
	orderID, customerID, carrierID int64
	groupID                        int64
	actor                          string
	state                          ReceivableState
	decision                       domain.ActualReceivableDecision
}

func (r *Repository) prepareActualPosting(ctx context.Context, tx pgx.Tx, oid, carrier, total int64, actor string) (actualPosting, error) {
	p := actualPosting{orderID: oid, carrierID: carrier, actor: actor}
	if err := r.lockOrderReceivable(ctx, tx, oid); err != nil {
		return p, err
	}
	var err error
	p.state, err = r.ReceivableState(ctx, tx, oid)
	if err != nil {
		return p, err
	}
	p.decision, err = p.state.confirmActual(total)
	if err != nil {
		return p, err
	}
	var grouped bool
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT customer_id,EXISTS(
		SELECT 1 FROM %[1]s.freight_actual_entries e JOIN %[1]s.freight_actual_shipments s ON s.id=e.shipment_id
		WHERE s.order_id=$1 AND s.released_at IS NULL AND e.shipping_return_group_id IS NOT NULL)
		FROM %[1]s.orders WHERE id=$1`, r.schema), oid).Scan(&p.customerID, &grouped)
	if err != nil {
		return p, err
	}
	if grouped {
		return p, fmt.Errorf("多票寄件须核对整组费用")
	}
	return p, nil
}

func (r *Repository) recordActualCostTx(ctx context.Context, tx pgx.Tx, p actualPosting, tracking string, actual int64, key string, delta int64) error {
	var sid, owner, customer, prevActual, prevBilled int64
	e := tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.freight_actual_shipments(carrier_id,tracking_no,order_id,customer_id)VALUES($1,$2,$3,$4) ON CONFLICT(carrier_id,tracking_no) WHERE released_at IS NULL DO UPDATE SET tracking_no=excluded.tracking_no RETURNING id,order_id,customer_id,actual_cents,billed_cents`, r.schema), p.carrierID, tracking, p.orderID, p.customerID).Scan(&sid, &owner, &customer, &prevActual, &prevBilled)
	if e != nil {
		return e
	}
	if owner != p.orderID || customer != p.customerID {
		return fmt.Errorf("运单已经关联其他订单")
	}
	if e = r.lockShipmentFees(ctx, tx, sid); e != nil {
		return e
	}

	var eid int64
	e = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.freight_actual_entries(shipment_id,request_key,actual_cents,target_cents,delta_cents,previous_actual_cents,previous_billed_cents,reason,created_by,shipping_return_group_id)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,NULLIF($10::bigint,0))RETURNING id`, r.schema), sid, key, actual, prevBilled+delta, delta, prevActual, prevBilled, p.decision.Reason, p.actor, p.groupID).Scan(&eid)
	if e != nil {
		return e
	}
	if delta != 0 {
		note := "寄件实际运费调整 · " + tracking
		if p.groupID != 0 {
			note = "多票寄件整单运费调整"
		}
		_, e = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.customer_fee_items(customer_id,source_type,source_id,fee_type,amount,note)VALUES($1,'freight_actual',$2,'shipping',$3,$4)`, r.schema), p.customerID, eid, float64(delta)/100, note)
		if e != nil {
			return e
		}
	}
	_, e = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.freight_actual_shipments SET actual_cents=$2,billed_cents=$3,revision=revision+1 WHERE id=$1`, r.schema), sid, actual, prevBilled+delta)
	if e != nil {
		return e
	}
	after := map[string]any{"actual_cents": actual, "target_cents": p.decision.TargetCents, "delta_cents": delta, "reason": p.decision.Reason, "request_key": key}
	if strings.HasPrefix(key, "manual:") {
		after["source"] = "manual"
		after["order_id"], after["customer_id"] = p.orderID, p.customerID
		after["carrier_id"], after["tracking_no"] = p.carrierID, tracking
		after["surcharge_cents"] = p.state.Surcharge
	}
	if p.groupID > 0 {
		after["shipping_return_group_id"] = p.groupID
	}
	return r.Audit(ctx, tx, p.actor, "freight_actual", eid, "confirm", p.state, after)
}

// Lock fee membership before its payment batches. NOWAIT prevents a deadlock
// with settlement creation (batch -> fees); retrying observes the committed payment.
func (r *Repository) lockOrderReceivable(ctx context.Context, tx pgx.Tx, oid int64) error {
	clause := fmt.Sprintf(`f.customer_id=(SELECT customer_id FROM %[1]s.orders WHERE id=$1) AND f.fee_type='shipping' AND ((f.source_type='order' AND f.source_id=$1) OR (f.source_type='freight_actual' AND f.source_id IN(SELECT e.id FROM %[1]s.freight_actual_entries e JOIN %[1]s.freight_actual_shipments a ON a.id=e.shipment_id WHERE a.order_id=$1 AND a.released_at IS NULL)))`, r.schema)
	queries := []string{
		fmt.Sprintf(`SELECT f.id FROM %s.customer_fee_items f WHERE %s ORDER BY f.id FOR UPDATE OF f`, r.schema, clause),
		fmt.Sprintf(`SELECT b.id FROM %[1]s.customer_settlement_batches b WHERE b.id IN(SELECT f.settlement_batch_id FROM %[1]s.customer_fee_items f WHERE %[2]s) ORDER BY b.id FOR UPDATE OF b NOWAIT`, r.schema, clause),
	}
	for _, query := range queries {
		rows, err := tx.Query(ctx, query, oid)
		if err != nil {
			return fmt.Errorf("收款或结算记录正在更新，请刷新重试: %w", err)
		}
		for rows.Next() {
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
