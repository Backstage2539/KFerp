package customerfulfillment

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	app "orderapp/internal/application/customerfulfillment"
	salesapp "orderapp/internal/application/sales"
)

func TestFulfillmentOrderEditProductionPriceHTTP(t *testing.T) {
	ctx := context.Background()
	f := newOnDemandFulfillmentEditFixture(t)
	if _, err := f.pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s.order_process_statuses(name) SELECT '生产完成' WHERE NOT EXISTS(SELECT 1 FROM %[1]s.order_process_statuses WHERE name='生产完成');
	UPDATE %[1]s.orders SET process_status_id=(SELECT id FROM %[1]s.order_process_statuses WHERE name='生产完成' LIMIT 1) WHERE id=%[2]d;
	INSERT INTO %[1]s.sales_order_documents(order_id,version_no,snapshot_json,is_latest)VALUES(%[2]d,1,'{}',true)`, f.schema, f.request.OrderID)); err != nil {
		t.Fatal(err)
	}
	path, send := f.editHTTP(t)
	w := send("GET", path, nil)
	var v app.FulfillmentOrderEditContext
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || !v.CanEdit || !strings.Contains(w.Body.String(), `"price_only":true`) {
		t.Fatalf("生产完成待发货应允许仅改单价: HTTP %d can_edit=%v reason=%q err=%v", w.Code, v.CanEdit, v.EditBlockReason, err)
	}
	c := editCommand(v)
	price := 42.35
	c.Items[0].UnitPrice = &price
	w = send("POST", path+"/preview", c)
	var p app.FulfillmentOrderEditPreview
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil || w.Code != 200 || p.GoodsTotalCents != 16940 || p.Fees.FeeQuoteToken != v.Fees.FeeQuoteToken {
		t.Fatalf("preview HTTP %d %s", w.Code, w.Body.String())
	}
	c.PreviewToken = p.PreviewToken
	for name, change := range map[string]func(*app.FulfillmentOrderEditCommand){
		"quantity": func(d *app.FulfillmentOrderEditCommand) { d.Items[0].Qty++ },
		"variant":  func(d *app.FulfillmentOrderEditCommand) { d.Items[0].BomVariantID++ },
		"product":  func(d *app.FulfillmentOrderEditCommand) { d.Items[0].ProductID++ },
		"spec":     func(d *app.FulfillmentOrderEditCommand) { d.Items[0].BomSpecID++ },
		"swap":     func(d *app.FulfillmentOrderEditCommand) { d.Items[0].ItemID++ },
		"remove":   func(d *app.FulfillmentOrderEditCommand) { d.Items = nil },
		"add":      func(d *app.FulfillmentOrderEditCommand) { d.Items = append(d.Items, d.Items[0]) },
		"processing": func(d *app.FulfillmentOrderEditCommand) {
			d.Items[0].PurchaseProcessing = &salesapp.PurchaseProcessingSelection{Cancel: true}
		},
		"address": func(d *app.FulfillmentOrderEditCommand) { d.ReceiverAddress += "1" },
		"notes":   func(d *app.FulfillmentOrderEditCommand) { d.Notes += "1" },
	} {
		t.Run(name, func(t *testing.T) {
			d := c
			d.Items = append([]app.FulfillmentOrderEditItemCommand(nil), c.Items...)
			change(&d)
			for _, request := range [][2]string{{"POST", path + "/preview"}, {"PATCH", path}} {
				if got := send(request[0], request[1], d); got.Code != 409 || !strings.Contains(got.Body.String(), "单价") {
					t.Fatalf("%s %d %s", request[0], got.Code, got.Body.String())
				}
			}
		})
	}
	price++
	if w = send("PATCH", path, c); w.Code != 409 {
		t.Fatalf("changed price accepted without preview: %d", w.Code)
	}
	price = 42.35
	if w = send("PATCH", path, c); w.Code != 200 {
		t.Fatalf("PATCH %d %s", w.Code, w.Body.String())
	}
	if w = send("PATCH", path, c); w.Code != 409 {
		t.Fatalf("stale revision accepted %d", w.Code)
	}
	saved, err := f.svc.FulfillmentOrderEdit(ctx, v.OrderID)
	if err != nil || saved.Items[0].UnitPrice != price || saved.Items[0].Qty != 4 || saved.Items[0].ItemID != v.Items[0].ItemID || saved.GoodsTotalCents != 16940 || saved.Fees.FeeQuoteToken != v.Fees.FeeQuoteToken {
		t.Fatalf("bad reloaded amounts or identity %v", err)
	}
	var ok bool
	err = f.pool.QueryRow(ctx, fmt.Sprintf(`SELECT o.total_amount=169.40 AND o.grand_total=169.40 AND s.name='生产完成'
		AND i.unit_price=42.35 AND i.price_overridden AND i.qty=4 AND i.line_total_before_discount=169.40 AND i.line_total=169.40
		AND (i.price_source_json->>'manual_adjusted')::boolean AND i.bean_list_publication_id=$4
		AND ri.qty=4 AND (ri.snapshot->>'unit_price')::numeric=42.35 AND (ri.snapshot->>'line_amount')::numeric=169.40
		AND (ri.snapshot->'price_source'->>'final_unit_price')::numeric=42.35
		AND NOT EXISTS(SELECT 1 FROM %[1]s.sales_order_documents WHERE order_id=o.id AND is_latest)
		AND EXISTS(SELECT 1 FROM %[1]s.audit_logs WHERE entity_type='order' AND entity_id=o.id AND action='fulfillment_edit'
			AND (old_value::jsonb->'items'->0->>'unit_price')::numeric=30 AND (new_value::jsonb->'items'->0->>'unit_price')::numeric=42.35)
	FROM %[1]s.orders o JOIN %[1]s.order_process_statuses s ON s.id=o.process_status_id
	JOIN %[1]s.order_items i ON i.order_id=o.id AND i.id=$2
	JOIN %[1]s.customer_direct_ship_request_items ri ON ri.id=$3 WHERE o.id=$1`, f.schema), v.OrderID, v.Items[0].ItemID, v.Items[0].RequestItemID, v.Items[0].PublicationID).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("order, source, request, audit or cached documents inconsistent: %v", err)
	}
}

func TestFulfillmentOrderEditOriginalPriceAndPlan(t *testing.T) {
	ctx := context.Background()
	f := newOnDemandFulfillmentEditFixture(t)
	v, err := f.svc.FulfillmentOrderEdit(ctx, f.request.OrderID)
	if err != nil {
		t.Fatal(err)
	}
	c := editCommand(v)
	price := 12.34
	c.Items[0].UnitPrice = &price
	p, err := f.svc.PreviewFulfillmentOrderEdit(ctx, c)
	if err != nil || p.GoodsTotalCents != 4936 {
		t.Fatalf("existing on-demand line should accept corrected price before planning: %v", err)
	}
	c.PreviewToken = p.PreviewToken
	if _, err = f.svc.UpdateFulfillmentOrder(ctx, c); err != nil {
		t.Fatal(err)
	}
	v, err = f.svc.FulfillmentOrderEdit(ctx, v.OrderID)
	if err != nil || v.Items[0].BaseLineAmount != 49.36 || v.Items[0].UnitPrice != price {
		t.Fatalf("incorrect updated base amount: %v", err)
	}
	c = editCommand(v)
	c.Items[0].Qty++
	p, err = f.svc.PreviewFulfillmentOrderEdit(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	c.PreviewToken = p.PreviewToken
	if _, err = f.pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s.production_plans(id,plan_no,status) VALUES(861,'PRICE-PLAN','draft');
	INSERT INTO %[1]s.production_plan_items(production_plan_id,product_id,bom_spec_id,bom_variant_id,order_nos) VALUES(861,910,7031,7032,'%[2]s')`, f.schema, v.OrderNo)); err != nil {
		t.Fatal(err)
	}
	if _, err = f.svc.UpdateFulfillmentOrder(ctx, c); err == nil || !strings.Contains(err.Error(), "单价") {
		t.Fatalf("plan created after preview must lock quantity: %v", err)
	}
	c = editCommand(v)
	price = 17
	c.Items[0].UnitPrice = &price
	if result := f.save(t, c); result.GoodsTotalCents != 6800 {
		t.Fatalf("price while planned: %d", result.GoodsTotalCents)
	}
}

func TestFulfillmentProductionPriceState(t *testing.T) {
	for _, tc := range []struct {
		state salesapp.OrderEditState
		want  bool
	}{
		{salesapp.OrderEditState{HasWorkOrder: true}, true},
		{salesapp.OrderEditState{HasProduceBatch: true}, true},
		{salesapp.OrderEditState{HasProductionPlan: true}, true},
		{salesapp.OrderEditState{ProcessStatus: "生产中"}, true},
		{salesapp.OrderEditState{ProcessStatus: "生产完成"}, true},
		{salesapp.OrderEditState{ProcessStatus: "待生产"}, false},
		{salesapp.OrderEditState{ProcessStatus: "生产完成", IsVoid: true}, false},
		{salesapp.OrderEditState{HasWorkOrder: true, HasShipment: true}, false},
		{salesapp.OrderEditState{HasWorkOrder: true, ShipStatus: "部分发货"}, false},
		{salesapp.OrderEditState{HasProductionPlan: true, HasStockDeduction: true}, false},
		{salesapp.OrderEditState{ProcessStatus: "未知状态"}, false},
	} {
		if got := fulfillmentProductionPriceOnly(tc.state); got != tc.want {
			t.Errorf("production price only=%v state=%+v", got, tc.state)
		}
	}
}

func TestFulfillmentPriceProtections(t *testing.T) {
	ctx := context.Background()
	f := newOnDemandFulfillmentEditFixture(t)
	v, err := f.svc.FulfillmentOrderEdit(ctx, f.request.OrderID)
	if err != nil {
		t.Fatal(err)
	}
	c := editCommand(v)
	for _, value := range []float64{0, -1, 1.999, 100000001} {
		c.Items[0].UnitPrice = &value
		if _, err = f.svc.PreviewFulfillmentOrderEdit(ctx, c); err == nil {
			t.Fatalf("invalid price allowed: %v", value)
		}
	}
	price := 19.1
	c.Items[0].UnitPrice = &price
	c.Items[0].ItemID = 0
	if _, err = f.svc.PreviewFulfillmentOrderEdit(ctx, c); err == nil {
		t.Fatal("unpublished price accepted on a new line")
	}
	c.Items[0].ItemID = v.Items[0].ItemID
	p, err := f.svc.PreviewFulfillmentOrderEdit(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	c.PreviewToken = p.PreviewToken
	if _, err = f.pool.Exec(ctx, fmt.Sprintf(`ALTER TABLE %[1]s.orders ADD COLUMN IF NOT EXISTS finance_actual_cents bigint;
	UPDATE %[1]s.orders SET finance_actual_cents=0 WHERE id=%[2]d`, f.schema, v.OrderID)); err != nil {
		t.Fatal(err)
	}
	if _, err = f.svc.UpdateFulfillmentOrder(ctx, c); err == nil || !strings.Contains(err.Error(), "财务") {
		t.Fatalf("finance confirmation after preview not protected: %v", err)
	}
	if _, err = f.pool.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.orders SET finance_actual_cents=NULL WHERE id=%[2]d;
	INSERT INTO %[1]s.customer_settlement_batches(customer_id,settlement_no,status,total_amount,created_by) VALUES(501,'PRICE-LOCK','confirmed',120,'test');
	INSERT INTO %[1]s.customer_settlement_lines(customer_id,settlement_batch_id,charge_type,source_type,source_id,source_no,description,occurred_at,receivable_cents,amount_cents,due_cents,settlement_status)
	SELECT 501,id,'order_goods','order',%[2]d,'PRICE-LOCK','货款',now(),12000,12000,12000,'confirmed' FROM %[1]s.customer_settlement_batches WHERE settlement_no='PRICE-LOCK'`, f.schema, v.OrderID)); err != nil {
		t.Fatal(err)
	}
	if _, err = f.svc.UpdateFulfillmentOrder(ctx, c); err == nil || !strings.Contains(err.Error(), "出账") {
		t.Fatalf("issued order amount not protected: %v", err)
	}
	if _, err = f.svc.PreviewFulfillmentOrderEdit(ctx, editCommand(v)); err != nil {
		t.Fatalf("issued goods should not block an unchanged amount: %v", err)
	}
	if _, err = f.pool.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s.customer_settlement_lines SET reversed_at=now() WHERE source_id=%[2]d;
	UPDATE %[1]s.order_items SET discount_amount=4,discount_type='amount',discount_value=4,line_total=116 WHERE order_id=%[2]d`, f.schema, v.OrderID)); err != nil {
		t.Fatal(err)
	}
	v, err = f.svc.FulfillmentOrderEdit(ctx, v.OrderID)
	if err != nil {
		t.Fatal(err)
	}
	c = editCommand(v)
	c.Items[0].UnitPrice = &price
	if _, err = f.svc.PreviewFulfillmentOrderEdit(ctx, c); err == nil || !strings.Contains(err.Error(), "折扣") {
		t.Fatalf("discount changed silently: %v", err)
	}
}
