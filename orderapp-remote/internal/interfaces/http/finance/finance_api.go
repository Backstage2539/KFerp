package finance

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	appfinance "orderapp/internal/application/finance"
	financeexcel "orderapp/internal/infrastructure/excel"
	financepdf "orderapp/internal/infrastructure/pdf"
	support "orderapp/internal/interfaces/http/support"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
)

var errCustomerFinanceScopeDenied = errors.New("customer finance scope denied")

func registerFinanceAPI(e *echo.Echo, svc Service, customerAccounts CustomerAccountContextService) {
	e.GET("/api/finance/settings", func(c echo.Context) error {
		settings, err := svc.Settings(c.Request().Context(), actorFromRequest(c))
		if err != nil {
			return jsonError(c, http.StatusInternalServerError, err)
		}
		return c.JSON(http.StatusOK, settings)
	})

	e.POST("/api/finance/settings", func(c echo.Context) error {
		var req appfinance.SettingsSnapshot
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		settings, err := svc.SaveSettings(c.Request().Context(), req, actorFromRequest(c))
		if err != nil {
			return jsonError(c, http.StatusBadRequest, err)
		}
		return c.JSON(http.StatusOK, settings)
	})

	e.POST("/api/finance/settings/closing-mode", func(c echo.Context) error {
		var req struct {
			Mode string `json:"mode"`
		}
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		settings, err := svc.SwitchClosingMode(c.Request().Context(), appfinance.SwitchClosingModeCommand{Mode: req.Mode, Actor: actorFromRequest(c)})
		if err != nil {
			return jsonError(c, http.StatusForbidden, err)
		}
		return c.JSON(http.StatusOK, settings)
	})

	e.GET("/api/finance/dashboard", func(c echo.Context) error {
		filter, err := reportFilterFromRequest(c, customerAccounts)
		if err != nil {
			return jsonError(c, financeFilterErrorStatus(err), err)
		}
		filter.Month = monthParam(c)
		resp, err := svc.DashboardForScope(c.Request().Context(), filter)
		if err != nil {
			return jsonError(c, http.StatusBadRequest, err)
		}
		return c.JSON(http.StatusOK, resp)
	})

	e.GET("/api/finance/daily-ledger", func(c echo.Context) error {
		filter := appfinance.DailyFilter{GroupBy: strings.TrimSpace(c.QueryParam("group_by")), Month: strings.TrimSpace(c.QueryParam("month")), Date: strings.TrimSpace(c.QueryParam("date")), Section: strings.TrimSpace(c.QueryParam("section"))}
		if value := strings.TrimSpace(c.QueryParam("customer_id")); value != "" {
			id, err := strconv.ParseInt(value, 10, 64)
			if err != nil || id < 0 {
				return jsonError(c, http.StatusBadRequest, fmt.Errorf("invalid customer_id"))
			}
			filter.CustomerID = id
		}
		customerID, err := resolveFinanceCustomerScope(c, customerAccounts, filter.CustomerID)
		if err != nil {
			return jsonError(c, financeFilterErrorStatus(err), err)
		}
		filter.CustomerID = customerID
		if value := strings.TrimSpace(c.QueryParam("unavailable")); value != "" {
			filter.Unavailable, err = strconv.ParseBool(value)
			if err != nil {
				return jsonError(c, http.StatusBadRequest, fmt.Errorf("invalid unavailable"))
			}
		}
		if value := strings.TrimSpace(c.QueryParam("page")); value != "" {
			filter.Page, err = strconv.Atoi(value)
			if err != nil || filter.Page < 1 {
				return jsonError(c, http.StatusBadRequest, fmt.Errorf("invalid page"))
			}
		} else {
			filter.Page = 1
		}
		if value := strings.TrimSpace(c.QueryParam("page_size")); value != "" {
			filter.PageSize, err = strconv.Atoi(value)
			if err != nil || filter.PageSize < 1 || filter.PageSize > 100 {
				return jsonError(c, http.StatusBadRequest, fmt.Errorf("invalid page_size"))
			}
		} else {
			filter.PageSize = 20
		}
		service, ok := svc.(interface {
			DailyLedger(context.Context, appfinance.DailyFilter) (appfinance.DailyLedgerResult, error)
		})
		if !ok {
			return jsonError(c, http.StatusNotImplemented, fmt.Errorf("daily ledger unavailable"))
		}
		result, err := service.DailyLedger(c.Request().Context(), filter)
		if err != nil {
			return jsonError(c, http.StatusBadRequest, err)
		}
		return c.JSON(http.StatusOK, result)
	})

	e.GET("/api/finance/employees", func(c echo.Context) error {
		rows, err := svc.ListExpenseEmployees(c.Request().Context())
		if err != nil {
			return jsonError(c, http.StatusInternalServerError, err)
		}
		return c.JSON(http.StatusOK, rows)
	})

	e.GET("/api/finance/expenses", func(c echo.Context) error {
		filter, err := expenseFilterFromRequest(c, customerAccounts)
		if err != nil {
			return jsonError(c, financeFilterErrorStatus(err), err)
		}
		rows, err := svc.ListExpenses(c.Request().Context(), filter)
		if err != nil {
			return jsonError(c, http.StatusBadRequest, err)
		}
		return c.JSON(http.StatusOK, map[string]any{"rows": rows})
	})

	e.POST("/api/finance/expenses", func(c echo.Context) error {
		var req appfinance.CreateExpenseCommand
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		req.Actor = actorFromRequest(c)
		row, err := svc.CreateExpense(c.Request().Context(), req)
		if err != nil {
			return jsonError(c, http.StatusBadRequest, err)
		}
		return c.JSON(http.StatusOK, row)
	})

	e.GET("/api/finance/tax-ledger", func(c echo.Context) error {
		rows, err := svc.ListTaxLedger(c.Request().Context(), monthParam(c))
		if err != nil {
			return jsonError(c, http.StatusBadRequest, err)
		}
		return c.JSON(http.StatusOK, map[string]any{"rows": rows})
	})

	e.POST("/api/finance/tax-ledger", func(c echo.Context) error {
		var req appfinance.CreateTaxLedgerCommand
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		req.Actor = actorFromRequest(c)
		row, err := svc.CreateTaxLedgerEntry(c.Request().Context(), req)
		if err != nil {
			return jsonError(c, http.StatusBadRequest, err)
		}
		return c.JSON(http.StatusOK, row)
	})

	e.POST("/api/finance/adjustments", func(c echo.Context) error {
		var req appfinance.CreateAdjustmentCommand
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		req.Actor = actorFromRequest(c)
		row, err := svc.CreateAdjustment(c.Request().Context(), req)
		if err != nil {
			return jsonError(c, http.StatusBadRequest, err)
		}
		return c.JSON(http.StatusOK, row)
	})

	e.GET("/api/finance/reports/:month/pdf", func(c echo.Context) error {
		filter, err := reportFilterFromRequest(c, customerAccounts)
		if err != nil {
			return jsonError(c, financeFilterErrorStatus(err), err)
		}
		report, err := svc.DraftReport(c.Request().Context(), filter)
		if err != nil {
			return jsonError(c, http.StatusBadRequest, err)
		}
		if report.CostUnavailable {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "生产成本待核算，暂不能导出财务报告"})
		}
		b, err := financepdf.RenderFinanceMonthlyReport(report)
		if err != nil {
			return jsonError(c, http.StatusInternalServerError, err)
		}
		filename := fmt.Sprintf("KFerp-finance-report-%s.pdf", report.Month)
		c.Response().Header().Set(echo.HeaderContentDisposition, `attachment; filename="`+filename+`"`)
		return c.Blob(http.StatusOK, "application/pdf", b)
	})

	e.GET("/api/finance/reports/:month/excel", func(c echo.Context) error {
		filter, err := reportFilterFromRequest(c, customerAccounts)
		if err != nil {
			return jsonError(c, financeFilterErrorStatus(err), err)
		}
		report, err := svc.DraftReport(c.Request().Context(), filter)
		if err != nil {
			return jsonError(c, http.StatusBadRequest, err)
		}
		if report.CostUnavailable {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "生产成本待核算，暂不能导出财务报告"})
		}
		b, err := financeexcel.RenderFinanceMonthlyReport(report)
		if err != nil {
			return jsonError(c, http.StatusInternalServerError, err)
		}
		filename := fmt.Sprintf("KFerp-finance-report-%s.xlsx", report.Month)
		c.Response().Header().Set(echo.HeaderContentDisposition, `attachment; filename="`+filename+`"`)
		return c.Blob(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", b)
	})

	e.GET("/api/finance/reports/:month/closing-review", func(c echo.Context) error {
		filter, err := reportFilterFromRequest(c, customerAccounts)
		if err != nil {
			return jsonError(c, financeFilterErrorStatus(err), err)
		}
		review, err := svc.ClosingReview(c.Request().Context(), filter)
		if err != nil {
			return jsonError(c, http.StatusBadRequest, err)
		}
		return c.JSON(http.StatusOK, review)
	})

	e.GET("/api/finance/reports/:month/drilldown", func(c echo.Context) error {
		filter, err := reportFilterFromRequest(c, customerAccounts)
		if err != nil {
			return jsonError(c, financeFilterErrorStatus(err), err)
		}
		drilldown, err := svc.ReportDrilldown(c.Request().Context(), filter)
		if err != nil {
			return jsonError(c, http.StatusBadRequest, err)
		}
		return c.JSON(http.StatusOK, drilldown)
	})

	e.GET("/api/finance/reports/:month/accountant-handoff.xlsx", func(c echo.Context) error {
		filter, err := reportFilterFromRequest(c, customerAccounts)
		if err != nil {
			return jsonError(c, financeFilterErrorStatus(err), err)
		}
		handoff, err := svc.AccountantHandoff(c.Request().Context(), filter)
		if err != nil {
			return jsonError(c, http.StatusBadRequest, err)
		}
		b, err := financeexcel.RenderFinanceAccountantHandoff(handoff)
		if err != nil {
			return jsonError(c, http.StatusInternalServerError, err)
		}
		filename := fmt.Sprintf("KFerp-accountant-handoff-%s.xlsx", handoff.Month)
		c.Response().Header().Set(echo.HeaderContentDisposition, `attachment; filename="`+filename+`"`)
		return c.Blob(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", b)
	})

	e.GET("/api/finance/reports/:month", func(c echo.Context) error {
		filter, err := reportFilterFromRequest(c, customerAccounts)
		if err != nil {
			return jsonError(c, financeFilterErrorStatus(err), err)
		}
		report, err := svc.DraftReport(c.Request().Context(), filter)
		if err != nil {
			return jsonError(c, http.StatusBadRequest, err)
		}
		return c.JSON(http.StatusOK, report)
	})

	e.POST("/api/finance/reports/:month/close", func(c echo.Context) error {
		report, err := svc.CloseMonth(c.Request().Context(), appfinance.CloseMonthCommand{Month: c.Param("month"), Actor: actorFromRequest(c)})
		if err != nil {
			return jsonError(c, http.StatusBadRequest, err)
		}
		return c.JSON(http.StatusOK, report)
	})
}

func actorFromRequest(c echo.Context) string {
	if actor := strings.TrimSpace(c.Request().Header.Get("X-Actor")); actor != "" {
		return actor
	}
	return support.ActorOf(c)
}

func monthParam(c echo.Context) string {
	if month := strings.TrimSpace(c.QueryParam("month")); month != "" {
		return month
	}
	return time.Now().Format("2006-01")
}

func expenseFilterFromRequest(c echo.Context, customerAccounts CustomerAccountContextService) (appfinance.ExpenseFilter, error) {
	filter := appfinance.ExpenseFilter{Month: monthParam(c)}
	if value := strings.TrimSpace(c.QueryParam("employee_id")); value != "" {
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil || id < 0 {
			return appfinance.ExpenseFilter{}, fmt.Errorf("invalid employee_id")
		}
		filter.EmployeeID = id
	}
	if value := strings.TrimSpace(c.QueryParam("customer_id")); value != "" {
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil || id < 0 {
			return appfinance.ExpenseFilter{}, fmt.Errorf("invalid customer_id")
		}
		filter.CustomerID = id
	}
	customerID, err := resolveFinanceCustomerScope(c, customerAccounts, filter.CustomerID)
	if err != nil {
		return appfinance.ExpenseFilter{}, err
	}
	filter.CustomerID = customerID
	return filter, nil
}

func reportFilterFromRequest(c echo.Context, customerAccounts CustomerAccountContextService) (appfinance.ReportFilter, error) {
	filter := appfinance.ReportFilter{Month: strings.TrimSpace(c.Param("month"))}
	if value := strings.TrimSpace(c.QueryParam("customer_id")); value != "" {
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil || id < 0 {
			return appfinance.ReportFilter{}, fmt.Errorf("invalid customer_id")
		}
		filter.CustomerID = id
	}
	customerID, err := resolveFinanceCustomerScope(c, customerAccounts, filter.CustomerID)
	if err != nil {
		return appfinance.ReportFilter{}, err
	}
	filter.CustomerID = customerID
	return filter, nil
}

func resolveFinanceCustomerScope(c echo.Context, customerAccounts CustomerAccountContextService, requestedCustomerID int64) (int64, error) {
	if !support.CustomerFinanceScopeLimited(c) {
		return requestedCustomerID, nil
	}
	if customerAccounts == nil {
		return 0, fmt.Errorf("%w: context unavailable", errCustomerFinanceScopeDenied)
	}
	employeeID := support.CurrentEmployeeID(c)
	if employeeID <= 0 {
		return 0, fmt.Errorf("%w: employee required", errCustomerFinanceScopeDenied)
	}
	if workspace, ok := customerAccounts.(interface {
		CustomerWorkspace(context.Context, int64, int64, string, int64) (map[string]any, error)
	}); ok {
		data, err := workspace.CustomerWorkspace(c.Request().Context(), employeeID, 0, "settlement", 0)
		if err != nil {
			return 0, fmt.Errorf("%w: %v", errCustomerFinanceScopeDenied, err)
		}
		id, _ := data["customer_id"].(int64)
		if id <= 0 || requestedCustomerID > 0 && requestedCustomerID != id {
			return 0, errCustomerFinanceScopeDenied
		}
		return id, nil
	}
	overview, err := customerAccounts.CustomerPortalOverview(c.Request().Context(), employeeID)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", errCustomerFinanceScopeDenied, err)
	}
	if overview.CustomerID <= 0 {
		return 0, fmt.Errorf("%w: bound customer missing", errCustomerFinanceScopeDenied)
	}
	if requestedCustomerID > 0 && requestedCustomerID != overview.CustomerID {
		return 0, fmt.Errorf("%w: requested customer does not match account", errCustomerFinanceScopeDenied)
	}
	return overview.CustomerID, nil
}

func financeFilterErrorStatus(err error) int {
	if errors.Is(err, errCustomerFinanceScopeDenied) {
		return http.StatusForbidden
	}
	return http.StatusBadRequest
}

func jsonError(c echo.Context, status int, err error) error {
	return c.JSON(status, map[string]string{"error": err.Error()})
}
