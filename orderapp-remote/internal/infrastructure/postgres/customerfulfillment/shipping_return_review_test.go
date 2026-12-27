package customerfulfillment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	app "orderapp/internal/application/sales"
	d "orderapp/internal/domain/shippingreturn"
	fp "orderapp/internal/infrastructure/postgres/freight"
	sp "orderapp/internal/infrastructure/postgres/sales"
	saleshttp "orderapp/internal/interfaces/http/sales"
)

func TestShippingReturnNovemberReview(t *testing.T) {
	pool, schema := newMiniDirectShipTestDB(t)
	ctx := context.Background()
	if err := fp.NewRepository(pool, schema).EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	repo := sp.NewRepository(pool, schema)
	cfg := d.DefaultTemplate()
	cfg.CarrierID = 1
	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s.customers(name) VALUES('核对测试') RETURNING id", schema)).Scan(&customerID); err != nil {
		t.Fatal(err)
	}
	order := func(day, suffix string) (int64, string) {
		t.Helper()
		var id int64
		var version string
		if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %[1]s.orders AS o(order_no,order_date,customer_id,receiver_name,receiver_phone,process_status_id,logistics_company_id)
   VALUES($1,$2,$3,'林晓安',$4,(SELECT id FROM %[1]s.order_process_statuses WHERE name='无需生产' LIMIT 1),1) RETURNING id,md5(to_jsonb(o)::text)`, schema), "REVIEW-"+day+"-"+suffix, day, customerID, "1380000"+suffix).Scan(&id, &version); err != nil {
			t.Fatal(err)
		}
		return id, version
	}
	row := func(n int, suffix string) d.Row {
		return d.Row{RowNo: n, TrackingNo: fmt.Sprintf("SF-REVIEW-%d", n), ActualCents: 610, Receiver: "林**", Phone: "138****" + suffix, Time: "2026-11-30 16:40:00", PickupTime: "2026-12-01 11:20:00", Status: "pending"}
	}
	nov, _ := order("2026-11-30", "1234")
	dec, decVersion := order("2026-12-01", "1234")
	unique, _ := order("2026-11-29", "5678")
	b, err := repo.ImportShippingReturn(ctx, "tester", "nov.xlsx", "nov-preview", cfg, []d.Row{row(2, "1234"), row(3, "5678")})
	if err != nil || len(b.Rows) != 2 {
		t.Fatalf("preview %+v %v", b, err)
	}
	if b.Updated != 0 || b.Pending != 2 || len(b.OrderIDs) != 0 {
		t.Errorf("preview must not ship or notify, got updated=%d pending=%d notify=%v", b.Updated, b.Pending, b.OrderIDs)
	}
	if matches := b.Rows[0].Candidates; len(matches) != 1 || matches[0].OrderID != nov {
		t.Errorf("expected only November order %d despite Dec 1 pickup, got %d matches", nov, len(matches))
	}
	if _, err := repo.SelectShippingReturn(ctx, "tester", dec, b.Rows[0].ID, decVersion); err == nil {
		t.Errorf("direct selection accepted a December order for a November waybill")
	}
	var shipped int
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT count(*) FROM %s.order_shipping_trackings WHERE order_id IN ($1,$2,$3)", schema), nov, dec, unique).Scan(&shipped); err != nil || shipped != 0 {
		t.Fatalf("preview or invalid confirmation wrote %d tracking records, %v", shipped, err)
	}
	if options, err := repo.ShippingReturnCandidates(ctx, dec); err != nil || len(options) != 0 {
		t.Fatalf("the individual order picker must exclude the December order: %+v %v", options, err)
	}
	current, err := repo.RematchShippingReturn(ctx, "tester", b.ID, nil)
	if err != nil || current.Pending != 2 || len(current.MatchedOrderIDs()) != 2 || len(current.Rows[0].Candidates) != 1 || current.Rows[0].Candidates[0].OrderID != nov {
		t.Fatalf("rematch changed the date scope: %+v %v", current, err)
	}
	choice := func(r d.Row) app.ShippingReturnChoice {
		t.Helper()
		if len(r.Candidates) != 1 {
			t.Fatalf("expected one candidate, got %+v", r)
		}
		c := r.Candidates[0]
		return app.ShippingReturnChoice{RowID: r.ID, OrderID: c.OrderID, Version: c.Version, TrackingNo: r.TrackingNo, ActualCents: r.ActualCents}
	}
	for _, v := range current.Rows {
		if !v.BulkEligible || !v.Candidates[0].CanSelect {
			t.Fatalf("ready order blocked after date filtering: %+v", v)
		}
	}
	c := current.Rows[0].Candidates[0]
	if c.OrderReceiver != "林晓安" || c.OrderPhone != "13800001234" || c.Receiver != "林**" || c.Phone != "138****1234" {
		t.Fatalf("order and waybill contact details mixed: %+v", c)
	}
	reject := func(batchID int64, v app.ShippingReturnChoice) {
		t.Helper()
		if result, err := repo.ConfirmShippingReturn(ctx, "tester", batchID, v); err == nil || result.Updated != 0 || len(result.OrderIDs) != 0 {
			t.Fatalf("invalid confirmation accepted: %+v %+v %v", v, result, err)
		}
	}
	original := choice(current.Rows[0])
	reject(b.ID+99, original)
	changed := original
	changed.ActualCents++
	reject(b.ID, changed)
	changed = original
	changed.TrackingNo = "SF-DIFFERENT"
	reject(b.ID, changed)
	changed = original
	changed.OrderID, changed.Version = dec, decVersion
	reject(b.ID, changed)

	// Prior months and missing dates stay available for explicit manual review only.
	october, _ := order("2026-10-31", "6123")
	order("2026-11-29", "6789")
	missing := row(5, "6789")
	missing.Time, missing.PickupTime = "", ""
	other, err := repo.ImportShippingReturn(ctx, "tester", "older.xlsx", "old-orders", cfg, []d.Row{row(4, "6123"), missing})
	if err != nil || other.Pending != 2 || other.Updated != 0 {
		t.Fatalf("manual review %+v %v", other, err)
	}
	for _, v := range other.Rows {
		if v.BulkEligible || v.BulkReason == "" || len(v.Candidates) != 1 || !v.Candidates[0].CanSelect {
			t.Fatalf("expected manual review %+v", v)
		}
		reject(other.ID, choice(v))
	}
	manual := choice(other.Rows[0])
	if result, err := repo.SelectShippingReturn(ctx, "tester", october, manual.RowID, manual.Version); err != nil || result.Updated != 1 {
		t.Fatalf("explicit prior-month confirmation: %+v %v", result, err)
	}

	// A fresh competing waybill in another batch must invalidate an earlier preview.
	later, err := repo.ImportShippingReturn(ctx, "tester", "later.xlsx", "new-candidate", cfg, []d.Row{row(6, "1234")})
	if err != nil || later.Pending != 1 || later.Rows[0].BulkEligible {
		t.Fatalf("new batch only looked at its own candidates: %+v %v", later, err)
	}
	reject(b.ID, original)
	refreshed, err := repo.ShippingReturnBatch(ctx, b.ID)
	if err != nil || refreshed.Rows[0].BulkEligible || refreshed.Rows[0].BulkReason == "" || !refreshed.Rows[1].BulkEligible {
		t.Fatalf("old batch no longer reports real conflicts: %+v %v", refreshed, err)
	}
	// Even without a second waybill a new, earlier matching order makes the match ambiguous.
	order("2026-10-18", "5678")
	reject(b.ID, choice(current.Rows[1]))
	refreshed, err = repo.ShippingReturnBatch(ctx, b.ID)
	if err != nil || len(refreshed.Rows[1].Candidates) != 2 || refreshed.Rows[1].BulkEligible {
		t.Fatalf("prior month ambiguity not retained: %+v %v", refreshed, err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT count(*) FROM %s.order_shipping_trackings WHERE order_id IN ($1,$2,$3)", schema), nov, dec, unique).Scan(&shipped); err != nil || shipped != 0 {
		t.Fatalf("invalid or stale review left %d tracking records, %v", shipped, err)
	}
}

func TestShippingReturnBatchConfirmationIndependentAndIdempotentHTTP(t *testing.T) {
	f := newFulfillmentEditFixture(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, fmt.Sprintf(`
INSERT INTO %[1]s.stock_batches(batch_code,item_type,item_id,item_name,spec_g,bom_spec_id,bom_variant_id,owner_customer_id,qty_units,remaining_units,quality_status)
VALUES('REVIEW-LOT','finished_product',910,'核对实物',0,7031,7032,501,4,4,'passed');
UPDATE %[1]s.finished_inventory SET onhand_units=4 WHERE product_id=910 AND bom_spec_id=7031 AND warehouse='DEV-E2E-A1';
INSERT INTO %[1]s.stock_ledger_entries(item_type,item_id,item_name,owner_customer_id,spec_g,bom_spec_id,bom_variant_id,warehouse,source_doc_type,source_doc_id,source_batch_code,qty_change_units,qty_after_units)
VALUES('finished_product',910,'核对实物',501,0,7031,7032,'DEV-E2E-A1','production_run',703,'REVIEW-LOT',4,4);`, f.schema)); err != nil {
		t.Fatal(err)
	}
	v, err := f.svc.FulfillmentOrderEdit(ctx, f.request.OrderID)
	if err != nil {
		t.Fatal(err)
	}
	edit := editCommand(v)
	edit.ReplacePendingWithStock = true
	f.save(t, edit)
	if _, err = f.pool.Exec(ctx, fmt.Sprintf(`UPDATE %s.orders SET order_date='2026-11-18' WHERE id=$1`, f.schema), f.request.OrderID); err != nil {
		t.Fatal(err)
	}
	var changedID int64
	if err = f.pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %[1]s.orders(order_no,order_date,customer_id,receiver_name,receiver_phone,process_status_id,logistics_company_id)
    VALUES ('CHANGED','2026-11-18',501,'张三','13910002000',(SELECT id FROM %[1]s.order_process_statuses WHERE name='无需生产' LIMIT 1),1) RETURNING id`, f.schema)).Scan(&changedID); err != nil {
		t.Fatal(err)
	}
	repo := sp.NewRepository(f.pool, f.schema)
	cfg := d.DefaultTemplate()
	cfg.CarrierID = 1
	b, err := repo.ImportShippingReturn(ctx, "tester", "nov.xlsx", "independent", cfg, []d.Row{
		{RowNo: 2, TrackingNo: "SF-CHANGED", Receiver: "张*", Phone: "139****2000", ActualCents: 1200, Time: "2026-11-18 11:22:33", Status: "pending"},
		{RowNo: 3, TrackingNo: "SF-REVIEW", Receiver: "测*", Phone: "138****0000", ActualCents: 610, Time: "2026-11-18 11:22:33", Status: "pending"},
	})
	if err != nil || b.Updated != 0 || b.Pending != 2 || !b.Rows[0].BulkEligible || !b.Rows[1].BulkEligible {
		t.Fatalf("both orders should be ready but not shipped: %+v %v", b, err)
	}
	check := func(want int64) {
		t.Helper()
		var applied, audit, tracks, deducted, balance, costs int64
		err := f.pool.QueryRow(ctx, fmt.Sprintf(`SELECT
(SELECT count(*) FROM %[1]s.shipping_return_rows WHERE batch_id=$1 AND status='applied'),
(SELECT count(*) FROM %[1]s.audit_logs WHERE entity_type='order' AND field='shipping_return' AND entity_id IN ($2,$3)),
(SELECT count(*) FROM %[1]s.order_shipping_trackings WHERE order_id IN ($2,$3)),
(SELECT coalesce(sum(deducted_units),0) FROM %[1]s.order_stock_deductions WHERE order_id IN ($2,$3)),
(SELECT remaining_units FROM %[1]s.stock_batches WHERE batch_code='REVIEW-LOT'),
(SELECT coalesce(sum(actual_cents),0) FROM %[1]s.freight_actual_shipments WHERE order_id IN ($2,$3))`, f.schema), b.ID, f.request.OrderID, changedID).Scan(&applied, &audit, &tracks, &deducted, &balance, &costs)
		if err != nil || applied != want || audit != want || tracks != want || deducted != 4*want || balance != 4-4*want || costs != 610*want {
			t.Fatalf("want %d shipments, got applied=%d audit=%d tracks=%d deducted=%d balance=%d costs=%d %v", want, applied, audit, tracks, deducted, balance, costs, err)
		}
	}
	check(0)
	items := []app.ShippingReturnChoice{}
	for _, r := range b.Rows {
		c := r.Candidates[0]
		items = append(items, app.ShippingReturnChoice{RowID: r.ID, OrderID: c.OrderID, Version: c.Version, TrackingNo: r.TrackingNo, ActualCents: r.ActualCents})
	}
	// A stale order must not block the next one, even when the masked phone still matches.
	if _, err = f.pool.Exec(ctx, fmt.Sprintf(`UPDATE %s.orders SET receiver_phone='13999992000' WHERE id=$1`, f.schema), changedID); err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("employee_id", int64(703))
			c.Set("actor", "employee:703")
			return next(c)
		}
	})
	saleshttp.RegisterRoutes(e, saleshttp.Dependencies{Sales: app.NewService(repo), Authz: fulfillmentEditTestAuthz{}})
	body, err := json.Marshal(map[string]any{"items": items})
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 2; n++ {
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/orders/shipping-return-batches/%d/confirm", b.ID), bytes.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		res := httptest.NewRecorder()
		e.ServeHTTP(res, req)
		var report struct {
			Results []app.ShippingReturnOutcome `json:"results"`
		}
		if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &report) != nil || len(report.Results) != 2 {
			t.Fatalf("confirm HTTP %d %s", res.Code, res.Body)
		}
		failed, ok := report.Results[0], report.Results[1]
		if failed.Success || failed.Error == "" || failed.OrderID != changedID || failed.RowID != items[0].RowID || !ok.Success || ok.OrderID != f.request.OrderID || ok.RowID != items[1].RowID {
			t.Fatalf("attempt %d returned wrong outcomes: %+v", n, report.Results)
		}
		check(1)
	}
	after, err := repo.ShippingReturnBatch(ctx, b.ID)
	if err != nil || after.Updated != 1 || after.Pending != 1 || after.Rows[0].Status != "pending" || after.Rows[1].Status != "applied" || after.Rows[1].OrderReceiver != "测试" || after.Rows[1].OrderPhone != "13800000000" || after.Rows[1].Phone != "138****0000" {
		t.Fatalf("review must retain each order and shipment separately: %+v %v", after, err)
	}
}
