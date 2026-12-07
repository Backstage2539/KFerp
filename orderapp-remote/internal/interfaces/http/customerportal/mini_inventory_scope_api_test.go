package customerportal

import (
	"context"
	"encoding/json"
	"github.com/labstack/echo/v4"
	"net/http"
	"net/http/httptest"
	cfapp "orderapp/internal/application/customerfulfillment"
	app "orderapp/internal/application/customerportal"
	"reflect"
	"strings"
	"testing"
)

func TestMiniInventoryAssetsReturnsAuthoritativeScopeEvenWhenEmpty(t *testing.T) {
	e := echo.New()
	fulfillment := &miniCustomerFulfillmentFake{assetRows: []cfapp.CustomerAssetInventory{}}
	RegisterRoutes(e, Dependencies{CustomerPortal: fakeService{me: app.CurrentContext{MiniUserID: 17, CurrentCustomerID: 9, Capabilities: []app.Capability{{Code: app.CapabilityInventoryCustody, Enabled: true}}}}, CustomerFulfillment: fulfillment})
	req := httptest.NewRequest(http.MethodGet, "/api/mini/customer-inventory/assets?customer_id=999", nil)
	req.Header.Set(echo.HeaderAuthorization, "Bearer token")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"inventory_types", "warehouses"} {
		if _, ok := body[key]; !ok {
			t.Fatalf("inventory response lacks authoritative %s scope: %s", key, rec.Body.String())
		}
	}
	if fulfillment.scopeCustomerID != 9 {
		t.Fatalf("scope trusted client customer_id: %d", fulfillment.scopeCustomerID)
	}
	var rows []cfapp.CustomerAssetInventory
	if err := json.Unmarshal(body["rows"], &rows); err != nil || rows == nil || len(rows) != 0 {
		t.Fatalf("empty authorized inventory response=%s err=%v", rec.Body.String(), err)
	}
}

func TestMiniInventoryAssetStockCardRoles(t *testing.T) {
	e := echo.New()
	fulfillment := &miniCustomerFulfillmentFake{assetRows: []cfapp.CustomerAssetInventory{
		{InventoryType: "green_bean", ItemID: 31, ItemName: "客户生豆", Unit: "kg", AvailableQty: 12.5},
		{InventoryType: "semi_finished", ItemID: 32, ItemName: "散装熟豆 A", Unit: "kg", AvailableQty: 2},
		{InventoryType: "packaging", ItemID: 33, ItemName: "滤袋", Unit: "袋", AvailableQty: 100},
	}}
	RegisterRoutes(e, Dependencies{CustomerPortal: fakeService{me: app.CurrentContext{MiniUserID: 17, CurrentCustomerID: 9, Capabilities: []app.Capability{{Code: app.CapabilityInventoryCustody, Enabled: true}}}}, CustomerFulfillment: fulfillment})
	req := httptest.NewRequest(http.MethodGet, "/api/mini/customer-inventory/assets", nil)
	req.Header.Set(echo.HeaderAuthorization, "Bearer token")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	var body struct {
		Rows []struct {
			Category string   `json:"display_category"`
			Actions  []string `json:"stock_actions"`
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != 200 || len(body.Rows) != 3 {
		t.Fatalf("status=%d body=%s err=%v", rec.Code, rec.Body.String(), err)
	}
	for i, category := range []string{"green_bean", "semi_finished", "packaging"} {
		if body.Rows[i].Category != category || body.Rows[i].Actions == nil || len(body.Rows[i].Actions) != 0 {
			t.Fatalf("row %d: wanted %s and no actions: %s", i, category, rec.Body.String())
		}
	}
}

type stockCardCatalog struct{ fakeService }

func (stockCardCatalog) ProcessingStockRoutesForCustomer(_ context.Context, customer int64, sources []app.ProcessingStockSource) (map[app.ProcessingStockSource][]app.ProcessingStockRoute, error) {
	routes := map[app.ProcessingStockSource][]app.ProcessingStockRoute{}
	if customer == 9 {
		for _, source := range sources {
			switch source.ItemID {
			case 31:
				routes[source] = []app.ProcessingStockRoute{{Action: "roast"}}
			case 61:
				routes[source] = []app.ProcessingStockRoute{{Action: "pack"}, {Action: "drip"}}
			}
		}
	}
	return routes, nil
}

func (stockCardCatalog) ListProcessingCatalogTargetsForCustomer(_ context.Context, customer int64, products []int64) ([]app.ProcessingCatalogTarget, error) {
	if customer == 9 && reflect.DeepEqual(products, []int64{63}) {
		return []app.ProcessingCatalogTarget{{ProductID: 63, BomSpecID: 83, BomVariantID: 93}}, nil
	}
	return nil, nil
}

type stockCardDispatch struct{ miniCustomerFulfillmentFake }

func (stockCardDispatch) ListInventoryDispatchAvailable(_ context.Context, customer int64, items []cfapp.MiniDirectShipItemCommand) ([]int64, error) {
	if customer != 9 {
		return nil, nil
	}
	limits := map[[2]int64]int64{{62, 82}: 40, {63, 83}: 460, {65, 85}: 3}
	available := make([]int64, len(items))
	for i, item := range items {
		available[i] = limits[[2]int64{item.ProductID, item.BomSpecID}]
	}
	return available, nil
}

func TestMiniInventoryCardsUseExactCustomerAndPhysicalAvailability(t *testing.T) {
	assets := []cfapp.CustomerAssetInventory{
		{InventoryType: "green_bean", ItemID: 31, Unit: "kg"},
		{InventoryType: "finished_product", ItemID: 61, ProductID: 61, ProductKind: "roasted", Unit: "kg", BomSpecID: 81, PhysicalAvailableQty: 2},
		{InventoryType: "finished_product", ItemID: 62, ProductID: 62, ProductKind: "roasted", Unit: "袋", BomSpecID: 82, AvailableQty: 60, PhysicalAvailableQty: 40},
		{InventoryType: "finished_product", ItemID: 63, ProductID: 63, ProductKind: "drip_bag", Unit: "袋", BomSpecID: 83, PhysicalAvailableQty: 460, CanCreateProcessingRequest: true},
		{InventoryType: "finished_product", ItemID: 64, ProductID: 64, ProductKind: "roasted", Unit: "袋", BomSpecID: 84, AvailableQty: 20},
		{InventoryType: "finished_product", ItemID: 65, ProductID: 65, ProductKind: "generic", Unit: "件", BomSpecID: 85, PhysicalAvailableQty: 3},
	}
	principal := app.CurrentContext{CurrentCustomerID: 9, Capabilities: []app.Capability{{Code: app.CapabilityDirectShip, Enabled: true}, {Code: app.CapabilityProcessing, Enabled: true}}}
	cards, err := buildMiniStockCards(context.Background(), principal, stockCardCatalog{}, &stockCardDispatch{}, assets)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range [][]string{{"roast"}, {"pack", "drip"}, {"dispatch"}, {"dispatch", "repeat"}, {}, {"dispatch"}} {
		if !reflect.DeepEqual(cards[i].StockActions, want) {
			t.Fatalf("row %d actions %+v, want %+v", i, cards[i], want)
		}
	}
	if cards[1].DisplayCategory != "semi_finished" || cards[2].DisplayCategory != "bagged_coffee" || cards[2].DispatchAvailableQty != 40 || cards[4].DispatchAvailableQty != 0 {
		t.Fatalf("incorrect stock cards %+v", cards)
	}
}

func TestWorkOrderCardUsesOnlyPublishedCustomerTypeAndExactOwnedInput(t *testing.T) {
	raw := app.ProcessingStockSource{InventoryType: "green_bean", ItemID: 31}
	cards := []miniStockCard{
		{CustomerAssetInventory: cfapp.CustomerAssetInventory{InventoryType: "green_bean", ItemID: 31}},
		{CustomerAssetInventory: cfapp.CustomerAssetInventory{InventoryType: "green_bean", ItemID: 32}, StockActions: []string{"roast"}},
		{CustomerAssetInventory: cfapp.CustomerAssetInventory{InventoryType: "finished_product", ItemID: 61}, StockActions: []string{"dispatch", "repeat"}},
	}
	setPublishedWorkOrderActions(cards, []app.ProcessingWorkOrderType{{OutputKind: "bulk_roasted", Sources: []app.ProcessingWorkOrderSource{{ProcessingStockSource: raw}}}})
	if !reflect.DeepEqual(cards[0].StockActions, []string{"roast"}) || len(cards[1].StockActions) != 0 || !reflect.DeepEqual(cards[2].StockActions, []string{"dispatch", "repeat"}) {
		t.Fatalf("actions: %+v", cards)
	}
}

func TestMiniExpiredProcessingTypeRefreshesSelection(t *testing.T) {
	for _, tc := range []struct {
		err  error
		text string
	}{{app.ErrWorkOrderTypeUnavailable, "重新选择"}, {app.ErrProcessingProductDisabled, "该商品已关闭代加工"}} {
		r := httptest.NewRecorder()
		c := echo.New().NewContext(httptest.NewRequest(http.MethodPost, "/", nil), r)
		if err := miniBusinessError(c, tc.err); err != nil || r.Code != http.StatusConflict || !strings.Contains(r.Body.String(), tc.text) {
			t.Fatalf("stale type response = %d %s (%v)", r.Code, r.Body.String(), err)
		}
	}
}
