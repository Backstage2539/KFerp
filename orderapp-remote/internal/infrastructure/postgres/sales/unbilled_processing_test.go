package sales

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	app "orderapp/internal/application/sales"
)

func TestUnbilledProcessingWork(t *testing.T) {
	ctx := context.Background()
	pool, s, locked := dynamicProcessingBillingFixture(t)
	repo := NewRepository(pool, s)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(query, s), args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`ALTER TABLE %[1]s.processing_job_requests ADD COLUMN request_no text,ADD COLUMN dynamic_parent_id bigint DEFAULT 0,
 ADD COLUMN created_at timestamptz DEFAULT '2026-12-30 12:00+08',ADD COLUMN status text DEFAULT 'completed',ADD COLUMN replaced_by_request_id bigint DEFAULT 0;
 UPDATE %[1]s.processing_job_requests SET request_no='PJ-B1',dynamic_parent_id=50 WHERE id=51;
 INSERT INTO %[1]s.processing_job_requests(id,customer_id,request_no,created_at) VALUES(50,19,'PJ-M','2026-12-28 16:02+00');
 UPDATE %[1]s.customer_processing_production_demands SET request_no='PJ-B1' WHERE request_id=51;`)
	list := func(customer int64, from, to string) ([]UnbilledProcessingItem, error) {
		t.Helper()
		tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		return repo.UnbilledProcessingWork(ctx, tx, customer, from, to)
	}
	// The recursive graph has 4 work orders, only its final receipt is billable.
	got, err := list(19, "2026-12-29", "2026-12-29")
	if err != nil || len(got) != 1 {
		t.Fatalf("want one final receipt, got %+v, %v", got, err)
	}
	item := got[0]
	var total float64
	for _, line := range item.Lines {
		total += line.Amount
	}
	if item.WorkOrderID != 100 || item.WorkOrderNo != "WO100" || item.ProductName != "盒装" || item.BatchNo != "PJ-B1" ||
		item.RequestNo != "PJ-M" || item.Date != "2026-12-29" || item.VersionNo != int64(locked.CurrentVersionNo) ||
		item.NeedsReview || len(item.Lines) != 4 || total != 81.75 {
		t.Fatalf("frozen batch at actual receipt, amount=%v, row=%+v", total, item)
	}
	if got, err = list(19, "2026-12-30", ""); err != nil || len(got) > 0 {
		t.Fatalf("unexpected result for child date: %+v, %v", got, err)
	}
	if got, err = list(20, "", ""); err != nil || len(got) > 0 {
		t.Fatalf("other customer: %+v, %v", got, err)
	}
	confirmed, err := repo.ConfirmProcessingBilling(ctx, app.ConfirmProcessingBillingCommand{CustomerID: 19, TemplateVersionID: locked.CurrentVersionID, WorkOrderIDs: []int64{100}, Actor: "财务"})
	if err != nil || confirmed.TotalAmount != total {
		t.Fatalf("actual bill differs from pending rows: %+v, %v", confirmed, err)
	}
	if got, err = list(19, "", ""); err != nil || len(got) > 0 {
		t.Fatalf("issued work reappeared: %+v, %v", got, err)
	}

	// For non-recursive work an intermediate may be the only priced operation.
	cmd := app.SaveOutsourceTemplateCommand{Name: "分工序", Actor: "财务", Rules: []app.OutsourceTemplateRuleInput{
		{Name: "烘焙费", FeeType: "roasting", Basis: "actual_input_kg", UnitPrice: 20, ProcessingRulePricing: app.ProcessingRulePricing{OperationID: 40, BillingUnit: "kg"}},
	}}
	if err = repo.SaveOutsourceTemplate(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO %[1]s.processing_job_requests(id,customer_id,request_no,pricing_quote)
 SELECT 52,19,'PJ-S',jsonb_build_object('template_version_id',v.id,'items','[{"line_no":1,"operation_ids":[40]}]'::jsonb)
 FROM %[1]s.outsource_template_versions v JOIN %[1]s.outsource_templates t ON t.id=v.template_id WHERE t.name='分工序';
 INSERT INTO %[1]s.processing_job_requests(id,customer_id,request_no) VALUES (53,19,'PJ-OLD');
 INSERT INTO %[1]s.processing_job_request_items VALUES(62,52,1);
 INSERT INTO %[1]s.customer_processing_production_demands(customer_id,request_no,linked_work_order_id,request_id,request_item_id)
 VALUES(19,'PJ-S',110,52,62),(19,'PJ-OLD',114,53,63);
 INSERT INTO %[1]s.work_orders(id,work_order_no,product_id,product_name,status,completed_at,sales_spec_snapshot_json,customer_id,running_item_id) VALUES
 (110,'WO110',90,'包装','completed',now(),'{"processing_request_item_id":62}',19,110),
 (111,'WO111',0,'烘焙','completed',now(),'{"processing_consumer_request_item_id":62}',19,111),
 (112,'WO112',0,'未完成','running',NULL,'{"processing_consumer_request_item_id":62}',19,112),
 (113,'WO113',0,'其他客户','completed',now(),'{"processing_consumer_request_item_id":62}',20,113),
 (114,'WO114',0,'旧单','completed',now(),'{}',0,114),
 (115,'WO115',0,'缺实绩','completed',now(),'{"processing_consumer_request_item_id":62}',19,115);
 INSERT INTO %[1]s.job_cards(work_order_id,operation_id,actual_input_qty,actual_output_qty,actual_minutes,sequence_no,status,metrics_json) VALUES
 (110,20,3,1,10,1,'completed','{"input_unit":"袋","inventory_unit":"盒"}'),
 (111,40,1.5,1.2,15,1,'completed','{"input_unit":"kg","inventory_unit":"kg"}'),
 (115,40,0,1.2,15,1,'completed','{"input_unit":"kg","inventory_unit":"kg"}');`)
	got, err = list(19, "", "")
	if err != nil || len(got) != 3 {
		t.Fatalf("expected one fee and two unavailable, got %+v, %v", got, err)
	}
	for _, w := range got {
		switch w.WorkOrderID {
		case 111:
			if w.NeedsReview || w.RequestNo != "PJ-S" || w.BatchNo != "" || len(w.Lines) != 1 || w.Lines[0].Amount != 30 || w.Lines[0].OperationID != 40 {
				t.Fatalf("roast charge: %+v", w)
			}
		case 114, 115:
			if !w.NeedsReview || len(w.Lines) != 0 {
				t.Fatalf("missing price or operation data must be marked: %+v", w)
			}
		default:
			t.Fatalf("unpriced operation, incomplete or foreign work: %+v", w)
		}
	}
	// A legacy work order with no explicit owner is only readable when all
	// links agree on a single customer, even if it has no locked prices.
	exec(`INSERT INTO %[1]s.processing_job_requests(id,customer_id,request_no) VALUES (54,20,'PJ-OTHER');
 INSERT INTO %[1]s.customer_processing_production_demands(customer_id,request_no,linked_work_order_id,request_id,request_item_id)
 VALUES(20,'PJ-OTHER',114,54,64);`)
	if got, err = list(20, "", ""); err != nil || len(got) != 0 {
		t.Fatalf("legacy work with ambiguous ownership: %+v, %v", got, err)
	}
	if got, err = list(19, "", ""); err != nil || len(got) != 2 {
		t.Fatalf("legacy work with ambiguous ownership: %+v, %v", got, err)
	}
	exec("ALTER TABLE %s.job_cards RENAME COLUMN actual_minutes TO missing_minutes")
	_, err = list(19, "", "")
	var dbErr *pgconn.PgError
	if !errors.As(err, &dbErr) || dbErr.Code != "42703" {
		t.Fatalf("SQL error masked: %v", err)
	}
}
