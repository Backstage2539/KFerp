package customerfulfillment

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerfulfillment"
	api "orderapp/internal/interfaces/http/customerfulfillment"
)

func TestStockProcessingGroupedPagingHTTP(t *testing.T) {
	repo, exec := seedStockProcessingSources(t)
	// SO-884 and SO-885 ship different batches of PJ-71. SO-886 has no processing source.
	exec(`
 UPDATE %[1]s.processing_job_requests SET dynamic_parent_id=71 WHERE id=73;
 INSERT INTO %[1]s.orders(id,order_no,customer_id,order_date,grand_total,portal_service_code,fulfillment_mode)
 VALUES(885,'SO-885',501,'2027-01-02',0,'direct_ship','stock'),(886,'SO-886',501,'2026-12-30',0,'direct_ship','stock');
 INSERT INTO %[1]s.order_items(id,order_id,line_no,product_id,item_name,spec,qty,unit,bom_spec_id,bom_variant_id)
 VALUES(885,885,1,910,'零售咖啡','454g袋',8,'袋',7031,7032);
 INSERT INTO %[1]s.freight_actual_shipments(id,carrier_id,order_id,customer_id,tracking_no) VALUES(885,1,885,501,'SF-885');
 INSERT INTO %[1]s.freight_actual_entries(id,shipment_id,request_key,actual_cents,target_cents,delta_cents,previous_actual_cents,previous_billed_cents,reason,created_by)
 VALUES(886,885,'trace-885',800,800,800,0,0,'test','test');
 INSERT INTO %[1]s.customer_fee_items(id,customer_id,source_type,source_id,fee_type,amount,status)
 VALUES (903,501,'freight_actual',886,'shipping',8,'unsettled'),(904,501,'direct_ship_order',885,'direct_ship_service',2,'unsettled'),
        (905,501,'direct_ship_order',886,'direct_ship_service',3,'unsettled');
 INSERT INTO %[1]s.customer_direct_ship_requests(id,customer_id,request_no) VALUES(885,501,'DS-885');
 INSERT INTO %[1]s.customer_direct_ship_request_items(id,request_id,product_id,bom_spec_id,bom_variant_id,qty) VALUES(885,885,910,7031,7032,8);
 INSERT INTO %[1]s.customer_direct_ship_request_orders(id,request_id,order_id) VALUES(885,885,885);
 INSERT INTO %[1]s.customer_direct_ship_request_allocations(request_id,request_item_id,request_order_id,order_id,order_item_id,product_id,bom_spec_id,bom_variant_id,warehouse_code,batch_id,batch_code,allocated_qty,allocated_units)
 VALUES(885,885,885,885,885,910,7031,7032,'A1',883,'FP-B',8,8);
 INSERT INTO %[1]s.order_stock_deductions(order_id,product_id,bom_spec_id,bom_variant_id,batch_id,batch_code,deducted_units,source_doc_type,source_doc_id)
 VALUES(885,910,7031,7032,883,'FP-B',8,'sales_order_shipment_inventory_sync_v2',885);`)
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error { c.Set("basic_auth_admin", true); return next(c) }
	})
	api.RegisterRoutes(e, api.Dependencies{CustomerFulfillment: app.NewService(repo)})
	for _, tc := range []struct {
		name, filter         string
		groups, orders, fees int
		cents                int64
		want                 map[int64]int64
	}{
		{"both orders", "&date_from=2027-01-01", 1, 2, 4, 2450, map[int64]int64{901: 1250, 902: 200, 903: 800, 904: 200}},
		{"shipping only", "&fee_type=shipping", 1, 2, 2, 2050, map[int64]int64{901: 1250, 903: 800}},
		{"unlinked order", "&page=2", 2, 3, 5, 2750, map[int64]int64{905: 300}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			e.ServeHTTP(w, httptest.NewRequest("GET", "/api/customer-fulfillment/501/billing/unbilled?group_orders=1&group_processing=1&limit=1"+tc.filter, nil))
			var p app.BillingPage
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &p) != nil {
				t.Fatalf("billing failed: %d %s", w.Code, w.Body)
			}
			if p.Total != tc.groups || p.OrderTotal != tc.orders || p.FeeTotal != tc.fees || p.SelectableTotal != tc.fees || p.FulfillmentCents != tc.cents || len(p.Rows) != len(tc.want) {
				t.Fatalf("groups=%d orders=%d fees=%d selectable=%d cents=%d page rows=%d", p.Total, p.OrderTotal, p.FeeTotal, p.SelectableTotal, p.FulfillmentCents, len(p.Rows))
			}
			for _, row := range p.Rows {
				if want, ok := tc.want[row.SourceID]; !ok || row.DueCents != want {
					t.Fatalf("unexpected or repeated fee: %+v", row)
				}
				delete(tc.want, row.SourceID)
				if row.SourceID == 905 {
					if row.OrderID != 886 || len(row.ProcessingSources) != 0 {
						t.Fatalf("unexpected standalone order: %+v", row)
					}
				} else if len(row.ProcessingSources) != 1 || row.ProcessingSources[0].RequestNo != "PJ-71" {
					t.Fatalf("missing processing parent: %+v", row)
				}
			}
		})
	}
}
