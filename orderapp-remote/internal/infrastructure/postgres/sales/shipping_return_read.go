package sales

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	d "orderapp/internal/domain/shippingreturn"
	progresspg "orderapp/internal/infrastructure/postgres/orderprogress"
)

// A read-only snapshot keeps each row's current candidates, readiness and applied
// order consistent if someone confirms a shipment while the report is loading.
func (r Repository) ShippingReturnBatch(ctx context.Context, id int64) (d.Batch, error) {
	batch, err := r.returnBatch(ctx, id)
	batch.OrderIDs = nil // A report must never trigger shipment notifications.
	return batch, err
}

func (r Repository) returnBatch(ctx context.Context, id int64) (d.Batch, error) {
	b := d.Batch{ID: id, Rows: []d.Row{}}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return b, err
	}
	defer tx.Rollback(ctx)
	var cfg d.Template
	if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT template FROM %s.shipping_return_batches WHERE id=$1", r.schema), id).Scan(&cfg); err != nil {
		if err == pgx.ErrNoRows {
			return b, d.ErrBatchNotFound
		}
		return b, err
	}
	reasons := map[int64]string{}
	candidates, err := r.readShippingReturnCandidates(ctx, tx, 0, id, reasons)
	if err != nil {
		return b, err
	}
	byRow := make(map[int64][]d.Row)
	for _, v := range candidates {
		byRow[v.ID] = append(byRow[v.ID], v)
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT r.id,r.payload,r.status,COALESCE(o.id,0),COALESCE(o.order_no,''),COALESCE(to_char(o.order_date,'YYYY-MM-DD'),''),COALESCE(c.name,''),r.result,coalesce(o.receiver_name,''),coalesce(o.receiver_phone,'')
 FROM %[1]s.shipping_return_rows r LEFT JOIN %[1]s.orders o ON o.id=r.selected_order_id LEFT JOIN %[1]s.customers c ON c.id=o.customer_id WHERE r.batch_id=$1 ORDER BY r.id`, r.schema), id)
	if err != nil {
		return b, err
	}
	defer rows.Close()
	seenApplied := map[int64]bool{}
	for rows.Next() {
		var v d.Row
		var rid, oid int64
		var status, no, date, customer, result string
		if err = rows.Scan(&rid, &v, &status, &oid, &no, &date, &customer, &result, &v.OrderReceiver, &v.OrderPhone); err != nil {
			return b, err
		}
		v.ID, v.BatchID, v.Status = rid, id, status
		v.OrderID, v.OrderNo, v.OrderDate, v.CustomerName = oid, no, date, customer
		switch status {
		case "applied":
			b.Updated++
			v.Error = result
			if !seenApplied[oid] {
				b.OrderIDs = append(b.OrderIDs, oid)
				seenApplied[oid] = true
			}
		case "pending":
			v.Candidates = byRow[rid]
			if len(v.Candidates) > 0 {
				b.Pending++
				candidate := v.Candidates[0]
				switch {
				case cfg.CarrierID <= 0:
					v.BulkReason = "请先核对模板的快递公司"
				case candidate.BulkReason != "":
					v.BulkReason = candidate.BulkReason
				case !candidate.CanSelect:
					v.BulkReason = candidate.BlockReason
					if v.BulkReason == "" {
						v.BulkReason = "订单尚未满足发货条件"
					}
				default:
					v.BulkEligible = true
				}
				// Selection failures (e.g. carrier configuration) are useful. Old
				// no-match messages from a previous rematch are superseded by live data.
				if result != "" && result != "未匹配收件信息一致的待发订单" && result != "该运单已被使用，请核对" {
					v.Error = "上次回填提示：" + result
				}
			} else {
				v.Status = "unmatched"
				v.Error = reasons[rid]
				if v.Error == "" {
					v.Error = "未匹配收件信息一致的待发订单"
				}
				b.Skipped++
			}
		default:
			// Older uploads saved a generic message even when the waybill was present.
			if v.Error == "单号或运费为空" && v.TrackingNo != "" {
				v.Error = cfg.MissingColumn("amount")
			}
			b.Skipped++
		}
		b.Rows = append(b.Rows, v)
	}
	if err = rows.Err(); err != nil {
		return b, err
	}
	b.Total = len(b.Rows)
	return b, tx.Commit(ctx)
}

func (r Repository) ShippingReturnCandidates(ctx context.Context, oid int64) ([]d.Row, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	rows, err := r.readShippingReturnCandidates(ctx, tx, oid, 0, nil)
	if err != nil {
		return nil, err
	}
	return rows, tx.Commit(ctx)
}

func (r Repository) readShippingReturnCandidates(ctx context.Context, q pgx.Tx, oid, batchID int64, reasons map[int64]string) ([]d.Row, error) {
	// Keep fulfillment query compilation local to this read transaction.
	if _, err := q.Exec(ctx, "SET LOCAL jit = off"); err != nil {
		return nil, err
	}
	out, err := r.matchShippingReturns(ctx, q, oid, batchID, reasons, nil)
	if err != nil || len(out) == 0 {
		return out, err
	}
	seen := map[int64]bool{}
	ids := []int64{}
	for _, v := range out {
		if !seen[v.OrderID] {
			ids = append(ids, v.OrderID)
			seen[v.OrderID] = true
		}
	}
	progress, err := progresspg.Load(ctx, q, r.schema, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		v := &out[i]
		v.BlockReason = "订单尚未满足发货条件"
		if p := progress[v.OrderID]; p != nil {
			v.CanSelect, v.BlockReason = p.CanShip, p.BlockReason
		}
	}
	return out, nil
}
