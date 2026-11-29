package customerstock

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
)

func ensureShippingGuards(ctx context.Context, pool *pgxpool.Pool, schema string) error {
	_, err := pool.Exec(ctx, fmt.Sprintf(`
 CREATE OR REPLACE FUNCTION %[1]s.customer_stock_posted_parcel(target bigint, ticket text, shipment bigint)
 RETURNS boolean LANGUAGE plpgsql AS $fn$
 BEGIN
 IF to_regclass('%[1]s.customer_processing_parcel_items') IS NULL OR to_regclass('%[1]s.stock_ledger_entries') IS NULL THEN RETURN false; END IF;
 IF shipment IS NOT NULL AND NULLIF(btrim(ticket),'') IS NULL THEN RETURN false; END IF;
 RETURN EXISTS(SELECT 1 FROM %[1]s.customer_processing_parcels p
 JOIN %[1]s.orders o ON o.id=p.order_id AND o.customer_id=p.customer_id
 WHERE p.order_id=target AND o.delivery_mode<>'customer_stock' AND o.fulfillment_mode='stock'
 AND (ticket IS NULL OR p.tracking_no=ticket) AND (shipment IS NULL OR EXISTS (
  SELECT 1 FROM %[1]s.order_shipments sh WHERE sh.id=shipment AND sh.shipment_no='CP-SHIP-'||p.id::text))
 AND EXISTS(SELECT 1 FROM %[1]s.customer_processing_parcel_items x WHERE x.parcel_id=p.id AND x.shipped_qty>0)
 AND NOT EXISTS(SELECT 1 FROM %[1]s.customer_processing_parcel_items x WHERE x.parcel_id=p.id AND
  x.shipped_qty IS DISTINCT FROM CASE
   WHEN x.shipped_units>0 THEN x.shipped_units::numeric
   WHEN lower(x.unit) IN ('kg','公斤','千克') THEN x.shipped_g/1000.0
   WHEN lower(x.unit) IN ('g','克') THEN x.shipped_g::numeric
   WHEN x.spec_g>0 THEN x.shipped_g::numeric/x.spec_g END)
 AND NOT EXISTS(SELECT 1 FROM (
   SELECT x.product_id,x.bom_spec_id,x.bom_variant_id,x.spec_g,x.warehouse,x.batch_code,
          sum(x.shipped_g) grams,sum(x.shipped_units) units
   FROM %[1]s.customer_processing_parcel_items x WHERE x.parcel_id=p.id
   GROUP BY x.product_id,x.bom_spec_id,x.bom_variant_id,x.spec_g,x.warehouse,x.batch_code
 ) actual LEFT JOIN LATERAL (
   SELECT -sum(l.qty_change_g) grams,-sum(l.qty_change_units) units
   FROM %[1]s.stock_ledger_entries l WHERE l.owner_customer_id=p.customer_id AND l.item_type='finished_product'
    AND l.source_doc_type='customer_processing_parcel' AND l.source_doc_id=p.id AND l.item_id=actual.product_id
    AND l.bom_spec_id=actual.bom_spec_id AND l.bom_variant_id=actual.bom_variant_id AND l.spec_g=actual.spec_g
    AND l.warehouse=actual.warehouse AND l.source_batch_code=actual.batch_code
 ) posted ON true WHERE (actual.grams=0 AND actual.units=0) OR
    (actual.grams,actual.units) IS DISTINCT FROM (posted.grams,posted.units))
 AND NOT EXISTS(SELECT 1 FROM %[1]s.customer_processing_parcel_items x WHERE x.parcel_id=p.id AND NOT EXISTS(
  SELECT 1 FROM %[1]s.order_items i JOIN %[1]s.customer_direct_ship_request_allocations a ON a.order_item_id=i.id AND a.order_id=i.order_id
  WHERE i.order_id=target AND i.id=x.order_item_id AND i.product_id=x.product_id AND COALESCE(i.bom_spec_id,0)=x.bom_spec_id
  AND (a.bom_variant_id=0 OR a.bom_variant_id=x.bom_variant_id)
  AND (a.product_id,a.bom_spec_id,a.spec_g,a.warehouse_code,a.batch_id)=(x.product_id,x.bom_spec_id,x.spec_g,x.warehouse,x.batch_id))));
 END $fn$;
 CREATE OR REPLACE FUNCTION %[1]s.customer_stock_require_shippable(target BIGINT) RETURNS VOID LANGUAGE plpgsql AS $fn$
 DECLARE doc RECORD; incomplete BOOLEAN;
 BEGIN
 SELECT * INTO doc FROM %[1]s.orders WHERE id=target FOR UPDATE;
 IF NOT FOUND THEN RETURN; END IF;
 IF doc.delivery_mode='customer_stock' THEN RAISE EXCEPTION '留厂交付订单无需发货，请使用客户库存代发'; END IF;
 IF doc.fulfillment_mode<>'stock' THEN RETURN; END IF;
 IF %[1]s.customer_stock_posted_parcel(target,NULL,NULL) THEN
 -- Completion on a per-parcel order must be backed by all of its posted lines.
 SELECT EXISTS(SELECT 1 FROM %[1]s.order_items i WHERE i.order_id=target AND
  i.qty-COALESCE((to_jsonb(i)->>'resolution_closed_qty')::numeric,0)>COALESCE((
  SELECT sum(x.shipped_qty) FROM %[1]s.customer_processing_parcel_items x JOIN %[1]s.customer_processing_parcels p ON p.id=x.parcel_id
  WHERE x.order_item_id=i.id AND p.order_id=target AND p.customer_id=doc.customer_id
  AND %[1]s.customer_stock_posted_parcel(target,p.tracking_no,NULL)),0)) INTO incomplete;
 ELSE
 SELECT EXISTS(SELECT 1 FROM %[1]s.order_items i WHERE i.order_id=target AND COALESCE((SELECT SUM(a.allocated_qty) FROM %[1]s.customer_direct_ship_request_allocations a WHERE a.order_item_id=i.id AND a.status='reserved'),0)<i.qty) INTO incomplete;
 END IF;
 IF incomplete THEN RAISE EXCEPTION '客户库存尚未实际入库，不能发货'; END IF;
 END $fn$;
 CREATE OR REPLACE FUNCTION %[1]s.customer_stock_guard_shipping_row() RETURNS trigger LANGUAGE plpgsql AS $fn$
 BEGIN
 IF TG_TABLE_NAME='order_shipment_orders' THEN
  IF NULLIF(btrim(NEW.tracking_no),'') IS NOT NULL AND %[1]s.customer_stock_posted_parcel(NEW.order_id,NEW.tracking_no,NEW.shipment_id) THEN RETURN NEW; END IF;
  IF %[1]s.customer_stock_posted_parcel(NEW.order_id,NULL,NULL) THEN RAISE EXCEPTION '运单与已扣库的分包发货记录不匹配'; END IF;
 END IF;
 PERFORM %[1]s.customer_stock_require_shippable(NEW.order_id);
 RETURN NEW; END $fn$;
 DO $block$ DECLARE target TEXT; BEGIN
 FOREACH target IN ARRAY ARRAY['order_shipment_orders','order_stock_deductions'] LOOP
 IF to_regclass('%[1]s.'||target) IS NOT NULL THEN
 EXECUTE format('DROP TRIGGER IF EXISTS customer_stock_guard_shipping ON %%I.%%I','%[1]s',target);
 EXECUTE format('CREATE TRIGGER customer_stock_guard_shipping BEFORE INSERT OR UPDATE ON %%I.%%I FOR EACH ROW EXECUTE FUNCTION %[1]s.customer_stock_guard_shipping_row()','%[1]s',target);
 END IF;END LOOP;END $block$;
 CREATE OR REPLACE FUNCTION %[1]s.customer_stock_guard_shipping_status() RETURNS trigger LANGUAGE plpgsql AS $fn$
 BEGIN
 IF NEW.ship_status_id IS DISTINCT FROM OLD.ship_status_id AND EXISTS(SELECT 1 FROM %[1]s.ship_statuses WHERE id=NEW.ship_status_id AND name IN('已发货','部分发货','已出库','已签收','已收货','已完成')) THEN
 IF EXISTS(SELECT 1 FROM %[1]s.ship_statuses WHERE id=NEW.ship_status_id AND name='部分发货')
  AND %[1]s.customer_stock_posted_parcel(NEW.id,NULL,NULL) THEN RETURN NEW; END IF;
 PERFORM %[1]s.customer_stock_require_shippable(NEW.id);
 END IF;RETURN NEW;END $fn$;
 DROP TRIGGER IF EXISTS customer_stock_guard_shipping_status ON %[1]s.orders;
 CREATE TRIGGER customer_stock_guard_shipping_status BEFORE UPDATE OF ship_status_id ON %[1]s.orders FOR EACH ROW EXECUTE FUNCTION %[1]s.customer_stock_guard_shipping_status();
 `, schema))
	return err
}
