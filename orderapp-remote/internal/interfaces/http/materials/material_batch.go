package materials

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v4"
	materialsapp "orderapp/internal/application/materials"
	"orderapp/internal/interfaces/http/support"
)

func registerMaterialBatchAPI(e *echo.Echo, svc *materialsapp.Service) {
	e.POST("/api/materials/batch", func(c echo.Context) error {
		var req materialsapp.BatchInput
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		ctx := c.Request().Context()
		employeeID := support.CurrentEmployeeID(c)
		boundID, err := svc.ResolveBoundCustomerID(ctx, employeeID)
		if err != nil {
			return c.JSON(http.StatusForbidden, ErrorResponse{Error: err.Error()})
		}
		if boundID > 0 && (req.OwnerType != materialsapp.OwnerTypeCustomer || req.OwnerCustomerID != boundID) {
			return c.JSON(http.StatusForbidden, ErrorResponse{Error: "只能创建当前客户归属的物料"})
		}
		rows, err := svc.CreateBatch(ctx, materialsapp.CreateBatchCommand{Actor: support.ActorOf(c), EmployeeID: employeeID, RequestKey: c.Request().Header.Get("Idempotency-Key"), Input: req})
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, materialsapp.ErrBatchKeyConflict) {
				status = http.StatusConflict
			}
			return c.JSON(status, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, MaterialListResponse{Rows: rows})
	})
}
