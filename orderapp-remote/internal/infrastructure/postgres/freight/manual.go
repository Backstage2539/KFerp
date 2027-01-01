package freight

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	sales "orderapp/internal/application/sales"
	domain "orderapp/internal/domain/freight"
)

// ManualFreightInput never takes the carrier, surcharge or customer charge
// from the client. Zero is an explicit cost, distinct from an empty field.
type ManualFreightInput struct {
	OrderID      int64  `json:"order_id"`
	CustomerID   int64  `json:"customer_id"`
	TrackingNo   string `json:"tracking_no"`
	ActualCents  *int64 `json:"actual_cents"`
	PreviewToken string `json:"preview_token"`
}

type ManualFreightResult struct {
	ImportRow
	CarrierName  string `json:"carrier_name"`
	PreviewToken string `json:"preview_token"`
}

func (r *Repository) ManualFreight(ctx context.Context, in ManualFreightInput, confirm bool, actor string) (ManualFreightResult, error) {
	var result ManualFreightResult
	in.TrackingNo = strings.TrimSpace(in.TrackingNo)
	tickets := sales.NormalizeTrackingNumbers(in.TrackingNo)
	if in.OrderID <= 0 || in.CustomerID <= 0 || len(in.TrackingNo) > 100 || len(tickets) != 1 || tickets[0] != in.TrackingNo {
		return result, fmt.Errorf("请核对订单、客户和单票快递单号")
	}
	if in.ActualCents == nil || *in.ActualCents < 0 || *in.ActualCents > domain.MaxCents {
		return result, fmt.Errorf("请填写有效的实际运费，金额不能为负")
	}
	if confirm && (len(in.PreviewToken) != 64 || strings.TrimSpace(actor) == "") {
		return result, fmt.Errorf("请先预览实际运费")
	}
	opts := pgx.TxOptions{}
	if !confirm {
		opts = pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	}
	tx, err := r.pool.BeginTx(ctx, opts)
	if err != nil {
		return result, err
	}
	defer tx.Rollback(ctx)
	suffix := ""
	if confirm {
		if err = LockOrderFreight(ctx, tx); err != nil {
			return result, err
		}
		suffix = " FOR UPDATE OF o FOR SHARE OF lc"
	}
	// Bind the preview to the order version and current waybill association.
	// Removing and reattaching the same number must invalidate the old form.
	var carrier, trackingID int64
	var version string
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT lc.id,lc.name,o.xmin::text,
  COALESCE((SELECT max(t.id) FROM %[1]s.order_shipping_trackings t WHERE t.order_id=o.id AND t.tracking_no=$3),0)
  FROM %[1]s.orders o
  JOIN %[1]s.ship_statuses ss ON ss.id=o.ship_status_id AND ss.name='已发货'
  JOIN %[1]s.logistics_companies lc ON lc.id=o.logistics_company_id AND lc.active
  WHERE o.id=$1 AND o.customer_id=$2 AND NOT COALESCE(o.is_void,false)
  AND trim(o.ship_tracking_no)=$3 AND COALESCE(to_jsonb(o)->>'delivery_mode','ship')='ship'
  AND COALESCE(trim(o.ship_method),'') NOT IN ('pickup','self_pickup','local_delivery')
  AND COALESCE(to_jsonb(o)->>'fulfillment_paused','false')='false'
  AND COALESCE(NULLIF(to_jsonb(o)->>'confirmation_status',''),
      CASE WHEN to_jsonb(o)->>'confirmation_required'='true' THEN 'pending' ELSE 'accepted' END)='accepted'
  AND NOT EXISTS (SELECT 1 FROM %[1]s.order_freight_snapshots f WHERE f.order_id=o.id AND f.customer_id<>o.customer_id)
  %[2]s`, r.schema, suffix), in.OrderID, in.CustomerID, in.TrackingNo).Scan(&carrier, &result.CarrierName, &version, &trackingID)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, fmt.Errorf("请核对客户、已发货订单、快递单号和启用的承运商，刷新后再试")
	}
	if err != nil {
		return result, err
	}
	row, err := r.resolveRow(ctx, tx, carrier, ImportRow{TrackingNo: in.TrackingNo, ActualCents: *in.ActualCents}, confirm)
	if err != nil {
		return result, err
	}
	if row.Error != "" {
		return result, errors.New(row.Error)
	}
	if row.OrderID != in.OrderID || row.CustomerID != in.CustomerID {
		return result, fmt.Errorf("运单与当前订单或客户不匹配")
	}
	result.ImportRow = row
	key := "manual:" + in.PreviewToken
	if confirm && row.Revision > 0 {
		// Only acknowledge a retry of the same successful confirmation. Another
		// import, revision, reversal or released shipment is not a matching retry.
		err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT e.id,e.delta_cents,e.target_cents,e.reason
   FROM %[1]s.freight_actual_entries e JOIN %[1]s.freight_actual_shipments s ON s.id=e.shipment_id
   WHERE e.request_key=$1 AND s.order_id=$2 AND s.customer_id=$3 AND s.carrier_id=$4
   AND s.tracking_no=$5 AND e.actual_cents=$6 AND s.released_at IS NULL AND s.revision=1`, r.schema),
			key, row.OrderID, row.CustomerID, carrier, row.TrackingNo, row.ActualCents).Scan(&result.EntryID, &result.DeltaCents, &result.TargetCents, &result.ConfirmationReason)
		if err == nil {
			result.PreviewToken = in.PreviewToken
			return result, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return result, err
		}
	}
	if err = r.EditableTx(ctx, tx, in.OrderID); err != nil {
		return result, err
	}
	if err = r.checkOriginalFreight(ctx, tx, in.OrderID, in.CustomerID); err != nil {
		return result, err
	}
	raw, err := json.Marshal([]any{carrier, version, trackingID, result})
	if err != nil {
		return result, err
	}
	result.PreviewToken = fmt.Sprintf("%x", sha256.Sum256(raw))
	if !confirm {
		if result.ConfirmationReason == "已按实际成本及附加费确认运费" {
			result.ConfirmationReason = "将按实际成本及附加费确认运费"
		}
		return result, nil
	}
	if result.PreviewToken != in.PreviewToken {
		return result, fmt.Errorf("订单或费用已变化，请重新预览")
	}
	if _, err = r.ConfirmActualCostTx(ctx, tx, row.OrderID, carrier, row.TrackingNo, row.ActualCents, key, actor); err != nil {
		return result, err
	}
	// Posting re-evaluates the receivable. Roll back if the result no longer
	// matches what the employee confirmed, including cost-only decisions.
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT id FROM %s.freight_actual_entries
  WHERE request_key=$1 AND delta_cents=$2 AND reason=$3`, r.schema), key, row.DeltaCents, row.ConfirmationReason).Scan(&result.EntryID)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, fmt.Errorf("运费应收已变化，请重新预览")
	}
	if err != nil {
		return result, err
	}
	return result, tx.Commit(ctx)
}

// A sale can have an issued shipping charge even before its first carrier
// statement. A goods-only bill does not prevent a later freight charge.
func (r *Repository) checkOriginalFreight(ctx context.Context, tx pgx.Tx, orderID, customerID int64) error {
	var issued, credited bool
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(
		SELECT 1 FROM %[1]s.customer_settlement_lines l
		JOIN %[1]s.customer_settlement_batches b ON b.id=l.settlement_batch_id AND b.customer_id=l.customer_id
		WHERE l.customer_id=$2 AND l.charge_type='shipping' AND l.reversed_at IS NULL
		AND b.status IN ('confirmed','paid','settled')
		AND ((l.source_type='order' AND l.source_id=$1) OR
		     (l.source_type='customer_fee_item' AND EXISTS (
		        SELECT 1 FROM %[1]s.customer_fee_items f WHERE f.id=l.source_id AND f.customer_id=l.customer_id
		        AND f.source_type IN ('order','direct_ship_order') AND f.source_id=$1 AND f.fee_type='shipping'
		     )))
	), EXISTS (
		SELECT 1 FROM %[1]s.orders o WHERE o.id=$1 AND o.customer_id=$2
		AND COALESCE((to_jsonb(o)->>'resolution_shipping_credit_cents')::bigint,0)>0
	) OR EXISTS (
		SELECT 1 FROM %[1]s.customer_fee_items f WHERE f.customer_id=$2 AND f.source_id=$1
		AND f.source_type IN ('order','direct_ship_order') AND f.fee_type='shipping'
		AND COALESCE((to_jsonb(f)->>'resolution_credit_cents')::bigint,0)>0
	)`, r.schema), orderID, customerID).Scan(&issued, &credited)
	if err != nil {
		return err
	}
	if issued {
		return fmt.Errorf("原订单运费已出账，请联系财务核对")
	}
	if credited {
		return fmt.Errorf("原订单运费已有冲减，请联系财务核对")
	}
	return nil
}
