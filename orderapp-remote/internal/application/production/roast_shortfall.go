package production

import (
	"context"
	"fmt"
	"strings"
)

type ConfirmRoastShortfallCommand struct {
	ID        int64   `json:"-"`
	Operator  string  `json:"-"`
	Suggested float64 `json:"suggested"`
	Note      string  `json:"note"`
}

type roastShortfallRepository interface {
	ConfirmRoastShortfall(context.Context, ConfirmRoastShortfallCommand) error
}

func (s *Service) ConfirmRoastShortfall(ctx context.Context, c ConfirmRoastShortfallCommand) error {
	c.Note = strings.TrimSpace(c.Note)
	if c.ID <= 0 || c.Suggested <= 0 || c.Note == "" {
		return fmt.Errorf("请确认调整后的生产量并填写少产原因")
	}
	r, ok := s.repo.(roastShortfallRepository)
	if !ok {
		return fmt.Errorf("当前不支持烘焙少产调整")
	}
	return r.ConfirmRoastShortfall(ctx, c)
}
