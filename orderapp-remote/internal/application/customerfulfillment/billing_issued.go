package customerfulfillment

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

func ParseBillOrderSort(value string) (string, error) {
	switch order := strings.TrimSpace(value); order {
	case "", "asc", "desc":
		return order, nil
	default:
		return "", fmt.Errorf("订单日期排序仅支持 asc 或 desc")
	}
}

// Compare the dates frozen on issue. Undated historical records always follow dated ones.
func compareBillDates(a, b, order string) int {
	if a == "" || b == "" {
		return cmp.Compare(b, a)
	}
	if order == "desc" {
		return cmp.Compare(b, a)
	}
	return cmp.Compare(a, b)
}

// OrderedLines returns a display copy. Changing sort must not affect snapshots or payment allocation.
func (bill BillingBill) OrderedLines(order string) BillingBill {
	bill.Lines = slices.Clone(bill.Lines)
	slices.SortStableFunc(bill.Lines, func(a, b SettlementLineSummary) int {
		return compareBillDates(a.OccurredAt, b.OccurredAt, order)
	})
	return bill
}

// SortIssuedBills runs after filtering and before paging. The SQL order (issue time, then ID)
// breaks ties and remains the default for clients that did not request an order-date sort.
func SortIssuedBills(bills []BillingBill, order string) {
	if order == "" {
		return
	}
	latest := make(map[int64]string, len(bills))
	for _, bill := range bills {
		date := ""
		for _, line := range bill.Lines {
			date = max(date, line.OccurredAt)
		}
		if date == "" {
			date = bill.PeriodTo
		}
		latest[bill.BatchID] = date
	}
	slices.SortStableFunc(bills, func(a, b BillingBill) int {
		return compareBillDates(latest[a.BatchID], latest[b.BatchID], order)
	})
}

const BillingPortraitVersion = 2

func defaultBillingPlacement(page int) BillingPDFPlacement {
	return BillingPDFPlacement{LayoutVersion: BillingPortraitVersion, PageNumber: page, X: 452, Y: 18, Width: 108, Height: 108, Kind: "seal", Resizable: true, LockAspectRatio: true, MinWidth: 36, MinHeight: 36}
}

// Legacy coordinates referred to a landscape page. Reuse the selected pages, with the
// stamp in the space reserved on the new sheet. Reading never rewrites saved settings.
func ApplyBillingSealDefault(s BillingPDFSettings, hasSaved bool) BillingPDFSettings {
	s.LayoutVersion = BillingPortraitVersion
	if s.SealAssetID <= 0 {
		return s
	}
	if !hasSaved && len(s.Placements) == 0 {
		s.Placements = []BillingPDFPlacement{defaultBillingPlacement(1)}
		return s
	}
	s.Placements = slices.Clone(s.Placements)
	for i, p := range s.Placements {
		if p.LayoutVersion < BillingPortraitVersion {
			s.Placements[i] = defaultBillingPlacement(p.PageNumber)
			s.LayoutNotice = "原横版公章已移至竖版页眉，请核对后保存。"
		}
	}
	return s
}

// A more compact layout or a different order can reduce page count. If every
// selected page disappeared, the last remaining page carries the stamp once.
func (s BillingPDFSettings) ForBillPages(count int) BillingPDFSettings {
	if count < 1 || s.LayoutVersion != BillingPortraitVersion || !slices.ContainsFunc(s.Placements, func(p BillingPDFPlacement) bool { return p.PageNumber > count }) {
		return s
	}
	s.Placements = slices.DeleteFunc(slices.Clone(s.Placements), func(p BillingPDFPlacement) bool { return p.PageNumber > count })
	if len(s.Placements) == 0 {
		s.Placements = []BillingPDFPlacement{defaultBillingPlacement(count)}
		s.LayoutNotice = "原盖章页已超出账单页数，公章暂放在末页，请核对后保存。"
	} else {
		s.LayoutNotice += "已略过超出当前账单页数的盖章位置，请核对后保存。"
	}
	return s
}
