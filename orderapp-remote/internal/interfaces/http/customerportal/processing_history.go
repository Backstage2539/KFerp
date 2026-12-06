package customerportal

import (
	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerportal"
	"orderapp/internal/interfaces/http/support"
)

func registerProcessingHistory(e *echo.Echo, svc Service) {
	support.RegisterProcessingHistory(e, "/api/mini/processing-history", svc, func(c echo.Context) (support.ProcessingHistoryScope, error) {
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return support.ProcessingHistoryScope{}, echo.NewHTTPError(401, "请先登录")
		}
		if svc == nil {
			return support.ProcessingHistoryScope{}, echo.NewHTTPError(503, "客户服务不可用")
		}
		current, err := svc.Me(c.Request().Context(), token)
		if err != nil {
			return support.ProcessingHistoryScope{}, echo.NewHTTPError(401, "登录已失效")
		}
		sections, err := app.WorkOrderHistorySections(c.Request().Context(), svc, current.CurrentCustomerID, current.HasCapability)
		return support.ProcessingHistoryScope{ID: current.CurrentCustomerID, Name: current.CurrentCustomerName, Sections: sections}, err
	})
}
