package customerfulfillment

import (
	"context"
	salesapp "orderapp/internal/application/sales"
	"strings"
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

func TestDirectShipPriceExplainsUnavailableQuantityAndSpec(t *testing.T) {
	max := float64(23)
	tiers := []salesapp.ProductTierOption{
		{BomSpecID: 801, BomVariantID: 902, SalesUnit: "袋", MinQty: 2, MaxQty: &max, UnitPrice: 55},
		{BomSpecID: 801, BomVariantID: 902, SalesUnit: "袋", MinQty: 48, UnitPrice: 46},
		{BomSpecID: 802, BomVariantID: 903, SalesUnit: "袋", MinQty: 1, UnitPrice: 13},
	}
	for _, tc := range []struct {
		qty, spec int64
		unit      string
		want      []string
	}{
		{1, 801, "袋", []string{"1袋", "2–23袋", "48袋及以上", "调整数量"}},
		{24, 801, "袋", []string{"24袋", "2–23袋", "48袋及以上", "调整数量"}},
		{1, 803, "袋", []string{"规格", "重新选择"}},
		{1, 801, "盒", []string{"单位", "盒", "重新选择"}},
	} {
		cmd := MiniDirectShipItemCommand{ProductID: 91, ProductName: "测试商品 454g袋装", BomSpecID: tc.spec, BomVariantID: 902, SalesUnit: tc.unit, Qty: tc.qty}
		_, _, err := priceMiniDirectShipItems([]MiniDirectShipItemCommand{cmd}, []salesapp.ProductOption{{ID: 91, Tiers: tiers}}, true)
		for _, fragment := range append(tc.want, "454g袋装", "价格表") {
			if err == nil || !strings.Contains(err.Error(), fragment) {
				t.Errorf("qty=%d spec=%d unit=%s want %q in %v", tc.qty, tc.spec, tc.unit, fragment, err)
				break
			}
		}
	}
}

type revisedDirectShipSales struct {
	sharedOrderTestSales
	catalog salesapp.OrderFormData
}

func (s *revisedDirectShipSales) CustomerOrderCatalog(context.Context, salesapp.CustomerOrderCatalogQuery) (salesapp.OrderFormData, error) {
	return s.catalog, nil
}

func TestDirectShipPriceReusesOnlyTheSamePublishedBOMSpec(t *testing.T) {
	current := salesapp.ProductBOMSpecOption{ParentProductID: 91, BomSpecID: 801, BomVariantID: 902, InventoryUnit: "袋", Published: true}
	snapshot := map[string]any{"bom_spec_id": float64(801), "bom_variant_id": float64(901), "inventory_unit": "袋"}
	source := &revisedDirectShipSales{catalog: salesapp.OrderFormData{
		BeanListVersionOptions: []salesapp.BeanListVersionOption{{ID: 21, ListType: "commercial"}},
		Products: []salesapp.ProductOption{{ID: 91, Visibility: "public", ProductKind: "roasted_bean", Tiers: []salesapp.ProductTierOption{
			{PublicationID: 21, EffectiveSalesSpec: snapshot, SalesUnit: "袋", MinQty: 1, UnitPrice: 55},
			{PublicationID: 22, BomSpecID: 801, BomVariantID: 902, SalesUnit: "袋", MinQty: 1, UnitPrice: 1},
		}}},
	}}
	svc := NewService(nil)
	svc.UseSalesOrderService(source)
	cmd := PreparedMiniDirectShipOrder{SelectedPriceTableIDs: []int64{21}, Command: MiniDirectShipCommand{CustomerID: 7, FulfillmentMode: "on_demand", Items: []MiniDirectShipItemCommand{{ProductID: 91, BomSpecID: 801, BomVariantID: 902, Qty: 1, SalesUnit: "袋", InventoryUnit: "袋"}}}}
	for _, tc := range []struct {
		name   string
		adjust func(*salesapp.ProductBOMSpecOption)
	}{
		{"current", nil},
		{"other customer", func(p *salesapp.ProductBOMSpecOption) { p.OwnerCustomerID = 8 }},
		{"different product", func(p *salesapp.ProductBOMSpecOption) { p.ParentProductID = 92 }},
		{"different spec", func(p *salesapp.ProductBOMSpecOption) { p.BomSpecID = 802 }},
		{"wrong active variant", func(p *salesapp.ProductBOMSpecOption) { p.BomVariantID = 903 }},
		{"draft", func(p *salesapp.ProductBOMSpecOption) { p.Published = false }},
		{"changed unit", func(p *salesapp.ProductBOMSpecOption) { p.InventoryUnit = "盒" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := current
			if tc.adjust != nil {
				tc.adjust(&spec)
			}
			source.catalog.ProductBOMSpecOptions = []salesapp.ProductBOMSpecOption{spec}
			items, total, err := svc.pricePreparedMiniDirectShipOrder(context.Background(), cmd)
			if tc.adjust != nil {
				if err == nil {
					t.Fatalf("accepted invalid mapping: %+v", items)
				}
				return
			}
			if err != nil || len(items) != 1 || total != 55 || items[0].pricedPublicationID != 21 || items[0].BomVariantID != 902 {
				t.Fatalf("quote %+v total=%v error=%v", items, total, err)
			}
			if snapshot["bom_variant_id"] != float64(901) || source.catalog.Products[0].Tiers[0].BomVariantID != 0 {
				t.Fatal("pricing modified the published snapshot")
			}
		})
	}
}
