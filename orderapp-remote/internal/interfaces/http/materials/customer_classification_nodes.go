package materials

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
	materialsapp "orderapp/internal/application/materials"
	"orderapp/internal/interfaces/http/support"
)

func registerMaterialCustomerClassifications(e *echo.Echo, svc *materialsapp.Service) {
	e.GET("/api/materials/customer-classifications", func(c echo.Context) error {
		customerID, err := strconv.ParseInt(c.QueryParam("customer_id"), 10, 64)
		if err != nil || customerID <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "请选择客户"})
		}
		ctx := c.Request().Context()
		bound, err := svc.ResolveBoundCustomerID(ctx, support.CurrentEmployeeID(c))
		if err != nil {
			return c.JSON(http.StatusForbidden, ErrorResponse{Error: err.Error()})
		}
		if bound > 0 && bound != customerID {
			return c.JSON(http.StatusForbidden, ErrorResponse{Error: "只能查看当前客户的物料分组"})
		}
		nodes, err := svc.CustomerCatalogNodes(ctx, customerID)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "加载客户物料分组失败"})
		}
		return c.JSON(http.StatusOK, map[string]any{"nodes": nodes})
	})
}
