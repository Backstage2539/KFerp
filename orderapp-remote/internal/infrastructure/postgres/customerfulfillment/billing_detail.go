package customerfulfillment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/customerfulfillment"
)

// A grouped adjustment belongs to the exact parcels whose costs were confirmed
// together. An older single-parcel entry still identifies its own shipment.
func freightSourceTrackingSQL(schema string) string {
	return fmt.Sprintf(`CASE WHEN fe.shipping_return_group_id IS NULL THEN coalesce(fs.tracking_no,'') ELSE coalesce((
		SELECT string_agg(s.tracking_no, E'\n' ORDER BY e.id)
		FROM %[1]s.freight_actual_entries e JOIN %[1]s.freight_actual_shipments s ON s.id=e.shipment_id
		WHERE e.shipping_return_group_id=fe.shipping_return_group_id
		  AND s.order_id=fs.order_id AND s.customer_id=fs.customer_id
	),'') END`, schema)
}

const splitShipmentTrackingSQL = `LEFT JOIN LATERAL regexp_split_to_table(trim(so.tracking_no),'[[:space:],;，；、]+') WITH ORDINALITY parcel(no,position) ON true`

const billingFulfillmentModeSQL = `CASE WHEN to_jsonb(o)->>'portal_service_code'='direct_ship' THEN coalesce(to_jsonb(o)->>'fulfillment_mode','') ELSE '' END`

const billingDeliveryModeSQL = `coalesce(nullif(to_jsonb(o)->>'delivery_mode',''),'ship')`

// Select only non-monetary fields from the customer-scoped order o. An order
// can have multiple parcels, with no reliable allocation of items to parcels.
func billingCargoSQL(schema string) string {
	return fmt.Sprintf(`(SELECT jsonb_agg(jsonb_build_object(
        'name',i.item_name,'spec',i.spec,'quantity',trim_scale(i.qty::numeric)::text,'unit',i.unit
        ) ORDER BY i.id) FROM %s.order_items i WHERE i.order_id=o.id AND i.qty>0)`, schema)
}

func billingCargoCharge(kind string) bool {
	return kind == "shipping" || kind == "direct_ship_service"
}

// billingLineDetail reads only sources belonging to the bill's customer.
// It is used within the issuing transaction and, for older bills, read-only.
func (r *Repository) billingLineDetail(ctx context.Context, q billingReader, customerID int64, line app.SettlementLineSummary, source string) (*app.BillingLineDetail, error) {
	orderID := int64(0)
	fee := app.AccountFee{}
	if line.SourceType == "order" {
		orderID = line.SourceID
	} else if line.SourceType == "customer_fee_item" {
		var feeSource string
		var feeSourceID int64
		err := q.QueryRow(ctx, fmt.Sprintf(`SELECT coalesce(source_type,''),coalesce(source_id,0) FROM %s.customer_fee_items WHERE id=$1 AND customer_id=$2`, r.schema), line.SourceID, customerID).Scan(&feeSource, &feeSourceID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if feeSource == "order" || feeSource == "direct_ship_order" {
			orderID = feeSourceID
		}
		if feeSource == "freight_actual" && relationExists(ctx, q, r.schema+".freight_actual_entries") && relationExists(ctx, q, r.schema+".freight_actual_shipments") {
			err = q.QueryRow(ctx, fmt.Sprintf(`SELECT fs.order_id,%[2]s FROM %[1]s.freight_actual_entries fe JOIN %[1]s.freight_actual_shipments fs ON fs.id=fe.shipment_id WHERE fe.id=$1 AND fs.customer_id=$2`, r.schema, freightSourceTrackingSQL(r.schema)), feeSourceID, customerID).Scan(&orderID, &fee.TrackingNo)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return nil, err
			}
		}
	}
	order := app.AccountOrder{}
	var fulfillmentMode string
	var cargo []app.BillingCargoItem
	if orderID > 0 {
		cargoSQL := "NULL::jsonb"
		if billingCargoCharge(line.ChargeType) {
			cargoSQL = billingCargoSQL(r.schema)
		}
		err := q.QueryRow(ctx, fmt.Sprintf(`SELECT id,coalesce(order_no,''),round(coalesce(discount_amount,0)*100)::bigint,
			coalesce(receiver_address,''),%s,%s,round(coalesce((to_jsonb(o)->>'other_fee')::numeric,0)*100)::bigint,coalesce(to_jsonb(o)->>'other_fee_note',''),%s
			FROM %s.orders o WHERE id=$1 AND customer_id=$2`, billingDeliveryModeSQL, billingFulfillmentModeSQL, cargoSQL, r.schema), orderID, customerID).
			Scan(&order.ID, &order.OrderNo, &order.DiscountCents, &order.ReceiverAddress, &order.DeliveryMode, &fulfillmentMode, &order.OtherFeeCents, &order.OtherFeeNote, &cargo)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	if order.ID == 0 && line.ChargeType != "order_goods" && line.ChargeType != "product" && !billingCargoCharge(line.ChargeType) {
		return nil, nil
	}
	goods := line.ChargeType == "order_goods" || line.ChargeType == "product"
	if order.ID > 0 && goods {
		rows, err := q.Query(ctx, fmt.Sprintf(`SELECT coalesce(item_name,''),coalesce(spec,''),coalesce(qty,0)::text,coalesce(unit,''),coalesce(unit_price,0)::text,coalesce(line_total,0)::text FROM %s.order_items WHERE order_id=$1 AND qty>0 ORDER BY id`, r.schema), order.ID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var i app.AccountOrderItem
			if err = rows.Scan(&i.Name, &i.Spec, &i.Quantity, &i.Unit, &i.UnitPrice, &i.LineTotal); err != nil {
				break
			}
			order.Items = append(order.Items, i)
		}
		if err == nil {
			err = rows.Err()
		}
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	shipments := []app.AccountShipment{}
	loadShipments := order.ID > 0 && (billingCargoCharge(line.ChargeType) || (goods && order.DeliveryMode != "customer_stock"))
	hasReturns := loadShipments && relationExists(ctx, q, r.schema+".shipping_return_rows")
	if loadShipments && relationExists(ctx, q, r.schema+".order_shipment_orders") {
		join, fields := "", "''::text,''::text"
		if hasReturns {
			join = fmt.Sprintf(`LEFT JOIN LATERAL (SELECT payload FROM %s.shipping_return_rows sr WHERE sr.status='applied' AND sr.selected_order_id=so.order_id AND sr.payload->>'tracking_no'=parcel.no ORDER BY sr.id DESC LIMIT 1) sr ON true`, r.schema)
			fields = `coalesce(sr.payload->>'pickup_time',''),coalesce(sr.payload->>'settlement_weight_kg','')`
		}
		rows, err := q.Query(ctx, fmt.Sprintf(`SELECT coalesce(parcel.no,''),coalesce(to_char(so.shipped_at AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),''),%[3]s FROM %[1]s.order_shipment_orders so %[4]s %[2]s WHERE so.order_id=$1 ORDER BY so.id,parcel.position`, r.schema, join, fields, splitShipmentTrackingSQL), order.ID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var s app.AccountShipment
			var pickup string
			if err = rows.Scan(&s.TrackingNo, &s.ShippedAt, &pickup, &s.SettlementWeightKG); err != nil {
				break
			}
			s.OrderID = order.ID
			s.OrderNo = order.OrderNo
			s.Source = "ERP发货记录"
			if pickup != "" {
				s.ShippedAt = pickup
				s.PickupAt = pickup
				s.Source = "快递揽件记录"
			}
			shipments = append(shipments, s)
		}
		if err == nil {
			err = rows.Err()
		}
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	if hasReturns {
		rows, err := q.Query(ctx, fmt.Sprintf(`SELECT coalesce(payload->>'tracking_no',''),coalesce(payload->>'pickup_time',''),coalesce(payload->>'settlement_weight_kg','') FROM %s.shipping_return_rows WHERE status='applied' AND selected_order_id=$1 ORDER BY id DESC`, r.schema), order.ID)
		if err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		for rows.Next() {
			var tracking, pickup, weight string
			if err = rows.Scan(&tracking, &pickup, &weight); err != nil {
				break
			}
			if tracking == "" || seen[tracking] {
				continue
			}
			seen[tracking] = true
			found := false
			for i := range shipments {
				if shipments[i].TrackingNo != tracking {
					continue
				}
				found = true
				shipments[i].SettlementWeightKG = weight
				if pickup != "" {
					shipments[i].ShippedAt, shipments[i].PickupAt, shipments[i].Source = pickup, pickup, "快递揽件记录"
				}
				break
			}
			if !found {
				shipments = append(shipments, app.AccountShipment{OrderID: order.ID, OrderNo: order.OrderNo, TrackingNo: tracking, ShippedAt: pickup, PickupAt: pickup, SettlementWeightKG: weight, Source: "快递回传记录"})
			}
		}
		if err == nil {
			err = rows.Err()
		}
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	for _, tracking := range strings.Fields(fee.TrackingNo) {
		found := false
		for _, s := range shipments {
			if s.TrackingNo == tracking {
				found = true
				break
			}
		}
		if !found {
			shipments = append(shipments, app.AccountShipment{OrderID: order.ID, OrderNo: order.OrderNo, TrackingNo: tracking, Source: "快递费用记录"})
		}
	}
	detail := app.BuildBillingLineDetail(line, order, fee, shipments, source)
	detail.FulfillmentMode = fulfillmentMode
	if order.ID > 0 && billingCargoCharge(line.ChargeType) {
		// A deliberately empty snapshot must not pick up future order changes.
		detail.Cargo, detail.CargoSource = cargo, source
	}
	return &detail, nil
}

func (r *Repository) hydrateBillingLineDetails(ctx context.Context, q billingReader, customerID int64, lines []app.SettlementLineSummary) error {
	for i := range lines {
		var raw []byte
		if err := q.QueryRow(ctx, fmt.Sprintf(`SELECT detail_snapshot FROM %s.customer_settlement_lines WHERE id=$1 AND customer_id=$2`, r.schema), lines[i].ID, customerID).Scan(&raw); err != nil {
			return err
		}
		if len(raw) > 0 && string(raw) != "null" {
			var d app.BillingLineDetail
			if err := json.Unmarshal(raw, &d); err != nil {
				return err
			}
			if err := r.resolveLegacyBillingAddress(ctx, q, customerID, lines[i], &d); err != nil {
				return err
			}
			if err := r.fillMissingSnapshotWeights(ctx, q, customerID, &d); err != nil {
				return err
			}
			lines[i].Detail = &d
			continue
		}
		detail, err := r.billingLineDetail(ctx, q, customerID, lines[i], "原单当前信息")
		if err != nil {
			return err
		}
		// The original order charge breakdown is unknown for a pre-snapshot bill.
		if detail != nil {
			detail.OtherFeeCents = 0
			detail.OtherFeeNote = ""
		}
		lines[i].Detail = detail
	}
	return r.fillLegacyBillingDetails(ctx, q, customerID, lines)
}

// Older snapshots may lack the dispatch mode or cargo. Recheck the original fee -> order link
// and the snapshot's order identity in one query for the entire bill.
func (r *Repository) fillLegacyBillingDetails(ctx context.Context, q billingReader, customerID int64, lines []app.SettlementLineSummary) error {
	var ids []int64
	missing := make(map[int64]*app.BillingLineDetail)
	for _, line := range lines {
		d := line.Detail
		if d == nil || d.OrderID <= 0 || d.DeliveryMode == "customer_stock" {
			continue
		}
		missingCargo := d.CargoSource == "" && len(d.Cargo) == 0 && billingCargoCharge(line.ChargeType)
		if !missingCargo && d.FulfillmentMode != "" {
			continue
		}
		ids = append(ids, line.ID)
		missing[line.ID] = d
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := q.Query(ctx, fmt.Sprintf(`WITH fees AS (%[2]s)
        SELECT l.id,o.id,coalesce(o.order_no,''),%[4]s,
           CASE WHEN l.charge_type IN ('shipping','direct_ship_service') AND coalesce(l.detail_snapshot->>'cargo_source','')='' THEN %[3]s END
        FROM %[1]s.customer_settlement_lines l
        LEFT JOIN fees f ON l.source_type='customer_fee_item' AND l.source_id=f.id AND l.charge_type=f.fee_type
        JOIN %[1]s.orders o ON o.customer_id=l.customer_id AND o.id=CASE WHEN l.source_type='order' THEN l.source_id ELSE f.billing_order_id END
        WHERE l.customer_id=$1 AND l.id=ANY($2)`, r.schema, r.billingFeeSourcesSQL(ctx, q), billingCargoSQL(r.schema), billingFulfillmentModeSQL), customerID, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var lineID, orderID int64
		var orderNo, mode string
		var cargo []app.BillingCargoItem
		if err := rows.Scan(&lineID, &orderID, &orderNo, &mode, &cargo); err != nil {
			return err
		}
		d := missing[lineID]
		if d == nil || d.OrderID != orderID || d.OrderNo != "" && d.OrderNo != orderNo {
			continue
		}
		if d.FulfillmentMode == "" {
			d.FulfillmentMode = mode
		}
		if d.CargoSource == "" && len(d.Cargo) == 0 && len(cargo) > 0 {
			d.Cargo, d.CargoSource = cargo, "原单当前信息"
		}
	}
	return rows.Err()
}

// Older snapshots lack delivery_mode and may include a retained warehouse's
// address. Only the original customer and order may supply this missing mode.
// New snapshots already capture both fields and need no current-order lookup.
func (r *Repository) resolveLegacyBillingAddress(ctx context.Context, q billingReader, customerID int64, line app.SettlementLineSummary, d *app.BillingLineDetail) error {
	if d.OrderID <= 0 || d.DeliveryMode != "" {
		return nil
	}
	matched := line.SourceType == "order" && line.SourceID == d.OrderID
	if line.SourceType == "customer_fee_item" {
		var sourceType string
		var sourceID int64
		err := q.QueryRow(ctx, fmt.Sprintf(`SELECT coalesce(source_type,''),coalesce(source_id,0) FROM %s.customer_fee_items WHERE id=$1 AND customer_id=$2`, r.schema), line.SourceID, customerID).Scan(&sourceType, &sourceID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		matched = (sourceType == "order" || sourceType == "direct_ship_order") && sourceID == d.OrderID
		if sourceType == "freight_actual" && relationExists(ctx, q, r.schema+".freight_actual_entries") && relationExists(ctx, q, r.schema+".freight_actual_shipments") {
			err = q.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %[1]s.freight_actual_entries e JOIN %[1]s.freight_actual_shipments s ON s.id=e.shipment_id WHERE e.id=$1 AND s.customer_id=$2 AND s.order_id=$3)`, r.schema), sourceID, customerID, d.OrderID).Scan(&matched)
			if err != nil {
				return err
			}
		}
	}
	if !matched {
		return nil
	}
	var address, mode string
	err := q.QueryRow(ctx, fmt.Sprintf(`SELECT coalesce(receiver_address,''),%s FROM %s.orders o WHERE id=$1 AND customer_id=$2`, billingDeliveryModeSQL, r.schema), d.OrderID, customerID).Scan(&address, &mode)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if mode == "customer_stock" || strings.TrimSpace(d.ReceiverAddress) == "" {
		d.SetOrderAddress(mode, address, "原单当前信息")
	} else {
		d.DeliveryMode = mode
	}
	return nil
}

// Only enrich missing shipment metadata in the read model; the issued bill's
// snapshot, amounts, and existing values remain untouched. An order/waybill
// pair with multiple applied return rows is ambiguous and cannot be inferred.
func (r *Repository) fillMissingSnapshotWeights(ctx context.Context, q billingReader, customerID int64, d *app.BillingLineDetail) error {
	if d.OrderID <= 0 || len(d.Shipments) == 0 || !relationExists(ctx, q, r.schema+".shipping_return_rows") {
		return nil
	}
	for i := range d.Shipments {
		s := &d.Shipments[i]
		tracking := strings.TrimSpace(s.TrackingNo)
		if strings.TrimSpace(s.SettlementWeightKG) != "" || tracking == "" || (s.OrderID > 0 && s.OrderID != d.OrderID) {
			continue
		}
		var weight string
		err := q.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(MAX(NULLIF(btrim(sr.payload->>'settlement_weight_kg'),'')),'')
FROM %[1]s.shipping_return_rows sr JOIN %[1]s.orders o ON o.id=sr.selected_order_id
WHERE sr.status='applied' AND sr.selected_order_id=$1 AND sr.payload->>'tracking_no'=$2 AND o.customer_id=$3
HAVING COUNT(*)=1`, r.schema), d.OrderID, tracking, customerID).Scan(&weight)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		s.SettlementWeightKG = weight
	}
	return nil
}
