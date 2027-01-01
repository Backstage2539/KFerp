package sales_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"

	app "orderapp/internal/application/customerfulfillment"
	sales "orderapp/internal/application/sales"
	pg "orderapp/internal/infrastructure/postgres/customerfulfillment"
	salespg "orderapp/internal/infrastructure/postgres/sales"
	api "orderapp/internal/interfaces/http/customerfulfillment"
)

func unbilledProcessingHTTPFixture(t *testing.T) (*echo.Echo, *pgxpool.Pool, string, func(string)) {
	t.Helper()
	pool, s, _ := salespg.ProcessingBillingFixtureForHTTP(t)
	ctx := context.Background()
	repo := salespg.NewRepository(pool, s)
	cmd := sales.SaveOutsourceTemplateCommand{Name: "只收烘焙费", Actor: "财务", Rules: []sales.OutsourceTemplateRuleInput{
		{Name: "烘焙费", FeeType: "roasting", Basis: "actual_input_kg", UnitPrice: 11, ProcessingRulePricing: sales.ProcessingRulePricing{OperationID: 40, BillingUnit: "kg"}},
	}}
	if err := repo.SaveOutsourceTemplate(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	exec := func(query string) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(query, s)); err != nil {
			t.Fatal(err)
		}
	}
	exec(`ALTER TABLE %[1]s.processing_job_requests ADD COLUMN request_no text DEFAULT 'PJ-1', ADD COLUMN status text DEFAULT 'completed', ADD COLUMN created_at timestamptz DEFAULT now(), ADD COLUMN replaced_by_request_id bigint DEFAULT 0, ADD COLUMN dynamic_parent_id bigint DEFAULT 0;
 ALTER TABLE %[1]s.customer_processing_production_demands ADD COLUMN spec_name text, ADD COLUMN inventory_unit text, ADD COLUMN target_qty int, ADD COLUMN product_id bigint, ADD COLUMN bom_spec_id bigint, ADD COLUMN bom_variant_id bigint;
 UPDATE %[1]s.customer_processing_production_demands SET spec_name='10袋装',inventory_unit='盒',target_qty=10,product_id=90,bom_spec_id=91,bom_variant_id=92 WHERE request_id=51;
 ALTER TABLE %[1]s.job_cards ADD COLUMN operation text;
 INSERT INTO %[1]s.processing_job_requests(id,customer_id,request_no,pricing_quote)
 SELECT 52,19,'PJ-2',jsonb_build_object('template_version_id',v.id,'items','[{"line_no":1,"operation_ids":[40]},{"line_no":2,"operation_ids":[40]}]'::jsonb)
 FROM %[1]s.outsource_template_versions v JOIN %[1]s.outsource_templates t ON t.id=v.template_id WHERE t.name='只收烘焙费';
 INSERT INTO %[1]s.processing_job_request_items VALUES(62,52,1),(63,52,2);
 INSERT INTO %[1]s.customer_processing_production_demands(customer_id,request_no,linked_work_order_id,request_id,request_item_id,spec_name,inventory_unit,target_qty,product_id,bom_spec_id,bom_variant_id)
 VALUES(19,'PJ-2',110,52,62,'227g袋装','袋',55,90,81,82),(19,'PJ-2',112,52,63,'100g罐装','罐',11,90,83,84);
 INSERT INTO %[1]s.work_orders(id,work_order_no,product_id,product_name,status,completed_at,sales_spec_snapshot_json,customer_id,running_item_id,processing_request_item_id,bom_spec_id,bom_variant_id) VALUES
 (110,'WO110',90,'中深烘','completed',now(),'{"processing_request_item_id":62,"roast_request_id":52}',19,110,62,81,82),
 (111,'WO111',0,'半成品','completed',now(),'{"processing_consumer_request_item_id":62,"roast_request_id":52,"roast_input_g":14200}',19,111,0,0,0),
 (112,'WO112',90,'中深烘','completed',now(),'{"processing_request_item_id":63}',19,112,63,83,84),
 (113,'WO113',90,'其他客户','completed',now(),'{"processing_request_item_id":62}',20,113,62,81,82),
 (114,'WO114',90,'未完成','running',null,'{"processing_request_item_id":62}',19,114,62,81,82);
 INSERT INTO %[1]s.job_cards(work_order_id,operation,operation_id,actual_input_qty,actual_output_qty,actual_minutes,sequence_no,status,metrics_json) VALUES
 (110,'包装',20,50,50,10,1,'completed','{"inventory_unit":"袋"}'),
 (111,'烘焙',40,14.2,11.644,15,1,'completed','{"input_unit":"kg","inventory_unit":"kg"}'),
 (112,'磨粉',30,1,1,1,1,'completed','{"inventory_unit":"kg"}'),
 (112,'包装',20,4,4,5,2,'completed','{"inventory_unit":"罐"}'),
 (112,'包装',20,5,5,5,2,'completed','{"inventory_unit":"罐"}');
 INSERT INTO %[1]s.stock_entries VALUES(205,110,'submitted','manufacture',false);
 INSERT INTO %[1]s.stock_entry_items VALUES(205,'finished_product',19,90,81,82,50,0),(205,'finished_product',20,90,81,82,999,0),(205,'finished_product',19,90,81,83,999,0);`)
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error { c.Set("basic_auth_admin", true); return next(c) }
	})
	api.RegisterRoutes(e, api.Dependencies{CustomerFulfillment: app.NewService(pg.NewRepository(pool, s))})
	return e, pool, s, exec
}

func TestUnbilledProcessingOutputsHTTP(t *testing.T) {
	e, _, _, exec := unbilledProcessingHTTPFixture(t)
	type output struct {
		ID        int64   `json:"work_order_id"`
		Work      string  `json:"work_order_no"`
		Product   string  `json:"product_name"`
		Spec      string  `json:"spec_name"`
		Quantity  float64 `json:"quantity"`
		Unit      string  `json:"unit"`
		Operation string  `json:"operation_name"`
		Free      bool    `json:"uncharged"`
	}
	type group struct {
		No      string              `json:"source_no"`
		Items   []app.BillingCharge `json:"processing_items"`
		Outputs []output            `json:"processing_outputs"`
		Total   int64               `json:"processing_total_cents"`
	}
	readPage := func(fee, paging string) []group {
		t.Helper()
		w := httptest.NewRecorder()
		e.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/finance/customer-processing-billing/unbilled/19?group_orders=1&fee_type="+url.QueryEscape(fee)+paging, nil))
		var page struct {
			Rows       []group
			Total      int
			Processing int64 `json:"processing_cents"`
			Selectable int   `json:"selectable_total"`
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &page) != nil || page.Selectable != 0 || (paging == "" && page.Total != len(page.Rows)) {
			t.Fatalf("unbilled %d %s", w.Code, w.Body)
		}
		if fee != "" && page.Processing != 15620 {
			t.Fatalf("roast subtotal %d", page.Processing)
		}
		return page.Rows
	}
	get := func(fee string) []group { return readPage(fee, "") }
	rows := get("processing_work:40:烘焙费")
	if len(rows) != 1 || rows[0].No != "PJ-2" || rows[0].Total != 15620 || len(rows[0].Items) != 1 || rows[0].Items[0].SourceID != 111 {
		t.Fatalf("unexpected fees %+v", rows)
	}
	outputs := rows[0].Outputs
	if len(outputs) != 2 || outputs[0] != (output{110, "WO110", "中深烘", "227g袋装", 50, "袋", "包装", true}) || outputs[1] != (output{112, "WO112", "中深烘", "100g罐装", 9, "罐", "包装", true}) {
		t.Fatalf("missing free packaging or wrong actuals: %+v", outputs)
	}
	all := get("")
	if len(all) != 2 {
		t.Fatalf("unexpected group count %+v", all)
	}
	for _, row := range all {
		if row.No == "PJ-1" && (len(row.Outputs) != 1 || row.Outputs[0].ID != 100 || row.Outputs[0].Spec != "10袋装" || row.Outputs[0].Quantity != 9 || row.Outputs[0].Free || len(row.Items) != 4 || row.Total != 8175) {
			t.Fatalf("charged final receipt %+v", row)
		}
	}
	// A second, unmeasured operation needs review on its own row. Free
	// packaging belongs with the roast even when the two rows are paged apart.
	exec(`INSERT INTO %[1]s.work_orders(id,work_order_no,product_id,product_name,status,completed_at,sales_spec_snapshot_json,customer_id,running_item_id)
 VALUES(115,'WO115',0,'缺实绩','completed',now(),'{"processing_consumer_request_item_id":62}',19,115);
 INSERT INTO %[1]s.job_cards(work_order_id,operation,operation_id,actual_input_qty,actual_output_qty,actual_minutes,sequence_no,status,metrics_json)
 VALUES(115,'烘焙',40,0,1,15,1,'completed','{"input_unit":"kg","inventory_unit":"kg"}');
 UPDATE %[1]s.customer_processing_production_demands SET spec_name='' WHERE linked_work_order_id=112;
 UPDATE %[1]s.work_orders SET sales_spec_snapshot_json=sales_spec_snapshot_json||'{"spec_label":"100g罐装"}' WHERE id=112;`)
	var seen int
	for i := 1; i <= 3; i++ {
		for _, row := range readPage("", fmt.Sprintf("&page=%d&limit=1", i)) {
			if row.No == "PJ-2" {
				seen += len(row.Outputs)
				if row.Total == 0 && len(row.Outputs) > 0 {
					t.Error("duplicated free packaging on review page")
				}
				if len(row.Outputs) == 2 && row.Outputs[1].Spec != "100g罐装" {
					t.Error("lost work order spec")
				}
			}
		}
	}
	if seen != 2 {
		t.Errorf("free outputs across pages: %d", seen)
	}
	// An explicit correction to zero must not resurrect the original card.
	exec(`INSERT INTO %[1]s.stock_entries VALUES(206,110,'submitted','manufacture',false);
 INSERT INTO %[1]s.stock_entry_items VALUES(206,'finished_product',19,90,81,82,-50,0);`)
	if corrected := get("processing_work:40:烘焙费"); len(corrected) != 1 || len(corrected[0].Outputs) != 2 || corrected[0].Outputs[0].Quantity != 0 {
		t.Fatalf("corrected receipt %+v", corrected)
	}
	exec("UPDATE %[1]s.processing_job_requests SET status='cancelled' WHERE id=52")
	if remaining := get(""); len(remaining) != 1 || remaining[0].No != "PJ-1" || len(remaining[0].Outputs) != 1 {
		t.Fatalf("cancelled outputs: %+v", remaining)
	}
}
