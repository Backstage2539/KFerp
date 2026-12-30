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
