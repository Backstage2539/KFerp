package customerfulfillment

import (
	"context"
	"errors"
	"fmt"
	"testing"

	app "orderapp/internal/application/customerfulfillment"
)

func TestCustomerOrderPackagesUsesPerWaybillItemsAndHidesOtherOwners(t *testing.T) {
	pool, schema := newMiniDirectShipTestDB(t)
	ctx := context.Background()
	seedMiniDirectShipStock(t, pool, schema)
	repo := NewRepository(pool, schema)
	var id int64
	err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.orders(order_no,order_date,customer_id,portal_service_code)
		VALUES('PARCEL-TEST',CURRENT_DATE,501,'direct_ship') RETURNING id`, schema)).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.order_items(order_id,line_no,product_id,item_name,qty,unit,spec,unit_price,line_total)
		VALUES($1,1,911,'挂耳',500,'袋','10 g',0,0)`, schema), id)
	if err != nil {
		t.Fatal(err)
	}
	for i, qty := range []int{300, 200} {
		tracking := fmt.Sprintf("TEST-PACK-%d", i+1)
		_, err = pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.order_shipping_trackings(order_id,tracking_no,source,created_by) VALUES($1,$2,'order_drawer','test')`, schema), id, tracking)
		if err != nil {
			t.Fatal(err)
		}
		_, err = pool.Exec(ctx, fmt.Sprintf(`WITH parcel AS (
			INSERT INTO %[1]s.customer_processing_parcels(customer_id,order_id,tracking_no,payload_hash,actor,carrier_name)
			VALUES(501,$1,$2,'test','test','顺丰') RETURNING id
		) INSERT INTO %[1]s.customer_processing_parcel_items(parcel_id,order_item_id,product_id,bom_spec_id,bom_variant_id,spec_g,product_name,spec,unit,batch_id,batch_code,warehouse,shipped_qty,shipped_g,shipped_units)
		SELECT parcel.id,oi.id,oi.product_id,0,0,0,'挂耳','10 g','袋',0,'lot','finished',$3::bigint,0,$3::bigint FROM parcel JOIN %[1]s.order_items oi ON oi.order_id=$1`, schema), id, tracking, qty)
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err = pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.order_shipping_tracking_events(order_id,tracking_no,event_time,status,description)
		VALUES($1,'TEST-PACK-1',now(),'delivered','第一票已签收'),($1,'TEST-PACK-2',now(),'transit','第二票运输中'),($1,'',now(),'unknown','历史整单轨迹')`, schema), id)
	if err != nil {
		t.Fatal(err)
	}
	packages, err := repo.CustomerOrderPackages(ctx, 501, id)
	if err != nil || len(packages) != 2 {
		t.Fatalf("packages=%+v error=%v", packages, err)
	}
	for i, want := range []float64{300, 200} {
		p := packages[i]
		if p.CarrierName != "顺丰" || p.TrackingNo != fmt.Sprintf("TEST-PACK-%d", i+1) || p.ShippedAt == "" || len(p.Events) != 1 || p.Events[0].Description != []string{"第一票已签收", "第二票运输中"}[i] || len(p.ShippedItems) != 1 || p.ShippedItems[0].Qty != want || p.ShippedItems[0].Unit != "袋" {
			t.Fatalf("package=%+v want %v bags", p, want)
		}
	}
	_, err = repo.CustomerOrderPackages(ctx, 502, id)
	if !errors.Is(err, app.ErrMiniDirectShipRequestNotFound) {
		t.Fatalf("foreign customer: %v", err)
	}
}
