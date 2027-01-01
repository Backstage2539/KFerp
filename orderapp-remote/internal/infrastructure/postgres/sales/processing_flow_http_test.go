package sales_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"

	sales "orderapp/internal/application/sales"
	salespg "orderapp/internal/infrastructure/postgres/sales"
	salesapi "orderapp/internal/interfaces/http/sales"
)

// The 227 g final product (110) and its own roast (111) share an item, not
// just a request number. A second finished spec (112) shares that number.
func TestLegacyProcessingFlowHTTP(t *testing.T) {
	e, pool, s, exec := unbilledProcessingHTTPFixture(t)
	salesapi.RegisterRoutes(e, salesapi.Dependencies{Sales: sales.NewService(salespg.NewRepository(pool, s))})
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error { c.Set("actor", "flow-finance"); return next(c) }
	})
	// Unlike the special roast-batch route, ordinary older requests have no
	// roast_request_id. No matching charge for 110 must not prevent repricing.
	exec(`ALTER TABLE %[1]s.work_orders ADD COLUMN output_type text DEFAULT 'product';
 UPDATE %[1]s.work_orders SET output_type='material' WHERE id=111;
 UPDATE %[1]s.work_orders SET sales_spec_snapshot_json=sales_spec_snapshot_json-'roast_request_id'-'roast_input_g' WHERE id in (110,111);
 UPDATE %[1]s.outsource_template_versions SET version_no=2 WHERE id=(SELECT (pricing_quote->>'template_version_id')::bigint FROM %[1]s.processing_job_requests WHERE id=52);
 UPDATE %[1]s.processing_job_requests p SET pricing_quote=p.pricing_quote || jsonb_build_object(
 'template_id',v.template_id,'version_no',2,'total_amount',156.2,
 'items','[{"line_no":1,"operation_ids":[40,20],"inventory_unit":"袋","grams_per_unit":230},{"line_no":2,"operation_ids":[40,20],"inventory_unit":"罐"}]'::jsonb,
 'lines',jsonb_build_array(jsonb_build_object('line_no',1,'operation_id',40,'rule_id',r.id,'fee_type','roasting','basis','actual_input_kg','base_quantity',14.2,'unit_price',11,'amount',156.2)))
 FROM %[1]s.outsource_template_versions v JOIN %[1]s.outsource_template_rules r ON r.version_id=v.id
 WHERE p.id=52 AND v.id=(p.pricing_quote->>'template_version_id')::bigint;
 WITH published AS (
 INSERT INTO %[1]s.outsource_template_versions(template_id,version_no,status,created_by,published_at)
 SELECT (pricing_quote->>'template_id')::bigint,16,'published','财务',now() FROM %[1]s.processing_job_requests WHERE id=52 RETURNING id)
 INSERT INTO %[1]s.outsource_template_rules(version_id,fee_type,name,basis,unit_price,sort_order,pricing_json)
 SELECT id,'roasting','烘焙费','actual_input_kg',15,1,'{"dynamic_processing":true,"operation_id":40,"operation_name":"烘焙","billing_unit":"kg","tiers":[{"min_quantity":0,"unit_price":15},{"min_quantity":12,"unit_price":11}]}'::jsonb FROM published
 UNION ALL SELECT id,'packaging','包装费','actual_units',0.5,2,'{"dynamic_processing":true,"operation_id":20,"operation_name":"包装","billing_unit":"袋","product_id":90,"bom_spec_id":81}'::jsonb FROM published
 UNION ALL SELECT id,'packaging','其他规格','actual_units',2,3,'{"dynamic_processing":true,"operation_id":20,"operation_name":"包装","billing_unit":"罐","product_id":90,"bom_spec_id":83}'::jsonb FROM published;`)
	ctx := context.Background()
	quote := func() string {
		t.Helper()
		var q string
		if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT pricing_quote::text FROM %s.processing_job_requests WHERE id=52", s)).Scan(&q); err != nil {
			t.Fatal(err)
		}
		return q
	}
	original := quote()
	type response struct {
		Preview sales.ProcessingBillingPreview
		Result  sales.ProcessingBillingConfirmation
		Rows    []struct {
			No    string `json:"source_no"`
			Total int64  `json:"processing_total_cents"`
			Items []struct {
				ID     int64 `json:"source_id"`
				Detail struct {
					Flow    int64 `json:"flow_work_order_id"`
					Version int   `json:"version_no"`
				} `json:"processing"`
			} `json:"processing_items"`
			Outputs []struct {
				ID        int64   `json:"work_order_id"`
				Flow      int64   `json:"flow_work_order_id"`
				Free      bool    `json:"uncharged"`
				Qty       float64 `json:"quantity"`
				Version   int     `json:"version_no"`
				VersionID int64   `json:"template_version_id"`
			} `json:"processing_outputs"`
		}
	}
	type body = map[string]any
	call := func(endpoint string, payload body, status int) response {
		t.Helper()
		data, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		method := http.MethodPost
		if payload == nil {
			method = http.MethodGet
		}
		req := httptest.NewRequest(method, "/api/finance/customer-processing-billing/"+endpoint, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		e.ServeHTTP(w, req)
		var out response
		if w.Code != status || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatalf("%s %s got %d, want %d: %s", endpoint, data, w.Code, status, w.Body)
		}
		return out
	}
	ledger := func(total int64, version int, free bool) {
		t.Helper()
		page := call("unbilled/19?group_orders=1", nil, 200)
		for _, g := range page.Rows {
			if g.No != "PJ-2" {
				continue
			}
			if total == 0 || g.Total != total || len(g.Outputs) != 2 {
				t.Fatalf("unexpected pending group: %+v", g)
			}
			pack, other := g.Outputs[0], g.Outputs[1]
			if pack.ID != 110 || pack.Flow != 110 || pack.Qty != 50 || pack.Free != free ||
				pack.VersionID <= 0 || (free && pack.Version != 2) || (!free && pack.Version != version) ||
				other.ID != 112 || other.Flow != 0 || !other.Free {
				t.Fatalf("unexpected final product links or amounts: %+v", g)
			}
			ids := map[int64]bool{}
			for _, line := range g.Items {
				if line.Detail.Flow != 110 || line.Detail.Version != version {
					t.Fatalf("wrong fee association %+v", line)
				}
				ids[line.ID] = true
			}
			if !ids[111] || ids[110] == free || len(ids) != len(g.Items) || len(ids) > 2 {
				t.Fatalf("wrong billed works %+v", g)
			}
			return
		}
		if total != 0 {
			t.Fatalf("missing legacy request: %+v", page.Rows)
		}
	}
	edit := func(mode string) body {
		return body{"customer_id": 19, "work_order_id": 110, "work_order_ids": []int{110, 111}, "mode": mode}
	}
	line := func(work int, rule int64, cents int) body {
		return body{"work_order_id": work, "rule_id": rule, "amount_cents": cents}
	}
	// A second possible final work order is still running. Reject before
	// testing the unambiguous case, even if the caller omits it.
	call("reprice/preview", edit("latest"), 400)
	exec("DELETE FROM %[1]s.work_orders WHERE id=114")
	ledger(15620, 2, true)
	for _, bad := range []body{
		{"customer_id": 20}, {"work_order_id": 111}, {"work_order_ids": []int{110, 112}},
		{"work_order_ids": []int{110, 111, 112}}, {"work_order_ids": []int{110, 111, 113}},
		{"work_order_ids": []int{110, 111, 111}}, {"work_order_ids": []int{110, 100}},
	} {
		req := edit("latest")
		for k, v := range bad {
			req[k] = v
		}
		call("reprice/preview", req, 400)
	}
	current := call("reprice/preview", edit("manual"), 200).Preview
	if len(current.WorkOrders) != 2 || current.TemplateVersionNo != 2 || current.TotalAmount != 156.2 || len(current.Lines) != 1 || current.Lines[0].WorkOrderID != 111 || current.PreviewHash == "" {
		t.Fatalf("free final product hid the original upstream fee: %+v", current)
	}
	req := edit("latest")
	latest := call("reprice/preview", req, 200).Preview
	if len(latest.WorkOrders) != 2 || latest.TemplateVersionNo != 16 || latest.TotalAmount != 181.2 || len(latest.Lines) != 2 || latest.PreviewHash == "" {
		t.Fatalf("expected 156.20 + 25.00, got %+v", latest)
	}
	charges := map[int64]sales.ProcessingBillingLine{}
	for _, l := range latest.Lines {
		charges[l.WorkOrderID] = l
	}
	pack, roast := charges[110], charges[111]
	if pack.OperationID != 20 || pack.BaseQuantity != 50 || pack.UnitPrice != 0.5 || pack.Amount != 25 || roast.OperationID != 40 || roast.BaseQuantity != 14.2 || roast.UnitPrice != 11 || roast.Amount != 156.2 {
		t.Fatalf("wrong charge allocation %+v", charges)
	}
	proposed := edit("latest")
	proposed["lines"] = []body{line(110, pack.RuleID, 2300)}
	if adjusted := call("reprice/preview", proposed, 200).Preview; adjusted.TotalAmount != 179.2 {
		t.Fatalf("cannot adjust new packaging in preview: %+v", adjusted)
	}
	req["reason"] = "采用最新袋装价"
	req["preview_hash"] = latest.PreviewHash
	// Even a real rule cannot be moved to another work order. No partial
	// update or audit entry may survive an invalid save.
	req["lines"] = []body{line(110, pack.RuleID, 2300), line(111, pack.RuleID, 15000)}
	call("reprice", req, 400)
	delete(req, "lines")
	ledger(15620, 2, true)
	var writes int
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT (SELECT COUNT(*) FROM %[1]s.processing_billing_overrides)+(SELECT COUNT(*) FROM %[1]s.audit_logs WHERE action='reprice')`, s)).Scan(&writes); err != nil || writes != 0 {
		t.Fatalf("preview or failed save wrote %d rows: %v", writes, err)
	}
	// Simulate an earlier release that could update only the roast. The
	// old preview must now fail even though the roasting amount is equal.
	single := body{"customer_id": 19, "work_order_id": 111, "mode": "latest", "reason": "单独更新烘焙"}
	single["preview_hash"] = call("reprice/preview", single, 200).Preview.PreviewHash
	call("reprice", single, 200)
	ledger(15620, 16, true)
	call("reprice", req, 400)
	refreshed := call("reprice/preview", edit("latest"), 200).Preview
	if refreshed.PreviewHash == latest.PreviewHash || refreshed.TotalAmount != 181.2 {
		t.Fatalf("mixed versions did not reconcile: %+v", refreshed)
	}
	req["preview_hash"] = refreshed.PreviewHash
	if saved := call("reprice", req, 200).Preview; !saved.Updated || saved.TotalAmount != 181.2 {
		t.Fatalf("saved %+v", saved)
	}
	call("reprice", req, 400)
	ledger(18120, 16, false)

	bill := body{"customer_id": 19, "work_order_ids": []int{110, 111}, "template_version_id": latest.TemplateVersionID}
	stale := call("preview", bill, 200).Preview
	if stale.TotalAmount != 181.2 || stale.PreviewHash == "" {
		t.Fatalf("latest bill: %+v", stale)
	}
	manual := edit("manual")
	base := call("reprice/preview", manual, 200).Preview
	manual["lines"] = []body{line(110, pack.RuleID, 2345), line(111, roast.RuleID, 14800)}
	manual["preview_hash"] = base.PreviewHash
	manual["reason"] = "核对两道工序优惠"
	if saved := call("reprice", manual, 200).Preview; !saved.Updated || saved.TotalAmount != 171.45 {
		t.Fatalf("manual %+v", saved)
	}
	ledger(17145, 16, false)
	bill["preview_hash"] = stale.PreviewHash
	call("confirm", bill, 400)
	final := call("preview", bill, 200).Preview
	if final.TotalAmount != 171.45 || len(final.Lines) != 2 || !final.Lines[0].Manual || !final.Lines[1].Manual {
		t.Fatalf("lost override before confirmation: %+v", final)
	}
	bill["preview_hash"] = final.PreviewHash
	issued := call("confirm", bill, 200).Result
	retry := call("confirm", bill, 200).Result
	if issued.TotalAmount != 171.45 || issued.Reused || !retry.Reused || issued.BillingRunID != retry.BillingRunID {
		t.Fatalf("invalid confirmation or retry: %+v %+v", issued, retry)
	}
	call("reprice/preview", edit("latest"), 400)
	call("reprice", manual, 400)
	ledger(0, 0, false)
	var fees, edits int
	var total float64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*),sum(amount)::float8,
 (SELECT count(*) FROM %[1]s.audit_logs WHERE action='reprice' AND actor='flow-finance'
    AND meta->'flow_work_order_ids'='[110,111]'::jsonb
    AND (entity_id,old_value,new_value,meta->>'reason') IN (
      (110,'0.00','25.00','采用最新袋装价'),(111,'156.20','156.20','采用最新袋装价'),
      (110,'25.00','23.45','核对两道工序优惠'),(111,'156.20','148.00','核对两道工序优惠')))
 FROM %[1]s.customer_fee_items`, s)).Scan(&fees, &total, &edits); err != nil || fees != 2 || total != 171.45 || edits != 4 || quote() != original {
		t.Fatalf("fee rows=%d sum=%v price audits=%d err=%v; original quote must be preserved", fees, total, edits, err)
	}
}
