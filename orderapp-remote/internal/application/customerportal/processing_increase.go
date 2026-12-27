package customerportal

import (
	"context"
	"fmt"
	"strings"
)

type ProcessingQuantityError string

func (e ProcessingQuantityError) Error() string { return string(e) }

type ProcessingIncreaseCommand struct {
	CustomerID     int64   `json:"-"`
	RequestID      int64   `json:"-"`
	Operator       string  `json:"-"`
	ItemID         int64   `json:"item_id"`
	ExpectedQty    float64 `json:"expected_qty"`
	Qty            float64 `json:"qty"`
	IdempotencyKey string  `json:"idempotency_key"`
}

func (s *Service) IncreaseProcessingRequest(ctx context.Context, token string, c ProcessingIncreaseCommand) (ProcessingRequest, error) {
	current, err := s.requireCustomerWrite(ctx, token, CapabilityProcessing)
	if err != nil {
		return ProcessingRequest{}, err
	}
	c.CustomerID = current.CurrentCustomerID
	c.Operator = current.CustomerActor(fmt.Sprintf("mini:%d", current.MiniUserID))
	row, err := s.IncreaseProcessingRequestForCustomer(ctx, c)
	visible := current.HasCapability(CapabilitySettlement)
	return row.WithFeeVisibility(visible), ProcessingResultError(err, visible)
}
func (s *Service) IncreaseProcessingRequestForCustomer(ctx context.Context, c ProcessingIncreaseCommand) (ProcessingRequest, error) {
	c.IdempotencyKey = strings.TrimSpace(c.IdempotencyKey)
	if c.CustomerID <= 0 || c.RequestID <= 0 || c.ItemID <= 0 || c.ExpectedQty <= 0 || c.Qty <= c.ExpectedQty || len(c.IdempotencyKey) == 0 || len(c.IdempotencyKey) > 160 {
		return ProcessingRequest{}, fmt.Errorf("请输入大于原数量的新数量并重新提交")
	}
	repo, ok := s.repo.(interface {
		IncreaseProcessingRequest(context.Context, ProcessingIncreaseCommand) (ProcessingRequest, error)
	})
	if !ok {
		return ProcessingRequest{}, fmt.Errorf("工单加量服务暂不可用")
	}
	return repo.IncreaseProcessingRequest(ctx, c)
}
