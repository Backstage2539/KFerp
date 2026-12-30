package customerfulfillment

import "strings"

// BillingOrderGroup is a presentation of one customer's already ordered bill.
// Lines remain the sole source of amounts, receipts and waybill attribution.
type BillingOrderGroup struct {
	OrderID    int64
	OrderNo    string
	OccurredAt string
	Detail     *BillingLineDetail
	Lines      []SettlementLineSummary
	Totals     SettlementLineSummary
}

// BillingOrderGroups preserves first appearance of each order and relative fee
// order. A fee id, tracking number or unverified display label is not an order id.
func BillingOrderGroups(lines []SettlementLineSummary) []BillingOrderGroup {
	groups := make([]BillingOrderGroup, 0, len(lines))
	byOrder := make(map[int64]int)
	for _, l := range lines {
		var id int64
		var no string
		if l.Detail != nil {
			id = l.Detail.OrderID
			no = strings.TrimSpace(l.Detail.OrderNo)
		}
		if l.SourceType == "order" {
			if id == 0 {
				id = l.SourceID
			}
			if no == "" {
				no = strings.TrimSpace(l.SourceNo)
			}
		}
		index, exists := byOrder[id]
		if !exists {
			index = len(groups)
			if id > 0 {
				byOrder[id] = index
			}
			groups = append(groups, BillingOrderGroup{OrderID: id})
		}
		g := &groups[index]
		if g.OrderNo == "" {
			g.OrderNo = no
		}
		if g.OccurredAt == "" {
			g.OccurredAt = l.OccurredAt
		}
		g.Lines = append(g.Lines, l)
		g.Totals.ReceivableCents += l.ReceivableCents
		g.Totals.AmountCents += l.AmountCents
		g.Totals.IssuedReceivedCents += l.IssuedReceivedCents
		g.Totals.ReceivedCents += l.ReceivedCents
		g.Totals.DueCents += l.DueCents
		if l.Detail != nil {
			g.includeOrderDetail(*l.Detail)
		}
	}
	return groups
}

// Keep a single copy of goods per order. A carrier line only describes its own
// shipment, so shipment information stays on the lines. Historical fallbacks
// must not replace an address or cargo snapshot saved at issue time.
func (g *BillingOrderGroup) includeOrderDetail(src BillingLineDetail) {
	if g.Detail == nil {
		src.Shipments = nil
		g.Detail = &src
	}
	d := g.Detail
	d.OrderID, d.OrderNo = g.OrderID, g.OrderNo
	if src.ReceiverAddress != "" && (d.ReceiverAddress == "" || d.ReceiverAddressSource != "出账时订单收货地址" && src.ReceiverAddressSource == "出账时订单收货地址") {
		d.ReceiverAddress, d.ReceiverAddressSource, d.DeliveryMode = src.ReceiverAddress, src.ReceiverAddressSource, src.DeliveryMode
	}
	if len(src.Items) > 0 && (len(d.Items) == 0 || d.InformationSource == "原单当前信息" && src.InformationSource == "出账快照") {
		d.Items, d.DiscountCents = src.Items, src.DiscountCents
		d.ChargeType, d.InformationSource = src.ChargeType, src.InformationSource
	}
	if src.OtherFeeCents > 0 && d.OtherFeeCents == 0 {
		d.OtherFeeCents, d.OtherFeeNote = src.OtherFeeCents, src.OtherFeeNote
	}
	if len(d.Items) > 0 {
		d.Cargo, d.CargoSource = nil, ""
	} else if len(src.Cargo) > 0 && (len(d.Cargo) == 0 || d.CargoSource == "原单当前信息" && src.CargoSource != "原单当前信息") {
		d.Cargo, d.CargoSource = src.Cargo, src.CargoSource
	}
}

// ReferenceShipments returns order-level delivery evidence only. If a fee
// already describes the same parcel, keep it under that specific freight line.
func (g BillingOrderGroup) ReferenceShipments() []AccountShipment {
	type parcel struct{ number, sent, weight string }
	seen := make(map[parcel]bool)
	var out []AccountShipment
	for _, freight := range []bool{true, false} {
		for _, l := range g.Lines {
			if l.Detail == nil || (l.ChargeType == "shipping") != freight {
				continue
			}
			for _, s := range l.Detail.Shipments {
				key := parcel{s.TrackingNo, s.ShippedAt, s.SettlementWeightKG}
				if !seen[key] && !freight {
					out = append(out, s)
				}
				seen[key] = true
			}
		}
	}
	return out
}

// OtherSourceNumbers avoids printing a multiline waybill list again after
// the individual freight details, while retaining unmatched legacy numbers.
func (l SettlementLineSummary) OtherSourceNumbers(orderNo string) string {
	var remaining []string
	for _, part := range strings.Split(l.SourceNo, "\n") {
		no := strings.TrimSpace(part)
		if no == "" || no == orderNo {
			continue
		}
		found := false
		if l.Detail != nil {
			for _, ship := range l.Detail.Shipments {
				if ship.TrackingNo == no {
					found = true
					break
				}
			}
		}
		if !found {
			remaining = append(remaining, no)
		}
	}
	return strings.Join(remaining, "\n")
}
