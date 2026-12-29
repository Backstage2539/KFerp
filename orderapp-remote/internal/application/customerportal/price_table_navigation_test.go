package customerportal

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
)

type navigationPriceRepo struct {
	*fulfillmentDependentCapabilitiesRepository
	lookups    int
	customerID int64
	usages     []string
	err        error
}

func (r *navigationPriceRepo) HasBoundPriceTable(_ context.Context, customerID int64, usages []string) (bool, error) {
	r.lookups++
	r.customerID, r.usages = customerID, usages
	return true, r.err
}

func TestProcessingPriceTableOnlyOnNavigation(t *testing.T) {
	for _, test := range []struct {
		name       string
		caps       []string
		modes      []string
		wantUsages []string
		lookupErr  error
		wantJSON   string
	}{
		{"ordinary customer", []string{"product_order"}, nil, nil, nil, ""},
		{"processing only", []string{"processing"}, nil, nil, nil, "false"},
		{"explicit ordering", []string{"processing", "product_order"}, nil, []string{"product_order"}, nil, "true"},
		{"stock implies ordering", []string{"processing", "direct_ship"}, []string{"stock"}, []string{"product_order"}, nil, "true"},
		{"on demand with direct shipping", []string{"processing", "direct_ship"}, []string{"on_demand"}, []string{"product_order", "direct_ship"}, nil, "true"},
		{"on demand without direct shipping", []string{"processing"}, []string{"on_demand"}, []string{"product_order"}, nil, "true"},
		{"lookup failure preserves session", []string{"processing", "product_order"}, nil, []string{"product_order"}, errors.New("unavailable"), ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			base := &fakeRepository{context: CurrentContext{CurrentCustomerID: 848}}
			for _, code := range test.caps {
				base.context.Capabilities = append(base.context.Capabilities, Capability{Code: code, Enabled: true})
			}
			repo := &navigationPriceRepo{
				fulfillmentDependentCapabilitiesRepository: &fulfillmentDependentCapabilitiesRepository{fakeRepository: base, modes: test.modes},
				err: test.lookupErr,
			}
			service := NewService(repo, nil)
			if _, err := service.Me(ctx, "session"); err != nil || repo.lookups != 0 {
				t.Fatalf("routine context should not query bindings: lookups=%d err=%v", repo.lookups, err)
			}
			current, err := service.MeWithWorkOrderHistory(ctx, "session")
			if err != nil || current.CurrentCustomerID != 848 {
				t.Fatalf("unexpected login state: %+v %v", current, err)
			}
			got, err := json.Marshal(current)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err = json.Unmarshal(got, &fields); err != nil {
				t.Fatal(err)
			}
			if value := string(fields["has_bound_price_table"]); value != test.wantJSON {
				t.Errorf("has_bound_price_table=%q want %q", value, test.wantJSON)
			}
			wantLookups := 0
			if len(test.wantUsages) > 0 {
				wantLookups = 1
				if repo.customerID != current.CurrentCustomerID {
					t.Errorf("checked customer %d, want %d", repo.customerID, current.CurrentCustomerID)
				}
			}
			if !slices.Equal(repo.usages, test.wantUsages) || repo.lookups != wantLookups {
				t.Errorf("lookups=%d customer=%d usages=%v want %v", repo.lookups, repo.customerID, repo.usages, test.wantUsages)
			}
		})
	}
}
