package sales

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/sales"
	pg "orderapp/internal/infrastructure/postgres"
	freightpg "orderapp/internal/infrastructure/postgres/freight"
	review "orderapp/internal/infrastructure/postgres/orderreview"
	"sort"
	"strconv"
	"strings"
)

const reviewedError = "财务已完成对账，请提交财务更正"

func (r Repository) checkReviewStatus(ctx context.Context, tx pgx.Tx, id int64) error {
	if ok, err := review.Enabled(ctx, tx, r.schema); !ok || err != nil {
		return err
	}
	if err := review.Lock(ctx, tx, r.schema); err != nil {
		return err
	}
	var locked bool
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT o.finance_actual_cents IS NOT NULL OR EXISTS(SELECT 1 FROM %[1]s.finance_monthly_reports m WHERE m.month=to_char(o.order_date,'YYYY-MM') AND m.status IN ('closed','adjusted')) FROM %[1]s.orders o WHERE id=$1 FOR UPDATE`, r.schema), id).Scan(&locked)
	if err != nil {
		return err
	}
	if locked {
		return app.NewOrderEditConflictError(reviewedError)
	}
	return nil
}

func (r Repository) reviewEditGate(ctx context.Context, tx pgx.Tx, cmd *app.SaveOrderCommand) (*app.SaveOrderResult, error) {
	cmd.FinanceEditable = false
	enabled, err := review.Enabled(ctx, tx, r.schema)
	if err != nil {
		return nil, err
	}
	if !enabled {
		if cmd.SubmitCorrection {
			return nil, fmt.Errorf("财务对账未启用")
		}
		return nil, nil
	}
	if err = review.Lock(ctx, tx, r.schema); err != nil {
		return nil, err
	}
	var no, month string
	var locked, closed, destClosed, pending, adjusted bool
	target := cmd.OrderDate.Format("2006-01")
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT o.order_no,coalesce(to_char(o.order_date,'YYYY-MM'),''),o.finance_actual_cents IS NOT NULL,
 EXISTS(SELECT 1 FROM %[1]s.finance_monthly_reports m WHERE m.month=to_char(o.order_date,'YYYY-MM') AND m.status IN ('closed','adjusted')),
 EXISTS(SELECT 1 FROM %[1]s.finance_monthly_reports m WHERE m.month=$2 AND m.status IN ('closed','adjusted')),
 EXISTS(SELECT 1 FROM %[1]s.order_finance_corrections c WHERE c.order_id=o.id AND c.status='pending'),
 EXISTS(SELECT 1 FROM %[1]s.order_finance_corrections c WHERE c.order_id=o.id AND c.status='adjusted')
 FROM %[1]s.orders o WHERE o.id=$1 FOR UPDATE`, r.schema), cmd.EditID, target).Scan(&no, &month, &locked, &closed, &destClosed, &pending, &adjusted)
	if err != nil {
		return nil, err
	}
	if month != target && (closed || destClosed) {
		return nil, app.NewOrderEditConflictError("不能跨已结账月份移动订单，请保留原账期并办理调整")
	}
	ordinary, err := standardReviewOrder(ctx, tx, r.schema, cmd.EditID)
	if err != nil {
		return nil, err
	}
	cmd.FinanceEditable = ordinary && !cmd.CustomerSubmission && !cmd.RequireConfirmation
	if r.applyingFinanceOrder == cmd.EditID {
		return nil, nil
	}
	if !locked && !closed {
		if cmd.SubmitCorrection {
			return nil, app.NewOrderEditConflictError("订单尚未对账，请刷新后直接编辑")
		}
		return nil, nil
	}
	if pending || adjusted {
		return nil, app.NewOrderEditConflictError("本单已有更正待处理或已完成结账后调整，请先核对处理记录")
	}
	if !cmd.SubmitCorrection || !cmd.FinanceEditable {
		return nil, app.NewOrderEditConflictError(reviewedError)
	}
	if cmd.ExpectedEditRevision == "" || strings.TrimSpace(cmd.Actor) == "" {
		return nil, fmt.Errorf("请刷新订单后申请更正")
	}
	revision, err := currentOrderEditRevisionTx(ctx, tx, r.schema, cmd.EditID)
	if err != nil {
		return nil, err
	}
	if revision != cmd.ExpectedEditRevision {
		return nil, app.NewOrderEditConflictError("订单已变化，请刷新核对后重新提交")
	}
	return r.proposeCorrection(ctx, tx, *cmd, no)
}

// Only the current order is delegated to the regular pricing/validation code,
// within a savepoint for previews or the review transaction for approval.
func (r Repository) saveReviewedVersion(ctx context.Context, tx pgx.Tx, cmd app.SaveOrderCommand) error {
	if _, err := tx.Exec(ctx, "SELECT set_config('kferp.review_order',$1,true)", strconv.FormatInt(cmd.EditID, 10)); err != nil {
		return err
	}
	r.orderTx = tx
	r.applyingFinanceOrder = cmd.EditID
	cmd.SubmitCorrection = false
	_, err := r.SaveOrder(ctx, cmd)
	return err
}

type savedReviewCommand struct {
	Order  app.SaveOrderCommand
	Frozen []bool
	Legacy bool
}

func packCommand(cmd app.SaveOrderCommand) ([]byte, error) {
	p := savedReviewCommand{Order: cmd, Legacy: cmd.LegacyEmployeeFreight}
	for _, it := range cmd.Items {
		p.Frozen = append(p.Frozen, it.PreserveExistingSnapshot)
	}
	return json.Marshal(p)
}
func unpackCommand(b []byte) (app.SaveOrderCommand, error) {
	var saved savedReviewCommand
	if err := json.Unmarshal(b, &saved); err != nil {
		return saved.Order, err
	}
	if len(saved.Frozen) != len(saved.Order.Items) {
		return saved.Order, fmt.Errorf("商品快照已变化")
	}
	for i := range saved.Frozen {
		saved.Order.Items[i].PreserveExistingSnapshot = saved.Frozen[i]
	}
	saved.Order.LegacyEmployeeFreight = saved.Legacy
	return saved.Order, nil
}

type reviewSnapshot map[string]string
type reviewChange struct {
	Label  string `json:"label"`
	Before string `json:"before"`
	After  string `json:"after"`
}

func reviewChanges(before, after reviewSnapshot) []reviewChange {
	var out []reviewChange
	for k, v := range after {
		if k != "凭证链接" && v != before[k] {
			out = append(out, reviewChange{k, before[k], v})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	return out
}
func (r Repository) reviewSnapshot(ctx context.Context, tx pgx.Tx, id int64) (reviewSnapshot, int64, error) {
	var snap reviewSnapshot
	var cents int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT jsonb_build_object(
 '客户',coalesce(c.name,'')||' #'||o.customer_id::text,'订单日期',to_char(o.order_date,'YYYY-MM-DD'),
 '货款',o.total_amount::text,'运费',o.shipping_amount::text,'优惠',o.discount_amount::text,'其他费用',o.other_fee::text,
 '订单应收',(`+financeAmount+`/100.0)::numeric(18,2)::text,'备注',o.notes,'付款登记',ps.name,
 '付款方式',o.payment_method,'付款凭证',coalesce(v.id::text,'无'),'凭证链接',CASE WHEN v.id IS NOT NULL THEN '/assets/'||v.object_key ELSE '' END,
 '收件人',to_jsonb(o)->>'receiver_name','收件单位',to_jsonb(o)->>'receiver_company','电话',to_jsonb(o)->>'receiver_phone','收件地址',to_jsonb(o)->>'receiver_address',
 '已登记预付款',to_jsonb(o)->>'prepayment_amount','登记货款',to_jsonb(o)->>'payment_goods_amount','登记运费',to_jsonb(o)->>'payment_shipping_amount',
 '其他费用说明',to_jsonb(o)->>'other_fee_note','单据日期',to_jsonb(o)->>'document_date','交付方式',to_jsonb(o)->>'delivery_mode','留厂仓库',to_jsonb(o)->>'delivery_warehouse_code',
 '发货仓库',to_jsonb(o)->>'source_warehouse','运费方式',coalesce((SELECT concat(f.snapshot_json->>'charge_mode',' / 包邮 ',f.snapshot_json->>'free_shipping',' / 模板 ',f.snapshot_json->>'template_id') FROM %[1]s.order_freight_snapshots f WHERE f.order_id=o.id),''),
 '负责人类型',to_jsonb(o)->>'responsible_party_type','发件人',to_jsonb(o)->>'sender_id',
 '订单来源',to_jsonb(o)->>'source_id','订单类型',to_jsonb(o)->>'order_type_id','负责人',to_jsonb(o)->>'responsible_party_id',
 '物流',to_jsonb(o)->>'ship_method','发货状态',to_jsonb(o)->>'ship_status_id','运单号',to_jsonb(o)->>'ship_tracking_no',
 '代加工费用',to_jsonb(o)->>'outsource_total_fee','取整',to_jsonb(o)->>'round_to_int',
 '商品',coalesce((SELECT string_agg(concat(i.item_name,' / ',i.spec,' × ',i.qty,i.unit,'，单价 ',i.unit_price,'，小计 ',to_jsonb(i)->>'line_total','，备注 ',to_jsonb(i)->>'item_note',
 '，商品/规格/版本 ',to_jsonb(i)->>'product_id','/',to_jsonb(i)->>'bom_spec_id','/',to_jsonb(i)->>'bom_variant_id',
 '，客户别名 ',to_jsonb(i)->>'customer_product_alias_id','，价表 ',to_jsonb(i)->>'bean_list_publication_id','，价格档 ',to_jsonb(i)->>'price_tier_id',
 '，折扣 ',to_jsonb(i)->>'discount_type',' ',to_jsonb(i)->>'discount_value','，操作备注 ',to_jsonb(i)->>'operation_notes_json'),'；' ORDER BY coalesce((to_jsonb(i)->>'line_no')::int,0),i.id)
 FROM %[1]s.order_items i WHERE i.order_id=o.id AND coalesce((to_jsonb(i)->>'line_no')::int,1)>=0),'')
 ),`+financeAmount+` FROM %[1]s.orders o LEFT JOIN %[1]s.customers c ON c.id=o.customer_id
 LEFT JOIN %[1]s.pay_statuses ps ON ps.id=o.pay_status_id LEFT JOIN %[1]s.sales_order_assets v ON v.id=o.payment_voucher_asset_id AND v.kind='payment_voucher' WHERE o.id=$1`, r.schema), id).Scan(&snap, &cents)
	return snap, cents, err
}
func (r Repository) proposeCorrection(ctx context.Context, tx pgx.Tx, cmd app.SaveOrderCommand, no string) (*app.SaveOrderResult, error) {
	before, _, err := r.reviewSnapshot(ctx, tx, cmd.EditID)
	if err != nil {
		return nil, err
	}
	raw, err := packCommand(cmd)
	if err != nil {
		return nil, err
	}
	preview, err := tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	if err = r.saveReviewedVersion(ctx, preview, cmd); err != nil {
		_ = preview.Rollback(ctx)
		return nil, err
	}
	proposed, cents, err := r.reviewSnapshot(ctx, preview, cmd.EditID)
	if rb := preview.Rollback(ctx); rb != nil {
		return nil, rb
	}
	if err != nil {
		return nil, err
	}
	changes := reviewChanges(before, proposed)
	if len(changes) == 0 {
		return nil, fmt.Errorf("订单内容没有变化")
	}
	var id int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.order_finance_corrections(order_id,revision,actor,command,changes,before_snapshot,proposed_snapshot,proposed_cents)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, r.schema), cmd.EditID, cmd.ExpectedEditRevision, cmd.Actor, raw, changes, before, proposed, cents).Scan(&id)
	if err != nil {
		return nil, err
	}
	if err = pg.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "order_finance_correction", &id, "request", nil, nil, nil, pg.AuditMeta{"order_id": cmd.EditID, "proposed_cents": cents}); err != nil {
		return nil, err
	}
	return &app.SaveOrderResult{OrderID: cmd.EditID, OrderNo: no, Edited: true, CorrectionID: id}, nil
}

func (r Repository) ReviewOrders(ctx context.Context, c app.OrderFinanceCommand) error {
	if err := c.Validate(); err != nil {
		return err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if c.Action == "approve" {
		if err = freightpg.LockOrderFreight(ctx, tx); err != nil {
			return err
		}
	}
	if err = review.Lock(ctx, tx, r.schema); err != nil {
		return err
	}
	sort.Slice(c.Items, func(i, j int) bool { return c.Items[i].OrderID < c.Items[j].OrderID })
	for _, v := range c.Items {
		if err = r.reviewOne(ctx, tx, c, v); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
func (r Repository) reviewOne(ctx context.Context, tx pgx.Tx, c app.OrderFinanceCommand, v app.OrderFinanceDecision) error {
	id := v.OrderID
	token, total, state, err := r.lockedFinanceRow(ctx, tx, id)
	if err != nil {
		return err
	}
	if token != v.EditRevision {
		return app.NewOrderEditConflictError("订单或收款记录已变化，请刷新后重新核对")
	}
	if c.Action == "confirm" {
		if state.Status != "pending" || state.CorrectionID > 0 {
			return app.NewOrderEditConflictError("订单已对账或需先处理更正申请")
		}
	} else {
		if v.CorrectionID != state.CorrectionID {
			return app.NewOrderEditConflictError("申请已处理或发生变化，请刷新")
		}
		if err = r.decideCorrection(ctx, tx, c, v, total, state.Status); err != nil {
			return err
		}
		if c.Action != "approve" {
			return nil
		}
	}
	snap, receivable, err := r.reviewSnapshot(ctx, tx, id)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "SELECT set_config('kferp.review_order',$1,true)", strconv.FormatInt(id, 10)); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.orders SET finance_actual_cents=$2 WHERE id=$1`, r.schema), id, *v.ActualCents); err != nil {
		return err
	}
	var rid int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.order_finance_reviews(order_id,revision,actual_cents,receivable_cents,snapshot,actor,note,correction_id) VALUES($1,$2,$3,$4,$5,$6,$7,NULLIF($8,0)) RETURNING id`, r.schema), id, token, *v.ActualCents, receivable, snap, c.Actor, v.Note, v.CorrectionID).Scan(&rid)
	if err != nil {
		return err
	}
	return pg.AuditInsertTx(ctx, tx, r.schema, c.Actor, "order_finance_review", &rid, c.Action, nil, nil, nil, pg.AuditMeta{"order_id": id, "actual_cents": *v.ActualCents, "receivable_cents": receivable, "correction_id": v.CorrectionID})
}
func (r Repository) decideCorrection(ctx context.Context, tx pgx.Tx, c app.OrderFinanceCommand, v app.OrderFinanceDecision, total int64, status string) error {
	var rev string
	var encoded []byte
	var proposed reviewSnapshot
	var proposedCents int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT revision,command,proposed_snapshot,proposed_cents FROM %s.order_finance_corrections WHERE id=$1 AND order_id=$2 AND status='pending' FOR UPDATE`, r.schema), v.CorrectionID, v.OrderID).Scan(&rev, &encoded, &proposed, &proposedCents)
	if err != nil {
		return err
	}
	var adjID int64
	decision := "rejected"
	if c.Action != "reject" {
		current, e := currentOrderEditRevisionTx(ctx, tx, r.schema, v.OrderID)
		if e != nil {
			return e
		}
		if current != rev {
			return app.NewOrderEditConflictError("原单内容已变化，请退回申请后按新版本提交")
		}
		if c.Action == "approve" && status == "confirmed" {
			cmd, e := unpackCommand(encoded)
			if e != nil {
				return e
			}
			if cmd.EditID != v.OrderID || cmd.ExpectedEditRevision != current {
				return fmt.Errorf("更正申请版本不匹配")
			}
			if e = r.saveReviewedVersion(ctx, tx, cmd); e != nil {
				return e
			}
			after, newCents, e := r.reviewSnapshot(ctx, tx, v.OrderID)
			if e != nil {
				return e
			}
			if newCents != proposedCents || len(reviewChanges(proposed, after)) != 0 {
				return app.NewOrderEditConflictError("更正后内容与预览不一致，请退回重新提交")
			}
			decision = "approved"
		} else if c.Action == "adjust" && status == "closed" {
			decision = "adjusted"
			if delta := proposedCents - total; delta != 0 {
				err = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %[1]s.finance_adjustments(month,type,amount,reason,note,actor)
      SELECT to_char(order_date,'YYYY-MM'),'revenue',$2::numeric/100,'已结账订单更正 '||order_no,$3,$4 FROM %[1]s.orders WHERE id=$1 RETURNING id`, r.schema), v.OrderID, delta, v.Note, c.Actor).Scan(&adjID)
				if err != nil {
					return err
				}
				_, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.finance_monthly_reports SET status='adjusted',updated_at=now() WHERE month=(SELECT to_char(order_date,'YYYY-MM') FROM %[1]s.orders WHERE id=$1)`, r.schema), v.OrderID)
				if err != nil {
					return err
				}
			}
		} else {
			return fmt.Errorf("请按当前账期处理更正申请")
		}
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.order_finance_corrections SET status=$2,decided_by=$3,note=$4,decided_at=now(),adjustment_id=NULLIF($5,0) WHERE id=$1`, r.schema), v.CorrectionID, decision, c.Actor, v.Note, adjID); err != nil {
		return err
	}
	return pg.AuditInsertTx(ctx, tx, r.schema, c.Actor, "order_finance_correction", &v.CorrectionID, decision, nil, nil, &v.Note, pg.AuditMeta{"order_id": v.OrderID, "adjustment_id": adjID, "proposed_cents": proposedCents})
}

func (r Repository) finishCorrection(ctx context.Context, tx pgx.Tx) error {
	if r.orderTx == nil {
		return tx.Commit(ctx)
	}
	return nil
}
