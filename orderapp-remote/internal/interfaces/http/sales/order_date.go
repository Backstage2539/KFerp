package sales

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/sales"
	"orderapp/internal/interfaces/http/support"
)

func (h orderAPIHandler) updateOrderDate(c echo.Context) error {
	if !h.internalPermission(c, "orders.write") || support.RequireEmployeeBound(c) != nil {
		return c.JSON(http.StatusForbidden, echo.Map{"error": "需要内部员工的订单编辑权限"})
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	var cmd app.UpdateOrderDateCommand
	if err != nil || id <= 0 || decodeBatchStatus(c, &cmd) != nil {
		return c.JSON(http.StatusBadRequest, echo.Map{"error": "仅支持提交订单日期和订单版本"})
	}
	cmd.OrderID, cmd.Actor = id, support.ActorOf(c)
	revision, err := h.sales.UpdateOrderDate(c.Request().Context(), cmd)
	if err != nil {
		return orderReviewError(c, err)
	}
	return c.JSON(http.StatusOK, echo.Map{"ok": true, "order_date": cmd.OrderDate, "edit_revision": revision})
}
