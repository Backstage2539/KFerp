package sales

import (
	"context"
	"testing"
)

type dateOnlyRepository struct {
	Repository
	calls int
}

func (r *dateOnlyRepository) UpdateOrderDate(_ context.Context, c UpdateOrderDateCommand) (string, error) {
	r.calls++
	return "saved", nil
}

func TestOrderDateOnlyValidatesBeforeWrite(t *testing.T) {
	repo := &dateOnlyRepository{}
	s := NewService(repo)
	ctx := context.Background()
	cmd := UpdateOrderDateCommand{OrderID: 15, Actor: "员工", EditRevision: "revision", OrderDate: "2024-02-29"}
	for _, change := range []func(*UpdateOrderDateCommand){
		func(c *UpdateOrderDateCommand) { c.OrderID = 0 },
		func(c *UpdateOrderDateCommand) { c.Actor = " " },
		func(c *UpdateOrderDateCommand) { c.EditRevision = "" },
		func(c *UpdateOrderDateCommand) { c.OrderDate = "2025-02-29" },
		func(c *UpdateOrderDateCommand) { c.OrderDate = "2025-03-01T00:00:00Z" },
		func(c *UpdateOrderDateCommand) { c.OrderDate = "0000-02-01" },
	} {
		invalid := cmd
		change(&invalid)
		if _, err := s.UpdateOrderDate(ctx, invalid); err == nil || repo.calls != 0 {
			t.Fatalf("invalid write: %+v", invalid)
		}
	}
	if got, err := s.UpdateOrderDate(ctx, cmd); err != nil || got != "saved" || repo.calls != 1 {
		t.Fatalf("leap day save: %q %v", got, err)
	}
}
