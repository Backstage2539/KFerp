package customerportal

import (
	"context"
	"slices"
)

// setProcessingPriceTableHint is a navigation hint only. A missing hint must
// never invalidate a session or change which prices the customer can access.
func (s *Service) setProcessingPriceTableHint(ctx context.Context, current *CurrentContext) {
	if current.CurrentCustomerID <= 0 || current.AccountType == "employee" || !current.HasCapability(CapabilityProcessing) {
		return
	}
	direct := current.HasCapability(CapabilityDirectShip)
	// Me already populated the modes. A customer switch returns a fresh
	// repository context without the previous customer's modes.
	if direct && current.FulfillmentModes == nil {
		if reader, ok := s.repo.(interface {
			FulfillmentModes(context.Context, int64) ([]string, error)
		}); ok {
			modes, err := reader.FulfillmentModes(ctx, current.CurrentCustomerID)
			if err != nil {
				return
			}
			current.FulfillmentModes = modes
		}
	}
	var usages []string
	if current.HasCapability(CapabilityProductOrder) || (direct && slices.Contains(current.FulfillmentModes, "stock")) {
		usages = append(usages, CapabilityProductOrder)
	}
	if direct && slices.Contains(current.FulfillmentModes, "on_demand") {
		usages = append(usages, CapabilityDirectShip)
	}
	if len(usages) == 0 {
		current.HasBoundPriceTable = new(bool)
		return
	}
	if reader, ok := s.repo.(interface {
		HasBoundPriceTable(context.Context, int64, []string) (bool, error)
	}); ok {
		if bound, err := reader.HasBoundPriceTable(ctx, current.CurrentCustomerID, usages); err == nil {
			current.HasBoundPriceTable = &bound
		}
	}
}
