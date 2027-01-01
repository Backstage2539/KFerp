package customerfulfillment

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/customerfulfillment"
	"orderapp/internal/domain/inventory"
)

// A parcel records its own shipped quantity. Whole-order deductions instead
// carry native inventory counts or grams. A packed item can have both.
func stockProcessingQuantity(units, grams int64, unit string) (string, string) {
	scale := inventory.BulkWeightUnitGrams(unit)
	if grams > 0 && (scale > 0 || units == 0) {
		if scale == 1000 {
			return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%d.%03d", grams/1000, grams%1000), "0"), "."), unit
		}
		if scale == 0 {
			unit = "g"
		}
		return strconv.FormatInt(grams, 10), unit
	}
	if unit == "" {
		unit = "件"
	}
	return strconv.FormatInt(units, 10), unit
}

// The same SO can supply several fee rows. Trace candidate orders before paging, with
// no date or billing-status condition on the source processing request.
func (r *Repository) attachStockProcessingSources(ctx context.Context, tx pgx.Tx, customerID int64, rows []app.BillingCharge, feeType string) error {
	indexes := make(map[int64][]int)
	var ids []int64
	for i, row := range rows {
		// picked restricts the candidates to this customer's non-void stock
		// dispatches. Expensive line details are still loaded only on this page.
		if row.OrderID <= 0 || row.ChargeType == processingWorkCharge || row.ChargeType == purchaseProcessingCharge || (feeType != "" && row.ChargeType != feeType) {
			continue
		}
		if len(indexes[row.OrderID]) == 0 {
			ids = append(ids, row.OrderID)
		}
		indexes[row.OrderID] = append(indexes[row.OrderID], i)
	}
	if len(ids) == 0 || !relationExists(ctx, tx, r.schema+".order_stock_deductions") {
		return nil
	}

	records, err := tx.Query(ctx, fmt.Sprintf(stockProcessingSourcesSQL, r.schema), customerID, ids)
	if err != nil {
		return err
	}
	defer records.Close()
	sources := make(map[int64][]app.BillingProcessingSource)
	matched := make(map[int64]bool)
	for records.Next() {
		var order, units, grams int64
		var s app.BillingProcessingSource
		if err := records.Scan(&order, &s.OrderNo, &s.RequestNo, &s.RequestDate, &s.BatchNo, &s.BatchCode, &s.TrackingNo, &s.ProductName, &s.Spec, &s.Quantity, &s.Unit, &units, &grams); err != nil {
			return err
		}
		if s.Quantity == "" {
			s.Quantity, s.Unit = stockProcessingQuantity(units, grams, s.Unit)
		}
		sources[order] = append(sources[order], s)
		if s.RequestNo != "" {
			matched[order] = true
		}
	}
	if err := records.Err(); err != nil {
		return err
	}
	// Leave unrelated stock orders alone. On a mixed order keep unresolved
	// batches visible so the known PJ does not appear to cover the whole order.
	for id := range matched {
		for _, i := range indexes[id] {
			rows[i].ProcessingSources = sources[id]
		}
	}
	return nil
}

// Finalizing a split shipment also writes an order-level summary. Use only
// parcel items when they exist. Reservations alone never prove shipment.
// Follow submitted same-owner batch moves back to the manufacturing receipt.
// UNION on stable batch identities terminates even for a malformed cycle.
const stockProcessingSourcesSQL = `
WITH RECURSIVE picked AS (
 SELECT id,order_no FROM %[1]s.orders WHERE customer_id=$1 AND id=ANY($2::bigint[])
 AND portal_service_code='direct_ship' AND fulfillment_mode='stock' AND NOT coalesce(is_void,false)
), shipped AS (
 SELECT p.order_id,p.id parcel_id,x.id line_id,x.product_id,x.bom_spec_id,x.bom_variant_id,x.spec_g,x.batch_id,x.batch_code,
        p.tracking_no,x.product_name,x.spec,x.unit,trim_scale(x.shipped_qty::numeric)::text qty,x.shipped_units units,x.shipped_g grams
 FROM picked o JOIN %[1]s.customer_processing_parcels p ON p.order_id=o.id AND p.customer_id=$1
 JOIN %[1]s.customer_processing_parcel_items x ON x.parcel_id=p.id AND x.shipped_qty>0
 JOIN %[1]s.order_items i ON i.id=x.order_item_id AND i.order_id=o.id AND i.product_id=x.product_id AND i.bom_spec_id=x.bom_spec_id
 UNION ALL
 SELECT d.order_id,0,d.id,d.product_id,d.bom_spec_id,d.bom_variant_id,d.spec_g,d.batch_id,d.batch_code,
        '','','','','',d.deducted_units,d.deducted_g
 FROM picked o JOIN %[1]s.order_stock_deductions d ON d.order_id=o.id
 WHERE (d.deducted_units>0 OR d.deducted_g>0)
 AND NOT EXISTS (SELECT 1 FROM %[1]s.customer_processing_parcels p WHERE p.order_id=o.id AND p.customer_id=$1)
), dispatched AS (
 SELECT s.*,b.id shipped_id,b.item_name,b.bom_variant_id batch_variant,b.spec_g batch_spec_g,b.source_doc_type,b.source_doc_id
 FROM shipped s LEFT JOIN %[1]s.stock_batches b ON b.id=s.batch_id AND b.batch_code=s.batch_code AND b.batch_code<>''
 AND b.item_type='finished_product' AND b.owner_customer_id=$1 AND b.item_id=s.product_id AND b.bom_spec_id=s.bom_spec_id
 AND (s.bom_variant_id=0 OR b.bom_variant_id=s.bom_variant_id) AND (s.bom_spec_id>0 OR s.spec_g=b.spec_g)
), origin AS (
 SELECT shipped_id,shipped_id AS id,batch_code,product_id AS item_id,bom_spec_id,batch_variant AS bom_variant_id,
        batch_spec_g AS spec_g,source_doc_type,source_doc_id FROM dispatched WHERE shipped_id IS NOT NULL
 UNION
 SELECT b.shipped_id,a.id,a.batch_code,a.item_id,a.bom_spec_id,a.bom_variant_id,a.spec_g,a.source_doc_type,a.source_doc_id
 FROM origin b JOIN %[1]s.stock_entry_finished_batch_moves m ON b.source_doc_type='stock_entry_transfer' AND m.id=b.source_doc_id
 AND m.target_batch_id=b.id AND m.target_batch_code=b.batch_code
 JOIN %[1]s.stock_entries t ON t.id=m.stock_entry_id AND t.status='submitted' AND NOT t.is_return
 JOIN %[1]s.stock_batches a ON a.id=m.source_batch_id AND a.batch_code=m.source_batch_code
 AND a.item_type='finished_product' AND a.owner_customer_id=$1 AND a.item_id=b.item_id
 AND a.bom_spec_id=b.bom_spec_id AND a.bom_variant_id=b.bom_variant_id AND (b.bom_spec_id>0 OR b.spec_g=a.spec_g)
), requests AS (
 SELECT b.shipped_id, min(coalesce(parent.request_no,p.request_no)) request_no,
        to_char(min(coalesce(parent.created_at,p.created_at)) AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD') request_date,
        min(CASE WHEN parent.id IS NOT NULL THEN p.request_no ELSE '' END) batch_no,
        min(i.spec_name) spec,min(coalesce(nullif(i.inventory_unit,''),w.inventory_unit)) unit
 FROM origin b
 JOIN %[1]s.stock_entry_items si ON si.batch_code=b.batch_code AND si.item_type='finished_product' AND si.owner_customer_id=$1
 AND si.product_id=b.item_id AND si.bom_spec_id=b.bom_spec_id AND si.bom_variant_id=b.bom_variant_id AND (b.bom_spec_id>0 OR si.spec_g=b.spec_g)
 JOIN %[1]s.stock_entries se ON se.id=si.stock_entry_id AND se.status='submitted' AND NOT se.is_return AND se.entry_type='finished_receipt'
 JOIN %[1]s.work_orders w ON w.id=se.work_order_id AND w.customer_id IN (0,$1)
 AND b.item_id IN (w.product_id,w.output_product_id) AND w.bom_spec_id=b.bom_spec_id AND w.bom_variant_id=b.bom_variant_id
 AND (b.bom_spec_id>0 OR b.spec_g=w.spec_g)
 JOIN %[1]s.processing_job_request_items i ON i.product_id=b.item_id AND i.bom_spec_id=b.bom_spec_id AND i.bom_variant_id=b.bom_variant_id
 AND (b.bom_spec_id>0 OR i.spec_g=b.spec_g)
 AND (i.linked_work_order_id=w.id OR (i.linked_work_order_id=0 AND i.id=w.processing_request_item_id))
 AND (w.processing_request_item_id=0 OR i.id=w.processing_request_item_id)
 AND coalesce(nullif(w.sales_spec_snapshot_json->>'processing_request_item_id','0'),i.id::text)=i.id::text
 JOIN %[1]s.processing_job_requests p ON p.id=i.request_id AND p.customer_id=$1
 LEFT JOIN %[1]s.processing_job_requests parent ON parent.id=p.dynamic_parent_id AND parent.customer_id=$1
 WHERE (coalesce(p.dynamic_parent_id,0)=0 OR parent.id IS NOT NULL)
 AND p.status<>'cancelled' AND coalesce(parent.status,'')<>'cancelled'
 AND coalesce(p.replaced_by_request_id,0)=0 AND coalesce(parent.replaced_by_request_id,0)=0
 AND ((b.source_doc_type='production_operation_event' AND se.source_id=b.source_doc_id
       AND se.source_type IN ('operation_completion','operation_correction')
       AND EXISTS (SELECT 1 FROM %[1]s.production_operation_events e WHERE e.id=b.source_doc_id AND e.work_order_id=w.id AND e.status='posted'))
      OR (b.source_doc_type='stock_entry_item' AND b.source_doc_id=si.id AND se.purpose='manufacture')
      OR (b.source_doc_type='stock_entry' AND b.source_doc_id=se.id)
      OR (b.source_doc_type='production_run' AND b.source_doc_id=w.running_item_id AND w.running_item_id>0))
 GROUP BY b.shipped_id HAVING count(DISTINCT p.id)=1
)
SELECT s.order_id,coalesce(o.order_no,''),coalesce(r.request_no,''),coalesce(r.request_date,''),coalesce(r.batch_no,''),
       CASE WHEN s.shipped_id IS NOT NULL THEN s.batch_code ELSE '' END,s.tracking_no,
       coalesce(nullif(s.product_name,''),s.item_name,''),coalesce(nullif(s.spec,''),r.spec,''),
       s.qty,coalesce(nullif(s.unit,''),r.unit,''),s.units,s.grams
 FROM dispatched s JOIN picked o ON o.id=s.order_id LEFT JOIN requests r ON r.shipped_id=s.shipped_id
 ORDER BY s.order_id,s.parcel_id,s.line_id`
