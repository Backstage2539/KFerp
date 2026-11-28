package sales

import (
	"context"
	"fmt"
)

type ProcessingParcelItem struct {
	OrderItemID int64 `json:"order_item_id"`
	Qty         int64 `json:"qty"`
}
type ProcessingParcelCommand struct {
	CustomerID, OrderID int64
	CarrierID           int64                  `json:"carrier_id"`
	TrackingNo          string                 `json:"tracking_no"`
	Items               []ProcessingParcelItem `json:"items"`
	Actor               string
}
type ProcessingParcelResult struct {
	ID         int64  `json:"id"`
	TrackingNo string `json:"tracking_no"`
	Complete   bool   `json:"complete"`
}
type ProcessingParcelOption struct {
	CarrierID int64  `json:"carrier_id"`
	ID        int64  `json:"order_item_id"`
	Name      string `json:"name"`
	Spec      string `json:"spec"`
	Unit      string `json:"unit"`
	Ordered   int64  `json:"ordered"`
	Shipped   int64  `json:"shipped"`
	Available int64  `json:"available"`
}
type ProcessingParcelService interface {
	ProcessingParcelOptions(context.Context, int64, int64) ([]ProcessingParcelOption, error)
	ShipProcessingParcel(context.Context, ProcessingParcelCommand) (ProcessingParcelResult, error)
}

func (s *Service) ProcessingParcelOptions(ctx context.Context, id, orderID int64) ([]ProcessingParcelOption, error) {
	r, ok := s.repo.(ProcessingParcelService)
	if !ok {
		return nil, fmt.Errorf("发货服务不可用")
	}
	return r.ProcessingParcelOptions(ctx, id, orderID)
}
func (s *Service) ShipProcessingParcel(ctx context.Context, c ProcessingParcelCommand) (ProcessingParcelResult, error) {
	r, ok := s.repo.(ProcessingParcelService)
	if !ok {
		return ProcessingParcelResult{}, fmt.Errorf("发货服务不可用")
	}
	return r.ShipProcessingParcel(ctx, c)
}
