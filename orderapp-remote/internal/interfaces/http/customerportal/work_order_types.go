package customerportal

import (
	"context"
	"errors"
	"github.com/labstack/echo/v4"
	"net/http"
	app "orderapp/internal/application/customerportal"
	"orderapp/internal/interfaces/http/support"
)

type workOrderTypeReader interface {
	ListProcessingWorkOrderTypesForCustomer(context.Context, int64) ([]app.ProcessingWorkOrderType, error)
}
type workOrderTypeAdmin interface {
	WorkOrderTypeSettings(context.Context) (app.WorkOrderTypeSettings, error)
	SaveWorkOrderType(context.Context, app.ProcessingWorkOrderType, bool, string) (app.ProcessingWorkOrderType, error)
}

func registerWorkOrderTypeRoutes(e *echo.Echo, deps Dependencies) {
	e.GET("/api/mini/processing/work-order-types", func(c echo.Context) error {
		token := miniTokenFromHeader(c.Request().Header.Get(echo.HeaderAuthorization))
		if token == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "请先登录"})
		}
		reader, ok := deps.CustomerPortal.(workOrderTypeReader)
		if !ok {
			return miniInternalError(c)
		}
		current, err := deps.CustomerPortal.Me(c.Request().Context(), token)
		if err != nil {
			return miniBusinessError(c, err)
		}
		if current.CurrentCustomerID <= 0 || !current.HasCapability(app.CapabilityProcessing) {
			return miniBusinessError(c, app.ErrCapabilityNotEnabled)
		}
		rows, err := reader.ListProcessingWorkOrderTypesForCustomer(c.Request().Context(), current.CurrentCustomerID)
		if err != nil {
			return miniBusinessError(c, err)
		}
		return c.JSON(http.StatusOK, map[string]any{"rows": rows})
	})
	adminPath := "/api/outsource/work-order-types"
	e.GET(adminPath, func(c echo.Context) error {
		actor, ok, err := support.CurrentActor(c, deps.Authz)
		if err != nil || !ok || actor.AccountType == support.AccountTypeChannelCustomer || !actor.Can("settings.write") {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "请使用有模板维护权限的员工账号"})
		}

		svc, ok := deps.CustomerPortal.(workOrderTypeAdmin)
		if !ok {
			return miniInternalError(c)
		}
		result, err := svc.WorkOrderTypeSettings(c.Request().Context())
		if err != nil {
			return miniInternalError(c)
		}
		return c.JSON(http.StatusOK, result)
	})
	e.POST(adminPath, func(c echo.Context) error {
		svc, ok := deps.CustomerPortal.(workOrderTypeAdmin)
		if !ok {
			return miniInternalError(c)
		}
		actor, ok, err := support.CurrentActor(c, deps.Authz)
		if err != nil || !ok || actor.AccountType == support.AccountTypeChannelCustomer || !actor.Can("settings.write") {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "请使用有模板维护权限的员工账号"})
		}
		var req struct {
			app.ProcessingWorkOrderType
			Publish bool `json:"publish"`
		}
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "工单类型格式错误"})
		}
		row, err := svc.SaveWorkOrderType(c.Request().Context(), req.ProcessingWorkOrderType, req.Publish, actor.Name)
		if err != nil {
			code := http.StatusBadRequest
			if errors.Is(err, app.ErrWorkOrderTypeConflict) {
				code = http.StatusConflict
			}
			return c.JSON(code, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, row)
	})
}
