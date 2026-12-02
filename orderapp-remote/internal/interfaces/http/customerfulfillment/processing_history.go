package customerfulfillment

import (
	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerportal"
	"orderapp/internal/interfaces/http/support"
	"slices"
)

func (a api) registerProcessingHistory(e *echo.Echo) {
	support.RegisterProcessingHistory(e, "/api/customer-processing/portal/history", a.sharedProcessing, func(c echo.Context) (support.ProcessingHistoryScope, error) {
		o, err := a.portalWorkbenchScope(c, "processing")
		if err != nil {
			return support.ProcessingHistoryScope{}, err
		}
		return support.ProcessingHistoryScope{ID: o.CustomerID, Name: o.CustomerName, Sections: app.HistorySections(func(code string) bool { return slices.Contains(o.Capabilities, code) })}, nil
	})
	support.RegisterProcessingHistory(e, "/api/customer-fulfillment/:customer_id/processing-history", a.sharedProcessing, func(c echo.Context) (support.ProcessingHistoryScope, error) {
		id, err := parseID(c.Param("customer_id"), "customer")
		if err != nil {
			return support.ProcessingHistoryScope{}, echo.NewHTTPError(400, "客户无效")
		}
		// The customer-fulfillment prefix enforces an internal employee with stock.read.
		o, err := a.svc.InternalCustomerPortalOverview(c.Request().Context(), id)
		if err != nil {
			return support.ProcessingHistoryScope{}, echo.NewHTTPError(404, "客户不存在")
		}
		return support.ProcessingHistoryScope{ID: id, Name: o.CustomerName, Sections: app.HistorySections(func(code string) bool { return slices.Contains(o.Capabilities, code) })}, nil
	})
}
