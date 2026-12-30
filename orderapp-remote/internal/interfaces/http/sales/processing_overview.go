package sales

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/sales"
)

func registerProcessingOverview(e *echo.Echo, svc *app.Service) {
	e.GET("/api/finance/customer-processing-billing/overview", func(c echo.Context) error {
		page, err := processingPageNumber(c)
		if err != nil {
			return err
		}
		limit, _ := strconv.Atoi(strings.TrimSpace(c.QueryParam("limit")))
		result, err := svc.ProcessingBillingOverview(c.Request().Context(), c.QueryParam("keyword"), page, limit)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]any{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, result)
	})
}

func processingPageNumber(c echo.Context) (int, error) {
	raw := strings.TrimSpace(c.QueryParam("page"))
	if raw == "" {
		return 1, nil
	}
	n, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || n < 1 {
		return 0, echo.NewHTTPError(http.StatusBadRequest, "invalid page")
	}
	return int(n), nil
}
