package sales

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/sales"
	"orderapp/internal/interfaces/http/support"
)

func shippingCorrection(s *app.Service) echo.HandlerFunc {
	return func(c echo.Context) error {
		if err := shippingReturnStaff(c); err != nil || c.Response().Committed {
			return err
		}
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(400, map[string]string{"error": "订单号无效"})
		}
		r, err := s.ShippingCorrections()
		if err != nil {
			return c.JSON(503, map[string]string{"error": err.Error()})
		}
		ctx := c.Request().Context()
		if c.Request().Method == http.MethodGet {
			v, err := r.ShippingCorrection(ctx, id)
			if err != nil {
				return c.JSON(409, map[string]string{"error": err.Error()})
			}
			return c.JSON(200, v)
		}
		var cmd app.ShippingCorrectionCommand
		if c.Bind(&cmd) != nil {
			return c.JSON(400, map[string]string{"error": "更正内容无效"})
		}
		if err := cmd.Validate(); err != nil {
			return c.JSON(400, map[string]string{"error": err.Error()})
		}
		if err := r.CorrectShipping(ctx, support.ActorOf(c), id, cmd); err != nil {
			return c.JSON(409, map[string]string{"error": err.Error()})
		}
		return c.JSON(200, map[string]bool{"ok": true})
	}
}
