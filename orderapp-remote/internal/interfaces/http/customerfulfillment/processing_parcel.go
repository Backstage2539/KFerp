package customerfulfillment

import (
	"net/http"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/sales"
)

func (a api) registerProcessingParcels(e *echo.Echo) {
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
			return c.JSON(http.StatusOK, map[string]any{"rows": rows})
		}
		var body struct {
			TrackingNo string                     `json:"tracking_no"`
			Items      []app.ProcessingParcelItem `json:"items"`
		}
		if err := c.Bind(&body); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "运单明细无效")
		}
		result, err := svc.ShipProcessingParcel(c.Request().Context(), app.ProcessingParcelCommand{CustomerID: customer, OrderID: order, Actor: currentCustomerFulfillmentActor(c), TrackingNo: body.TrackingNo, Items: body.Items})
		if err != nil {
			return customerFulfillmentError(c, http.StatusBadRequest, err)
		}
		return c.JSON(http.StatusOK, result)
	}
	e.GET(path, handle)
	e.POST(path, handle)
}
