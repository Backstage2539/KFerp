package customerportal

import (
	"context"
	"fmt"
	"testing"

	app "orderapp/internal/application/customerportal"
	sales "orderapp/internal/application/sales"
	prod "orderapp/internal/infrastructure/postgres/production"
)

func TestProcessingPriceBindingFreezesTierVersionForQuantityChange(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerPortalTestDB(t)
	f := seedPortalProcessingBOMSpecFixture(t, ctx, pool, schema)
	repo := NewRepository(pool, schema)
	raw := fmt.Sprintf(`CREATE TABLE %[1]s.outsource_templates(id BIGINT PRIMARY KEY,name TEXT,active BOOL);
 CREATE TABLE %[1]s.outsource_template_versions(id BIGINT PRIMARY KEY,template_id BIGINT,status TEXT,version_no INTEGER);
 CREATE TABLE %[1]s.outsource_template_rules(id BIGINT PRIMARY KEY,version_id BIGINT,name TEXT,fee_type TEXT,basis TEXT,unit_price NUMERIC,sort_order INT,pricing_json JSONB);
 INSERT INTO %[1]s.outsource_templates VALUES(1,'客户挂耳加工',true);
 INSERT INTO %[1]s.outsource_template_versions VALUES(20,1,'published',1);
 INSERT INTO %[1]s.outsource_template_rules VALUES(100,20,'挂耳','processing','actual_units',1,1,'{"operation_id":13,"billing_unit":"袋","tiers":[{"min_quantity":0,"unit_price":1},{"min_quantity":10,"unit_price":0.8}]}');`, schema)
	if _, err := pool.Exec(ctx, raw); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err := repo.bindProcessingPriceTemplateTx(ctx, tx, f.CustomerID, 1, "财务"); err != nil {
		t.Fatal(err)
	}
	var requestID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s.processing_job_requests(customer_id,request_no) VALUES($1,'TEST-LOCK-PRICE') RETURNING id", schema), f.CustomerID).Scan(&requestID); err != nil {
		t.Fatal(err)
	}
	preview := func(qty float64, edit bool) preparedProcessingRequest {
		t.Helper()
		cmd := app.CreateProcessingRequestCommand{CustomerID: f.CustomerID}
		if edit {
			cmd.PricingRequestID = requestID
		}
		opts := []sales.OrderOperationOption{{StepID: 48, OperationID: 13, OperationName: "挂耳"}, {StepID: 49, OperationID: 14, OperationName: "研磨"}}
		item := app.ProcessingRequestItem{LineNo: 1, ProductID: f.ProductID, ProductName: "挂耳", InventoryUnit: "袋", Qty: qty, OperationStepIDs: []int64{48}, Operations: opts}
		prepared := preparedProcessingRequest{Preview: app.ProcessingRequestPreview{Items: []app.ProcessingRequestItem{item}}, Resolved: []prod.CustomerProcessingResolvedItem{{LineNo: 1, Qty: qty}}}
		out, err := repo.pricePreparedProcessingRequestTx(ctx, tx, cmd, prepared)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	original := preview(8, false)
	if q := original.Preview.PricingQuote; q == nil || q.TotalAmount != 8 || q.TemplateVersionID != 20 {
		t.Fatalf("original=%+v", q)
	}
	if err := repo.refreshProcessingRequestQuoteTx(ctx, tx, f.CustomerID, requestID, original); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf("INSERT INTO %[1]s.outsource_template_versions VALUES(21,1,'published',2);INSERT INTO %[1]s.outsource_template_rules SELECT 101,21,name,fee_type,basis,3,sort_order,pricing_json-'tiers' FROM %[1]s.outsource_template_rules WHERE id=100", schema)); err != nil {
		t.Fatal(err)
	}
	edited := preview(12, true)
	if q := edited.Preview.PricingQuote; q == nil || q.TotalAmount != 9.6 || q.TemplateVersionID != 20 || q.Lines[0].TierMinQuantity != 10 {
		t.Fatalf("edited=%+v", q)
	}
	if q := preview(12, false).Preview.PricingQuote; q == nil || q.TotalAmount != 36 || q.TemplateVersionID != 21 {
		t.Fatalf("new=%+v", q)
	}
	if err := repo.bindProcessingPriceTemplateTx(ctx, tx, f.CustomerID, 0, "财务"); err != nil {
		t.Fatal(err)
	}
	if q := preview(13, true).Preview.PricingQuote; q == nil || q.TemplateVersionID != 20 {
		t.Fatalf("unbound edit=%+v", q)
	}
	if q := preview(13, false).Preview.PricingQuote; q != nil {
		t.Fatalf("unbound new=%+v", q)
	}
}
