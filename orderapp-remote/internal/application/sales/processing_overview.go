package sales

import (
	"context"
	"fmt"
	"strings"
)

type ProcessingCustomerTotals struct {
	CustomerID   int64  `json:"customer_id"`
	CustomerName string `json:"customer_name"`
	PendingCents int64  `json:"pending_cents"`
	PendingCount int    `json:"pending_count"`
	ReviewCount  int    `json:"review_count"`
	UnpaidCents  int64  `json:"unpaid_cents"`
	UnpaidCount  int    `json:"unpaid_count"`
	PaidCents    int64  `json:"paid_cents"`
	PaidCount    int    `json:"paid_count"`
}

type ProcessingBillingPage[T any] struct {
	Rows  []T `json:"rows"`
	Total int `json:"total"`
	Page  int `json:"page"`
	Limit int `json:"limit"`
}

type processingBillingReader interface {
	ProcessingBillingOverview(context.Context, string, int, int) (ProcessingBillingPage[ProcessingCustomerTotals], error)
	ProcessingBillingRunsPage(context.Context, int64, int, int) (ProcessingBillingPage[ProcessingBillingRun], error)
}

func (s *Service) ProcessingBillingOverview(ctx context.Context, keyword string, page, limit int) (ProcessingBillingPage[ProcessingCustomerTotals], error) {
	repo, ok := s.repo.(processingBillingReader)
	if !ok {
		return ProcessingBillingPage[ProcessingCustomerTotals]{}, fmt.Errorf("加工账单概览不可用")
	}
	return repo.ProcessingBillingOverview(ctx, strings.TrimSpace(keyword), max(1, page), processingBillingPageLimit(limit))
}

func (s *Service) ProcessingBillingRunsPage(ctx context.Context, customerID int64, page, limit int) (ProcessingBillingPage[ProcessingBillingRun], error) {
	if customerID <= 0 {
		return ProcessingBillingPage[ProcessingBillingRun]{}, fmt.Errorf("customer_id required")
	}
	repo, ok := s.repo.(processingBillingReader)
	if !ok {
		return ProcessingBillingPage[ProcessingBillingRun]{}, fmt.Errorf("加工账单不可用")
	}
	return repo.ProcessingBillingRunsPage(ctx, customerID, max(1, page), processingBillingPageLimit(limit))
}

func processingBillingPageLimit(limit int) int {
	if limit < 1 {
		return 20
	}
	return min(limit, 200)
}
