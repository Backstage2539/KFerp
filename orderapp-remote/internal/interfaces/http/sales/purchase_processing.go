package sales

import (
	"github.com/labstack/echo/v4"
	"net/http"
	app "orderapp/internal/application/sales"
	"orderapp/internal/interfaces/http/support"
	"strconv"
)

func (h orderAPIHandler) purchaseProcessingEmployee(c echo.Context, archive bool) error {
	actor, ok, err := support.CurrentActor(c, h.authz)
	if err != nil || !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "请先登录员工账号")
	}
	if actor.AccountType == support.AccountTypeChannelCustomer || !(actor.Can("orders.write") || archive && (actor.Can("products.read") || actor.Can("products.write"))) {
		return echo.NewHTTPError(http.StatusForbidden, "没有查看购豆加工的权限")
	}
	return nil
}
func (h orderAPIHandler) factoryProcessingRoutes(c echo.Context) error {
	if err := h.purchaseProcessingEmployee(c, true); err != nil {
		return err
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return echo.NewHTTPError(400, "商品编号无效")
	}
	rows, err := h.sales.FactoryProcessingRoutes(c.Request().Context(), id, 0, 0)
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"routes": rows})
}
func (h orderAPIHandler) purchaseProcessingQuote(c echo.Context) error {
	if err := h.purchaseProcessingEmployee(c, false); err != nil {
		return err
	}
	var req app.PurchaseProcessingRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(400, "购豆加工数量或规格无效")
	}
	if support.CustomerFulfillmentOrderScopeLimited(c) {
		if h.customerScope == nil {
			return echo.NewHTTPError(403, "客户范围不可用")
		}
		bound, err := h.customerScope.BoundCustomerID(c.Request().Context(), support.CurrentEmployeeID(c))
		if err != nil || bound != req.CustomerID {
			return echo.NewHTTPError(403, "客户范围不匹配")
		}
	}
	out, err := h.sales.QuotePurchaseProcessing(c.Request().Context(), req)
	if err != nil {
		return c.JSON(400, map[string]string{"error": err.Error()})
	}
	return c.JSON(200, out)
}
