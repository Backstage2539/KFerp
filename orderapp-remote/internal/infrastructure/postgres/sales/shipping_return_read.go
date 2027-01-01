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
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return d.Batch{}, err
	}
	defer tx.Rollback(ctx)
	return r.finishReturnBatchTx(ctx, tx, id)
}

// Build the report before committing so a failed preview never switches the
// current file. Reports never request shipment notifications.
func (r Repository) finishReturnBatchTx(ctx context.Context, tx pgx.Tx, id int64) (d.Batch, error) {
	current, err := r.currentReturnBatchTx(ctx, tx)
	if err != nil {
		return d.Batch{}, err
	}
	b := d.Batch{ID: id, CurrentBatchID: current, Rows: []d.Row{}}
	var cfg d.Template
	if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT template FROM %s.shipping_return_batches WHERE id=$1", r.schema), id).Scan(&cfg); err != nil {
		if err == pgx.ErrNoRows {
			return b, d.ErrBatchNotFound
		}
		return b, err
	}
	reasons := map[int64]string{}
	byRow := make(map[int64][]d.Row)
	if id == current {
		candidates, err := r.readShippingReturnCandidates(ctx, tx, 0, id, reasons)
		if err != nil {
			return b, err
		}
		for _, v := range candidates {
			byRow[v.ID] = append(byRow[v.ID], v)
		}
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT r.id,r.payload,r.status,COALESCE(o.id,0),COALESCE(o.order_no,''),COALESCE(to_char(o.order_date,'YYYY-MM-DD'),''),COALESCE(c.name,''),r.result,coalesce(o.receiver_name,''),coalesce(o.receiver_phone,'')
 FROM %[1]s.shipping_return_rows r LEFT JOIN %[1]s.orders o ON o.id=r.selected_order_id LEFT JOIN %[1]s.customers c ON c.id=o.customer_id WHERE r.batch_id=$1
 AND ($2::bigint=0 OR (r.status='applied' AND o.customer_id=$2) OR (r.status='pending' AND r.selected_order_id IS NULL))
 ORDER BY r.id`, r.schema), id, r.returnCustomerID)
	if err != nil {
		return b, err
	}
	defer rows.Close()
	for rows.Next() {
		var v d.Row
		var rid, oid int64
		var status, no, date, customer, result string
		if err = rows.Scan(&rid, &v, &status, &oid, &no, &date, &customer, &result, &v.OrderReceiver, &v.OrderPhone); err != nil {
			return b, err
		}
		// Unmatched and skipped rows have no reliable customer attribution.
		if r.returnCustomerID > 0 && status == "pending" && len(byRow[rid]) == 0 {
			continue
		}
		v.ID, v.BatchID, v.Status = rid, id, status
		v.OrderID, v.OrderNo, v.OrderDate, v.CustomerName = oid, no, date, customer
		switch status {
		case "applied":
			b.Updated++
			v.Error = result
		case "pending":
			if id != current {
				v.Candidates = nil
				v.CanSelect, v.BulkEligible = false, false
				v.Status, v.Error = "skipped", "历史回传未确认，请在本次寄件列表中核对。"
				b.Skipped++
				break
			}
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
	_, rows, err := r.ShippingReturnCandidateSnapshot(ctx, oid)
	return rows, err
}

func (r Repository) ShippingReturnCandidateSnapshot(ctx context.Context, oid int64) (int64, []d.Row, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return 0, nil, err
	}
	defer tx.Rollback(ctx)
	current, err := r.currentReturnBatchTx(ctx, tx)
	if err != nil {
		return 0, nil, err
	}
	if current == 0 {
		return 0, []d.Row{}, tx.Commit(ctx)
	}
	rows, err := r.readShippingReturnCandidates(ctx, tx, oid, current, nil)
	if err != nil {
		return 0, nil, err
	}
	return current, rows, tx.Commit(ctx)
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
		if !v.Correction && !seen[v.OrderID] {
			ids = append(ids, v.OrderID)
			seen[v.OrderID] = true
		}
	}
	progress, err := loadSalesProgress(ctx, q, r.schema, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		v := &out[i]
		if v.Correction {
			v.CanSelect = true
			v.BlockReason = ""
			continue
		}
		v.BlockReason = "订单尚未满足发货条件"
		if p := progress[v.OrderID]; p != nil {
			v.CanSelect, v.BlockReason = p.CanShip, p.BlockReason
		}
	}
	if err := r.checkReturnFactoryStock(ctx, q, out); err != nil {
		return nil, err
	}
	return out, nil
}

// Production completion alone does not guarantee an unreserved sale can ship.
// Share the read-only FIFO lookup across candidates for the same version. Each
// confirmation still rechecks under lock, since previews do not reserve stock.
func (r Repository) checkReturnFactoryStock(ctx context.Context, tx pgx.Tx, candidates []d.Row) error {
	ids := make([]int64, 0, len(candidates))
	for _, c := range candidates {
		if c.CanSelect && !c.Correction {
			ids = append(ids, c.OrderID)
		}
	}
	ready, err := r.factoryAvailability(ctx, tx, ids)
	if err != nil {
		return err
	}
	for i := range candidates {
		if ok, checked := ready[candidates[i].OrderID]; checked && !ok {
			candidates[i].CanSelect = false
			candidates[i].BlockReason = errFactoryVariantShortage.Error()
		}
	}
	return nil
}

// Missing keys are deliberately distinct from an order with enough stock.
// Other fulfillment types and explicit reservations have their own checks.
func (r Repository) factoryAvailability(ctx context.Context, tx progresspg.Querier, ids []int64) (map[int64]bool, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	sql := fmt.Sprintf(`SELECT o.id,i.product_id,i.bom_spec_id,i.bom_variant_id,
		sum(greatest(0,i.qty-COALESCE((to_jsonb(i)->>'resolution_closed_qty')::numeric,0)))::bigint
		FROM %[1]s.orders o JOIN %[1]s.order_items i ON i.order_id=o.id
		WHERE o.id=ANY($1) AND `+ordinaryFactorySale+`
		  AND i.product_id>0 AND i.bom_spec_id>0 AND i.bom_variant_id>0
		  AND NOT EXISTS(SELECT 1 FROM %[1]s.order_stock_batch_allocations a WHERE a.order_id=o.id)
		  AND NOT EXISTS(SELECT 1 FROM %[1]s.order_stock_deductions s WHERE s.order_id=o.id)`, r.schema)
	var purchaseTable bool
	if err := tx.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", r.schema+".order_purchase_processing").Scan(&purchaseTable); err != nil {
		return nil, err
	}
	if purchaseTable {
		sql += fmt.Sprintf(" AND NOT EXISTS(SELECT 1 FROM %s.order_purchase_processing p WHERE p.order_id=o.id)", r.schema)
	}
	rows, err := tx.Query(ctx, sql+" GROUP BY o.id,i.product_id,i.bom_spec_id,i.bom_variant_id", ids)
	if err != nil {
		return nil, err
	}
	type demand struct {
		id   int64
		item orderStockItem
	}
	lines, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (demand, error) {
		var line demand
		i := &line.item
		i.RequireFactoryVariant = true
		err := row.Scan(&line.id, &i.ProductID, &i.BomSpecID, &i.BomVariantID, &i.Units)
		return line, err
	})
	if err != nil {
		return nil, err
	}
	available := map[string]int64{}
	ready := map[int64]bool{}
	for _, line := range lines {
		if ok, checked := ready[line.id]; line.item.Units <= 0 || (checked && !ok) {
			continue
		}
		key := orderStockItemKey(line.item)
		if _, ok := available[key]; !ok {
			preview, err := r.previewOrderStockBatches(ctx, tx, []orderStockItem{line.item}, 0, false, "finished_goods")
			if err != nil {
				return nil, err
			}
			available[key] = preview.TotalAvailableUnits
		}
		ready[line.id] = available[key] >= line.item.Units
	}
	return ready, nil
}
