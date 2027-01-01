package sales

import (
	"context"
	"fmt"
	d "orderapp/internal/domain/shippingreturn"
)

// ShippingReturnChoice pins a single reviewed row to its order and shipping cost.
// The repository checks the snapshot against the locked records before posting.
type ShippingReturnChoice struct {
	RowID       int64  `json:"row_id"`
	OrderID     int64  `json:"order_id"`
	Version     string `json:"version"`
	TrackingNo  string `json:"tracking_no"`
	ActualCents int64  `json:"actual_cents"`
}

type ShippingReturnOutcome struct {
	RowID   int64  `json:"row_id"`
	OrderID int64  `json:"order_id"`
	Success bool   `json:"success"`
	Error   string `json:"error"`
}

// ShippingReturnConflict is a business reason safe to display to the operator.
type ShippingReturnConflict string

const StaleShippingReturnBatch ShippingReturnConflict = "已有新的寄件列表，请刷新后核对本次回传。"

func (e ShippingReturnConflict) Error() string { return string(e) }

type ShippingReturnRepository interface {
	// ForShippingReturnCustomer returns a request-local view. Zero keeps the factory view.
	ForShippingReturnCustomer(int64) ShippingReturnRepository
	ConfirmShippingReturn(context.Context, string, int64, ShippingReturnChoice) (FillShipmentTrackingResult, error)
	ShippingReturnBatch(context.Context, int64) (d.Batch, error)
	RematchShippingReturn(context.Context, string, int64, []int64) (d.Batch, error)
	ShippingReturnTemplates(context.Context) ([]d.Template, error)
	SaveShippingReturnTemplates(context.Context, string, []d.Template) error
	ImportShippingReturn(context.Context, string, string, string, d.Template, []d.Row) (d.Batch, error)
	ShippingReturnCandidateSnapshot(context.Context, int64) (int64, []d.Row, error)
	SelectShippingReturns(context.Context, string, int64, []int64, string) (FillShipmentTrackingResult, error)
}

func (s *Service) ShippingReturns() (ShippingReturnRepository, error) {
	r, ok := s.repo.(ShippingReturnRepository)
	if !ok {
		return nil, fmt.Errorf("寄件回传服务不可用")
	}
	return r, nil
}
