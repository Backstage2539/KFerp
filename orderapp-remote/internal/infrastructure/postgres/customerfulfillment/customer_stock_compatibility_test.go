package customerfulfillment

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"orderapp/internal/infrastructure/postgres/customerstock"
)

// Optional rehearsal input contains quantities and eligibility flags only.
// Synthetic defaults exercise both legacy finished stock and fractional raw receipts.
func TestRetainedStockUpgradePreservesOpenAndReceivedRights(t *testing.T) {
	pool, schema := seedPR703StockProduct(t)
	ctx := context.Background()
	type state struct {
		Promised, Received, Raw, Closed, Returned, Reserved int64
		Eligible                                            bool
		Status                                              string
	}
	cases := []state{{Promised: 20, Received: 20, Eligible: true, Status: "active"}, {Promised: 20, Closed: 3, Eligible: true, Status: "active"}, {Promised: 20, Received: 5, Eligible: true, Status: "active"}}
	if path := os.Getenv("KFERP_REHEARSAL_ENTITLEMENTS"); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(data, &cases); err != nil {
			t.Fatal(err)
		}
	}
	// A previous release posted 250g against a 1kg unit: received_qty is still zero.
	cases = append(cases, state{Promised: 20, Raw: 250, Eligible: true, Status: "active"})
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(query, schema), args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("ALTER TABLE %[1]s.customer_stock_entitlements ADD COLUMN IF NOT EXISTS raw_received_g bigint NOT NULL DEFAULT 0, ADD COLUMN IF NOT EXISTS closed_qty bigint NOT NULL DEFAULT 0")
	exec("INSERT INTO %[1]s.warehouses(code,name,kind,customer_id,is_virtual,active) VALUES('RAW-A','甲原料仓','raw',501,true,true)")
	exec("ALTER TABLE %[1]s.products ADD COLUMN IF NOT EXISTS product_kind text NOT NULL DEFAULT ''")
	exec("UPDATE %[1]s.products SET product_kind='green_bean' WHERE id=910")
	for i, v := range cases {
		order := int64(81000 + i)
		wh := "DEV-E2E-A1"
		if v.Raw > 0 {
			wh = "RAW-A"
		}
		exec("INSERT INTO %[1]s.orders(id,order_no,customer_id,delivery_mode,delivery_warehouse_code) VALUES($1,$2,501,'customer_stock',$3)", order, fmt.Sprint("QA-", order), wh)
		exec("INSERT INTO %[1]s.order_items(order_id,line_no,product_id,bom_spec_id,bom_variant_id,item_name,spec,qty,unit,unit_price,line_total) VALUES($1,1,910,7031,7032,'验证样本','454g',$2,'袋',1,$2)", order, v.Promised)
		exec("UPDATE %[1]s.customer_stock_entitlements SET received_qty=$2,raw_received_g=$3,closed_qty=$4,returned_qty=$5,status=$6 WHERE source_order_id=$1", order, v.Received, v.Raw, v.Closed, v.Returned, v.Status)
		if v.Reserved > 0 {
			exec("INSERT INTO %[1]s.customer_stock_supply_reservations(entitlement_id,customer_id,request_id,request_item_id,order_id,order_item_id,reserved_qty) SELECT id,customer_id,id,source_order_item_id,source_order_id,source_order_item_id,$2 FROM %[1]s.customer_stock_entitlements WHERE source_order_id=$1", order, v.Reserved)
		}
		if !v.Eligible {
			exec("UPDATE %[1]s.orders SET fulfillment_paused=true WHERE id=$1", order)
		}
	}
	if err := customerstock.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatal(err)
	}
	supply, err := customerstock.ListSupply(ctx, pool, schema, 501, "", false)
	if err != nil {
		t.Fatal(err)
	}
	available := map[int64]int64{}
	for _, s := range supply {
		available[s.OrderID] = s.AvailableQty
	}
	for i, v := range cases {
		order := int64(81000 + i)
		var guarded bool
		if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT %s.customer_stock_has_dependencies($1)", schema), order).Scan(&guarded); err != nil {
			t.Fatal(err)
		}
		if guarded != (v.Raw > 0 || v.Received > 0 || v.Reserved > 0) {
			t.Fatalf("row %d: source dependency %v", i, guarded)
		}
		var want int64
		if v.Eligible && v.Status == "active" && v.Raw == 0 {
			want = max(0, v.Promised-v.Received-v.Closed-v.Reserved)
		}
		if available[order] != want {
			t.Fatalf("row %d: reservable=%d want=%d", i, available[order], want)
		}
	}
	t.Logf("checked %d retained entitlement states", len(cases))
}
