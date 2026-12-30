package customerfulfillment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

type MergeIssuedBillsCommand struct {
	CustomerID     int64   `json:"-"`
	Actor          string  `json:"-"`
	BillIDs        []int64 `json:"bill_ids"`
	MergeVersion   string  `json:"merge_version"`
	IdempotencyKey string  `json:"idempotency_key"`
}

type billMergeRepository interface {
	ReadIssuedBills(context.Context, int64, []int64) ([]BillingBill, error)
	MergeIssuedBills(context.Context, MergeIssuedBillsCommand) (BillingBill, error)
}

func validateMergeIDs(customer int64, ids []int64) error {
	if customer <= 0 || len(ids) < 2 || len(ids) > 50 {
		return fmt.Errorf("请勾选同一客户的 2 至 50 张履约账单")
	}
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			return fmt.Errorf("账单编号无效或重复，请重新选择")
		}
		seen[id] = true
	}
	return nil
}

func (s *Service) PreviewBillMerge(ctx context.Context, customer int64, ids []int64) (BillingBill, error) {
	if err := validateMergeIDs(customer, ids); err != nil {
		return BillingBill{}, err
	}
	repo, ok := s.repo.(billMergeRepository)
	if !ok {
		return BillingBill{}, fmt.Errorf("账单合并不可用")
	}
	rows, err := repo.ReadIssuedBills(ctx, customer, ids)
	if err != nil {
		return BillingBill{}, err
	}
	return BuildBillMerge(customer, ids, rows)
}

func (s *Service) MergeIssuedBills(ctx context.Context, cmd MergeIssuedBillsCommand) (BillingBill, error) {
	cmd.Actor = strings.TrimSpace(cmd.Actor)
	cmd.IdempotencyKey = strings.TrimSpace(cmd.IdempotencyKey)
	if err := validateMergeIDs(cmd.CustomerID, cmd.BillIDs); err != nil {
		return BillingBill{}, err
	}
	if cmd.Actor == "" || cmd.IdempotencyKey == "" || len(cmd.IdempotencyKey) > 128 || len(cmd.MergeVersion) != 64 {
		return BillingBill{}, fmt.Errorf("合并信息不完整，请重新预览")
	}
	repo, ok := s.repo.(billMergeRepository)
	if !ok {
		return BillingBill{}, fmt.Errorf("账单合并不可用")
	}
	return repo.MergeIssuedBills(ctx, cmd)
}

// BuildBillMerge never resolves prices again. A source line already contains its
// current due after adjustments and receipts. The version covers the full
// selection before presentation-only date sorting.
func BuildBillMerge(customer int64, ids []int64, rows []BillingBill) (BillingBill, error) {
	if err := validateMergeIDs(customer, ids); err != nil {
		return BillingBill{}, err
	}
	if len(rows) != len(ids) {
		return BillingBill{}, fmt.Errorf("所选账单已变化，请重新预览")
	}
	b := BillingBill{Status: "merge_preview", CustomerName: rows[0].CustomerName}
	b.CustomerID = customer
	seen := map[int64]bool{}
	for i, row := range rows {
		if row.CustomerID != customer || row.BatchID != ids[i] || row.Status != "confirmed" || row.MergedIntoID != 0 || row.DueAmountCents <= 0 || len(row.Lines) == 0 || row.SettlementNo == "" {
			return BillingBill{}, fmt.Errorf("仅可合并同一客户尚未收清的有效履约账单")
		}
		if row.TotalAmountCents < 0 || row.TotalAmountCents > 999999999999-b.TotalAmountCents {
			return BillingBill{}, fmt.Errorf("合并出账金额超出范围")
		}
		b.TotalAmountCents += row.TotalAmountCents
		if b.PeriodFrom == "" || row.PeriodFrom != "" && row.PeriodFrom < b.PeriodFrom {
			b.PeriodFrom = row.PeriodFrom
		}
		b.PeriodTo = max(b.PeriodTo, row.PeriodTo)
		var amount, due, received, adjusted int64
		for _, l := range row.Lines {
			if l.ID <= 0 || seen[l.ID] {
				return BillingBill{}, fmt.Errorf("账单费用明细缺失或重复，请核对")
			}
			seen[l.ID] = true
			amount += l.AmountCents
			due += l.DueCents
			received += l.ReceivedCents
			adjusted += l.AdjustmentCents
			l.SourceSettlementNo = row.SettlementNo
			b.Lines = append(b.Lines, l)
			if !slices.Contains(b.ChargeTypes, l.ChargeType) {
				b.ChargeTypes = append(b.ChargeTypes, l.ChargeType)
			}
		}
		if amount != row.TotalAmountCents || due != row.DueAmountCents || received != row.ReceivedCents || adjusted != row.AdjustmentCents {
			return BillingBill{}, fmt.Errorf("账单 %s 的金额与明细不一致，请先核对", row.SettlementNo)
		}
		b.ReceivableCents += row.ReceivableCents
		row.Lines, row.Receipts, row.MergedBills = nil, nil, nil
		row.PaymentReversible, row.PaymentAdditionalAllowed = false, false
		b.MergedBills = append(b.MergedBills, row)
	}
	totals := SummarizeIssuedBills(rows)
	b.ReceivedCents, b.DueAmountCents, b.AdjustmentCents = totals.ReceivedCents, totals.DueAmountCents, totals.AdjustmentCents
	b.FeeItems = len(b.Lines)
	data, err := json.Marshal(rows)
	if err != nil {
		return BillingBill{}, err
	}
	sum := sha256.Sum256(data)
	b.MergeVersion = hex.EncodeToString(sum[:])
	return b, nil
}

// CustomerCopy keeps the current bill and its charges, without the internal
// chain of superseded bill numbers.
func (b BillingBill) CustomerCopy() BillingBill {
	if len(b.MergedBills) > 0 {
		b.MergedBills = nil
		b.Lines = slices.Clone(b.Lines)
		for i := range b.Lines {
			b.Lines[i].SourceSettlementNo = ""
		}
	}
	return b
}
