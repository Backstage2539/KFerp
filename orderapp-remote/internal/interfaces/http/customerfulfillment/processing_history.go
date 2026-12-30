package customerfulfillment

import (
	"errors"
	"github.com/labstack/echo/v4"
	cf "orderapp/internal/application/customerfulfillment"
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
		if err == nil && !slices.Contains(sections, "bills") && portalHasCapability(o, "settlement") {
			sections, err = a.purchaseBillSections(c, o.CustomerID, sections)
		}
		return support.ProcessingHistoryScope{ID: o.CustomerID, Name: o.CustomerName, Sections: sections}, err
	})
	support.RegisterProcessingHistory(e, "/api/customer-fulfillment/:customer_id/processing-history", a.sharedProcessing, func(c echo.Context) (support.ProcessingHistoryScope, error) {
		id, err := parseID(c.Param("customer_id"), "customer")
		if err != nil {
			return support.ProcessingHistoryScope{}, echo.NewHTTPError(400, "客户无效")
		}
		// Internal bill detail requires finance.read. Other sections keep the stock.read gate.
		o, err := a.svc.InternalCustomerPortalOverview(c.Request().Context(), id)
		if err != nil {
			return support.ProcessingHistoryScope{}, echo.NewHTTPError(404, "客户不存在")
		}
		actor, ok, err := support.CurrentActor(c, a.authz)
		if err != nil || !ok {
			return support.ProcessingHistoryScope{}, echo.NewHTTPError(403, "无权查看客户履约记录")
		}
		// Staff opening a bill listed in finance may still need its snapshot
		// after processing ends. The reader binds the batch to this customer.
		if c.Param("bill_id") != "" {
			if !actor.Can("finance.read") {
				return support.ProcessingHistoryScope{}, echo.NewHTTPError(403, "无权查看加工账单")
			}
			return support.ProcessingHistoryScope{ID: id, Name: o.CustomerName, Sections: []string{"bills"}}, nil
		}
		sections, err := app.WorkOrderHistorySections(c.Request().Context(), a.sharedProcessing, id, func(code string) bool {
			return slices.Contains(o.Capabilities, code) && (code != app.CapabilitySettlement || actor.Can("finance.read"))
		})
		if err == nil && !slices.Contains(sections, "bills") && actor.Can("finance.read") {
			sections, err = a.purchaseBillSections(c, id, sections)
		}
		return support.ProcessingHistoryScope{ID: id, Name: o.CustomerName, Sections: sections}, err
	})
}

// Purchase-only customers can read their processing bills with the effective settlement entitlement.
func (a api) purchaseBillSections(c echo.Context, customer int64, sections []string) ([]string, error) {
	if c.Param("section") != "bills" && c.Param("bill_id") == "" {
		return sections, nil
	}
	rows, err := a.svc.CustomerPurchaseProcessing(c.Request().Context(), customer, 0, 1, true)
	if errors.Is(err, cf.ErrPurchaseProcessingFeesDisabled) {
		return sections, nil
	}
	if err == nil && len(rows) > 0 {
		sections = append(sections, "bills")
	}
	return sections, err
}
