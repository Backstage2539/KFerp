package sales

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	d "orderapp/internal/domain/shippingreturn"
	progresspg "orderapp/internal/infrastructure/postgres/orderprogress"
)

func (o *returnOrder) scan(row pgx.Row) error {
	return row.Scan(&o.id, &o.customerID, &o.name, &o.phone, &o.version, &o.date, &o.number, &o.customer, &o.receiver, &o.receiverPhone, &o.correction)
}

// Legacy customer contact fallback may suggest an order for manual review.
// A bulk operation must compare the actual, complete order recipient.
func (o returnOrder) matches(item d.Row) (bool, string) {
	if !d.RecipientMatches(item.Receiver, item.Phone, o.name, o.phone) {
		return false, "收件姓名或手机号不符"
	}
	if ok, reason := item.OrderDatePolicy(o.date); !ok || reason != "" {
		return ok, reason
	}
	if o.receiver == "" || o.receiverPhone == "" || strings.Contains(o.receiverPhone, "*") {
		return true, "订单收件信息不完整，请人工核对"
	}
	return true, ""
}

func (r Repository) returnTargets(ctx context.Context, q progresspg.Querier, oid int64, suffix string) (map[string][]returnOrder, error) {
	query := returnOrderSQL(r.schema)
	var args []any
	if oid > 0 {
		query += " AND o.id=$1"
		args = append(args, oid)
	} else if suffix != "" {
		// Only the recipient of the locked waybill can compete with it. Preserve
		// customer fallback for older orders, then do strict matching in Go.
		query += " AND (right(regexp_replace(o.receiver_phone,'[^0-9]','','g'),4)=$1 OR right(regexp_replace(c.phone,'[^0-9]','','g'),4)=$1)"
		args = append(args, suffix)
	}
	rows, err := q.Query(ctx, query+" ORDER BY o.id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	targets := map[string][]returnOrder{}
	for rows.Next() {
		var o returnOrder
		if err = o.scan(rows); err != nil {
			return nil, err
		}
		if key := d.PhoneMatchKey(o.phone); key != "" {
			targets[key] = append(targets[key], o)
		}
	}
	return targets, rows.Err()
}

// Restrict both duplicate-waybill and order ambiguity counts to the current
// upload. Inventory readiness must never resolve an ambiguity within that file.
func (r Repository) matchShippingReturns(ctx context.Context, q progresspg.Querier, oid, batchID int64, reasons map[int64]string, focus *d.Row) ([]d.Row, error) {
	var suffix, tracking string
	if focus != nil {
		key := d.PhoneMatchKey(focus.Phone)
		if key == "" {
			return nil, nil
		}
		suffix, tracking = key[3:], focus.TrackingNo
	}
	targets, err := r.returnTargets(ctx, q, oid, suffix)
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, fmt.Sprintf(`
 WITH used AS (
  SELECT upper(tracking_no) AS tracking FROM %[1]s.order_shipping_trackings
  UNION
  SELECT upper(regexp_split_to_table(ship_tracking_no, '[[:space:],;，；、]+')) FROM %[1]s.orders WHERE coalesce(ship_tracking_no,'')<>''
 ), parcels AS (
  SELECT id,batch_id,status,payload,upper(payload->>'tracking_no') tracking,
         count(*) OVER (PARTITION BY upper(payload->>'tracking_no')) AS copies
  FROM %[1]s.shipping_return_rows
  WHERE batch_id=$3 AND ($1='' OR right(regexp_replace(payload->>'phone','[^0-9]','','g'),4)=$1 OR upper(payload->>'tracking_no')=upper($2))
 )
 SELECT p.id,p.batch_id,p.payload,u.tracking IS NOT NULL,p.copies>1
 FROM parcels p LEFT JOIN used u ON u.tracking=p.tracking WHERE p.status='pending' ORDER BY p.id DESC`, r.schema), suffix, tracking, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []d.Row{}
	byOrder := map[int64]int{}
	byRow := map[int64]int{}
	for rows.Next() {
		var id, bid int64
		var item d.Row
		var occupied, duplicate bool
		if err = rows.Scan(&id, &bid, &item, &occupied, &duplicate); err != nil {
			return nil, err
		}
		include := focus == nil || focus.ID == id
		if occupied || item.Error != "" {
			if include && reasons != nil {
				reasons[id] = item.Error
				if occupied {
					reasons[id] = "该运单已被使用，请核对"
				}
			}
			continue
		}
		options := targets[d.PhoneMatchKey(item.Phone)]
		reason := "待发订单中没有收件手机号前三位和后四位一致的记录"
		if len(options) > 0 {
			reason = "待发订单手机号可见位一致，但收件姓名不符"
		}
		for _, o := range options {
			ok, why := o.matches(item)
			if !ok {
				if why == "订单日期晚于快递下单日" {
					reason = why
				}
				continue
			}
			byOrder[o.id]++
			if !include {
				continue
			}
			byRow[id]++
			// Count competing orders across the factory before narrowing the
			// visible candidates. A hidden match must still prevent bulk shipping.
			if r.returnCustomerID > 0 && o.customerID != r.returnCustomerID {
				continue
			}
			v := item
			v.ID, v.BatchID, v.OrderID, v.Version = id, bid, o.id, o.version
			v.OrderNo, v.OrderDate, v.CustomerName = o.number, o.date, o.customer
			v.OrderReceiver, v.OrderPhone = o.receiver, o.receiverPhone
			v.Correction = o.correction
			v.BulkReason = why
			if duplicate {
				v.BulkReason = "运单号重复，请人工核对"
			}
			out = append(out, v)
		}
		if include && reasons != nil && byRow[id] == 0 {
			reasons[id] = reason
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		v := &out[i]
		if v.Correction {
			v.BulkReason = "已发货更正，请手工选择一票运单"
		} else if byRow[v.ID] > 1 {
			v.BulkReason = "一票对应多个订单，请人工核对"
		} else if byOrder[v.OrderID] > 1 {
			v.BulkReason = "同一订单有多票候选，请人工核对"
		}
	}
	return out, nil
}
