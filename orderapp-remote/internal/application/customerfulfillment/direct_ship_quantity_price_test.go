package customerfulfillment

import (
	salesapp "orderapp/internal/application/sales"
	"testing"
)

func TestDirectShipFixedPriceHasNoQuantityGateAndRejectsAmbiguousTiers(t *testing.T) {
	item := MiniDirectShipItemCommand{ProductID: 91, BomSpecID: 801, SalesUnit: "袋", Qty: 1}
	fixed := salesapp.ProductTierOption{BomSpecID: 801, UnitPrice: 47, SalesUnit: "袋", MinQty: 0}
	products := []salesapp.ProductOption{{ID: 91, Tiers: []salesapp.ProductTierOption{fixed}}}
	for _, quantity := range []int64{1, 12, 10000} {
		item.Qty = quantity
		rows, total, err := priceMiniDirectShipItems([]MiniDirectShipItemCommand{item}, products, true)
		if err != nil || len(rows) != 1 || rows[0].UnitPrice != 47 || total != 47*float64(quantity) {
			t.Fatalf("quantity=%d rows=%+v total=%v error=%v", quantity, rows, total, err)
		}
	}
	item.Qty = 1
	for _, tiers := range [][]salesapp.ProductTierOption{
		{{BomSpecID: 801, UnitPrice: 47, SalesUnit: "袋", MinQty: 24}},
		{fixed, fixed},
		{{BomSpecID: 802, UnitPrice: 47, SalesUnit: "袋"}},
	} {
		products[0].Tiers = tiers
		if _, _, err := priceMiniDirectShipItems([]MiniDirectShipItemCommand{item}, products, true); err == nil {
			t.Fatalf("accepted invalid fixed prices %+v", tiers)
		}
	}
}

func TestDirectShipQuantityTierBoundaries(t *testing.T) {
	firstMax, secondMax := float64(23), float64(47)
	products := []salesapp.ProductOption{{ID: 91, Tiers: []salesapp.ProductTierOption{
		{BomSpecID: 801, MinQty: 1, MaxQty: &firstMax, UnitPrice: 61},
		{BomSpecID: 801, MinQty: 24, MaxQty: &secondMax, UnitPrice: 55},
		{BomSpecID: 801, MinQty: 48, UnitPrice: 51},
	}}}
	for _, tc := range []struct {
		qty   int64
		price float64
	}{{1, 61}, {23, 61}, {24, 55}, {47, 55}, {48, 51}, {100, 51}} {
		items := []MiniDirectShipItemCommand{{ProductID: 91, BomSpecID: 801, Qty: tc.qty}}
		priced, total, err := priceMiniDirectShipItems(items, products, true)
		if err != nil || priced[0].UnitPrice != tc.price || total != float64(tc.qty)*tc.price {
			t.Fatalf("qty %d: items %v total %v err %v", tc.qty, priced, total, err)
		}
	}
}
