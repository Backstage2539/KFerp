package productcreator

// RecipeSwitch identifies a reviewed edit to one product. Empty review tokens
// are suitable for a preview only.
type RecipeSwitch struct {
	ProductID      int64           `json:"product_id"`
	MaterialID     int64           `json:"material_id"`
	Mappings       map[int64]int64 `json:"mappings"`
	TrialOutputQty float64         `json:"trial_output_qty,omitempty"`
	ReviewToken    string          `json:"review_token"`
}
