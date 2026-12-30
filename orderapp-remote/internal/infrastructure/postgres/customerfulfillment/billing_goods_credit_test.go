package customerfulfillment

import (
	"context"
	"fmt"
	"testing"

	app "orderapp/internal/application/customerfulfillment"
	domain "orderapp/internal/domain/orderresolution"
	resolution "orderapp/internal/infrastructure/postgres/orderresolution"
)

// A mis-entered delivery must be corrected with an audited credit. Inventory
// shipments are not purchases. Neither is reason to edit an issued snapshot.
func TestStockShipBillGoodsOnlyCredit(t *testing.T) {
	ctx := context.Background()
	pool, s := newMiniDirectShipTestDB(t)
	seedMiniDirectShipStock(t, pool, s)
	_, err := pool.Exec(ctx, fmt.Sprintf(`
 INSERT INTO %[1]s.customer_service_capabilities(customer_id,capability_code,enabled)VALUES(501,'settlement',true) ON CONFLICT(customer_id,capability_code) DO UPDATE SET enabled=true;
 INSERT INTO %[1]s.orders(id,order_no,customer_id,order_date,portal_service_code,fulfillment_mode,delivery_mode,delivery_warehouse_code,total_amount,shipping_amount,grand_total) VALUES
 (78001,'TEST-DELIVERY',501,'2026-12-27','product_order','','ship','',1032,27.10,1059.10),
 (78002,'TEST-RETAINED',501,'2026-11-29','product_order','','customer_stock','DEV-E2E-A1',1128,0,1128),
 (78003,'TEST-STOCK',501,'2026-12-03','direct_ship','stock','ship','',1032,0,1032),
 (78004,'TEST-ON-DEMAND',501,'2026-12-04','direct_ship','on_demand','ship','',31,0,31);
 INSERT INTO %[1]s.order_items(id,order_id,line_no,product_id,item_name,spec,qty,unit,unit_price,line_total)VALUES
 (78001,78001,1,911,'测试甲','454g',24,'袋',43,1032),
 (78002,78002,1,911,'测试乙','454g',24,'袋',47,1128);
 INSERT INTO %[1]s.customer_fee_items(id,customer_id,source_type,source_id,fee_type,amount,occurred_at,status)VALUES(78005,501,'order',78003,'direct_ship_service',76.1,'2026-12-03','unsettled');
 `, s))
	if err != nil {
		t.Fatal(err)
	}
	b := NewRepository(pool, s)
	cmd := app.BillingPreviewCommand{CustomerID: 501, Sources: []app.BillingSource{
		{ChargeType: "order_goods", SourceType: "order", SourceID: 78001},
		{ChargeType: "order_goods", SourceType: "order", SourceID: 78002},
		{ChargeType: "direct_ship_service", SourceType: "customer_fee_item", SourceID: 78005},
	}}
	preview, err := b.PreviewBilling(ctx, cmd)
	if err != nil || preview.TotalAmountCents != 223610 {
		t.Fatalf("preview %d %v", preview.TotalAmountCents, err)
	}
	bill, err := b.IssueBilling(ctx, app.IssueBillingCommand{BillingPreviewCommand: cmd, PreviewVersion: preview.PreviewVersion, IdempotencyKey: "goods-credit-test"})
	if err != nil {
		t.Fatal(err)
	}
	r := resolution.NewRepository(pool, s)
	c, err := r.Context(ctx, 78001)
	if err != nil {
		t.Fatal(err)
	}
	change := domain.Command{Action: "credit", Reason: "entry_error", Scope: "selected", Lines: []domain.Selection{{ItemID: 78001, Quantity: 24}}, Timing: "settle_first", ExternalStatus: "none", PostingMode: "open_period", PostingDate: "2026-12-30", Dispositions: []domain.Disposition{{Kind: "fee", ID: -1, Choice: "keep"}}, Version: c.Version, IdempotencyKey: "test-credit-only"}
	plan, version, err := r.Preview(ctx, 78001, change)
	if err != nil || plan.CreditCents != 103200 || plan.RefundCents != 0 || len(plan.Tasks) != 2 || plan.Lines[0].ClosedDelta != 0 || plan.Lines[0].ReturnDelta != 0 {
		t.Fatalf("plan %+v %v", plan, err)
	}
	change.Version = version
	result, err := r.Submit(ctx, 78001, change, "test")
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range result.Steps {
		if step.Kind != "fee" && step.Kind != "billing" {
			t.Fatal(step.Kind)
		}
		result, err = r.CompleteStep(ctx, 78001, result.ID, step.ID, resolution.StepCommand{Choice: step.Choice, Note: "核对货款，保留运费", Reference: "TEST-DELIVERY", IdempotencyKey: "test-" + step.Kind}, "test")
		if err != nil {
			t.Fatal(err)
		}
	}
	c, err = r.Context(ctx, 78001)
	if err != nil || !result.Applied || c.Paused || c.Status != "open" || c.TotalCents-c.CreditCents != 2710 || c.Lines[0].Closed != 0 || c.Lines[0].Returned != 0 {
		t.Fatalf("order state %+v, %v", c, err)
	}
	updated, err := b.GetIssuedBill(ctx, 501, bill.BatchID)
	if err != nil || updated.AdjustmentCents != 103200 || updated.ReceivedCents != 0 || updated.DueAmountCents != 120410 || updated.TotalAmountCents != 223610 {
		t.Fatalf("issued amounts %+v, %v", updated, err)
	}
	page, err := b.ListUnbilledCharges(ctx, app.BillingQuery{CustomerID: 501, FeeType: "order_goods", Page: 1, Limit: 50})
	if err != nil || len(page.Rows) != 1 || page.Rows[0].SourceID != 78004 {
		t.Fatalf("unbilled goods %+v %v", page.Rows, err)
	}
}
