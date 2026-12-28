package production

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	productionapp "orderapp/internal/application/production"
	stockapp "orderapp/internal/application/stock"
	support "orderapp/internal/interfaces/http/support"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
)

type jobCardActualsRequest struct {
	ComponentActuals           []productionapp.ComponentActual            `json:"component_actuals,omitempty"`
	ReturnUnused               bool                                       `json:"return_unused,omitempty"`
	SeenCustomerNoteRevisions  []int64                                    `json:"seen_customer_note_revisions"`
	RemainderMode              string                                     `json:"remainder_mode"`
	SelectedUnissuedRemainders []productionapp.PackagingUnissuedRemainder `json:"selected_unissued_remainders"`
	ActualRemainderG           *float64                                   `json:"actual_remainder_g"`
	RemainderWarehouse         string                                     `json:"remainder_warehouse"`
	WasteQty                   *float64                                   `json:"waste_qty"`
	RequestID                  string                                     `json:"request_id"`
	ExpectedVersion            string                                     `json:"expected_version"`
	InputUnit                  string                                     `json:"input_unit"`
	OutputUnit                 string                                     `json:"output_unit"`
	DifferenceReason           string                                     `json:"difference_reason"`
	FinishOperation            *bool                                      `json:"finish_operation"`
	Materials                  []productionapp.OperationMaterialUse       `json:"materials"`
	PlannedInputQty            float64                                    `json:"planned_input_qty"`
	ActualInputQty             float64                                    `json:"actual_input_qty"`
	ActualOutputQty            *float64                                   `json:"actual_output_qty"`
	ExecutionBatchID           int64                                      `json:"execution_batch_id"`
	ActualLossQty              float64                                    `json:"actual_loss_qty"`
	ActualMinutes              int                                        `json:"actual_minutes"`
	ActualMinutesExplicit      bool                                       `json:"actual_minutes_explicit"`
	LossReason                 string                                     `json:"loss_reason"`
	ExceptionReason            string                                     `json:"exception_reason"`
	MetricsJSON                json.RawMessage                            `json:"metrics_json"`
}

func derefJobCardOutput(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

type workOrderCompleteRequest struct {
	ExpectedReceiptVersion string `json:"expected_receipt_version"`
	CompletionMode         string `json:"completion_mode"`
	RequestID              string `json:"request_id"`
	FinishedUnits          int64  `json:"finished_units"`
	FinishedLooseG         int64  `json:"finished_loose_g"`
	FinishedQtyG           int64  `json:"finished_qty_g"`
	FinishedQtyUnits       int64  `json:"finished_qty_units"`
	ConsumedInputG         int64  `json:"consumed_input_g"`
	Warehouse              string `json:"warehouse"`
	Note                   string `json:"note"`
}

type workOrderIssueMaterialsRequest struct {
	Note  string                                `json:"note"`
	Items []productionapp.StockEntryItemCommand `json:"items"`
}

type workOrderCancelRequest struct {
	Note string `json:"note"`
}

type workOrderStockDocumentPreviewRequest struct {
	Action          string `json:"action"`
	StockDocumentID int64  `json:"stock_document_id"`
	DraftID         int64  `json:"draft_id"`
	MaterialID      int64  `json:"material_id"`
	JobCardID       int64  `json:"job_card_id"`
	RunningItemID   int64  `json:"running_item_id"`
	ReturnSource    string `json:"return_source"`
}

func registerWorkOrderAPI(e *echo.Echo, productionSvc *productionapp.Service, stockServices ...*stockapp.Service) {
	var stockSvc *stockapp.Service
	if len(stockServices) > 0 {
		stockSvc = stockServices[0]
	}
	e.GET("/produce/work-orders", func(c echo.Context) error {
		target := "/vue-shell?view=workOrders"
		if raw := c.QueryString(); raw != "" {
			target += "&" + raw
		}
		return c.Redirect(http.StatusFound, support.PrefixRelativeLocation(c, target))
	})
	e.GET("/produce/job-cards", func(c echo.Context) error {
		target := "/vue-shell?view=jobCards"
		if raw := c.QueryString(); raw != "" {
			target += "&" + raw
		}
		return c.Redirect(http.StatusFound, support.PrefixRelativeLocation(c, target))
	})
	e.GET("/produce/costs", func(c echo.Context) error {
		return c.Redirect(http.StatusFound, support.PrefixRelativeLocation(c, "/vue-shell?view=productionCosts"))
	})
	e.GET("/api/produce/work-orders", func(c echo.Context) error {
		customerID, ok := support.OptionalCustomerID(c)
		if !ok {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "客户编号无效，请重新选择客户"})
		}
		rows, err := productionSvc.ListWorkOrders(c.Request().Context(), productionapp.WorkOrderQuery{
			CustomerID:       customerID,
			ProductionPlanID: parseInt64(c.QueryParam("production_plan_id")),
			Status:           strings.TrimSpace(c.QueryParam("status")),
			Limit:            support.IntParam(c, "limit", 200),
		})
		if err != nil {
			return c.JSON(http.StatusInternalServerError, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"rows": rows})
	})
	e.POST("/api/produce/job-cards/:id/correct-output", func(c echo.Context) error {
		if support.CurrentEmployeeID(c) <= 0 {
			return c.JSON(http.StatusForbidden, ErrorResponse{Error: "请先绑定员工后更正报工"})
		}
		var req struct {
			productionapp.CorrectJobCardOutputCommand
			ActualOutputQty *float64 `json:"actual_output_qty"`
		}
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 || c.Bind(&req) != nil || req.ActualOutputQty == nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid correction"})
		}
		cmd := req.CorrectJobCardOutputCommand
		cmd.ActualOutputQty = *req.ActualOutputQty
		cmd.ID = id
		cmd.Operator = support.ActorOf(c)
		result, err := productionSvc.CorrectJobCardOutput(c.Request().Context(), cmd)
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, result)
	})
	e.GET("/api/produce/finished-receipts", func(c echo.Context) error {
		rows, err := productionSvc.ListFinishedReceiptTasks(c.Request().Context(), c.QueryParam("status"))
		if err != nil {
			return c.JSON(http.StatusInternalServerError, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"rows": rows})
	})

	e.GET("/api/production/work-orders/:id/conversion-preview", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(400, ErrorResponse{Error: "invalid work order"})
		}
		p, err := productionSvc.PreviewOperationConversion(c.Request().Context(), id)
		if err != nil {
			return c.JSON(400, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(200, p)
	})
	e.POST("/api/production/operation-conversion", func(c echo.Context) error {
		if support.CurrentEmployeeID(c) <= 0 {
			return c.JSON(403, ErrorResponse{Error: "请先绑定员工"})
		}
		var cmd productionapp.OperationConversionCommand
		if c.Bind(&cmd) != nil {
			return c.JSON(400, ErrorResponse{Error: "invalid request"})
		}
		cmd.Operator = support.ActorOf(c)
		cmd.EmployeeID = support.CurrentEmployeeID(c)
		rows, err := productionSvc.SubmitOperationConversion(c.Request().Context(), cmd)
		if err != nil {
			return c.JSON(400, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(200, map[string]any{"rows": rows})
	})
	e.GET("/api/production/records", func(c echo.Context) error {
		workID, _ := strconv.ParseInt(c.QueryParam("work_order_id"), 10, 64)
		rows, err := productionSvc.ListOperationRecords(c.Request().Context(), workID)
		if err != nil {
			return c.JSON(400, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(200, map[string]any{"rows": rows})
	})
	e.POST("/api/production/legacy-review/preview", func(c echo.Context) error {
		var req struct {
			IDs []int64 `json:"work_order_ids"`
		}
		if c.Bind(&req) != nil {
			return c.JSON(400, ErrorResponse{Error: "invalid request"})
		}
		rows, err := productionSvc.PreviewLegacyReview(c.Request().Context(), req.IDs)
		if err != nil {
			return c.JSON(400, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(200, map[string]any{"rows": rows})
	})
	e.POST("/api/production/legacy-review/submit", func(c echo.Context) error {
		if support.CurrentEmployeeID(c) <= 0 {
			return c.JSON(403, ErrorResponse{Error: "请先绑定员工"})
		}
		var req struct {
			Items []productionapp.LegacyReviewItem `json:"items"`
		}
		if c.Bind(&req) != nil {
			return c.JSON(400, ErrorResponse{Error: "invalid request"})
		}
		for i := range req.Items {
			req.Items[i].Operator = support.ActorOf(c)
			req.Items[i].EmployeeID = support.CurrentEmployeeID(c)
		}
		rows, err := productionSvc.SubmitLegacyReview(c.Request().Context(), req.Items)
		if err != nil {
			return c.JSON(400, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(200, map[string]any{"rows": rows})
	})
	e.GET("/api/production/process-balances", func(c echo.Context) error {
		rows, err := productionSvc.ListOperationBalances(c.Request().Context())
		if err != nil {
			return c.JSON(400, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(200, map[string]any{"rows": rows})
	})
	workOrderID := func(c echo.Context) (int64, error) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return 0, fmt.Errorf("invalid work_order_id")
		}
		return id, nil
	}
	getWorkOrderDetail := func(c echo.Context) error {
		id, err := workOrderID(c)
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		customerID, ok := support.OptionalCustomerID(c)
		if !ok {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "客户编号无效，请重新选择客户"})
		}
		detail, err := productionSvc.GetWorkOrderDetailForCustomer(c.Request().Context(), id, customerID)
		if err != nil {
			return c.JSON(http.StatusNotFound, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, detail)
	}
	startWorkOrder := func(c echo.Context) error {
		id, err := workOrderID(c)
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		res, err := productionSvc.StartWorkOrder(c.Request().Context(), productionapp.WorkOrderStartCommand{ID: id, Operator: support.ActorOf(c)})
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"ok": true, "batch_id": res.BatchID, "running_item_id": res.RunningItemID, "work_order": res.WorkOrder})
	}
	issueMaterials := func(c echo.Context) error {
		id, err := workOrderID(c)
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		var req workOrderIssueMaterialsRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
		}
		if stockSvc != nil {
			items := make([]stockapp.StockDocumentItemCommand, 0, len(req.Items))
			for _, item := range req.Items {
				items = append(items, stockapp.StockDocumentItemCommand{
					MaterialID: item.MaterialID, ProductID: item.ProductID, ItemType: item.ItemType, ItemName: item.ItemName,
					OwnerCustomerID: item.OwnerCustomerID,
					SpecG:           item.SpecG, FromWarehouse: item.FromWarehouse, ToWarehouse: item.ToWarehouse,
					QtyG: item.QtyG, QtyUnits: item.QtyUnits, BatchCode: item.BatchCode, UnitCost: item.UnitCost,
				})
			}
			detail, err := stockSvc.CreateAndSubmitStockDocument(c.Request().Context(), stockapp.StockDocumentCommand{
				Purpose: stockapp.PurposeMaterialTransferForManufacture, WorkOrderID: id,
				SourceType: "work_order", SourceID: id, ReturnSource: "work_order",
				Operator: support.ActorOf(c), Note: req.Note, Items: items,
			})
			if err != nil {
				return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
			}
			return c.JSON(http.StatusOK, detail)
		}
		detail, err := productionSvc.IssueWorkOrderMaterials(c.Request().Context(), productionapp.WorkOrderIssueMaterialsCommand{
			ID: id, Operator: support.ActorOf(c), Note: req.Note, Items: req.Items,
		})
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, detail)
	}
	completeWorkOrder := func(c echo.Context) error {
		id, err := workOrderID(c)
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		var req workOrderCompleteRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
		}
		res, err := productionSvc.CompleteWorkOrder(c.Request().Context(), productionapp.WorkOrderCompleteCommand{
			ID:               id,
			FinishedUnits:    req.FinishedUnits,
			FinishedLooseG:   req.FinishedLooseG,
			FinishedQtyG:     req.FinishedQtyG,
			FinishedQtyUnits: req.FinishedQtyUnits,
			ConsumedInputG:   req.ConsumedInputG,
			CompletionMode:   req.CompletionMode, RequestID: req.RequestID, ExpectedReceiptVersion: req.ExpectedReceiptVersion,
			Warehouse: req.Warehouse,
			Operator:  support.ActorOf(c),
			Note:      req.Note,
		})
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"ok": true, "work_order": res.WorkOrder, "stock_entries": res.StockEntries, "cost": res.Cost})
	}
	cancelWorkOrder := func(c echo.Context) error {
		id, err := workOrderID(c)
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		var req workOrderCancelRequest
		if c.Request().Body != nil && c.Request().ContentLength != 0 {
			if err := c.Bind(&req); err != nil {
				return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
			}
		}
		row, err := productionSvc.CancelWorkOrder(c.Request().Context(), productionapp.WorkOrderCancelCommand{ID: id, Operator: support.ActorOf(c), Note: req.Note})
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"ok": true, "work_order": row})
	}
	previewStockDocument := func(c echo.Context) error {
		id, err := workOrderID(c)
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		var req workOrderStockDocumentPreviewRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
		}
		stockDocumentID := req.StockDocumentID
		if stockDocumentID <= 0 {
			stockDocumentID = req.DraftID
		}
		preview, err := productionSvc.PreviewWorkOrderStockDocument(c.Request().Context(), productionapp.StockDocumentPreviewCommand{
			ID: id, Action: req.Action, StockDocumentID: stockDocumentID, MaterialID: req.MaterialID, JobCardID: req.JobCardID,
			RunningItemID: req.RunningItemID, ReturnSource: req.ReturnSource, Operator: support.ActorOf(c),
		})
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, preview)
	}
	e.POST("/api/produce/work-orders/:id/reconcile-processing-output", func(c echo.Context) error {
		if support.CurrentEmployeeID(c) <= 0 {
			return c.JSON(http.StatusForbidden, ErrorResponse{Error: "请先绑定员工后核对代发预约"})
		}
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "工单编号无效"})
		}
		result, err := productionSvc.ReconcileProcessingOutput(c.Request().Context(), id, support.ActorOf(c))
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, result)
	})
	e.GET("/api/produce/work-orders/:id", getWorkOrderDetail)
	e.POST("/api/work-orders/:id/start", startWorkOrder)
	e.POST("/api/produce/work-orders/:id/start", startWorkOrder)
	e.POST("/api/produce/work-orders/:id/issue-materials", issueMaterials)
	e.POST("/api/work-orders/:id/complete", completeWorkOrder)
	e.POST("/api/produce/work-orders/:id/complete", completeWorkOrder)
	e.POST("/api/produce/work-orders/:id/receive-completed-output", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid work_order_id"})
		}
		if support.CurrentEmployeeID(c) <= 0 {
			return c.JSON(http.StatusForbidden, ErrorResponse{Error: "请先绑定员工"})
		}
		var req productionapp.RecordedOutputReceiptCommand
		if err = c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
		}
		req.WorkOrderID = id
		req.Operator = support.ActorOf(c)
		req.EmployeeID = support.CurrentEmployeeID(c)
		result, err := productionSvc.ReceiveCompletedOutput(c.Request().Context(), req)
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, result)
	})
	e.POST("/api/produce/work-orders/:id/cancel", cancelWorkOrder)
	e.POST("/api/produce/work-orders/:id/confirm-roast-shortfall", func(c echo.Context) error {
		id, err := workOrderID(c)
		var cmd productionapp.ConfirmRoastShortfallCommand
		if err != nil || c.Bind(&cmd) != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "请核对工单与生产量"})
		}
		cmd.ID = id
		cmd.Operator = support.ActorOf(c)
		if err = productionSvc.ConfirmRoastShortfall(c.Request().Context(), cmd); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"ok": true})
	})
	e.POST("/api/produce/work-orders/:id/stock-document-preview", previewStockDocument)
	e.POST("/api/work-orders/:id/operation-splits", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid work_order_id"})
		}
		var req productionPlanOperationSplitsRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
		}
		res, err := productionSvc.SaveWorkOrderOperationSplits(c.Request().Context(), productionapp.SaveWorkOrderOperationSplitsCommand{
			ID:       id,
			Items:    req.Items,
			Operator: support.ActorOf(c),
		})
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"ok": true, "work_order": res.WorkOrder, "job_cards": res.JobCards})
	})
	e.GET("/api/produce/job-cards", func(c echo.Context) error {
		customerID, ok := support.OptionalCustomerID(c)
		if !ok {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "客户编号无效，请重新选择客户"})
		}
		rows, err := productionSvc.ListJobCards(c.Request().Context(), productionapp.JobCardQuery{
			CustomerID: customerID,
			Status:     strings.TrimSpace(c.QueryParam("status")),
			Limit:      support.IntParam(c, "limit", 200),
		})
		if err != nil {
			return c.JSON(http.StatusInternalServerError, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"rows": rows})
	})
	updateJobCard := func(c echo.Context, returnRow bool) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid job_card_id"})
		}
		var req jobCardActualsRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
		}
		metricsJSON, ok := normalizeJobCardMetricsJSON(req.MetricsJSON)
		if !ok {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid metrics_json"})
		}
		err = productionSvc.UpdateJobCardActuals(c.Request().Context(), productionapp.JobCardActualsCommand{
			ID:              id,
			PlannedInputQty: req.PlannedInputQty,
			ActualInputQty:  req.ActualInputQty,
			ActualOutputQty: derefJobCardOutput(req.ActualOutputQty),
			ActualMinutes:   req.ActualMinutes,
			ExceptionReason: req.ExceptionReason,
			MetricsJSON:     metricsJSON,
			Actor:           support.ActorOf(c),
		})
		if err != nil {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		}
		if returnRow {
			rows, err := productionSvc.ListJobCards(c.Request().Context(), productionapp.JobCardQuery{Limit: 500})
			if err != nil {
				return c.JSON(http.StatusInternalServerError, ErrorResponse{Error: err.Error()})
			}
			for _, row := range rows {
				if row.ID == id {
					return c.JSON(http.StatusOK, row)
				}
			}
			return c.JSON(http.StatusNotFound, ErrorResponse{Error: "job card not found"})
		}
		return c.JSON(http.StatusOK, map[string]any{"ok": true})
	}
	runJobCardAction := func(c echo.Context, action string) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid job_card_id"})
		}
		var req jobCardActualsRequest
		if c.Request().Body != nil && c.Request().ContentLength != 0 {
			if err := c.Bind(&req); err != nil {
				return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request"})
			}
		}
		metricsJSON, ok := normalizeJobCardMetricsJSON(req.MetricsJSON)
		if !ok {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid metrics_json"})
		}
		cmd := productionapp.JobCardActionCommand{
			SelectedUnissuedRemainders: req.SelectedUnissuedRemainders,
			ActualRemainderG:           req.ActualRemainderG,
			RemainderMode:              req.RemainderMode,
			ComponentActuals:           req.ComponentActuals,
			ReturnUnused:               req.ReturnUnused,
			RemainderWarehouse:         strings.TrimSpace(req.RemainderWarehouse),
			WasteQty:                   req.WasteQty,
			SeenCustomerNoteRevisions:  req.SeenCustomerNoteRevisions, RequestID: req.RequestID, ExpectedVersion: req.ExpectedVersion, InputUnit: req.InputUnit, OutputUnit: req.OutputUnit, DifferenceReason: req.DifferenceReason, FinishOperation: req.FinishOperation, Materials: req.Materials,
			ExecutionBatchID: req.ExecutionBatchID, ActualOutputPresent: req.ActualOutputQty != nil, ActualMinutesExplicit: req.ActualMinutesExplicit,
			ID:              id,
			EmployeeID:      support.CurrentEmployeeID(c),
			Operator:        support.ActorOf(c),
			ActualInputQty:  req.ActualInputQty,
			ActualOutputQty: derefJobCardOutput(req.ActualOutputQty),
			ActualLossQty:   req.ActualLossQty,
			ActualMinutes:   req.ActualMinutes,
			LossReason:      req.LossReason,
			ExceptionReason: req.ExceptionReason,
			MetricsJSON:     metricsJSON,
		}
		var res productionapp.JobCardActionResult
		switch action {
		case "start":
			res, err = productionSvc.StartJobCard(c.Request().Context(), cmd)
		case "pause":
			res, err = productionSvc.PauseJobCard(c.Request().Context(), cmd)
		case "resume":
			res, err = productionSvc.ResumeJobCard(c.Request().Context(), cmd)
		case "complete":
			res, err = productionSvc.CompleteJobCard(c.Request().Context(), cmd)
		case "progress":
			preview, saveErr := productionSvc.SaveOperationProgress(c.Request().Context(), cmd)
			if saveErr != nil {
				return c.JSON(400, ErrorResponse{Error: saveErr.Error()})
			}
			return c.JSON(200, preview)
		default:
			err = fmt.Errorf("invalid job card action")
		}
		if err != nil {
			failureCode := fmt.Sprintf("JC-%s-%d-%d", strings.ToUpper(action), id, time.Now().UnixMilli())
			log.Printf("production job card action failed code=%s action=%s job_card_id=%d actor=%s err=%v", failureCode, action, id, cmd.Operator, err)
			var rejected *productionapp.OperationStartNotCommittedError
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error(), Code: failureCode, NotCommitted: action == "start" && errors.As(err, &rejected)})
		}
		return c.JSON(http.StatusOK, map[string]any{"ok": true, "job_card": res.JobCard, "work_order": res.WorkOrder, "completion": res.Completion})
	}
	e.POST("/api/produce/job-cards/:id/actuals", func(c echo.Context) error {
		return updateJobCard(c, false)
	})
	e.POST("/api/produce/job-cards/:id/metrics", func(c echo.Context) error {
		return updateJobCard(c, true)
	})
	e.POST("/api/production/workstation/start/preview", func(c echo.Context) error {
		var req struct {
			IDs []int64 `json:"job_card_ids"`
		}
		if c.Bind(&req) != nil {
			return c.JSON(400, ErrorResponse{Error: "invalid request"})
		}
		result, err := productionSvc.PreviewOperationStartGroup(c.Request().Context(), req.IDs)
		if err != nil {
			return c.JSON(400, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(200, result)
	})
	e.POST("/api/production/workstation/start/submit", func(c echo.Context) error {
		var req productionapp.OperationStartGroupCommand
		if c.Bind(&req) != nil {
			return c.JSON(400, ErrorResponse{Error: "invalid request"})
		}
		req.Operator = support.ActorOf(c)
		req.EmployeeID = support.CurrentEmployeeID(c)
		result, err := productionSvc.StartOperationGroup(c.Request().Context(), req)
		if err != nil {
			return c.JSON(400, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(200, result)
	})
	for _, route := range []string{"material-adjustments", "start-reversal"} {
		route := route
		e.POST("/api/job-cards/:id/"+route, func(c echo.Context) error {
			id, err := strconv.ParseInt(c.Param("id"), 10, 64)
			if err != nil || id <= 0 {
				return c.JSON(400, ErrorResponse{Error: "invalid job card"})
			}
			var req productionapp.OperationAdjustmentCommand
			if c.Bind(&req) != nil {
				return c.JSON(400, ErrorResponse{Error: "invalid request"})
			}
			req.ID = id
			req.Operator = support.ActorOf(c)
			req.EmployeeID = support.CurrentEmployeeID(c)
			if route == "start-reversal" {
				req.Kind = "start_reversal"
			}
			result, err := productionSvc.AdjustOperationMaterials(c.Request().Context(), req)
			if err != nil {
				return c.JSON(400, ErrorResponse{Error: err.Error()})
			}
			return c.JSON(200, result)
		})
	}
	e.GET("/api/job-cards/:id/execution-batches", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(400, ErrorResponse{Error: "invalid job card"})
		}
		result, err := productionSvc.ListExecutionBatches(c.Request().Context(), id)
		if err != nil {
			return c.JSON(400, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(200, result)
	})
	e.POST("/api/job-cards/:id/execution-batches", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(400, ErrorResponse{Error: "invalid job card"})
		}
		if err = support.RequireEmployeeBound(c); err != nil {
			return c.JSON(400, ErrorResponse{Error: err.Error()})
		}
		var req productionapp.ExecutionBatchInitCommand
		if c.Bind(&req) != nil {
			return c.JSON(400, ErrorResponse{Error: "invalid request"})
		}
		req.ID = id
		req.Operator = support.ActorOf(c)
		req.EmployeeID = support.CurrentEmployeeID(c)
		result, err := productionSvc.InitializeExecutionBatches(c.Request().Context(), req)
		if err != nil {
			return c.JSON(400, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(200, result)
	})
	e.POST("/api/job-cards/:id/execution-batches/complete-all", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(400, ErrorResponse{Error: "invalid job card"})
		}
		if err = support.RequireEmployeeBound(c); err != nil {
			return c.JSON(400, ErrorResponse{Error: err.Error()})
		}
		var cmd productionapp.ExecutionBatchCompleteAllCommand
		if c.Bind(&cmd) != nil {
			return c.JSON(400, ErrorResponse{Error: "invalid request"})
		}
		cmd.ID = id
		cmd.EmployeeID = support.CurrentEmployeeID(c)
		cmd.Operator = support.ActorOf(c)
		result, err := productionSvc.CompleteExecutionBatches(c.Request().Context(), cmd)
		if err != nil {
			return c.JSON(400, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(200, result)
	})
	e.GET("/api/job-cards/:id/start-preview", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(400, ErrorResponse{Error: "invalid job card"})
		}
		p, err := productionSvc.PreviewOperationStart(c.Request().Context(), id)
		if err != nil {
			return c.JSON(400, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(200, p)
	})
	e.POST("/api/job-cards/:id/start", func(c echo.Context) error {
		return runJobCardAction(c, "start")
	})
	e.POST("/api/job-cards/:id/pause", func(c echo.Context) error {
		return runJobCardAction(c, "pause")
	})
	e.POST("/api/job-cards/:id/resume", func(c echo.Context) error {
		return runJobCardAction(c, "resume")
	})
	e.POST("/api/job-cards/:id/complete", func(c echo.Context) error {
		return runJobCardAction(c, "complete")
	})
	e.POST("/api/job-cards/:id/progress", func(c echo.Context) error { return runJobCardAction(c, "progress") })
	e.GET("/api/job-cards/:id/completion-preview", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(400, ErrorResponse{Error: "invalid job card"})
		}
		result, err := productionSvc.PreviewOperationCompletion(c.Request().Context(), id)
		if err != nil {
			return c.JSON(400, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(200, result)
	})
	e.GET("/api/production-bom-versions/:id/material-sources", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(400, ErrorResponse{Error: "invalid BOM version"})
		}
		variant, _ := strconv.ParseInt(c.QueryParam("variant_id"), 10, 64)
		result, err := productionSvc.GetOperationMaterialConfig(c.Request().Context(), id, variant)
		if err != nil {
			return c.JSON(400, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(200, result)
	})
	e.PUT("/api/production-bom-versions/:id/material-sources", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(400, ErrorResponse{Error: "invalid BOM version"})
		}
		var cmd productionapp.SaveOperationMaterialConfig
		if err = c.Bind(&cmd); err != nil {
			return c.JSON(400, ErrorResponse{Error: "invalid request"})
		}
		cmd.VersionID = id
		cmd.Actor = support.ActorOf(c)
		result, err := productionSvc.SaveMaterialSources(c.Request().Context(), cmd)
		if err != nil {
			return c.JSON(400, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(200, result)
	})
	e.GET("/api/production-bom-versions/:id/operation-materials", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(400, ErrorResponse{Error: "invalid BOM version"})
		}
		variant, _ := strconv.ParseInt(c.QueryParam("variant_id"), 10, 64)
		result, err := productionSvc.GetOperationMaterialConfig(c.Request().Context(), id, variant)
		if err != nil {
			return c.JSON(400, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(200, result)
	})
	e.PUT("/api/production-bom-versions/:id/operation-materials", func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return c.JSON(400, ErrorResponse{Error: "invalid BOM version"})
		}
		var cmd productionapp.SaveOperationMaterialConfig
		if err = c.Bind(&cmd); err != nil {
			return c.JSON(400, ErrorResponse{Error: "invalid request"})
		}
		cmd.VersionID = id
		cmd.Actor = support.ActorOf(c)
		result, err := productionSvc.SaveOperationMaterialConfig(c.Request().Context(), cmd)
		if err != nil {
			return c.JSON(400, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(200, result)
	})
	e.GET("/api/produce/costs", func(c echo.Context) error {
		customerID, ok := support.OptionalCustomerID(c)
		if !ok {
			return c.JSON(http.StatusBadRequest, ErrorResponse{Error: "客户编号无效，请重新选择客户"})
		}
		rows, err := productionSvc.ListBatchCosts(c.Request().Context(), productionapp.BatchCostQuery{CustomerID: customerID, Limit: support.IntParam(c, "limit", 200)})
		if err != nil {
			return c.JSON(http.StatusInternalServerError, ErrorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"rows": rows})
	})
}

func normalizeJobCardMetricsJSON(raw json.RawMessage) (string, bool) {
	metricsJSON := strings.TrimSpace(string(raw))
	if metricsJSON == "" || metricsJSON == "null" {
		return "{}", true
	}
	var nested string
	if err := json.Unmarshal(raw, &nested); err == nil {
		metricsJSON = strings.TrimSpace(nested)
		if metricsJSON == "" {
			metricsJSON = "{}"
		}
	}
	if !json.Valid([]byte(metricsJSON)) {
		return "", false
	}
	return metricsJSON, true
}
