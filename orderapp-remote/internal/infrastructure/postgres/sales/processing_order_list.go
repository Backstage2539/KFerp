package sales

import (
	"context"
	"fmt"
	"strings"

	app "orderapp/internal/application/sales"
	"orderapp/internal/infrastructure/postgres/orderconfirmation"
)

// A processing request has neither a sales order ID nor payment/shipping state.
// Keep all sales-specific queues (including the shipping return batch) isolated.
func processingMatchesFilters(q app.OrderListQuery) bool {
	return !q.CustomerView && q.FulfillmentEmployeeID == 0 && q.OrderID == 0 && q.MatchedOrderIDs == nil &&
		q.PayStatusID == 0 && q.ShipStatusID == 0 && q.ProcessStatusID == 0 && q.FulfillmentQueue == "" &&
		!q.UnproducedOnly && !q.CompletedOnly && !q.ShipReadyOnly
}

func processingRequestFilter(schema string, q app.OrderListQuery, args []any) (string, []any) {
	// Match internal workbench history visibility, including custom templates.
	// A configured template overrides the built-in fallback even when disabled.
	where := []string{
		"r.dynamic_parent_id=0", "c.active", "p.enabled",
		`((t.template_key IS NULL AND p.capability_template_key IN ('processing_fulfillment','public_sku_direct_ship','channel_direct_ship'))
 OR (t.active AND (EXISTS (SELECT 1 FROM jsonb_array_elements_text(t.erp_permissions) v WHERE btrim(v)<>'')
 OR EXISTS (SELECT 1 FROM jsonb_array_elements_text(t.erp_view_keys) v WHERE btrim(v)<>''))))`,
	}
	bind := func(value any) string { args = append(args, value); return fmt.Sprintf("$%d", len(args)) }
	if q.Scope == "mine" {
		if q.EmployeeID <= 0 {
			where = append(where, "FALSE")
		} else {
			where = append(where, "c.responsible_employee_id="+bind(q.EmployeeID))
		}
	}
	if q.CustomerID > 0 {
		where = append(where, "r.customer_id="+bind(q.CustomerID))
	}
	if q.ProcessingRequestID > 0 {
		where = append(where, "r.id="+bind(q.ProcessingRequestID))
	}
	if from := strings.TrimSpace(q.From); from != "" {
		where = append(where, "r.created_at >= ("+bind(from)+"::date::timestamp AT TIME ZONE 'Asia/Shanghai')")
	}
	if to := strings.TrimSpace(q.To); to != "" {
		where = append(where, "r.created_at < (("+bind(to)+"::date + 1)::timestamp AT TIME ZONE 'Asia/Shanghai')")
	}
	if term := strings.TrimSpace(q.Q); term != "" {
		pattern := bind("%" + orderSearchEscaper.Replace(term) + "%")
		where = append(where, fmt.Sprintf(`(r.request_no ILIKE %[1]s OR c.name ILIKE %[1]s OR e.name ILIKE %[1]s
   OR EXISTS(SELECT 1 FROM %[2]s.processing_job_request_items i WHERE i.request_id=r.id
   AND (i.product_name ILIKE %[1]s OR i.spec_name ILIKE %[1]s)))`, pattern, schema))
	}
	switch q.Void {
	case "void":
		where = append(where, processingVoid)
	case "all":
	default:
		where = append(where, "NOT "+processingVoid)
	}
	return strings.Join(where, " AND "), args
}

const processingVoid = "(r.status='cancelled' OR r.replaced_by_request_id>0)"

// Page the two sources together before hydrating any detail. Their numeric IDs
// are unrelated. Only sale IDs from this page may enter sales/finance queries.
func (r Repository) listWithProcessing(ctx context.Context, q app.OrderListQuery, versions string, result *app.OrderListResult) error {
	result.Rows = []app.OrderRow{}
	result.Summary = app.OrdersSummary{TotalAmount: "0.00", PaidAmount: "0.00", PendingSettlementAmount: "0.00"}
	if !processingMatchesFilters(q) {
		return nil
	}
	var args []any
	var salesSQL string
	if q.OrderKind == "all" {
		where, params, _ := orderListWhere(r.schema, q)
		args = params
		filter := ""
		if len(where) > 0 {
			filter = "WHERE " + orderconfirmation.CurrentRead(strings.Join(where, " AND "), r.schema)
		}
		salesSQL = fmt.Sprintf(`SELECT o.id,o.customer_id,o.document_date AS day,o.created_at,false AS processing
   FROM versions o LEFT JOIN %s.customers c ON c.id=o.customer_id %s UNION ALL `, r.schema, filter)
		s, err := fetchOrdersSummary(ctx, r.pool, r.schema, q, versions, false)
		if err != nil {
			return err
		}
		result.Summary = s
	}
	filter, args := processingRequestFilter(r.schema, q, args)
	args = append(args, q.Limit, q.Offset)
	sql := versions + fmt.Sprintf(`, candidates AS MATERIALIZED (
  %[2]s SELECT r.id,r.customer_id,(r.created_at AT TIME ZONE 'Asia/Shanghai')::date AS day,r.created_at,true AS processing
  FROM %[1]s.processing_job_requests r
  JOIN %[1]s.customers c ON c.id=r.customer_id
  JOIN %[1]s.customer_portal_profiles p ON p.customer_id=c.id
  LEFT JOIN %[1]s.customer_capability_templates t ON t.template_key=p.capability_template_key
  LEFT JOIN %[1]s.company_employees e ON e.id=c.responsible_employee_id
  WHERE %[3]s
 ), page AS (
  SELECT * FROM candidates ORDER BY day DESC NULLS LAST, created_at DESC, processing DESC, id DESC LIMIT $%[4]d OFFSET $%[5]d
 )
 SELECT (SELECT count(*) FROM candidates),(SELECT count(DISTINCT customer_id) FROM candidates),
 COALESCE(jsonb_agg(CASE WHEN page.processing THEN jsonb_build_object(
  'processing_request_id',r.id,'order_no',r.request_no,'customer_id',r.customer_id,'customer',c.name,
  'order_type','代加工','document_date',to_char(page.day,'YYYY-MM-DD'),'order_date',to_char(page.day,'YYYY-MM-DD'),
  'expected_completion_date',to_char(r.expected_completion_date,'YYYY-MM-DD'),'notes',r.note,
  'responsible_name',e.name,'is_void',%[6]s)
  ELSE jsonb_build_object('id',page.id) END
  ORDER BY page.day DESC NULLS LAST,page.created_at DESC,page.processing DESC,page.id DESC),'[]')
 FROM page LEFT JOIN %[1]s.processing_job_requests r ON page.processing AND r.id=page.id
 LEFT JOIN %[1]s.customers c ON c.id=r.customer_id
 LEFT JOIN %[1]s.company_employees e ON e.id=c.responsible_employee_id`, r.schema, salesSQL, filter, len(args)-1, len(args), processingVoid)
	if err := r.pool.QueryRow(ctx, sql, args...).Scan(&result.Summary.Orders, &result.Summary.Customers, &result.Rows); err != nil {
		return err
	}
	result.HasNext = q.Offset+len(result.Rows) < result.Summary.Orders
	var ids []int64
	for _, row := range result.Rows {
		if row.ID > 0 {
			ids = append(ids, row.ID)
		}
	}
	if len(ids) > 0 {
		page := q
		page.MatchedOrderIDs = ids
		page.Offset = 0
		sales, _, err := r.salesOrderPage(ctx, page, versions)
		if err != nil {
			return err
		}
		byID := make(map[int64]app.OrderRow, len(sales))
		for _, row := range sales {
			byID[row.ID] = row
		}
		for i, row := range result.Rows {
			if row.ID > 0 {
				current, ok := byID[row.ID]
				if !ok {
					return fmt.Errorf("订单已变更，请刷新列表")
				}
				result.Rows[i] = current
			}
		}
	}
	return r.attachProcessingOrderText(ctx, result.Rows, q.ProcessingRequestID > 0)
}
