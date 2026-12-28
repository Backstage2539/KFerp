package materials

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
	materialsapp "orderapp/internal/application/materials"
	"orderapp/internal/interfaces/http/support"
)

func registerMaterialCustomerClassifications(e *echo.Echo, svc *materialsapp.Service) {
	e.Match([]string{http.MethodGet, http.MethodPut}, "/api/materials/customer-classifications", func(c echo.Context) error {
		customerID, err := strconv.ParseInt(c.QueryParam("customer_id"), 10, 64)
		if err != nil || customerID <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "请选择客户"})
		}
		ctx := c.Request().Context()
		bound, err := svc.ResolveBoundCustomerID(ctx, support.CurrentEmployeeID(c))
		if err != nil {
			return c.JSON(http.StatusForbidden, ErrorResponse{Error: err.Error()})
		}
		if c.Request().Method == http.MethodPut {
			if bound > 0 {
				return c.JSON(http.StatusForbidden, ErrorResponse{Error: "仅内部员工可维护客户物料分组"})
			}
			var input struct {
				Mode string `json:"mode"`
			}
			if err := c.Bind(&input); err != nil {
				return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "请选择分组来源"})
			}
			if err := svc.SaveCustomerClassificationMode(ctx, customerID, input.Mode, support.ActorOf(c)); err != nil {
				return customerClassificationError(c, err)
			}
			return c.JSON(http.StatusOK, input)
		}
		if bound > 0 && bound != customerID {
			return c.JSON(http.StatusForbidden, ErrorResponse{Error: "只能查看当前客户的物料分组"})
		}
		mode, configured, err := svc.CustomerClassificationMode(ctx, customerID)
		if err != nil {
			return customerClassificationError(c, err)
		}
		nodes, err := svc.CustomerCatalogNodes(ctx, customerID)
		if err != nil {
			return customerClassificationError(c, err)
		}
		return c.JSON(http.StatusOK, map[string]any{"nodes": nodes, "mode": mode, "configured": configured})
	})
}

func customerClassificationError(c echo.Context, err error) error {
	if errors.Is(err, materialsapp.ErrClassificationCustomer) || errors.Is(err, materialsapp.ErrClassificationMode) {
		return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
	}
	c.Logger().Error(err)
	return c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "客户物料分组处理失败，请重试"})
}
