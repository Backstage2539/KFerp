package customerfulfillment

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	app "orderapp/internal/application/sales"
	d "orderapp/internal/domain/shippingreturn"
	sp "orderapp/internal/infrastructure/postgres/sales"
)

func TestShippingReturnCustomerViewHTTP(t *testing.T) {
	f := newFulfillmentEditFixture(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, fmt.Sprintf(`
        INSERT INTO %[1]s.customers(id,name) VALUES(88201,'客户甲'),(88202,'客户乙');
        INSERT INTO %[1]s.orders(order_no,customer_id,order_date,receiver_name,receiver_phone,process_status_id,logistics_company_id)
        SELECT no,cid,'2026-12-02','林晓安','1380000'||suffix,
            (SELECT id FROM %[1]s.order_process_statuses WHERE name='无需生产' LIMIT 1),1
        FROM (VALUES ('A',88201,'1111'),('B',88202,'2222'),('A2',88201,'3333'),('B2',88202,'3333'),('A3',88201,'5555')) AS v(no,cid,suffix)`, f.schema)); err != nil {
		t.Fatal(err)
	}
	cfg := d.DefaultTemplate()
	cfg.CarrierID = 1
	var rows []d.Row
	for i, suffix := range []string{"1111", "2222", "3333", "4444"} {
		rows = append(rows, d.Row{
			RowNo: i + 2, TrackingNo: "SF-" + suffix, Receiver: "林**", Phone: "138****" + suffix,
			Time: "2026-12-02 11:00:00", ActualCents: 610, Status: "pending",
		})
	}
	batch, err := sp.NewRepository(f.pool, f.schema).ImportShippingReturn(ctx, "tester", "mixed.xlsx", "mixed", cfg, rows)
	if err != nil || batch.Total != 4 || batch.Pending != 3 || len(batch.Rows) != 4 ||
		!batch.Rows[0].BulkEligible || !batch.Rows[1].BulkEligible || len(batch.Rows[2].Candidates) != 2 {
		t.Fatalf("mixed batch %+v, %v", batch, err)
	}
	_, send := f.editHTTP(t)
	call := func(method, path string, body, out any) {
		t.Helper()
		w := send(method, path, body)
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), out) != nil {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
	}
	const scope, secondScope = "?customer_id=88201", "?customer_id=88202"
	path := fmt.Sprintf("/api/orders/shipping-return-batches/%d", batch.ID)
	var options struct {
		Current int64 `json:"current_batch_id"`
		Rows    []d.Row
	}
	call("GET", "/api/orders/shipping-return-candidates"+scope, nil, &options)
	if options.Current != batch.ID || len(options.Rows) != 2 {
		t.Errorf("customer A expected two candidates in batch %d, got %d in %d", batch.ID, len(options.Rows), options.Current)
	}
	for _, c := range options.Rows {
		if c.OrderNo != "A" && c.OrderNo != "A2" {
			t.Errorf("other customer's candidate %s", c.OrderNo)
		}
	}
	for _, method := range []string{"GET", "POST"} {
		var result d.Batch
		if method == "GET" {
			call(method, path+scope, nil, &result)
		} else {
			call(method, "/api/orders/shipping-return-rematch"+scope, map[string]int64{"batch_id": batch.ID}, &result)
		}
		if result.CurrentBatchID != batch.ID || result.Total != 2 || result.Pending != 2 || len(result.Rows) != 2 ||
			!result.Rows[0].BulkEligible || len(result.Rows[0].Candidates) != 1 || result.Rows[0].Candidates[0].OrderNo != "A" {
			t.Errorf("%s scoped report: total=%d pending=%d rows=%d", method, result.Total, result.Pending, len(result.Rows))
			continue
		}
		conflict := result.Rows[1]
		if len(conflict.Candidates) != 1 || conflict.Candidates[0].OrderNo != "A2" || conflict.BulkEligible || conflict.BulkReason == "" {
			t.Errorf("filter must preserve ambiguity without disclosing the competing order: %+v", conflict)
		}
	}
	// Submit valid snapshots for A, B and the ambiguous A2. Only A may ship in bulk.
	var items []app.ShippingReturnChoice
	for _, r := range batch.Rows[:3] {
		for _, c := range r.Candidates {
			if c.OrderNo != "B2" {
				items = append(items, app.ShippingReturnChoice{RowID: r.ID, OrderID: c.OrderID, TrackingNo: r.TrackingNo, Version: c.Version, ActualCents: r.ActualCents})
			}
		}
	}
	if len(items) != 3 {
		t.Fatalf("expected A, B, A2 snapshots: %+v", items)
	}
	selectWaybill := func(customer string, item app.ShippingReturnChoice, want int) {
		t.Helper()
		path := fmt.Sprintf("/api/orders/%d/shipping-return-selection%s", item.OrderID, customer)
		if w := send("POST", path, map[string]any{"candidate_id": item.RowID, "version": item.Version}); w.Code != want {
			t.Errorf("%s: expected %d, got %d %s", path, want, w.Code, w.Body)
		}
	}
	selectWaybill(scope, items[1], 409)
	var report struct{ Results []app.ShippingReturnOutcome }
	call("POST", path+"/confirm"+scope, map[string]any{"items": items}, &report)
	if len(report.Results) != 3 || !report.Results[0].Success || report.Results[1].Success || report.Results[1].Error == "" ||
		report.Results[2].Success || report.Results[2].Error == "" {
		t.Errorf("mixed submission: %+v", report.Results)
	}
	// Idempotent replay must still check ownership.
	selectWaybill(scope, items[0], 200)
	selectWaybill(secondScope, items[0], 409)

	var own, otherCustomer, factory d.Batch
	call("GET", path+scope, nil, &own)
	call("GET", path+secondScope, nil, &otherCustomer)
	call("GET", path, nil, &factory)
	if own.Updated != 1 || own.Total != 2 || len(own.Rows) != 2 || own.Rows[0].OrderNo != "A" ||
		otherCustomer.Updated != 0 || otherCustomer.Total != 2 || otherCustomer.Pending != 2 ||
		factory.Updated != 1 || factory.Total != 4 || factory.Pending != 2 || len(factory.Rows) != 4 || len(factory.Rows[2].Candidates) != 2 {
		t.Fatalf("applied/total for A, B, factory: %d/%d, %d/%d, %d/%d", own.Updated, own.Total, otherCustomer.Updated, otherCustomer.Total, factory.Updated, factory.Total)
	}
	var filtered struct {
		Total int
		Rows  []struct{ ID int64 }
	}
	call("GET", fmt.Sprintf("/api/orders%s&shipping_return_batch_id=%d", scope, batch.ID), nil, &filtered)
	if filtered.Total != 2 || len(filtered.Rows) != 2 || filtered.Rows[0].ID == filtered.Rows[1].ID {
		t.Fatalf("expected applied A and pending A2 only: %+v", filtered)
	}
	for _, r := range filtered.Rows {
		if r.ID != items[0].OrderID && r.ID != items[2].OrderID {
			t.Errorf("unexpected order %d in matched list", r.ID)
		}
	}

	// Re-uploading the same historic file can supplement a missing weight,
	// but only the owner of the applied shipment can do so.
	rows[0].SettlementWeightKG = "1.250"
	for _, tc := range []struct {
		customerID int64
		want       int
	}{{88202, 0}, {88201, 1}} {
		view := sp.NewRepository(f.pool, f.schema).ForShippingReturnCustomer(tc.customerID)
		replay, err := view.ImportShippingReturn(ctx, "tester", "mixed.xlsx", "mixed", cfg, rows)
		if err != nil || replay.WeightBackfilled != tc.want {
			t.Fatalf("customer %d changed %d applied weights: %v", tc.customerID, replay.WeightBackfilled, err)
		}
	}
}
