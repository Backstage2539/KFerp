package customerportal

// ProcessingPricingConfigurationError describes a missing customer rate that
// an employee can correct without changing the customer's material selection.
type ProcessingPricingConfigurationError struct {
	Reason string
}

func (e ProcessingPricingConfigurationError) Error() string { return e.Reason }
