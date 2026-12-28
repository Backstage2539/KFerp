package customerfulfillment

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	d "orderapp/internal/domain/shippingreturn"
	fp "orderapp/internal/infrastructure/postgres/freight"
)

func TestShippingCorrectionFreight(t *testing.T) {
	pool, schema := newMiniDirectShipTestDB(t)
	ctx := context.Background()
	r := fp.NewRepository(pool, schema)
	if err := r.EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(sql, schema)); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO %[1]s.customers(id,name) VALUES(51,'原客户'),(52,'新客户');
 INSERT INTO %[1]s.orders(id,order_no,customer_id,shipping_amount,logistics_company_id) VALUES(81,'A',51,10,1),(82,'B',52,0,1);
 INSERT INTO %[1]s.shipping_return_batches(id,file_key,filename,template,created_by) VALUES(61,'test','test','{"carrier_id":1}','test');
 INSERT INTO %[1]s.shipping_return_rows(id,batch_id,payload,status,selected_order_id) VALUES(71,61,'{"tracking_no":"SF-A","actual_cents":1600}','applied',81)`)
	row := d.Row{ID: 71, TrackingNo: "SF-A", ActualCents: 1600}
	post := func(oid int64, rows ...d.Row) error {
		t.Helper()
		return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if err := fp.LockOrderFreight(ctx, tx); err != nil {
				return err
			}
			_, err := r.ConfirmShippingReturnCostsTx(ctx, tx, oid, 1, rows, "test")
			return err
		})
	}
	if err := post(81, row); err != nil {
		t.Fatal(err)
	}
	// Upgrade a populated table with the original waybill constraint. The old
	// entry must still be releasable after the migration.
	exec(`ALTER TABLE %[1]s.freight_actual_shipments ADD UNIQUE(carrier_id,tracking_no);
 ALTER TABLE %[1]s.freight_actual_shipments DROP COLUMN released_at, DROP COLUMN released_return_row_id`)
	if err := r.EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	release := func(oid, cid int64, change string) error {
		t.Helper()
		return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if err := fp.LockOrderFreight(ctx, tx); err != nil {
				t.Fatal(err)
			}
			if change != "" {
				if _, err := tx.Exec(ctx, fmt.Sprintf(change, schema)); err != nil {
					t.Fatal(err)
				}
			}
			return r.ReleaseShippingReturnTx(ctx, tx, oid, cid, 1, 71, "SF-A", "选错寄件", "tester")
		})
	}
	for name, change := range map[string]string{
		"settled":         "UPDATE %s.customer_fee_items SET status='settled'",
		"batch":           "UPDATE %s.customer_fee_items SET settlement_batch_id=42",
		"modified fee":    "UPDATE %s.customer_fee_items SET amount=5",
		"wrong fee owner": "UPDATE %s.customer_fee_items SET customer_id=52",
		"missing fee":     "DELETE FROM %s.customer_fee_items",
		"credit":          "UPDATE %s.customer_fee_items SET resolution_credit_cents=1",
		"payment":         "UPDATE %s.customer_fee_items SET resolution_cash_received_cents=1",
		"fee line exists": `INSERT INTO %[1]s.customer_settlement_batches(id,customer_id) VALUES(92,51);
 INSERT INTO %[1]s.customer_settlement_lines(customer_id,settlement_batch_id,charge_type,source_type,source_id,occurred_at)
 SELECT 51,92,'shipping','customer_fee_item',id,current_date FROM %[1]s.customer_fee_items`,
		"revision":         "UPDATE %s.freight_actual_shipments SET revision=2",
		"customer":         "UPDATE %s.orders SET customer_id=52 WHERE id=81",
		"carrier":          "UPDATE %s.freight_actual_shipments SET carrier_id=2",
		"order carrier":    "UPDATE %s.orders SET logistics_company_id=2 WHERE id=81",
		"tracking":         "UPDATE %s.freight_actual_shipments SET tracking_no='SF-B'",
		"source":           "UPDATE %s.freight_actual_entries SET request_key='wrong'",
		"grouped":          "UPDATE %s.freight_actual_entries SET shipping_return_group_id=71",
		"row cost":         `UPDATE %s.shipping_return_rows SET payload=jsonb_set(payload,'{actual_cents}','999')`,
		"another shipment": "INSERT INTO %s.freight_actual_shipments(carrier_id,tracking_no,order_id,customer_id) VALUES (1,'SF-B',81,51)",
	} {
		if err := release(81, 51, change); err == nil {
			t.Fatalf("%s not protected", name)
		}
	}
	if err := release(81, 51, ""); err != nil {
		t.Fatal(err)
	}
	if err := release(81, 51, ""); err == nil {
		t.Fatal("duplicate release")
	}
	var reversal int64
	var entries, fees, closed, total, audits int
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*),max(e.id),count(f.id),count(*) FILTER(WHERE f.status='reversed'),sum(round(f.amount*100)),
 (SELECT count(*) FROM %[1]s.audit_logs WHERE entity_type='freight_actual' AND action='reverse')
 FROM %[1]s.freight_actual_shipments s JOIN %[1]s.freight_actual_entries e ON e.shipment_id=s.id
 LEFT JOIN %[1]s.customer_fee_items f ON f.source_type='freight_actual' AND f.source_id=e.id
 WHERE s.order_id=81 AND s.customer_id=51 AND s.tracking_no='SF-A' AND s.released_at IS NOT NULL AND s.actual_cents=0 AND s.billed_cents=0`, schema)).Scan(&entries, &reversal, &fees, &closed, &total, &audits); err != nil || entries != 2 || fees != 2 || closed != 2 || total != 0 || audits != 1 {
		t.Fatalf("entries=%d fees=%d closed=%d total=%d audits=%d err=%v", entries, fees, closed, total, audits, err)
	}
	if err := r.ReverseEntry(ctx, reversal, "undo-release", "不可恢复误挂费用", "tester"); err == nil {
		t.Fatal("archived reversal restored")
	}
	if err := r.EditableTx(ctx, pool, 81); err != nil {
		t.Fatal(err)
	}
	views, err := r.OrderViews(ctx, pool, []int64{81})
	if err != nil || views[81] != nil {
		t.Fatalf("released shipment still billed: %+v %v", views[81], err)
	}
	state, err := r.ReceivableState(ctx, pool, 81)
	if err != nil || state.Current != 1000 || state.Unknown {
		t.Fatalf("receivable %+v %v", state, err)
	}
	// The same return row can move to another customer and back. A cost-only
	// posting has no customer fee rows to retire. A replay must not post twice.
	if err := r.EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := post(82, row); err != nil {
			t.Fatal(err)
		}
	}
	if err := post(81, row); err == nil {
		t.Fatal("claimed another customer's active posting")
	}
	exec("UPDATE %s.shipping_return_rows SET selected_order_id=82")
	if err := release(82, 52, ""); err != nil {
		t.Fatal(err)
	}
	second := d.Row{ID: 72, TrackingNo: "SF-B", ActualCents: 700}
	for i := 0; i < 2; i++ {
		if err := post(81, row, second); err != nil {
			t.Fatal(err)
		}
	}
	views, err = r.OrderViews(ctx, pool, []int64{81, 82})
	if v := views[81]; err != nil || views[82] != nil || v == nil || v.ActualCostCents == nil || *v.ActualCostCents != 2300 || v.FinalReceivableCents == nil || *v.FinalReceivableCents != 2300 {
		t.Fatalf("repost views=%+v %v", views, err)
	}
}
