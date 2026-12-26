// Package orderreview owns the write barrier shared by entry, import, and closing.
package orderreview

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Queryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func Enabled(ctx context.Context, q Queryer, s string) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", s+".order_finance_reviews").Scan(&ok)
	return ok, err
}
func Lock(ctx context.Context, tx pgx.Tx, s string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, s+":finance-period")
	return err
}

// Pay status and proof are intentionally absent from the eligibility expression.
const Eligible = `NOT coalesce(o.is_void,false) AND coalesce(o.confirmation_status,'accepted') NOT IN ('pending','rejected','cancelled') AND coalesce(to_jsonb(o)->>'resolution_status','')<>'cancelled'`

func CheckClosing(ctx context.Context, q Queryer, s, month string) error {
	if ok, err := Enabled(ctx, q, s); err != nil || !ok {
		return err
	}
	var pending int
	err := q.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %[1]s.orders o
 WHERE `+Eligible+` AND o.order_date>=$1::date AND o.order_date<$1::date+interval '1 month'
 AND (o.finance_actual_cents IS NULL OR EXISTS(SELECT 1 FROM %[1]s.order_finance_corrections c WHERE c.order_id=o.id AND c.status='pending'))`, s), month+"-01").Scan(&pending)
	if err != nil {
		return err
	}
	if pending > 0 {
		return fmt.Errorf("本月还有 %d 张订单待对账或待更正，请先在订单对账中处理", pending)
	}
	return nil
}
func EnsureSchema(ctx context.Context, p *pgxpool.Pool, s string) error {
	// The nullable projection permits indexed month-close checks and amount queries
	// without interpreting payment markers. History always lives in the append-only reviews.
	_, err := p.Exec(ctx, fmt.Sprintf(`
 ALTER TABLE %[1]s.orders ADD COLUMN IF NOT EXISTS finance_actual_cents bigint CHECK(finance_actual_cents>=0);
 CREATE TABLE IF NOT EXISTS %[1]s.order_finance_reviews(
 id bigserial PRIMARY KEY, order_id bigint NOT NULL REFERENCES %[1]s.orders(id), revision text NOT NULL,
 actual_cents bigint NOT NULL CHECK(actual_cents>=0), receivable_cents bigint NOT NULL, snapshot jsonb NOT NULL,
 actor text NOT NULL,confirmed_at timestamptz NOT NULL DEFAULT now(),note text NOT NULL DEFAULT '',correction_id bigint);
 CREATE INDEX IF NOT EXISTS order_finance_latest_idx ON %[1]s.order_finance_reviews(order_id,id DESC);
 CREATE TABLE IF NOT EXISTS %[1]s.order_finance_corrections(
 id bigserial PRIMARY KEY,order_id bigint NOT NULL REFERENCES %[1]s.orders(id),revision text NOT NULL,
 actor text NOT NULL,created_at timestamptz NOT NULL DEFAULT now(), command jsonb NOT NULL, changes jsonb NOT NULL,
 before_snapshot jsonb NOT NULL,proposed_snapshot jsonb NOT NULL,proposed_cents bigint NOT NULL,
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','approved','adjusted','rejected')),
 decided_at timestamptz,decided_by text,note text,adjustment_id bigint);
 CREATE UNIQUE INDEX IF NOT EXISTS order_finance_one_pending ON %[1]s.order_finance_corrections(order_id) WHERE status='pending';
 CREATE INDEX IF NOT EXISTS order_finance_correction_history ON %[1]s.order_finance_corrections(order_id,id DESC);
 CREATE OR REPLACE FUNCTION %[1]s.guard_reviewed_sales_order() RETURNS trigger LANGUAGE plpgsql AS $body$
 DECLARE oid bigint; old_month text;new_month text;locked boolean; k text; before_row jsonb;after_row jsonb;
 BEGIN
  IF TG_TABLE_NAME='orders' THEN
   oid:=coalesce(NEW.id,OLD.id);old_month:=to_char(OLD.order_date,'YYYY-MM');new_month:=to_char(NEW.order_date,'YYYY-MM');
   locked:=OLD.finance_actual_cents IS NOT NULL;
  ELSE
   oid:=coalesce(NEW.order_id,OLD.order_id);
   IF TG_OP='UPDATE' AND OLD.order_id IS DISTINCT FROM NEW.order_id THEN
     IF EXISTS(SELECT 1 FROM %[1]s.orders o WHERE id=OLD.order_id AND (o.finance_actual_cents IS NOT NULL OR EXISTS(SELECT 1 FROM %[1]s.finance_monthly_reports m WHERE m.month=to_char(o.order_date,'YYYY-MM') AND m.status IN('closed','adjusted')))) THEN RAISE EXCEPTION '财务已完成对账，请提交财务更正'; END IF;
   END IF;
   SELECT finance_actual_cents IS NOT NULL,to_char(order_date,'YYYY-MM') INTO locked,old_month FROM %[1]s.orders WHERE id=oid FOR UPDATE;
  END IF;
  IF current_setting('kferp.review_order',true) IS DISTINCT FROM oid::text THEN
   IF TG_OP='UPDATE' THEN
    before_row:=to_jsonb(OLD);after_row:=to_jsonb(NEW);
    -- Fulfilment progress, document generation, and separate resolution events
    -- are not silent edits of commercial data.
    IF NOT EXISTS(SELECT 1 FROM unnest(TG_ARGV) col WHERE before_row->col IS DISTINCT FROM after_row->col) THEN RETURN NEW;END IF;
   END IF;
   IF locked THEN RAISE EXCEPTION '财务已完成对账，请提交财务更正'; END IF;
   IF EXISTS (SELECT 1 FROM %[1]s.finance_monthly_reports WHERE month IN(old_month,new_month) AND status IN('closed','adjusted')) THEN
      RAISE EXCEPTION '订单所属账期已结账，请提交财务更正';
   END IF;
  END IF;
  IF TG_OP='DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
 END $body$;
 DROP TRIGGER IF EXISTS protect_reviewed_order ON %[1]s.orders;
 CREATE TRIGGER protect_reviewed_order BEFORE INSERT OR UPDATE OR DELETE ON %[1]s.orders FOR EACH ROW
 EXECUTE FUNCTION %[1]s.guard_reviewed_sales_order('customer_id','order_date','document_date','order_no','total_amount','grand_total','shipping_amount','discount_amount','other_fee','other_fee_note','rounding_amount','outsource_total_fee','pay_status_id','payment_method','payment_goods_amount','payment_shipping_amount','payment_voucher_asset_id','prepayment_amount','receiver_name','receiver_phone','receiver_address','receiver_company','notes','is_void','finance_actual_cents','order_type_id','source_id','delivery_mode','delivery_warehouse_code');
 DROP TRIGGER IF EXISTS protect_reviewed_items ON %[1]s.order_items;
 CREATE TRIGGER protect_reviewed_items BEFORE INSERT OR UPDATE OR DELETE ON %[1]s.order_items FOR EACH ROW
 EXECUTE FUNCTION %[1]s.guard_reviewed_sales_order('order_id','item_name','qty','unit','spec','unit_price','product_id','line_total','discount_amount','item_note','operation_notes_json','bom_spec_id','bom_variant_id','price_tier_id','discount_type','discount_value');
 `, s))
	return err
}
