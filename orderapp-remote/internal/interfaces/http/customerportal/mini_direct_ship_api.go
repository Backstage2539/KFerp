package customerportal

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	salesapp "orderapp/internal/application/sales"
	freightdomain "orderapp/internal/domain/freight"
	"slices"
	"strconv"
	"strings"

	customerfulfillmentapp "orderapp/internal/application/customerfulfillment"
	customerportalapp "orderapp/internal/application/customerportal"
	excelinfra "orderapp/internal/infrastructure/excel"
	pdfinfra "orderapp/internal/infrastructure/pdf"
	supporthttp "orderapp/internal/interfaces/http/support"

	"github.com/labstack/echo/v4"
)

type MiniCustomerFulfillment interface {
	MiniDirectShipCatalog(context.Context, customerfulfillmentapp.MiniDirectShipCatalogQuery) (customerfulfillmentapp.MiniDirectShipCatalog, error)
	PreviewMiniDirectShip(context.Context, customerfulfillmentapp.MiniDirectShipCommand) (customerfulfillmentapp.MiniDirectShipPreview, error)
	SubmitMiniDirectShip(context.Context, customerfulfillmentapp.MiniDirectShipCommand) (customerfulfillmentapp.MiniDirectShipRequest, error)
	ListMiniDirectShipRequests(context.Context, customerfulfillmentapp.MiniDirectShipListQuery) (customerfulfillmentapp.MiniDirectShipListResult, error)
	GetMiniDirectShipRequest(context.Context, int64, int64) (customerfulfillmentapp.MiniDirectShipRequest, error)
	CancelMiniDirectShipRequest(context.Context, int64, int64, string) (customerfulfillmentapp.MiniDirectShipRequest, error)
	ListCustomerCentralInventory(context.Context, customerfulfillmentapp.CustomerInventoryListQuery) (customerfulfillmentapp.CustomerInventoryListResult, error)
	ListCustomerCentralInventoryBatches(context.Context, customerfulfillmentapp.CustomerInventoryBatchQuery) ([]customerfulfillmentapp.CustomerInventoryBatch, error)
	ListCustomerPendingInbound(context.Context, int64) ([]customerfulfillmentapp.CustomerPendingInbound, error)
	ListCustomerAssetInventory(context.Context, customerfulfillmentapp.CustomerAssetInventoryQuery) ([]customerfulfillmentapp.CustomerAssetInventory, error)
	ListCustomerAssetInventoryLedger(context.Context, customerfulfillmentapp.CustomerAssetInventoryLedgerQuery) ([]customerfulfillmentapp.CustomerAssetInventoryLedgerEntry, error)
	CustomerAccount(context.Context, customerfulfillmentapp.AccountQuery) (customerfulfillmentapp.AccountData, error)
	ConfirmCustomerStatement(context.Context, customerfulfillmentapp.ConfirmCustomerStatementCommand) (customerfulfillmentapp.AccountSettlement, error)
	CreateCustomerStatementDispute(context.Context, customerfulfillmentapp.CreateCustomerStatementDisputeCommand) (customerfulfillmentapp.AccountStatementDispute, error)
	ReplyCustomerStatementDispute(context.Context, customerfulfillmentapp.ReplyCustomerStatementDisputeCommand) (customerfulfillmentapp.AccountStatementDispute, error)
}

type MiniProductOrderFulfillment interface {
	MiniProductOrderCatalog(context.Context, customerfulfillmentapp.MiniDirectShipCatalogQuery) (customerfulfillmentapp.MiniDirectShipCatalog, error)
	PreviewMiniProductOrder(context.Context, customerfulfillmentapp.MiniDirectShipCommand) (customerfulfillmentapp.MiniDirectShipPreview, error)
	SubmitMiniProductOrder(context.Context, customerfulfillmentapp.MiniDirectShipCommand) (customerfulfillmentapp.MiniDirectShipRequest, error)
}

type MiniOrderPriceTablePreviewer interface {
	MiniOrderPriceTablePreview(context.Context, customerfulfillmentapp.MiniOrderPriceTablePreviewQuery) (customerfulfillmentapp.MiniOrderPriceTablePreview, error)
}

func registerMiniCustomerFulfillmentAPI(e *echo.Echo, portal Service, fulfillment MiniCustomerFulfillment, sales any, assetDir string) {
	registerMiniIssuedBills(e, portal, fulfillment, sales, assetDir)
	e.GET("/api/mini/employee/freight-templates", func(c echo.Context) error {
		if _, err := requireMiniEmployee(c.Request().Context(), c.Request().Header.Get(echo.HeaderAuthorization), portal, "orders.write"); err != nil {
			return miniEmployeeAuthError(c, err)
		}
		version := ""
		if reader, ok := sales.(salesapp.EmployeeEntryReader); ok {
			current, err := reader.EmployeeEntryRevision(c.Request().Context(), "freight-templates", 0)
			if err != nil {
				return miniInternalError(c)
			}
			version = entryRevision("freight-templates", current)
			if c.QueryParam("known_revision") == version {
				return c.JSON(200, entryResponse{"revision": version, "unchanged": true})
			}
		}
		lister, ok := fulfillment.(interface {
			ListShippingFeeTemplates(context.Context) ([]customerfulfillmentapp.ShippingFeeTemplate, error)
		})
		if !ok {
			return miniInternalError(c)
		}
		rows, err := lister.ListShippingFeeTemplates(c.Request().Context())
		if err != nil {
			return miniInternalError(c)
		}
		active := make([]customerfulfillmentapp.ShippingFeeTemplate, 0, len(rows))
		for _, row := range rows {
			if row.Active {
				active = append(active, row)
			}
		}
		return c.JSON(http.StatusOK, map[string]any{"templates": active, "revision": version})
	})
	e.POST("/api/mini/employee/shipping-destination/resolve", func(c echo.Context) error {
		if _, err := requireMiniEmployee(c.Request().Context(), c.Request().Header.Get(echo.HeaderAuthorization), portal, "orders.write"); err != nil {
			return miniEmployeeAuthError(c, err)
		}
		var req struct {
			Address string `json:"address"`
		}
		if err := c.Bind(&req); err != nil || len(req.Address) > 16384 {
			return c.JSON(400, map[string]string{"error": "地址格式无效"})
		}
		return c.JSON(200, freightdomain.ResolveAddress(req.Address))
	})
	e.GET("/api/mini/shipping-regions", func(c echo.Context) error {
		_, err := portal.Me(c.Request().Context(), miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization)))
		if err != nil {
			return miniSessionError(c, err)
		}
		if c.QueryParam("known_revision") == freightdomain.RegionVersion {
			return c.JSON(200, entryResponse{"revision": freightdomain.RegionVersion, "unchanged": true})
		}
		return c.JSON(200, map[string]any{"revision": freightdomain.RegionVersion, "version": freightdomain.RegionVersion, "regions": freightdomain.Regions()})
	})
	e.POST("/api/mini/employee/freight-preview", func(c echo.Context) error {
		employee, err := requireMiniEmployee(c.Request().Context(), c.Request().Header.Get(echo.HeaderAuthorization), portal, "orders.write")
		if err != nil {
			return miniEmployeeAuthError(c, err)
		}
		var req struct {
			customerfulfillmentapp.FulfillmentFeeQuoteCommand
			CustomerID int64 `json:"customer_id"`
		}
		if err = c.Bind(&req); err != nil {
			return c.JSON(400, map[string]string{"error": "请求无效"})
		}

		if req.OrderID > 0 {
			svc, ok := sales.(EmployeeSales)
			if !ok {
				return miniInternalError(c)
			}
			access, allowed, err := miniEmployeeScopedOrder(c, svc, employee, req.OrderID, false)
			if !allowed {
				return err
			}
			if access.row.IsVoid {
				return miniEmployeeOrderNotFound(c)
			}
			if access.row.CustomerID != req.CustomerID {
				var form salesapp.OrderFormData
				if reader, ok := svc.(salesapp.EmployeeEntryReader); ok {
					form, err = reader.EmployeeEntryData(c.Request().Context(), "base", 0)
				} else {
					form, err = svc.OrderForm(c.Request().Context(), 0)
				}
				if err != nil {
					return miniInternalError(c)
				}
				if _, ok := miniEmployeeOrderCustomer(form, req.CustomerID); !ok {
					return c.JSON(400, map[string]string{"error": "不在可录单范围，不能更换客户"})
				}
			}
		}
		q, ok := fulfillment.(interface {
			QuoteFulfillmentFees(context.Context, customerfulfillmentapp.FulfillmentFeeQuoteCommand) (customerfulfillmentapp.FulfillmentFeeQuote, error)
		})
		if !ok {
			return miniInternalError(c)
		}
		req.FulfillmentFeeQuoteCommand.CustomerID = req.CustomerID
		req.FulfillmentMode = "sale"
		req.EmployeeAdjustment = true
		out, err := q.QuoteFulfillmentFees(c.Request().Context(), req.FulfillmentFeeQuoteCommand)
		if err != nil {
			return c.JSON(400, map[string]string{"error": err.Error()})
		}
		return c.JSON(200, out.Freight)
	})

	e.GET("/api/mini/order-price-tables/preview", func(c echo.Context) error {
		usageCode := strings.TrimSpace(c.QueryParam("usage_code"))
		capability := ""
		switch usageCode {
		case "direct_ship":
			capability = customerportalapp.CapabilityDirectShip
		case "product_order":
			capability = customerportalapp.CapabilityProductOrder
		default:
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid usage_code"})
		}
		capabilities := []string{capability}
		if usageCode == "product_order" {
			capabilities = append(capabilities, customerportalapp.CapabilityDirectShip)
		}
		current, allowed, err := requireMiniCustomerFulfillmentContext(c, portal, capabilities...)
		if err != nil || !allowed {
			return err
		}
		if usageCode == "product_order" && !current.HasAnyCapability([]string{customerportalapp.CapabilityProductOrder}) {
			if fulfillment == nil {
				return miniInternalError(c)
			}
			_, stockErr := fulfillment.MiniDirectShipCatalog(c.Request().Context(), customerfulfillmentapp.MiniDirectShipCatalogQuery{CustomerID: current.CurrentCustomerID, FulfillmentMode: "stock"})
			if stockErr != nil {
				return miniCustomerFulfillmentError(c, stockErr)
			}
		}
		previewer, ok := fulfillment.(MiniOrderPriceTablePreviewer)
		if !ok {
			return miniInternalError(c)
		}
		result, err := previewer.MiniOrderPriceTablePreview(c.Request().Context(), customerfulfillmentapp.MiniOrderPriceTablePreviewQuery{
			CustomerID: current.CurrentCustomerID,
			UsageCode:  usageCode,
		})
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})

	e.GET("/api/mini/product-orders/catalog", func(c echo.Context) error {
		current, allowed, err := requireMiniCustomerFulfillmentContext(c, portal, customerportalapp.CapabilityProductOrder)
		if err != nil || !allowed {
			return err
		}
		productOrders, ok := fulfillment.(MiniProductOrderFulfillment)
		if !ok {
			return miniInternalError(c)
		}
		result, err := productOrders.MiniProductOrderCatalog(c.Request().Context(), customerfulfillmentapp.MiniDirectShipCatalogQuery{CustomerID: current.CurrentCustomerID, Q: c.QueryParam("q"), Category: c.QueryParam("category")})
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})
	e.POST("/api/mini/product-orders/preview", func(c echo.Context) error {
		current, allowed, err := requireMiniCustomerFulfillmentContext(c, portal, customerportalapp.CapabilityProductOrder)
		if err != nil || !allowed {
			return err
		}
		productOrders, ok := fulfillment.(MiniProductOrderFulfillment)
		if !ok {
			return miniInternalError(c)
		}
		if err := rejectCustomerSpecConversion(c); err != nil {
			return err
		}
		if err := rejectNewRetainedPayment(c); err != nil {
			return err
		}
		var cmd customerfulfillmentapp.MiniDirectShipCommand
		if err := c.Bind(&cmd); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		bindMiniDirectShipPrincipal(c, current, &cmd)
		result, err := productOrders.PreviewMiniProductOrder(c.Request().Context(), cmd)
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})
	e.POST("/api/mini/product-orders", func(c echo.Context) error {
		current, allowed, err := requireMiniCustomerFulfillmentContext(c, portal, customerportalapp.CapabilityProductOrder)
		if err != nil || !allowed {
			return err
		}
		productOrders, ok := fulfillment.(MiniProductOrderFulfillment)
		if !ok {
			return miniInternalError(c)
		}
		if err := rejectCustomerSpecConversion(c); err != nil {
			return err
		}
		if err := rejectNewRetainedPayment(c); err != nil {
			return err
		}
		var cmd customerfulfillmentapp.MiniDirectShipCommand
		if err := c.Bind(&cmd); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		bindMiniDirectShipPrincipal(c, current, &cmd)
		result, err := productOrders.SubmitMiniProductOrder(c.Request().Context(), cmd)
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		return c.JSON(http.StatusCreated, result)
	})

	e.GET("/api/mini/direct-ship/catalog", func(c echo.Context) error {
		current, allowed, err := requireMiniCustomerFulfillmentContext(c, portal, customerportalapp.CapabilityDirectShip)
		if err != nil || !allowed {
			return err
		}
		if fulfillment == nil {
			return miniInternalError(c)
		}
		result, err := fulfillment.MiniDirectShipCatalog(c.Request().Context(), customerfulfillmentapp.MiniDirectShipCatalogQuery{
			CustomerID:      current.CurrentCustomerID,
			FulfillmentMode: strings.TrimSpace(c.QueryParam("fulfillment_mode")),
			Q:               c.QueryParam("q"),
			Category:        c.QueryParam("category"),
		})
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})

	e.GET("/api/mini/direct-ship/physical-availability", func(c echo.Context) error {
		current, allowed, err := requireMiniCustomerFulfillmentContext(c, portal, customerportalapp.CapabilityDirectShip)
		if err != nil || !allowed {
			return err
		}
		productID, _ := strconv.ParseInt(c.QueryParam("product_id"), 10, 64)
		specID, _ := strconv.ParseInt(c.QueryParam("bom_spec_id"), 10, 64)
		if productID <= 0 || specID <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "请选择一个库存商品规格"})
		}
		counter, ok := fulfillment.(interface {
			ListInventoryDispatchAvailable(context.Context, int64, []customerfulfillmentapp.MiniDirectShipItemCommand) ([]int64, error)
		})
		if !ok {
			return miniInternalError(c)
		}
		quantities, err := counter.ListInventoryDispatchAvailable(c.Request().Context(), current.CurrentCustomerID,
			[]customerfulfillmentapp.MiniDirectShipItemCommand{{ProductID: productID, BomSpecID: specID}})
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		if len(quantities) != 1 {
			return miniInternalError(c)
		}
		return c.JSON(http.StatusOK, map[string]int64{"available_qty": quantities[0]})
	})

	e.POST("/api/mini/direct-ship/preview", func(c echo.Context) error {
		current, allowed, err := requireMiniCustomerFulfillmentContext(c, portal, customerportalapp.CapabilityDirectShip)
		if err != nil || !allowed {
			return err
		}
		if fulfillment == nil {
			return miniInternalError(c)
		}
		if err := rejectCustomerSpecConversion(c); err != nil {
			return err
		}
		var cmd customerfulfillmentapp.MiniDirectShipCommand
		if err := c.Bind(&cmd); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		bindMiniDirectShipPrincipal(c, current, &cmd)
		result, err := fulfillment.PreviewMiniDirectShip(c.Request().Context(), cmd)
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})

	e.POST("/api/mini/direct-ship/requests", func(c echo.Context) error {
		current, allowed, err := requireMiniCustomerFulfillmentContext(c, portal, customerportalapp.CapabilityDirectShip)
		if err != nil || !allowed {
			return err
		}
		if fulfillment == nil {
			return miniInternalError(c)
		}
		if err := rejectCustomerSpecConversion(c); err != nil {
			return err
		}
		var cmd customerfulfillmentapp.MiniDirectShipCommand
		if err := c.Bind(&cmd); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		bindMiniDirectShipPrincipal(c, current, &cmd)
		result, err := fulfillment.SubmitMiniDirectShip(c.Request().Context(), cmd)
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		return c.JSON(http.StatusCreated, result)
	})

	e.GET("/api/mini/orders/:order_id/packages", func(c echo.Context) error {
		current, allowed, err := requireMiniCustomerFulfillmentContext(c, portal, customerportalapp.CapabilityDirectShip, customerportalapp.CapabilityProcessing, customerportalapp.CapabilityShippingQuery)
		if err != nil || !allowed {
			return err
		}
		return supporthttp.RespondOrderPackages(c, fulfillment, current.CurrentCustomerID)
	})

	e.GET("/api/mini/direct-ship/requests", func(c echo.Context) error {
		current, allowed, err := requireMiniCustomerFulfillmentContext(c, portal, customerportalapp.CapabilityDirectShip, customerportalapp.CapabilityProcessing)
		if err != nil || !allowed {
			return err
		}
		if fulfillment == nil {
			return miniInternalError(c)
		}
		page, _ := strconv.Atoi(c.QueryParam("page"))
		limit, _ := strconv.Atoi(c.QueryParam("limit"))
		result, err := fulfillment.ListMiniDirectShipRequests(c.Request().Context(), customerfulfillmentapp.MiniDirectShipListQuery{
			CustomerID:  current.CurrentCustomerID,
			Q:           c.QueryParam("q"),
			ShippedFrom: c.QueryParam("shipped_from"),
			ShippedTo:   c.QueryParam("shipped_to"),
			Page:        page,
			Limit:       limit,
		})
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})

	e.GET("/api/mini/direct-ship/requests/:id", func(c echo.Context) error {
		current, allowed, err := requireMiniCustomerFulfillmentContext(c, portal, customerportalapp.CapabilityDirectShip, customerportalapp.CapabilityProcessing)
		if err != nil || !allowed {
			return err
		}
		requestID, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
		if err != nil || requestID <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		if fulfillment == nil {
			return miniInternalError(c)
		}
		row, err := fulfillment.GetMiniDirectShipRequest(c.Request().Context(), current.CurrentCustomerID, requestID)
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		return c.JSON(http.StatusOK, map[string]any{"request": row})
	})

	e.POST("/api/mini/direct-ship/requests/:id/cancel", func(c echo.Context) error {
		current, allowed, err := requireMiniCustomerFulfillmentContext(c, portal, customerportalapp.CapabilityDirectShip)
		if err != nil || !allowed {
			return err
		}
		requestID, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
		if err != nil || requestID <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		if fulfillment == nil {
			return miniInternalError(c)
		}
		row, err := fulfillment.CancelMiniDirectShipRequest(c.Request().Context(), current.CurrentCustomerID, requestID, miniCustomerFulfillmentActor(current))
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		return c.JSON(http.StatusOK, row)
	})

	e.GET("/api/mini/customer-inventory", func(c echo.Context) error {
		current, allowed, err := requireMiniCustomerFulfillmentContext(c, portal, customerportalapp.CapabilityInventoryCustody, customerportalapp.CapabilityProcessing)
		if err != nil || !allowed {
			return err
		}
		if fulfillment == nil {
			return miniInternalError(c)
		}
		rawPage := strings.TrimSpace(c.QueryParam("page"))
		rawLimit := strings.TrimSpace(c.QueryParam("limit"))
		page, _ := strconv.Atoi(rawPage)
		limit, _ := strconv.Atoi(rawLimit)
		queryText := c.QueryParam("q")
		result, err := fulfillment.ListCustomerCentralInventory(c.Request().Context(), customerfulfillmentapp.CustomerInventoryListQuery{
			CustomerID:       current.CurrentCustomerID,
			BoundVirtualOnly: true,
			Q:                queryText,
			Page:             page,
			Limit:            limit,
			LegacyAll:        strings.TrimSpace(queryText) == "" && rawPage == "" && rawLimit == "",
		})
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})

	e.GET("/api/mini/customer-inventory/:product_id/batches", func(c echo.Context) error {
		current, allowed, err := requireMiniCustomerFulfillmentContext(c, portal, customerportalapp.CapabilityInventoryCustody, customerportalapp.CapabilityProcessing)
		if err != nil || !allowed {
			return err
		}
		productID, err := strconv.ParseInt(strings.TrimSpace(c.Param("product_id")), 10, 64)
		if err != nil || productID <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		parseOptionalPositiveID := func(name string) (int64, bool) {
			raw := strings.TrimSpace(c.QueryParam(name))
			if raw == "" {
				return 0, true
			}
			value, parseErr := strconv.ParseInt(raw, 10, 64)
			return value, parseErr == nil && value > 0
		}
		bomSpecID, validBomSpecID := parseOptionalPositiveID("bom_spec_id")
		bomVariantID, validBomVariantID := parseOptionalPositiveID("bom_variant_id")
		specG, validSpecG := parseOptionalPositiveID("spec_g")
		canonical := bomSpecID > 0 || bomVariantID > 0
		if !validBomSpecID || !validBomVariantID || !validSpecG || (canonical && (bomSpecID <= 0 || specG > 0)) || (!canonical && specG <= 0) {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		if fulfillment == nil {
			return miniInternalError(c)
		}
		rows, err := fulfillment.ListCustomerCentralInventoryBatches(c.Request().Context(), customerfulfillmentapp.CustomerInventoryBatchQuery{
			CustomerID: current.CurrentCustomerID, ProductID: productID, BoundVirtualOnly: true,
			BomSpecID: bomSpecID, BomVariantID: bomVariantID, SpecG: specG,
		})
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		return c.JSON(http.StatusOK, map[string]any{"rows": rows})
	})

	e.GET("/api/mini/customer-inventory/assets", func(c echo.Context) error {
		current, allowed, err := requireMiniCustomerFulfillmentContext(c, portal, customerportalapp.CapabilityInventoryCustody, customerportalapp.CapabilityProcessing)
		if err != nil || !allowed {
			return err
		}
		if fulfillment == nil {
			return miniInternalError(c)
		}
		provider, ok := fulfillment.(interface {
			CustomerAssetInventoryScope(context.Context, int64) (customerfulfillmentapp.CustomerInventoryScope, error)
		})
		if !ok {
			return miniInternalError(c)
		}
		scope, err := provider.CustomerAssetInventoryScope(c.Request().Context(), current.CurrentCustomerID)
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		requestedType := strings.TrimSpace(c.QueryParam("type"))
		inventoryType := requestedType
		if requestedType == "finished_product" || requestedType == "semi_finished" {
			inventoryType = "" // Some older loose roasted beans are stored as finished-product rows.
		}
		rows, err := fulfillment.ListCustomerAssetInventory(c.Request().Context(), customerfulfillmentapp.CustomerAssetInventoryQuery{
			CustomerID: current.CurrentCustomerID, InventoryType: inventoryType, Q: c.QueryParam("q"), PhysicalOnly: true,
		})
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		cards, err := buildMiniStockCards(c.Request().Context(), current, portal, fulfillment, rows)
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		if c.QueryParam("work_order_types") == "1" && current.HasCapability(customerportalapp.CapabilityProcessing) && len(cards) > 0 {
			reader, ok := portal.(workOrderTypeReader)
			if !ok {
				return miniInternalError(c)
			}
			published, err := reader.ListProcessingWorkOrderTypesForCustomer(c.Request().Context(), current.CurrentCustomerID)
			if err != nil {
				return miniCustomerFulfillmentError(c, err)
			}
			setPublishedWorkOrderActions(cards, published)
		}
		types := append([]string{}, scope.InventoryTypes...)
		for _, card := range cards {
			if card.InventoryType == "finished_product" && card.DisplayCategory == "semi_finished" && !slices.Contains(types, "semi_finished") {
				types = append(types, "semi_finished")
				break
			}
		}
		cards = slices.DeleteFunc(cards, func(card miniStockCard) bool {
			switch requestedType {
			case "finished_product":
				return card.InventoryType != "finished_product" || card.DisplayCategory == "semi_finished"
			case "semi_finished":
				return card.DisplayCategory != "semi_finished"
			default:
				return false
			}
		})
		slices.SortStableFunc(cards, func(a, b miniStockCard) int {
			rank := func(card miniStockCard) int {
				if card.DispatchAvailableQty > 0 {
					return 0
				}
				return 1
			}
			return rank(a) - rank(b)
		})
		pending, err := fulfillment.ListCustomerPendingInbound(c.Request().Context(), current.CurrentCustomerID)
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		if !current.HasCapability(customerportalapp.CapabilityDirectShip) {
			customerfulfillmentapp.DisablePendingInboundDispatch(pending)
		}
		return c.JSON(http.StatusOK, map[string]any{"pending_inbound": pending, "rows": cards, "inventory_types": types, "warehouses": scope.Warehouses})
	})

	e.GET("/api/mini/customer-inventory/assets/:inventory_type/:item_id/ledger", func(c echo.Context) error {
		current, allowed, err := requireMiniCustomerFulfillmentContext(c, portal, customerportalapp.CapabilityInventoryCustody, customerportalapp.CapabilityProcessing)
		if err != nil || !allowed {
			return err
		}
		itemID, parseErr := strconv.ParseInt(strings.TrimSpace(c.Param("item_id")), 10, 64)
		if parseErr != nil || itemID <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		bomSpecID, _ := strconv.ParseInt(strings.TrimSpace(c.QueryParam("bom_spec_id")), 10, 64)
		specG, _ := strconv.ParseInt(strings.TrimSpace(c.QueryParam("spec_g")), 10, 64)
		limit, _ := strconv.Atoi(strings.TrimSpace(c.QueryParam("limit")))
		if fulfillment == nil {
			return miniInternalError(c)
		}
		rows, err := fulfillment.ListCustomerAssetInventoryLedger(c.Request().Context(), customerfulfillmentapp.CustomerAssetInventoryLedgerQuery{
			CustomerID: current.CurrentCustomerID, InventoryType: c.Param("inventory_type"), ItemID: itemID,
			BomSpecID: bomSpecID, SpecG: specG, Limit: limit,
		})
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		return c.JSON(http.StatusOK, map[string]any{"rows": rows})
	})

	accountHandler := func(c echo.Context) error {
		current, allowed, err := requireMiniCustomerFulfillmentContext(c, portal, customerportalapp.CapabilitySettlement)
		if err != nil || !allowed {
			return err
		}
		if fulfillment == nil {
			return miniInternalError(c)
		}
		page, _ := strconv.Atoi(strings.TrimSpace(c.QueryParam("page")))
		limit, _ := strconv.Atoi(strings.TrimSpace(c.QueryParam("limit")))
		unpaidOnly := false
		if raw := strings.TrimSpace(c.QueryParam("unpaid_only")); raw != "" {
			unpaidOnly, err = strconv.ParseBool(raw)
			if err != nil {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": "未付筛选无效"})
			}
		}
		query, err := customerfulfillmentapp.NormalizeAccountQuery(customerfulfillmentapp.AccountQuery{
			CustomerID: current.CurrentCustomerID, Query: strings.TrimSpace(c.QueryParam("q")),
			UnpaidOnly: unpaidOnly,
			View:       strings.TrimSpace(c.QueryParam("view")), ChargeType: strings.TrimSpace(c.QueryParam("charge_type")),
			DateFrom: c.QueryParam("date_from"), DateTo: c.QueryParam("date_to"), Period: c.QueryParam("period"),
			Anchor: c.QueryParam("anchor"), PayStatus: c.QueryParam("pay_status"), ShipStatus: c.QueryParam("ship_status"),
			Page: page, Limit: limit,
		})
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		path := c.Request().URL.Path
		isDocument := strings.HasSuffix(path, ".pdf") || strings.HasSuffix(path, ".xlsx")
		if isDocument && query.View == "order_fees" {
			query.ChargeType = ""
			query.Query, query.PayStatus, query.ShipStatus = "", "", ""
			query.Page, query.Limit = 1, 200
		}
		data, err := fulfillment.CustomerAccount(c.Request().Context(), query)
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		if isDocument {
			var body []byte
			contentType := "application/pdf"
			filename := "customer-statement.pdf"
			if strings.HasSuffix(path, ".xlsx") {
				if query.View == "order_fees" {
					body, err = excelinfra.RenderCustomerOrderFeeAccount(data)
				} else {
					body, err = excelinfra.RenderCustomerAccount(data)
				}
				contentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
				filename = "customer-fee-details.xlsx"
			} else {
				if query.View == "order_fees" {
					body, err = pdfinfra.RenderCustomerOrderFeeAccount(data)
				} else {
					body, err = pdfinfra.RenderCustomerAccount(data)
				}
				filename = "customer-fee-details.pdf"
			}
			if err != nil {
				return c.JSON(http.StatusInternalServerError, map[string]string{"error": "账单生成失败"})
			}
			c.Response().Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
			return c.Blob(http.StatusOK, contentType, body)
		}
		data.Paginate(query.Page, query.Limit)
		return c.JSON(http.StatusOK, data)
	}
	e.GET("/api/mini/customer-account", accountHandler)
	e.GET("/api/mini/customer-account/statements.pdf", accountHandler)
	e.GET("/api/mini/customer-account/statements.xlsx", accountHandler)

	e.POST("/api/mini/customer-account/settlements/:id/confirm", func(c echo.Context) error {
		current, allowed, err := requireMiniCustomerFulfillmentContext(c, portal, customerportalapp.CapabilitySettlement)
		if err != nil || !allowed {
			return err
		}
		settlementID, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
		var req struct {
			StatementRevision string `json:"statement_revision"`
		}
		if err != nil || settlementID <= 0 || c.Bind(&req) != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		if fulfillment == nil {
			return miniInternalError(c)
		}
		actor := strings.TrimSpace(current.EmployeeName)
		if actor == "" {
			actor = fmt.Sprintf("mini_user:%d", current.MiniUserID)
		}
		row, err := fulfillment.ConfirmCustomerStatement(c.Request().Context(), customerfulfillmentapp.ConfirmCustomerStatementCommand{
			CustomerID: current.CurrentCustomerID, SettlementID: settlementID, StatementRevision: req.StatementRevision,
			MiniUserID: current.MiniUserID, Actor: current.CustomerActor(actor),
		})
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		return c.JSON(http.StatusOK, row)
	})

	e.POST("/api/mini/customer-account/settlements/:id/disputes", func(c echo.Context) error {
		current, allowed, err := requireMiniCustomerFulfillmentContext(c, portal, customerportalapp.CapabilitySettlement)
		if err != nil || !allowed {
			return err
		}
		settlementID, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
		var req struct {
			StatementRevision string `json:"statement_revision"`
			FeeItemID         int64  `json:"fee_item_id"`
			Reason            string `json:"reason"`
		}
		if err != nil || settlementID <= 0 || c.Bind(&req) != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		if fulfillment == nil {
			return miniInternalError(c)
		}
		actor := strings.TrimSpace(current.EmployeeName)
		if actor == "" {
			actor = fmt.Sprintf("mini_user:%d", current.MiniUserID)
		}
		row, err := fulfillment.CreateCustomerStatementDispute(c.Request().Context(), customerfulfillmentapp.CreateCustomerStatementDisputeCommand{
			CustomerID: current.CurrentCustomerID, SettlementID: settlementID, FeeItemID: req.FeeItemID,
			StatementRevision: req.StatementRevision, Reason: req.Reason, MiniUserID: current.MiniUserID, Actor: current.CustomerActor(actor),
		})
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		return c.JSON(http.StatusCreated, row)
	})

	e.GET("/api/customer-portal/admin/customers/:id/statement-disputes", func(c echo.Context) error {
		if fulfillment == nil {
			return miniInternalError(c)
		}
		customerID, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
		if err != nil || customerID <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		data, err := fulfillment.CustomerAccount(c.Request().Context(), customerfulfillmentapp.AccountQuery{CustomerID: customerID, Page: 1, Limit: 200})
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		rows := make([]map[string]any, 0)
		for _, settlement := range data.Settlements {
			feeNames := make(map[int64]string, len(settlement.Fees))
			for _, fee := range settlement.Fees {
				feeNames[fee.ID] = fee.FeeName
			}
			for _, dispute := range settlement.Disputes {
				rows = append(rows, map[string]any{
					"id": dispute.ID, "customer_id": customerID, "customer_name": data.CustomerName,
					"settlement_id": settlement.ID, "settlement_no": settlement.SettlementNo,
					"fee_item_id": dispute.FeeItemID, "fee_name": feeNames[dispute.FeeItemID],
					"reason": dispute.Reason, "status": dispute.Status, "created_at": dispute.CreatedAt,
					"reply": dispute.Reply, "replied_by": dispute.RepliedBy, "replied_at": dispute.RepliedAt,
				})
			}
		}
		return c.JSON(http.StatusOK, map[string]any{"rows": rows})
	})

	e.POST("/api/customer-portal/admin/statement-disputes/:id/reply", func(c echo.Context) error {
		if fulfillment == nil {
			return miniInternalError(c)
		}
		disputeID, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
		var req struct {
			Reply  string `json:"reply"`
			Status string `json:"status"`
		}
		if err != nil || disputeID <= 0 || c.Bind(&req) != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		row, err := fulfillment.ReplyCustomerStatementDispute(c.Request().Context(), customerfulfillmentapp.ReplyCustomerStatementDisputeCommand{
			DisputeID: disputeID, Reply: req.Reply, Status: req.Status, Actor: supporthttp.ActorOf(c),
		})
		if err != nil {
			return miniCustomerFulfillmentError(c, err)
		}
		return c.JSON(http.StatusOK, row)
	})
}

func requireMiniCustomerFulfillmentContext(c echo.Context, portal Service, capabilities ...string) (customerportalapp.CurrentContext, bool, error) {
	if portal == nil {
		return customerportalapp.CurrentContext{}, false, miniInternalError(c)
	}
	token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
	if token == "" {
		return customerportalapp.CurrentContext{}, false, c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
	}
	current, err := portal.Me(c.Request().Context(), token)
	if err != nil {
		return customerportalapp.CurrentContext{}, false, miniSessionError(c, err)
	}
	if current.CurrentCustomerID <= 0 {
		return customerportalapp.CurrentContext{}, false, c.JSON(http.StatusForbidden, map[string]string{"error": "customer binding not found"})
	}
	if !current.HasAnyCapability(capabilities) {
		return customerportalapp.CurrentContext{}, false, c.JSON(http.StatusForbidden, map[string]string{"error": "capability not enabled"})
	}
	return current, true, nil
}

func bindMiniDirectShipPrincipal(c echo.Context, current customerportalapp.CurrentContext, cmd *customerfulfillmentapp.MiniDirectShipCommand) {
	cmd.CustomerID = current.CurrentCustomerID
	cmd.EmployeeID = current.EmployeeID
	if current.CanActForCustomer {
		cmd.EmployeeID = current.ActingEmployeeID
	}
	cmd.MiniUserID = current.MiniUserID
	cmd.Actor = miniCustomerFulfillmentActor(current)
	if cmd.IdempotencyKey == "" {
		cmd.IdempotencyKey = strings.TrimSpace(c.Request().Header.Get("Idempotency-Key"))
	}
}

func miniCustomerFulfillmentActor(current customerportalapp.CurrentContext) string {
	if current.EmployeeID > 0 {
		return fmt.Sprintf("mini_employee:%d", current.EmployeeID)
	}
	return current.CustomerActor(fmt.Sprintf("mini_user:%d", current.MiniUserID))
}

func miniCustomerFulfillmentError(c echo.Context, err error) error {
	message := strings.ToLower(strings.TrimSpace(err.Error()))
	switch {
	case strings.Contains(message, "更新客户端"):
		return c.JSON(http.StatusUpgradeRequired, map[string]string{"error": err.Error(), "code": "client_update_required"})
	case strings.Contains(message, "运费") || strings.Contains(message, "净重") || strings.Contains(message, "收件地区"):
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	case strings.Contains(message, "order_date invalid"):
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "订单日期格式不正确，请使用 YYYY-MM-DD"})
	case strings.Contains(message, "shipped_from invalid"):
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "发货开始日期格式不正确，请使用 YYYY-MM-DD"})
	case strings.Contains(message, "shipped_to invalid"):
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "发货结束日期格式不正确，请使用 YYYY-MM-DD"})
	case strings.Contains(message, "shipment date range invalid"):
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "发货开始日期不能晚于结束日期"})
	case errors.Is(err, customerfulfillmentapp.ErrPhysicalDispatchStockInsufficient):
		message := strings.TrimPrefix(err.Error(), customerfulfillmentapp.ErrPhysicalDispatchStockInsufficient.Error()+": ")
		return c.JSON(http.StatusConflict, map[string]string{"error": message, "code": "physical_stock_changed"})
	case errors.Is(err, customerfulfillmentapp.ErrMiniDirectShipStockInsufficient):
		return c.JSON(http.StatusConflict, map[string]string{"error": "客户可用库存及有效待入库权益不足，请先补购；本次代发未创建"})
	case errors.Is(err, customerfulfillmentapp.ErrMiniDirectShipIdempotency):
		return c.JSON(http.StatusConflict, map[string]string{"error": "该发货请求已提交，不能使用同一请求编号修改内容"})
	case errors.Is(err, customerfulfillmentapp.ErrMiniDirectShipPriceChanged):
		return c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, customerfulfillmentapp.ErrMiniDirectShipCannotCancel):
		return c.JSON(http.StatusConflict, map[string]string{"error": "订单已进入 ERP 履约或已经发货，不能在小程序直接取消"})
	case errors.Is(err, customerfulfillmentapp.ErrMiniDirectShipRequestNotFound):
		return c.JSON(http.StatusNotFound, map[string]string{"error": "未找到该发货申请"})
	case errors.Is(err, customerfulfillmentapp.ErrMiniDirectShipUnavailable):
		return miniInternalError(c)
	case strings.HasPrefix(message, "customer capability ") && strings.HasSuffix(message, " unavailable"):
		return c.JSON(http.StatusForbidden, map[string]string{"error": "当前客户尚未开通该服务"})
	case strings.Contains(message, "账单内容已更新") || strings.Contains(message, "未处理异议"):
		return c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
	case strings.Contains(message, "账单") || strings.Contains(message, "异议") || strings.Contains(message, "费用项"):
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	case strings.Contains(message, "价格表") || strings.Contains(message, "当前有效数量档位"):
		return c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
	case strings.Contains(message, "代发费用") || strings.Contains(message, "留厂购货") || strings.Contains(message, "留厂目标仓") || strings.Contains(message, "代发场景") || strings.Contains(message, "代发服务费") || strings.Contains(message, "交付方式") || strings.Contains(message, "运费模板") || strings.Contains(message, "计算运费") || strings.Contains(message, "客户成品仓") || strings.Contains(message, "固定价"):
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	case miniCustomerOrderItemValidationError(message):
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "商品规格或数量不完整，请重新选择商品与规格"})
	case miniCustomerFulfillmentValidationError(err):
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "发货信息不完整，请检查收件信息和商品数量"})
	default:
		return miniInternalError(c)
	}
}

func miniCustomerOrderItemValidationError(message string) bool {
	for _, prefix := range []string{"product required", "items required", "spec required", "quantity required", "bom_spec_id required", "bom_variant_id mismatch", "canonical bom spec must not use spec_g"} {
		if strings.HasPrefix(message, prefix) {
			return true
		}
	}
	return message == "product_bom_spec_not_configured" || message == "bom spec is not published for product" || strings.HasPrefix(message, "product ") && strings.HasSuffix(message, " unavailable")
}

func miniCustomerFulfillmentValidationError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(strings.TrimSpace(err.Error()))
	return strings.Contains(message, " required") || strings.Contains(message, " invalid") || strings.Contains(message, " too long") || strings.Contains(message, " unavailable")
}
