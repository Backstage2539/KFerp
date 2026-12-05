package customerportal

import (
	"context"
	"errors"
)

var ErrProcessingStockRouteUnavailable = errors.New("该库存原料与所选加工规格不匹配，请刷新库存")

type ProcessingStockSource struct {
	SupplierRequestItemID int64  `json:"supplier_request_item_id,omitempty"`
	InventoryType         string `json:"inventory_type"`
	ItemID                int64  `json:"item_id"`
	ProductID             int64  `json:"product_id,omitempty"`
	BomSpecID             int64  `json:"bom_spec_id,omitempty"`
	BomVariantID          int64  `json:"bom_variant_id,omitempty"`
	SpecG                 int64  `json:"spec_g,omitempty"`
}

type ProcessingStockInputPreview struct {
	RequiredG  int64 `json:"required_g"`
	AvailableG int64 `json:"available_g"`
}

type ProcessingStockRoute struct {
	Action      string `json:"action"`
	ProductName string `json:"product_name"`
	ProcessingCatalogTarget
}

func (s *Service) ProcessingStockRoutesForCustomer(ctx context.Context, customerID int64, sources []ProcessingStockSource) (map[ProcessingStockSource][]ProcessingStockRoute, error) {
	repo, ok := s.repo.(interface {
		ProcessingStockRoutes(context.Context, int64, []ProcessingStockSource) (map[ProcessingStockSource][]ProcessingStockRoute, error)
	})
	if !ok || customerID <= 0 || len(sources) == 0 {
		return nil, nil
	}
	return repo.ProcessingStockRoutes(ctx, customerID, sources)
}
