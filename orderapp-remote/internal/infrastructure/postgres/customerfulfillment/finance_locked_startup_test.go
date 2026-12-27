package customerfulfillment

import (
	"context"
	"fmt"
	"testing"

	"orderapp/internal/infrastructure/postgres/orderreview"
)

func TestDirectShipStartupRepairsRespectFinanceLocks(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	// Existing orders predate the write barrier. Their import snapshots differ
	// from the values that finance actually reviewed.
	_, err := pool.Exec(ctx, fmt.Sprintf(`
		CREATE VIEW %[1]s.product_bom_spec_authorities AS SELECT id AS product_id, false AS configured FROM %[1]s.products;
		CREATE TABLE %[1]s.finance_monthly_reports(month text PRIMARY KEY,status text);
		INSERT INTO %[1]s.finance_monthly_reports VALUES ('2026-08','closed'),('2026-09','adjusted');
		ALTER TABLE %[1]s.orders ADD COLUMN IF NOT EXISTS finance_actual_cents bigint;
		INSERT INTO %[1]s.customers(id,name,customer_type) VALUES(824000,'历史代发测试','wholesale');
		INSERT INTO %[1]s.products(id,name,default_price,active,visibility,product_kind)
			VALUES(824000,'代发商品',58,false,'public','roasted_bean');
		INSERT INTO %[1]s.orders(id,order_no,order_date,customer_id,portal_service_code,receiver_name,total_amount,grand_total,finance_actual_cents)
			SELECT id,'SHIP-'||id,d::date,824000,'direct_ship','原收件人',40,40,cents
			FROM (VALUES (824001,'2026-08-01',NULL),(824002,'2026-09-01',NULL),
				(824003,'2026-10-01',0),(824004,'2026-10-02',4000),(824005,'2026-10-03',NULL)) x(id,d,cents);
		INSERT INTO %[1]s.order_items(id,order_id,line_no,product_id,item_name,qty,unit,spec,unit_price,line_total)
			SELECT id,id,1,824000,'原明细',1,'件','500g',40,40 FROM %[1]s.orders WHERE customer_id=824000;
		INSERT INTO %[1]s.customer_direct_ship_import_orders(id,batch_id,customer_id,external_order_no,order_date,status,order_id,payload)
			SELECT id,0,customer_id,order_no,order_date,'submitted',id,
				'{"receiver_name":"导入收件人","receiver_phone":"13800000000","receiver_address":"云南昆明"}'::jsonb
			FROM %[1]s.orders WHERE customer_id=824000;
		INSERT INTO %[1]s.customer_direct_ship_import_orders(id,batch_id,customer_id,external_order_no,order_date,status)
			VALUES(824006,0,824000,'SHIP-824006','2026-08-10','submitted');
		INSERT INTO %[1]s.customer_direct_ship_import_order_items(import_order_id,batch_id,customer_id,line_no,product_id,product_title,spec,quantity_units,payload)
			SELECT id,0,customer_id,1,824000,'代发商品','500g',1,
				'{"product_id":824000,"product_name_snapshot":"代发商品","product_kind":"roasted_bean","sales_unit":"件","unit_price":58,"line_total_before_discount":58,"line_total":58}'::jsonb
			FROM %[1]s.orders WHERE customer_id=824000;
	`, schema))
	if err != nil {
		t.Fatal(err)
	}
	if err := orderreview.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	if err := backfillSubmittedDirectShipERPOrders(ctx, pool, schema); err != nil {
		t.Errorf("backfill startup repair: %v", err)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "orders", "customer_id=$1", 824000, 5)
	if err := repairSubmittedDirectShipERPOrderReceivers(ctx, pool, schema); err != nil {
		t.Errorf("receiver startup repair: %v", err)
	}
	if err := repairSubmittedDirectShipERPOrderDiscounts(ctx, pool, schema); err != nil {
		t.Errorf("discount startup repair: %v", err)
	}
	var kept, repaired int
	err = pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT count(*) FILTER (WHERE o.id <> 824005 AND i.id=o.id AND i.item_name='原明细'
			AND i.line_total=40 AND o.grand_total=40 AND o.receiver_name='原收件人'),
			count(*) FILTER (WHERE o.id=824005 AND i.line_total=58 AND o.grand_total=58 AND o.receiver_name='导入收件人')
		FROM %[1]s.orders o JOIN %[1]s.order_items i ON i.order_id=o.id WHERE o.customer_id=824000
	`, schema)).Scan(&kept, &repaired)
	if err != nil {
		t.Fatal(err)
	}
	if kept != 4 || repaired != 1 {
		t.Fatalf("protected orders intact=%d want 4, open orders repaired=%d want 1", kept, repaired)
	}
}
