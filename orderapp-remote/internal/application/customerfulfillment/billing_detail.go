package customerfulfillment

import (
	"fmt"
	"slices"
	"strings"
)

// BillingCargoItem describes the whole source order, not an individual parcel.
// Freight and service lines must not carry the order's sales prices or totals.
type BillingCargoItem struct {
	Name     string `json:"name"`
	Spec     string `json:"spec"`
	Quantity string `json:"quantity"`
	Unit     string `json:"unit"`
}

// BillingLineDetail explains one existing receivable; it never creates another charge.
type BillingLineDetail struct {
	FulfillmentMode       string             `json:"fulfillment_mode,omitempty"`
	ServiceFee            *BillingServiceFee `json:"service_fee,omitempty"`
	OrderID               int64              `json:"order_id,omitempty"`
	OrderNo               string             `json:"order_no,omitempty"`
	DeliveryMode          string             `json:"delivery_mode,omitempty"`
	ReceiverAddress       string             `json:"receiver_address,omitempty"`
	ReceiverAddressSource string             `json:"receiver_address_source,omitempty"`
	ChargeType            string             `json:"charge_type"`
	AmountCents           int64              `json:"amount_cents"`
	OtherFeeCents         int64              `json:"other_fee_cents,omitempty"`
	OtherFeeNote          string             `json:"other_fee_note,omitempty"`
	DiscountCents         int64              `json:"discount_cents,omitempty"`
	InformationSource     string             `json:"information_source"`
	Items                 []AccountOrderItem `json:"items,omitempty"`
	Cargo                 []BillingCargoItem `json:"cargo,omitempty"`
	CargoSource           string             `json:"cargo_source,omitempty"`
	Shipments             []AccountShipment  `json:"shipments,omitempty"`
}

// SetOrderAddress keeps address provenance separate from the customer-facing
// label. A purchase retained at the factory has no recipient, even when the
// legacy order stored an address. Later deliveries from that stock do.
func (d *BillingLineDetail) SetOrderAddress(mode, address, source string) {
	d.DeliveryMode = mode
	if mode == "customer_stock" {
		address = "留厂库存"
	}
	if strings.TrimSpace(address) != "" {
		d.ReceiverAddress = address
		d.ReceiverAddressSource = "订单当前收货地址"
		if source == "出账快照" {
			d.ReceiverAddressSource = "出账时订单收货地址"
		}
	}
}

// BuildBillingLineDetail only adds context to a selected bill line. In
// particular, a freight charge linked to a waybill cannot borrow other
// shipments from the same order.
func BuildBillingLineDetail(line SettlementLineSummary, order AccountOrder, fee AccountFee, shipments []AccountShipment, source string) BillingLineDetail {
	detail := BillingLineDetail{OrderID: order.ID, OrderNo: order.OrderNo, ChargeType: line.ChargeType, AmountCents: line.AmountCents, InformationSource: source}
	if order.ID > 0 {
		detail.SetOrderAddress(order.DeliveryMode, order.ReceiverAddress, source)
	}
	goods := line.ChargeType == "order_goods" || line.ChargeType == "product"
	if goods {
		if line.ChargeType == "order_goods" && order.OtherFeeCents > 0 {
			detail.OtherFeeCents = order.OtherFeeCents
			detail.OtherFeeNote = order.OtherFeeNote
		}
		detail.DiscountCents = order.DiscountCents
		detail.Items = append(detail.Items, order.Items...)
		if order.DeliveryMode == "customer_stock" {
			return detail
		}
	} else if line.ChargeType != "shipping" && line.ChargeType != "direct_ship_service" {
		return detail
	}
	feeTrackings := strings.Split(fee.TrackingNo, "\n")
	for _, shipment := range shipments {
		if shipment.OrderID != order.ID || order.ID == 0 {
			continue
		}
		if goods && strings.TrimSpace(shipment.ShippedAt) == "" {
			continue
		}
		if line.ChargeType == "shipping" && (shipment.TrackingNo == "" || !slices.Contains(feeTrackings, shipment.TrackingNo)) {
			continue
		}
		// Amounts belong to the bill line, not the possibly changed source.
		shipment.ShippingCents = 0
		detail.Shipments = append(detail.Shipments, shipment)
	}
	return detail
}

func billingTextValue(s string) string {
	if strings.TrimSpace(s) == "" {
		return "未记录"
	}
	return s
}

// BillingDetailText is shared by document renderers and contains no new charges.
func BillingDetailText(detail BillingLineDetail) []string {
	if detail.FulfillmentMode == "stock" {
		return append([]string{"收货地址：" + billingTextValue(detail.ReceiverAddress)}, BillingItemDetailText(detail)...)
	}
	lines := []string{fmt.Sprintf("订单：%s（%s）", billingTextValue(detail.OrderNo), billingTextValue(detail.InformationSource))}
	if detail.OrderID > 0 {
		lines = append(lines, fmt.Sprintf("收货地址：%s", billingTextValue(detail.ReceiverAddress)))
	}
	lines = append(lines, BillingItemDetailText(detail)...)
	for _, shipment := range detail.Shipments {
		lines = append(lines, fmt.Sprintf("发货时间：%s　运单号：%s　寄件重量：%s kg", billingTextValue(shipment.ShippedAt), billingTextValue(shipment.TrackingNo), billingTextValue(shipment.SettlementWeightKG)))
	}
	if (detail.ChargeType == "shipping" || detail.ChargeType == "direct_ship_service") && len(detail.Shipments) == 0 {
		lines = append(lines, "发货时间：未记录　运单号：未记录　寄件重量：未记录")
	}
	return lines
}

// BillingCargoText keeps the origin of a historical lookup separate from
// the source of the frozen fee, address and shipment details.
func BillingCargoText(detail BillingLineDetail) string {
	if detail.FulfillmentMode == "stock" && len(detail.Cargo) == 0 {
		// A converted sale may predate the separate cargo snapshot.
		detail.Cargo = make([]BillingCargoItem, 0, len(detail.Items))
		for _, item := range detail.Items {
			detail.Cargo = append(detail.Cargo, BillingCargoItem{Name: item.Name, Spec: item.Spec})
		}
	}
	parts := make([]string, 0, len(detail.Cargo))
	for _, item := range detail.Cargo {
		name, spec := billingTextValue(strings.TrimSpace(item.Name)), strings.TrimSpace(item.Spec)
		if spec != "" && !strings.Contains(name, spec) {
			name += " " + spec
		}
		if detail.FulfillmentMode == "stock" {
			parts = append(parts, name)
			continue
		}
		parts = append(parts, fmt.Sprintf("%s × %s%s", name, billingTextValue(item.Quantity), item.Unit))
	}
	text := strings.Join(parts, "、")
	if detail.FulfillmentMode != "stock" && text != "" && detail.CargoSource == "原单当前信息" {
		text += "（原单当前信息）"
	}
	return text
}

// BillingItemDetailText formats goods, discounts and additional fees without
// repeating the order and shipping fields placed separately in the table.
func BillingItemDetailText(detail BillingLineDetail) []string {
	if detail.FulfillmentMode == "stock" {
		return []string{"订单货物：" + billingTextValue(BillingCargoText(detail))}
	}
	var lines []string
	if cargo := BillingCargoText(detail); cargo != "" {
		lines = append(lines, "订单货物："+cargo)
	}
	for _, item := range detail.Items {
		lines = append(lines, fmt.Sprintf("商品：%s　规格：%s　数量：%s%s　单价：%s　金额：%s", billingTextValue(item.Name), billingTextValue(item.Spec), billingTextValue(item.Quantity), item.Unit, billingTextValue(item.UnitPrice), billingTextValue(item.LineTotal)))
	}
	if (detail.ChargeType == "order_goods" || detail.ChargeType == "product") && len(detail.Items) == 0 {
		lines = append(lines, "商品明细：未记录")
	}
	if len(detail.Items) > 0 {
		lines = append(lines, fmt.Sprintf("订单优惠：¥%.2f", float64(detail.DiscountCents)/100))
	}
	if detail.OtherFeeCents > 0 {
		lines = append(lines, orderOtherFeeText(detail.OtherFeeCents, detail.OtherFeeNote))
	}
	return lines
}
