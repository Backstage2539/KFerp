package sales

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	salesapp "orderapp/internal/application/sales"
)

// Finance reviews belong to employee sales. Customer submissions and contract
// fulfillment have their own confirmation, pricing and goods ownership paths.
func standardReviewOrder(ctx context.Context, q orderEditabilityQueryer, schema string, id int64) (bool, error) {
	var eligible bool
	err := q.QueryRow(ctx, fmt.Sprintf(`SELECT to_regclass($1) IS NOT NULL AND NOT coalesce(o.is_void,false)
  AND coalesce(to_jsonb(o)->>'fulfillment_mode','')=''
  AND NOT coalesce((to_jsonb(o)->>'confirmation_required')::boolean,false)
  FROM %s.orders o WHERE o.id=$2`, schema), schema+".order_finance_reviews", id).Scan(&eligible)
	return eligible, err
}

func ensureOrderEditFollowups(ctx context.Context, pool *pgxpool.Pool, schema string) error {
	_, err := pool.Exec(ctx, fmt.Sprintf(`
 CREATE TABLE IF NOT EXISTS %[1]s.order_edit_followups(
   id BIGSERIAL PRIMARY KEY,order_id BIGINT NOT NULL REFERENCES %[1]s.orders(id),
   summary TEXT NOT NULL,actor TEXT NOT NULL,created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
   before_order JSONB NOT NULL,after_order JSONB NOT NULL,
   resolved_at TIMESTAMPTZ,resolved_by TEXT NOT NULL DEFAULT '',resolution TEXT NOT NULL DEFAULT ''
 );
 CREATE INDEX IF NOT EXISTS order_edit_followups_pending_idx ON %[1]s.order_edit_followups(order_id,id) WHERE resolved_at IS NULL;
 `, schema))
	return err
}

// Compare the server's actual persisted rows, not a client-provided diff.
// A pure price, voucher or freight correction has no physical stock effect.
type editDeliveryLine struct {
	Product int64   `json:"product_id"`
	SpecID  int64   `json:"bom_spec_id"`
	Variant int64   `json:"bom_variant_id"`
	Spec    string  `json:"spec"`
	Unit    string  `json:"unit"`
	Qty     float64 `json:"qty"`
}
type editOrderBasis struct {
	Customer  int64              `json:"customer_id"`
	Receiver  string             `json:"receiver_name"`
	Phone     string             `json:"receiver_phone"`
	Address   string             `json:"receiver_address"`
	Company   string             `json:"receiver_company"`
	Delivery  string             `json:"delivery_mode"`
	Warehouse string             `json:"delivery_warehouse_code"`
	Tracking  string             `json:"ship_tracking_no"`
	Shipping  float64            `json:"shipping_amount"`
	Amount    float64            `json:"grand_total"`
	Date      string             `json:"order_date"`
	Items     []editDeliveryLine `json:"order_items"`
}

func deliveryLines(lines []editDeliveryLine) map[editDeliveryLine]int {
	out := make(map[editDeliveryLine]int, len(lines))
	for _, v := range lines {
		out[v]++
	}
	return out
}
func editFollowupSummary(s salesapp.OrderEditState, before, after string, billed, actualFreight bool) (string, error) {
	var a, b editOrderBasis
	if err := json.Unmarshal([]byte(before), &a); err != nil {
		return "", err
	}
	if err := json.Unmarshal([]byte(after), &b); err != nil {
		return "", err
	}
	changed := a.Customer != b.Customer || a.Delivery != b.Delivery || a.Warehouse != b.Warehouse || !reflect.DeepEqual(deliveryLines(a.Items), deliveryLines(b.Items))
	var tasks []string
	productionStarted := !salesapp.EvaluateOrderEditability(salesapp.OrderEditState{ProcessStatus: s.ProcessStatus}).CanEdit
	if changed && (s.HasWorkOrder || s.HasProductionPlan || s.HasProduceBatch || productionStarted) {
		tasks = append(tasks, "生产需求变更，请核对原计划及已执行工单")
	}
	if changed && (s.HasStockAllocation || s.HasStockDeduction) {
		tasks = append(tasks, "请核对库存预留、出库及需补退的差额")
	}
	if (changed || a.Receiver != b.Receiver || a.Phone != b.Phone || a.Address != b.Address || a.Company != b.Company || a.Tracking != b.Tracking) && hasRecordedShipment(s) {
		tasks = append(tasks, "请核对已发货商品、收件信息及补退安排")
	}
	if billed && (changed || a.Amount != b.Amount || a.Date != b.Date || a.Shipping != b.Shipping) {
		tasks = append(tasks, "请核对已发出的客户账单与最新订单差额")
	}
	if actualFreight && (changed || a.Shipping != b.Shipping || a.Tracking != b.Tracking || a.Address != b.Address) {
		tasks = append(tasks, "请核对已确认的实际运费与客户收费差额")
	}
	return strings.Join(tasks, "。"), nil
}

func hasRecordedShipment(s salesapp.OrderEditState) bool {
	return s.HasShipment || !salesapp.EvaluateOrderEditability(salesapp.OrderEditState{ShipStatus: s.ShipStatus}).CanEdit
}

func (r Repository) recordEditFollowupTx(ctx context.Context, tx pgx.Tx, id int64, s salesapp.OrderEditState, actor, before, after string) error {
	var billed, actual bool
	if relationExistsTx(ctx, tx, r.schema+".customer_settlement_lines") {
		err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.customer_settlement_lines l WHERE source_type='order' AND source_id=$1 AND reversed_at IS NULL AND settlement_batch_id IS NOT NULL)`, r.schema), id).Scan(&billed)
		if err != nil {
			return err
		}
	}
	if relationExistsTx(ctx, tx, r.schema+".freight_actual_shipments") {
		err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.freight_actual_shipments AS s WHERE order_id=$1 AND revision>0 AND to_jsonb(s)->>'released_at' IS NULL)`, r.schema), id).Scan(&actual)
		if err != nil {
			return err
		}
	}
	summary, err := editFollowupSummary(s, before, after, billed, actual)
	if err != nil || summary == "" {
		return err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.order_edit_followups(order_id,summary,actor,before_order,after_order) VALUES ($1,$2,$3,$4::jsonb,$5::jsonb)`, r.schema), id, summary, actor, before, after)
	return err
}

// Keep the foreign keys on production and shipment history. As on a direct
// shipment revision, a removed line no longer contributes units, revenue or
// weight. A non-current sequence keeps its snapshot out of later line updates.
func retireSalesOrderLinesTx(ctx context.Context, tx pgx.Tx, schema string, id int64, keep []int64) error {
	_, err := tx.Exec(ctx, fmt.Sprintf(`
 WITH retiring AS (
    SELECT id, LEAST(0,(SELECT min(line_no) FROM %[1]s.order_items WHERE order_id=$1))
                 - row_number() OVER (ORDER BY line_no,id) AS historical_no
    FROM %[1]s.order_items WHERE order_id=$1 AND line_no>=0 AND NOT(id=ANY($2::bigint[]))
 )
 UPDATE %[1]s.order_items i SET line_no=r.historical_no,qty=0,line_total=0,line_total_before_discount=0,
 discount_amount=0,matched_price_qty=0,material_item_weight_g=0,logistics_item_weight_g=0,
 weight_snapshot_json=COALESCE(weight_snapshot_json,'{}')||'{"qty":0,"material_item_weight_g":0,"logistics_item_weight_g":0}'::jsonb
 FROM retiring r WHERE i.id=r.id`, schema), id, keep)
	return err
}

// Same bind order as orderItemsInsertSQL, with the verified original item ID
// at the end. Unsubmitted fulfillment columns stay on their original row.
func orderItemUpdateSQL(schema string) string {
	return fmt.Sprintf(`UPDATE %s.order_items SET
 line_no=$2,product_id=$3,bom_spec_id=$4,bom_variant_id=$5,
 customer_product_alias_id=$6,customer_product_reference_id=$7,material_source_mode=COALESCE($8,material_source_mode),
 customer_product_display_name_snapshot=$9,customer_item_code_snapshot=$10,brand_name_snapshot=$11,
 product_code_snapshot=$12,product_name_snapshot=$13,price_tier_id=$14,price_overridden=$15,product_kind=$16,
 bean_list_publication_id=$17,bean_list_version_no=$18,item_name=$19,item_note=$20,qty=$21,unit=$22,spec=$23,
 unit_price=$24,line_total_before_discount=$25,discount_type=$26,discount_value=$27,discount_amount=$28,
 line_total=$29,sales_unit=$30,unit_bag_count=$31,unit_bean_g=$32,matched_price_qty=$33,price_source_json=$34::jsonb
 WHERE order_id=$1 AND id=$35 AND line_no>=0 RETURNING id`, schema)
}
