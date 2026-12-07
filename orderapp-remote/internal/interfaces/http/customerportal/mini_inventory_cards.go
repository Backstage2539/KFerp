package customerportal

import (
	"context"
	"strings"

	fulfillment "orderapp/internal/application/customerfulfillment"
	portal "orderapp/internal/application/customerportal"
	"orderapp/internal/domain/catalog"
	"orderapp/internal/domain/inventory"
)

type miniStockCard struct {
	fulfillment.CustomerAssetInventory
	DisplayCategory      string                        `json:"display_category"`
	StockActions         []string                      `json:"stock_actions"`
	DispatchAvailableQty int64                         `json:"dispatch_available_qty"`
	ProcessingRoutes     []portal.ProcessingStockRoute `json:"processing_routes,omitempty"`
}

type miniInventoryDispatchReader interface {
	ListInventoryDispatchAvailable(context.Context, int64, []fulfillment.MiniDirectShipItemCommand) ([]int64, error)
}

type miniProcessingTargetReader interface {
	ListProcessingCatalogTargetsForCustomer(context.Context, int64, []int64) ([]portal.ProcessingCatalogTarget, error)
}

type miniProcessingStockRouteReader interface {
	ProcessingStockRoutesForCustomer(context.Context, int64, []portal.ProcessingStockSource) (map[portal.ProcessingStockSource][]portal.ProcessingStockRoute, error)
}

func buildMiniStockCards(ctx context.Context, principal portal.CurrentContext, processing Service, stock MiniCustomerFulfillment, assets []fulfillment.CustomerAssetInventory) ([]miniStockCard, error) {
	cards := make([]miniStockCard, len(assets))
	sources := make([]portal.ProcessingStockSource, len(assets))
	eligibleSources := make([]portal.ProcessingStockSource, 0, len(assets))
	shipItems := make([]fulfillment.MiniDirectShipItemCommand, 0, len(assets))
	shipCardIndexes := make([]int, 0, len(assets))
	var repeatProducts []int64
	for i, asset := range assets {
		cards[i] = miniStockCard{CustomerAssetInventory: asset, DisplayCategory: asset.InventoryType, StockActions: []string{}}
		sources[i] = portal.ProcessingStockSource{InventoryType: asset.InventoryType, ItemID: asset.ItemID, ProductID: asset.ProductID, BomSpecID: asset.BomSpecID, BomVariantID: asset.BomVariantID, SpecG: asset.SpecG}
		if asset.InventoryType != "packaging" && asset.InventoryType != "raw_material" && inventory.BulkWeightUnitGrams(asset.Unit) > 0 {
			eligibleSources = append(eligibleSources, sources[i])
		}
	}

	canProcess := principal.HasCapability(portal.CapabilityProcessing)
	var routes map[portal.ProcessingStockSource][]portal.ProcessingStockRoute
	if reader, ok := processing.(miniProcessingStockRouteReader); ok && canProcess && len(eligibleSources) > 0 {
		var err error
		routes, err = reader.ProcessingStockRoutesForCustomer(ctx, principal.CurrentCustomerID, eligibleSources)
		if err != nil {
			return nil, err
		}
	}

	for i := range cards {
		card := &cards[i]
		card.ProcessingRoutes = routes[sources[i]]
		applyStockCardCategory(card)
		if canProcess && card.DisplayCategory == "drip_bag" && card.CanCreateProcessingRequest && card.BomSpecID > 0 {
			repeatProducts = append(repeatProducts, card.ProductID)
		}
		stockedGenericSKU := card.DisplayCategory == "finished_product" && card.ProductKind == catalog.ProductKindGeneric &&
			card.BomSpecID > 0 && inventory.BulkWeightUnitGrams(card.Unit) == 0
		if card.PhysicalAvailableQty > 0 && (card.DisplayCategory == "bagged_coffee" || card.DisplayCategory == "drip_bag" || stockedGenericSKU) {
			shipItems = append(shipItems, fulfillment.MiniDirectShipItemCommand{ProductID: card.ProductID, BomSpecID: card.BomSpecID, BomVariantID: card.BomVariantID, SpecG: card.SpecG})
			shipCardIndexes = append(shipCardIndexes, i)
		}
	}
	if reader, ok := stock.(miniInventoryDispatchReader); ok && principal.HasCapability(portal.CapabilityDirectShip) && len(shipItems) > 0 {
		available, err := reader.ListInventoryDispatchAvailable(ctx, principal.CurrentCustomerID, shipItems)
		if err != nil {
			return nil, err
		}
		for i, limit := range available {
			if i >= len(shipCardIndexes) {
				break
			}
			card := &cards[shipCardIndexes[i]]
			card.DispatchAvailableQty = min(limit, int64(card.PhysicalAvailableQty))
			if card.DispatchAvailableQty > 0 {
				card.StockActions = append(card.StockActions, "dispatch")
			}
		}
	}
	var repeatTargets []portal.ProcessingCatalogTarget
	if reader, ok := processing.(miniProcessingTargetReader); ok && len(repeatProducts) > 0 {
		var err error
		repeatTargets, err = reader.ListProcessingCatalogTargetsForCustomer(ctx, principal.CurrentCustomerID, repeatProducts)
		if err != nil {
			return nil, err
		}
	}
	for i := range cards {
		card := &cards[i]
		for _, action := range []string{"pack", "drip", "roast"} {
			for _, route := range card.ProcessingRoutes {
				if route.Action == action {
					card.StockActions = append(card.StockActions, action)
					break
				}
			}
		}
		if card.DisplayCategory == "drip_bag" && card.CanCreateProcessingRequest {
			for _, target := range repeatTargets {
				if target.ProductID == card.ProductID && target.BomSpecID == card.BomSpecID {
					card.StockActions = append(card.StockActions, "repeat")
					card.ProcessingRoutes = append(card.ProcessingRoutes, portal.ProcessingStockRoute{Action: "repeat", ProductName: card.ItemName, ProcessingCatalogTarget: target})
					break
				}
			}
		}
	}
	return cards, nil
}

func applyStockCardCategory(card *miniStockCard) {
	if card.InventoryType != "finished_product" {
		return
	}
	kind := strings.ToLower(strings.TrimSpace(card.ProductKind))
	if inventory.BulkWeightUnitGrams(card.Unit) > 0 {
		for _, route := range card.ProcessingRoutes {
			if route.Action == "pack" || route.Action == "drip" {
				card.DisplayCategory = "semi_finished"
				return
			}
		}
		if inventory.IsLooseRoastedStock(kind, card.Unit) {
			card.DisplayCategory = "semi_finished"
		}
		return
	}
	switch strings.ToLower(strings.TrimSpace(card.Unit)) {
	case "袋", "包", "bag", "bags":
		switch kind {
		case catalog.ProductKindDripBag, "drip", "挂耳":
			card.DisplayCategory = "drip_bag"
		case catalog.ProductKindRoasted, "roasted_bean", "熟豆":
			card.DisplayCategory = "bagged_coffee"
		}
	}
}

// Customer inventory and the type picker use identical source identities. For named
// specifications the variant already fixes the weight.
func setPublishedWorkOrderActions(cards []miniStockCard, types []portal.ProcessingWorkOrderType) {
	identity := func(s portal.ProcessingStockSource) portal.ProcessingStockSource {
		if s.BomSpecID > 0 {
			s.SpecG = 0
		}
		return s
	}
	allowed := make(map[portal.ProcessingStockSource]map[string]bool)
	for _, t := range types {
		action := map[string]string{"bulk_roasted": "roast", "drip": "drip", "bagged": "pack"}[t.OutputKind]
		if action == "" {
			continue
		}
		for _, s := range t.Sources {
			k := identity(s.ProcessingStockSource)
			if allowed[k] == nil {
				allowed[k] = make(map[string]bool)
			}
			allowed[k][action] = true
		}
	}
	for i := range cards {
		c := &cards[i]
		actions := make([]string, 0, 3)
		for _, a := range c.StockActions {
			if a == "dispatch" || a == "repeat" {
				actions = append(actions, a)
			}
		}
		found := allowed[identity(portal.ProcessingStockSource{InventoryType: c.InventoryType, ItemID: c.ItemID, ProductID: c.ProductID, BomSpecID: c.BomSpecID, BomVariantID: c.BomVariantID, SpecG: c.SpecG})]
		for _, a := range []string{"pack", "drip", "roast"} {
			if found[a] {
				actions = append(actions, a)
			}
		}
		c.StockActions = actions
		if c.InventoryType == "finished_product" && inventory.BulkWeightUnitGrams(c.Unit) > 0 && (found["pack"] || found["drip"]) {
			c.DisplayCategory = "semi_finished"
		}
	}
}
