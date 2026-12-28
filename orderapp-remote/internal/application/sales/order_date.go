package sales

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type UpdateOrderDateCommand struct {
	OrderID      int64  `json:"-"`
	Actor        string `json:"-"`
	EditRevision string `json:"edit_revision"`
	OrderDate    string `json:"order_date"`
}

func (s *Service) UpdateOrderDate(ctx context.Context, c UpdateOrderDateCommand) (string, error) {
	if c.OrderID <= 0 || strings.TrimSpace(c.Actor) == "" {
		return "", fmt.Errorf("订单或操作人无效")
	}
	if strings.TrimSpace(c.EditRevision) == "" {
		return "", fmt.Errorf("缺少订单版本，请重新打开订单")
	}
	if date, err := time.Parse(time.DateOnly, c.OrderDate); err != nil || date.Year() < 1 {
		return "", fmt.Errorf("请填写有效订单日期（YYYY-MM-DD）")
	}
	repo, ok := s.repo.(interface {
		UpdateOrderDate(context.Context, UpdateOrderDateCommand) (string, error)
	})
	if !ok {
		return "", fmt.Errorf("订单日期修改服务暂不可用")
	}
	return repo.UpdateOrderDate(ctx, c)
}
