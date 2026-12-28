package customerfulfillment

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/sales"
	d "orderapp/internal/domain/shippingreturn"
	sp "orderapp/internal/infrastructure/postgres/sales"
	saleshttp "orderapp/internal/interfaces/http/sales"
)

func TestShippingCorrectionHTTP(t *testing.T) {
	f := newFulfillmentEditFixture(t)
	ctx := context.Background()
	oid := f.request.OrderID
	r := sp.NewRepository(f.pool, f.schema)
	exec := func(s string, args ...any) {
		t.Helper()
		if _, err := f.pool.Exec(ctx, fmt.Sprintf(s, f.schema), args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO %[1]s.stock_batches(batch_code,item_type,item_id,item_name,spec_g,bom_spec_id,bom_variant_id,owner_customer_id,qty_units,remaining_units,quality_status)
VALUES('CORRECT','finished_product',910,'测试库存',0,7031,7032,501,4,4,'passed');
UPDATE %[1]s.finished_inventory SET onhand_units=4 WHERE product_id=910 AND bom_spec_id=7031 AND warehouse='DEV-E2E-A1';
INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,item_name,owner_customer_id,spec_g,bom_spec_id,bom_variant_id,warehouse,source_doc_type,source_doc_id,source_batch_code,qty_change_units,qty_after_units)
VALUES('finished_product',910,'测试库存',501,0,7031,7032,'DEV-E2E-A1','production_run',703,'CORRECT',4,4);`)
	edit, err := f.svc.FulfillmentOrderEdit(ctx, oid)
	if err != nil {
		t.Fatal(err)
	}
	cmd := editCommand(edit)
	cmd.ReplacePendingWithStock = true
	f.save(t, cmd)
	cfg := d.DefaultTemplate()
	cfg.CarrierID = 1
	batch, err := r.ImportShippingReturn(ctx, "tester", "returns.xlsx", "shipping-correction", cfg, []d.Row{
		{RowNo: 2, TrackingNo: "SF-WRONG", ActualCents: 1130, Receiver: "测*", Phone: "138****0000", Status: "pending"},
		{RowNo: 3, TrackingNo: "SF-RIGHT", ActualCents: 1270, Receiver: "张*", Phone: "139****0001", Status: "pending"},
	})
	if err != nil || len(batch.Rows) != 2 || len(batch.Rows[0].Candidates) != 1 {
		t.Fatalf("import %+v: %v", batch, err)
	}
	old := batch.Rows[0].Candidates[0]
	if _, err = r.SelectShippingReturns(ctx, "tester", oid, []int64{old.ID}, old.Version); err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	employee := true
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if employee {
				c.Set("employee_id", int64(703))
				c.Set("actor", "employee:703")
			}
			return next(c)
		}
	})
	saleshttp.RegisterRoutes(e, saleshttp.Dependencies{Sales: app.NewService(r), Authz: fulfillmentEditTestAuthz{}})
	call := func(suffix string, body map[string]any, want int) map[string]any {
		t.Helper()
		method := "POST"
		if body == nil {
			method = "GET"
		}
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, fmt.Sprintf("/api/orders/%d/%s", oid, suffix), strings.NewReader(string(raw)))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		w := httptest.NewRecorder()
		e.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s wanted %d got %d %s", method, suffix, want, w.Code, w.Body.String())
		}
		var got map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	const path = "shipping-correction"
	detail := call("detail?lightweight=1", nil, 200)
	if detail["edit_data"].(map[string]any)["shipping_return_managed"] != true {
		t.Fatal("missing return source in shipped order detail")
	}
	state := call(path, nil, 200)
	exec(`UPDATE %[1]s.message_business_events SET processed_at=NULL, payload='{"tracking_no":"SF-WRONG"}' WHERE order_id=$1 AND event_type='shipment_created'`, oid)
	if state["tracking_no"] != "SF-WRONG" || state["actual_cents"] != float64(1130) || state["version"] == "" || state["receiver_company"] != "原公司" {
		t.Fatalf("bad state %+v", state)
	}
	employee = false
	call(path, nil, 403)
	call(path, state, 403)
	employee = true
	data := map[string]any{"tracking_no": "SF-WRONG", "version": state["version"], "receiver_name": "张三", "receiver_phone": "13900000001", "receiver_company": "新公司", "receiver_address": "北京市海淀区测试路9号", "remove_tracking": true, "actor": "spoof"}
	call(path, data, 400)
	data["reason"] = "选错寄件行"
	data["tracking_no"] = "SF-RIGHT"
	call(path, data, 409)
	data["tracking_no"] = "SF-WRONG"
	data["version"] = "old"
	call(path, data, 409)
	data["version"] = state["version"]
	exec(`UPDATE %[1]s.customer_fee_items SET status='settled' WHERE source_type='freight_actual'`)
	call(path, data, 409)
	exec(`UPDATE %[1]s.customer_fee_items SET status='unsettled' WHERE source_type='freight_actual'`)
	exec(`UPDATE %[1]s.orders SET is_void=true WHERE id=$1`, oid)
	call(path, data, 409)
	exec(`UPDATE %[1]s.orders SET is_void=false WHERE id=$1`, oid)
	exec(`INSERT INTO %[1]s.order_shipping_trackings(order_id,tracking_no,source) VALUES($1,'OTHER','order_drawer')`, oid)
	call(path, data, 409)
	exec(`DELETE FROM %[1]s.order_shipping_trackings WHERE order_id=$1 AND tracking_no='OTHER'`, oid)
	assert := func(check string) {
		t.Helper()
		var ok bool
		if err := f.pool.QueryRow(ctx, fmt.Sprintf("SELECT "+check+" FROM %[1]s.orders o WHERE o.id=$1", f.schema), oid).Scan(&ok); err != nil || !ok {
			t.Fatalf("check failed: %s (%v)", check, err)
		}
	}
	assert(`ship_tracking_no='SF-WRONG' AND receiver_name='测试' AND (SELECT count(*) FROM %[1]s.freight_actual_entries)=1`)
	// A failure after freight reversal must roll back both the fee and the order.
	data["receiver_address"] = "地址不完整"
	call(path, data, 409)
	assert(`ship_tracking_no='SF-WRONG' AND receiver_name='测试' AND (SELECT count(*) FROM %[1]s.freight_actual_entries)=1 AND EXISTS(SELECT 1 FROM %[1]s.shipping_return_rows WHERE selected_order_id=o.id AND status='applied')`)
	data["receiver_address"] = "北京市海淀区测试路9号"
	// Address-only edits must not change the waybill, charges, or customer address book.
	data["remove_tracking"] = false
	call(path, data, 200)
	assert(`ship_tracking_no='SF-WRONG' AND receiver_name='张三' AND (SELECT count(*) FROM %[1]s.freight_actual_entries)=1
 AND EXISTS(SELECT 1 FROM %[1]s.customer_direct_ship_requests r JOIN %[1]s.customer_direct_ship_request_orders ro ON ro.request_id=r.id WHERE ro.order_id=o.id AND r.recipient_name='张三' AND r.recipient_phone='13900000001' AND r.detail_address LIKE '%%测试路9号')`)
	data["remove_tracking"] = true
	call(path, data, 409)
	data["version"] = call(path, nil, 200)["version"]
	data["receiver_address"] = "北京市海淀区测试路10号"
	call(path, data, 200)
	call(path, data, 409)
	assert(`coalesce(ship_tracking_no,'')='' AND receiver_company='新公司' AND receiver_address='北京市海淀区测试路10号'
 AND NOT EXISTS(SELECT 1 FROM %[1]s.order_shipping_trackings WHERE order_id=o.id)
 AND EXISTS(SELECT 1 FROM %[1]s.shipping_return_rows WHERE payload->>'tracking_no'='SF-WRONG' AND selected_order_id IS NULL AND status='pending')
 AND (SELECT sum(amount) FROM %[1]s.customer_fee_items WHERE source_type='freight_actual')=0
 AND NOT EXISTS(SELECT 1 FROM %[1]s.customer_fee_items WHERE source_type='freight_actual' AND status='unsettled')
 AND EXISTS(SELECT 1 FROM %[1]s.audit_logs WHERE entity_type='order' AND entity_id=o.id AND field='shipping_correction' AND actor<>'spoof')`)
	if got := call(path, nil, 200); got["tracking_no"] != "" {
		t.Fatalf("not released: %+v", got)
	}
	call("shipping-tracking", map[string]any{"tracking_no": "SF-APPEND"}, 400)
	choices, err := r.ShippingReturnCandidates(ctx, oid)
	if err != nil || len(choices) != 1 || !choices[0].Correction || !choices[0].CanSelect || choices[0].TrackingNo != "SF-RIGHT" || choices[0].BulkReason == "" {
		t.Fatalf("manual replacement %+v %v", choices, err)
	}
	v := choices[0]
	refreshed, err := r.ShippingReturnBatch(ctx, batch.ID)
	if err != nil || refreshed.Rows[1].BulkEligible || len(refreshed.Rows[1].Candidates) != 1 || !refreshed.Rows[1].Candidates[0].Correction {
		t.Fatalf("expected manual correction: %+v %v", refreshed, err)
	}
	call("shipping-return-selection", map[string]any{"candidate_ids": []int64{old.ID, v.ID}, "version": v.Version}, 409)
	if _, err := r.ConfirmShippingReturn(ctx, "tester", batch.ID, app.ShippingReturnChoice{RowID: v.ID, OrderID: oid, Version: v.Version, TrackingNo: v.TrackingNo, ActualCents: v.ActualCents}); err == nil {
		t.Fatal("batch cannot rebind")
	}
	call("shipping-return-selection", map[string]any{"candidate_id": old.ID, "version": v.Version}, 409)
	call("shipping-return-selection", map[string]any{"candidate_id": v.ID, "version": v.Version}, 200)
	call("shipping-return-selection", map[string]any{"candidate_id": v.ID, "version": v.Version}, 200)
	assert(`ship_tracking_no='SF-RIGHT' AND (SELECT name FROM %[1]s.ship_statuses WHERE id=o.ship_status_id)='已发货'
 AND (SELECT count(*) FROM %[1]s.order_stock_deductions WHERE order_id=o.id)=1
 AND (SELECT remaining_units FROM %[1]s.stock_batches WHERE batch_code='CORRECT')=0
 AND (SELECT count(*) FROM %[1]s.freight_actual_entries)=3
 AND NOT EXISTS(SELECT 1 FROM %[1]s.message_business_events WHERE order_id=o.id AND event_type='shipment_created' AND (processed_at IS NULL OR source_key LIKE '%%SF-RIGHT'))
 AND (SELECT count(*) FROM %[1]s.customer_fee_items WHERE source_type='freight_actual' AND status='unsettled')=1
 AND EXISTS(SELECT 1 FROM %[1]s.shipping_return_rows WHERE selected_order_id=o.id AND status='applied' AND payload->>'tracking_no'='SF-RIGHT')`)
}
