package customerfulfillment

import (
	"testing"

	app "orderapp/internal/application/customerfulfillment"
)

func TestStockProcessingMixedGroupBeforePaging(t *testing.T) {
	work := func(no, status string, cents int64) app.BillingCharge {
		return app.BillingCharge{SourceNo: no, BillingSource: app.BillingSource{ChargeType: processingWorkCharge},
			ConfirmationStatus: status, Processing: &app.BillingProcessingDetail{}, DisplayAmountCents: cents}
	}
	shipping := app.BillingCharge{OrderID: 11, DueCents: 1250, BillingSource: app.BillingSource{ChargeType: "shipping"},
		ProcessingSources: []app.BillingProcessingSource{{}, {RequestNo: "PJ-A"}, {RequestNo: "PJ-A"}, {RequestNo: "PJ-B"}, {RequestNo: "PJ-B"}}}
	service := shipping
	service.ChargeType, service.DueCents = "direct_ship_service", 200
	rows := []app.BillingCharge{shipping, work("PJ-B", "pending_billing", 7000), service,
		work("PJ-A", "needs_review", 0), work("PJ-A", "pending_billing", 7900)}
	q := app.BillingQuery{GroupProcessing: true, GroupOrders: true, IncludeStockSources: true, Limit: 1}
	for i, want := range []struct {
		parent, status string
		fees, refs     int
	}{
		{"PJ-A", "pending_billing", 2, 0}, {"PJ-B", "pending_billing", 0, 1}, {"PJ-A", "needs_review", 0, 0},
	} {
		q.Page = i + 1
		p := filterBillingCharges(rows, q)
		if p.Total != 3 || p.OrderTotal != 1 || p.FeeTotal != 2 || p.SelectableTotal != 2 || p.ProcessingCents != 14900 || p.FulfillmentCents != 1450 {
			t.Fatalf("page %d: groups=%d orders=%d fees=%d selectable=%d processing=%d fulfillment=%d", q.Page, p.Total, p.OrderTotal, p.FeeTotal, p.SelectableTotal, p.ProcessingCents, p.FulfillmentCents)
		}
		parents, fees, refs := 0, 0, 0
		for _, l := range p.Rows {
			switch l.ChargeType {
			case processingWorkCharge:
				parents++
				if l.SourceNo != want.parent || l.ConfirmationStatus != want.status {
					t.Fatalf("page %d: wrong parent %s %s", q.Page, l.SourceNo, l.ConfirmationStatus)
				}
			case "stock_dispatch_reference":
				refs++
				if l.DueCents != 0 || l.OrderID != 11 || l.SourceID != 0 {
					t.Fatalf("reference carries a fee: %+v", l)
				}
			default:
				fees++
			}
		}
		if parents != 1 || fees != want.fees || refs != want.refs {
			t.Fatalf("page %d: parents=%d fees=%d refs=%d", q.Page, parents, fees, refs)
		}
	}
	q.FeeType, q.Page = processingWorkCharge, 1
	if p := filterBillingCharges(rows, q); p.Total != 3 || p.OrderTotal != 0 || p.FulfillmentCents != 0 || len(p.Rows) != 1 {
		t.Fatalf("processing only: %+v", p)
	}
	q.FeeType, q.GroupProcessing = "shipping", false
	if p := filterBillingCharges(rows, q); p.Total != 1 || len(p.Rows) != 1 || p.FulfillmentCents != 1250 {
		t.Fatalf("legacy order grouping: %+v", p)
	}
}
