package support

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerportal"
	"orderapp/internal/infrastructure/excel"
	"orderapp/internal/infrastructure/pdf"
)

type ProcessingHistoryScope struct {
	ID       int64
	Name     string
	Sections []string
}
type ProcessingHistoryResolver func(echo.Context) (ProcessingHistoryScope, error)

func RegisterProcessingHistory(e *echo.Echo, prefix string, source any, resolve ProcessingHistoryResolver) {
	handle := func(c echo.Context) error {
		scope, err := resolve(c)
		if err != nil {
			return err
		}
		if scope.ID <= 0 || len(scope.Sections) == 0 {
			return c.JSON(403, echo.Map{"error": "未开通代加工"})
		}
		reader, ok := source.(app.ProcessingHistoryReader)
		if !ok {
			return c.JSON(503, echo.Map{"error": "报表服务不可用"})
		}
		ctx := c.Request().Context()
		c.Response().Header().Set("Cache-Control", "private, no-store")
		if raw := c.Param("bill_id"); raw != "" {
			if !slices.Contains(scope.Sections, "bills") {
				return c.JSON(403, echo.Map{"error": "未开通客户结算"})
			}
			idText, kind, _ := strings.Cut(raw, ".")
			id, err := strconv.ParseInt(idText, 10, 64)
			if err != nil || id <= 0 || kind != "" && kind != "xlsx" && kind != "pdf" {
				return c.JSON(400, echo.Map{"error": "账单或格式无效"})
			}
			bill, err := reader.GetProcessingBillForCustomer(ctx, scope.ID, id)
			if errors.Is(err, app.ErrCustomerBillNotFound) {
				return c.JSON(404, echo.Map{"error": "账单不存在"})
			}
			if err != nil {
				return err
			}
			if kind == "" {
				return c.JSON(200, bill)
			}
			var data []byte
			if kind == "pdf" {
				data, err = pdf.RenderProcessingBill(scope.Name, bill)
			} else {
				data, err = excel.RenderProcessingHistory(scope.Name, app.ProcessingHistoryQuery{}, app.BillSheets(bill))
			}
			if err != nil {
				return err
			}
			return processingHistoryFile(c, fmt.Sprintf("processing-bill-%d.%s", id, kind), kind, data)
		}
		section := c.Param("section")
		if section == "charges" {
			if !slices.Contains(scope.Sections, "bills") {
				return c.JSON(403, echo.Map{"error": "未开通客户结算"})
			}
			charges, ok := source.(app.ProcessingChargeReader)
			if !ok {
				return c.JSON(503, echo.Map{"error": "暂时无法读取加工费用"})
			}
			data, err := charges.ProcessingCharges(ctx, scope.ID, strings.TrimSpace(c.QueryParam("request_no")))
			if err != nil {
				return err
			}
			return c.JSON(200, data)
		}
		if section != "report.xlsx" && !slices.Contains(scope.Sections, section) {
			return c.JSON(403, echo.Map{"error": "无权查看该报表"})
		}
		q := app.ProcessingHistoryQuery{Section: section, IncludeFreight: slices.Contains(scope.Sections, "fees"), IncludeShipping: slices.Contains(scope.Sections, "shipping"), DateFrom: c.QueryParam("date_from"), DateTo: c.QueryParam("date_to"), Product: c.QueryParam("product"), Document: c.QueryParam("document"), Status: c.QueryParam("status")}
		for key, dest := range map[string]*int{"page": &q.Page, "limit": &q.Limit} {
			if raw := c.QueryParam(key); raw != "" {
				n, err := strconv.Atoi(raw)
				if err != nil {
					return c.JSON(400, echo.Map{"error": "分页参数无效"})
				}
				*dest = n
			}
		}
		if err = q.Normalize(); err != nil {
			return c.JSON(400, echo.Map{"error": err.Error()})
		}
		if section == "report.xlsx" {
			sheets, err := reader.ProcessingHistoryExport(ctx, scope.ID, q, scope.Sections)
			if err != nil {
				return err
			}
			data, err := excel.RenderProcessingHistory(scope.Name, q, sheets)
			if err != nil {
				return err
			}
			return processingHistoryFile(c, "processing-report.xlsx", "xlsx", data)
		}
		page, err := reader.ProcessingHistory(ctx, scope.ID, q)
		if err != nil {
			return err
		}
		page.Sections = scope.Sections
		return c.JSON(200, page)
	}
	e.GET(prefix+"/:section", handle)
	e.GET(prefix+"/bill/:bill_id", handle)
}
func processingHistoryFile(c echo.Context, name, kind string, data []byte) error {
	mime := "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	if kind == "pdf" {
		mime = "application/pdf"
	}
	c.Response().Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	c.Response().Header().Set("X-Content-Type-Options", "nosniff")
	return c.Blob(http.StatusOK, mime, data)
}
