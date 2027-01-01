package sales

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	d "orderapp/internal/domain/shippingreturn"
	"orderapp/internal/infrastructure/postgres/freight"
)

// customerReturnRowsTx fences changes to the shared file itself. Rebuild the
// scope from live matches (orders may have changed since import) and the final
// owner of applied rows. A nil set means factory scope, an empty set means none.
func (r Repository) customerReturnRowsTx(ctx context.Context, tx pgx.Tx, batchID int64) (map[int64]bool, error) {
	if r.returnCustomerID == 0 {
		return nil, nil
	}
	candidates, err := r.matchShippingReturns(ctx, tx, 0, batchID, nil, nil)
	if err != nil {
		return nil, err
	}
	visible := make(map[int64]bool, len(candidates))
	for _, row := range candidates {
		visible[row.ID] = true
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT r.id FROM %[1]s.shipping_return_rows r
		JOIN %[1]s.orders o ON o.id=r.selected_order_id
		WHERE r.batch_id=$1 AND r.status='applied' AND o.customer_id=$2`, r.schema), batchID, r.returnCustomerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		visible[id] = true
	}
	return visible, rows.Err()
}

// RematchShippingReturn only updates pending candidates. It never invokes selection.
func (r Repository) RematchShippingReturn(ctx context.Context, actor string, batchID int64, rowIDs []int64) (d.Batch, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return d.Batch{}, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('freight-actual-posting'))`); err != nil {
		return d.Batch{}, err
	}
	if err = r.requireCurrentReturnBatchTx(ctx, tx, batchID); err != nil {
		return d.Batch{}, err
	}
	visible, err := r.customerReturnRowsTx(ctx, tx, batchID)
	if err != nil {
		return d.Batch{}, err
	}
	if err = r.rematchShippingReturnTx(ctx, tx, actor, batchID, rowIDs, visible); err != nil {
		return d.Batch{}, err
	}
	out, err := r.finishReturnBatchTx(ctx, tx, batchID)
	out.Rematched = true
	return out, err
}

func (r Repository) rematchShippingReturnTx(ctx context.Context, tx pgx.Tx, actor string, batchID int64, rowIDs []int64, visible map[int64]bool) error {
	if batchID <= 0 {
		return fmt.Errorf("请选择导入批次")
	}
	for _, id := range rowIDs {
		if id <= 0 || (visible != nil && !visible[id]) {
			return fmt.Errorf("无效的寄件行")
		}
	}
	var err error
	var found bool
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.shipping_return_batches WHERE id=$1)`, r.schema), batchID).Scan(&found); err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("导入批次不存在")
	}
	if len(rowIDs) > 0 {
		var count int
		if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT count(DISTINCT id) FROM %s.shipping_return_rows WHERE batch_id=$1 AND id=ANY($2::bigint[])`, r.schema), batchID, rowIDs).Scan(&count); err != nil {
			return err
		}
		unique := map[int64]bool{}
		for _, id := range rowIDs {
			unique[id] = true
		}
		if count != len(unique) {
			return fmt.Errorf("寄件行不属于所选批次")
		}
	}
	if visible != nil && len(rowIDs) == 0 {
		rowIDs = make([]int64, 0, len(visible))
		for id := range visible {
			rowIDs = append(rowIDs, id)
		}
	}
	pending, err := tx.Query(ctx, fmt.Sprintf(`SELECT id,payload FROM %s.shipping_return_rows WHERE batch_id=$1 AND status='pending' AND ($2::bigint[] IS NULL OR id=ANY($2)) ORDER BY id FOR UPDATE`, r.schema), batchID, rowIDs)
	if err != nil {
		return err
	}
	items := []d.Row{}
	for pending.Next() {
		var id int64
		var raw []byte
		var v d.Row
		if err = pending.Scan(&id, &raw); err == nil {
			err = json.Unmarshal(raw, &v)
		}
		if err != nil {
			pending.Close()
			return err
		}
		v.ID = id
		items = append(items, v)
	}
	err = pending.Err()
	pending.Close()
	if err != nil {
		return err
	}
	targets, err := r.returnTargets(ctx, tx, 0, "")
	if err != nil {
		return err
	}
	changed := []int64{}
	for _, item := range items {
		if _, err = tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s.shipping_return_candidates WHERE row_id=$1`, r.schema), item.ID); err != nil {
			return err
		}
		var occupied bool
		if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %[1]s.orders WHERE ship_tracking_no=$1 UNION ALL SELECT 1 FROM %[1]s.order_shipping_trackings WHERE tracking_no=$1)`, r.schema), item.TrackingNo).Scan(&occupied); err != nil {
			return err
		}
		reason := "未匹配收件信息一致的待发订单"
		if occupied {
			reason = "该运单已被使用，请核对"
		} else if item.Error != "" {
			reason = item.Error
		} else {
			for _, o := range targets[d.PhoneMatchKey(item.Phone)] {
				if ok, _ := o.matches(item); !ok {
					continue
				}
				if _, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.shipping_return_candidates(row_id,order_id,version) VALUES($1,$2,$3)`, r.schema), item.ID, o.id, o.version); err != nil {
					return err
				}
				reason = ""
			}
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.shipping_return_rows SET result=$2 WHERE id=$1`, r.schema), item.ID, reason); err != nil {
			return err
		}
		changed = append(changed, item.ID)
	}
	if err = freight.NewRepository(r.pool, r.schema).Audit(ctx, tx, actor, "shipping_return", batchID, "rematch", nil, map[string]any{"row_ids": changed, "matched_only": true, "customer_id": r.returnCustomerID}); err != nil {
		return err
	}
	return nil
}
