package customerportal

import "errors"

func (r ProcessingRequest) WithFeeVisibility(visible bool) ProcessingRequest {
	if !visible {
		r.PricingQuote = nil
	}
	return r
}

func (p ProcessingRequestPreview) WithFeeVisibility(visible bool) ProcessingRequestPreview {
	if !visible {
		p.PricingQuote = nil
	}
	return p
}

func ProcessingResultError(err error, showFees bool) error {
	var shortage *ProcessingMaterialsUnavailableError
	if !showFees && errors.As(err, &shortage) {
		return &ProcessingMaterialsUnavailableError{Preview: shortage.Preview.WithFeeVisibility(false)}
	}
	return err
}
