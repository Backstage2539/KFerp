package customerfulfillment

import (
	"context"
	"net/http"
	"orderapp/internal/interfaces/http/support"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/sales"
)

func (a api) registerProcessingParcels(e *echo.Echo) {
	e.GET("/api/customer-fulfillment/:customer_id/orders/:order_id/packages", func(c echo.Context) error {
		customerID, err := parseID(c.Param("customer_id"), "customer")
		if err != nil {
			return echo.NewHTTPError(400, "客户无效")
		}
		return support.RespondOrderPackages(c, a.svc, customerID)
	})
	e.GET("/api/customer-processing/portal/orders/:order_id/packages", func(c echo.Context) error {
		scope, err := a.portalWorkbenchScope(c, "")
		if err != nil {
			return err
		}
		if !portalHasCapability(scope, "direct_ship") && !portalHasCapability(scope, "processing") && !portalHasCapability(scope, "shipping_query") {
			return echo.NewHTTPError(403, "未开通代发查询")
		}
		return support.RespondOrderPackages(c, a.svc, scope.CustomerID)
	})
	const path = "/api/customer-fulfillment/:customer_id/orders/:order_id/parcel-shipments"
	handle := func(c echo.Context) error {
		customer, err := parseID(c.Param("customer_id"), "customer")
		if err != nil {
			return customerFulfillmentError(c, http.StatusBadRequest, err)
		}
		order, err := parseID(c.Param("order_id"), "order")
		if err != nil {
			return customerFulfillmentError(c, http.StatusBadRequest, err)
		}
		svc, ok := a.sales.(app.ProcessingParcelService)
		if !ok {
			return echo.NewHTTPError(http.StatusServiceUnavailable, "发货服务不可用")
		}
		if c.Request().Method == http.MethodGet {
			rows, err := svc.ProcessingParcelOptions(c.Request().Context(), customer, order)
			if err != nil {
				return customerFulfillmentError(c, http.StatusBadRequest, err)
			}
			var carriers []app.LogisticsCompany
			if lister, ok := a.sales.(interface {
				ListLogisticsCompanies(context.Context, bool) ([]app.LogisticsCompany, error)
			}); ok {
				carriers, err = lister.ListLogisticsCompanies(c.Request().Context(), false)
				if err != nil {
					return err
				}
			}
			return c.JSON(http.StatusOK, map[string]any{"rows": rows, "carriers": carriers})
		}
		var body struct {
			CarrierID  int64                      `json:"carrier_id"`
			TrackingNo string                     `json:"tracking_no"`
			Items      []app.ProcessingParcelItem `json:"items"`
		}
		if err := c.Bind(&body); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "运单明细无效")
		}
		result, err := svc.ShipProcessingParcel(c.Request().Context(), app.ProcessingParcelCommand{CustomerID: customer, OrderID: order, CarrierID: body.CarrierID, Actor: currentCustomerFulfillmentActor(c), TrackingNo: body.TrackingNo, Items: body.Items})
		if err != nil {
			return customerFulfillmentError(c, http.StatusBadRequest, err)
		}
		return c.JSON(http.StatusOK, result)
	}
	e.GET(path, handle)
	e.POST(path, handle)
}
