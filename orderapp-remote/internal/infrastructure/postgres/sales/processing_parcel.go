package sales

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	app "orderapp/internal/application/sales"
	"orderapp/internal/domain/inventory"
	postgres "orderapp/internal/infrastructure/postgres"
	"sort"
	"strings"
	"unicode"
)

func ensureProcessingParcels(ctx context.Context, pool *pgxpool.Pool, schema string) error {
	_, err := pool.Exec(ctx, fmt.Sprintf(`
 CREATE TABLE IF NOT EXISTS %[1]s.customer_processing_parcels (
 id bigserial PRIMARY KEY,customer_id bigint NOT NULL,order_id bigint NOT NULL REFERENCES %[1]s.orders(id),
 tracking_no text NOT NULL UNIQUE,payload_hash text NOT NULL,shipment_id bigint,complete boolean NOT NULL DEFAULT false,
 actor text NOT NULL,created_at timestamptz NOT NULL DEFAULT now());
 ALTER TABLE %[1]s.customer_processing_parcels ADD COLUMN IF NOT EXISTS carrier_id bigint NOT NULL DEFAULT 0, ADD COLUMN IF NOT EXISTS carrier_name text NOT NULL DEFAULT '';
 CREATE INDEX IF NOT EXISTS customer_processing_parcel_order ON %[1]s.customer_processing_parcels(customer_id,order_id,id);
 CREATE TABLE IF NOT EXISTS %[1]s.customer_processing_parcel_items(
 id bigserial PRIMARY KEY,parcel_id bigint NOT NULL REFERENCES %[1]s.customer_processing_parcels(id),
 order_item_id bigint NOT NULL REFERENCES %[1]s.order_items(id), product_id bigint NOT NULL,bom_spec_id bigint NOT NULL,bom_variant_id bigint NOT NULL,spec_g bigint NOT NULL,
 product_name text NOT NULL,spec text NOT NULL,unit text NOT NULL,batch_id bigint NOT NULL,batch_code text NOT NULL,warehouse text NOT NULL,
 shipped_qty numeric NOT NULL CHECK(shipped_qty>0),shipped_g bigint NOT NULL,shipped_units bigint NOT NULL);
 DO $parcel_ddl$ BEGIN
 IF EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema='%[1]s' AND table_name='customer_processing_parcel_items' AND column_name='shipped_qty' AND data_type='bigint') THEN
 ALTER TABLE %[1]s.customer_processing_parcel_items ALTER COLUMN shipped_qty TYPE numeric;
 END IF; END $parcel_ddl$;
 CREATE INDEX IF NOT EXISTS customer_processing_parcel_item_line ON %[1]s.customer_processing_parcel_items(order_item_id,parcel_id);
 INSERT INTO %[1]s.ship_statuses(name) SELECT '部分发货' WHERE NOT EXISTS(SELECT 1 FROM %[1]s.ship_statuses WHERE name='部分发货');
 `, schema))
	return err
}

type parcelAllocation struct {
	orderStockDeductionAllocation
	MirrorID, Remaining, RequestID, OrderLineID, HeldG, HeldUnits int64
	Warehouse, Spec, Unit                                         string
}

func (r Repository) ProcessingParcelOptions(ctx context.Context, customer, order int64) ([]app.ProcessingParcelOption, error) {
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
 SELECT COALESCE(o.logistics_company_id,0),i.id,COALESCE(NULLIF(p.name,''),i.item_name),i.spec,i.unit,GREATEST(0,i.qty-COALESCE((to_jsonb(i)->>'resolution_closed_qty')::numeric,0))::bigint,COALESCE(sent.qty,0)::bigint,
 CASE WHEN (to_jsonb(o)->>'fulfillment_mode'='on_demand' AND EXISTS(SELECT 1 FROM %[1]s.order_items mixed WHERE mixed.order_id=o.id AND to_jsonb(mixed)->>'processing_source_item_id' IS NOT NULL)) OR rq.status='cancelled' OR o.confirmation_status<>'accepted' OR EXISTS(SELECT 1 FROM %[1]s.order_stock_deductions d WHERE d.order_id=o.id) THEN 0 ELSE LEAST(GREATEST(0,i.qty-COALESCE((to_jsonb(i)->>'resolution_closed_qty')::numeric,0)-COALESCE(sent.qty,0)),COALESCE(held.qty,0)) END::bigint
 FROM %[1]s.orders o JOIN %[1]s.order_items i ON i.order_id=o.id
 LEFT JOIN %[1]s.products p ON p.id=i.product_id
 JOIN %[1]s.customer_direct_ship_request_orders ro ON ro.order_id=o.id JOIN %[1]s.customer_direct_ship_requests rq ON rq.id=ro.request_id AND rq.customer_id=o.customer_id
 LEFT JOIN LATERAL(SELECT sum(x.shipped_qty) qty FROM %[1]s.customer_processing_parcel_items x WHERE x.order_item_id=i.id)sent ON true
 LEFT JOIN LATERAL(SELECT floor(SUM(CASE WHEN a.bom_spec_id>0 AND a.allocated_g>0 AND factor.g>0 THEN
 LEAST(a.allocated_g,CASE WHEN a.batch_id>0 THEN b.remaining_g ELSE f.onhand_loose_g END)::numeric/factor.g
 ELSE LEAST(a.allocated_qty,CASE WHEN a.batch_id>0 THEN
   CASE WHEN a.bom_spec_id>0 OR a.spec_g=0 THEN b.remaining_units ELSE b.remaining_g/NULLIF(a.spec_g,0) END
   ELSE CASE WHEN a.bom_spec_id>0 OR a.spec_g=0 THEN f.onhand_units ELSE (f.onhand_units*f.spec_g+f.onhand_loose_g)/NULLIF(a.spec_g,0) END END) END)) qty
   FROM %[1]s.customer_direct_ship_request_allocations a JOIN %[1]s.warehouses wh ON wh.code=a.warehouse_code AND wh.active AND (wh.customer_id=o.customer_id OR (wh.customer_id=0 AND NOT wh.is_virtual))
   LEFT JOIN %[1]s.stock_batches b ON b.id=a.batch_id AND b.owner_customer_id=o.customer_id AND (a.bom_variant_id=0 OR b.bom_variant_id=0 OR a.bom_variant_id=b.bom_variant_id) AND lower(trim(b.quality_status)) NOT IN('hold','held','frozen','blocked','rejected','reject','failed','冻结','冻结批次','不合格','拒收')
   LEFT JOIN %[1]s.finished_inventory f ON a.batch_id=0 AND f.product_id=a.product_id AND f.bom_spec_id=a.bom_spec_id AND f.spec_g=a.spec_g AND f.warehouse=a.warehouse_code AND f.owner_customer_id=o.customer_id
   JOIN %[1]s.customer_direct_ship_request_items ri ON ri.id=a.request_item_id
   CROSS JOIN LATERAL(SELECT CASE lower(COALESCE(NULLIF(ri.inventory_unit,''),i.unit)) WHEN 'kg' THEN 1000 WHEN '公斤' THEN 1000 WHEN '千克' THEN 1000 WHEN 'g' THEN 1 WHEN '克' THEN 1 ELSE 0 END g)factor
   WHERE a.order_id=o.id AND a.order_item_id=i.id AND a.status='reserved' AND (b.id IS NOT NULL OR f.product_id IS NOT NULL))held ON true
 WHERE o.id=$1 AND o.customer_id=$2 AND NOT COALESCE(o.is_void,false) ORDER BY i.line_no,i.id`, r.schema), order, customer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []app.ProcessingParcelOption{}
	for rows.Next() {
		var v app.ProcessingParcelOption
		if err := rows.Scan(&v.CarrierID, &v.ID, &v.Name, &v.Spec, &v.Unit, &v.Ordered, &v.Shipped, &v.Available); err != nil {
			return nil, err
		}
		result = append(result, v)
	}
	return result, rows.Err()
}
func (r Repository) ShipProcessingParcel(ctx context.Context, cmd app.ProcessingParcelCommand) (app.ProcessingParcelResult, error) {
	out := app.ProcessingParcelResult{}
	tracking := strings.TrimSpace(cmd.TrackingNo)
	if cmd.CustomerID <= 0 || cmd.OrderID <= 0 || len(cmd.Items) == 0 || tracking == "" || len(tracking) > 96 || len(app.NormalizeTrackingNumbers(tracking)) != 1 || strings.IndexFunc(tracking, func(c rune) bool { return unicode.IsSpace(c) || unicode.IsControl(c) }) >= 0 {
		return out, fmt.Errorf("请填写一张运单号及本次实发数量")
	}
	items := append([]app.ProcessingParcelItem(nil), cmd.Items...)
	sort.Slice(items, func(i, j int) bool { return items[i].OrderItemID < items[j].OrderItemID })
	for i, l := range items {
		if l.OrderItemID <= 0 || l.Qty <= 0 || i > 0 && l.OrderItemID == items[i-1].OrderItemID {
			return out, fmt.Errorf("明细无效、重复或数量不大于零")
		}
	}
	raw, _ := json.Marshal(items)
	digest := fmt.Sprintf("%x", sha256.Sum256(raw))
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "processing-waybill:"+tracking); err != nil {
		return out, err
	}
	var confirmation, ship, orderNo, recipient, phone, address, requestStatus string
	var requestID, orderCarrier int64
	var void bool
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(o.confirmation_status,''),COALESCE(ss.name,''),o.order_no,COALESCE(o.receiver_name,''),COALESCE(o.receiver_phone,''),COALESCE(o.receiver_address,''),COALESCE(o.is_void,false),rq.id,rq.status,COALESCE(o.logistics_company_id,0)
 FROM %[1]s.orders o JOIN %[1]s.customer_direct_ship_request_orders ro ON ro.order_id=o.id JOIN %[1]s.customer_direct_ship_requests rq ON rq.id=ro.request_id AND rq.customer_id=o.customer_id
 LEFT JOIN %[1]s.ship_statuses ss ON ss.id=o.ship_status_id WHERE o.id=$1 AND o.customer_id=$2 FOR UPDATE OF o,rq`, r.schema), cmd.OrderID, cmd.CustomerID).Scan(&confirmation, &ship, &orderNo, &recipient, &phone, &address, &void, &requestID, &requestStatus, &orderCarrier)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, fmt.Errorf("代发订单不存在")
	}
	if err != nil {
		return out, err
	}
	var hash string
	var oldOrder, oldCarrier int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT id,order_id,tracking_no,payload_hash,complete,carrier_id FROM %s.customer_processing_parcels WHERE tracking_no=$1`, r.schema), tracking).Scan(&out.ID, &oldOrder, &out.TrackingNo, &hash, &out.Complete, &oldCarrier)
	if err == nil {
		if oldOrder != cmd.OrderID || hash != digest || (cmd.CarrierID != 0 && cmd.CarrierID != oldCarrier) {
			return app.ProcessingParcelResult{}, fmt.Errorf("运单已登记，请核对原实发明细")
		}
		return out, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	if void || requestStatus == "cancelled" || confirmation != "accepted" || strings.TrimSpace(recipient) == "" || strings.TrimSpace(phone) == "" || strings.TrimSpace(address) == "" {
		return out, fmt.Errorf("订单须已确认且收件信息完整")
	}
	switch ship {
	case "已发货", "已出库", "已签收", "已收货", "已完成":
		return out, fmt.Errorf("订单已全部发货")
	}
	var shipTogether bool
	if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT EXISTS (SELECT 1 FROM %[1]s.orders o WHERE o.id=$1 AND to_jsonb(o)->>'fulfillment_mode'='on_demand' AND EXISTS(SELECT 1 FROM %[1]s.order_items mixed WHERE mixed.order_id=o.id AND to_jsonb(mixed)->>'processing_source_item_id' IS NOT NULL))", r.schema), cmd.OrderID).Scan(&shipTogether); err != nil {
		return out, err
	}
	if shipTogether {
		return out, fmt.Errorf("本单整豆和挂耳须在加工完工后随原单一起发货")
	}
	var blocked bool
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %[1]s.order_stock_deductions WHERE order_id=$1) OR EXISTS(SELECT 1 FROM %[1]s.order_shipping_trackings WHERE tracking_no=$2) OR EXISTS(SELECT 1 FROM %[1]s.order_shipping_trackings st WHERE st.order_id=$1 AND NOT EXISTS(SELECT 1 FROM %[1]s.customer_processing_parcels p WHERE p.order_id=st.order_id AND p.tracking_no=st.tracking_no))
 OR EXISTS(SELECT 1 FROM %[1]s.orders o CROSS JOIN LATERAL regexp_split_to_table(COALESCE(o.ship_tracking_no,''),'[[:space:],;，；、]+') n WHERE o.id=$1 AND n<>'' AND NOT EXISTS(SELECT 1 FROM %[1]s.customer_processing_parcels p WHERE p.order_id=o.id AND p.tracking_no=n))
 OR EXISTS(SELECT 1 FROM %[1]s.order_shipment_orders so WHERE so.order_id=$1 AND so.shipped_at IS NOT NULL AND NOT EXISTS(SELECT 1 FROM %[1]s.customer_processing_parcels p WHERE p.shipment_id=so.shipment_id AND p.order_id=so.order_id))`, r.schema), cmd.OrderID, tracking).Scan(&blocked)
	if err != nil {
		return out, err
	}
	if blocked {
		return out, fmt.Errorf("已存在发货记录或运单号已占用")
	}
	if cmd.CarrierID == 0 {
		cmd.CarrierID = orderCarrier
	}
	var carrierName string
	if cmd.CarrierID <= 0 {
		return out, fmt.Errorf("请选择本包裹快递公司")
	}
	if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT name FROM %s.logistics_companies WHERE id=$1 AND active=true FOR SHARE`, r.schema), cmd.CarrierID).Scan(&carrierName); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return out, fmt.Errorf("所选快递公司不可用")
		}
		return out, err
	}
	if orderCarrier == 0 {
		if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.orders SET logistics_company_id=$2 WHERE id=$1`, r.schema), cmd.OrderID, cmd.CarrierID); err != nil {
			return out, err
		}
	}
	out.TrackingNo = tracking
	if err = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customer_processing_parcels(customer_id,order_id,tracking_no,payload_hash,actor,carrier_id,carrier_name) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id`, r.schema), cmd.CustomerID, cmd.OrderID, tracking, digest, cmd.Actor, cmd.CarrierID, carrierName).Scan(&out.ID); err != nil {
		return out, err
	}
	if err = r.lockOrdersFinishedIdentitiesTx(ctx, tx, []int64{cmd.OrderID}); err != nil {
		return out, err
	}
	for _, line := range items {
		if err = r.shipProcessingParcelItem(ctx, tx, cmd, out.ID, line); err != nil {
			return app.ProcessingParcelResult{}, err
		}
	}
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT NOT EXISTS(SELECT 1 FROM %[1]s.order_items i WHERE i.order_id=$1 AND i.qty-COALESCE((to_jsonb(i)->>'resolution_closed_qty')::numeric,0)>COALESCE((SELECT SUM(x.shipped_qty) FROM %[1]s.customer_processing_parcel_items x WHERE x.order_item_id=i.id),0))`, r.schema), cmd.OrderID).Scan(&out.Complete)
	if err != nil {
		return out, err
	}
	if err = r.finishProcessingParcel(ctx, tx, cmd, requestID, out); err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}
func (r Repository) shipProcessingParcelItem(ctx context.Context, tx pgx.Tx, cmd app.ProcessingParcelCommand, parcelID int64, line app.ProcessingParcelItem) error {
	var left int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT GREATEST(0,i.qty-COALESCE((to_jsonb(i)->>'resolution_closed_qty')::numeric,0)-COALESCE((SELECT sum(shipped_qty) FROM %[1]s.customer_processing_parcel_items x WHERE x.order_item_id=i.id),0))::bigint FROM %[1]s.order_items i WHERE i.order_id=$1 AND i.id=$2 FOR UPDATE`, r.schema), cmd.OrderID, line.OrderItemID).Scan(&left)
	if err != nil || line.Qty > left {
		return fmt.Errorf("本次实发超过该行剩余待发量或订单行无效")
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT a.id,a.request_id,a.order_item_id,a.product_id,a.bom_spec_id,a.bom_variant_id,a.spec_g,a.batch_id,a.batch_code,a.warehouse_code,a.allocated_qty,a.allocated_g,a.allocated_units,COALESCE(NULLIF(p.name,''),i.item_name),i.spec,COALESCE(NULLIF(ri.inventory_unit,''),i.unit)
 FROM %[1]s.customer_direct_ship_request_allocations a JOIN %[1]s.order_items i ON i.id=a.order_item_id AND i.order_id=a.order_id
 LEFT JOIN %[1]s.products p ON p.id=a.product_id
 JOIN %[1]s.customer_direct_ship_request_items ri ON ri.id=a.request_item_id
 JOIN %[1]s.warehouses w ON w.code=a.warehouse_code AND (w.customer_id=$3 OR (w.customer_id=0 AND NOT w.is_virtual)) AND w.active
 WHERE a.order_id=$1 AND a.order_item_id=$2 AND a.status='reserved' AND (a.allocated_qty>0 OR a.allocated_g>0)
 ORDER BY a.id FOR UPDATE OF a`, r.schema), cmd.OrderID, line.OrderItemID, cmd.CustomerID)
	if err != nil {
		return err
	}
	allocations := []parcelAllocation{}
	for rows.Next() {
		var a parcelAllocation
		if err = rows.Scan(&a.MirrorID, &a.RequestID, &a.OrderLineID, &a.ProductID, &a.BomSpecID, &a.BomVariantID, &a.SpecG, &a.BatchID, &a.BatchCode, &a.Warehouse, &a.Remaining, &a.HeldG, &a.HeldUnits, &a.ProductName, &a.Spec, &a.Unit); err != nil {
			rows.Close()
			return err
		}
		allocations = append(allocations, a)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	scale := int64(1)
	bulk := len(allocations) > 0 && allocations[0].BomSpecID > 0 && inventory.BulkWeightUnitGrams(allocations[0].Unit) > 0
	if bulk {
		scale = inventory.BulkWeightUnitGrams(allocations[0].Unit)
	}
	needed := line.Qty * scale
	for _, a := range allocations {
		if needed == 0 {
			break
		}
		available := a.Remaining
		if bulk {
			available = a.HeldG
		}
		take := min(needed, available)
		if take <= 0 {
			continue
		}
		credit := take
		a.OwnerCustomerID = cmd.CustomerID
		a.ParcelID = parcelID
		if bulk {
			a.AllocatedG = take
			credit = min(a.Remaining, take/scale)
			// A whole kilogram can span multiple receiving batches. Integer credits
			// close with their original allocation while the gram ledger stays exact.
			if take == a.HeldG {
				credit = a.Remaining
			}
		} else {
			if a.Remaining <= 0 || a.HeldG%a.Remaining != 0 || a.HeldUnits%a.Remaining != 0 || (a.HeldG == 0 && a.HeldUnits == 0) {
				return fmt.Errorf("实物预留单位与数量不匹配")
			}
			a.AllocatedG = take * (a.HeldG / a.Remaining)
			a.AllocatedUnits = take * (a.HeldUnits / a.Remaining)
		}

		var owner int64
		if a.BatchID > 0 {
			var batchVariant int64
			err = tx.QueryRow(ctx, fmt.Sprintf("SELECT owner_customer_id,COALESCE(bom_variant_id,0) FROM %s.stock_batches WHERE id=$1 AND lower(trim(COALESCE(quality_status,''))) NOT IN ('hold','held','frozen','blocked','rejected','reject','failed','冻结','冻结批次','不合格','拒收') FOR UPDATE", r.schema), a.BatchID).Scan(&owner, &batchVariant)
			if a.BomVariantID == 0 {
				a.BomVariantID = batchVariant
			}
		} else {
			err = tx.QueryRow(ctx, fmt.Sprintf("SELECT owner_customer_id FROM %s.finished_inventory WHERE product_id=$1 AND bom_spec_id=$2 AND spec_g=$3 AND warehouse=$4 FOR UPDATE", r.schema), a.ProductID, a.BomSpecID, a.SpecG, a.Warehouse).Scan(&owner)
		}
		if err != nil || owner != cmd.CustomerID {
			return fmt.Errorf("实物批次货主未确认为当前客户")
		}
		// Only available, customer-owned allocations can be converted to shipments.
		if a.BatchID > 0 {
			err = r.deductFinishedBatchAllocationTx(ctx, tx, cmd.OrderID, a.orderStockDeductionAllocation, a.Warehouse, cmd.Actor)
		} else {
			err = r.deductLegacyFinishedInventoryAllocationTx(ctx, tx, cmd.OrderID, a.orderStockDeductionAllocation, a.Warehouse, cmd.Actor)
		}
		if err != nil {
			return err
		}
		res, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.order_stock_batch_allocations SET allocated_g=allocated_g-$1,allocated_units=allocated_units-$2 WHERE id=(SELECT id FROM %[1]s.order_stock_batch_allocations WHERE order_item_id=$3 AND request_id=$4 AND product_id=$5 AND bom_spec_id=$6 AND batch_id=$7 AND batch_code=$8 AND warehouse=$9 AND (bom_variant_id=0 OR $10::bigint=0 OR bom_variant_id=$10) AND spec_g=$11 AND allocated_g>=$1 AND allocated_units>=$2 ORDER BY id LIMIT 1 FOR UPDATE)`, r.schema), a.AllocatedG, a.AllocatedUnits, a.OrderLineID, a.RequestID, a.ProductID, a.BomSpecID, a.BatchID, a.BatchCode, a.Warehouse, a.BomVariantID, a.SpecG)
		if err != nil {
			return err
		}
		if res.RowsAffected() != 1 {
			return fmt.Errorf("实物预留已变化，请刷新")
		}
		_, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_direct_ship_request_allocations SET allocated_qty=allocated_qty-$2,allocated_g=allocated_g-$3,allocated_units=allocated_units-$4 WHERE id=$1`, r.schema), a.MirrorID, credit, a.AllocatedG, a.AllocatedUnits)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.customer_processing_parcel_items(parcel_id,order_item_id,product_id,bom_spec_id,bom_variant_id,spec_g,product_name,spec,unit,batch_id,batch_code,warehouse,shipped_qty,shipped_g,shipped_units) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::numeric/$16,$14,$15)`, r.schema), parcelID, line.OrderItemID, a.ProductID, a.BomSpecID, a.BomVariantID, a.SpecG, a.ProductName, a.Spec, a.Unit, a.BatchID, a.BatchCode, a.Warehouse, take, a.AllocatedG, a.AllocatedUnits, scale)
		if err != nil {
			return err
		}
		needed -= take
	}
	if needed > 0 {
		return fmt.Errorf("实物库存已预留数量不足，还差 %d", needed)
	}
	if bulk {
		// Historical request readers use whole-unit credits. Redistribute them
		// across remaining grams so fractional receiving batches can be combined.
		_, err = tx.Exec(ctx, fmt.Sprintf(`WITH credit AS (
			SELECT id,allocated_g,SUM(allocated_g) OVER(ORDER BY id) cumulative
			FROM %[1]s.customer_direct_ship_request_allocations
			WHERE order_id=$1 AND order_item_id=$2 AND status='reserved'
		) UPDATE %[1]s.customer_direct_ship_request_allocations a
		SET allocated_qty=floor(c.cumulative/$3)-floor((c.cumulative-c.allocated_g)/$3)
		FROM credit c WHERE a.id=c.id`, r.schema), cmd.OrderID, line.OrderItemID, scale)
		if err != nil {
			return err
		}
	}
	return nil
}
func (r Repository) finishProcessingParcel(ctx context.Context, tx pgx.Tx, cmd app.ProcessingParcelCommand, requestID int64, p app.ProcessingParcelResult) error {
	status := "部分发货"
	internal := "partially_shipped"
	if p.Complete {
		status = "已发货"
		internal = "shipped"
		// Publish the legacy order-level deduction summary once all lines are shipped.
		_, err := tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s.order_stock_deductions(order_id,product_id,bom_spec_id,bom_variant_id,spec_g,batch_id,batch_code,deducted_units,deducted_g,source_doc_type,source_doc_id,operator)
 SELECT $1,i.product_id,i.bom_spec_id,max(i.bom_variant_id),i.spec_g,max(i.batch_id),i.batch_code,sum(i.shipped_units),sum(i.shipped_g),
 CASE WHEN max(i.batch_id)>0 THEN 'sales_order_shipment_inventory_sync_v2' ELSE 'sales_order_shipment' END,$1,$2 FROM %[1]s.customer_processing_parcel_items i JOIN %[1]s.customer_processing_parcels p ON p.id=i.parcel_id WHERE p.order_id=$1 GROUP BY i.product_id,i.bom_spec_id,i.spec_g,i.batch_code`, r.schema), cmd.OrderID, cmd.Actor)
		if err != nil {
			return err
		}
	}
	var shipmentID int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.order_shipments(shipment_no,created_by,status) VALUES($1,$2,'shipped') RETURNING id`, r.schema), fmt.Sprintf("CP-SHIP-%d", p.ID), cmd.Actor).Scan(&shipmentID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.order_shipment_orders(shipment_id,order_id,tracking_no,shipped_at) VALUES($1,$2,$3,now())`, r.schema), shipmentID, cmd.OrderID, p.TrackingNo)
	if err != nil {
		return err
	}
	if _, err = appendOrderTrackingNumbersTx(ctx, tx, r.schema, cmd.OrderID, p.TrackingNo, "processing_parcel", cmd.Actor); err != nil {
		return err
	}
	sid := lookupDefaultStatusID(ctx, tx, r.schema, "ship_statuses", status)
	if sid <= 0 {
		return fmt.Errorf("未配置发货状态 %s", status)
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.orders SET ship_status_id=$1 WHERE id=$2`, r.schema), sid, cmd.OrderID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_processing_parcels SET complete=$2,shipment_id=$3 WHERE id=$1`, r.schema), p.ID, p.Complete, shipmentID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_direct_ship_request_orders SET status=$2,updated_at=now() WHERE order_id=$1`, r.schema), cmd.OrderID, internal)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.customer_direct_ship_requests SET status=CASE WHEN EXISTS(SELECT 1 FROM %[1]s.customer_direct_ship_request_orders ro WHERE ro.request_id=$1 AND ro.status NOT IN('shipped','delivered')) THEN 'partially_shipped' ELSE 'shipped' END,updated_at=now() WHERE id=$1`, r.schema), requestID)
	if err != nil {
		return err
	}
	return postgres.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "customer_processing_parcel", &p.ID, "ship", nil, nil, nil, postgres.AuditMeta{"customer_id": cmd.CustomerID, "order_id": cmd.OrderID, "tracking_no": p.TrackingNo, "carrier_id": cmd.CarrierID, "items": cmd.Items, "complete": p.Complete})
}
