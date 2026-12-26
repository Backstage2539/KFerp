package sales

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type OrderFinanceState struct {
	Status             string `json:"status"`
	ActualCents        *int64 `json:"actual_cents"`
	ConfirmedAt        string `json:"confirmed_at,omitempty"`
	ConfirmedBy        string `json:"confirmed_by,omitempty"`
	CorrectionID       int64  `json:"correction_id"`
	FulfillmentStarted bool   `json:"fulfillment_started"`
	EditFollowupCount  int    `json:"edit_followup_count"`
	Adjusted           bool   `json:"adjusted"`
}
type OrderEditFollowup struct {
	ID        int64  `json:"id"`
	Summary   string `json:"summary"`
	Actor     string `json:"actor"`
	CreatedAt string `json:"created_at"`
}
type OrderFinanceFilter struct {
	Month, Q, Status string
	Page, PageSize   int
}
type OrderFinancePage struct {
	Items        []json.RawMessage `json:"items"`
	Total        int               `json:"total"`
	PendingCount int               `json:"pending_count"`
	Page         int               `json:"page"`
	PageSize     int               `json:"page_size"`
	CanWrite     bool              `json:"can_write"`
	CanAdjust    bool              `json:"can_adjust"`
}
type OrderFinanceDecision struct {
	OrderID      int64  `json:"order_id"`
	EditRevision string `json:"edit_revision"`
	ActualCents  *int64 `json:"actual_cents"`
	CorrectionID int64  `json:"correction_id"`
	Note         string `json:"note"`
}
type OrderFinanceCommand struct {
	Action string                 `json:"action"`
	Items  []OrderFinanceDecision `json:"items"`
	Actor  string                 `json:"-"`
}

func (c OrderFinanceCommand) Validate() error {
	if len(c.Items) == 0 || len(c.Items) > 100 || strings.TrimSpace(c.Actor) == "" {
		return fmt.Errorf("请选择 1 至 100 张订单")
	}
	if c.Action != "confirm" && len(c.Items) != 1 {
		return fmt.Errorf("请逐单核对更正申请")
	}
	seen := map[int64]bool{}
	for _, v := range c.Items {
		if v.OrderID <= 0 || seen[v.OrderID] || strings.TrimSpace(v.EditRevision) == "" {
			return fmt.Errorf("订单重复或版本缺失，请刷新后再核对")
		}
		seen[v.OrderID] = true
		if len([]rune(v.Note)) > 1000 {
			return fmt.Errorf("财务说明请控制在 1000 字以内")
		}
		if c.Action != "confirm" && v.CorrectionID <= 0 || c.Action == "confirm" && v.CorrectionID != 0 {
			return fmt.Errorf("请核对更正申请编号")
		}
		switch c.Action {
		case "confirm", "approve":
			if v.ActualCents == nil || *v.ActualCents < 0 || *v.ActualCents > 99999999999999 {
				return fmt.Errorf("请按实际流水核对到账金额，未收款请明确填写零")
			}
		case "adjust", "reject":
			if strings.TrimSpace(v.Note) == "" {
				return fmt.Errorf("请填写财务处理说明")
			}
		default:
			return fmt.Errorf("操作类型无效")
		}
	}
	return nil
}

type orderFinanceStore interface {
	ListOrderFinanceReviews(context.Context, OrderFinanceFilter) (OrderFinancePage, error)
	ReviewOrders(context.Context, OrderFinanceCommand) error
	ResolveEditFollowup(context.Context, int64, int64, string, string) error
}

func (s *Service) ListOrderFinanceReviews(ctx context.Context, f OrderFinanceFilter) (OrderFinancePage, error) {
	if f.Month != "" {
		if _, err := time.Parse("2006-01", f.Month); err != nil {
			return OrderFinancePage{}, fmt.Errorf("请选择有效月份")
		}
	}
	switch f.Status {
	case "", "all", "pending", "confirmed", "closed", "correction":
	default:
		return OrderFinancePage{}, fmt.Errorf("请选择有效的对账状态")
	}
	if f.Page < 1 || f.Page > 1000000 || f.PageSize < 1 || f.PageSize > 100 || len(f.Q) > 300 {
		return OrderFinancePage{}, fmt.Errorf("请核对搜索条件与页码")
	}
	store, ok := s.repo.(orderFinanceStore)
	if !ok {
		return OrderFinancePage{}, fmt.Errorf("订单对账服务不可用")
	}
	return store.ListOrderFinanceReviews(ctx, f)
}
func (s *Service) ReviewOrders(ctx context.Context, c OrderFinanceCommand) error {
	if err := c.Validate(); err != nil {
		return err
	}
	store, ok := s.repo.(orderFinanceStore)
	if !ok {
		return fmt.Errorf("订单对账服务不可用")
	}
	return store.ReviewOrders(ctx, c)
}
func (s *Service) ResolveEditFollowup(ctx context.Context, orderID, id int64, resolution, actor string) error {
	if orderID <= 0 || id <= 0 || strings.TrimSpace(resolution) == "" || len([]rune(resolution)) > 1000 || actor == "" {
		return fmt.Errorf("请填写有效的处理说明")
	}
	store, ok := s.repo.(orderFinanceStore)
	if !ok {
		return fmt.Errorf("订单处理服务不可用")
	}
	return store.ResolveEditFollowup(ctx, orderID, id, strings.TrimSpace(resolution), actor)
}
