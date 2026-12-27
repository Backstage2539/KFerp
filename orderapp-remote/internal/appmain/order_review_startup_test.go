package appmain

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"strings"
	"testing"
	"time"
)

func TestClosedDirectShipOrderSurvivesRepeatedAppBootstrap(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("ORDERAPP_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("disposable PostgreSQL required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("pr824_bootstrap_%d", time.Now().UnixNano())
	if _, err = pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); pool.Close() })

	if err = ensureAppSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	// A direct shipment created after the previous boot may have no document
	// date and legacy, weightless lines. Both used to be rewritten on startup.
	if _, err = pool.Exec(ctx, fmt.Sprintf(`
 INSERT INTO %[1]s.customers(id,name) VALUES (82401,'测试代发客户');
 INSERT INTO %[1]s.orders(id,customer_id,order_no,order_date,portal_service_code,receiver_name)
 VALUES(82401,82401,'PR824-closed','2026-11-24','direct_ship','原单收件人');
 INSERT INTO %[1]s.order_items(id,order_id,line_no,item_name,qty) VALUES (82401,82401,1,'历史明细',1);
 INSERT INTO %[1]s.customer_direct_ship_import_orders(customer_id,status,order_id,order_date,receiver_address)
 VALUES(82401,'submitted',82401,'2026-11-24','旧地址'),(82401,'submitted',0,'2026-11-23','未匹配历史记录');
 INSERT INTO %[1]s.finance_monthly_reports(month,status) VALUES ('2026-11','closed');`, schema)); err != nil {
		t.Fatal(err)
	}
	snapshot := func() string {
		var value string
		if err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT jsonb_build_array(o.document_date,o.receiver_name,oi.id,oi.qty,(SELECT count(*) FROM %[1]s.orders WHERE customer_id=82401))::text FROM %[1]s.orders o JOIN %[1]s.order_items oi ON oi.order_id=o.id WHERE o.id=82401`, schema)).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	before := snapshot()
	for run := 1; run <= 2; run++ {
		if err = ensureAppSchema(ctx, pool, schema); err != nil {
			t.Fatalf("restart %d: %v", run, err)
		}
		if after := snapshot(); after != before {
			t.Fatalf("restart %d changed closed order %s -> %s", run, before, after)
		}
	}
}
