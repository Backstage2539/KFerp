package sales

import "context"

type ProcessingSpecOption struct {
	ProductID                 int64  `json:"product_id"`
	BomSpecID                 int64  `json:"bom_spec_id"`
	ProductName               string `json:"product_name"`
	SpecName                  string `json:"spec_name"`
	InventoryUnit             string `json:"inventory_unit"`
	SpecCode                  string `json:"spec_code"`
	OwnerCustomerID           int64  `json:"owner_customer_id"`
	OwnerCustomerName         string `json:"owner_customer_name"`
	ProcessingPriceTemplateID int64  `json:"processing_price_template_id"`
}

func (s *Service) ListProcessingSpecOptions(ctx context.Context) ([]ProcessingSpecOption, error) {
	r, ok := s.repo.(interface {
		ListProcessingSpecOptions(context.Context) ([]ProcessingSpecOption, error)
	})
	if !ok {
		return []ProcessingSpecOption{}, nil
	}
	return r.ListProcessingSpecOptions(ctx)
}
