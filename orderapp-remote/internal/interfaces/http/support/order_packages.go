package support

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerfulfillment"
)

func RespondOrderPackages(c echo.Context, service any, customerID int64) error {
	order, err := strconv.ParseInt(c.Param("order_id"), 10, 64)
	if err != nil || order <= 0 {
		return echo.NewHTTPError(http.StatusBadRequest, "订单无效")
	}
	reader, ok := service.(app.OrderPackageReader)
	if !ok {
		return echo.NewHTTPError(http.StatusServiceUnavailable, "包裹服务不可用")
	}
	packages, err := reader.CustomerOrderPackages(c.Request().Context(), customerID, order)
	if errors.Is(err, app.ErrMiniDirectShipRequestNotFound) {
		return echo.NewHTTPError(http.StatusNotFound, "订单不存在")
	}
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"packages": packages})
}
