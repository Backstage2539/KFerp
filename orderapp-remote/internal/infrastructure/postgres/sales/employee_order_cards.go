package sales

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	salesapp "orderapp/internal/application/sales"
	salesdomain "orderapp/internal/domain/sales"
	resolutionpg "orderapp/internal/infrastructure/postgres/orderresolution"
)

func (r Repository) ListEmployeeOrderCards(ctx context.Context, q salesapp.EmployeeOrderCardsQuery) (salesapp.EmployeeOrderCardsPage, error) {
	if q.Limit < 1 || q.Limit > 50 || (q.Scope != "" && q.Scope != "mine") {
		return salesapp.EmployeeOrderCardsPage{}, fmt.Errorf("invalid employee order page")
	}
	scope := salesapp.OrderListQuery{
		Scope: q.Scope, EmployeeID: q.EmployeeID, IncludeCustomerOrders: q.IncludeCustomerOrders,
		Q: q.Q, Void: "normal",
	}
	where, args, next := orderListWhere(r.schema, scope)
	// Apply the displayed labels before pagination. A free sample and a retained
	// order can have ordinary payment/shipping IDs in storage.
	filter := func(expr, value string) {
		if value != "" {
			where = append(where, fmt.Sprintf("(%s) = $%d", expr, next))
			args = append(args, value)
			next++
		}
	}
	filter(`CASE WHEN o.settlement_reason='free_sample' THEN '无需收款' ELSE ps.name END`, q.PayStatus)
	filter(`CASE WHEN o.delivery_mode='customer_stock' THEN '无需发货' ELSE ss.name END`, q.ShipStatus)
	filter(employeeProcessFilter(r.schema, q.ProcessStatus), q.ProcessStatus)
	if after := q.After; after != nil {
		if after.Date == "" {
			where = append(where, fmt.Sprintf("(o.document_date IS NULL AND o.id < $%d)", next))
			args = append(args, after.ID)
		} else {
			where = append(where, fmt.Sprintf("(o.document_date IS NULL OR (o.document_date, o.id) < ($%d::date, $%d::bigint))", next, next+1))
			args = append(args, after.Date, after.ID)
		}
	}
	args = append(args, q.Limit+1)
	// Resolve proposed orders before checking ownership, searching, and sorting.
	// Only rows with a pending version need JSON expansion. Materializing the
	// page bounds the money and item calculations to the returned cards.
	query := fmt.Sprintf(`
		WITH versions AS (
			SELECT b AS content FROM %[1]s.orders b WHERE NULLIF(b.confirmation_pending, 'null'::jsonb) IS NULL
			UNION ALL
			SELECT proposed AS content FROM %[1]s.orders b
			CROSS JOIN LATERAL jsonb_populate_record(b,b.confirmation_pending->'order') proposed
			WHERE NULLIF(b.confirmation_pending, 'null'::jsonb) IS NOT NULL
		), page AS MATERIALIZED (
			SELECT v.content, COALESCE(c.name,'') customer
			FROM versions v CROSS JOIN LATERAL (SELECT (v.content).*) o
			LEFT JOIN %[1]s.customers c ON c.id=o.customer_id
			LEFT JOIN %[1]s.pay_statuses ps ON ps.id=o.pay_status_id
			LEFT JOIN %[1]s.ship_statuses ss ON ss.id=o.ship_status_id
			LEFT JOIN %[1]s.order_process_statuses ops ON ops.id=o.process_status_id
			WHERE %[2]s ORDER BY o.document_date DESC NULLS LAST, o.id DESC LIMIT $%[3]d
		), card_items AS (
			SELECT i.order_id,i.qty,i.product_id,i.product_kind FROM page p
			JOIN %[1]s.order_items i ON i.order_id=(p.content).id
			WHERE NULLIF((p.content).confirmation_pending, 'null'::jsonb) IS NULL
			UNION ALL
			SELECT i.order_id,i.qty,i.product_id,i.product_kind FROM page p
			CROSS JOIN LATERAL jsonb_to_recordset(NULLIF((p.content).confirmation_pending->'items','null'::jsonb))
			AS i(order_id bigint, qty numeric, product_id bigint, product_kind text)
		)
		SELECT o.id, COALESCE(to_char(o.document_date,'YYYY-MM-DD'),''),
			COALESCE(o.order_no,''), COALESCE(to_char(o.order_date,'YYYY-MM-DD'),''),p.customer,
			COALESCE(to_char(%[4]s,'FM999999999.00'),''),
			COALESCE(o.pay_status_id,0),
			CASE WHEN to_jsonb(o)->>'settlement_reason'='free_sample' THEN '无需收款' ELSE COALESCE(ps.name,'') END,
			COALESCE(o.ship_status_id,0),COALESCE(ss.name,''),%[5]s,
			COALESCE(to_jsonb(o)->>'delivery_mode','ship'),COALESCE(to_jsonb(o)->>'delivery_status',''),
			COALESCE(to_jsonb(o)->>'settlement_reason',''), COALESCE((to_jsonb(o)->>'prepayment_amount')::numeric,0)::text,
			COALESCE(to_jsonb(o)->>'confirmation_status','accepted'), COALESCE((to_jsonb(o)->>'confirmation_required')::boolean,false),
			(%[6]s)::float8,
			COALESCE((to_jsonb(o)->>'payment_voucher_asset_id')::bigint,0)>0,
			COALESCE(o.responsible_party_type,''), COALESCE(o.responsible_party_id,0), COALESCE(o.responsible_party_name,'')
		FROM page p CROSS JOIN LATERAL (SELECT (p.content).*) o
		LEFT JOIN %[1]s.pay_statuses ps ON ps.id=o.pay_status_id
		LEFT JOIN %[1]s.ship_statuses ss ON ss.id=o.ship_status_id
		LEFT JOIN %[1]s.order_process_statuses ops ON ops.id=o.process_status_id
		ORDER BY o.document_date DESC NULLS LAST, o.id DESC`,
		r.schema, strings.Join(where, " AND "), len(args), orderReceivableSQL("o"), orderProcessStatusExprForItems(r.schema, "card_items"), resolutionpg.SettledAmountSQL("o", "ps.name"))
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return salesapp.EmployeeOrderCardsPage{}, err
	}
	defer rows.Close()
	page := salesapp.EmployeeOrderCardsPage{Rows: make([]salesapp.EmployeeOrderCard, 0, q.Limit)}
	ids := make([]int64, 0, q.Limit)
	var tail salesapp.EmployeeOrderCursor
	for rows.Next() {
		if len(page.Rows) == q.Limit {
			page.Next = &tail
			break
		}
		var card salesapp.EmployeeOrderCard
		var settled float64
		var responsibleType, responsibleName string
		var responsibleID int64
		if err := rows.Scan(&card.ID, &tail.Date, &card.OrderNo, &card.OrderDate, &card.Customer, &card.GrandTotal, &card.PayStatusID, &card.PayStatus, &card.ShipStatusID, &card.ShipStatus, &card.ProcessStatus, &card.DeliveryMode, &card.DeliveryStatus, &card.SettlementReason, &card.PrepaymentAmount, &card.ConfirmationStatus, &card.ConfirmationRequired, &settled, &card.HasPaymentVoucher, &responsibleType, &responsibleID, &responsibleName); err != nil {
			return salesapp.EmployeeOrderCardsPage{}, err
		}
		card.CustomerHistoryOnly = customerHistoryOnly(scope, responsibleType, responsibleID)
		if card.CustomerHistoryOnly {
			card.ResponsibleName = responsibleName
		}
		total, _ := strconv.ParseFloat(card.GrandTotal, 64)
		card.PaidAmount, card.UnpaidAmount = salesdomain.OrderPaymentAmounts("", settled, total)
		tail.ID = card.ID
		page.Rows = append(page.Rows, card)
		ids = append(ids, card.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return salesapp.EmployeeOrderCardsPage{}, err
	}
	if q.After == nil {
		page.FilterOptions, err = r.employeeOrderFilterOptions(ctx)
		if err != nil {
			return salesapp.EmployeeOrderCardsPage{}, err
		}
	}
	progress, err := loadSalesProgress(ctx, r.pool, r.schema, ids)
	if err != nil {
		return salesapp.EmployeeOrderCardsPage{}, err
	}
	states, err := r.financeStates(ctx, ids)
	if err != nil {
		return salesapp.EmployeeOrderCardsPage{}, err
	}
	for i := range page.Rows {
		v := &page.Rows[i]
		v.FinanceReview = states[v.ID]
		if v.FinanceReview != nil {
			v.FinanceReview.ConfirmedBy = ""
		}
		financeDisplay(v.FinanceReview, v.GrandTotal, &v.PaidAmount, &v.UnpaidAmount)
		v.FulfillmentProgress = progress[v.ID]
		if v.FulfillmentProgress != nil && v.FulfillmentProgress.Production == "生产完成" {
			v.ProcessStatus = v.FulfillmentProgress.Production
		}
	}
	return page, nil
}

func employeeProcessFilter(schema, status string) string {
	if status != "待计划" {
		return "ops.name"
	}
	// A pre-pagination filter can inspect thousands of orders. Build a single
	// set of order IDs with demand from the current versions, instead of scanning
	// the item table for each order with no assigned status.
	demand := fmt.Sprintf(`o.id IN (
        SELECT DISTINCT oi_status.order_id
        FROM (
            SELECT i.order_id,i.qty,i.product_id,i.product_kind FROM %[1]s.order_items i
            JOIN %[1]s.orders base ON base.id=i.order_id
            WHERE NULLIF(base.confirmation_pending,'null'::jsonb) IS NULL
            UNION ALL
            SELECT proposed.id,i.qty,i.product_id,i.product_kind FROM %[1]s.orders proposed
            CROSS JOIN LATERAL jsonb_to_recordset(NULLIF(proposed.confirmation_pending->'items','null'::jsonb))
                AS i(qty numeric,product_id bigint,product_kind text)
            WHERE NULLIF(proposed.confirmation_pending,'null'::jsonb) IS NOT NULL
        ) oi_status
        LEFT JOIN %[1]s.products p_status ON p_status.id=oi_status.product_id
        WHERE %[2]s
    )`, schema, productionDemandItemSQL)
	return orderProcessStatusExprForDemand(schema, demand)
}

// Read the dictionaries in one round trip, even for an empty first page. Never
// infer available choices from a partial page of matching orders.
func (r Repository) employeeOrderFilterOptions(ctx context.Context) (*salesapp.EmployeeOrderFilterOptions, error) {
	var opts salesapp.EmployeeOrderFilterOptions
	err := r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT
        ARRAY(SELECT name FROM %[1]s.pay_statuses WHERE name<>'' GROUP BY name ORDER BY min(id)),
        ARRAY(SELECT name FROM %[1]s.ship_statuses WHERE name<>'' GROUP BY name ORDER BY min(id)),
        ARRAY(SELECT name FROM %[1]s.order_process_statuses WHERE active AND name<>'' GROUP BY name ORDER BY min(sort),min(id))`, r.schema)).
		Scan(&opts.PayStatuses, &opts.ShipStatuses, &opts.ProcessStatuses)
	if err != nil {
		return nil, err
	}
	withLabel := func(names []string, name string) []string {
		if slices.Contains(names, name) {
			return names
		}
		return append(names, name)
	}
	opts.PayStatuses = withLabel(opts.PayStatuses, "无需收款")
	opts.ShipStatuses = withLabel(opts.ShipStatuses, "无需发货")
	opts.ProcessStatuses = withLabel(opts.ProcessStatuses, "待计划")
	return &opts, nil
}
