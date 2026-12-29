package customerfulfillment

import (
	"context"
	"errors"
	"net/http"
	"strings"

	portal "orderapp/internal/application/customerportal"
	"orderapp/internal/interfaces/http/support"

	"github.com/labstack/echo/v4"
)

type planningCustomerReader interface {
	ProcessingPlanningCustomerID(context.Context, int64) (int64, error)
}

type planningOrderItem struct {
	ProductName   string  `json:"product_name"`
	SpecName      string  `json:"spec_name,omitempty"`
	InventoryUnit string  `json:"inventory_unit"`
	Qty           float64 `json:"qty"`
}

// The production role may schedule an existing order. It does not grant
// access to settlement quotes, customer notes or the full fulfillment record.
func (a api) planProcessingRequest(arrange bool) echo.HandlerFunc {
	return func(c echo.Context) error {
		actor, ok, err := support.CurrentActor(c, a.authz)
		if err != nil || !ok || actor.AccountType == support.AccountTypeChannelCustomer || !actor.Can("production.run") {
			return echo.NewHTTPError(http.StatusForbidden, "仅限有生产操作权限的内部员工核料和安排生产")
		}
		reader, ok := a.sharedProcessing.(planningCustomerReader)
		if !ok {
			return echo.NewHTTPError(http.StatusServiceUnavailable, "加工订单查询不可用")
		}
		id, err := parseID(c.Param("id"), "processing request")
		if err != nil {
			return customerFulfillmentError(c, http.StatusBadRequest, err)
		}
		ctx := c.Request().Context()
		customerID, err := reader.ProcessingPlanningCustomerID(ctx, id)
		if err != nil {
			return planningOrderError(c, err)
		}
		// customer_id is only a consistency check for the current view.
		if raw := c.QueryParam("customer_id"); raw != "" {
			selected, err := parseID(raw, "customer")
			if err != nil || selected != customerID {
				return echo.NewHTTPError(http.StatusNotFound, "当前客户下未找到加工订单")
			}
		}
		cmd := portal.CreateProcessingRequestCommand{
			CustomerID: customerID, CreatedBy: support.ActorOf(c), ManageBatches: true, ProductionPlanning: true,
			ProcessingWorkOrderInput: portal.ProcessingWorkOrderInput{PendingRequestID: id},
		}
		if !arrange {
			preview, err := a.sharedProcessing.PreviewProcessingRequestForCustomer(ctx, cmd)
			if err != nil {
				return planningOrderError(c, err)
			}
			items := make([]planningOrderItem, len(preview.Items))
			for i, item := range preview.Items {
				items[i] = planningOrderItem{ProductName: item.ProductName, SpecName: item.SpecName, InventoryUnit: item.InventoryUnit, Qty: item.Qty}
			}
			return c.JSON(http.StatusOK, map[string]any{
				"processing_plan": preview.ProcessingPlan, "configuration_valid": preview.ConfigurationValid,
				"can_submit": preview.CanSubmit, "materials_ready": preview.MaterialsReady, "items": items,
			})
		}
		var req struct {
			Qty            float64 `json:"qty"`
			PlanRevision   string  `json:"plan_revision"`
			IdempotencyKey string  `json:"idempotency_key"`
		}
		if err := c.Bind(&req); err != nil || req.Qty <= 0 || strings.TrimSpace(req.PlanRevision) == "" || strings.TrimSpace(req.IdempotencyKey) == "" {
			return echo.NewHTTPError(http.StatusBadRequest, "请先核料并填写本批数量")
		}
		cmd.Qty, cmd.PlanRevision, cmd.IdempotencyKey = req.Qty, req.PlanRevision, req.IdempotencyKey
		row, err := a.sharedProcessing.CreateProcessingRequestForCustomer(ctx, cmd)
		if err != nil {
			return planningOrderError(c, err)
		}
		return c.JSON(http.StatusOK, map[string]any{
			"id": row.ID, "request_no": row.RequestNo, "status": row.Status, "processing_plan": row.ProcessingPlan,
		})
	}
}

func planningOrderError(c echo.Context, err error) error {
	var pricing portal.ProcessingPricingConfigurationError
	var shortage *portal.ProcessingMaterialsUnavailableError
	var quantity portal.ProcessingQuantityError
	switch {
	case errors.Is(err, portal.ErrWorkOrderTypeUnavailable):
		return echo.NewHTTPError(http.StatusNotFound, "未找到可安排的加工订单，请刷新后重试")
	case errors.As(err, &pricing), errors.Is(err, portal.ErrProcessingPriceTemplateInvalid):
		return echo.NewHTTPError(http.StatusConflict, "订单计费配置异常，请联系履约人员核对")
	case errors.As(err, &shortage):
		return echo.NewHTTPError(http.StatusConflict, "物料可用量已变化，请重新核料")
	case errors.Is(err, portal.ErrProcessingRequestIdempotency):
		return echo.NewHTTPError(http.StatusConflict, "本次提交与之前的安排不一致，请刷新后核对批次")
	case errors.Is(err, portal.ErrProcessingProductDisabled):
		return customerFulfillmentError(c, http.StatusConflict, portal.ErrProcessingProductDisabled)
	case errors.As(err, &quantity):
		return customerFulfillmentError(c, http.StatusBadRequest, quantity)
	}
	return echo.NewHTTPError(http.StatusBadRequest, "无法核对订单，请检查当前订单和生产配置").SetInternal(err)
}
