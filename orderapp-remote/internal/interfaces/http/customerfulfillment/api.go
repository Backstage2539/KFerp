package customerfulfillment

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	customerapp "orderapp/internal/application/customer"
	app "orderapp/internal/application/customerfulfillment"
	customerportalapp "orderapp/internal/application/customerportal"
	messagecenterapp "orderapp/internal/application/messagecenter"
	"orderapp/internal/interfaces/http/support"

	"github.com/labstack/echo/v4"
)

type api struct {
	authz            support.AuthzService
	assetDir         string
	svc              Service
	customers        CustomerDirectory
	messages         MessagePublisher
	sales            SalesSaver
	sharedProcessing SharedProcessingService
}

const externalUsersRouteSegment = "external-users"

func (a api) listCustomers(c echo.Context) error {
	if a.customers == nil {
		return customerFulfillmentError(c, http.StatusInternalServerError, fmt.Errorf("customer directory unavailable"))
	}
	q := strings.TrimSpace(c.QueryParam("q"))
	limit, _ := strconv.Atoi(strings.TrimSpace(c.QueryParam("limit")))
	if limit <= 0 {
		limit = 80
	}
	if limit > 200 {
		limit = 200
	}
	offset, _ := strconv.Atoi(strings.TrimSpace(c.QueryParam("offset")))
	if offset < 0 {
		offset = 0
	}
	result, err := a.customers.List(c.Request().Context(), customerapp.ListQuery{Query: q, Limit: limit, Offset: offset})
	if err != nil {
		return customerFulfillmentError(c, http.StatusInternalServerError, err)
	}
	rows := make([]customerapp.CustomerRow, 0, len(result.Rows))
	for _, row := range result.Rows {
		if !row.Active {
			continue
		}
		available, err := a.svc.CustomerERPWorkbenchAvailable(c.Request().Context(), row.ID)
		if err != nil {
			return customerFulfillmentError(c, http.StatusInternalServerError, err)
		}
		if row.PortalEnabled || available {
			rows = append(rows, row)
		}
	}
	return c.JSON(http.StatusOK, map[string]any{
		"customers": rows,
		"limit":     limit,
		"offset":    offset,
		"has_next":  result.HasNext,
	})
}

func (a api) hasActiveERPBinding(c echo.Context, customerID int64) (bool, error) {
	if a.svc == nil || customerID <= 0 {
		return false, nil
	}
	users, err := a.svc.ListExternalUsers(c.Request().Context(), customerID)
	if err != nil {
		return false, err
	}
	for _, user := range users {
		if strings.TrimSpace(user.BindingStatus) != "active" {
			continue
		}
		if strings.TrimSpace(user.Phone) == "" || !user.HasPassword || !user.LoginEnabled {
			continue
		}
		return true, nil
	}
	return false, nil
}

func (a api) customerPortalOverview(c echo.Context) error {
	employeeID := support.CurrentEmployeeID(c)
	if employeeID <= 0 {
		return customerFulfillmentError(c, http.StatusUnauthorized, fmt.Errorf("employee required"))
	}
	overview, err := a.svc.CustomerPortalOverview(c.Request().Context(), employeeID)
	if err != nil {
		return customerPortalError(c, err)
	}
	return c.JSON(http.StatusOK, overview)
}

func (a api) customerPortalOptions(c echo.Context) error {
	employeeID := support.CurrentEmployeeID(c)
	if employeeID <= 0 {
		return customerFulfillmentError(c, http.StatusUnauthorized, fmt.Errorf("employee required"))
	}
	options, err := a.svc.CustomerPortalOptions(c.Request().Context(), employeeID)
	if err != nil {
		return customerPortalError(c, err)
	}
	return c.JSON(http.StatusOK, options)
}

func (a api) internalCustomerPortalOverview(c echo.Context) error {
	customerID, err := parseID(c.Param("customer_id"), "customer")
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	overview, err := a.svc.InternalCustomerPortalOverview(c.Request().Context(), customerID)
	if err != nil {
		return customerPortalError(c, err)
	}
	return c.JSON(http.StatusOK, overview)
}

func (a api) internalCustomerPortalOptions(c echo.Context) error {
	customerID, err := parseID(c.Param("customer_id"), "customer")
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	options, err := a.svc.InternalCustomerPortalOptions(c.Request().Context(), customerID)
	if err != nil {
		return customerPortalError(c, err)
	}
	return c.JSON(http.StatusOK, options)
}

type sharedProcessingRequestPayload struct {
	customerportalapp.ProcessingWorkOrderInput
	IdempotencyKey         string                                           `json:"idempotency_key"`
	Items                  []customerportalapp.ProcessingRequestItemCommand `json:"items"`
	Note                   string                                           `json:"note"`
	ExpectedCompletionDate string                                           `json:"expected_completion_date"`
}

func (a api) sharedProcessingReadScope(c echo.Context) (app.CustomerPortalOverview, error) {
	if raw := strings.TrimSpace(c.Param("customer_id")); raw != "" {
		id, err := parseID(raw, "customer")
		if err != nil {
			return app.CustomerPortalOverview{}, echo.NewHTTPError(http.StatusBadRequest, "invalid customer")
		}
		overview, err := a.svc.InternalCustomerPortalOverview(c.Request().Context(), id)
		if err != nil || overview.CustomerID != id {
			return app.CustomerPortalOverview{}, echo.NewHTTPError(http.StatusNotFound, "customer not found")
		}
		return overview, nil
	}
	return a.portalWorkbenchScope(c, "")
}

func (a api) sharedProcessingScope(c echo.Context) (app.CustomerPortalOverview, error) {
	scope, err := a.sharedProcessingReadScope(c)
	if err != nil {
		return scope, err
	}
	if !portalHasCapability(scope, customerportalapp.CapabilityProcessing) {
		return app.CustomerPortalOverview{}, echo.NewHTTPError(http.StatusForbidden, "客户未开通代加工")
	}
	return scope, nil
}

func (a api) sharedProcessingCatalog(c echo.Context) error {
	if a.sharedProcessing == nil {
		return customerFulfillmentError(c, http.StatusInternalServerError, fmt.Errorf("processing service unavailable"))
	}
	scope, err := a.sharedProcessingScope(c)
	if err != nil {
		return err
	}
	customerID := scope.CustomerID
	var options app.CustomerFulfillmentOptions
	if strings.TrimSpace(c.Param("customer_id")) == "" {
		options, err = a.svc.CustomerPortalOptions(c.Request().Context(), support.CurrentEmployeeID(c))
	} else {
		options, err = a.svc.InternalCustomerPortalOptions(c.Request().Context(), customerID)
	}
	if err != nil {
		return customerPortalError(c, err)
	}
	productIDs := make([]int64, 0, len(options.CustomerSKUs))
	seen := map[int64]bool{}
	for _, product := range options.CustomerSKUs {
		if product.ProductID > 0 && !seen[product.ProductID] {
			seen[product.ProductID] = true
			productIDs = append(productIDs, product.ProductID)
		}
		if product.BaseProductID > 0 && !seen[product.BaseProductID] {
			seen[product.BaseProductID] = true
			productIDs = append(productIDs, product.BaseProductID)
		}
	}
	targets, err := a.sharedProcessing.ListProcessingCatalogTargetsForCustomer(c.Request().Context(), customerID, productIDs)
	if err != nil {
		return customerPortalError(c, err)
	}
	return c.JSON(http.StatusOK, map[string]any{"current_customer_id": customerID, "products": options.CustomerSKUs, "targets": targets})
}

func (a api) increaseSharedProcessingRequest(c echo.Context) error {
	service, ok := a.sharedProcessing.(interface {
		IncreaseProcessingRequestForCustomer(context.Context, customerportalapp.ProcessingIncreaseCommand) (customerportalapp.ProcessingRequest, error)
	})
	if !ok {
		return customerFulfillmentError(c, http.StatusInternalServerError, fmt.Errorf("processing service unavailable"))
	}
	scope, err := a.sharedProcessingScope(c)
	if err != nil {
		return err
	}
	customerID := scope.CustomerID
	var cmd customerportalapp.ProcessingIncreaseCommand
	if err := c.Bind(&cmd); err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, fmt.Errorf("invalid request"))
	}
	cmd.CustomerID = customerID
	cmd.RequestID, _ = strconv.ParseInt(c.Param("id"), 10, 64)
	cmd.Operator = currentCustomerFulfillmentActor(c)
	row, err := service.IncreaseProcessingRequestForCustomer(c.Request().Context(), cmd)
	if err != nil {
		return customerPortalError(c, customerportalapp.ProcessingResultError(err, portalHasCapability(scope, customerportalapp.CapabilitySettlement)))
	}
	return c.JSON(http.StatusOK, map[string]any{"request": row.WithFeeVisibility(portalHasCapability(scope, customerportalapp.CapabilitySettlement)).WithRoastReviewVisibility(strings.TrimSpace(c.Param("customer_id")) != "")})
}

func (a api) processingRequestByWorkOrder(c echo.Context) error {
	if a.sharedProcessing == nil {
		return customerFulfillmentError(c, http.StatusInternalServerError, fmt.Errorf("processing service unavailable"))
	}
	scope, err := a.sharedProcessingReadScope(c)
	if err != nil {
		return err
	}
	id, err := parseID(c.Param("id"), "work order")
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	row, err := a.sharedProcessing.ProcessingRequestByWorkOrder(c.Request().Context(), scope.CustomerID, id)
	if err != nil {
		return customerPortalError(c, err)
	}
	if row == nil {
		return c.JSON(http.StatusOK, map[string]any{"request": nil})
	}
	return c.JSON(http.StatusOK, map[string]any{"request": row.WithFeeVisibility(portalHasCapability(scope, customerportalapp.CapabilitySettlement)).WithRoastReviewVisibility(strings.TrimSpace(c.Param("customer_id")) != "")})
}

func (a api) getSharedProcessingRequest(c echo.Context) error {
	if a.sharedProcessing == nil {
		return customerFulfillmentError(c, http.StatusInternalServerError, fmt.Errorf("processing service unavailable"))
	}
	scope, err := a.sharedProcessingReadScope(c)
	if err != nil {
		return err
	}
	id, err := parseID(c.Param("id"), "processing request")
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	result, err := a.sharedProcessing.GetProcessingRequestForCustomer(c.Request().Context(), scope.CustomerID, id)
	if err != nil {
		if err.Error() == "processing request not found" {
			return customerFulfillmentError(c, http.StatusNotFound, err)
		}
		return customerPortalError(c, err)
	}
	return c.JSON(http.StatusOK, map[string]any{"request": result.WithFeeVisibility(portalHasCapability(scope, customerportalapp.CapabilitySettlement)).WithRoastReviewVisibility(strings.TrimSpace(c.Param("customer_id")) != "")})
}

func (a api) listSharedProcessingRequests(c echo.Context) error {
	if a.sharedProcessing == nil {
		return customerFulfillmentError(c, http.StatusInternalServerError, fmt.Errorf("processing service unavailable"))
	}
	scope, err := a.sharedProcessingReadScope(c)
	if err != nil {
		return err
	}
	customerID := scope.CustomerID
	if number := c.QueryParam("request_no"); number != "" {
		reader, ok := a.sharedProcessing.(customerportalapp.ProcessingRequestNumberReader)
		if !ok {
			return echo.NewHTTPError(http.StatusServiceUnavailable, "工单号查询不可用")
		}
		refs, err := reader.ProcessingRequestWithNumber(c.Request().Context(), customerID, number)
		if err != nil {
			return customerPortalError(c, err)
		}
		return c.JSON(http.StatusOK, map[string]any{"rows": refs})
	}
	if value := c.QueryParam("order_id"); value != "" {
		order, err := parseID(value, "order")
		if err != nil {
			return customerFulfillmentError(c, http.StatusBadRequest, err)
		}
		reader, ok := a.sharedProcessing.(customerportalapp.ProcessingOrderSourcesReader)
		if !ok {
			return echo.NewHTTPError(http.StatusServiceUnavailable, "工单来源查询不可用")
		}
		refs, err := reader.ProcessingSourcesForOrder(c.Request().Context(), customerID, order)
		if err != nil {
			return customerPortalError(c, err)
		}
		return c.JSON(http.StatusOK, map[string]any{"rows": refs})
	}
	limit, _ := strconv.Atoi(strings.TrimSpace(c.QueryParam("limit")))
	var rows []customerportalapp.ProcessingRequest
	hasNext := false
	if raw := c.QueryParam("page"); raw != "" {
		page, parseErr := strconv.Atoi(raw)
		if parseErr != nil || page <= 0 || page > 1000000 || limit < 1 || limit > 200 {
			return customerFulfillmentError(c, http.StatusBadRequest, fmt.Errorf("工单分页参数无效"))
		}
		reader, ok := a.sharedProcessing.(customerportalapp.ProcessingRequestPageReader)
		if !ok {
			return echo.NewHTTPError(http.StatusServiceUnavailable, "工单分页查询不可用")
		}
		rows, err = reader.ListProcessingRequestPage(c.Request().Context(), customerID, limit+1, (page-1)*limit)
		if len(rows) > limit {
			rows = rows[:limit]
			hasNext = true
		}
	} else {
		rows, err = a.sharedProcessing.ListProcessingRequestsForCustomer(c.Request().Context(), customerID, limit)
	}
	if err != nil {
		return customerPortalError(c, err)
	}
	for i := range rows {
		rows[i] = rows[i].WithFeeVisibility(portalHasCapability(scope, customerportalapp.CapabilitySettlement)).WithRoastReviewVisibility(strings.TrimSpace(c.Param("customer_id")) != "")
	}
	return c.JSON(http.StatusOK, map[string]any{"rows": rows, "has_next": hasNext})
}

func (a api) previewSharedProcessingRequest(c echo.Context) error {
	if a.sharedProcessing == nil {
		return customerFulfillmentError(c, http.StatusInternalServerError, fmt.Errorf("processing service unavailable"))
	}
	scope, err := a.sharedProcessingScope(c)
	if err != nil {
		return err
	}
	customerID := scope.CustomerID
	var req sharedProcessingRequestPayload
	if err := c.Bind(&req); err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, fmt.Errorf("invalid request"))
	}
	if req.PendingRequestID != 0 || req.ClosePending {
		return customerFulfillmentError(c, http.StatusForbidden, fmt.Errorf("请在生产计划核料和安排生产"))
	}
	preview, err := a.sharedProcessing.PreviewProcessingRequestForCustomer(c.Request().Context(), customerportalapp.CreateProcessingRequestCommand{
		ProcessingWorkOrderInput: req.ProcessingWorkOrderInput, FulfillmentOrder: true, CustomerID: customerID, Items: req.Items,
	})
	if err != nil {
		return customerPortalError(c, err)
	}
	return c.JSON(http.StatusOK, preview.WithFeeVisibility(portalHasCapability(scope, customerportalapp.CapabilitySettlement)))
}

func (a api) submitSharedProcessingRequest(c echo.Context) error {
	if a.sharedProcessing == nil {
		return customerFulfillmentError(c, http.StatusInternalServerError, fmt.Errorf("processing service unavailable"))
	}
	scope, err := a.sharedProcessingScope(c)
	if err != nil {
		return err
	}
	customerID := scope.CustomerID
	var req sharedProcessingRequestPayload
	if err := c.Bind(&req); err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, fmt.Errorf("invalid request"))
	}
	closeRemaining := strings.TrimSpace(c.Param("customer_id")) != "" && req.ClosePending && req.PendingRequestID > 0 && req.Qty == 0
	if (req.PendingRequestID != 0 || req.ClosePending) && !closeRemaining {
		return customerFulfillmentError(c, http.StatusForbidden, fmt.Errorf("请在生产计划核料和安排生产"))
	}
	row, err := a.sharedProcessing.CreateProcessingRequestForCustomer(c.Request().Context(), customerportalapp.CreateProcessingRequestCommand{
		ProcessingWorkOrderInput: req.ProcessingWorkOrderInput, ManageBatches: closeRemaining, FulfillmentOrder: !closeRemaining,
		CustomerID: customerID, CreatedBy: currentCustomerFulfillmentActor(c), IdempotencyKey: req.IdempotencyKey,
		Items: req.Items, Note: req.Note, ExpectedCompletionDate: req.ExpectedCompletionDate,
	})
	if err != nil {
		var unavailable *customerportalapp.ProcessingMaterialsUnavailableError
		if errors.As(err, &unavailable) {
			return c.JSON(http.StatusConflict, map[string]any{"error": "原料或包材可用量已变化，请按最新预览调整", "preview": unavailable.Preview.WithFeeVisibility(portalHasCapability(scope, customerportalapp.CapabilitySettlement))})
		}
		return customerPortalError(c, err)
	}
	return c.JSON(http.StatusOK, row.WithFeeVisibility(portalHasCapability(scope, customerportalapp.CapabilitySettlement)).WithRoastReviewVisibility(strings.TrimSpace(c.Param("customer_id")) != ""))
}

func (a api) submitCustomerProcessingWorkOrder(c echo.Context) error {
	employeeID := support.CurrentEmployeeID(c)
	if employeeID <= 0 {
		return customerFulfillmentError(c, http.StatusUnauthorized, fmt.Errorf("employee required"))
	}
	var req struct {
		ProductID          int64  `json:"product_id"`
		ProductName        string `json:"product_name"`
		RawBeanItemID      int64  `json:"raw_bean_item_id"`
		RawBeanName        string `json:"raw_bean_name"`
		InputQuantityG     int64  `json:"input_quantity_g"`
		PlannedOutputUnits int64  `json:"planned_output_units"`
		ExpectedDate       string `json:"expected_date"`
		Note               string `json:"note"`
	}
	if err := c.Bind(&req); err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, fmt.Errorf("invalid request"))
	}
	row, err := a.svc.SubmitCustomerProcessingWorkOrder(c.Request().Context(), app.SubmitCustomerProcessingWorkOrderCommand{
		EmployeeID:         employeeID,
		ProductID:          req.ProductID,
		ProductName:        req.ProductName,
		RawBeanItemID:      req.RawBeanItemID,
		RawBeanName:        req.RawBeanName,
		InputQuantityG:     req.InputQuantityG,
		PlannedOutputUnits: req.PlannedOutputUnits,
		ExpectedDate:       req.ExpectedDate,
		Note:               req.Note,
	})
	if err != nil {
		return customerPortalError(c, err)
	}
	return c.JSON(http.StatusOK, row)
}

func (a api) submitCustomerDirectShipOrder(c echo.Context) error {
	employeeID := support.CurrentEmployeeID(c)
	if employeeID <= 0 {
		return customerFulfillmentError(c, http.StatusUnauthorized, fmt.Errorf("employee required"))
	}
	var req struct {
		ReceiverName    string `json:"receiver_name"`
		ReceiverPhone   string `json:"receiver_phone"`
		ReceiverAddress string `json:"receiver_address"`
		ReceiverCompany string `json:"receiver_company"`
		ProductID       int64  `json:"product_id"`
		ProductName     string `json:"product_name"`
		Spec            string `json:"spec"`
		QuantityUnits   int64  `json:"quantity_units"`
		Items           []struct {
			ProductID                          int64  `json:"product_id"`
			BomSpecID                          int64  `json:"bom_spec_id"`
			BomVariantID                       int64  `json:"bom_variant_id"`
			BomSpecKey                         string `json:"bom_spec_key"`
			BomSpecName                        string `json:"bom_spec_name"`
			InventoryUnit                      string `json:"inventory_unit"`
			CustomerProductAliasID             int64  `json:"customer_product_alias_id"`
			CustomerProductReferenceID         int64  `json:"customer_product_reference_id"`
			CustomerProductDisplayNameSnapshot string `json:"customer_product_display_name_snapshot"`
			CustomerItemCodeSnapshot           string `json:"customer_item_code_snapshot"`
			ProductCodeSnapshot                string `json:"product_code_snapshot"`
			ProductNameSnapshot                string `json:"product_name_snapshot"`
			ProductName                        string `json:"product_name"`
			Spec                               string `json:"spec"`
			SpecG                              int64  `json:"spec_g"`
			SalesUnit                          string `json:"sales_unit"`
			QuantityUnits                      int64  `json:"quantity_units"`
			Note                               string `json:"note"`
		} `json:"items"`
		Note string `json:"note"`
	}
	if err := c.Bind(&req); err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, fmt.Errorf("invalid request"))
	}
	items := make([]app.SubmitCustomerDirectShipOrderItem, 0, len(req.Items))
	for _, item := range req.Items {
		items = append(items, app.SubmitCustomerDirectShipOrderItem{
			ProductID:                          item.ProductID,
			BomSpecID:                          item.BomSpecID,
			BomVariantID:                       item.BomVariantID,
			BomSpecKey:                         item.BomSpecKey,
			BomSpecName:                        item.BomSpecName,
			InventoryUnit:                      item.InventoryUnit,
			CustomerProductAliasID:             item.CustomerProductAliasID,
			CustomerProductReferenceID:         item.CustomerProductReferenceID,
			CustomerProductDisplayNameSnapshot: item.CustomerProductDisplayNameSnapshot,
			CustomerItemCodeSnapshot:           item.CustomerItemCodeSnapshot,
			ProductCodeSnapshot:                item.ProductCodeSnapshot,
			ProductNameSnapshot:                item.ProductNameSnapshot,
			ProductName:                        item.ProductName,
			Spec:                               item.Spec,
			SpecG:                              item.SpecG,
			SalesUnit:                          item.SalesUnit,
			QuantityUnits:                      item.QuantityUnits,
			Note:                               item.Note,
		})
	}
	row, err := a.svc.SubmitCustomerDirectShipOrder(c.Request().Context(), app.SubmitCustomerDirectShipOrderCommand{
		EmployeeID:      employeeID,
		ReceiverName:    req.ReceiverName,
		ReceiverPhone:   req.ReceiverPhone,
		ReceiverAddress: req.ReceiverAddress,
		ReceiverCompany: req.ReceiverCompany,
		ProductID:       req.ProductID,
		ProductName:     req.ProductName,
		Spec:            req.Spec,
		QuantityUnits:   req.QuantityUnits,
		Items:           items,
		Note:            req.Note,
		Actor:           currentCustomerFulfillmentActor(c),
	})
	if err != nil {
		return customerPortalError(c, err)
	}
	a.publishCustomerFulfillmentDirectShipOrderCreated(c, row)
	return c.JSON(http.StatusOK, row)
}

func (a api) publishCustomerFulfillmentDirectShipOrderCreated(c echo.Context, row app.DirectShipOrderSummary) {
	if a.messages == nil || row.OrderID <= 0 {
		return
	}
	_, _ = a.messages.Publish(c.Request().Context(), messagecenterapp.PublishCommand{
		EventKey:   "order.created." + strconv.FormatInt(row.OrderID, 10),
		Topic:      "orders",
		EventType:  "order.created",
		SourceType: "order",
		SourceID:   row.OrderID,
		Actor:      support.ActorOf(c),
		Title:      "新订单 " + strings.TrimSpace(row.OrderNo),
		Body:       "客户履约代发订单已提交",
		Tone:       "success",
		Payload: map[string]any{
			"order_id":            row.OrderID,
			"order_no":            row.OrderNo,
			"portal_service_code": "direct_ship",
			"orders_scope":        "fulfillment",
			"highlight_order_id":  row.OrderID,
		},
		Deliveries: []messagecenterapp.DeliveryCommand{{
			Channel:    messagecenterapp.ChannelERPPlatform,
			TargetType: "permission",
			TargetKey:  "orders.read",
		}},
	})
}

func (a api) submitInternalProcessingWorkOrder(c echo.Context) error {
	customerID, err := parseID(c.Param("customer_id"), "customer")
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	var req struct {
		ProductID          int64  `json:"product_id"`
		ProductName        string `json:"product_name"`
		RawBeanItemID      int64  `json:"raw_bean_item_id"`
		RawBeanName        string `json:"raw_bean_name"`
		InputQuantityG     int64  `json:"input_quantity_g"`
		PlannedOutputUnits int64  `json:"planned_output_units"`
		ExpectedDate       string `json:"expected_date"`
		Note               string `json:"note"`
	}
	if err := c.Bind(&req); err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, fmt.Errorf("invalid request"))
	}
	row, err := a.svc.SubmitCustomerProcessingWorkOrder(c.Request().Context(), app.SubmitCustomerProcessingWorkOrderCommand{
		EmployeeID:         support.CurrentEmployeeID(c),
		CustomerID:         customerID,
		ProductID:          req.ProductID,
		ProductName:        req.ProductName,
		RawBeanItemID:      req.RawBeanItemID,
		RawBeanName:        req.RawBeanName,
		InputQuantityG:     req.InputQuantityG,
		PlannedOutputUnits: req.PlannedOutputUnits,
		ExpectedDate:       req.ExpectedDate,
		Note:               req.Note,
	})
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	return c.JSON(http.StatusOK, row)
}

func (a api) submitInternalDirectShipOrder(c echo.Context) error {
	customerID, err := parseID(c.Param("customer_id"), "customer")
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	var req struct {
		ReceiverName    string  `json:"receiver_name"`
		ReceiverPhone   string  `json:"receiver_phone"`
		ReceiverAddress string  `json:"receiver_address"`
		ReceiverCompany string  `json:"receiver_company"`
		ShippingAmount  float64 `json:"shipping_amount"`
		ProductID       int64   `json:"product_id"`
		ProductName     string  `json:"product_name"`
		Spec            string  `json:"spec"`
		QuantityUnits   int64   `json:"quantity_units"`
		Items           []struct {
			ProductID                          int64   `json:"product_id"`
			BomSpecID                          int64   `json:"bom_spec_id"`
			BomVariantID                       int64   `json:"bom_variant_id"`
			BomSpecKey                         string  `json:"bom_spec_key"`
			BomSpecName                        string  `json:"bom_spec_name"`
			InventoryUnit                      string  `json:"inventory_unit"`
			CustomerProductAliasID             int64   `json:"customer_product_alias_id"`
			CustomerProductReferenceID         int64   `json:"customer_product_reference_id"`
			CustomerProductDisplayNameSnapshot string  `json:"customer_product_display_name_snapshot"`
			CustomerItemCodeSnapshot           string  `json:"customer_item_code_snapshot"`
			ProductCodeSnapshot                string  `json:"product_code_snapshot"`
			ProductNameSnapshot                string  `json:"product_name_snapshot"`
			ProductName                        string  `json:"product_name"`
			Spec                               string  `json:"spec"`
			SpecG                              int64   `json:"spec_g"`
			SalesUnit                          string  `json:"sales_unit"`
			QuantityUnits                      int64   `json:"quantity_units"`
			DiscountType                       string  `json:"discount_type"`
			DiscountValue                      float64 `json:"discount_value"`
			Note                               string  `json:"note"`
		} `json:"items"`
		Note string `json:"note"`
	}
	if err := c.Bind(&req); err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, fmt.Errorf("invalid request"))
	}
	items := make([]app.SubmitCustomerDirectShipOrderItem, 0, len(req.Items))
	for _, item := range req.Items {
		items = append(items, app.SubmitCustomerDirectShipOrderItem{
			ProductID:                          item.ProductID,
			BomSpecID:                          item.BomSpecID,
			BomVariantID:                       item.BomVariantID,
			BomSpecKey:                         item.BomSpecKey,
			BomSpecName:                        item.BomSpecName,
			InventoryUnit:                      item.InventoryUnit,
			CustomerProductAliasID:             item.CustomerProductAliasID,
			CustomerProductReferenceID:         item.CustomerProductReferenceID,
			CustomerProductDisplayNameSnapshot: item.CustomerProductDisplayNameSnapshot,
			CustomerItemCodeSnapshot:           item.CustomerItemCodeSnapshot,
			ProductCodeSnapshot:                item.ProductCodeSnapshot,
			ProductNameSnapshot:                item.ProductNameSnapshot,
			ProductName:                        item.ProductName,
			Spec:                               item.Spec,
			SpecG:                              item.SpecG,
			SalesUnit:                          item.SalesUnit,
			QuantityUnits:                      item.QuantityUnits,
			DiscountType:                       item.DiscountType,
			DiscountValue:                      item.DiscountValue,
			Note:                               item.Note,
		})
	}
	row, err := a.svc.SubmitCustomerDirectShipOrder(c.Request().Context(), app.SubmitCustomerDirectShipOrderCommand{
		EmployeeID:      support.CurrentEmployeeID(c),
		CustomerID:      customerID,
		ReceiverName:    req.ReceiverName,
		ReceiverPhone:   req.ReceiverPhone,
		ReceiverAddress: req.ReceiverAddress,
		ReceiverCompany: req.ReceiverCompany,
		ShippingAmount:  req.ShippingAmount,
		ProductID:       req.ProductID,
		ProductName:     req.ProductName,
		Spec:            req.Spec,
		QuantityUnits:   req.QuantityUnits,
		Items:           items,
		Note:            req.Note,
		Actor:           currentCustomerFulfillmentActor(c),
	})
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	return c.JSON(http.StatusOK, row)
}

func (a api) overview(c echo.Context) error {
	customerID, err := parseID(c.Param("customer_id"), "customer")
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	overview, err := a.svc.Overview(c.Request().Context(), app.OverviewQuery{CustomerID: customerID})
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	return c.JSON(http.StatusOK, overview)
}

func (a api) options(c echo.Context) error {
	customerID, err := parseID(c.Param("customer_id"), "customer")
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	options, err := a.svc.CustomerFulfillmentOptions(c.Request().Context(), customerID)
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	return c.JSON(http.StatusOK, options)
}

func (a api) createSettlement(c echo.Context) error {
	customerID, err := parseID(c.Param("customer_id"), "customer")
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	var req struct {
		PeriodFrom  string   `json:"period_from"`
		PeriodTo    string   `json:"period_to"`
		ChargeTypes []string `json:"charge_types"`
	}
	if err := c.Bind(&req); err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	req.PeriodFrom = strings.TrimSpace(req.PeriodFrom)
	req.PeriodTo = strings.TrimSpace(req.PeriodTo)
	if req.PeriodFrom == "" || req.PeriodTo == "" {
		return customerFulfillmentError(c, http.StatusBadRequest, fmt.Errorf("period required"))
	}
	result, err := a.svc.CreateSettlement(c.Request().Context(), app.CreateSettlementCommand{
		CustomerID:  customerID,
		PeriodFrom:  req.PeriodFrom,
		PeriodTo:    req.PeriodTo,
		ChargeTypes: req.ChargeTypes,
		CreatedBy:   currentCustomerFulfillmentActor(c),
	})
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	return c.JSON(http.StatusOK, result)
}

func (a api) adjustCustodyInventory(c echo.Context) error {
	customerID, err := parseID(c.Param("customer_id"), "customer")
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	var req struct {
		ItemType           string `json:"item_type"`
		ItemName           string `json:"item_name"`
		Spec               string `json:"spec"`
		QuantityGDelta     int64  `json:"quantity_g_delta"`
		QuantityUnitsDelta int64  `json:"quantity_units_delta"`
		Note               string `json:"note"`
	}
	if err := c.Bind(&req); err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, fmt.Errorf("invalid request"))
	}
	row, err := a.svc.AdjustCustodyInventory(c.Request().Context(), app.AdjustCustodyInventoryCommand{
		CustomerID:         customerID,
		ItemType:           req.ItemType,
		ItemName:           req.ItemName,
		Spec:               req.Spec,
		QuantityGDelta:     req.QuantityGDelta,
		QuantityUnitsDelta: req.QuantityUnitsDelta,
		Note:               req.Note,
		Actor:              currentCustomerFulfillmentActor(c),
	})
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	return c.JSON(http.StatusOK, row)
}

func (a api) listERPBindings(c echo.Context) error {
	customerID, err := parseID(c.Param("customer_id"), "customer")
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	rows, err := a.svc.ListCustomerERPBindings(c.Request().Context(), customerID)
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	return c.JSON(http.StatusOK, map[string]any{"bindings": rows})
}

func (a api) upsertERPBinding(c echo.Context) error {
	customerID, err := parseID(c.Param("customer_id"), "customer")
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	var req struct {
		EmployeeID int64  `json:"employee_id"`
		Role       string `json:"role"`
		Status     string `json:"status"`
	}
	if err := c.Bind(&req); err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, fmt.Errorf("invalid request"))
	}
	row, err := a.svc.UpsertCustomerERPBinding(c.Request().Context(), app.UpsertCustomerERPBindingCommand{
		CustomerID: customerID,
		EmployeeID: req.EmployeeID,
		Role:       req.Role,
		Status:     req.Status,
		Actor:      currentCustomerFulfillmentActor(c),
	})
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	return c.JSON(http.StatusOK, row)
}

func (a api) listExternalUsers(c echo.Context) error {
	customerID, err := parseID(c.Param("customer_id"), "customer")
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	rows, err := a.svc.ListExternalUsers(c.Request().Context(), customerID)
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	return c.JSON(http.StatusOK, map[string]any{"users": rows})
}

func (a api) CreateExternalUser(c echo.Context) error {
	customerID, err := parseID(c.Param("customer_id"), "customer")
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	var req struct {
		Name     string `json:"name"`
		Phone    string `json:"phone"`
		Password string `json:"password"`
	}
	if err := c.Bind(&req); err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, fmt.Errorf("invalid request"))
	}
	row, err := a.svc.CreateExternalUser(c.Request().Context(), app.CreateExternalUserCommand{
		CustomerID: customerID,
		Name:       req.Name,
		Phone:      req.Phone,
		Password:   req.Password,
		Actor:      currentCustomerFulfillmentActor(c),
	})
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	return c.JSON(http.StatusOK, row)
}

func (a api) ResetExternalUserPassword(c echo.Context) error {
	customerID, err := parseID(c.Param("customer_id"), "customer")
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	employeeID, err := parseID(c.Param("employee_id"), "employee")
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := c.Bind(&req); err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, fmt.Errorf("invalid request"))
	}
	row, err := a.svc.ResetExternalUserPassword(c.Request().Context(), app.ResetExternalUserPasswordCommand{
		CustomerID: customerID,
		EmployeeID: employeeID,
		Password:   req.Password,
		Actor:      currentCustomerFulfillmentActor(c),
	})
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	return c.JSON(http.StatusOK, row)
}

func (a api) SetExternalUserLoginEnabled(c echo.Context) error {
	customerID, err := parseID(c.Param("customer_id"), "customer")
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	employeeID, err := parseID(c.Param("employee_id"), "employee")
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	var req struct {
		LoginEnabled bool `json:"login_enabled"`
	}
	if err := c.Bind(&req); err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, fmt.Errorf("invalid request"))
	}
	row, err := a.svc.SetExternalUserLoginEnabled(c.Request().Context(), app.SetExternalUserLoginEnabledCommand{
		CustomerID:   customerID,
		EmployeeID:   employeeID,
		LoginEnabled: req.LoginEnabled,
		Actor:        currentCustomerFulfillmentActor(c),
	})
	if err != nil {
		return customerFulfillmentError(c, http.StatusBadRequest, err)
	}
	return c.JSON(http.StatusOK, row)
}

func parseID(value, name string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%s id invalid", name)
	}
	return id, nil
}

func currentCustomerFulfillmentActor(c echo.Context) string {
	return support.ActorOf(c)
}

func customerFulfillmentError(c echo.Context, status int, err error) error {
	return c.JSON(status, map[string]any{"error": err.Error()})
}

func customerPortalError(c echo.Context, err error) error {
	var pricingError customerportalapp.ProcessingPricingConfigurationError
	if errors.As(err, &pricingError) {
		return customerFulfillmentError(c, http.StatusConflict, pricingError)
	}
	if errors.Is(err, customerportalapp.ErrWorkOrderTypeUnavailable) {
		return customerFulfillmentError(c, http.StatusConflict, customerportalapp.ErrWorkOrderTypeUnavailable)
	}
	if errors.Is(err, customerportalapp.ErrProcessingProductDisabled) {
		return customerFulfillmentError(c, http.StatusConflict, customerportalapp.ErrProcessingProductDisabled)
	}
	if err == app.ErrCustomerERPBindingNotFound {
		return customerFulfillmentError(c, http.StatusForbidden, err)
	}
	return customerFulfillmentError(c, http.StatusBadRequest, err)
}
