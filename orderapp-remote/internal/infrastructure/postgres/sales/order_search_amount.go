package sales

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var orderSearchAmount = regexp.MustCompile(`^[¥￥]?\s*([0-9]+|[0-9]{1,3}(?:,[0-9]{3})+)(?:\.([0-9]{1,2}))?\s*元?$`)

// Parse only complete yuan amounts, without converting through a float. A
// numeric query is also kept as text for order and tracking numbers.
func orderSearchCents(q string) (int64, bool) {
	parts := orderSearchAmount.FindStringSubmatch(strings.TrimSpace(q))
	if parts == nil {
		return 0, false
	}
	cents, err := strconv.ParseInt(strings.ReplaceAll(parts[1], ",", "")+(parts[2] + "00")[:2], 10, 64)
	return cents, err == nil
}

// Aggregate once for the search, not once per candidate order. Match the share
// of each receipt allocated to this order and the total of those shares. Never
// attribute an entire multi-order payment to every order in the batch.
func orderReceiptAmountMatches(schema string, arg int) string {
	return fmt.Sprintf(`
        SELECT order_id FROM (
            SELECT cr.id AS receipt_id,(a->>'order_id')::bigint AS order_id,(a->>'amount_cents')::bigint AS cents
            FROM %[1]s.cash_receipts cr
            CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(cr.allocations)='array' THEN cr.allocations ELSE '[]'::jsonb END) a
            WHERE cr.reversed_at IS NULL AND (a->>'order_id') ~ '^[0-9]+$' AND (a->>'amount_cents') ~ '^[0-9]+$'
            UNION ALL
            SELECT cr.id,l.source_id,pa.amount_cents
            FROM %[1]s.customer_settlement_lines l
            JOIN %[1]s.customer_settlement_payment_line_allocations pa ON pa.line_id=l.id
            JOIN %[1]s.cash_receipts cr ON cr.source_type='billing_payment' AND cr.source_id=pa.payment_id
            WHERE l.source_type='order' AND cr.reversed_at IS NULL
        ) allocated
        GROUP BY GROUPING SETS ((order_id,receipt_id),(order_id))
        HAVING sum(cents)=$%[2]d`, schema, arg)
}
