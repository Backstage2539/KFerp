package sales

import (
	"context"
	"fmt"
	"testing"
	"time"

	app "orderapp/internal/application/sales"
)

func TestOrderListProjectsOnlyCurrentPagePostgres(t *testing.T) {
	r := seedOrderSearch(t)
	ctx := context.Background()
	exec := func(sql string) {
		t.Helper()
		if _, err := r.pool.Exec(ctx, fmt.Sprintf(sql, r.schema)); err != nil {
			t.Fatal(err)
		}
	}
	exec(`
		INSERT INTO %[1]s.orders(id,order_no,document_date,order_date,customer_id,grand_total)
		SELECT i,'PERF-'||i,'2026-11-01','2026-11-01',501,10 FROM generate_series(1001,2000) i;
		INSERT INTO %[1]s.order_items(order_id,qty,item_name,product_kind)
		SELECT i,1,'item','green_bean' FROM generate_series(1001,2000) i;
		UPDATE %[1]s.orders SET confirmation_status='pending',
			confirmation_pending='{"order":{"document_date":"2026-12-31","grand_total":300,"receiver_name":"改后"},"items":[{"order_id":1001,"qty":1,"product_id":1,"product_kind":"drip_bag"}]}'
		WHERE id=1001;
		ANALYZE %[1]s.orders;
		ANALYZE %[1]s.order_items;
	`)
	query := app.OrderListQuery{Scope: "all", Limit: 20}
	for i := 0; i < 3; i++ {
		start := time.Now()
		list, err := r.ListOrders(ctx, query)
		t.Logf("1,004 active orders, 20 rows/page, run %d: %s", i+1, time.Since(start))
		if err != nil {
			t.Fatal(err)
		}
		if len(list.Rows) != 20 || !list.HasNext || list.Rows[0].ID != 1001 || list.Rows[5].ID != 2000 || list.Rows[0].GrandTotal != "300.00" || list.Rows[0].ProductKindSummary != "drip_bag" {
			t.Fatalf("expected proposed header and items on first page: %+v", list.Rows)
		}
		if list.Summary.Orders != 1004 || list.Summary.Customers != 1 || list.Summary.TotalAmount != "12512.34" || list.Summary.PaidAmount != "100.12" || list.Summary.PendingSettlementAmount != "12412.22" {
			t.Fatalf("summary must aggregate all accepted order values: %+v", list.Summary)
		}
	}
	// Older order snapshots may have JSON null items. The list should never
	// expand the item content of a record outside the requested page.
	exec(`UPDATE %[1]s.orders SET confirmation_pending='{"order":{},"items":null}' WHERE id=1002`)
	query.Q = "改后"
	list, err := r.ListOrders(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Rows) != 1 || list.Rows[0].ID != 1001 || list.Summary.Orders != 1 || list.Summary.TotalAmount != "0.00" {
		t.Fatalf("search and count use proposed data, totals use accepted data: %+v", list)
	}
}
