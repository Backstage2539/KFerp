package sales

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/sales"
	"orderapp/internal/domain/shippingreturn"
	pg "orderapp/internal/infrastructure/postgres"
	"orderapp/internal/infrastructure/postgres/freight"
	"orderapp/internal/infrastructure/postgres/orderreview"
)

// Date corrections do not reprice an order, rebuild its fulfillment request,
// or replay shipment, allocation and receipt side effects.
func (r Repository) UpdateOrderDate(ctx context.Context, c app.UpdateOrderDateCommand) (string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	// Match the order of locks used for shipping corrections and month closing.
	if err = freight.LockOrderFreight(ctx, tx); err != nil {
		return "", err
	}
	if err = orderreview.Lock(ctx, tx, r.schema); err != nil {
		return "", err
	}
	scope, err := orderreview.StartupScope(ctx, tx, r.schema)
	if err != nil {
		return "", err
	}
	var old string
	var editable, mutable bool
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT coalesce(to_char(o.order_date,'YYYY-MM-DD'),''),
 NOT coalesce(o.is_void,false) AND NOT coalesce((to_jsonb(o)->>'confirmation_required')::boolean,false)
 AND coalesce(to_jsonb(o)->>'confirmation_status','accepted')='accepted'
 AND to_jsonb(o)->>'confirmation_pending' IS NULL
 AND coalesce(to_jsonb(o)->>'resolution_status','open')='open'
 AND NOT coalesce((to_jsonb(o)->>'fulfillment_paused')::boolean,false),
 (%[2]s) FROM %[1]s.orders o WHERE o.id=$1 FOR UPDATE`, r.schema, scope.Order), c.OrderID).Scan(&old, &editable, &mutable)
	if err == pgx.ErrNoRows {
		return "", app.NewOrderEditConflictError("订单不存在，请刷新列表")
	}
	if err != nil {
		return "", err
	}
	if !editable {
		return "", app.NewOrderEditConflictError("作废、已关闭、暂停履约或需确认的订单不能直接修改订单日期")
	}
	if !mutable {
		return "", app.NewOrderEditConflictError("订单已对账、已结账或有待处理更正，请先联系财务")
	}
	current, err := currentOrderEditRevisionTx(ctx, tx, r.schema, c.OrderID)
	if err != nil {
		return "", err
	}
	if current != c.EditRevision {
		return "", app.NewOrderEditConflictError("订单已被其他操作修改，请重新打开后再保存")
	}
	if old == c.OrderDate {
		return "", app.NewOrderEditConflictError("订单日期未变化")
	}
	if relationExistsTx(ctx, tx, r.schema+".finance_monthly_reports") {
		var closed bool
		err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.finance_monthly_reports WHERE month=to_char($1::date,'YYYY-MM') AND status IN ('closed','adjusted'))`, r.schema), c.OrderDate).Scan(&closed)
		if err != nil {
			return "", err
		}
		if closed {
			return "", app.NewOrderEditConflictError("目标月份已结账，不能修改到该月")
		}
	}
	if err = r.checkAppliedReturnDates(ctx, tx, c); err != nil {
		return "", err
	}
	// Old records display order_date as their document date until explicitly
	// populated. Pin that previous value so their document date stays intact.
	_, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.orders SET document_date=coalesce(document_date,order_date),order_date=$2::date WHERE id=$1`, r.schema), c.OrderID, c.OrderDate)
	if err != nil {
		return "", err
	}
	if err = invalidateConfirmedOrderDocumentsTx(ctx, tx, r.schema, c.OrderID); err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.order_audit_logs(order_id,actor,field,old_value,new_value) VALUES($1,$2,'order_date',$3,$4)`, r.schema), c.OrderID, c.Actor, old, c.OrderDate)
	if err != nil {
		return "", err
	}
	if err = pg.AuditInsertTx(ctx, tx, r.schema, c.Actor, "order", &c.OrderID, "update", pg.StrPtr("order_date"), &old, &c.OrderDate, pg.AuditMeta{"order_id": c.OrderID, "source": "erp-order-date"}); err != nil {
		return "", err
	}
	next, err := currentOrderEditRevisionTx(ctx, tx, r.schema, c.OrderID)
	if err != nil {
		return "", err
	}
	return next, tx.Commit(ctx)
}

func (r Repository) checkAppliedReturnDates(ctx context.Context, tx pgx.Tx, c app.UpdateOrderDateCommand) error {
	if !relationExistsTx(ctx, tx, r.schema+".shipping_return_rows") {
		return nil
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT coalesce(payload->>'time','') FROM %s.shipping_return_rows WHERE selected_order_id=$1 AND status='applied'`, r.schema), c.OrderID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var row shippingreturn.Row
		if err = rows.Scan(&row.Time); err != nil {
			return err
		}
		if ok, reason := row.OrderDatePolicy(c.OrderDate); !ok {
			return app.NewOrderEditConflictError(reason + "，请核对已关联的运单")
		}
	}
	return rows.Err()
}
