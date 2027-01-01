package sales

import (
	"context"
	"fmt"
	"slices"
	"testing"

	app "orderapp/internal/application/sales"
)

func TestLegacyProcessingFlowProjection(t *testing.T) {
	fee := []app.ProcessingBillingLine{{Amount: 156.20}}
	original := []UnbilledProcessingItem{
		{RequestID: 1, WorkOrderID: 188, OutputDemandID: 7, TemplateID: 4, VersionID: 8},
		{RequestID: 1, WorkOrderID: 192, TemplateID: 4, VersionID: 9, Lines: fee},
		{RequestID: 1, WorkOrderID: 193, TemplateID: 4, VersionID: 8},
		{RequestID: 1, WorkOrderID: 194, OutputDemandID: 8, TemplateID: 4, VersionID: 8, Lines: fee},
	}
	// Only explicitly linked work belongs to the flow. Unpriced upstream
	// operations participate without creating a fee, even across revisions.
	flows := map[int64][]int64{188: {188, 192, 193}}
	for _, tc := range []struct {
		name   string
		change func([]UnbilledProcessingItem)
		want   int64
	}{
		{"same item", func([]UnbilledProcessingItem) {}, 188},
		{"missing", func(w []UnbilledProcessingItem) { w[2].WorkOrderID++ }, 0},
		{"needs review", func(w []UnbilledProcessingItem) { w[2].NeedsReview = true }, 0},
		{"no locked price", func(w []UnbilledProcessingItem) { w[0].VersionID = 0 }, 0},
		{"other template", func(w []UnbilledProcessingItem) { w[2].TemplateID++ }, 0},
		{"no anchor", func(w []UnbilledProcessingItem) { w[1].Lines = nil }, 0},
		{"different request", func(w []UnbilledProcessingItem) { w[1].RequestID++ }, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			items := append([]UnbilledProcessingItem(nil), original...)
			tc.change(items)
			assignLegacyProcessingFlows(items, flows)
			for i, item := range items {
				want := tc.want
				if i == 3 {
					want = 0
				}
				if item.FlowWorkOrderID != want {
					t.Fatalf("work %d flow %d, want %d", item.WorkOrderID, item.FlowWorkOrderID, want)
				}
			}
		})
	}
}

func TestLegacyProcessingFlowOwnership(t *testing.T) {
	pool, schema, _ := dynamicProcessingBillingFixture(t)
	r := NewRepository(pool, schema)
	ctx := context.Background()
	// A historical demand pointer can refer to the intermediate work order.
	// It must still be a member of this exact frozen item.
	_, err := pool.Exec(ctx, fmt.Sprintf(`
 ALTER TABLE %[1]s.processing_job_requests ADD COLUMN replaced_by_request_id bigint DEFAULT 0, ADD COLUMN status text DEFAULT 'completed';
 ALTER TABLE %[1]s.processing_job_request_items ADD COLUMN linked_work_order_id bigint DEFAULT 100, ADD COLUMN bom_spec_id bigint DEFAULT 91;
 UPDATE %[1]s.processing_job_requests SET pricing_quote='{"template_version_id":8}';
 UPDATE %[1]s.customer_processing_production_demands SET linked_work_order_id=101;
 UPDATE %[1]s.work_orders SET sales_spec_snapshot_json=sales_spec_snapshot_json-'processing_recursive_request_id';`, schema))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, change string }{
		{"all members", ""},
		{"wrong pointer", "UPDATE %s.customer_processing_production_demands SET linked_work_order_id=900"},
		{"wrong spec", "UPDATE %s.processing_job_request_items SET bom_spec_id=92"},
		{"cancelled", "UPDATE %s.processing_job_requests SET status='cancelled'"},
		{"replaced", "UPDATE %s.processing_job_requests SET replaced_by_request_id=12"},
		{"unpriced", "UPDATE %s.processing_job_requests SET pricing_quote='{}'"},
		{"dynamic", "UPDATE %s.processing_job_requests SET pricing_quote=pricing_quote || '{\"dynamic_processing\":true}'"},
		{"recursive", "UPDATE %s.work_orders SET sales_spec_snapshot_json=sales_spec_snapshot_json || '{\"processing_recursive_request_id\":51}' WHERE id=103"},
		{"incomplete", "UPDATE %s.work_orders SET status='running' WHERE id=103"},
		{"no job card", "DELETE FROM %s.job_cards WHERE work_order_id=103"},
		{"another final", "UPDATE %s.work_orders SET processing_request_item_id=61 WHERE id=102"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			if tc.change != "" {
				if _, err = tx.Exec(ctx, fmt.Sprintf(tc.change, schema)); err != nil {
					t.Fatal(err)
				}
			}
			got, err := r.legacyProcessingFlowsTx(ctx, tx, 19, []int64{100, 101})
			if err != nil {
				t.Fatal(err)
			}
			if tc.change == "" {
				if len(got) != 1 || !slices.Equal(got[100], []int64{100, 101, 102, 103}) {
					t.Fatalf("missing or ambiguous memberships: %v", got)
				}
			} else if len(got) > 0 {
				t.Fatalf("unsafe association: %v", got)
			}
		})
	}
}
