package customerfulfillment

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"

	app "orderapp/internal/application/sales"
	freightpg "orderapp/internal/infrastructure/postgres/freight"
	"orderapp/internal/infrastructure/postgres/receipts"
	salespg "orderapp/internal/infrastructure/postgres/sales"
	saleshttp "orderapp/internal/interfaces/http/sales"
)

func TestFulfillmentBillStatusFromIssuedCharges(t *testing.T) {
	ctx := context.Background()
	pool, schema := newMiniDirectShipTestDB(t)
	seedMiniDirectShipStock(t, pool, schema)
	if err := freightpg.NewRepository(pool, schema).EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	if err := receipts.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(sql, schema)); err != nil {
			t.Fatal(err)
		}
	}
	// IDs intentionally differ across order, shipment, freight entry, fee and bill line.
	// The original bill line keeps its due snapshot even after full payment.
	exec(`
 ALTER TABLE %[1]s.orders ADD COLUMN IF NOT EXISTS finance_actual_cents bigint;
 INSERT INTO %[1]s.orders(id,order_no,customer_id,portal_service_code,fulfillment_mode,grand_total) VALUES
 (801,'BILL-PAID',501,'direct_ship','stock',0),
 (802,'BILL-UNISSUED',501,'direct_ship','stock',0),
 (803,'BILL-ZERO',501,'direct_ship','stock',0),
 (804,'BILL-GOODS',501,'product_order','',100),
 (805,'BILL-SERVICE',501,'direct_ship','stock',0),
 (806,'BILL-ORDINARY',501,'','',0);
 INSERT INTO %[1]s.customer_fee_items(id,customer_id,fee_type,source_type,source_id,amount,status,settlement_batch_id)
 VALUES(46,501,'direct_ship_service','order',806,5,'unsettled',0);
 INSERT INTO %[1]s.freight_actual_shipments(id,carrier_id,tracking_no,order_id,customer_id) VALUES (11,1,'SF01',801,501),(12,1,'SF02',802,501);
 INSERT INTO %[1]s.freight_actual_entries(id,shipment_id,request_key,actual_cents,target_cents,delta_cents,previous_actual_cents,previous_billed_cents,reason,created_by) VALUES
 (21,11,'k1',1350,1850,1850,0,0,'','test'),(22,12,'k2',1050,1550,1550,0,0,'','test');
 INSERT INTO %[1]s.customer_settlement_batches(id,customer_id,total_amount,status) VALUES
 (31,501,18.50,'paid'),(32,501,100,'paid'),(33,501,2,'confirmed');
 INSERT INTO %[1]s.customer_fee_items(id,customer_id,fee_type,source_type,source_id,amount,status,settlement_batch_id) VALUES
 (41,501,'shipping','freight_actual',21,18.50,'settled',31),
 (42,501,'shipping','freight_actual',22,15.50,'unsettled',0),
 (43,501,'direct_ship_service','order',801,0,'unsettled',0),
 (44,501,'direct_ship_service','order',803,0,'unsettled',0),
 (45,501,'direct_ship_service','direct_ship_order',805,2,'settled',33);
 INSERT INTO %[1]s.customer_settlement_lines(id,customer_id,settlement_batch_id,charge_type,source_type,source_id,occurred_at,receivable_cents,amount_cents,due_cents) VALUES
 (51,501,31,'shipping','customer_fee_item',41,current_date,1850,1850,1850),
 (52,501,32,'order_goods','order',804,current_date,10000,10000,10000),
 (53,501,33,'direct_ship_service','customer_fee_item',45,current_date,200,200,200);
 INSERT INTO %[1]s.customer_settlement_payments(id,customer_id,settlement_batch_id,actor,actual_cents,fully_settled) VALUES (61,501,32,'test',10000,true);
 INSERT INTO %[1]s.cash_receipts(customer_id,source_type,source_id,actual_cents,receivable_cents,payment_method,actor,allocations) VALUES (501,'billing_payment',61,10000,10000,'现金','test','[]');
 INSERT INTO %[1]s.customer_settlement_payment_line_allocations(payment_id,line_id,amount_cents) VALUES(61,52,10000);`)
	e := echo.New()
	saleshttp.RegisterRoutes(e, saleshttp.Dependencies{Sales: app.NewService(salespg.NewRepository(pool, schema))})
	check := func(scope string, expected map[int64]string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/orders?scope="+scope+"&customer_id=501&limit=50", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("orders list: %d %s", rec.Code, rec.Body.String())
		}
		var page struct {
			Rows []struct {
				ID      int64  `json:"id"`
				OrderNo string `json:"order_no"`
				Status  string `json:"fulfillment_bill_status"`
			} `json:"rows"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		for _, o := range page.Rows {
			want, ok := expected[o.ID]
			if !ok {
				continue
			}
			if o.Status != want {
				t.Errorf("%s %s fulfillment_bill_status=%q want %q", scope, o.OrderNo, o.Status, want)
			}
			delete(expected, o.ID)
		}
		if len(expected) > 0 {
			t.Fatalf("missing orders %v", expected)
		}
	}
	check("fulfillment", map[int64]string{801: "settled", 802: "unbilled", 803: "", 804: "settled", 805: "outstanding"})
	check("all", map[int64]string{801: "settled", 802: "unbilled", 803: "", 804: "settled", 805: "outstanding", 806: ""})
	check("", map[int64]string{801: "settled", 804: "settled", 806: ""})
	customerList, err := salespg.NewRepository(pool, schema).ListOrders(ctx, app.OrderListQuery{
		Scope: "all", CustomerID: 501, CustomerView: true, OrderID: 801, Limit: 1,
	})
	if err != nil || len(customerList.Rows) != 1 || customerList.Rows[0].FulfillmentBillStatus != "" {
		t.Fatalf("customer view should not gain staff billing badges: %+v err=%v", customerList.Rows, err)
	}
	exec(`UPDATE %[1]s.customer_settlement_payment_line_allocations SET amount_cents=5000 WHERE payment_id=61;`)
	check("fulfillment", map[int64]string{804: "outstanding"})
	exec(`UPDATE %[1]s.customer_settlement_payment_line_allocations SET amount_cents=10000 WHERE payment_id=61;`)
	exec(`UPDATE %[1]s.customer_fee_items SET amount=1 WHERE id=43;
 UPDATE %[1]s.orders SET finance_actual_cents=0 WHERE id=804;
 UPDATE %[1]s.customer_settlement_batches SET status='paid' WHERE id=33;`)
	check("fulfillment", map[int64]string{801: "unbilled", 804: "outstanding", 805: "settled"})
	exec(`UPDATE %[1]s.customer_fee_items SET status='reversed' WHERE id=43;
 UPDATE %[1]s.orders SET finance_actual_cents=NULL WHERE id=804;
 UPDATE %[1]s.cash_receipts SET reversed_at=now() WHERE source_id=61;
 UPDATE %[1]s.customer_settlement_batches SET status='confirmed' WHERE id=31;
 UPDATE %[1]s.customer_fee_items SET resolution_cash_tracked=true,resolution_cash_received_cents=200,resolution_credit_cents=20,resolution_settled_out_cents=90 WHERE id=45;`)
	check("fulfillment", map[int64]string{801: "outstanding", 804: "outstanding", 805: "outstanding"})
	exec(`UPDATE %[1]s.customer_settlement_batches SET status='paid' WHERE id=31;
 UPDATE %[1]s.customer_settlement_lines SET reversed_at=now() WHERE id=51;
 INSERT INTO %[1]s.customer_settlement_batches(id,customer_id,total_amount,status) VALUES(34,501,15.50,'draft');
 UPDATE %[1]s.customer_fee_items SET status='settled',settlement_batch_id=34 WHERE id=42;`)
	check("fulfillment", map[int64]string{801: "", 802: "unbilled"})
}
