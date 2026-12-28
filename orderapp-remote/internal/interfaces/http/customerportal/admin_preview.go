package customerportal

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"
	customer "orderapp/internal/application/customer"
	portal "orderapp/internal/application/customerportal"
)

type previewMe interface {
	Me(context.Context, string) (portal.CurrentContext, error)
}
type previewOperations interface {
	StartAdminPreview(context.Context, string, int64) (portal.AdminPreviewSession, error)
	EndAdminPreview(context.Context, string) error
}

// Both modes use short-lived server sessions. An old read-only token can
// never become a delegated session, even if its employee now owns the customer.
func adminPreviewReadOnlyMiddleware(svc previewMe) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
			if strings.HasPrefix(token, "gx_") {
				path := c.Path()
				if !strings.HasPrefix(path, "/api/mini/employee/green/") && path != "/api/mini/me" && path != "/api/mini/employee/logout" {
					return c.JSON(403, map[string]string{"error": "仅可访问生豆管理"})
				}
			}
			if !portal.IsAdminPreviewToken(token) {
				return next(c)
			}
			if svc == nil {
				return c.JSON(http.StatusUnauthorized, map[string]string{"error": "客户会话已失效，请重新选择客户"})
			}
			current, err := svc.Me(c.Request().Context(), token)
			if err != nil || current.AccountType != "preview" || current.CurrentCustomerID <= 0 {
				return c.JSON(http.StatusUnauthorized, map[string]string{"error": "客户会话已失效，请重新选择客户"})
			}
			c.Response().Header().Set("Cache-Control", "no-store")
			if current.CanActForCustomer {
				if current.ActingEmployeeID <= 0 || current.EmployeeID != 0 || !delegationRouteAllowed(c) {
					return c.JSON(http.StatusForbidden, map[string]string{"error": "代客操作仅支持当前客户的业务"})
				}
			} else if !previewRouteAllowed(c) {
				return c.JSON(http.StatusForbidden, map[string]string{"error": "只读预览不支持此操作"})
			}
			return next(c)
		}
	}
}

func previewRouteAllowed(c echo.Context) bool {
	method, path := c.Request().Method, c.Path()
	if method == http.MethodPost {
		return path == "/api/mini/customer-preview/exit"
	}
	if method != http.MethodGet {
		return false
	}
	switch path {
	case "/api/mini/me", "/api/mini/order-price-tables/preview", "/api/mini/customer-issued-bills", "/api/mini/customer-inventory", "/api/mini/customer-inventory/assets", "/api/mini/processing-requests", "/api/mini/direct-ship/catalog", "/api/mini/product-orders/catalog", "/api/mini/recipient-addresses":
		return true
	case "/api/mini/services/:key":
		return c.Param("key") == "orders" || c.Param("key") == "inventory" || c.Param("key") == "settlement" || c.Param("key") == "shipping"
	case "/api/mini/processing-history/:section":
		switch c.Param("section") {
		case "inventory", "movements", "production", "operations", "expected", "shipping", "fees", "bills", "report.xlsx":
			return true
		}
		return false
	case "/api/mini/processing-history/bill/:bill_id":
		id, kind, _ := strings.Cut(c.Param("bill_id"), ".")
		n, err := strconv.ParseInt(id, 10, 64)
		return err == nil && n > 0 && (kind == "" || kind == "xlsx" || kind == "pdf")
	case "/api/mini/customer-issued-bills/:id":
		v := c.Param("id")
		for _, ext := range []string{".pdf", ".xlsx"} {
			v = strings.TrimSuffix(v, ext)
		}
		n, err := strconv.ParseInt(v, 10, 64)
		return err == nil && n > 0
	case "/api/mini/customer-inventory/:product_id/batches":
		n, err := strconv.ParseInt(c.Param("product_id"), 10, 64)
		return err == nil && n > 0
	case "/api/mini/orders/:id/copy-details":
		n, err := strconv.ParseInt(c.Param("id"), 10, 64)
		return err == nil && n > 0
	case "/api/mini/processing-requests/:id":
		n, err := strconv.ParseInt(c.Param("id"), 10, 64)
		return err == nil && n > 0
	case "/api/mini/customer-inventory/assets/:inventory_type/:item_id/ledger":
		n, err := strconv.ParseInt(c.Param("item_id"), 10, 64)
		return err == nil && n > 0
	}
	return false
}

// Keep account registration, notification binding, staff APIs and new
// unreviewed endpoints out of delegated sessions. Each business handler
// additionally checks the selected customer's capabilities and record scope.
func delegationRouteAllowed(c echo.Context) bool {
	if previewRouteAllowed(c) {
		return true
	}
	path := c.Path()
	switch c.Request().Method {
	case http.MethodGet:
		switch path {
		case "/api/mini/processing-history/:section":
			return c.Param("section") == "charges"
		case "/api/pages/:key", "/api/pages/:key/images/:asset", "/api/mini/price-table-entries/:key", "/api/mini/share-settings",
			"/api/mini/services/:key", "/api/mini/shipping-regions",
			"/api/mini/orders/:order_id/packages", "/api/mini/orders/:id/sales-order-latest.pdf", "/api/mini/orders/:id/delivery-note-latest.pdf",
			"/api/mini/direct-ship/physical-availability", "/api/mini/direct-ship/requests", "/api/mini/direct-ship/requests/:id",
			"/api/mini/customer-account", "/api/mini/customer-account/statements.pdf", "/api/mini/customer-account/statements.xlsx",
			"/api/mini/customer-bills", "/api/mini/customer-bills/:id", "/api/mini/notification-details/receipts/:id", "/api/mini/notification-details/bills/:id",
			"/api/mini/mall", "/api/mini/bean-lists/:id", "/api/mini/bean-lists/:id.png", "/api/mini/bean-center",
			"/api/mini/resale-bean-lists", "/api/mini/resale-bean-lists/:id/editor", "/api/mini/resale-bean-lists/:file",
			"/api/mini/customer-products", "/api/mini/processing/catalog", "/api/mini/processing/work-order-types":
			return true
		}
	case http.MethodPost:
		switch path {
		case "/api/customer-recipient/parse", "/api/mini/recipient-addresses",
			"/api/mini/product-orders", "/api/mini/product-orders/preview",
			"/api/mini/direct-ship/preview", "/api/mini/direct-ship/requests", "/api/mini/direct-ship/requests/:id/cancel", "/api/mini/direct-ship/batches",
			"/api/mini/processing-requests", "/api/mini/processing-requests/preview", "/api/mini/processing-requests/:id/increase",
			"/api/mini/fulfillment-orders", "/api/mini/mall/orders",
			"/api/mini/customer-account/settlements/:id/confirm", "/api/mini/customer-account/settlements/:id/disputes",
			"/api/mini/bean-lists/:id/ack", "/api/mini/resale-bean-lists/drafts", "/api/mini/resale-bean-lists/publications",
			"/api/mini/customer-products/categories", "/api/mini/customer-products/categories/:id/move", "/api/mini/customer-products/:id/category":
			return true
		}
	case http.MethodPut, http.MethodDelete:
		return path == "/api/mini/customer-products/categories/:id" || path == "/api/mini/recipient-addresses/:id"
	}
	return false
}

func registerAdminPreviewAPI(e *echo.Echo, svc Service, customers CustomerMaintenance) {
	e.Use(adminPreviewReadOnlyMiddleware(svc))
	e.GET("/api/mini/employee/customer-preview/customers", func(c echo.Context) error {
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		current, err := svc.Me(c.Request().Context(), token)
		if err != nil || current.AccountType != "employee" || current.EmployeeID <= 0 {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "请先登录员工账号"})
		}
		if customers == nil {
			return miniInternalError(c)
		}
		limit, _ := strconv.Atoi(c.QueryParam("limit"))
		if limit <= 0 || limit > 100 {
			limit = 50
		}
		page, _ := strconv.Atoi(c.QueryParam("page"))
		if page <= 0 {
			page = 1
		}
		if page > 100000 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "页码超出范围"})
		}
		active := true
		principal := miniCustomerPrincipal(current)
		rows, err := customers.ListManaged(c.Request().Context(), principal, customer.ListQuery{PortalEnabledOnly: true, Query: strings.TrimSpace(c.QueryParam("q")), Limit: limit, Offset: (page - 1) * limit, Active: &active})
		if err != nil {
			return miniCustomerError(c, err)
		}
		type item struct {
			ID     int64  `json:"id"`
			Name   string `json:"name"`
			CanAct bool   `json:"can_act_for_customer"`
		}
		result := make([]item, 0, len(rows.Rows))
		for _, row := range rows.Rows {
			var ownerID int64
			if row.ResponsibleEmployeeID != nil {
				ownerID = int64(*row.ResponsibleEmployeeID)
			}
			canAct := current.CanDelegateFor(ownerID)
			if !row.Active || !row.PortalEnabled || (!canAct && !principal.IsAdmin) {
				continue
			}
			result = append(result, item{ID: row.ID, Name: row.Name, CanAct: canAct})
		}
		return c.JSON(http.StatusOK, map[string]any{"rows": result, "has_next": rows.HasNext})
	})
	e.POST("/api/mini/employee/customer-preview", func(c echo.Context) error {
		ops, ok := svc.(previewOperations)
		if !ok {
			return miniInternalError(c)
		}
		var req struct {
			CustomerID     int64 `json:"customer_id"`
			ActForCustomer bool  `json:"act_for_customer"`
		}
		if err := c.Bind(&req); err != nil || req.CustomerID <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "请选择客户"})
		}
		start := ops.StartAdminPreview
		if req.ActForCustomer {
			delegation, ok := svc.(interface {
				StartCustomerDelegation(context.Context, string, int64) (portal.AdminPreviewSession, error)
			})
			if !ok {
				return miniInternalError(c)
			}
			start = delegation.StartCustomerDelegation
		}
		issued, err := start(c.Request().Context(), miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization)), req.CustomerID)
		if err != nil {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "无法进入，请确认客户已开通小程序且你仍有访问权限"})
		}
		return c.JSON(http.StatusOK, issued)
	})
	e.POST("/api/mini/customer-preview/exit", func(c echo.Context) error {
		ops, ok := svc.(previewOperations)
		if !ok {
			return miniInternalError(c)
		}
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if !portal.IsAdminPreviewToken(token) {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "客户会话无效"})
		}
		if err := ops.EndAdminPreview(c.Request().Context(), token); err != nil {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "退出客户会话失败"})
		}
		return c.NoContent(http.StatusNoContent)
	})
	e.POST("/api/mini/employee/logout", func(c echo.Context) error {
		logout, ok := svc.(interface {
			LogoutPreviewEmployee(context.Context, string) error
		})
		if !ok {
			return miniInternalError(c)
		}
		if err := logout.LogoutPreviewEmployee(c.Request().Context(), miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))); err != nil {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "无法确认服务端退出"})
		}
		return c.NoContent(http.StatusNoContent)
	})
}
