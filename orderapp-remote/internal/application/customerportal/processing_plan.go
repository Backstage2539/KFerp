package customerportal

import (
	"context"
	"fmt"
)

func (s *Service) ProcessingPlanningCustomerID(ctx context.Context, requestID int64) (int64, error) {
	reader, ok := s.repo.(interface {
		ProcessingPlanningCustomerID(context.Context, int64) (int64, error)
	})
	if !ok {
		return 0, fmt.Errorf("加工订单查询不可用")
	}
	return reader.ProcessingPlanningCustomerID(ctx, requestID)
}

// ProcessingPlan is safe to show without settlement permission. Prices and
// frozen rule identities live exclusively in PricingQuote.
type ProcessingPlan struct {
	FixedBatch      bool                  `json:"fixed_batch,omitempty"`
	SnapshotQty     float64               `json:"snapshot_qty"`
	OutputOperation string                `json:"output_operation,omitempty"`
	Revision        string                `json:"revision"`
	Unit            string                `json:"unit"`
	TargetQty       float64               `json:"target_qty"`
	ReadyQty        float64               `json:"ready_qty"`
	PendingQty      float64               `json:"pending_qty"`
	ClosedQty       float64               `json:"closed_qty,omitempty"`
	Nodes           []ProcessingPlanNode  `json:"nodes"`
	Batches         []ProcessingPlanBatch `json:"batches"`
}

type ProcessingPlanNode struct {
	Depth     int     `json:"depth"`
	Name      string  `json:"name"`
	Unit      string  `json:"unit"`
	Required  float64 `json:"required"`
	Available float64 `json:"available"`
	Used      float64 `json:"used"`
	Produce   float64 `json:"produce"`
	Shortage  float64 `json:"shortage"`
	Operation string  `json:"operation"`
	OwnerType string  `json:"owner_type"`
}
type ProcessingPlanBatch struct {
	ActualQty float64 `json:"actual_qty"`
	ID        int64   `json:"id"`
	RequestNo string  `json:"request_no"`
	Qty       float64 `json:"qty"`
	Status    string  `json:"status"`
}
