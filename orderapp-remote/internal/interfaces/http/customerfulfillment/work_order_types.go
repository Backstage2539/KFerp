package customerfulfillment

import (
	"context"
	"github.com/labstack/echo/v4"
	"net/http"
	app "orderapp/internal/application/customerportal"
)

func (a api) workOrderTypes(c echo.Context) error {
	scope, err := a.sharedProcessingScope(c)
	if err != nil {
		return err
	}
	svc, ok := a.sharedProcessing.(interface {
		ListFulfillmentWorkOrderTypesForCustomer(context.Context, int64) ([]app.ProcessingWorkOrderType, error)
	})
	if !ok {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "工单类型服务不可用"})
	}
	rows, err := svc.ListFulfillmentWorkOrderTypesForCustomer(c.Request().Context(), scope.CustomerID)
	if err != nil {
		return customerPortalError(c, err)
	}
	return c.JSON(http.StatusOK, map[string]any{"rows": rows})
}
