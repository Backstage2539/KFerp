package customerportal

import "math"

// RoastInput only carries intent. Prices, output, options and material use are always resolved in the current transaction.
type RoastInput struct {
	PresetG  []int64       `json:"preset_g,omitempty"`
	CustomG  *int64        `json:"custom_g,omitempty"`
	InputG   int64         `json:"input_g"`
	Lines    []RoastChoice `json:"lines"`
	Revision string        `json:"revision"`
}
type RoastChoice struct {
	TypeID    int64 `json:"work_order_type_id"`
	Qty       int64 `json:"qty"`
	Fill      bool  `json:"fill"`
	BoxTypeID int64 `json:"box_type_id,omitempty"`
}
type RoastOption struct {
	TypeID       int64   `json:"work_order_type_id"`
	ProductID    int64   `json:"product_id"`
	BomSpecID    int64   `json:"bom_spec_id"`
	ProductName  string  `json:"product_name"`
	SpecName     string  `json:"spec_name"`
	Kind         string  `json:"kind"`
	WeightG      int64   `json:"weight_g"`
	ConsumptionG float64 `json:"consumption_g"`
	MinimumQty   int64   `json:"minimum_qty"`
	BagsPerBox   int64   `json:"bags_per_box"`
	ParentTypeID int64   `json:"parent_type_id"`
	MaximumQty   int64   `json:"maximum_qty"`
}
type RoastFillReview struct {
	MaxQty     int64  `json:"max_qty"`
	Qty        int64  `json:"qty"`
	BoxQty     int64  `json:"box_qty"`
	LooseQty   int64  `json:"loose_qty"`
	RemainingG int64  `json:"remaining_g"`
	ShortageG  int64  `json:"shortage_g"`
	Message    string `json:"message"`
}

type RoastLine struct {
	FillReview *RoastFillReview `json:"fill_review,omitempty"`
	RoastChoice
	UsedG          int64    `json:"used_g"`
	RemainingG     int64    `json:"remaining_g"`
	MaximumQty     int64    `json:"maximum_qty"`
	BoxQty         int64    `json:"box_qty"`
	LooseQty       int64    `json:"loose_qty"`
	Error          string   `json:"error,omitempty"`
	ActualQty      *float64 `json:"actual_qty,omitempty"`
	ActualLooseQty *float64 `json:"actual_loose_qty,omitempty"`
	ActualBoxQty   *float64 `json:"actual_box_qty,omitempty"`
}
type RoastPreview struct {
	PresetG          []int64       `json:"preset_g,omitempty"`
	CustomG          int64         `json:"custom_g,omitempty"`
	InputG           int64         `json:"input_g"`
	CapacityG        []int64       `json:"capacity_g"`
	OutputG          int64         `json:"output_g"`
	RemainingG       int64         `json:"remaining_g"`
	Revision         string        `json:"revision"`
	Options          []RoastOption `json:"options"`
	Lines            []RoastLine   `json:"lines"`
	Error            string        `json:"error,omitempty"`
	ActualOutputG    *int64        `json:"actual_output_g,omitempty"`
	ActualRemainingG *int64        `json:"actual_remaining_g,omitempty"`
}

// Use identical rounding for previews and reviews after the actual roast.
func RoastMax(g int64, cost float64) int64 {
	if cost <= 0 || g <= 0 {
		return 0
	}
	return int64(math.Floor((float64(g) + 1e-8) / cost))
}
func RoastCost(qty int64, cost float64) int64 { return int64(math.Ceil(float64(qty)*cost - 1e-8)) }

// WithRoastReviewVisibility strips internal production recommendations from customer responses.
// The original batch and its recorded production results remain unchanged.
func (r ProcessingRequest) WithRoastReviewVisibility(internal bool) ProcessingRequest {
	if internal || r.RoastBatch == nil {
		return r
	}
	for _, line := range r.RoastBatch.Lines {
		if line.FillReview == nil {
			continue
		}
		b := *r.RoastBatch
		b.Lines = append([]RoastLine(nil), b.Lines...)
		for i := range b.Lines {
			b.Lines[i].FillReview = nil
		}
		r.RoastBatch = &b
		break
	}
	return r
}
