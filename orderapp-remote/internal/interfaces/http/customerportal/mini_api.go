package customerportal

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	customerfulfillmentapp "orderapp/internal/application/customerfulfillment"
	customerportalapp "orderapp/internal/application/customerportal"
	messagecenterapp "orderapp/internal/application/messagecenter"
	pdfinfra "orderapp/internal/infrastructure/pdf"

	"github.com/labstack/echo/v4"
)

type miniLoginRequest struct {
	Mode      string `json:"mode"`
	Code      string `json:"code"`
	Phone     string `json:"phone"`
	PhoneCode string `json:"phone_code"`
	Nickname  string `json:"nickname"`
}

type miniPasswordLoginRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

type switchCustomerRequest struct {
	CustomerID int64 `json:"customer_id"`
}

type directShipBatchRequest struct {
	SourceName string `json:"source_name"`
	TotalRows  int    `json:"total_rows"`
	Note       string `json:"note"`
}

type processingRequestPayload struct {
	customerportalapp.ProcessingWorkOrderInput
	IdempotencyKey         string                                           `json:"idempotency_key"`
	Items                  []customerportalapp.ProcessingRequestItemCommand `json:"items"`
	Note                   string                                           `json:"note"`
	ExpectedCompletionDate string                                           `json:"expected_completion_date"`
}

type miniProcessingRequestService interface {
	PreviewProcessingRequest(context.Context, string, customerportalapp.CreateProcessingRequestCommand) (customerportalapp.ProcessingRequestPreview, error)
	ListProcessingRequests(context.Context, string, int) ([]customerportalapp.ProcessingRequest, error)
	GetProcessingRequest(context.Context, string, int64) (customerportalapp.ProcessingRequest, error)
}

type miniCustomerBillsService interface {
	ListCustomerBills(context.Context, string) ([]customerportalapp.CustomerBillSummary, error)
	GetCustomerBill(context.Context, string, int64) (customerportalapp.CustomerBillDetail, error)
}

type fulfillmentOrderRequest struct {
	BeanListPublicationID int64   `json:"bean_list_publication_id"`
	ServiceCode           string  `json:"service_code"`
	RecipientName         string  `json:"recipient_name"`
	RecipientPhone        string  `json:"recipient_phone"`
	RecipientAddress      string  `json:"recipient_address"`
	RecipientCompany      string  `json:"recipient_company"`
	ProductID             int64   `json:"product_id"`
	BomSpecID             int64   `json:"bom_spec_id"`
	BomVariantID          int64   `json:"bom_variant_id"`
	InventoryUnit         string  `json:"inventory_unit"`
	ProductName           string  `json:"product_name"`
	SpecG                 int64   `json:"spec_g"`
	SalesUnit             string  `json:"sales_unit"`
	Qty                   int64   `json:"qty"`
	UnitPrice             float64 `json:"unit_price"`
	Note                  string  `json:"note"`
}

type mallOrderRequest struct {
	RecipientName    string                                   `json:"recipient_name"`
	RecipientPhone   string                                   `json:"recipient_phone"`
	RecipientAddress string                                   `json:"recipient_address"`
	RecipientCompany string                                   `json:"recipient_company"`
	Note             string                                   `json:"note"`
	Items            []customerportalapp.MallOrderItemCommand `json:"items"`
}

const miniCustomerConfigUpdatedMessage = "客户配置已更新，请联系管理员处理"

type beanListPDFCacheService interface {
	GetBeanListPublicationPDF(context.Context, string, int64, func(customerportalapp.BeanListSummary) ([]byte, error)) (customerportalapp.BeanListSummary, []byte, error)
}

type beanListPNGCacheService interface {
	GetBeanListPublicationPNG(context.Context, string, int64, func(customerportalapp.BeanListSummary) ([]byte, error)) (customerportalapp.BeanListSummary, []byte, error)
}

func registerMiniAPI(e *echo.Echo, svc Service, messages MessagePublisher, beanListPDFRenderer BeanListPDFRenderer, salesDocs SalesDocuments, closeLegacyFulfillmentWrites ...bool) {
	legacyClosed := len(closeLegacyFulfillmentWrites) > 0 && closeLegacyFulfillmentWrites[0]
	registerMiniAPIWithFees(e, svc, messages, beanListPDFRenderer, salesDocs, nil, legacyClosed, false)
}

func registerMiniAPIWithFees(e *echo.Echo, svc Service, messages MessagePublisher, beanListPDFRenderer BeanListPDFRenderer, salesDocs SalesDocuments, fulfillment MiniCustomerFulfillment, legacyFulfillmentWritesClosed, disableMiniPasswordLogin bool) {
	e.POST("/api/mini/login", func(c echo.Context) error {
		if svc == nil {
			return miniInternalError(c)
		}
		var req miniLoginRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		result, err := svc.Login(c.Request().Context(), customerportalapp.LoginCommand{
			Mode:      req.Mode,
			Code:      req.Code,
			Phone:     req.Phone,
			PhoneCode: req.PhoneCode,
			Nickname:  req.Nickname,
		})
		if err != nil {
			return miniLoginError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})

	e.POST("/api/mini/login/password", func(c echo.Context) error {
		if disableMiniPasswordLogin {
			return c.JSON(http.StatusGone, map[string]string{"error": "小程序账号密码登录已停用，请使用微信手机号登录"})
		}
		if svc == nil {
			return miniInternalError(c)
		}
		var req miniPasswordLoginRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		login := strings.TrimSpace(req.Login)
		password := strings.TrimSpace(req.Password)
		if login == "" || password == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		result, err := svc.LoginWithPassword(c.Request().Context(), customerportalapp.PasswordLoginCommand{Login: login, Password: password})
		if err != nil {
			return miniPasswordLoginError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})

	e.GET("/api/mini/me", func(c echo.Context) error {
		if svc == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		load := svc.Me
		if reader, ok := svc.(interface {
			MeWithWorkOrderHistory(context.Context, string) (customerportalapp.CurrentContext, error)
		}); ok {
			load = reader.MeWithWorkOrderHistory
		}
		if strings.HasPrefix(token, "gx_") {
			load = svc.Me
		}
		result, err := load(c.Request().Context(), token)
		if err != nil {
			return miniSessionError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})

	e.POST("/api/mini/current-customer", func(c echo.Context) error {
		if svc == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		var req switchCustomerRequest
		if err := c.Bind(&req); err != nil || req.CustomerID <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "customer required"})
		}
		result, err := svc.SwitchCurrentCustomer(c.Request().Context(), token, req.CustomerID)
		if err != nil {
			return miniSwitchCustomerError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})

	e.GET("/api/mini/customer-bills", func(c echo.Context) error {
		billService, ok := svc.(miniCustomerBillsService)
		if !ok || billService == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		rows, err := billService.ListCustomerBills(c.Request().Context(), token)
		if err != nil {
			return miniBusinessError(c, err)
		}
		return c.JSON(http.StatusOK, map[string]any{"rows": rows})
	})

	e.GET("/api/mini/customer-bills/:id", func(c echo.Context) error {
		billService, ok := svc.(miniCustomerBillsService)
		if !ok || billService == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		billID, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
		if err != nil || billID <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		bill, err := billService.GetCustomerBill(c.Request().Context(), token, billID)
		if err != nil {
			return miniBusinessError(c, err)
		}
		return c.JSON(http.StatusOK, map[string]any{"bill": bill})
	})

	e.GET("/api/mini/services/:key", func(c echo.Context) error {
		if svc == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		selected, selectionErr := miniSelectedPriceTableIDs(c.QueryParam("selected_price_table_ids"))
		if selectionErr != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": selectionErr.Error()})
		}
		orderID, _ := strconv.ParseInt(c.QueryParam("order_id"), 10, 64)
		result, err := svc.GetServicePage(c.Request().Context(), token, c.Param("key"), customerportalapp.ServicePageFilter{
			OrderID: orderID, OrderKind: c.QueryParam("order_kind"), Progress: c.QueryParam("progress"),
			Page: miniPageNumber(c.QueryParam("page")), PageSize: miniPageNumber(c.QueryParam("page_size")),
			SelectedPriceTableIDs: selected,
			Query:                 c.QueryParam("q"),
			DateFrom:              c.QueryParam("date_from"),
			DateTo:                c.QueryParam("date_to"),
			ProcessStatus:         c.QueryParam("process_status"),
			PayStatus:             c.QueryParam("pay_status"),
			ShipStatus:            c.QueryParam("ship_status"),
		})
		if err != nil {
			return miniBusinessError(c, err)
		}
		if fulfillment != nil && len(result.Orders) > 0 {
			ids := make([]int64, 0, len(result.Orders))
			for _, order := range result.Orders {
				ids = append(ids, order.ID)
			}
			account, accountErr := fulfillment.CustomerAccount(c.Request().Context(), customerfulfillmentapp.AccountQuery{CustomerID: result.CurrentCustomerID, OrderIDs: ids, View: "order_fees"})
			if accountErr != nil {
				return miniCustomerFulfillmentError(c, accountErr)
			}
			summaries := map[int64]*customerportalapp.CustomerOrderFeeSummary{}
			for _, group := range account.OrderFeeGroups {
				if group.Order.ID <= 0 {
					continue
				}
				summary := &customerportalapp.CustomerOrderFeeSummary{PayableCents: group.PayableCents, PaidCents: group.PaidCents, UnpaidCents: group.DueCents}
				for _, line := range group.FeeLines {
					if line.SettlementID > 0 && (line.SettlementStatus == "confirmed" || line.SettlementStatus == "paid" || line.SettlementStatus == "settled") {
						summary.HasBilledFees = true
					}
					switch line.Category {
					case "product":
						summary.GoodsCents += line.AmountCents
					case "shipping":
						summary.ShippingCents += line.AmountCents
					case "direct_ship_service":
						summary.ServiceCents += line.AmountCents
					}
				}
				summaries[group.Order.ID] = summary
			}
			for i := range result.Orders {
				result.Orders[i].FeeSummary = summaries[result.Orders[i].ID]
			}
		}
		return c.JSON(http.StatusOK, result)
	})

	e.GET("/api/mini/mall", func(c echo.Context) error {
		if svc == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		result, err := svc.GetMallPage(c.Request().Context(), token)
		if err != nil {
			return miniBusinessError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})

	e.POST("/api/mini/mall/orders", func(c echo.Context) error {
		if svc == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		if err := rejectCustomerSpecConversion(c); err != nil {
			return err
		}
		var req mallOrderRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		result, err := svc.CreateMallOrder(c.Request().Context(), token, customerportalapp.CreateMallOrderCommand{
			RecipientName:    req.RecipientName,
			RecipientPhone:   req.RecipientPhone,
			RecipientAddress: req.RecipientAddress,
			RecipientCompany: req.RecipientCompany,
			Note:             req.Note,
			Items:            req.Items,
		})
		if err != nil {
			return miniBusinessError(c, err)
		}
		publishMiniOrderCreated(c, messages, result, "mall")
		return c.JSON(http.StatusOK, result)
	})

	e.GET("/api/mini/bean-lists/:id.png", func(c echo.Context) error {
		if svc == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		publicationID, err := miniPublicationIDParam(c, ".png")
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		var row customerportalapp.BeanListSummary
		var body []byte
		if cachedSvc, ok := svc.(beanListPNGCacheService); ok {
			var err error
			row, body, err = cachedSvc.GetBeanListPublicationPNG(c.Request().Context(), token, publicationID, func(row customerportalapp.BeanListSummary) ([]byte, error) {
				return pdfinfra.BeanListRenderer{}.RenderPNG(beanListPDFDocument(row))
			})
			if err != nil {
				return miniBusinessError(c, err)
			}
		} else {
			var err error
			row, err = svc.GetBeanListPublication(c.Request().Context(), token, publicationID)
			if err != nil {
				return miniBusinessError(c, err)
			}
			body, err = pdfinfra.BeanListRenderer{}.RenderPNG(beanListPDFDocument(row))
			if err != nil {
				return miniInternalError(c)
			}
		}
		c.Response().Header().Set(echo.HeaderContentDisposition, fmt.Sprintf(`inline; filename="%s"`, beanListPNGFilename(row)))
		return c.Blob(http.StatusOK, "image/png", body)
	})

	e.GET("/api/mini/bean-lists/:id", func(c echo.Context) error {
		if svc == nil || beanListPDFRenderer == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		rawID := strings.TrimSpace(c.Param("id"))
		if strings.HasSuffix(rawID, ".png") {
			publicationID, err := strconv.ParseInt(strings.TrimSuffix(rawID, ".png"), 10, 64)
			if err != nil || publicationID <= 0 {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
			}
			var row customerportalapp.BeanListSummary
			var body []byte
			if cachedSvc, ok := svc.(beanListPNGCacheService); ok {
				var err error
				row, body, err = cachedSvc.GetBeanListPublicationPNG(c.Request().Context(), token, publicationID, func(row customerportalapp.BeanListSummary) ([]byte, error) {
					return pdfinfra.BeanListRenderer{}.RenderPNG(beanListPDFDocument(row))
				})
				if err != nil {
					return miniBusinessError(c, err)
				}
			} else {
				var err error
				row, err = svc.GetBeanListPublication(c.Request().Context(), token, publicationID)
				if err != nil {
					return miniBusinessError(c, err)
				}
				body, err = pdfinfra.BeanListRenderer{}.RenderPNG(beanListPDFDocument(row))
				if err != nil {
					return miniInternalError(c)
				}
			}
			c.Response().Header().Set(echo.HeaderContentDisposition, fmt.Sprintf(`inline; filename="%s"`, beanListPNGFilename(row)))
			return c.Blob(http.StatusOK, "image/png", body)
		}
		publicationID, err := strconv.ParseInt(strings.TrimSuffix(rawID, ".pdf"), 10, 64)
		if err != nil || publicationID <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		var row customerportalapp.BeanListSummary
		var body []byte
		if cachedSvc, ok := svc.(beanListPDFCacheService); ok {
			var err error
			row, body, err = cachedSvc.GetBeanListPublicationPDF(c.Request().Context(), token, publicationID, func(row customerportalapp.BeanListSummary) ([]byte, error) {
				return beanListPDFRenderer.Render(beanListPDFDocument(row))
			})
			if err != nil {
				return miniBusinessError(c, err)
			}
		} else {
			var err error
			row, err = svc.GetBeanListPublication(c.Request().Context(), token, publicationID)
			if err != nil {
				return miniBusinessError(c, err)
			}
			body, err = beanListPDFRenderer.Render(beanListPDFDocument(row))
			if err != nil {
				return miniInternalError(c)
			}
		}
		c.Response().Header().Set(echo.HeaderContentDisposition, fmt.Sprintf(`inline; filename="%s"`, beanListPDFFilename(row)))
		return c.Blob(http.StatusOK, "application/pdf", body)
	})

	e.GET("/api/mini/resale-bean-lists", func(c echo.Context) error {
		if svc == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		result, err := svc.GetResaleBeanLists(c.Request().Context(), token)
		if err != nil {
			return miniBusinessError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})

	e.GET("/api/mini/customer-products", func(c echo.Context) error {
		if svc == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		result, err := svc.GetCustomerProducts(c.Request().Context(), token)
		if err != nil {
			return miniBusinessError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})

	e.POST("/api/mini/customer-products/categories", func(c echo.Context) error {
		if svc == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		var req customerportalapp.CustomerProductCategoryCommand
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		result, err := svc.CreateCustomerProductCategory(c.Request().Context(), token, req)
		if err != nil {
			return miniBusinessError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})

	e.PUT("/api/mini/customer-products/categories/:id", func(c echo.Context) error {
		if svc == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		categoryID, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
		if err != nil || categoryID <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		var req customerportalapp.CustomerProductCategoryCommand
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		result, err := svc.UpdateCustomerProductCategory(c.Request().Context(), token, categoryID, req)
		if err != nil {
			return miniBusinessError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})

	e.DELETE("/api/mini/customer-products/categories/:id", func(c echo.Context) error {
		if svc == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		categoryID, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
		if err != nil || categoryID <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		if err := svc.DeleteCustomerProductCategory(c.Request().Context(), token, categoryID); err != nil {
			return miniBusinessError(c, err)
		}
		return c.JSON(http.StatusOK, map[string]bool{"deleted": true})
	})

	e.POST("/api/mini/customer-products/categories/:id/move", func(c echo.Context) error {
		if svc == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		categoryID, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
		if err != nil || categoryID <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		var req customerportalapp.CustomerProductCategoryMoveCommand
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		result, err := svc.MoveCustomerProductCategory(c.Request().Context(), token, categoryID, req)
		if err != nil {
			return miniBusinessError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})

	e.POST("/api/mini/customer-products/:id/category", func(c echo.Context) error {
		if svc == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		productID, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
		if err != nil || productID <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		var req customerportalapp.CustomerProductCategoryAssignmentCommand
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		result, err := svc.AssignCustomerProductCategory(c.Request().Context(), token, productID, req)
		if err != nil {
			return miniBusinessError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})

	e.GET("/api/mini/resale-bean-lists/:id/editor", func(c echo.Context) error {
		if svc == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		sourceID, err := miniPublicationIDParam(c, "")
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		result, err := svc.GetResaleBeanListEditor(c.Request().Context(), token, sourceID)
		if err != nil {
			return miniBusinessError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})

	e.POST("/api/mini/resale-bean-lists/drafts", func(c echo.Context) error {
		if svc == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		var req customerportalapp.ResaleBeanListCommand
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		result, err := svc.SaveResaleBeanListDraft(c.Request().Context(), token, req)
		if err != nil {
			return miniBusinessError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})

	e.POST("/api/mini/resale-bean-lists/publications", func(c echo.Context) error {
		if svc == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		var req customerportalapp.ResaleBeanListCommand
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		result, err := svc.PublishResaleBeanList(c.Request().Context(), token, req)
		if err != nil {
			return miniBusinessError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})

	e.GET("/api/mini/resale-bean-lists/:file", func(c echo.Context) error {
		if svc == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		file := strings.TrimSpace(c.Param("file"))
		switch {
		case strings.HasSuffix(file, ".pdf"):
			if beanListPDFRenderer == nil {
				return miniInternalError(c)
			}
			publicationID, err := miniPublicationIDFromFilename(file, ".pdf")
			if err != nil {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
			}
			row, body, err := svc.GetResaleBeanListPublicationPDF(c.Request().Context(), token, publicationID, func(row customerportalapp.BeanListSummary) ([]byte, error) {
				return beanListPDFRenderer.Render(beanListPDFDocument(row))
			})
			if err != nil {
				return miniBusinessError(c, err)
			}
			c.Response().Header().Set(echo.HeaderContentDisposition, fmt.Sprintf(`inline; filename="%s"`, beanListPDFFilename(row)))
			return c.Blob(http.StatusOK, "application/pdf", body)
		case strings.HasSuffix(file, ".png"):
			publicationID, err := miniPublicationIDFromFilename(file, ".png")
			if err != nil {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
			}
			row, body, err := svc.GetResaleBeanListPublicationPNG(c.Request().Context(), token, publicationID, func(row customerportalapp.BeanListSummary) ([]byte, error) {
				return pdfinfra.BeanListRenderer{}.RenderPNG(beanListPDFDocument(row))
			})
			if err != nil {
				return miniBusinessError(c, err)
			}
			c.Response().Header().Set(echo.HeaderContentDisposition, fmt.Sprintf(`inline; filename="%s"`, beanListPNGFilename(row)))
			return c.Blob(http.StatusOK, "image/png", body)
		default:
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
	})

	e.POST("/api/mini/bean-lists/:id/ack", func(c echo.Context) error {
		if svc == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		publicationID, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
		if err != nil || publicationID <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		if err := svc.AcknowledgeBeanListPublication(c.Request().Context(), token, publicationID); err != nil {
			return miniBusinessError(c, err)
		}
		return c.JSON(http.StatusOK, map[string]any{"ok": true})
	})

	e.GET("/api/mini/orders/:id/sales-order-latest.pdf", func(c echo.Context) error {
		return miniOrderDocument(c, svc, salesDocs, "sales_order")
	})

	e.GET("/api/mini/orders/:id/delivery-note-latest.pdf", func(c echo.Context) error {
		return miniOrderDocument(c, svc, salesDocs, "delivery_note")
	})

	e.POST("/api/mini/direct-ship/batches", func(c echo.Context) error {
		if legacyFulfillmentWritesClosed {
			return c.JSON(http.StatusGone, map[string]string{"error": "legacy mini direct ship write endpoint retired"})
		}
		if svc == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		var req directShipBatchRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		result, err := svc.CreateDirectShipBatch(c.Request().Context(), token, customerportalapp.CreateDirectShipBatchCommand{
			SourceName: req.SourceName,
			TotalRows:  req.TotalRows,
			Note:       req.Note,
		})
		if err != nil {
			return miniBusinessError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})

	e.POST("/api/mini/processing-requests", func(c echo.Context) error {
		if svc == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		if err := rejectCustomerSpecConversion(c); err != nil {
			return err
		}
		var req processingRequestPayload
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		result, err := svc.CreateProcessingRequest(c.Request().Context(), token, customerportalapp.CreateProcessingRequestCommand{
			ProcessingWorkOrderInput: req.ProcessingWorkOrderInput, IdempotencyKey: req.IdempotencyKey,
			Items:                  req.Items,
			Note:                   req.Note,
			ExpectedCompletionDate: req.ExpectedCompletionDate,
		})
		if err != nil {
			var unavailable *customerportalapp.ProcessingMaterialsUnavailableError
			if errors.As(err, &unavailable) {
				return c.JSON(http.StatusConflict, map[string]any{"error": err.Error(), "preview": unavailable.Preview})
			}
			return miniBusinessError(c, err)
		}
		return c.JSON(http.StatusOK, result.WithRoastReviewVisibility(false))
	})

	e.POST("/api/mini/processing-requests/preview", func(c echo.Context) error {
		processingSvc, ok := svc.(miniProcessingRequestService)
		if !ok {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		if err := rejectCustomerSpecConversion(c); err != nil {
			return err
		}
		var req processingRequestPayload
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		result, err := processingSvc.PreviewProcessingRequest(c.Request().Context(), token, customerportalapp.CreateProcessingRequestCommand{ProcessingWorkOrderInput: req.ProcessingWorkOrderInput, Items: req.Items})
		if err != nil {
			return miniBusinessError(c, err)
		}
		return c.JSON(http.StatusOK, result)
	})

	e.GET("/api/mini/processing-requests", func(c echo.Context) error {
		processingSvc, ok := svc.(miniProcessingRequestService)
		if !ok {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		limit, _ := strconv.Atoi(strings.TrimSpace(c.QueryParam("limit")))
		if raw := c.QueryParam("page"); raw != "" {
			page, err := strconv.Atoi(raw)
			if err != nil || page < 1 || page > 1000000 || limit < 1 || limit > 200 {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": "工单分页参数无效"})
			}
			reader, ok := svc.(customerportalapp.ProcessingRequestPageReader)
			if !ok {
				return miniInternalError(c)
			}
			current, err := svc.Me(c.Request().Context(), token)
			if err != nil {
				return miniBusinessError(c, err)
			}
			if current.CurrentCustomerID <= 0 {
				return miniBusinessError(c, customerportalapp.ErrCustomerBindingNotFound)
			}
			rows, err := reader.ListProcessingRequestPage(c.Request().Context(), current.CurrentCustomerID, limit+1, (page-1)*limit)
			if err != nil {
				return miniBusinessError(c, err)
			}
			more := len(rows) > limit
			if more {
				rows = rows[:limit]
			}
			for i := range rows {
				rows[i] = rows[i].WithFeeVisibility(current.HasCapability(customerportalapp.CapabilitySettlement)).WithRoastReviewVisibility(false)
			}
			return c.JSON(http.StatusOK, map[string]any{"rows": rows, "has_next": more})
		}
		rows, err := processingSvc.ListProcessingRequests(c.Request().Context(), token, limit)
		if err != nil {
			return miniBusinessError(c, err)
		}
		for i := range rows {
			rows[i] = rows[i].WithRoastReviewVisibility(false)
		}
		return c.JSON(http.StatusOK, map[string]any{"rows": rows})
	})

	e.POST("/api/mini/processing-requests/:id/increase", func(c echo.Context) error {
		service, ok := svc.(interface {
			IncreaseProcessingRequest(context.Context, string, customerportalapp.ProcessingIncreaseCommand) (customerportalapp.ProcessingRequest, error)
		})
		if !ok {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		var cmd customerportalapp.ProcessingIncreaseCommand
		if err := c.Bind(&cmd); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		cmd.RequestID, _ = strconv.ParseInt(c.Param("id"), 10, 64)
		row, err := service.IncreaseProcessingRequest(c.Request().Context(), token, cmd)
		if err != nil {
			return miniProcessingIncreaseError(c, err)
		}
		return c.JSON(http.StatusOK, map[string]any{"request": row.WithRoastReviewVisibility(false)})
	})
	e.GET("/api/mini/processing-requests/:id", func(c echo.Context) error {
		processingSvc, ok := svc.(miniProcessingRequestService)
		if !ok {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		requestID, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
		if err != nil || requestID <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		row, err := processingSvc.GetProcessingRequest(c.Request().Context(), token, requestID)
		if err != nil {
			return miniBusinessError(c, err)
		}
		return c.JSON(http.StatusOK, map[string]any{"request": row.WithRoastReviewVisibility(false)})
	})

	e.POST("/api/mini/fulfillment-orders", func(c echo.Context) error {
		if svc == nil {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
		}
		if err := rejectCustomerSpecConversion(c); err != nil {
			return err
		}
		var req fulfillmentOrderRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		if legacyFulfillmentWritesClosed && legacyMiniFulfillmentWriteRetired(req.ServiceCode) {
			return c.JSON(http.StatusGone, map[string]string{"error": "legacy mini fulfillment write endpoint retired"})
		}
		result, err := svc.CreateFulfillmentOrder(c.Request().Context(), token, customerportalapp.CreateFulfillmentOrderCommand{
			BeanListPublicationID: req.BeanListPublicationID,
			PortalServiceCode:     req.ServiceCode,
			RecipientName:         req.RecipientName,
			RecipientPhone:        req.RecipientPhone,
			RecipientAddress:      req.RecipientAddress,
			RecipientCompany:      req.RecipientCompany,
			ProductID:             req.ProductID,
			BomSpecID:             req.BomSpecID,
			BomVariantID:          req.BomVariantID,
			InventoryUnit:         req.InventoryUnit,
			ProductName:           req.ProductName,
			SpecG:                 req.SpecG,
			SalesUnit:             req.SalesUnit,
			Qty:                   req.Qty,
			Note:                  req.Note,
		})
		if err != nil {
			return miniBusinessError(c, err)
		}
		publishMiniOrderCreated(c, messages, result, req.ServiceCode)
		return c.JSON(http.StatusOK, result)
	})
}

func legacyMiniFulfillmentWriteRetired(serviceCode string) bool {
	switch strings.ToLower(strings.TrimSpace(serviceCode)) {
	case "", "directship", customerportalapp.PortalServiceDirectShip,
		"processing", "processingshipment", customerportalapp.PortalServiceProcessingShipment:
		return true
	default:
		return false
	}
}

func miniPublicationIDParam(c echo.Context, suffix string) (int64, error) {
	if suffix != "" {
		path := strings.TrimSpace(c.Request().URL.Path)
		if idx := strings.LastIndex(path, "/"); idx >= 0 {
			segment := strings.TrimSpace(path[idx+1:])
			if strings.HasSuffix(segment, suffix) {
				raw := strings.TrimSuffix(segment, suffix)
				id, err := strconv.ParseInt(raw, 10, 64)
				if err == nil && id > 0 {
					return id, nil
				}
			}
		}
	}
	raw := strings.TrimSpace(c.Param("id"))
	if raw == "" && suffix != "" {
		raw = strings.TrimSpace(c.Param("id" + suffix))
	}
	if raw == "" {
		path := strings.TrimSpace(c.Request().URL.Path)
		if idx := strings.LastIndex(path, "/"); idx >= 0 {
			raw = strings.TrimSpace(path[idx+1:])
		}
	}
	if suffix != "" {
		raw = strings.TrimSuffix(raw, suffix)
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid id")
	}
	return id, nil
}

func miniPublicationIDFromFilename(file, suffix string) (int64, error) {
	raw := strings.TrimSpace(file)
	if suffix != "" {
		if !strings.HasSuffix(raw, suffix) {
			return 0, fmt.Errorf("invalid id")
		}
		raw = strings.TrimSuffix(raw, suffix)
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid id")
	}
	return id, nil
}

func miniOrderDocument(c echo.Context, svc Service, salesDocs SalesDocuments, kind string) error {
	if svc == nil || salesDocs == nil {
		return miniInternalError(c)
	}
	token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
	if token == "" {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "mini token required"})
	}
	orderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || orderID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
	}
	if err := svc.EnsureOrderAccess(c.Request().Context(), token, orderID); err != nil {
		return miniBusinessError(c, err)
	}

	var path string
	var filename string
	switch kind {
	case "sales_order":
		file, err := salesDocs.LoadSalesOrderDocumentFile(c.Request().Context(), orderID, 0, true)
		if err != nil {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "order document not found"})
		}
		path = file.Path
		filename = file.Filename
	case "delivery_note":
		file, err := salesDocs.LoadDeliveryNoteDocumentFile(c.Request().Context(), orderID, 0, true)
		if err != nil {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "order document not found"})
		}
		path = file.Path
		filename = file.Filename
	default:
		return miniInternalError(c)
	}
	c.Response().Header().Set(echo.HeaderContentType, "application/pdf")
	c.Response().Header().Set(echo.HeaderContentDisposition, fmt.Sprintf(`attachment; filename="%s"`, filename))
	return c.File(path)
}

func publishMiniOrderCreated(c echo.Context, messages MessagePublisher, result customerportalapp.FulfillmentOrder, serviceCode string) {
	if messages == nil || result.OrderID <= 0 {
		return
	}
	serviceCode = strings.TrimSpace(serviceCode)
	if serviceCode == "" {
		serviceCode = strings.TrimSpace(result.PortalServiceCode)
	}
	title := "新订单 " + strings.TrimSpace(result.OrderNo)
	body := "客户门户订单已提交"
	scope := "fulfillment"
	if serviceCode == "mall" {
		body = "商城订单已提交"
		scope = "all"
	}
	_, _ = messages.Publish(c.Request().Context(), messagecenterapp.PublishCommand{
		EventKey:   fmt.Sprintf("order.created.%d", result.OrderID),
		Topic:      "orders",
		EventType:  "order.created",
		SourceType: "order",
		SourceID:   result.OrderID,
		Actor:      "customer_portal",
		Title:      title,
		Body:       body,
		Tone:       "success",
		Payload: map[string]any{
			"order_id":            result.OrderID,
			"order_no":            result.OrderNo,
			"portal_service_code": serviceCode,
			"source_warehouse":    result.SourceWarehouse,
			"orders_scope":        scope,
			"highlight_order_id":  result.OrderID,
		},
		Deliveries: []messagecenterapp.DeliveryCommand{{
			Channel:    messagecenterapp.ChannelERPPlatform,
			TargetType: "permission",
			TargetKey:  "orders.read",
		}},
	})
}

func miniLoginError(c echo.Context, err error) error {
	if errors.Is(err, customerportalapp.ErrCustomerBindingNotFound) {
		return c.JSON(http.StatusForbidden, map[string]string{"error": "客户账号尚未绑定，请联系管理员"})
	}
	if errors.Is(err, customerportalapp.ErrMiniInvalidLogin) {
		return c.JSON(401, map[string]string{"error": "手机号验证失败，请重新授权"})
	}
	if errors.Is(err, customerportalapp.ErrPhoneCredentialUsed) {
		return c.JSON(400, map[string]string{"error": err.Error()})
	}
	if errors.Is(err, customerportalapp.ErrMiniLoginDisabled) {
		return c.JSON(http.StatusServiceUnavailable, map[string]string{"error": "mini login disabled"})
	}
	if errors.Is(err, customerportalapp.ErrMiniUserDisabled) {
		return c.JSON(http.StatusForbidden, map[string]string{"error": "mini user disabled"})
	}
	if errors.Is(err, customerportalapp.ErrCapabilityTemplateInvalid) {
		return miniCustomerConfigUpdatedError(c)
	}
	if isMiniValidationError(err) {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
	}
	return miniInternalError(c)
}

func miniPasswordLoginError(c echo.Context, err error) error {
	if errors.Is(err, customerportalapp.ErrMiniInvalidLogin) {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "invalid login"})
	}
	if errors.Is(err, customerportalapp.ErrMiniAccountLoginDisabled) {
		return c.JSON(http.StatusForbidden, map[string]string{"error": "login disabled"})
	}
	if errors.Is(err, customerportalapp.ErrCustomerBindingNotFound) {
		return c.JSON(http.StatusForbidden, map[string]string{"error": "customer binding not found"})
	}
	if errors.Is(err, customerportalapp.ErrMiniUserDisabled) {
		return c.JSON(http.StatusForbidden, map[string]string{"error": "mini user disabled"})
	}
	if errors.Is(err, customerportalapp.ErrCapabilityTemplateInvalid) {
		return miniCustomerConfigUpdatedError(c)
	}
	if isMiniValidationError(err) {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
	}
	return miniInternalError(c)
}

func miniSessionError(c echo.Context, err error) error {
	if errors.Is(err, customerportalapp.ErrMiniSessionNotFound) {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "invalid or expired mini token"})
	}
	if errors.Is(err, customerportalapp.ErrCapabilityTemplateInvalid) {
		return miniCustomerConfigUpdatedError(c)
	}
	return miniInternalError(c)
}

func miniSwitchCustomerError(c echo.Context, err error) error {
	if errors.Is(err, customerportalapp.ErrMiniSessionNotFound) {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "invalid or expired mini token"})
	}
	if errors.Is(err, customerportalapp.ErrCustomerBindingNotFound) {
		return c.JSON(http.StatusForbidden, map[string]string{"error": "customer binding not found"})
	}
	if errors.Is(err, customerportalapp.ErrCapabilityTemplateInvalid) {
		return miniCustomerConfigUpdatedError(c)
	}
	return miniInternalError(c)
}

// Only fixed business messages are safe to return to customers. Database error
// strings can contain order data even when a retry is appropriate.
func miniProcessingIncreaseError(c echo.Context, err error) error {
	var unavailable *customerportalapp.ProcessingMaterialsUnavailableError
	if errors.As(err, &unavailable) {
		return c.JSON(http.StatusConflict, map[string]any{"error": "新增数量所需物料不足，请核对库存", "preview": unavailable.Preview})
	}
	var dbError interface{ SQLState() string }
	if errors.As(err, &dbError) && (dbError.SQLState() == "40001" || dbError.SQLState() == "40P01") {
		return c.JSON(http.StatusConflict, map[string]string{"error": "工单已被其他操作修改，请刷新后重试"})
	}
	var code int
	switch err.Error() {
	case "工序已经开始，工单已锁定", "工序已经开始或工单已结束，数量已锁定", "工单排产已变化，请刷新", "工单数量已变化，请重新核对", "工单已结束", "生产计划已结束":
		code = http.StatusConflict
	case "找不到这张客户工单", "找不到工单明细":
		code = http.StatusNotFound
	case "请输入大于原数量的新数量并重新提交", "新数量必须大于原数量", "新增数量与原批次容量不一致", "工单缺少生产计划关联，请核对", "历史工单缺少可核对的配方快照", "原批次投入单位无法换算":
		code = http.StatusBadRequest
	default:
		return miniBusinessError(c, err)
	}
	return c.JSON(code, map[string]string{"error": err.Error()})
}

func miniBusinessError(c echo.Context, err error) error {
	var pricingError customerportalapp.ProcessingPricingConfigurationError
	if errors.As(err, &pricingError) {
		return c.JSON(http.StatusConflict, map[string]string{"error": pricingError.Error()})
	}
	if errors.Is(err, customerportalapp.ErrWorkOrderTypeUnavailable) {
		return c.JSON(http.StatusConflict, map[string]string{"error": customerportalapp.ErrWorkOrderTypeUnavailable.Error()})
	}
	if errors.Is(err, customerportalapp.ErrProcessingProductDisabled) {
		return c.JSON(http.StatusConflict, map[string]string{"error": customerportalapp.ErrProcessingProductDisabled.Error()})
	}
	var quantityError customerportalapp.ProcessingQuantityError
	if errors.As(err, &quantityError) {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": quantityError.Error()})
	}

	if errors.Is(err, customerportalapp.ErrProcessingStockRouteUnavailable) {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": customerportalapp.ErrProcessingStockRouteUnavailable.Error()})
	}
	if errors.Is(err, customerportalapp.ErrMiniSessionNotFound) {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "invalid or expired mini token"})
	}
	if errors.Is(err, customerportalapp.ErrCustomerBindingNotFound) {
		return c.JSON(http.StatusForbidden, map[string]string{"error": "customer binding not found"})
	}
	if errors.Is(err, customerportalapp.ErrCapabilityNotEnabled) {
		return c.JSON(http.StatusForbidden, map[string]string{"error": "capability not enabled"})
	}
	if errors.Is(err, customerportalapp.ErrBeanListPublicationNotFound) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "bean list publication not found"})
	}
	if errors.Is(err, customerportalapp.ErrResaleGradientTemplateNotFound) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "resale gradient template not found"})
	}
	if errors.Is(err, customerportalapp.ErrCustomerBillNotFound) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "customer bill not found"})
	}
	if errors.Is(err, customerportalapp.ErrProcessingRequestIdempotency) {
		return c.JSON(http.StatusConflict, map[string]string{"error": "该生产工单请求已提交，不能使用同一请求编号修改内容"})
	}
	if err != nil && err.Error() == "processing request not found" {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "processing request not found"})
	}
	if errors.Is(err, customerportalapp.ErrCapabilityTemplateInvalid) {
		return miniCustomerConfigUpdatedError(c)
	}
	if isMiniValidationError(err) {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
	}
	return miniInternalError(c)
}

func miniCustomerConfigUpdatedError(c echo.Context) error {
	return c.JSON(http.StatusConflict, map[string]string{"error": miniCustomerConfigUpdatedMessage})
}

func miniInternalError(c echo.Context) error {
	return c.JSON(http.StatusInternalServerError, map[string]string{"error": "internal error"})
}

func isMiniValidationError(err error) bool {
	if err == nil {
		return false
	}
	switch err.Error() {
	case "code required", "openid required", "customer required", "mini token required",
		"phone required", "phone_code required", "password required", "phone verification unavailable",
		"login mode invalid",
		"service key invalid", "source_name required", "total_rows invalid", "input_material required",
		"input_qty required", "target_product required", "target_spec required", "target_qty required",
		"input material unavailable", "target product unavailable", "target_qty invalid", "processing_request required",
		"bean_list required", "recipient_name required", "recipient_phone required", "recipient_address required",
		"items required", "idempotency_key too long", "mall_product required", "qty required", "product unavailable", "mall product unavailable",
		"mall price unavailable", "sales_unit invalid", "drip price unpublished", "product BOM not configured":
		return true
	default:
		message := err.Error()
		return strings.Contains(message, "product BOM not configured") ||
			strings.Contains(message, "production BOM") ||
			strings.Contains(message, "BOM spec") ||
			strings.Contains(message, "bom_spec_id") ||
			strings.Contains(message, "bom_variant_id") ||
			strings.Contains(message, "legacy child SKU") ||
			strings.Contains(message, "customer warehouse binding required") ||
			strings.Contains(message, "最新可用 BOM 版本未配置工艺路线")
	}
}

func miniTokenFromHeader(authz string) string {
	authz = strings.TrimSpace(authz)
	if strings.HasPrefix(strings.ToLower(authz), "bearer ") {
		return strings.TrimSpace(authz[7:])
	}
	return ""
}

func miniPageNumber(s string) int { n, _ := strconv.Atoi(s); return n }
