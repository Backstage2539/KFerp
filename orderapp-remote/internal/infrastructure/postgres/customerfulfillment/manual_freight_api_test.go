package customerfulfillment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/customerfulfillment"
	fd "orderapp/internal/domain/freight"
	freightpg "orderapp/internal/infrastructure/postgres/freight"
	freighthttp "orderapp/internal/interfaces/http/freight"
)

func TestManualFreightAPI(t *testing.T) {
	ctx := context.Background()
	pool, schema := newMiniDirectShipTestDB(t)
	repo := NewRepository(pool, schema)
	fr := freightpg.NewRepository(pool, schema)
	e := echo.New()
	freighthttp.RegisterRoutes(e, pool, schema, app.NewService(repo))
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(sql, schema)); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO %[1]s.customers(id,name) VALUES(501,'代发测试'),(502,'其他客户');
		INSERT INTO %[1]s.logistics_companies(id,name,active) VALUES(705,'测试快递',true);
		INSERT INTO %[1]s.logistics_products(id,company_id,name,active) VALUES(705,705,'标准快递',true);
		INSERT INTO %[1]s.customer_service_capabilities(customer_id,capability_code,enabled) VALUES(501,'settlement',true);
		INSERT INTO %[1]s.orders(id,order_no,order_date,customer_id,portal_service_code,fulfillment_mode,
			ship_method,ship_status_id,ship_tracking_no,receiver_name,receiver_phone,receiver_address,logistics_company_id)
		SELECT i,'SO-'||i,'2026-12-09',501,CASE WHEN i=1 THEN 'direct_ship' ELSE '' END,CASE WHEN i=1 THEN 'stock' ELSE '' END,
			'courier',(SELECT id FROM %[1]s.ship_statuses WHERE name='已发货' LIMIT 1),'00SF'||i,'测试','13800000000','测试地址',705
		FROM generate_series(1,6) i;
		UPDATE %[1]s.orders SET shipping_amount=10,grand_total=10 WHERE id=4;
		UPDATE %[1]s.orders SET total_amount=60,grand_total=60 WHERE id=5;
		INSERT INTO %[1]s.order_shipping_trackings(order_id,tracking_no,source,created_by) VALUES(1,'00SF1','tracking_excel','test');
		INSERT INTO %[1]s.order_shipments(id,shipment_no,status) VALUES(101,'SHIP-1','shipped');
		INSERT INTO %[1]s.order_shipment_orders(shipment_id,order_id,tracking_no,shipped_at) VALUES(101,1,'00SF1','2026-12-10 12:00:00+08');`)
	for i := int64(1); i <= 6; i++ {
		q := fd.Snapshot{Protocol: fd.Protocol, CarrierID: 705, ProductID: 705, Policy: fd.Policy{CustomerID: 501, Scene: "sale"}, Status: "pending_actual"}
		switch i {
		case 1:
			q.Policy.Scene = "stock"
			q.Policy.SurchargeCents, q.SurchargeCents = 300, 300
		case 2:
			q.Policy.FreeShipping, q.Status = true, "free"
		case 4:
			q.Protocol, q.ChargeMode, q.CurrentReceivableCents = fd.OrderProtocol, "auto_current", 1000
		case 5:
			q.Policy.SurchargeCents, q.SurchargeCents = 300, 300
		}
		q.Token = fd.Token(q)
		if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return fr.SaveSnapshotTx(ctx, tx, i, q, "test") }); err != nil {
			t.Fatal(err)
		}
	}

	call := func(action string, body any, want int) freightpg.ManualFreightResult {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/settings/logistics/manual-freight/"+action, bytes.NewReader(raw))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s got %d, want %d: %s", action, raw, rec.Code, want, rec.Body.String())
		}
		var out freightpg.ManualFreightResult
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if want == 400 && out.Error == "" {
			t.Fatalf("%s %s: missing rejection reason", action, raw)
		}
		return out
	}
	count := func(table, where string, want int) {
		t.Helper()
		assertCustomerFulfillmentCount(t, pool, schema, table, where, 0, want)
	}
	req := map[string]any{"order_id": 1, "customer_id": 501, "tracking_no": "00SF1", "actual_cents": 1234}
	preview := call("preview", req, 200)
	if preview.ConfirmationReason != "将按实际成本及附加费确认运费" {
		t.Errorf("preview should not report posting completed: %q", preview.ConfirmationReason)
	}
	if preview.PreviewToken == "" || preview.OrderID != 1 || preview.CustomerID != 501 ||
		preview.CustomerName != "代发测试" || preview.OrderNo != "SO-1" || preview.CarrierName != "测试快递" ||
		preview.TrackingNo != "00SF1" || preview.ActualCents != 1234 || preview.SurchargeCents != 300 ||
		preview.DeltaCents != 1534 || preview.FinalReceivableCents != 1534 || preview.ConfirmationReason == "" || preview.FreeShipping {
		t.Fatalf("manual freight preview: %+v", preview)
	}
	call("preview", map[string]any{"order_id": 1, "customer_id": 502, "tracking_no": "00SF1", "actual_cents": 1234}, 400)
	call("preview", map[string]any{"order_id": 1, "customer_id": 501, "tracking_no": "00SF2", "actual_cents": 1234}, 400)
	exec(`UPDATE %[1]s.orders SET ship_status_id=(SELECT id FROM %[1]s.ship_statuses WHERE name='待发货' LIMIT 1) WHERE id=1`)
	call("preview", req, 400)
	exec(`UPDATE %[1]s.orders SET ship_status_id=(SELECT id FROM %[1]s.ship_statuses WHERE name='已发货' LIMIT 1),is_void=true WHERE id=1`)
	call("preview", req, 400)
	exec(`UPDATE %[1]s.orders SET is_void=false WHERE id=1`)
	exec(`UPDATE %[1]s.orders SET ship_method='self_pickup' WHERE id=1`)
	call("preview", req, 400)
	exec(`UPDATE %[1]s.orders SET ship_method='courier' WHERE id=1`)
	preview = call("preview", req, 200)
	req["preview_token"] = preview.PreviewToken
	req["actual_cents"] = 1235
	call("confirm", req, 400)
	req["actual_cents"] = 1234
	// The parcel list can change after preview. Confirmation must recheck it.
	exec(`INSERT INTO %[1]s.order_shipping_trackings(order_id,tracking_no,source,created_by) VALUES(1,'SECOND','tracking_excel','test')`)
	call("confirm", req, 400)
	exec(`DELETE FROM %[1]s.order_shipping_trackings WHERE tracking_no='SECOND'`)
	count("freight_actual_shipments", "true", 0)
	count("freight_import_batches", "true", 0)
	count("customer_fee_items", "true", 0)

	delete(req, "preview_token")
	req["preview_token"] = call("preview", req, 200).PreviewToken
	posted := call("confirm", req, 200)
	replay := call("confirm", req, 200)
	if posted.ConfirmationReason != "已按实际成本及附加费确认运费" {
		t.Errorf("confirmation missing actual posting reason: %q", posted.ConfirmationReason)
	}
	if posted.EntryID <= 0 || replay.EntryID != posted.EntryID || posted.DeltaCents != 1534 ||
		posted.ActualCents != 1234 || posted.TrackingNo != "00SF1" || posted.OrderID != 1 || posted.CustomerID != 501 {
		t.Fatalf("first confirmation %+v, replay %+v", posted, replay)
	}
	count("freight_actual_entries", "true", 1)
	count("audit_logs", fmt.Sprintf(`entity_type='freight_actual' AND entity_id=%d AND action='confirm'
		AND new_value::jsonb @> '{"source":"manual","order_id":1,"customer_id":501,"carrier_id":705,"tracking_no":"00SF1","actual_cents":1234,"surcharge_cents":300,"delta_cents":1534}'`, posted.EntryID), 1)
	count("freight_actual_shipments", "order_id=1 AND customer_id=501 AND tracking_no='00SF1' AND actual_cents=1234 AND billed_cents=1534", 1)
	count("orders", "id=1 AND ship_tracking_no='00SF1' AND shipping_amount=0 AND grand_total=0", 1)
	count("order_shipment_orders", "order_id=1", 1)
	count("order_shipment_orders", "shipment_id=101 AND tracking_no='00SF1' AND shipped_at='2026-12-10 12:00:00+08'", 1)
	count("order_stock_deductions", "order_id=1", 0)
	delete(req, "preview_token")
	call("preview", req, 400)

	// A later Excel bill for the same cost must not charge the customer twice.
	batch, err := fr.PreviewImport(ctx, 705, "manual-repeat", "repeat.xlsx", []freightpg.ImportRow{{RowNo: 2, TrackingNo: "00SF1", ActualCents: 1234}}, "test")
	if err != nil || len(batch.Rows) != 1 || batch.Rows[0].Error != "" || batch.Rows[0].DeltaCents != 0 {
		t.Fatalf("same-cost carrier import: %+v err=%v", batch, err)
	}
	if _, err = fr.ConfirmImport(ctx, batch.ID, "test"); err != nil {
		t.Fatal(err)
	}
	page, err := repo.ListUnbilledCharges(ctx, app.BillingQuery{CustomerID: 501, FeeType: "shipping"})
	if err != nil || len(page.Rows) != 1 || page.Rows[0].OrderID != 1 || page.Rows[0].SourceNo != "00SF1" || page.Rows[0].OccurredAt != "2026-12-09" || page.Rows[0].DueCents != 1534 {
		t.Fatalf("unbilled shipping: %+v err=%v", page.Rows, err)
	}

	// Free shipping records the actual cost. An explicit zero is also valid.
	for _, tc := range []struct {
		id, actual int
		free       bool
	}{{2, 789, true}, {3, 0, false}} {
		body := map[string]any{"customer_id": 501, "order_id": tc.id, "tracking_no": fmt.Sprintf("00SF%d", tc.id), "actual_cents": tc.actual}
		p := call("preview", body, 200)
		if p.FreeShipping != tc.free || p.DeltaCents != 0 || p.FinalReceivableCents != 0 {
			t.Fatalf("cost only: %+v", p)
		}
		body["preview_token"] = p.PreviewToken
		call("confirm", body, 200)
		count("freight_actual_shipments", fmt.Sprintf("order_id=%d AND actual_cents=%d AND billed_cents=0", tc.id, tc.actual), 1)
	}
	count("customer_fee_items", "fee_type='shipping'", 1)

	// Only the outstanding difference is chargeable on a regular sale. A
	// payment or an issued original shipping line invalidates the preview.
	sale := map[string]any{"order_id": 4, "customer_id": 501, "tracking_no": "00SF4", "actual_cents": 1234}
	before := call("preview", sale, 200)
	if before.DeltaCents != 234 || before.FinalReceivableCents != 1234 {
		t.Fatalf("existing order freight counted twice: %+v", before)
	}
	sale["preview_token"] = before.PreviewToken
	exec(`UPDATE %[1]s.orders SET payment_shipping_amount=10 WHERE id=4`)
	call("confirm", sale, 400)
	exec(`UPDATE %[1]s.orders SET payment_shipping_amount=0 WHERE id=4`)
	delete(sale, "preview_token")
	exec(`ALTER TABLE %[1]s.orders ADD COLUMN IF NOT EXISTS resolution_shipping_credit_cents bigint NOT NULL DEFAULT 0;
		UPDATE %[1]s.orders SET resolution_shipping_credit_cents=600 WHERE id=4`)
	call("preview", sale, 400)
	exec(`UPDATE %[1]s.orders SET resolution_shipping_credit_cents=0 WHERE id=4`)
	sale["preview_token"] = call("preview", sale, 200).PreviewToken
	exec(`INSERT INTO %[1]s.customer_settlement_batches(id,customer_id,settlement_no,period_from,period_to,status,total_amount,confirmed_at)
		VALUES(901,501,'ISSUED','2026-12-01','2026-12-31','confirmed',70,now());
		INSERT INTO %[1]s.customer_settlement_lines(customer_id,settlement_batch_id,charge_type,source_type,source_id,occurred_at,receivable_cents,amount_cents,due_cents,settlement_status)
		VALUES(501,901,'shipping','order',4,'2026-12-09',1000,1000,1000,'confirmed'),
			(501,901,'order_goods','order',5,'2026-12-09',6000,6000,6000,'confirmed')`)
	call("confirm", sale, 400)
	delete(sale, "preview_token")
	call("preview", sale, 400)
	count("freight_actual_shipments", "order_id=4", 0)

	// A bill for goods alone leaves the order eligible. A zero cost still
	// retains the frozen surcharge as a separate, unbilled charge.
	goods := map[string]any{"order_id": 5, "customer_id": 501, "tracking_no": "00SF5", "actual_cents": 0}
	zero := call("preview", goods, 200)
	if zero.DeltaCents != 300 || zero.FinalReceivableCents != 300 || zero.FreeShipping {
		t.Fatalf("zero cost with surcharge: %+v", zero)
	}
	goods["preview_token"] = zero.PreviewToken
	fee := call("confirm", goods, 200)
	count("customer_fee_items", fmt.Sprintf("source_type='freight_actual' AND source_id=%d AND fee_type='shipping' AND amount=3 AND status='unsettled'", fee.EntryID), 1)
	count("customer_settlement_lines", "settlement_batch_id=901", 2)

	t.Run("concurrent confirmations charge once", func(t *testing.T) {
		cents := int64(810)
		input := freightpg.ManualFreightInput{OrderID: 6, CustomerID: 501, TrackingNo: "00SF6", ActualCents: &cents}
		p, err := fr.ManualFreight(ctx, input, false, "staff")
		if err != nil {
			t.Fatal(err)
		}
		input.PreviewToken = p.PreviewToken
		type attempt struct {
			id  int64
			err error
		}
		results := make(chan attempt, 2)
		for i := 0; i < 2; i++ {
			go func() {
				out, err := fr.ManualFreight(ctx, input, true, "staff")
				results <- attempt{out.EntryID, err}
			}()
		}
		a, b := <-results, <-results
		if a.err != nil || b.err != nil || a.id <= 0 || a.id != b.id {
			t.Fatalf("expected same successful posting, got %+v and %+v", a, b)
		}
		views, err := fr.OrderViews(ctx, pool, []int64{6})
		view := views[6]
		if err != nil || view == nil || view.ActualCostCents == nil || *view.ActualCostCents != cents ||
			view.FinalReceivableCents == nil || *view.FinalReceivableCents != cents {
			t.Fatalf("post-confirmation order amount %+v / %v", view, err)
		}
	})
}
