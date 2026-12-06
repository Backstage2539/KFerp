package customerportal

import (
	"context"
	"errors"
	"strings"
)

type ProcessingOrderSource struct {
	ID        int64  `json:"id"`
	RequestNo string `json:"request_no"`
}

type ProcessingOrderSourcesReader interface {
	ProcessingSourcesForOrder(context.Context, int64, int64) ([]ProcessingOrderSource, error)
}

func (s *Service) ProcessingSourcesForOrder(ctx context.Context, customerID, orderID int64) ([]ProcessingOrderSource, error) {
	repo, ok := s.repo.(ProcessingOrderSourcesReader)
	if !ok {
		return nil, errors.New("工单来源查询不可用")
	}
	if customerID <= 0 || orderID <= 0 {
		return nil, errors.New("客户或订单无效")
	}
	return repo.ProcessingSourcesForOrder(ctx, customerID, orderID)
}

type ProcessingRequestNumberReader interface {
	ProcessingRequestWithNumber(context.Context, int64, string) ([]ProcessingOrderSource, error)
}

func (s *Service) ProcessingRequestWithNumber(ctx context.Context, customerID int64, number string) ([]ProcessingOrderSource, error) {
	repo, ok := s.repo.(ProcessingRequestNumberReader)
	if !ok {
		return nil, errors.New("工单号查询不可用")
	}
	number = strings.TrimSpace(number)
	if customerID <= 0 || number == "" || len(number) > 120 {
		return nil, errors.New("客户或工单号无效")
	}
	return repo.ProcessingRequestWithNumber(ctx, customerID, number)
}

type ProcessingRequestPageReader interface {
	ListProcessingRequestPage(context.Context, int64, int, int) ([]ProcessingRequest, error)
}

func (s *Service) ListProcessingRequestPage(ctx context.Context, customerID int64, limit, offset int) ([]ProcessingRequest, error) {
	repo, ok := s.repo.(ProcessingRequestPageReader)
	if !ok {
		return nil, errors.New("工单分页查询不可用")
	}
	if customerID <= 0 || limit < 1 || limit > 201 || offset < 0 {
		return nil, errors.New("工单分页参数无效")
	}
	return repo.ListProcessingRequestPage(ctx, customerID, limit, offset)
}
