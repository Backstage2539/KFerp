package customerfulfillment

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/labstack/echo/v4"
	"net/http/httptest"
	app "orderapp/internal/application/customerfulfillment"
	fulfillmenthttp "orderapp/internal/interfaces/http/customerfulfillment"
	"testing"
)

func TestIssuedOrderDateSortBeforePagingHTTP(t *testing.T) {
	r := seedBillingOrderDates(t)
	ctx := context.Background()
	_, err := r.pool.Exec(ctx, fmt.Sprintf(`
 INSERT INTO %[1]s.customer_settlement_batches(id,customer_id,settlement_no,period_to,status,total_amount,confirmed_at)
 VALUES (701,840,'B1','2026-12-14','confirmed',12,'2026-12-27'),(702,840,'B2','2026-12-19','confirmed',7,'2026-12-25'),(703,840,'B3',NULL,'confirmed',4,'2026-12-30');
 INSERT INTO %[1]s.customer_settlement_lines(customer_id,settlement_batch_id,charge_type,source_type,source_id,occurred_at,receivable_cents,amount_cents,due_cents,confirmation_status,settlement_status)
 VALUES(840,701,'shipping','customer_fee_item',101,'2026-12-09',500,500,500,'confirmed','confirmed'), (840,701,'shipping','customer_fee_item',106,'2026-12-21',700,700,700,'confirmed','confirmed');
 `, r.schema))
	if err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	fulfillmenthttp.RegisterRoutes(e, fulfillmenthttp.Dependencies{CustomerFulfillment: app.NewService(r)})
	for _, tc := range []struct {
		order string
		want  []string
	}{{"desc", []string{"B1", "B2", "B3"}}, {"asc", []string{"B2", "B1", "B3"}}} {
		for i, no := range tc.want {
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest("GET", fmt.Sprintf("/api/customer-fulfillment/840/billing/bills?order_date_sort=%s&limit=1&page=%d", tc.order, i+1), nil))
			var page app.BillingBillsPage
			if err := json.Unmarshal(rec.Body.Bytes(), &page); rec.Code != 200 || err != nil || len(page.Rows) != 1 || page.Rows[0].SettlementNo != no || page.Summary.TotalAmountCents != 2300 {
				t.Errorf("order %s page %d want %s, got %.250s", tc.order, i+1, no, rec.Body.String())
			}
		}
	}
}
