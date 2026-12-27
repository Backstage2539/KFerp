package orderreview

import (
	"context"
	"fmt"
)

// StartupRepairs limits historical backfills to mutable orders (alias o).
// Customer fulfillment boots before finance and order reviews, so the month
// lock may exist even when the nullable review column has not been installed.
type StartupRepairs struct {
	Order  string
	Period string // For an unlinked import, only its order_date is applicable.
}

func StartupScope(ctx context.Context, q Queryer, s string) (StartupRepairs, error) {
	var months, corrections bool
	if err := q.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL,to_regclass($2) IS NOT NULL", s+".finance_monthly_reports", s+".order_finance_corrections").Scan(&months, &corrections); err != nil {
		return StartupRepairs{}, err
	}
	period := "TRUE"
	if months {
		period = fmt.Sprintf(`NOT EXISTS (SELECT 1 FROM %s.finance_monthly_reports m WHERE m.month=to_char(o.order_date,'YYYY-MM') AND m.status IN ('closed','adjusted'))`, s)
	}
	order := "(to_jsonb(o)->>'finance_actual_cents') IS NULL AND " + period
	if corrections {
		order += fmt.Sprintf(` AND NOT EXISTS (SELECT 1 FROM %s.order_finance_corrections r WHERE r.order_id=o.id AND r.status='pending')`, s)
	}
	return StartupRepairs{Order: order, Period: period}, nil
}
