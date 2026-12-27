package sales

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/sales"
	"orderapp/internal/interfaces/http/support"
)

// Validate the full request before posting anything. An explicitly reviewed
// zero freight cost is valid; a missing or null cost must not default to zero.
func reviewedShippingReturns(c echo.Context) ([]app.ShippingReturnChoice, bool) {
	var body struct {
		Items []struct {
			RowID       int64  `json:"row_id"`
			OrderID     int64  `json:"order_id"`
			TrackingNo  string `json:"tracking_no"`
			Version     string `json:"version"`
			ActualCents *int64 `json:"actual_cents"`
		} `json:"items"`
	}
	if decodeBatchStatus(c, &body) != nil || len(body.Items) < 1 || len(body.Items) > 50 {
		return nil, false
	}
	rows, orders, tracks := map[int64]bool{}, map[int64]bool{}, map[string]bool{}
	choices := make([]app.ShippingReturnChoice, 0, len(body.Items))
	for _, item := range body.Items {
		tracking := app.NormalizeTrackingNumbers(item.TrackingNo)
		key := strings.ToUpper(item.TrackingNo)
		if item.RowID <= 0 || item.OrderID <= 0 || strings.TrimSpace(item.Version) == "" ||
			item.ActualCents == nil || *item.ActualCents < 0 || *item.ActualCents > 999999999999 ||
			len(tracking) != 1 || tracking[0] != item.TrackingNo ||
			rows[item.RowID] || orders[item.OrderID] || tracks[key] {
			return nil, false
		}
		rows[item.RowID], orders[item.OrderID], tracks[key] = true, true, true
		choices = append(choices, app.ShippingReturnChoice{
			RowID: item.RowID, OrderID: item.OrderID, TrackingNo: item.TrackingNo,
			Version: item.Version, ActualCents: *item.ActualCents,
		})
	}
	return choices, true
}

func confirmShippingReturns(s *app.Service, m MessagePublisher) echo.HandlerFunc {
	return func(c echo.Context) error {
		if err := shippingReturnStaff(c); err != nil || c.Response().Committed {
			return err
		}
		batchID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || batchID <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "请选择有效导入批次"})
		}
		choices, ok := reviewedShippingReturns(c)
		if !ok {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "每次可确认 1 至 50 条完整记录，订单、寄件行和运单号均不可重复"})
		}
		repo, err := s.ShippingReturns()
		if err != nil {
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"error": "寄件回传服务不可用"})
		}
		ctx, actor := c.Request().Context(), support.ActorOf(c)
		results := make([]app.ShippingReturnOutcome, 0, len(choices))
		for _, choice := range choices {
			result := app.ShippingReturnOutcome{RowID: choice.RowID, OrderID: choice.OrderID}
			posted, err := repo.ConfirmShippingReturn(ctx, actor, batchID, choice)
			if err == nil {
				result.Success = true
				publishOrdersShipped(c, m, posted)
			} else {
				var conflict app.ShippingReturnConflict
				if errors.As(err, &conflict) {
					result.Error = conflict.Error()
				} else {
					c.Logger().Errorf("shipping return confirm batch=%d row=%d order=%d: %v", batchID, choice.RowID, choice.OrderID, err)
					result.Error = fmt.Sprintf("回填未完成，请先核实发货记录，再联系管理员查阅批次 %d 的处理日志", batchID)
				}
			}
			results = append(results, result)
		}
		return c.JSON(http.StatusOK, map[string]any{"results": results})
	}
}
