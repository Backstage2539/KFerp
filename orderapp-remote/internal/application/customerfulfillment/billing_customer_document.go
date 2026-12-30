package customerfulfillment

// CustomerDocument projects the issued lines for customer-facing downloads.
// The ledger keeps both the original sale and its adjustment for reconciliation.
func (bill BillingBill) CustomerDocument() BillingBill {
	lines := make([]SettlementLineSummary, 0, len(bill.Lines))
	for _, l := range bill.Lines {
		if d := l.Detail; d != nil && d.FulfillmentMode == "stock" {
			if l.SourceType == "order" && l.SourceID > 0 && l.SourceID == d.OrderID && l.ChargeType == "order_goods" &&
				l.AmountCents > 0 && l.AdjustmentCents == l.AmountCents && l.ReceivableCents == 0 && l.DueCents == 0 &&
				l.IssuedReceivedCents == 0 && l.ReceivedCents == 0 && l.CashReceivedCents == 0 && l.SettledOutCents == 0 {
				bill.TotalAmountCents -= l.AmountCents
				bill.AdjustmentCents -= l.AdjustmentCents
				continue
			}
			// The internal service description can include package counts.
			l.Description = AccountFeeLabel(l.ChargeType)
			l.SourceNo = d.OrderNo
		}
		lines = append(lines, l)
	}
	bill.Lines = lines
	bill.FeeItems = len(lines)
	return bill
}
