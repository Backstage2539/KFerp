package production

import (
	"context"
	"fmt"
	"strings"
)

type ProcessingOutputReconciliation struct {
	WorkOrderID    int64   `json:"work_order_id"`
	ConvertedQty   float64 `json:"converted_qty"`
	RepairedDemand bool    `json:"repaired_demand"`
}

func (s *Service) ReconcileProcessingOutput(ctx context.Context, id int64, operator string) (ProcessingOutputReconciliation, error) {
	repo, ok := s.repo.(interface {
		ReconcileProcessingOutput(context.Context, int64, string) (ProcessingOutputReconciliation, error)
	})
	if id <= 0 || strings.TrimSpace(operator) == "" || !ok {
		return ProcessingOutputReconciliation{}, fmt.Errorf("需要有效的客户工单和员工身份")
	}
	return repo.ReconcileProcessingOutput(ctx, id, operator)
}
