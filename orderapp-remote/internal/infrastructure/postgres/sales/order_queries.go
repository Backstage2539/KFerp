package sales

import (
	"context"
	"fmt"
	"log"
	"orderapp/internal/infrastructure/postgres/orderconfirmation"
	resolutionpg "orderapp/internal/infrastructure/postgres/orderresolution"
	"strconv"
	"strings"
	"time"

	salesapp "orderapp/internal/application/sales"
	salesdomain "orderapp/internal/domain/sales"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func (r Repository) ListOrders(ctx context.Context, query salesapp.OrderListQuery) (salesapp.OrderListResult, error) {
	startedAt := time.Now()
	var result salesapp.OrderListResult
	var hasPending bool
	// Read all four dropdowns and schema capability in one round trip. Older
	// installations without confirmation snapshots only have accepted orders.
	err := r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT
		COALESCE((SELECT jsonb_agg(jsonb_build_object('id',id,'name',name) ORDER BY id) FROM %[1]s.order_types),'[]'),
		COALESCE((SELECT jsonb_agg(jsonb_build_object('id',id,'name',name) ORDER BY id) FROM %[1]s.pay_statuses),'[]'),
		COALESCE((SELECT jsonb_agg(jsonb_build_object('id',id,'name',name) ORDER BY id) FROM %[1]s.ship_statuses),'[]'),
		COALESCE((SELECT jsonb_agg(jsonb_build_object('id',id,'name',name) ORDER BY sort,id) FROM %[1]s.order_process_statuses WHERE active),'[]'),
		`+hasOrderProposalsSQL, r.schema), r.schema+".orders").Scan(
		&result.OrderTypes, &result.PayStatuses, &result.ShipStatuses, &result.ProcessStatuses, &hasPending)
	if err != nil {
		return salesapp.OrderListResult{}, err
	}
	logSlowOrdersStage("options", startedAt, len(result.OrderTypes))
	startedAt = time.Now()
	versions := orderListVersions(r.schema, query, hasPending)
	if query.OrderKind == "processing" || query.OrderKind == "all" && processingMatchesFilters(query) {
		if err := r.listWithProcessing(ctx, query, versions, &result); err != nil {
			return salesapp.OrderListResult{}, err
		}
		logSlowOrdersStage("mixed list", startedAt, len(result.Rows))
		return result, nil
	}
	rows, hasNext, err := r.salesOrderPage(ctx, query, versions)
	if err != nil {
		return salesapp.OrderListResult{}, err
	}
	logSlowOrdersStage("list", startedAt, len(rows))
	startedAt = time.Now()
	summary, err := fetchOrdersSummary(ctx, r.pool, r.schema, query, versions, true)
	if err != nil {
		return salesapp.OrderListResult{}, err
	}
	logSlowOrdersStage("summary", startedAt, summary.Orders)
	result.Rows, result.Summary, result.HasNext = rows, summary, hasNext
	return result, nil
}

func (r Repository) salesOrderPage(ctx context.Context, query salesapp.OrderListQuery, versions string) ([]salesapp.OrderRow, bool, error) {
	rows, hasNext, err := fetchOrderPage(ctx, r.pool, r.schema, query, versions)
	if err != nil {
		return nil, false, err
	}
	ids := make([]int64, len(rows))
	var fulfillmentIDs []int64
	// The customer-facing API keeps its existing fulfillment scope. Only staff
	// can see these additional badges on the main and personal order lists.
	includeBills := strings.TrimSpace(query.Scope) == "fulfillment" || (!query.CustomerView && query.FulfillmentEmployeeID == 0)
	for i, row := range rows {
		ids[i] = row.ID
		if includeBills && (row.DeliveryMode == "customer_stock" || row.PortalServiceCode == "direct_ship" ||
			row.PortalServiceCode == "processing_ship" || row.PortalServiceCode == "product_order") {
			fulfillmentIDs = append(fulfillmentIDs, row.ID)
		}
	}
	bills, err := r.fulfillmentBillStatuses(ctx, fulfillmentIDs)
	if err != nil {
		return nil, false, err
	}
	states, err := r.financeStates(ctx, ids)
	if err != nil {
		return nil, false, err
	}
	for i := range rows {
		v := &rows[i]
		v.FinanceReview = states[v.ID]
		v.FulfillmentBillStatus = bills[v.ID]
		financeDisplay(v.FinanceReview, v.GrandTotal, &v.PaidAmount, &v.UnpaidAmount)
	}
	return rows, hasNext, nil
}

func logSlowOrdersStage(stage string, startedAt time.Time, rows int) {
	duration := time.Since(startedAt)
	if duration < 500*time.Millisecond {
		return
	}
	log.Printf("slow orders query stage=%s duration_ms=%d rows=%d", stage, duration.Milliseconds(), rows)
}

func (r Repository) ListOrderAuditLogs(ctx context.Context, orderID int64, limit int) ([]salesapp.AuditRow, error) {
	if limit <= 0 {
		limit = 50
	}

	payMap, _ := fetchOrderIDNameMap(ctx, r.pool, fmt.Sprintf("SELECT id, name FROM %s.pay_statuses", r.schema))
	shipMap, _ := fetchOrderIDNameMap(ctx, r.pool, fmt.Sprintf("SELECT id, name FROM %s.ship_statuses", r.schema))

	sql := fmt.Sprintf(`
		SELECT
			to_char(changed_at,'YYYY-MM-DD HH24:MI:SS') AS changed_at,
			actor, field, old_value, new_value
		FROM %s.order_audit_logs
		WHERE order_id=$1
		ORDER BY id DESC
		LIMIT $2
	`, r.schema)
	rows, err := r.pool.Query(ctx, sql, orderID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]salesapp.AuditRow, 0)
	for rows.Next() {
		var row salesapp.AuditRow
		if err := rows.Scan(&row.ChangedAt, &row.Actor, &row.Field, &row.OldValue, &row.NewValue); err != nil {
			return nil, err
		}
		switch row.Field {
		case "pay_status_id":
			row.OldValue = auditIDTextToLabel(row.OldValue, payMap)
			row.NewValue = auditIDTextToLabel(row.NewValue, payMap)
		case "ship_status_id":
			row.OldValue = auditIDTextToLabel(row.OldValue, shipMap)
			row.NewValue = auditIDTextToLabel(row.NewValue, shipMap)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

const hasOrderProposalsSQL = `EXISTS(SELECT 1 FROM pg_attribute
	WHERE attrelid=$1::regclass AND attname='confirmation_pending' AND NOT attisdropped)`

// Use the same version for ownership, filtering, pagination and the count.
// Most orders have no proposal and can be read directly. For a pending edit,
// populate the composite once, rather than once per projected column.
func orderListVersions(schema string, query salesapp.OrderListQuery, hasPending bool) string {
	if !hasPending {
		return fmt.Sprintf("WITH versions AS (SELECT b.*,NULL::jsonb AS confirmation_pending FROM %s.orders b)", schema)
	}
	byID := ""
	if query.OrderID > 0 && query.MatchedOrderIDs == nil {
		byID = " AND b.id=$1"
	}
	return fmt.Sprintf(`WITH versions AS (
		SELECT b.* FROM %[1]s.orders b
		WHERE NULLIF(b.confirmation_pending,'null'::jsonb) IS NULL%[2]s
		UNION ALL
		SELECT proposed.* FROM %[1]s.orders b
		CROSS JOIN LATERAL jsonb_populate_record(b,COALESCE(b.confirmation_pending->'order','{}'::jsonb)) proposed
		WHERE NULLIF(b.confirmation_pending,'null'::jsonb) IS NOT NULL%[2]s
	)`, schema, byID)
}

func fetchOrders(ctx context.Context, pool *pgxpool.Pool, schema string, query salesapp.OrderListQuery) ([]salesapp.OrderRow, bool, error) {
	var hasPending bool
	if err := pool.QueryRow(ctx, "SELECT "+hasOrderProposalsSQL, schema+".orders").Scan(&hasPending); err != nil {
		return nil, false, err
	}
	return fetchOrderPage(ctx, pool, schema, query, orderListVersions(schema, query, hasPending))
}

func fetchOrderPage(ctx context.Context, pool *pgxpool.Pool, schema string, query salesapp.OrderListQuery, versions string) ([]salesapp.OrderRow, bool, error) {
	where, args, nextArg, err := filteredOrderListWhere(ctx, pool, schema, query)
	if err != nil {
		return nil, false, err
	}

	wsql := ""
	if len(where) > 0 {
		wsql = "WHERE " + strings.Join(where, " AND ")
	}

	args = append(args, query.Limit+1, query.Offset)
	limitArg := nextArg
	offsetArg := nextArg + 1

	// Only the waiting-for-stock filter needs to inspect items before paging.
	// Project the display items once for the page, including pending edits.
	pageSQL := versions + fmt.Sprintf(`, page AS MATERIALIZED (
		SELECT o.* FROM versions o
		LEFT JOIN %[1]s.customers c ON c.id=o.customer_id
		%[2]s
		ORDER BY o.document_date DESC NULLS LAST, o.id DESC
		LIMIT $%[3]d OFFSET $%[4]d
	), page_items AS MATERIALIZED (
		SELECT i.order_id,i.qty,i.product_id,i.product_kind FROM page p
		JOIN %[1]s.order_items i ON i.order_id=p.id
		WHERE NULLIF(p.confirmation_pending,'null'::jsonb) IS NULL
		UNION ALL
		SELECT p.id,i.qty,i.product_id,i.product_kind FROM page p
		CROSS JOIN LATERAL jsonb_to_recordset(NULLIF(p.confirmation_pending->'items','null'::jsonb))
			AS i(qty numeric,product_id bigint,product_kind text)
	)`, schema, orderconfirmation.CurrentRead(wsql, schema), limitArg, offsetArg)
	sql := pageSQL + fmt.Sprintf(`
		SELECT
			o.id,
			COALESCE(o.order_no,'') AS order_no,
			COALESCE(to_char(o.document_date, 'YYYY-MM-DD'), to_char(o.order_date, 'YYYY-MM-DD'), '') AS document_date,
			COALESCE(to_char(o.order_date, 'YYYY-MM-DD'), '') AS order_date,
			COALESCE(o.customer_id,0) AS customer_id,
			COALESCE(c.name, '') AS customer,
			COALESCE(o.responsible_party_type, '') AS responsible_party_type,
			COALESCE(o.responsible_party_id, 0) AS responsible_party_id,
			COALESCE(o.responsible_party_name, '') AS responsible_party_name,
			COALESCE(to_char(o.total_amount, 'FM999999999.00'), '') AS total_amount,
			COALESCE(to_char(o.shipping_amount, 'FM999999999.00'), '') AS shipping_amount,
			COALESCE(to_char(o.discount_amount, 'FM999999999.00'), '') AS discount_amount,
			COALESCE(to_char(%s, 'FM999999999.00'), '') AS grand_total,
			COALESCE(o.express_fee, '') AS express_fee,
			COALESCE(to_char(o.outsource_material_fee, 'FM999999999.00'), '') AS outsource_material_fee,
			COALESCE(to_char(o.outsource_roast_fee, 'FM999999999.00'), '') AS outsource_roast_fee,
			COALESCE(to_char(o.outsource_packaging_fee, 'FM999999999.00'), '') AS outsource_packaging_fee,
			COALESCE(to_char(o.outsource_manual_fee, 'FM999999999.00'), '') AS outsource_manual_fee,
			COALESCE(to_char(o.outsource_tax_fee, 'FM999999999.00'), '') AS outsource_tax_fee,
			COALESCE(o.other_fee,0)::numeric(12,2)::text, COALESCE(o.other_fee_note,''),
 COALESCE(to_char(o.outsource_other_fee, 'FM999999999.00'), '') AS outsource_other_fee,
			COALESCE(to_char(o.outsource_total_fee, 'FM999999999.00'), '') AS outsource_total_fee,
			COALESCE(ot.name, '') AS order_type,
			CASE WHEN COALESCE(to_jsonb(o)->>'settlement_reason','')='free_sample' THEN '无需收款' ELSE COALESCE(ps.name, '') END AS pay_status,
 COALESCE(to_jsonb(o)->>'settlement_reason','') AS settlement_reason,
			COALESCE(o.payment_method, '') AS payment_method,
			COALESCE((to_jsonb(o)->>'payment_voucher_asset_id')::bigint,0)>0,
			COALESCE((to_jsonb(o)->>'prepayment_amount')::numeric,0)::text AS prepayment_amount,
			COALESCE(ss.name, '') AS ship_status,
			%s AS ship_tracking_no,
            COALESCE(o.ship_method,'') AS ship_method,
			`+orderReceiverNameSQL+` AS receiver_name,
			CASE WHEN o.portal_service_code IN ('direct_ship','product_order','processing_ship') THEN COALESCE(o.receiver_phone,'') ELSE COALESCE(NULLIF(o.receiver_phone,''), c.phone, '') END AS receiver_phone,
			`+orderReceiverAddressSQL+` AS receiver_address,
			COALESCE(o.receiver_company, '') AS receiver_company,
			COALESCE(o.portal_service_code,'') AS portal_service_code,
			COALESCE(o.source_warehouse,'') AS source_warehouse,
			COALESCE(to_jsonb(o)->>'delivery_mode','ship'),
			COALESCE(to_jsonb(o)->>'delivery_warehouse_code',''),
			COALESCE(to_jsonb(o)->>'delivery_status',''),
			COALESCE(to_jsonb(o)->>'fulfillment_mode',''),
			COALESCE(NULLIF(ship_sender.sender_id,0), NULLIF(o.sender_id,0), 0) AS sender_id,
			COALESCE(sender.sender_label, '') AS sender_label,
			COALESCE(sender.sender_name, '') AS sender_name,
			%s AS process_status,
			COALESCE((
				SELECT string_agg(DISTINCT COALESCE(NULLIF(oi_kind.product_kind,''), NULLIF(p_kind.product_kind,''), 'roasted'), ',' ORDER BY COALESCE(NULLIF(oi_kind.product_kind,''), NULLIF(p_kind.product_kind,''), 'roasted'))
				FROM page_items oi_kind
				LEFT JOIN %s.products p_kind ON p_kind.id=oi_kind.product_id
				WHERE oi_kind.order_id=o.id AND oi_kind.qty>0
			), '') AS product_kind_summary,
			COALESCE((SELECT al.actor FROM %s.order_audit_logs al WHERE al.order_id=o.id ORDER BY al.id ASC LIMIT 1), '未知') AS created_by_employee,
			COALESCE(o.order_type_id,0) AS order_type_id,
			COALESCE(o.pay_status_id,0) AS pay_status_id,
			COALESCE(o.ship_status_id,0) AS ship_status_id,
			COALESCE(o.process_status_id,0) AS process_status_id,
			COALESCE(o.notes,'') AS notes,
			o.is_void,COALESCE(to_jsonb(o)->>'resolution_status','open'),COALESCE((to_jsonb(o)->>'fulfillment_paused')::boolean,false),
			COALESCE(oi.status,'') AS invoice_status,
			COALESCE(ia.filename,'') AS invoice_filename,
			COALESCE(ia.object_key,'') AS invoice_object_key, COALESCE(to_jsonb(o)->>'confirmation_status','accepted'), COALESCE((to_jsonb(o)->>'confirmation_required')::boolean,false), (`+resolutionpg.SettledAmountSQL("o", "ps.name")+`)::float8
		FROM page o
		LEFT JOIN %s.customers c ON c.id = o.customer_id
		LEFT JOIN %s.order_types ot ON ot.id = o.order_type_id
		LEFT JOIN %s.pay_statuses ps ON ps.id = o.pay_status_id
		LEFT JOIN %s.ship_statuses ss ON ss.id = o.ship_status_id
		LEFT JOIN %s.order_process_statuses ops ON ops.id = o.process_status_id
		LEFT JOIN %s.order_invoices oi ON oi.order_id = o.id
		LEFT JOIN %s.sales_order_assets ia ON ia.id = oi.invoice_asset_id
		LEFT JOIN LATERAL (
			SELECT COALESCE(oso.sender_id, os.sender_id, 0) AS sender_id
			FROM %s.order_shipment_orders oso
			JOIN %s.order_shipments os ON os.id=oso.shipment_id
			WHERE oso.order_id=o.id
			ORDER BY os.created_at DESC, oso.id DESC
			LIMIT 1
		) ship_sender ON true
		LEFT JOIN %s.sender_settings sender ON sender.id=ship_sender.sender_id
		ORDER BY o.document_date DESC NULLS LAST, o.id DESC
	`, orderReceivableSQL("o"), orderTrackingSummaryExpr(schema, "o"), orderProcessStatusExprForItems(schema, "page_items"), schema, schema, schema, schema, schema, schema, schema, schema, schema, schema, schema, schema)

	dbRows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, false, err
	}
	defer dbRows.Close()

	out := make([]salesapp.OrderRow, 0)
	for dbRows.Next() {
		var r salesapp.OrderRow
		var invoiceObjectKey string
		var settled float64
		if err := dbRows.Scan(&r.ID, &r.OrderNo, &r.DocumentDate, &r.OrderDate, &r.CustomerID, &r.Customer, &r.ResponsibleType, &r.ResponsibleID, &r.ResponsibleName, &r.TotalAmount, &r.ShippingAmount, &r.DiscountAmount, &r.GrandTotal, &r.ExpressFee, &r.OutsourceMaterialFee, &r.OutsourceRoastFee, &r.OutsourcePackagingFee, &r.OutsourceManualFee, &r.OutsourceTaxFee, &r.OtherFee, &r.OtherFeeNote, &r.OutsourceOtherFee, &r.OutsourceTotalFee, &r.OrderType, &r.PayStatus, &r.SettlementReason, &r.PaymentMethod, &r.HasPaymentVoucher, &r.PrepaymentAmount, &r.ShipStatus, &r.ShipTrackingNo, &r.ShipMethod, &r.ReceiverName, &r.ReceiverPhone, &r.ReceiverAddress, &r.ReceiverCompany, &r.PortalServiceCode, &r.SourceWarehouse, &r.DeliveryMode, &r.DeliveryWarehouseCode, &r.DeliveryStatus, &r.FulfillmentMode, &r.SenderID, &r.SenderLabel, &r.SenderName, &r.ProcessStatus, &r.ProductKindSummary, &r.CreatedByEmployee, &r.OrderTypeID, &r.PayStatusID, &r.ShipStatusID, &r.ProcessStatusID, &r.Notes, &r.IsVoid, &r.ResolutionStatus, &r.FulfillmentPaused, &r.InvoiceStatus, &r.InvoiceFilename, &invoiceObjectKey, &r.ConfirmationStatus, &r.ConfirmationRequired, &settled); err != nil {
			return nil, false, err
		}
		grand, _ := strconv.ParseFloat(r.GrandTotal, 64)
		r.CustomerHistoryOnly = customerHistoryOnly(query, r.ResponsibleType, r.ResponsibleID)
		r.PaidAmount, r.UnpaidAmount = salesdomain.OrderPaymentAmounts("", settled, grand)
		r.InvoiceFileURL = salesOrderAssetURL(invoiceObjectKey)
		out = append(out, r)
	}
	if err := dbRows.Err(); err != nil {
		return nil, false, err
	}

	hasNext := false
	if len(out) > query.Limit {
		hasNext = true
		out = out[:query.Limit]
	}
	if len(out) == 0 {
		return out, hasNext, nil
	}
	ids := make([]int64, 0, len(out))
	for _, row := range out {
		ids = append(ids, row.ID)
	}
	// Compiling the stock allocation checks costs more than executing them
	// for a page of orders. Scope the setting to this read, even on error.
	err = pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL jit = off"); err != nil {
			return err
		}
		progress, err := loadSalesProgress(ctx, tx, schema, ids)
		if err != nil {
			return err
		}
		for i := range out {
			out[i].FulfillmentProgress = progress[out[i].ID]
			if v := out[i].FulfillmentProgress; v != nil && v.Production == "生产完成" && out[i].ProcessStatusID == 0 {
				out[i].ProcessStatus = v.Production
			}
		}
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	if err := populateOrderTypeSummaries(ctx, pool, schema, out); err != nil {
		return nil, false, err
	}
	return out, hasNext, nil
}

func orderProcessStatusExpr(schema string) string {
	return orderProcessStatusExprForItems(schema, schema+".order_items")
}

const productionDemandItemSQL = `oi_status.qty>0
    AND COALESCE(oi_status.product_id,0) > 0
    AND COALESCE(NULLIF(oi_status.product_kind,''), NULLIF(p_status.product_kind,''), 'roasted_bean') IN ('roasted_bean','roasted','drip_bag','instant_coffee')`

func orderProcessStatusExprForItems(schema, itemRelation string) string {
	demand := fmt.Sprintf(`EXISTS (
        SELECT 1
        FROM %[2]s oi_status
        LEFT JOIN %[1]s.products p_status ON p_status.id=oi_status.product_id
        WHERE oi_status.order_id=o.id AND %[3]s
    )`, schema, itemRelation, productionDemandItemSQL)
	return orderProcessStatusExprForDemand(schema, demand)
}

func orderProcessStatusExprForDemand(schema, demand string) string {
	return fmt.Sprintf(`COALESCE(NULLIF(ops.name,''), CASE
        WHEN %[2]s AND NOT EXISTS (
            SELECT 1 FROM %[1]s.ship_statuses ss_status
            WHERE ss_status.id=o.ship_status_id
              AND ss_status.name LIKE '%%已发货%%'
        )
        THEN '待计划'
        ELSE ''
    END)`, schema, demand)
}

func fetchOrderIDNameMap(ctx context.Context, pool *pgxpool.Pool, sqlstr string) (map[int64]string, error) {
	rows, err := pool.Query(ctx, sqlstr)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[int64]string{}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		m[id] = name
	}
	return m, rows.Err()
}

func auditIDTextToLabel(v *string, labels map[int64]string) *string {
	if v == nil {
		return nil
	}
	id, err := strconv.ParseInt(strings.TrimSpace(*v), 10, 64)
	if err != nil || id <= 0 {
		return v
	}
	label, ok := labels[id]
	if !ok {
		return v
	}
	return &label
}

func fetchOrdersSummary(ctx context.Context, pool *pgxpool.Pool, schema string, query salesapp.OrderListQuery, versions string, countSales bool) (salesapp.OrdersSummary, error) {
	where, args, _, err := filteredOrderListWhere(ctx, pool, schema, query)
	if err != nil {
		return salesapp.OrdersSummary{}, err
	}
	wsql := ""
	if len(where) > 0 {
		wsql = "WHERE " + strings.Join(where, " AND ")
	}

	// Accounting uses accepted orders. Share one JSON conversion between the
	// legacy-compatible money expressions instead of serializing every column
	// on every row repeatedly. OFFSET 0 keeps the lateral projection intact.
	attrs := func(expr string) string { return strings.ReplaceAll(expr, "to_jsonb(o)", "fields.attrs") }
	sql := fmt.Sprintf(`
		SELECT COALESCE(to_char(COALESCE(SUM(%s),0), 'FM999999999999990.00'), '0.00') AS total_amount,
		       COALESCE(to_char(COALESCE(SUM(%s),0), 'FM999999999999990.00'), '0.00') AS paid_amount,
		       COALESCE(to_char(COALESCE(SUM(%s),0), 'FM999999999999990.00'), '0.00') AS pending_settlement_amount
		FROM %s.orders o
		LEFT JOIN %s.customers c ON c.id = o.customer_id
		LEFT JOIN %s.pay_statuses ps ON ps.id=o.pay_status_id
		CROSS JOIN LATERAL (SELECT to_jsonb(o) AS attrs OFFSET 0) fields
		%s
	`, attrs(orderReceivableSQL("o")), attrs(resolutionpg.CashAmountSQL("o", "ps.name")), attrs(resolutionpg.DueAmountSQL("o", "ps.name")), schema, schema, schema, attrs(wsql))

	if includeCustomerOrderHistory(query) {
		// A pending edit can point to a different customer. Count accepted
		// money only when both the accepted and displayed rows are in scope.
		sql = versions + sql + fmt.Sprintf(` AND o.id IN (
			SELECT o.id FROM versions o LEFT JOIN %s.customers c ON c.id=o.customer_id %s
		)`, schema, orderconfirmation.CurrentRead(wsql, schema))
	}
	var s salesapp.OrdersSummary
	if err := pool.QueryRow(ctx, sql, args...).Scan(&s.TotalAmount, &s.PaidAmount, &s.PendingSettlementAmount); err != nil {
		return salesapp.OrdersSummary{}, err
	}
	if !countSales {
		return s, nil
	}
	countSQL := versions + fmt.Sprintf(
		" SELECT count(*)::int,count(distinct o.customer_id)::int FROM versions o LEFT JOIN %s.customers c ON c.id=o.customer_id %s",
		schema, orderconfirmation.CurrentRead(wsql, schema))
	if err := pool.QueryRow(ctx, countSQL, args...).Scan(&s.Orders, &s.Customers); err != nil {
		return salesapp.OrdersSummary{}, err
	}
	return s, nil
}

// Keep the displayed and searchable receiver identical. A fulfillment order
// with missing shipping information must not inherit the account's address.
const orderReceiverNameSQL = `CASE WHEN o.portal_service_code IN ('direct_ship','product_order','processing_ship') THEN COALESCE(o.receiver_name,'') ELSE COALESCE(NULLIF(o.receiver_name,''), NULLIF(c.contact,''), c.name, '') END`
const orderReceiverAddressSQL = `CASE WHEN o.portal_service_code IN ('direct_ship','product_order','processing_ship') THEN COALESCE(o.receiver_address,'') ELSE COALESCE(NULLIF(o.receiver_address,''), c.address, '') END`

type orderSearchView int

const (
	employeeOrders orderSearchView = iota
	customerOrders
	financeOrders
)

var orderSearchEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func orderKeywordSQL(schema, q string, view orderSearchView, args []any) (string, []any) {
	if q == "" {
		return "TRUE", args
	}
	pattern := "%" + orderSearchEscaper.Replace(q) + "%"
	args = append(args, pattern)
	text := fmt.Sprintf(`o.order_no ILIKE $%[1]d OR c.name ILIKE $%[1]d
        OR (`+orderReceiverNameSQL+`) ILIKE $%[1]d OR (`+orderReceiverAddressSQL+`) ILIKE $%[1]d`, len(args))
	if view != financeOrders {
		text += fmt.Sprintf(` OR o.responsible_party_name ILIKE $%[1]d OR o.ship_tracking_no ILIKE $%[1]d OR EXISTS (
            SELECT 1 FROM %[2]s.order_shipping_trackings ost WHERE ost.order_id=o.id AND ost.tracking_no ILIKE $%[1]d
        )`, len(args), schema)
	}
	if cents, ok := orderSearchCents(q); ok {
		args = append(args, cents)
		text += fmt.Sprintf(` OR round((%s)*100)=$%d::bigint`, orderReceivableSQL("o"), len(args))
		if view != customerOrders {
			// Zero is meaningful only when explicitly confirmed. Default-zero
			// payment fields do not constitute a payment record.
			text += fmt.Sprintf(`
                OR o.finance_actual_cents=$%[1]d
                OR round(NULLIF(o.prepayment_amount,0)*100)=$%[1]d
                OR round(NULLIF(COALESCE(o.payment_goods_amount,0)+COALESCE(o.payment_shipping_amount,0),0)*100)=$%[1]d
                OR o.id IN (%[2]s)`, len(args), orderReceiptAmountMatches(schema, len(args)))
		}
	}
	return "(" + text + ")", args
}

func filteredOrderListWhere(ctx context.Context, pool *pgxpool.Pool, schema string, query salesapp.OrderListQuery) ([]string, []any, int, error) {
	var ids []int64
	if query.ShipReadyOnly || query.UnproducedOnly || query.ProcessStatusID > 0 {
		var err error
		ids, err = (Repository{pool: pool, schema: schema}).historicalOrderIDs(ctx, query.ShipReadyOnly)
		if err != nil {
			return nil, nil, 0, err
		}
	}
	clauses, args, next := orderListWhereWithCredit(schema, query, ids)
	return clauses, args, next, nil
}

func orderListWhere(schema string, query salesapp.OrderListQuery) ([]string, []any, int) {
	return orderListWhereWithCredit(schema, query, nil)
}

func includeCustomerOrderHistory(query salesapp.OrderListQuery) bool {
	return query.IncludeCustomerOrders && query.EmployeeID > 0 && strings.TrimSpace(query.Scope) == "mine"
}

// Only use on rows already filtered by orderListWhere. The original employee
// retains their existing access even when they also manage this customer.
func customerHistoryOnly(query salesapp.OrderListQuery, responsibleType string, responsibleID int64) bool {
	return includeCustomerOrderHistory(query) && (responsibleType != "employee" || responsibleID != query.EmployeeID)
}

func orderListWhereWithCredit(schema string, query salesapp.OrderListQuery, recovered []int64) ([]string, []any, int) {
	where := make([]string, 0)
	if query.UnproducedOnly || query.ShipReadyOnly {
		where = append(where, "COALESCE(to_jsonb(o)->>'confirmation_status','accepted')='accepted'")
	}
	args := make([]any, 0)
	argn := 1

	if query.MatchedOrderIDs != nil {
		where = append(where, fmt.Sprintf("o.id = ANY($%d::bigint[])", argn))
		args = append(args, query.MatchedOrderIDs)
		argn++
	}
	if query.OrderID > 0 {
		where = append(where, fmt.Sprintf("o.id = $%d", argn))
		args = append(args, query.OrderID)
		argn++
	}
	if q := strings.TrimSpace(query.Q); q != "" {
		view := employeeOrders
		if query.CustomerView || query.FulfillmentEmployeeID > 0 {
			view = customerOrders
		}
		var clause string
		clause, args = orderKeywordSQL(schema, q, view, args)
		where = append(where, clause)
		argn = len(args) + 1
	}
	if query.CustomerID > 0 {
		where = append(where, fmt.Sprintf("o.customer_id = $%d", argn))
		args = append(args, query.CustomerID)
		argn++
	}
	switch strings.TrimSpace(query.Scope) {
	case "mine":
		if query.EmployeeID > 0 {
			mine := fmt.Sprintf("o.responsible_party_type='employee' AND o.responsible_party_id=$%d", argn)
			if includeCustomerOrderHistory(query) {
				mine = fmt.Sprintf("((%s) OR (c.active=true AND c.responsible_employee_id=$%d AND o.is_void=false))", mine, argn)
			}
			where = append(where, mine)
			args = append(args, query.EmployeeID)
			argn++
		} else {
			where = append(where, "1=0")
		}
	case "fulfillment":
		where = append(where, "(o.portal_service_code IN ('direct_ship','processing_ship','product_order') OR COALESCE(to_jsonb(o)->>'delivery_mode','')='customer_stock')")
		if query.FulfillmentEmployeeID <= 0 {
			// Internal historical reads keep the customer identity boundary but do not
			// depend on currently enabled customer capabilities. External bindings below
			// retain their original capability and login checks.
			where = append(where, "c.active=true")
			break
		}
		employeeBindingClause := ""
		if query.FulfillmentEmployeeID > 0 {
			employeeBindingClause = fmt.Sprintf("AND b.employee_id=$%d", argn)
			args = append(args, query.FulfillmentEmployeeID)
			argn++
		}
		where = append(where, fmt.Sprintf(`EXISTS (
				SELECT 1 FROM %[1]s.customer_erp_user_bindings b
				JOIN %[1]s.company_employees e ON e.id=b.employee_id
				LEFT JOIN %[1]s.employee_login_passwords lp ON lp.employee_id=e.id
				JOIN %[1]s.customer_portal_profiles p ON p.customer_id=b.customer_id AND p.enabled=true
				WHERE b.customer_id=o.customer_id AND b.status='active'
				  AND e.active=true
				  AND e.account_type='channel_customer'
				  AND COALESCE(lp.login_disabled,false)=false
				  %[2]s
				  AND (
				      (
				          p.capability_template_key IN ('processing_fulfillment','public_sku_direct_ship','channel_direct_ship')
				          AND NOT EXISTS (
				              SELECT 1 FROM %[1]s.customer_capability_templates inactive_template
				              WHERE inactive_template.template_key=p.capability_template_key
				                AND inactive_template.active=false
				          )
				      )
				      OR EXISTS (
				          SELECT 1 FROM %[1]s.customer_capability_templates active_template
				          WHERE active_template.template_key=p.capability_template_key
				            AND active_template.active=true
				            AND (jsonb_array_length(active_template.erp_permissions)>0 OR jsonb_array_length(active_template.erp_view_keys)>0)
				      )
				  )
			)`, schema, employeeBindingClause))
	}
	if query.FulfillmentQueue != "" {
		where = append(where, FulfillmentQueuePredicate(schema, query.FulfillmentQueue))
	}
	if query.PayStatusID > 0 {
		where = append(where, fmt.Sprintf("COALESCE(o.pay_status_id,0) = $%d", argn))
		args = append(args, query.PayStatusID)
		argn++
	}
	if query.ShipStatusID > 0 {
		where = append(where, fmt.Sprintf("COALESCE(o.ship_status_id,0) = $%d", argn))
		args = append(args, query.ShipStatusID)
		argn++
	}
	if query.ProcessStatusID > 0 {
		expr := fmt.Sprintf("COALESCE(o.process_status_id,0) = $%d", argn)
		args = append(args, query.ProcessStatusID)
		argn++
		if len(recovered) > 0 {
			expr = fmt.Sprintf("(%s OR (o.process_status_id IS NULL AND o.id=ANY($%d::bigint[]) AND EXISTS (SELECT 1 FROM %s.order_process_statuses ps WHERE ps.id=$%d AND ps.name='生产完成')))", expr, argn, schema, argn-1)
			args = append(args, recovered)
			argn++
		}
		where = append(where, expr)
	}
	if query.UnproducedOnly {
		where = append(where, "COALESCE(o.process_status_id,0) IN (0,1,2)")
		if len(recovered) > 0 {
			where = append(where, fmt.Sprintf("NOT (o.id=ANY($%d::bigint[]))", argn))
			args = append(args, recovered)
			argn++
		}
	}
	if query.CompletedOnly {
		where = append(where, "COALESCE(o.pay_status_id,0)=2 AND (COALESCE(o.ship_status_id,0) IN (3,4) OR (to_jsonb(o)->>'delivery_mode'='customer_stock' AND to_jsonb(o)->>'delivery_status'='received'))")
	}
	if query.ShipReadyOnly {
		where = append(where, "COALESCE(to_jsonb(o)->>'delivery_mode','ship')<>'customer_stock'")
		ready, extra := shipReadyPredicate(schema, argn, recovered)
		where = append(where, ready)
		args = append(args, extra...)
		argn += len(extra)
		where = append(where, fmt.Sprintf("NOT EXISTS (SELECT 1 FROM %s.ship_statuses ss WHERE ss.id=o.ship_status_id AND ss.name LIKE '%%已发货%%')", schema))
	}
	if from := strings.TrimSpace(query.From); from != "" {
		where = append(where, fmt.Sprintf("o.order_date >= $%d", argn))
		args = append(args, from)
		argn++
	}
	if to := strings.TrimSpace(query.To); to != "" {
		where = append(where, fmt.Sprintf("o.order_date <= $%d", argn))
		args = append(args, to)
		argn++
	}

	switch strings.TrimSpace(query.Void) {
	case "void":
		where = append(where, "o.is_void = true")
	case "all":
	default:
		where = append(where, "o.is_void = false")
	}
	return where, args, argn
}

func fetchOrderOptions(ctx context.Context, pool *pgxpool.Pool, sqlstr string) ([]salesapp.Option, error) {
	rows, err := pool.Query(ctx, sqlstr)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]salesapp.Option, 0)
	for rows.Next() {
		var o salesapp.Option
		if err := rows.Scan(&o.ID, &o.Name); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
