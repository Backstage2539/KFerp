package customerfulfillment

import (
	"context"
	"slices"
	"testing"
)

func TestBillMergePreviewPreservesLiveBalancesAndOrigins(t *testing.T) {
	var rows []BillingBill
	for i, cents := range []int64{17610, 223610, 103200} {
		id := int64(i + 1)
		b := BillingBill{Status: "confirmed", CustomerName: "甲"}
		b.CustomerID, b.BatchID, b.SettlementNo = 74, id, []string{"A", "B", "C"}[i]
		b.PeriodFrom, b.PeriodTo = []string{"2026-12-14", "2026-11-12", "2026-12-14"}[i], "2026-12-31"
		b.TotalAmountCents, b.DueAmountCents = cents, cents
		if i == 1 {
			b.AdjustmentCents = 103200
			b.DueAmountCents -= 103200
		}
		b.Lines = []SettlementLineSummary{{ID: id, AmountCents: cents, AdjustmentCents: b.AdjustmentCents, DueCents: b.DueAmountCents, SourceID: id, Detail: &BillingLineDetail{OrderID: 10}}}
		rows = append(rows, b)
	}
	b, err := BuildBillMerge(74, []int64{1, 2, 3}, rows)
	if err != nil || b.TotalAmountCents != 344420 || b.AdjustmentCents != 103200 || b.DueAmountCents != 241220 || b.ReceivedCents != 0 || b.Status != "merge_preview" || b.BatchID != 0 || b.PeriodFrom != "2026-11-12" || len(b.MergedBills) != 3 || len(b.Lines) != 3 || b.MergeVersion == "" {
		t.Fatalf("%+v %v", b, err)
	}
	if b.Lines[1].SourceSettlementNo != "B" || len(b.MergedBills[1].Lines) != 0 || rows[1].Lines[0].SourceSettlementNo != "" || len(BillingOrderGroups(b.Lines)) != 1 {
		t.Fatal("source or lines changed")
	}
	rows[0].ReceivedCents = 100
	rows[0].DueAmountCents -= 100
	rows[0].Lines[0].ReceivedCents = 100
	rows[0].Lines[0].DueCents -= 100
	b2, err := BuildBillMerge(74, []int64{1, 2, 3}, rows)
	if err != nil || b2.MergeVersion == b.MergeVersion || b2.ReceivedCents != 100 || b2.DueAmountCents != 241120 {
		t.Fatalf("stale preview %v", err)
	}
	for _, change := range []func(*BillingBill){
		func(b *BillingBill) { b.CustomerID = 75 }, func(b *BillingBill) { b.Status = "merged" }, func(b *BillingBill) { b.Status = "paid" }, func(b *BillingBill) { b.BatchID = 1 }, func(b *BillingBill) { b.DueAmountCents = 0 }, func(b *BillingBill) { b.TotalAmountCents++ }, func(b *BillingBill) { b.Lines = nil },
	} {
		bad := slices.Clone(rows)
		change(&bad[1])
		if _, err := BuildBillMerge(74, []int64{1, 2, 3}, bad); err == nil {
			t.Errorf("accepted inconsistent selection %+v", bad[1])
		}
	}
}
func TestMergeIssuedBillsInvalidSelection(t *testing.T) {
	svc := NewService(nil)
	for _, ids := range [][]int64{nil, {1}, {1, 1}, {-1, 1}, make([]int64, 51)} {
		if _, err := svc.PreviewBillMerge(context.Background(), 74, ids); err == nil {
			t.Fatal("accepted bad ids")
		}
		if _, err := svc.MergeIssuedBills(context.Background(), MergeIssuedBillsCommand{CustomerID: 74, BillIDs: ids}); err == nil {
			t.Fatal("accepted invalid merge")
		}
	}
}
