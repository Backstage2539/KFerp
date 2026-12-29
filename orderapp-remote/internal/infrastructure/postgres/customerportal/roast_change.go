package customerportal

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/customerportal"
	production "orderapp/internal/application/production"
	pg "orderapp/internal/infrastructure/postgres"
	prod "orderapp/internal/infrastructure/postgres/production"
)

// Replacement runs in the same transaction as the new reservation. A preview
// always rolls this transaction back, including any tentative plan cancellation.
func (r Repository) releaseRoastTx(ctx context.Context, tx pgx.Tx, c app.CreateProcessingRequestCommand) error {
	old := c.ReplacesRequestID
	if old == 0 {
		return nil
	}
	if old < 0 || c.RoastBatch == nil || c.ProductID <= 0 {
		return app.ErrWorkOrderTypeUnavailable
	}
	if _, e := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", fmt.Sprintf("mini-direct-ship:%d", c.CustomerID)); e != nil {
		return e
	}
	var oldID int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT id FROM %s.processing_job_requests WHERE id=$1 AND customer_id=$2 AND roast_batch IS NOT NULL AND replaced_by_request_id=0 AND status NOT IN ('completed','cancelled') FOR UPDATE`, r.schema), old, c.CustomerID).Scan(&oldID)
	if err == pgx.ErrNoRows {
		return app.ProcessingQuantityError("原工单已变化，请刷新后重试")
	}
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT id,production_plan_id,linked_work_order_id FROM %s.processing_job_request_items WHERE request_id=$1 ORDER BY id FOR UPDATE`, r.schema), old)
	if err != nil {
		return err
	}
	plans := map[int64]bool{}
	for rows.Next() {
		var id, plan, work int64
		if err = rows.Scan(&id, &plan, &work); err != nil {
			rows.Close()
			return err
		}
		if plan > 0 {
			plans[plan] = true
		} else if work > 0 {
			rows.Close()
			return app.ProcessingQuantityError("工单已关联生产任务，请联系工厂核对")
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	var held bool
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %[1]s.processing_job_request_items i JOIN %[1]s.customer_processing_output_reservations a ON a.processing_request_item_id=i.id WHERE i.request_id=$1 AND a.reserved_qty>a.released_qty
 UNION ALL SELECT 1 FROM %[1]s.customer_processing_supply_reservations s JOIN %[1]s.processing_job_request_items i ON i.id=s.supplier_request_item_id JOIN %[1]s.processing_job_request_items j ON j.id=s.consumer_request_item_id WHERE i.request_id=$1 AND j.request_id<>$1 AND s.status NOT IN ('cancelled','released')
 UNION ALL SELECT 1 FROM %[1]s.customer_processing_material_reservations WHERE request_id=$1 AND (consumed_g>0 OR consumed_units>0))`, r.schema), old).Scan(&held)
	if err != nil {
		return err
	}
	if held {
		return app.ProcessingQuantityError("原工单已领料或已被其他订单预订，请联系工厂核对")
	}
	actor := c.CreatedBy
	if actor == "" {
		actor = portalMiniActor(c.CreatedByMiniUserID)
	}
	for plan := range plans {
		var exclusive bool
		err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT bool_and(coalesce(sales_spec_snapshot_json->>'roast_request_id','')=$2) FROM %s.production_plan_items WHERE production_plan_id=$1`, r.schema), plan, fmt.Sprint(old)).Scan(&exclusive)
		if err != nil {
			return err
		}
		if !exclusive {
			return app.ProcessingQuantityError("合并排产的工单请先联系工厂调整计划")
		}
		if _, err = prod.NewRepository(r.pool, r.schema).CancelProductionPlanTx(ctx, tx, production.CancelProductionPlanCommand{ID: plan, Operator: actor, Note: "客户整单调整"}); err != nil {
			return app.ProcessingQuantityError("生产已开始或计划已锁定，请联系工厂核对")
		}
	}
	for _, q := range []string{
		"UPDATE %s.customer_processing_material_reservations SET status='released',returned_g=reserved_g,returned_units=reserved_units,updated_at=now() WHERE request_id=$1 AND status='reserved'",
		"UPDATE %[1]s.customer_processing_supply_reservations SET status='released' WHERE consumer_request_item_id IN(SELECT id FROM %[1]s.processing_job_request_items WHERE request_id=$1) AND status='reserved'",
		"UPDATE %s.customer_processing_production_demands SET status='cancelled',updated_at=now() WHERE request_id=$1",
		"UPDATE %s.processing_job_request_items SET status='cancelled',updated_at=now() WHERE request_id=$1",
		"UPDATE %s.processing_job_requests SET status='cancelled',dynamic_plan=dynamic_plan-'plan' WHERE id=$1",
	} {
		if _, err = tx.Exec(ctx, fmt.Sprintf(q, r.schema), old); err != nil {
			return err
		}
	}
	return nil
}
func (r Repository) linkRoastChangeTx(ctx context.Context, tx pgx.Tx, c app.CreateProcessingRequestCommand, id int64, actor string) error {
	old := c.ReplacesRequestID
	_, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.processing_job_requests SET replaces_request_id=CASE WHEN id=$1 THEN $2 ELSE replaces_request_id END,replaced_by_request_id=CASE WHEN id=$2 THEN $1 ELSE replaced_by_request_id END WHERE id IN ($1,$2) AND customer_id=$3`, r.schema), id, old, c.CustomerID)
	if err != nil {
		return err
	}
	return pg.AuditInsertTx(ctx, tx, r.schema, actor, "processing_job_request", &old, "replace_roast_request", nil, nil, nil, pg.AuditMeta{"customer_id": c.CustomerID, "new_request_id": id})
}
func deriveRoast(row *app.ProcessingRequest) {
	if row.RoastBatch == nil {
		return
	}
	row.CanReplaceRoast = row.ReplacedByRequestID == 0 && (row.Status == "awaiting_schedule" || row.Status == "planned" || row.Status == "released")
	for i := range row.Items {
		item := &row.Items[i]
		item.CanIncrease = false
		if item.StartedAt != "" || item.ActualInboundQty > 0 || item.OutputReservedQty > item.OutputReleasedQty {
			row.CanReplaceRoast = false
		}
		if item.ActualInboundQty == 0 && item.Status != "completed" {
			continue
		}
		for _, o := range row.RoastBatch.Options {
			if o.ProductID != item.ProductID || o.BomSpecID != item.BomSpecID {
				continue
			}
			for j := range row.RoastBatch.Lines {
				l := &row.RoastBatch.Lines[j]
				if l.TypeID == o.TypeID {
					l.ActualQty = &item.ActualInboundQty
				}
				if l.BoxTypeID == o.TypeID {
					l.ActualBoxQty = &item.ActualInboundQty
				}
			}
		}
	}
	for j := range row.RoastBatch.Lines {
		l := &row.RoastBatch.Lines[j]
		if l.ActualQty == nil || l.ActualBoxQty == nil || l.BoxTypeID <= 0 {
			continue
		}
		for _, o := range row.RoastBatch.Options {
			if o.TypeID == l.BoxTypeID {
				loose := *l.ActualQty - *l.ActualBoxQty*float64(o.BagsPerBox)
				if loose >= 0 {
					l.ActualLooseQty = &loose
				}
			}
		}
	}
}
