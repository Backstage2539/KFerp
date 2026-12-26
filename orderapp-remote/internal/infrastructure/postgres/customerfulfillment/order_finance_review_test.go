package customerfulfillment

import (
	"context"
	"fmt"
	"testing"
)

func TestPendingProofDoesNotCreateCashOrDuplicateCustomerCharges(t *testing.T) {
	ctx := context.Background()
	p, s := newCustomerFulfillmentTestDB(t)
	_, err := p.Exec(ctx, fmt.Sprintf(`
 ALTER TABLE %[1]s.orders ADD COLUMN IF NOT EXISTS finance_actual_cents bigint;
 INSERT INTO %[1]s.customers(id,name) VALUES(824000,'测试核对');
 INSERT INTO %[1]s.pay_statuses(id,name) VALUES(824000,'测试已付款') ON CONFLICT DO NOTHING;
 INSERT INTO %[1]s.orders(order_no,customer_id,order_date,total_amount,grand_total,shipping_amount,pay_status_id)
 VALUES('SO-TEST-824',824000,'2026-12-26',100,106,6,824000);`, s))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		actual string
		due    int64
	}{{"NULL", 0}, {"10000", 600}, {"0", 10600}, {"10600", 0}} {
		if _, err = p.Exec(ctx, "UPDATE "+s+".orders SET finance_actual_cents="+tc.actual+" WHERE customer_id=824000"); err != nil {
			t.Fatal(err)
		}
		lines, err := customerSettlementOrderChargesTx(ctx, p, s, 824000, "2026-12-01", "2026-12-31", false, 0)
		if err != nil {
			t.Fatal(err)
		}
		var total int64
		for _, l := range lines {
			total += l.DueCents
		}
		if total != tc.due {
			t.Fatalf("confirmed=%s due=%d want=%d", tc.actual, total, tc.due)
		}
	}
}
