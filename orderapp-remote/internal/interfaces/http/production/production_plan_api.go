package production

import (
	"net/http"
	productionapp "orderapp/internal/application/production"
	support "orderapp/internal/interfaces/http/support"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"
)

type productionPlanCreateRequest struct {
	Items      []productionapp.StockProductionTarget `json:"items"`
	RequestID  string                                `json:"request_id"`
	From       string                                `json:"from"`
	To         string                                `json:"to"`
	CustomerID int64                                 `json:"customer_id"`
	SourceType string                                `json:"source_type"`
	Selected   []string                              `json:"selected"`
	InputByKey map[string]int64                      `json:"input_by_key"`
}

type linkedReplenishmentRequest struct {
	Release              bool    `json:"release,omitempty"`
	SourceWorkOrderID    int64   `json:"source_work_order_id"`
	ConsumerWorkOrderIDs []int64 `json:"consumer_work_order_ids"`
	ExpectedVersion      string  `json:"expected_version"`
	RequestID            string  `json:"request_id"`
}

type productionPlanUpdateRequest struct {
	productionPlanCreateRequest
	Revision int64 `json:"revision"`
}

type productionPlanBatchSubmitRequest struct {
	IDs         []int64          `json:"ids"`
	DraftTokens map[int64]string `json:"draft_tokens"`
}

type productionPlanSubmitRequest struct {
	DraftToken string `json:"draft_token"`
}

type productionPlanOperationSplitsRequest struct {
	Items []productionapp.ProductionPlanOperationSplit `json:"items"`
}

type productionPlanCancelRequest struct {
	Note string `json:"note"`
}

type productionReplanRequest struct {
	Revision              int64            `json:"revision"`
	ProductionPlanItemIDs []int64          `json:"production_plan_item_ids"`
	From                  string           `json:"from"`
	To                    string           `json:"to"`
	CustomerID            int64            `json:"customer_id"`
	Selected              []string         `json:"selected"`
	InputByKey            map[string]int64 `json:"input_by_key"`
	RequestID             string           `json:"request_id"`
}

type productionPlanItemTargetWarehouseRequest struct {
	TargetWarehouse string `json:"target_warehouse"`
}

type productionPlanItemComponentSourcesRequest struct {
	Sources []productionapp.ProductionPlanComponentSource `json:"sources"`
}

type productionPlanDraftRequest struct {
	DraftToken       string                                        `json:"draft_token"`
	AckSupplyRecheck bool                                          `json:"ack_supply_recheck"`
	Items            []productionapp.ProductionPlanDraftItem       `json:"items"`
	ComponentSources []productionapp.ProductionPlanComponentSource `json:"component_sources"`
	OperationSplits  []productionapp.ProductionPlanOperationSplit  `json:"operation_splits"`
}

func registerProductionPlanAPI(e *echo.Echo, productionSvc *productionapp.Service) {
	e.GET("/api/production-plans/:id/semi-finished-stock", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "无效的生产计划"})
		}
		result, err := productionSvc.GetSemiFinishedStock(c.Request().Context(), id)
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, result)
	})
	e.POST("/api/production-plans/:id/semi-finished-stock", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "无效的生产计划"})
		}
		var cmd productionapp.SemiFinishedStockCommand
		if err = c.Bind(&cmd); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "无效的半成品选择"})
		}
		cmd.PlanID, cmd.Operator = id, support.ActorOf(c)
		result, err := productionSvc.UpdateSemiFinishedStock(c.Request().Context(), cmd)
		if err != nil {
			return c.JSON(http.StatusConflict, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, result)
	})
	e.POST("/api/production-plans/:id/semi-finished-stock/transfer-to-wip", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "无效的生产计划"})
		}
		var cmd productionapp.SemiFinishedTransferCommand
		if err = c.Bind(&cmd); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "无效的转仓请求"})
		}
		cmd.PlanID, cmd.Operator = id, support.ActorOf(c)
		result, err := productionSvc.TransferSemiFinishedToWIP(c.Request().Context(), cmd)
		if err != nil {
			return c.JSON(http.StatusConflict, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, result)
	})
	e.GET("/api/production-plans/:id/material-transfer-options", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "无效的生产计划"})
		}
		sourceID, err := strconv.ParseInt(c.QueryParam("source_id"), 10, 64)
		if err != nil || sourceID <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "请选择计划物料"})
		}
		result, err := productionSvc.PlanMaterialTransferOptions(c.Request().Context(), id, sourceID, c.QueryParam("warehouse"))
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, result)
	})
	e.POST("/api/production-plans/:id/material-transfers/preview", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "无效的生产计划"})
		}
		var req productionapp.PlanMaterialTransferCommand
		if err = c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "无效的调拨预览请求"})
		}
		req.ProductionPlanID = id
		req.Operator = support.ActorOf(c)
		result, err := productionSvc.PreviewPlanMaterialTransfers(c.Request().Context(), req)
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, result)
	})
	e.POST("/api/production-plans/:id/material-transfers", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "无效的生产计划"})
		}
		var req productionapp.PlanMaterialTransferCommand
		if err = c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "无效的调拨请求"})
		}
		req.ProductionPlanID = id
		req.Operator = support.ActorOf(c)
		result, err := productionSvc.CreatePlanMaterialTransfers(c.Request().Context(), req)
		if err != nil {
			status := http.StatusBadRequest
			if strings.Contains(err.Error(), "已变化") || strings.Contains(err.Error(), "重复请求内容不一致") {
				status = http.StatusConflict
			}
			return c.JSON(status, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, result)
	})
	e.POST("/api/production/work-orders/replenishment/preview", func(c echo.Context) error {
		var req linkedReplenishmentRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
		}
		preview, err := productionSvc.PreviewLinkedReplenishment(c.Request().Context(), productionapp.LinkedReplenishmentCommand{SourceWorkOrderID: req.SourceWorkOrderID, ConsumerWorkOrderIDs: req.ConsumerWorkOrderIDs, Operator: support.ActorOf(c)})
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, preview)
	})
	e.POST("/api/production/work-orders/replenishment", func(c echo.Context) error {
		var req linkedReplenishmentRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
		}
		plan, err := productionSvc.CreateLinkedReplenishment(c.Request().Context(), productionapp.LinkedReplenishmentCommand{SourceWorkOrderID: req.SourceWorkOrderID, ConsumerWorkOrderIDs: req.ConsumerWorkOrderIDs, ExpectedVersion: req.ExpectedVersion, RequestID: req.RequestID, Release: req.Release, Operator: support.ActorOf(c)})
		if err != nil {
			status := http.StatusBadRequest
			if strings.Contains(err.Error(), "版本已过期") || strings.Contains(err.Error(), "已变化") {
				status = http.StatusConflict
			}
			return c.JSON(status, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, plan)
	})
	e.POST("/api/production-plans/:id/refresh-supply", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid plan id"})
		}
		var req struct {
			ReviewMaterials bool    `json:"review_materials"`
			PreviewToken    string  `json:"preview_token"`
			CheckOnly       *bool   `json:"check_only"`
			DraftToken      *string `json:"draft_token"`
		}
		if c.Request().ContentLength != 0 {
			if err := c.Bind(&req); err != nil {
				return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
			}
		}
		legacy := req.CheckOnly == nil && req.DraftToken == nil
		checkOnly, token := false, ""
		if req.CheckOnly != nil {
			checkOnly = *req.CheckOnly
		}
		if req.DraftToken != nil {
			token = *req.DraftToken
		}
		var result productionapp.ProductionPlanSupplySyncResult
		if req.ReviewMaterials {
			legacy = false
			result, err = productionSvc.ReviewProductionPlanSupply(c.Request().Context(), id, support.ActorOf(c), token, req.PreviewToken, checkOnly)
		} else {
			result, err = productionSvc.SyncProductionPlanSupply(c.Request().Context(), id, support.ActorOf(c), token, checkOnly)
		}
		if err != nil {
			status := http.StatusBadRequest
			if strings.Contains(err.Error(), "版本已变化") {
				status = http.StatusConflict
			}
			return c.JSON(status, ErrorResponse{Error: err.Error()})
		}
		if legacy {
			return c.JSON(http.StatusOK, result.Plan)
		}
		return c.JSON(http.StatusOK, result)
	})
	e.POST("/api/production-plans/preview", func(c echo.Context) error {
		var req productionPlanCreateRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
		}
		selected := map[string]bool{}
		for _, key := range req.Selected {
			selected[key] = true
		}
		result, err := productionSvc.PreviewProductionPlan(c.Request().Context(), productionapp.CreateProductionPlanCommand{From: req.From, To: req.To, CustomerID: req.CustomerID, SourceType: req.SourceType, Selected: selected, Items: req.Items, Operator: support.ActorOf(c)})
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, result)
	})

	e.GET("/api/production-plans", func(c echo.Context) error {
		customerID, ok := support.OptionalCustomerID(c)
		if !ok {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "客户编号无效，请重新选择客户"})
		}
		rows, err := productionSvc.ListProductionPlans(c.Request().Context(), productionapp.ProductionPlanQuery{
			CustomerID: customerID,
			Status:     strings.TrimSpace(c.QueryParam("status")),
			TimeField:  strings.TrimSpace(c.QueryParam("time_field")),
			From:       strings.TrimSpace(c.QueryParam("from")),
			To:         strings.TrimSpace(c.QueryParam("to")),
			Limit:      support.IntParam(c, "limit", 50),
		})
		if err != nil {
			return c.JSON(http.StatusInternalServerError, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"rows": rows})
	})
	e.POST("/api/production-plans", func(c echo.Context) error {
		var req productionPlanCreateRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
		}
		selected := map[string]bool{}
		for _, key := range req.Selected {
			key = strings.TrimSpace(key)
			if key != "" {
				selected[key] = true
			}
		}
		plan, err := productionSvc.CreateProductionPlan(c.Request().Context(), productionapp.CreateProductionPlanCommand{
			Items: req.Items, RequestID: req.RequestID,
			From:       req.From,
			To:         req.To,
			CustomerID: req.CustomerID,
			SourceType: req.SourceType,
			Selected:   selected,
			InputByKey: req.InputByKey,
			Operator:   support.ActorOf(c),
		})
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, plan)
	})
	e.PATCH("/api/production-plans/:id", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid production_plan_id"})
		}
		var req productionPlanUpdateRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
		}
		selected := map[string]bool{}
		for _, key := range req.Selected {
			if key = strings.TrimSpace(key); key != "" {
				selected[key] = true
			}
		}
		plan, err := productionSvc.UpdateProductionPlan(c.Request().Context(), productionapp.UpdateProductionPlanCommand{
			ID: id, Revision: req.Revision, Items: req.Items, RequestID: req.RequestID,
			From: req.From, To: req.To, CustomerID: req.CustomerID, SourceType: req.SourceType,
			Selected: selected, InputByKey: req.InputByKey, Operator: support.ActorOf(c),
		})
		if err != nil {
			status := http.StatusBadRequest
			if strings.Contains(err.Error(), "草稿版本已变化") {
				status = http.StatusConflict
			}
			return c.JSON(status, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, plan)
	})
	e.POST("/api/production-plans/submit", func(c echo.Context) error {
		var req productionPlanBatchSubmitRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
		}
		res, err := productionSvc.SubmitProductionPlans(c.Request().Context(), productionapp.SubmitProductionPlansCommand{IDs: req.IDs, DraftTokens: req.DraftTokens, Operator: support.ActorOf(c)})
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, res)
	})
	e.GET("/api/production-plans/:id", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid production_plan_id"})
		}
		customerID, ok := support.OptionalCustomerID(c)
		if !ok {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "客户编号无效，请重新选择客户"})
		}
		plan, err := productionSvc.GetProductionPlan(c.Request().Context(), id)
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		scoped, ok := plan.ForCustomer(customerID)
		if !ok {
			return c.JSON(http.StatusNotFound, ErrorResponse{Error: "当前客户下没有此生产计划"})
		}
		return c.JSON(http.StatusOK, scoped)
	})
	e.POST("/api/production-plans/:id/replan/preview", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid production_plan_id"})
		}
		var req productionReplanRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
		}
		selected := map[string]bool{}
		for _, key := range req.Selected {
			if key = strings.TrimSpace(key); key != "" {
				selected[key] = true
			}
		}
		preview, err := productionSvc.PreviewProductionReplan(c.Request().Context(), productionapp.ProductionReplanPreviewCommand{
			ProductionPlanID: id, Revision: req.Revision, ProductionPlanItemIDs: req.ProductionPlanItemIDs,
			From: req.From, To: req.To, CustomerID: req.CustomerID, Selected: selected, InputByKey: req.InputByKey,
		})
		if err != nil {
			status := http.StatusBadRequest
			if strings.Contains(err.Error(), "版本已变化") {
				status = http.StatusConflict
			}
			return c.JSON(status, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, preview)
	})
	e.POST("/api/production-plans/:id/replan", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid production_plan_id"})
		}
		var req productionReplanRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
		}
		selected := map[string]bool{}
		for _, key := range req.Selected {
			if key = strings.TrimSpace(key); key != "" {
				selected[key] = true
			}
		}
		result, err := productionSvc.ReplanProduction(c.Request().Context(), productionapp.ProductionReplanCommand{
			ProductionReplanPreviewCommand: productionapp.ProductionReplanPreviewCommand{
				ProductionPlanID: id, Revision: req.Revision, ProductionPlanItemIDs: req.ProductionPlanItemIDs,
				From: req.From, To: req.To, CustomerID: req.CustomerID, Selected: selected, InputByKey: req.InputByKey,
			},
			RequestID: req.RequestID, Operator: support.ActorOf(c),
		})
		if err != nil {
			status := http.StatusBadRequest
			if strings.Contains(err.Error(), "版本已变化") {
				status = http.StatusConflict
			}
			return c.JSON(status, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, result)
	})
	e.PATCH("/api/production-plans/:id/draft", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid production_plan_id"})
		}
		var req productionPlanDraftRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
		}
		plan, err := productionSvc.SaveProductionPlanDraft(c.Request().Context(), productionapp.SaveProductionPlanDraftCommand{
			AckSupplyRecheck: req.AckSupplyRecheck,
			ID:               id, DraftToken: req.DraftToken, Items: req.Items, ComponentSources: req.ComponentSources,
			OperationSplits: req.OperationSplits, Operator: support.ActorOf(c),
		})
		if err != nil {
			if strings.Contains(err.Error(), "draft has changed") {
				return c.JSON(http.StatusConflict, ErrorResponse{Error: err.Error()})
			}
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, plan)
	})
	e.PATCH("/api/production-plans/:id/items/:item_id/target-warehouse", func(c echo.Context) error {
		planID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || planID <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid production_plan_id"})
		}
		itemID, err := strconv.ParseInt(c.Param("item_id"), 10, 64)
		if err != nil || itemID <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid production_plan_item_id"})
		}
		var req productionPlanItemTargetWarehouseRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
		}
		item, err := productionSvc.UpdateProductionPlanItemTargetWarehouse(c.Request().Context(), productionapp.UpdateProductionPlanItemTargetWarehouseCommand{
			ProductionPlanID: planID, ProductionPlanItemID: itemID,
			TargetWarehouse: req.TargetWarehouse, Operator: support.ActorOf(c),
		})
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, item)
	})
	e.PUT("/api/production-plans/:id/items/:item_id/component-sources", func(c echo.Context) error {
		planID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || planID <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid production_plan_id"})
		}
		itemID, err := strconv.ParseInt(c.Param("item_id"), 10, 64)
		if err != nil || itemID <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid production_plan_item_id"})
		}
		var req productionPlanItemComponentSourcesRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
		}
		rows, err := productionSvc.UpdateProductionPlanItemComponentSources(c.Request().Context(), productionapp.UpdateProductionPlanItemComponentSourcesCommand{
			ProductionPlanID: planID, ProductionPlanItemID: itemID, Sources: req.Sources, Operator: support.ActorOf(c),
		})
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"component_sources": rows})
	})
	e.GET("/api/production-plans/:id/operation-splits", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid production_plan_id"})
		}
		plan, err := productionSvc.GetProductionPlan(c.Request().Context(), id)
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"rows": plan.OperationSplits})
	})
	e.POST("/api/production-plans/:id/operation-splits/preview", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid production_plan_id"})
		}
		var req productionPlanOperationSplitsRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
		}
		preview, err := productionSvc.PreviewProductionPlanOperationSplits(c.Request().Context(), productionapp.PreviewProductionPlanOperationSplitsCommand{
			ID:    id,
			Items: req.Items,
		})
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, preview)
	})
	e.POST("/api/production-plans/:id/operation-splits", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid production_plan_id"})
		}
		var req productionPlanOperationSplitsRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
		}
		rows, err := productionSvc.SaveProductionPlanOperationSplits(c.Request().Context(), productionapp.SaveProductionPlanOperationSplitsCommand{
			ID:       id,
			Items:    req.Items,
			Operator: support.ActorOf(c),
		})
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"rows": rows})
	})
	e.POST("/api/production-plans/:id/submit", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid production_plan_id"})
		}
		var req productionPlanSubmitRequest
		if c.Request().Body != nil && c.Request().ContentLength != 0 {
			if err := c.Bind(&req); err != nil {
				return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
			}
		}
		res, err := productionSvc.SubmitProductionPlan(c.Request().Context(), productionapp.SubmitProductionPlanCommand{ID: id, Operator: support.ActorOf(c), DraftToken: req.DraftToken})
		if err != nil {
			status := http.StatusBadRequest
			if strings.Contains(err.Error(), "供应已变化") || strings.Contains(err.Error(), "草稿版本已变化") {
				status = http.StatusConflict
			}
			return c.JSON(status, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, res)
	})
	e.POST("/api/production-plans/:id/cancel", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid production_plan_id"})
		}
		var req productionPlanCancelRequest
		if c.Request().Body != nil && c.Request().ContentLength != 0 {
			if err := c.Bind(&req); err != nil {
				return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
			}
		}
		plan, err := productionSvc.CancelProductionPlan(c.Request().Context(), productionapp.CancelProductionPlanCommand{
			ID:       id,
			Operator: support.ActorOf(c),
			Note:     req.Note,
		})
		if err != nil {
			if strings.Contains(err.Error(), "not found") {
				return c.JSON(http.StatusNotFound, ErrorResponse{Error: err.Error()})
			}
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, plan)
	})
}
