package customerfulfillment

import (
	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerportal"
	"orderapp/internal/interfaces/http/support"
	"slices"
)

func (a api) registerProcessingHistory(e *echo.Echo) {
	support.RegisterProcessingHistory(e, "/api/customer-processing/portal/history", a.sharedProcessing, func(c echo.Context) (support.ProcessingHistoryScope, error) {
		o, err := a.portalWorkbenchScope(c, "")
		if err != nil {
			return support.ProcessingHistoryScope{}, err
		}
		sections, err := app.WorkOrderHistorySections(c.Request().Context(), a.sharedProcessing, o.CustomerID, func(code string) bool { return slices.Contains(o.Capabilities, code) })
		return support.ProcessingHistoryScope{ID: o.CustomerID, Name: o.CustomerName, Sections: sections}, err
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
		actor, ok, err := support.CurrentActor(c, a.authz)
		if err != nil || !ok {
			return support.ProcessingHistoryScope{}, echo.NewHTTPError(403, "无权查看客户履约记录")
		}
		sections, err := app.WorkOrderHistorySections(c.Request().Context(), a.sharedProcessing, id, func(code string) bool {
			return slices.Contains(o.Capabilities, code) && (code != app.CapabilitySettlement || actor.Can("finance.read"))
		})
		return support.ProcessingHistoryScope{ID: id, Name: o.CustomerName, Sections: sections}, err
	})
}
