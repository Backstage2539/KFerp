package production

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/production"
	stockapp "orderapp/internal/application/stock"
	infra "orderapp/internal/infrastructure/postgres"
	stockpg "orderapp/internal/infrastructure/postgres/stock"
)

func (r Repository) ReconcileProcessingOutput(ctx context.Context, id int64, operator string) (app.ProcessingOutputReconciliation, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return app.ProcessingOutputReconciliation{}, err
	}
	defer tx.Rollback(ctx)
	result, err := r.reconcileProcessingOutputTx(ctx, tx, id, operator)
	if err != nil {
		return result, err
	}
	return result, tx.Commit(ctx)
}

func (r Repository) reconcileProcessingOutputTx(ctx context.Context, tx pgx.Tx, workID int64, operator string) (app.ProcessingOutputReconciliation, error) {
	out := app.ProcessingOutputReconciliation{WorkOrderID: workID}
	var customer, run, item, planItem, product, spec, variant, specG int64
	var batch, warehouse string
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT w.customer_id,w.running_item_id,w.processing_request_item_id,w.production_plan_item_id,
 w.output_product_id,w.bom_spec_id,w.bom_variant_id,w.spec_g,w.batch_id,w.target_warehouse
 FROM %[1]s.work_orders w JOIN %[1]s.processing_job_request_items i ON i.id=w.processing_request_item_id AND i.linked_work_order_id=w.id AND i.production_plan_item_id=w.production_plan_item_id
 JOIN %[1]s.processing_job_requests request ON request.id=i.request_id AND request.customer_id=w.customer_id
 WHERE w.id=$1 AND w.status='completed' AND w.output_type='product' AND w.customer_id>0 AND w.running_item_id>0
 AND w.output_product_id=i.product_id AND w.bom_spec_id=i.bom_spec_id AND w.bom_variant_id=i.bom_variant_id AND w.spec_g=i.spec_g`, r.schema), workID).Scan(&customer, &run, &item, &planItem, &product, &spec, &variant, &specG, &batch, &warehouse)
	if err == pgx.ErrNoRows {
		return out, fmt.Errorf("仅可核对已完工且归属一致的客户成品工单")
	}
	if err != nil {
		return out, err
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, fmt.Sprintf("mini-direct-ship:%d", customer)); err != nil {
		return out, err
	}
	if err = lockReceiptWorkOrderTx(ctx, tx, r.schema, workID); err != nil {
		return out, err
	}
	var demand, oldWork, oldRun int64
	var correctable bool
	var status, oldBatch string
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT d.id,COALESCE(d.linked_work_order_id,0),COALESCE(d.linked_running_item_id,0),COALESCE(d.linked_batch_id,''),d.status,
 (d.linked_work_order_id IN(0,$3) OR EXISTS(SELECT 1 FROM %[1]s.work_orders child WHERE child.id=d.linked_work_order_id AND child.customer_id=$2
 AND child.production_plan_id=d.production_plan_id AND COALESCE((child.sales_spec_snapshot_json->>'processing_consumer_request_item_id')::bigint,0)=$1))
 FROM %[1]s.customer_processing_production_demands d WHERE d.request_item_id=$1 AND d.customer_id=$2 AND d.production_plan_item_id=$4 AND d.product_id=$5 AND d.bom_spec_id=$6 AND d.bom_variant_id=$7 AND d.spec_g=$8 FOR UPDATE OF d`, r.schema), item, customer, workID, planItem, product, spec, variant, specG).Scan(&demand, &oldWork, &oldRun, &oldBatch, &status, &correctable)
	if err != nil {
		return out, err
	}
	if !correctable || status == "cancelled" {
		return out, fmt.Errorf("客户需求的原生产关联不符，请核对工单")
	}
	if oldWork != workID || oldRun != run || oldBatch != batch || status != "done" {
		if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_processing_production_demands SET linked_work_order_id=$2,linked_running_item_id=$3,linked_batch_id=$4,status='done',updated_at=now() WHERE id=$1`, r.schema), demand, workID, run, batch); err != nil {
			return out, err
		}
		out.RepairedDemand = true
	}
	var before, open float64
	booked := processingReconciliationBalancesSQL(r.schema)
	if err = tx.QueryRow(ctx, booked, item, customer, product, spec, variant, specG).Scan(&before, &open); err != nil {
		return out, err
	}
	if open > 0 {
		rows, e := tx.Query(ctx, fmt.Sprintf(`SELECT b.id,b.batch_code,min(COALESCE(se.submitted_at,se.created_at)),LEAST(sum(si.qty_units),b.remaining_units)::bigint,LEAST(sum(si.qty_g),b.remaining_g)::bigint
   FROM %[1]s.stock_entries se JOIN %[1]s.stock_entry_items si ON si.stock_entry_id=se.id
   JOIN %[1]s.stock_batches b ON b.batch_code=si.batch_code AND b.item_type='finished_product' AND b.item_id=si.product_id AND b.owner_customer_id=si.owner_customer_id
   AND b.bom_spec_id=si.bom_spec_id AND b.bom_variant_id=si.bom_variant_id AND b.spec_g=si.spec_g
   WHERE se.work_order_id=$1 AND se.running_item_id=$2 AND se.status='submitted' AND se.entry_type='finished_receipt' AND se.purpose='manufacture' AND NOT se.is_return
   AND si.item_type='finished_product' AND si.product_id=$3 AND si.bom_spec_id=$4 AND si.bom_variant_id=$5 AND si.spec_g=$6 AND si.owner_customer_id=$7 AND si.to_warehouse=$8
   AND (b.remaining_units>0 OR b.remaining_g>0) GROUP BY b.id ORDER BY min(COALESCE(se.submitted_at,se.created_at)),b.id`, r.schema), workID, run, product, spec, variant, specG, customer, warehouse)
		if e != nil {
			return out, e
		}
		type receipt struct {
			id           int64
			code         string
			at           time.Time
			units, grams int64
		}
		receipts, e := pgx.CollectRows(rows, func(row pgx.CollectableRow) (receipt, error) {
			var b receipt
			e := row.Scan(&b.id, &b.code, &b.at, &b.units, &b.grams)
			return b, e
		})
		if e != nil {
			return out, e
		}
		stocks := stockpg.NewRepository(r.pool, r.schema)
		for _, b := range receipts {
			opts, e := stocks.ListTransferOptionsTx(ctx, tx, stockapp.TransferOptionsQuery{Warehouse: warehouse, ItemType: "finished_product", ItemID: product, BomSpecID: spec, SpecG: specG, Q: b.code, Limit: 100})
			if e != nil {
				return out, e
			}
			for _, lot := range opts.Rows {
				if lot.BatchID != b.id || lot.OwnerCustomerID != customer || lot.BomVariantID != variant || lot.Warehouse != warehouse || lot.UnavailableReason != "" {
					continue
				}
				if e = allocateProcessingBatchTx(ctx, tx, r.schema, run, product, spec, variant, specG, min(b.units, lot.AvailableUnits), b.code, warehouse, operator, &b.at, min(b.grams, lot.AvailableG)); e != nil {
					return out, e
				}
				break
			}
		}
		var after float64
		if err = tx.QueryRow(ctx, booked, item, customer, product, spec, variant, specG).Scan(&after, &open); err != nil {
			return out, err
		}
		out.ConvertedQty = after - before
	}
	if out.RepairedDemand || out.ConvertedQty > 0 {
		err = infra.AuditInsertTx(ctx, tx, r.schema, operator, "work_order", &workID, "reconcile_processing_output", nil, nil, nil, infra.AuditMeta{"processing_request_item_id": item, "customer_id": customer, "demand_id": demand, "previous_work_order_id": oldWork, "previous_running_item_id": oldRun, "running_item_id": run, "converted_qty": out.ConvertedQty})
	}
	return out, err
}

func finishPrimaryProcessingDemandTx(ctx context.Context, tx pgx.Tx, schema string, wo app.WorkOrderRow) error {
	if wo.ProcessingRequestItemID <= 0 || wo.RunningItemID <= 0 || wo.OutputType != "product" {
		return nil
	}
	_, err := tx.Exec(ctx, fmt.Sprintf(`WITH done AS (
  UPDATE %[1]s.customer_processing_production_demands d SET status='done',updated_at=now()
  FROM %[1]s.processing_job_request_items i WHERE i.id=$1 AND i.linked_work_order_id=$2 AND i.production_plan_item_id=$3 AND i.status<>'cancelled'
  AND d.request_item_id=i.id AND d.linked_work_order_id=$2 AND d.production_plan_item_id=$3 AND d.linked_running_item_id=$4 AND d.status IN('planned','running','done')
  RETURNING d.request_item_id) UPDATE %[1]s.processing_job_request_items SET status='completed',updated_at=now() WHERE id IN(SELECT request_item_id FROM done) AND status<>'completed'`, schema), wo.ProcessingRequestItemID, wo.ID, wo.ProductionPlanItemID, wo.RunningItemID)
	return err
}

func processingReconciliationBalancesSQL(schema string) string {
	return fmt.Sprintf(`SELECT COALESCE(sum(converted),0)::float8,COALESCE(sum(greatest(0,reserved_qty-released_qty-converted)) FILTER(WHERE status IN('reserved','partially_converted','shortfall')),0)::float8
 FROM (SELECT reserved_qty,released_qty,status,greatest(converted_qty,converted_native_qty) converted FROM %s.customer_processing_output_reservations
 WHERE processing_request_item_id=$1 AND customer_id=$2 AND product_id=$3 AND bom_spec_id=$4 AND bom_variant_id=$5 AND spec_g=$6) booked`, schema)
}
