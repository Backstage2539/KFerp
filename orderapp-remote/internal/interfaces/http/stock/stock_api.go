package stock

import (
	"net/http"
	"net/url"
	stockapp "orderapp/internal/application/stock"
	support "orderapp/internal/interfaces/http/support"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"
)

type errorResponse struct {
	Error string `json:"error"`
}

func registerStockPages(e *echo.Echo) {
	for _, route := range []struct {
		path string
		view string
	}{
		{"/stock/ledger", "stockLedger"},
		{"/stock/batches", "stockBatches"},
		{"/stock/wip", "stockOperations&tab=stockEntries&action=issue"},
		{"/stock/material-receipts", "purchase"},
		{"/stock/material-batches", "materialBatches"},
		{"/stock/adjustments", "stockOperations&tab=adjustments"},
		{"/stock/outbound-logs", "stockOutboundLogs"},
	} {
		path, view := route.path, route.view
		e.GET(path, func(c echo.Context) error {
			target := "/vue-shell?view=" + view
			if raw := c.QueryString(); raw != "" {
				target += "&" + raw
			}
			return c.Redirect(http.StatusFound, support.PrefixRelativeLocation(c, target))
		})
	}
}

func registerStockAPI(e *echo.Echo, stockSvc *stockapp.Service) {
	registerVirtualWarehouseAPI(e, stockSvc)
	e.POST("/api/stock/customer-material-receipts", func(c echo.Context) error {
		if err := support.RequireEmployeeBound(c); err != nil {
			return c.JSON(http.StatusForbidden, errorResponse{Error: "仅限有库存权限的员工收货"})
		}
		var input stockapp.CustomerMaterialReceipt
		if err := c.Bind(&input); err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: "来料入库参数无效"})
		}
		receipt, err := stockSvc.ReceiveCustomerMaterial(c.Request().Context(), input, support.ActorOf(c))
		if err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, receipt)
	})
	e.GET("/api/stock/ledger", func(c echo.Context) error {
		customerID, ok := support.OptionalCustomerID(c)
		if !ok {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: "客户编号无效"})
		}
		limit := stockLimit(c)
		offset := stockOffsetForLimit(c, limit)
		result, err := stockSvc.ListLedger(c.Request().Context(), stockapp.LedgerQuery{
			CustomerID:    customerID,
			Q:             strings.TrimSpace(c.QueryParam("q")),
			ItemType:      strings.TrimSpace(c.QueryParam("item_type")),
			Warehouse:     strings.TrimSpace(c.QueryParam("warehouse")),
			SourceDocType: strings.TrimSpace(c.QueryParam("source_doc_type")),
			SourceBatch:   strings.TrimSpace(c.QueryParam("source_batch")),
			From:          strings.TrimSpace(c.QueryParam("from")),
			To:            strings.TrimSpace(c.QueryParam("to")),
			Limit:         limit,
			Offset:        offset,
		})
		if err != nil {
			return c.JSON(http.StatusInternalServerError, errorResponse{Error: err.Error()})
		}
		result.Page, result.TotalPages, result.HasNext = stockPaginationValues(result.Total, limit, offset)
		result.Limit = limit
		result.Offset = offset
		return c.JSON(http.StatusOK, result)
	})

	e.GET("/api/stock/batches", func(c echo.Context) error {
		customerID, ok := support.OptionalCustomerID(c)
		if !ok {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: "客户编号无效"})
		}
		limit := stockLimit(c)
		offset := stockOffsetForLimit(c, limit)
		result, err := stockSvc.ListBatches(c.Request().Context(), stockapp.BatchQuery{
			CustomerID: customerID,
			Q:          strings.TrimSpace(c.QueryParam("q")),
			ItemType:   strings.TrimSpace(c.QueryParam("item_type")),
			Limit:      limit,
			Offset:     offset,
		})
		if err != nil {
			return c.JSON(http.StatusInternalServerError, errorResponse{Error: err.Error()})
		}
		result.Page, result.TotalPages, result.HasNext = stockPaginationValues(result.Total, limit, offset)
		result.Limit = limit
		result.Offset = offset
		return c.JSON(http.StatusOK, result)
	})

	e.GET("/api/stock/material-batches", func(c echo.Context) error {
		customerID, ok := support.OptionalCustomerID(c)
		if !ok {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: "客户编号无效"})
		}
		limit := stockLimit(c)
		offset := stockOffsetForLimit(c, limit)
		result, err := stockSvc.ListMaterialBatches(c.Request().Context(), stockapp.MaterialBatchQuery{
			CustomerID: customerID,
			Q:          strings.TrimSpace(c.QueryParam("q")),
			MaterialID: int64(support.IntParam(c, "material_id", 0)),
			ActiveOnly: strings.TrimSpace(c.QueryParam("active_only")) == "1",
			Limit:      limit,
			Offset:     offset,
		})
		if err != nil {
			return c.JSON(http.StatusInternalServerError, errorResponse{Error: err.Error()})
		}
		result.Page, result.TotalPages, result.HasNext = stockPaginationValues(result.Total, limit, offset)
		result.Limit = limit
		result.Offset = offset
		return c.JSON(http.StatusOK, result)
	})

	e.GET("/api/stock/warehouses", func(c echo.Context) error {
		rows, err := stockSvc.ListWarehouses(c.Request().Context(), stockapp.WarehouseListQuery{
			CustomerID: int64(support.IntParam(c, "customer_id", 0)),
		})
		if err != nil {
			return c.JSON(http.StatusInternalServerError, errorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"rows": rows})
	})

	e.GET("/api/stock/adjustment-options", func(c echo.Context) error {
		rows, err := stockSvc.ListAdjustmentOptions(c.Request().Context(), stockapp.AdjustmentOptionsQuery{
			ItemType: c.QueryParam("item_type"), Warehouse: c.QueryParam("warehouse"),
		})
		if err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"rows": rows})
	})

	e.GET("/api/stock/material-balances", func(c echo.Context) error {
		ids := make([]int64, 0)
		for _, raw := range strings.Split(c.QueryParam("material_ids"), ",") {
			id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
			if err == nil && id > 0 {
				ids = append(ids, id)
			}
		}
		rows, err := stockSvc.ListMaterialBalances(c.Request().Context(), stockapp.MaterialBalanceQuery{
			Warehouse: strings.TrimSpace(c.QueryParam("warehouse")), MaterialIDs: ids,
		})
		if err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"rows": rows})
	})

	e.PUT("/api/stock/warehouses/:code/customer", func(c echo.Context) error {
		var req struct {
			CustomerID int64 `json:"customer_id"`
		}
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: "invalid request"})
		}
		row, err := stockSvc.BindWarehouseCustomer(c.Request().Context(), stockapp.BindWarehouseCustomerCommand{
			WarehouseCode: strings.TrimSpace(c.Param("code")),
			CustomerID:    req.CustomerID,
			Actor:         support.ActorOf(c),
		})
		if err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, row)
	})

	e.POST("/api/stock/customer-warehouses", func(c echo.Context) error {
		var req struct {
			CustomerID int64  `json:"customer_id"`
			Kind       string `json:"kind"`
		}
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: "invalid request"})
		}
		row, err := stockSvc.EnsureCustomerWarehouse(c.Request().Context(), stockapp.EnsureCustomerWarehouseCommand{
			CustomerID: req.CustomerID, Kind: req.Kind, Actor: support.ActorOf(c),
		})
		if err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, row)
	})

	e.GET("/api/stock/material-batch-locations", func(c echo.Context) error {
		limit := stockLimit(c)
		offset := stockOffsetForLimit(c, limit)
		result, err := stockSvc.ListMaterialBatchLocations(c.Request().Context(), stockapp.MaterialBatchLocationQuery{
			Q:          strings.TrimSpace(c.QueryParam("q")),
			MaterialID: int64(support.IntParam(c, "material_id", 0)),
			Warehouse:  strings.TrimSpace(c.QueryParam("warehouse")),
			ActiveOnly: strings.TrimSpace(c.QueryParam("active_only")) == "1",
			Limit:      limit,
			Offset:     offset,
		})
		if err != nil {
			return c.JSON(http.StatusInternalServerError, errorResponse{Error: err.Error()})
		}
		result.Page, result.TotalPages, result.HasNext = stockPaginationValues(result.Total, limit, offset)
		result.Limit = limit
		result.Offset = offset
		return c.JSON(http.StatusOK, result)
	})
	e.POST("/api/stock/material-batch-locations/repair-preview", func(c echo.Context) error {
		var req struct {
			MaterialBatchID int64 `json:"material_batch_id"`
		}
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: "请选择物料批次"})
		}
		result, err := stockSvc.PreviewMaterialBatchLocationRepair(c.Request().Context(), req.MaterialBatchID)
		if err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, result)
	})
	e.POST("/api/stock/material-batch-locations/repair", func(c echo.Context) error {
		var req stockapp.MaterialBatchLocationRepairCommand
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: "库位修复参数无效"})
		}
		req.Actor = support.ActorOf(c)
		result, err := stockSvc.RepairMaterialBatchLocations(c.Request().Context(), req)
		if err != nil {
			status := http.StatusBadRequest
			if strings.Contains(err.Error(), "已变化，请刷新") {
				status = http.StatusConflict
			}
			return c.JSON(status, errorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, result)
	})

	e.GET("/api/stock/warehouse-inventory", func(c echo.Context) error {
		customerID, ok := support.OptionalCustomerID(c)
		if !ok {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: "客户编号无效"})
		}
		limit := stockLimit(c)
		offset := stockOffsetForLimit(c, limit)
		result, err := stockSvc.ListWarehouseInventory(c.Request().Context(), stockapp.WarehouseInventoryQuery{
			Q:           strings.TrimSpace(c.QueryParam("q")),
			Warehouse:   strings.TrimSpace(c.QueryParam("warehouse")),
			ItemType:    strings.TrimSpace(c.QueryParam("item_type")),
			CustomerID:  customerID,
			GroupID:     int64(support.IntParam(c, "group_id", 0)),
			GroupItemID: int64(support.IntParam(c, "group_item_id", 0)),
			Limit:       limit,
			Offset:      offset,
		})
		if err != nil {
			return c.JSON(http.StatusInternalServerError, errorResponse{Error: err.Error()})
		}
		result.Page, result.TotalPages, result.HasNext = stockPaginationValues(result.Total, limit, offset)
		result.Limit = limit
		result.Offset = offset
		return c.JSON(http.StatusOK, result)
	})

	e.GET("/api/stock/transfer-options", func(c echo.Context) error {
		limit := stockLimit(c)
		result, err := stockSvc.ListTransferOptions(c.Request().Context(), stockapp.TransferOptionsQuery{
			ToWarehouse: strings.TrimSpace(c.QueryParam("to_warehouse")),
			Warehouse:   c.QueryParam("warehouse"), ItemType: c.QueryParam("item_type"), Q: c.QueryParam("q"),
			ItemID: int64(support.IntParam(c, "item_id", 0)), BomSpecID: int64(support.IntParam(c, "bom_spec_id", 0)),
			SpecG: int64(support.IntParam(c, "spec_g", 0)), Limit: limit, Offset: stockOffsetForLimit(c, limit),
		})
		if err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, result)
	})

	e.GET("/api/stock/outbound-logs", func(c echo.Context) error {
		customerID, ok := support.OptionalCustomerID(c)
		if !ok {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: "客户编号无效"})
		}
		limit := stockLimit(c)
		offset := stockOffsetForLimit(c, limit)
		result, err := stockSvc.ListOutboundLogs(c.Request().Context(), stockapp.OutboundLogQuery{
			CustomerID: customerID,
			Q:          strings.TrimSpace(c.QueryParam("q")),
			From:       strings.TrimSpace(c.QueryParam("from")),
			To:         strings.TrimSpace(c.QueryParam("to")),
			Limit:      limit,
			Offset:     offset,
		})
		if err != nil {
			return c.JSON(http.StatusInternalServerError, errorResponse{Error: err.Error()})
		}
		page, totalPages, hasNext := stockPaginationValues(result.Total, limit, offset)
		result.Page = page
		result.Limit = limit
		result.Offset = offset
		result.TotalPages = totalPages
		result.HasNext = hasNext
		return c.JSON(http.StatusOK, result)
	})

	e.GET("/api/stock/trace", func(c echo.Context) error {
		result, err := stockSvc.GetStockTrace(c.Request().Context(), stockapp.StockTraceQuery{
			BatchCode: strings.TrimSpace(c.QueryParam("batch")),
		})
		if err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, result)
	})

	e.POST("/api/stock/material-receipts", func(c echo.Context) error {
		return c.JSON(http.StatusBadRequest, errorResponse{Error: "普通原料入库已停用，请前往采购入库创建采购单并确认收货"})
		/* Historical endpoint payload retained below as a source compatibility reference.
		var req struct {
			MaterialID                int64   `json:"material_id"`
			Supplier                  string  `json:"supplier"`
			Qty                       float64 `json:"qty"`
			UnitCode                  string  `json:"unit_code"`
			QtyG                      int64   `json:"qty_g"`
			UnitCost                  float64 `json:"unit_cost"`
			CropSeason                string  `json:"crop_season"`
			Origin                    string  `json:"origin"`
			ProducerFlavorDescription string  `json:"producer_flavor_description"`
			Note                      string  `json:"note"`
		}
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: "invalid request"})
		}
		result, err := stockSvc.ReceiveMaterial(c.Request().Context(), stockapp.MaterialReceiptCommand{
			MaterialID:                req.MaterialID,
			Supplier:                  req.Supplier,
			Qty:                       req.Qty,
			UnitCode:                  req.UnitCode,
			QtyG:                      req.QtyG,
			UnitCost:                  req.UnitCost,
			CropSeason:                req.CropSeason,
			Origin:                    req.Origin,
			ProducerFlavorDescription: req.ProducerFlavorDescription,
			Note:                      req.Note,
			Operator:                  support.ActorOf(c),
		})
		if err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, result) */
	})

	e.POST("/api/stock/adjustments", func(c echo.Context) error {
		var req struct {
			AdjustmentType  string   `json:"adjustment_type"`
			ItemType        string   `json:"item_type"`
			ItemID          int64    `json:"item_id"`
			SpecG           int64    `json:"spec_g"`
			BomSpecID       int64    `json:"bom_spec_id"`
			BomVariantID    int64    `json:"bom_variant_id"`
			Warehouse       string   `json:"warehouse"`
			TargetG         int64    `json:"target_g"`
			TargetUnits     *int64   `json:"target_units"`
			TargetQty       *float64 `json:"target_qty"`
			UnitCode        string   `json:"unit_code"`
			MaterialBatchID int64    `json:"material_batch_id"`
			TargetUnitCost  float64  `json:"target_unit_cost"`
			Reason          string   `json:"reason"`
		}
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: "invalid request"})
		}
		var targetUnits int64
		if req.TargetUnits != nil {
			targetUnits = *req.TargetUnits
		} else if req.BomSpecID > 0 && req.ItemType != "material" {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: "请填写盘点后的成品总数，清零请输入 0"})
		}
		adjustmentType := strings.TrimSpace(req.AdjustmentType)
		warehouse := strings.TrimSpace(req.Warehouse)
		if adjustmentType == "quantity" && warehouse == "" {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: "请选择盘点仓库"})
		}
		// The material master's legacy backfill always targets the default raw-material warehouse.
		materialBackfill := req.ItemType == "material" && adjustmentType == "" && warehouse == ""
		result, err := stockSvc.CreateAdjustment(c.Request().Context(), stockapp.StockAdjustmentCommand{
			AdjustmentType:  adjustmentType,
			ItemType:        req.ItemType,
			ItemID:          req.ItemID,
			SpecG:           req.SpecG,
			BomSpecID:       req.BomSpecID,
			BomVariantID:    req.BomVariantID,
			Warehouse:       warehouse,
			TargetG:         req.TargetG,
			TargetUnits:     targetUnits,
			TargetQty:       valueOfFloat64(req.TargetQty),
			HasTargetQty:    req.TargetQty != nil,
			UnitCode:        req.UnitCode,
			MaterialBatchID: req.MaterialBatchID,
			TargetUnitCost:  req.TargetUnitCost,
			Reason:          req.Reason,
			Operator:        support.ActorOf(c),

			RequireWarehouseStock: adjustmentType != "material_cost" && !materialBackfill,
		})
		if err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, result)
	})

	e.POST("/api/stock/finished-transfers", func(c echo.Context) error {
		var req struct {
			ProductID             int64  `json:"product_id"`
			TargetOwnerCustomerID int64  `json:"target_owner_customer_id"`
			BatchCode             string `json:"batch_code"`
			SpecG                 int64  `json:"spec_g"`
			BomSpecID             int64  `json:"bom_spec_id"`
			BomVariantID          int64  `json:"bom_variant_id"`
			UnitCode              string `json:"unit_code"`
			FromWarehouse         string `json:"from_warehouse"`
			ToWarehouse           string `json:"to_warehouse"`
			QtyUnits              int64  `json:"qty_units"`
			QtyLooseG             int64  `json:"qty_loose_g"`
			Note                  string `json:"note"`
			IdempotencyKey        string `json:"idempotency_key"`
		}
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: "invalid request"})
		}
		result, err := stockSvc.TransferFinishedProduct(c.Request().Context(), stockapp.FinishedProductTransferCommand{
			ProductID:             req.ProductID,
			TargetOwnerCustomerID: req.TargetOwnerCustomerID,
			BatchCode:             req.BatchCode,
			SpecG:                 req.SpecG,
			BomSpecID:             req.BomSpecID,
			BomVariantID:          req.BomVariantID,
			UnitCode:              req.UnitCode,
			FromWarehouse:         req.FromWarehouse,
			ToWarehouse:           req.ToWarehouse,
			QtyUnits:              req.QtyUnits,
			QtyLooseG:             req.QtyLooseG,
			Note:                  req.Note,
			Operator:              support.ActorOf(c),
			IdempotencyKey:        req.IdempotencyKey,
		})
		if err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, result)
	})

	e.POST("/api/stock/material-transfers", func(c echo.Context) error {
		var req struct {
			MaterialID     int64  `json:"material_id"`
			BatchCode      string `json:"batch_code"`
			FromWarehouse  string `json:"from_warehouse"`
			ToWarehouse    string `json:"to_warehouse"`
			QtyG           int64  `json:"qty_g"`
			Note           string `json:"note"`
			IdempotencyKey string `json:"idempotency_key"`
		}
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: "invalid request"})
		}
		result, err := stockSvc.TransferMaterial(c.Request().Context(), stockapp.MaterialTransferCommand{
			MaterialID:     req.MaterialID,
			BatchCode:      req.BatchCode,
			FromWarehouse:  req.FromWarehouse,
			ToWarehouse:    req.ToWarehouse,
			QtyG:           req.QtyG,
			Note:           req.Note,
			Operator:       support.ActorOf(c),
			IdempotencyKey: req.IdempotencyKey,
		})
		if err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
		}
		return c.JSON(http.StatusOK, result)
	})
}

func stockOffset(c echo.Context) int {
	limit := support.IntParam(c, "limit", 100)
	return stockOffsetForLimit(c, limit)
}

func valueOfFloat64(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}

func stockLimit(c echo.Context) int {
	limit := support.IntParam(c, "limit", 100)
	if limit <= 0 {
		return 100
	}
	if limit > 500 {
		return 500
	}
	return limit
}

func stockOffsetForLimit(c echo.Context, limit int) int {
	if limit <= 0 {
		limit = 100
	}
	offset := support.IntParam(c, "offset", 0)
	if page := support.IntParam(c, "page", 0); page > 0 {
		offset = (page - 1) * limit
	}
	if offset < 0 {
		return 0
	}
	return offset
}

func stockPageCount(total, limit int) int {
	if limit <= 0 {
		limit = 100
	}
	if total <= 0 {
		return 1
	}
	return (total + limit - 1) / limit
}

func stockPaginationValues(total, limit, offset int) (int, int, bool) {
	if limit <= 0 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	page := (offset / limit) + 1
	totalPages := stockPageCount(total, limit)
	return page, totalPages, page < totalPages
}

func vueStockURL(view string, values url.Values) string {
	target := "/vue-shell?view=" + url.QueryEscape(view)
	for key, vals := range values {
		for _, val := range vals {
			target += "&" + url.QueryEscape(key) + "=" + url.QueryEscape(val)
		}
	}
	return target
}
