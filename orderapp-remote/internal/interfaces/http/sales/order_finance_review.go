package sales

import (
	"fmt"
	"github.com/labstack/echo/v4"
	"net/http"
	app "orderapp/internal/application/sales"
	"orderapp/internal/interfaces/http/support"
	"strconv"
	"strings"
)

func (h orderAPIHandler) internalPermission(c echo.Context, key string) bool {
	a, authenticated, err := support.CurrentActor(c, h.authz)
	return err == nil && authenticated && a.Can(key) && a.AccountType != support.AccountTypeChannelCustomer &&
		!support.CustomerFinanceScopeLimited(c) && !support.CustomerFulfillmentOrderScopeLimited(c) && c.Get("portal_customer_id") == nil
}
func (h orderAPIHandler) orderFinanceList(c echo.Context) error {
	if !h.internalPermission(c, "finance.read") {
		return c.JSON(http.StatusForbidden, echo.Map{"error": "无订单对账权限"})
	}
	page, size := 1, 30
	if v := c.QueryParam("page"); v != "" {
		page, _ = strconv.Atoi(v)
	}
	if v := c.QueryParam("page_size"); v != "" {
		size, _ = strconv.Atoi(v)
	}
	f := app.OrderFinanceFilter{Month: c.QueryParam("month"), Q: c.QueryParam("q"), Status: c.QueryParam("status"), Page: page, PageSize: size}
	data, err := h.sales.ListOrderFinanceReviews(c.Request().Context(), f)
	if err != nil {
		return orderReviewError(c, err)
	}
	data.CanWrite = h.internalPermission(c, "finance.write")
	data.CanAdjust = data.CanWrite && h.internalPermission(c, "finance.close")
	return c.JSON(200, data)
}
func (h orderAPIHandler) reviewOrders(c echo.Context) error {
	if !h.internalPermission(c, "finance.write") {
		return c.JSON(http.StatusForbidden, echo.Map{"error": "无确认对账权限"})
	}
	var cmd app.OrderFinanceCommand
	if err := c.Bind(&cmd); err != nil {
		return c.JSON(400, echo.Map{"error": "请检查订单和实际核对金额"})
	}
	if cmd.Action == "adjust" && !h.internalPermission(c, "finance.close") {
		return c.JSON(403, echo.Map{"error": "请由有结账权限的财务人员执行调整"})
	}
	cmd.Actor = support.ActorOf(c)
	if err := h.sales.ReviewOrders(c.Request().Context(), cmd); err != nil {
		return orderReviewError(c, err)
	}
	return c.JSON(200, echo.Map{"ok": true, "count": len(cmd.Items)})
}
func (h orderAPIHandler) resolveEditFollowup(c echo.Context) error {
	if !h.internalPermission(c, "orders.write") {
		return c.JSON(403, echo.Map{"error": "无处理权限"})
	}
	orderID, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	id, _ := strconv.ParseInt(c.Param("followup_id"), 10, 64)
	var input struct {
		Resolution string `json:"resolution"`
	}
	if err := c.Bind(&input); err != nil {
		return orderReviewError(c, fmt.Errorf("请填写处理说明"))
	}
	if err := h.sales.ResolveEditFollowup(c.Request().Context(), orderID, id, input.Resolution, support.ActorOf(c)); err != nil {
		return orderReviewError(c, err)
	}
	return c.JSON(200, echo.Map{"ok": true})
}
func orderReviewError(c echo.Context, err error) error {
	if s, ok := app.OrderEditConflictMessage(err); ok {
		return c.JSON(409, echo.Map{"error": s})
	}
	if strings.Contains(err.Error(), "SQLSTATE") || strings.Contains(err.Error(), "scan error") {
		c.Logger().Error(err)
		return c.JSON(500, echo.Map{"error": "对账失败，操作未生效，请刷新重试"})
	}
	return c.JSON(400, echo.Map{"error": err.Error()})
}
