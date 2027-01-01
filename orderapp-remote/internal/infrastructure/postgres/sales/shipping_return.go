package sales

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"math"
	app "orderapp/internal/application/sales"
	d "orderapp/internal/domain/shippingreturn"
	freight "orderapp/internal/infrastructure/postgres/freight"
	"strconv"
	"strings"
)

func (r Repository) ForShippingReturnCustomer(customerID int64) app.ShippingReturnRepository {
	r.returnCustomerID = customerID
	return r
}

func ensureShippingReturnSchema(ctx context.Context, p *pgxpool.Pool, s string) error {
	_, e := p.Exec(ctx, fmt.Sprintf(`
 ALTER TABLE %[1]s.orders ADD COLUMN IF NOT EXISTS shipping_correction_id bigint;
 CREATE TABLE IF NOT EXISTS %[1]s.shipping_return_templates(singleton bool PRIMARY KEY DEFAULT true CHECK(singleton),templates jsonb NOT NULL);
 CREATE TABLE IF NOT EXISTS %[1]s.shipping_return_batches(id bigserial PRIMARY KEY,file_key text UNIQUE NOT NULL,filename text NOT NULL,template jsonb NOT NULL,created_by text NOT NULL,created_at timestamptz NOT NULL DEFAULT now());
 CREATE TABLE IF NOT EXISTS %[1]s.shipping_return_current(singleton bool PRIMARY KEY DEFAULT true CHECK(singleton),batch_id bigint NOT NULL REFERENCES %[1]s.shipping_return_batches(id),revision bigint NOT NULL DEFAULT 1);
 CREATE TABLE IF NOT EXISTS %[1]s.shipping_return_rows(id bigserial PRIMARY KEY,batch_id bigint NOT NULL REFERENCES %[1]s.shipping_return_batches(id),payload jsonb NOT NULL,status text NOT NULL,selected_order_id bigint REFERENCES %[1]s.orders(id),result text NOT NULL DEFAULT '');
 CREATE TABLE IF NOT EXISTS %[1]s.shipping_return_candidates(row_id bigint NOT NULL REFERENCES %[1]s.shipping_return_rows(id),order_id bigint NOT NULL REFERENCES %[1]s.orders(id),version text NOT NULL,PRIMARY KEY(row_id,order_id));
 CREATE INDEX IF NOT EXISTS shipping_return_candidates_order ON %[1]s.shipping_return_candidates(order_id);
 CREATE INDEX IF NOT EXISTS shipping_return_rows_batch ON %[1]s.shipping_return_rows(batch_id,id);
 `, s))
	return e
}

// The existing freight posting lock serializes uploads, rematches and confirmations.
// Older installations have no pointer until their first successful new upload.
func (r Repository) currentReturnBatchTx(ctx context.Context, tx pgx.Tx) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE((SELECT batch_id FROM %[1]s.shipping_return_current),
		                (SELECT max(id) FROM %[1]s.shipping_return_batches),0)`, r.schema)).Scan(&id)
	return id, err
}

func (r Repository) requireCurrentReturnBatchTx(ctx context.Context, tx pgx.Tx, id int64) error {
	current, err := r.currentReturnBatchTx(ctx, tx)
	if err != nil {
		return err
	}
	if current != id {
		return app.StaleShippingReturnBatch
	}
	return nil
}

// Re-uploading an existing file reuses the same rows. A fresh revision in the
// selection version keeps an older tab from confirming them after A -> B -> A.
func (r Repository) activateReturnBatchTx(ctx context.Context, tx pgx.Tx, id int64) error {
	_, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.shipping_return_current AS cur(batch_id) VALUES($1)
		ON CONFLICT(singleton) DO UPDATE SET batch_id=excluded.batch_id,revision=cur.revision+1`, r.schema), id)
	return err
}

func (r Repository) ShippingReturnTemplates(ctx context.Context) ([]d.Template, error) {
	var raw []byte
	e := r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT templates FROM %s.shipping_return_templates WHERE singleton`, r.schema)).Scan(&raw)
	if e == pgx.ErrNoRows {
		t := d.DefaultTemplate()
		_ = r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT id FROM %s.logistics_companies WHERE name LIKE '%%顺丰%%' ORDER BY id LIMIT 1`, r.schema)).Scan(&t.CarrierID)
		return []d.Template{t}, nil
	}
	if e != nil {
		return nil, e
	}
	var out []d.Template
	e = json.Unmarshal(raw, &out)
	if e == nil {
		defaults := d.DefaultTemplate()
		for i := range out {
			if out[i].Columns == nil {
				out[i].Columns = map[string]d.Column{}
			}
			for _, key := range []string{"settlement_weight", "pickup_time"} {
				if _, ok := out[i].Columns[key]; !ok {
					out[i].Columns[key] = defaults.Columns[key]
				}
			}
			if strings.TrimSpace(out[i].WeightUnit) == "" {
				out[i].WeightUnit = defaults.WeightUnit
			}
		}
	}
	return out, e
}
func (r Repository) SaveShippingReturnTemplates(ctx context.Context, actor string, templates []d.Template) error {
	if len(templates) == 0 || len(templates) > 30 {
		return fmt.Errorf("请保留 1–30 个模板")
	}
	seen := map[string]bool{}
	for _, t := range templates {
		if e := t.Validate(); e != nil {
			return e
		}
		if t.CarrierID <= 0 || seen[t.ID] {
			return fmt.Errorf("请选择快递公司，模板编号不能重复")
		}
		seen[t.ID] = true
	}
	tx, e := r.pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('shipping-return-templates'))`); e != nil {
		return e
	}
	var old []byte
	e = tx.QueryRow(ctx, fmt.Sprintf(`SELECT templates FROM %s.shipping_return_templates WHERE singleton`, r.schema)).Scan(&old)
	if e != nil && e != pgx.ErrNoRows {
		return e
	}
	var previous []d.Template
	_ = json.Unmarshal(old, &previous)
	revs := map[string]int64{"sf-recipient": 1}
	for _, t := range previous {
		revs[t.ID] = t.Revision
	}
	for _, t := range templates {
		var exists bool
		if e = tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.logistics_companies WHERE id=$1 AND active)`, r.schema), t.CarrierID).Scan(&exists); e != nil {
			return e
		}
		if !exists {
			return fmt.Errorf("请选择有效且启用的快递公司")
		}
	}
	for i := range templates {
		if revs[templates[i].ID] > 0 && templates[i].Revision != revs[templates[i].ID] {
			return fmt.Errorf("模板已更新，请刷新后再保存")
		}
		templates[i].Revision = revs[templates[i].ID] + 1
	}
	raw, _ := json.Marshal(templates)
	_, e = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.shipping_return_templates(templates)VALUES($1)ON CONFLICT(singleton)DO UPDATE SET templates=excluded.templates`, r.schema), raw)
	if e != nil {
		return e
	}
	if e = freight.NewRepository(r.pool, r.schema).Audit(ctx, tx, actor, "shipping_return_template", 0, "save", json.RawMessage(old), templates); e != nil {
		return e
	}
	return tx.Commit(ctx)
}

type returnOrder struct {
	id, customerID          int64
	name, phone, version    string
	date, number, customer  string
	receiver, receiverPhone string
	correction              bool
}

func returnOrderSQL(s string) string {
	where := []string{
		"NOT o.is_void",
		"COALESCE(to_jsonb(o)->>'confirmation_status','accepted')='accepted'",
		"COALESCE(to_jsonb(o)->>'delivery_mode','ship')<>'customer_stock'",
		"COALESCE(to_jsonb(o)->>'fulfillment_paused','false')<>'true'",
		"COALESCE(to_jsonb(o)->>'resolution_status','open') NOT IN ('closed','cancelled','canceled')",
		fmt.Sprintf(`((o.shipping_correction_id IS NULL AND NOT EXISTS (SELECT 1 FROM %[1]s.ship_statuses ss WHERE ss.id=o.ship_status_id AND (ss.name LIKE '%%已发货%%' OR ss.name IN ('部分发货','已签收','已出库','已收货','已完成'))))
 OR (o.shipping_correction_id IS NOT NULL AND o.portal_service_code='direct_ship'
 AND EXISTS (SELECT 1 FROM %[1]s.ship_statuses ss WHERE ss.id=o.ship_status_id AND ss.name='已发货')))`, s),
	}
	return fmt.Sprintf(`SELECT o.id,coalesce(o.customer_id,0),CASE WHEN o.portal_service_code IN ('direct_ship','product_order','processing_ship') THEN coalesce(o.receiver_name,'') ELSE coalesce(nullif(o.receiver_name,''),nullif(c.contact,''),c.name,'') END,CASE WHEN o.portal_service_code IN ('direct_ship','product_order','processing_ship') THEN coalesce(o.receiver_phone,'') ELSE coalesce(nullif(o.receiver_phone,''),c.phone,'') END,
 md5(to_jsonb(o)::text || coalesce((SELECT ':'||revision::text FROM %[1]s.shipping_return_current),'')),
 coalesce(to_char(o.order_date,'YYYY-MM-DD'),''),coalesce(o.order_no,''),coalesce(c.name,''),coalesce(o.receiver_name,''),coalesce(o.receiver_phone,''),o.shipping_correction_id IS NOT NULL
 FROM %[1]s.orders o LEFT JOIN %[1]s.customers c ON c.id=o.customer_id WHERE %[2]s AND coalesce(o.ship_tracking_no,'')='' AND NOT EXISTS(SELECT 1 FROM %[1]s.order_shipping_trackings t WHERE t.order_id=o.id) AND coalesce(o.ship_method,'') NOT IN ('pickup','self_pickup','local_delivery')`, s, strings.Join(where, " AND "))
}
func (r Repository) ImportShippingReturn(ctx context.Context, actor, name, hash string, t d.Template, items []d.Row) (d.Batch, error) {
	var b d.Batch
	tx, e := r.pool.Begin(ctx)
	if e != nil {
		return b, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('freight-actual-posting'))`); e != nil {
		return b, e
	}
	key := fmt.Sprintf("%s:%s:%d", hash, t.ID, t.Revision)
	e = tx.QueryRow(ctx, fmt.Sprintf(`SELECT id FROM %s.shipping_return_batches WHERE file_key=$1`, r.schema), key).Scan(&b.ID)
	if e == nil {
		if e = r.activateReturnBatchTx(ctx, tx, b.ID); e != nil {
			return b, e
		}
		visible, err := r.customerReturnRowsTx(ctx, tx, b.ID)
		if err != nil {
			return b, err
		}
		backfilled, skipped, err := r.backfillReturnWeightsTx(ctx, tx, actor, b.ID, items, visible)
		if err != nil {
			return b, err
		}
		if err = r.rematchShippingReturnTx(ctx, tx, actor, b.ID, nil, visible); err != nil {
			return b, err
		}
		out, err := r.finishReturnBatchTx(ctx, tx, b.ID)
		out.Rematched = true
		out.WeightBackfilled, out.WeightSkipped = backfilled, skipped
		return out, err
	}
	if e != pgx.ErrNoRows {
		return b, e
	}
	var differentTemplate bool
	if e = tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.shipping_return_batches WHERE split_part(file_key, ':', 1)=$1 AND file_key<>$2)`, r.schema), hash, key).Scan(&differentTemplate); e != nil {
		return b, e
	}
	if differentTemplate {
		return b, fmt.Errorf("该文件已使用其他模板或版本导入，请使用原模板版本；未重复发货或收费")
	}
	raw, _ := json.Marshal(t)
	e = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.shipping_return_batches(file_key,filename,template,created_by)VALUES($1,$2,$3,$4)RETURNING id`, r.schema), key, name, raw, actor).Scan(&b.ID)
	if e != nil {
		return b, e
	}
	if e = r.activateReturnBatchTx(ctx, tx, b.ID); e != nil {
		return b, e
	}
	targets, e := r.returnTargets(ctx, tx, 0, "")
	if e != nil {
		return b, e
	}
	// Duplicate waybills collapse only if their recipient and cost agree; conflicts never auto-apply.
	first := map[string]int{}
	for i := range items {
		v := &items[i]
		if v.Error != "" {
			continue
		}
		if j, ok := first[v.TrackingNo]; ok {
			other := &items[j]
			if other.ActualCents != v.ActualCents || other.Receiver != v.Receiver || other.Phone != v.Phone {
				other.Error = "同运单记录冲突"
				other.Status = "skipped"
				v.Error = other.Error
			} else {
				v.Error = "重复运单"
			}
			v.Status = "skipped"
		} else {
			first[v.TrackingNo] = i
		}
	}
	for _, v := range items {
		raw, _ = json.Marshal(v)
		var rid int64
		e = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.shipping_return_rows(batch_id,payload,status)VALUES($1,$2,$3)RETURNING id`, r.schema), b.ID, raw, v.Status).Scan(&rid)
		if e != nil {
			return b, e
		}
		if v.Error != "" {
			continue
		}
		for _, o := range targets[d.PhoneMatchKey(v.Phone)] {
			if ok, _ := o.matches(v); ok {
				_, e = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.shipping_return_candidates(row_id,order_id,version)VALUES($1,$2,$3)`, r.schema), rid, o.id, o.version)
				if e != nil {
					return b, e
				}
			}
		}
	}
	if e = freight.NewRepository(r.pool, r.schema).Audit(ctx, tx, actor, "shipping_return", b.ID, "import", nil, map[string]any{"file": name, "hash": hash, "rows": len(items), "customer_id": r.returnCustomerID}); e != nil {
		return b, e
	}
	// Upload only records the batch. All shipping requires explicit confirmation.
	return r.finishReturnBatchTx(ctx, tx, b.ID)
}

// A repeated upload uses the same hash, template ID and revision. Only fill
// missing metadata on uniquely matching file rows; never rerun shipment/fees.
func (r Repository) backfillReturnWeightsTx(ctx context.Context, tx pgx.Tx, actor string, batchID int64, incoming []d.Row, visible map[int64]bool) (int, int, error) {
	type existingRow struct {
		id     int64
		status string
		row    d.Row
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT id,status,payload FROM %s.shipping_return_rows WHERE batch_id=$1 ORDER BY id FOR UPDATE`, r.schema), batchID)
	if err != nil {
		return 0, 0, err
	}
	stored := []existingRow{}
	storedRows, storedTracks := map[int]int{}, map[string]int{}
	for rows.Next() {
		var v existingRow
		var raw []byte
		if err = rows.Scan(&v.id, &v.status, &raw); err == nil {
			err = json.Unmarshal(raw, &v.row)
		}
		if err != nil {
			rows.Close()
			return 0, 0, err
		}
		stored = append(stored, v)
		storedRows[v.row.RowNo]++
		storedTracks[v.row.TrackingNo]++
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, 0, err
	}
	newRows, newTracks := map[int]int{}, map[string]int{}
	byRow := map[int]d.Row{}
	for _, v := range incoming {
		newRows[v.RowNo]++
		newTracks[v.TrackingNo]++
		byRow[v.RowNo] = v
	}
	changes := []map[string]any{}
	skipped := 0
	for _, old := range stored {
		if visible != nil && !visible[old.id] {
			continue
		}
		v, found := byRow[old.row.RowNo]
		if !found {
			if old.row.SettlementWeightKG == "" && (old.status == "applied" || old.status == "pending") {
				skipped++
			}
			continue
		}
		if strings.TrimSpace(v.SettlementWeightKG) == "" {
			if v.Error != "" {
				skipped++
			}
			continue
		}
		weight, parseErr := strconv.ParseFloat(v.SettlementWeightKG, 64)
		valid := parseErr == nil && !math.IsNaN(weight) && !math.IsInf(weight, 0) && weight >= 0 && weight <= 1000
		if !valid || v.Error != "" || v.Status != "pending" || (old.status != "applied" && old.status != "pending") || old.row.Error != "" || v.RowNo <= 1 || v.TrackingNo == "" || v.TrackingNo != old.row.TrackingNo || v.ActualCents != old.row.ActualCents || newRows[v.RowNo] != 1 || newTracks[v.TrackingNo] != 1 || storedRows[old.row.RowNo] != 1 || storedTracks[old.row.TrackingNo] != 1 {
			skipped++
			continue
		}
		if old.row.SettlementWeightKG != "" {
			if old.row.SettlementWeightKG != v.SettlementWeightKG {
				skipped++
			}
			continue
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.shipping_return_rows SET payload=jsonb_set(payload,'{settlement_weight_kg}',to_jsonb($2::text),true) WHERE id=$1`, r.schema), old.id, v.SettlementWeightKG); err != nil {
			return 0, 0, err
		}
		changes = append(changes, map[string]any{"row_id": old.id, "row_no": v.RowNo, "tracking_no": v.TrackingNo, "weight_kg": v.SettlementWeightKG})
	}
	if len(changes) > 0 {
		if err = freight.NewRepository(r.pool, r.schema).Audit(ctx, tx, actor, "shipping_return", batchID, "backfill_settlement_weight", nil, map[string]any{"rows": changes, "skipped": skipped, "customer_id": r.returnCustomerID}); err != nil {
			return 0, 0, err
		}
	}
	return len(changes), skipped, nil
}
func (r Repository) SelectShippingReturn(ctx context.Context, actor string, oid, rid int64, version string) (app.FillShipmentTrackingResult, error) {
	return r.SelectShippingReturns(ctx, actor, oid, []int64{rid}, version)
}

func (r Repository) SelectShippingReturns(ctx context.Context, actor string, oid int64, ids []int64, version string) (app.FillShipmentTrackingResult, error) {
	return r.selectShippingReturn(ctx, actor, oid, ids, version, 0, nil)
}

type shippingReturnSelection struct {
	items       []d.Row
	carrierID   int64
	trackingNos []string
	replayed    bool
}

func (r Repository) lockReturnSelection(ctx context.Context, tx pgx.Tx, oid int64, ids []int64) (shippingReturnSelection, error) {
	var group shippingReturnSelection
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT r.id,r.batch_id,r.payload,coalesce((b.template->>'carrier_id')::bigint,0),r.status,coalesce(r.selected_order_id,0)
		FROM %[1]s.shipping_return_rows r JOIN %[1]s.shipping_return_batches b ON b.id=r.batch_id
		WHERE r.id=ANY($1) ORDER BY r.id FOR UPDATE OF r`, r.schema), ids)
	if err != nil {
		return group, err
	}
	defer rows.Close()
	var batchID int64
	applied := 0
	seen := make(map[string]bool, len(ids))
	for rows.Next() {
		var id, batch, carrier, selected int64
		var raw []byte
		var status string
		if err := rows.Scan(&id, &batch, &raw, &carrier, &status, &selected); err != nil {
			return group, err
		}
		if batchID != 0 && (batchID != batch || carrier != group.carrierID) {
			return group, fmt.Errorf("仅可合并同批次、同一快递公司的运单")
		}
		batchID, group.carrierID = batch, carrier
		if carrier <= 0 {
			return group, fmt.Errorf("请在物流回传模板中选择快递公司")
		}
		var item d.Row
		if err := json.Unmarshal(raw, &item); err != nil {
			return group, err
		}
		if item.Error != "" || seen[item.TrackingNo] || item.TrackingNo == "" {
			return group, fmt.Errorf("运单无效或重复，请重新核对")
		}
		seen[item.TrackingNo] = true
		switch {
		case status == "applied" && selected == oid:
			applied++
		case status != "pending":
			return group, fmt.Errorf("快递单已被使用或已跳过")
		}
		item.ID, item.BatchID = id, batch
		group.items = append(group.items, item)
		group.trackingNos = append(group.trackingNos, item.TrackingNo)
	}
	if err := rows.Err(); err != nil {
		return group, err
	}
	if len(group.items) != len(ids) {
		return group, fmt.Errorf("选中的寄件行不存在")
	}
	if applied != 0 {
		var n int
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %s.shipping_return_rows WHERE selected_order_id=$1 AND status='applied'`, r.schema), oid).Scan(&n); err != nil {
			return group, err
		}
		if applied != n || applied != len(ids) {
			return group, fmt.Errorf("部分运单已处理，所选运单与原确认不一致")
		}
		group.replayed = true
	}
	return group, nil
}

func (r Repository) selectShippingReturn(ctx context.Context, actor string, oid int64, ids []int64, version string, batchID int64, choice *app.ShippingReturnChoice) (app.FillShipmentTrackingResult, error) {
	out := app.FillShipmentTrackingResult{}
	if !d.ValidSelectionIDs(ids) || oid <= 0 || version == "" {
		return out, fmt.Errorf("请选择有效且不重复的快递单")
	}
	tx, e := r.pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('freight-actual-posting'))`); e != nil {
		return out, e
	}
	group, e := r.lockReturnSelection(ctx, tx, oid, ids)
	if e != nil {
		return out, e
	}
	if choice != nil {
		// Bulk confirmation calls the progress query once per independent shipment.
		if _, err := tx.Exec(ctx, "SET LOCAL jit = off"); err != nil {
			return out, err
		}
		item := group.items[0]
		if batchID <= 0 || item.BatchID != batchID || item.TrackingNo != choice.TrackingNo || item.ActualCents != choice.ActualCents {
			return out, app.ShippingReturnConflict("批次、单号或实际运费不一致，请刷新核对")
		}
	}
	if group.replayed {
		if r.returnCustomerID > 0 {
			var belongs bool
			e = tx.QueryRow(ctx, fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %s.orders WHERE id=$1 AND customer_id=$2)", r.schema), oid, r.returnCustomerID).Scan(&belongs)
			if e != nil {
				return out, e
			}
			if !belongs {
				return out, app.ShippingReturnConflict("订单不属于当前客户")
			}
		}
		return out, nil
	}
	if e = r.requireCurrentReturnBatchTx(ctx, tx, group.items[0].BatchID); e != nil {
		return out, e
	}
	var eligible returnOrder
	e = eligible.scan(tx.QueryRow(ctx, returnOrderSQL(r.schema)+" AND o.id=$1 FOR UPDATE OF o", oid))
	if e == pgx.ErrNoRows {
		return out, app.ShippingReturnConflict("订单不再符合回填条件")
	}
	if e != nil {
		return out, e
	}
	if r.returnCustomerID > 0 && eligible.customerID != r.returnCustomerID {
		return out, app.ShippingReturnConflict("订单不属于当前客户")
	}
	if eligible.version != version {
		return out, app.ShippingReturnConflict("订单已变化，请刷新后重新选择快递单")
	}
	for _, item := range group.items {
		if ok, reason := eligible.matches(item); !ok {
			return out, app.ShippingReturnConflict(reason)
		}
	}
	if choice != nil {
		// The upload lock serializes competing batches. Recompute both directions
		// for the current file, including not-yet-ready orders.
		matches, err := r.matchShippingReturns(ctx, tx, 0, batchID, nil, &group.items[0])
		if err != nil {
			return out, err
		}
		if len(matches) != 1 || matches[0].ID != choice.RowID || matches[0].OrderID != oid || matches[0].BulkReason != "" {
			return out, app.ShippingReturnConflict("订单和运单不再符合唯一匹配条件，请刷新核对")
		}
	}
	if eligible.correction {
		if choice != nil || len(group.items) != 1 {
			return out, app.ShippingReturnConflict("已发货更正请手工选择一票运单")
		}
		if e = r.prepareShippingRebind(ctx, tx, oid, group.carrierID); e != nil {
			return out, e
		}
	} else {
		progress, err := loadSalesProgress(ctx, tx, r.schema, []int64{oid})
		if err != nil {
			return out, err
		}
		if progress[oid] == nil || !progress[oid].CanShip {
			return out, app.ShippingReturnConflict("本单实物库存尚未全部分配或履约状态不允许发货，请先处理订单库存后刷新")
		}
	}
	tracking := app.TrackingNumbersSummary(group.trackingNos)
	var occupied bool
	e = tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %[1]s.orders o LEFT JOIN %[1]s.order_shipping_trackings x ON x.order_id=o.id WHERE o.id<>$1 AND (x.tracking_no=ANY($2) OR o.ship_tracking_no=ANY($2)))`, r.schema), oid, group.trackingNos).Scan(&occupied)
	if e != nil {
		return out, e
	}
	if occupied {
		return out, app.ShippingReturnConflict("该运单已绑定其他订单，请核对")
	}
	if _, e = appendOrderTrackingNumbersTx(ctx, tx, r.schema, oid, tracking, "shipping_return", actor); e != nil {
		return out, e
	}
	if eligible.correction {
		return r.finishShippingRebind(ctx, tx, actor, oid, group)
	}
	shipped := lookupDefaultStatusID(ctx, tx, r.schema, "ship_statuses", "已发货")
	if shipped <= 0 {
		return out, fmt.Errorf("未配置已发货状态")
	}
	_, e = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.orders SET ship_status_id=$2,logistics_company_id=$3 WHERE id=$1`, r.schema), oid, shipped, group.carrierID)
	if e != nil {
		return out, e
	}
	reason, e := freight.NewRepository(r.pool, r.schema).ConfirmShippingReturnCostsTx(ctx, tx, oid, group.carrierID, group.items, actor)
	if e != nil {
		return out, e
	}
	var shipmentID int64
	e = tx.QueryRow(ctx, fmt.Sprintf(`WITH changed AS(UPDATE %[1]s.order_shipment_orders SET tracking_no=$2,shipped_at=now() WHERE id=(SELECT id FROM %[1]s.order_shipment_orders WHERE order_id=$1 ORDER BY id DESC LIMIT 1)RETURNING shipment_id) UPDATE %[1]s.order_shipments SET status='shipped' WHERE id IN(SELECT shipment_id FROM changed) RETURNING id`, r.schema), oid, tracking).Scan(&shipmentID)
	if e != nil && e != pgx.ErrNoRows {
		return out, e
	}
	if e = r.deductOrderAllocatedStockTx(ctx, tx, oid, actor); e != nil {
		if errors.Is(e, errFactoryVariantShortage) {
			return out, app.ShippingReturnConflict(e.Error())
		}
		if errors.Is(e, errReservedVariantMismatch) {
			return out, app.ShippingReturnConflict("实际成品批次与预留的规格版本不符，请核对原分配批次")
		}
		var pgErr *pgconn.PgError
		if errors.As(e, &pgErr) && pgErr.Code == "23514" && strings.HasPrefix(pgErr.Message, "bom_variant_not_current:") {
			return out, app.ShippingReturnConflict("无法核实历史规格版本的出库依据，请核对订单行、批次和仓库")
		}
		return out, e
	}
	audit := tracking + " · " + reason
	if choice != nil {
		audit = fmt.Sprintf("批量回填 · 批次 %d · 第 %d 行 · %s", batchID, group.items[0].RowNo, audit)
	}
	if e = r.insertShippingAuditTx(ctx, tx, actor, oid, "shipping_return", audit); e != nil {
		return out, e
	}
	if e = recordShipmentNotices(ctx, tx, r.schema, oid, shipmentID, tracking); e != nil {
		return out, e
	}
	_, e = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.shipping_return_rows SET status='applied',selected_order_id=$2,result=$3 WHERE id=ANY($1)`, r.schema), ids, oid, reason)
	if e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	out.Updated = 1
	out.Total = 1
	out.OrderIDs = []int64{oid}
	return out, nil
}

// ConfirmShippingReturn is one independent transaction of a reviewed batch.
// Manual multi-parcel selections keep their existing group semantics.
func (r Repository) ConfirmShippingReturn(ctx context.Context, actor string, batchID int64, choice app.ShippingReturnChoice) (app.FillShipmentTrackingResult, error) {
	return r.selectShippingReturn(ctx, actor, choice.OrderID, []int64{choice.RowID}, choice.Version, batchID, &choice)
}
