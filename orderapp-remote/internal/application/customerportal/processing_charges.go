package customerportal

import "context"

// ProcessingCharges uses posted processing bill snapshots, including adjustments
// and reversals. All money fields are expressed in cents.
type ProcessingCharges struct {
	NetCents        int64                  `json:"net_cents"`
	ReceivedCents   int64                  `json:"received_cents"`
	DirectShipCents int64                  `json:"direct_ship_cents"`
	FreightCents    int64                  `json:"freight_cents"`
	Bills           []ProcessingChargeBill `json:"bills"`
}

type ProcessingChargeBill struct {
	ID          int64                  `json:"id"`
	Number      string                 `json:"number"`
	Status      string                 `json:"status"`
	AmountCents int64                  `json:"amount_cents"`
	Lines       []ProcessingChargeLine `json:"lines"`
}

type ProcessingChargeLine struct {
	WorkOrder       string   `json:"work_order"`
	TierMinQuantity *float64 `json:"tier_min_quantity,omitempty"`
	Service         string   `json:"service"`
	Quantity        float64  `json:"quantity"`
	Unit            string   `json:"unit"`
	UnitPrice       float64  `json:"unit_price"`
	AmountCents     int64    `json:"amount_cents"`
}

type ProcessingChargeReader interface {
	ProcessingCharges(context.Context, int64, string) (ProcessingCharges, error)
}

func (s *Service) ProcessingCharges(ctx context.Context, customerID int64, requestNo string) (ProcessingCharges, error) {
	r, ok := s.repo.(ProcessingChargeReader)
	if !ok || customerID <= 0 {
		return ProcessingCharges{}, ErrCustomerBillNotFound
	}
	return r.ProcessingCharges(ctx, customerID, requestNo)
}
