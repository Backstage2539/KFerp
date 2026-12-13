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

func TestCustomerOwnedInputsDoNotShowFactoryCostPending(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerPortalTestDB(t)
	f := seedPortalProcessingBOMSpecFixture(t, ctx, pool, schema)
	repo := NewRepository(pool, schema)
	_, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TABLE %[1]s.outsource_templates(id BIGINT PRIMARY KEY,name TEXT,active BOOL);
 CREATE TABLE %[1]s.outsource_template_versions(id BIGINT PRIMARY KEY,template_id BIGINT,status TEXT,version_no INTEGER);
 CREATE TABLE %[1]s.outsource_template_rules(id BIGINT PRIMARY KEY,version_id BIGINT,name TEXT,fee_type TEXT,basis TEXT,unit_price NUMERIC,sort_order INT,pricing_json JSONB);
 INSERT INTO %[1]s.outsource_templates VALUES(1,'费用模板',true);
 INSERT INTO %[1]s.outsource_template_versions VALUES(20,1,'published',1);
 INSERT INTO %[1]s.outsource_template_rules VALUES
 (100,20,'加工费','processing','actual_units',1,1,'{}'),
 (101,20,'工厂物料实际成本','material','factory_material_actual_cost',1,2,'{}');`, schema))
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err := repo.bindProcessingPriceTemplateTx(ctx, tx, f.CustomerID, 1, "测试"); err != nil {
		t.Fatal(err)
	}
	item := app.ProcessingRequestItem{LineNo: 1, ProductID: f.ProductID, ProductName: "客户商品", InventoryUnit: "袋", Qty: 50,
		Materials: []app.ProcessingMaterialPreview{{MaterialID: 1, OwnerType: "customer", ComponentType: "material", RequiredG: 25000}}}
	prepared := preparedProcessingRequest{PrivateProduct: true, Preview: app.ProcessingRequestPreview{Items: []app.ProcessingRequestItem{item}, Materials: item.Materials}, Resolved: []prod.CustomerProcessingResolvedItem{{LineNo: 1, Qty: 50}}}
	out, err := repo.pricePreparedProcessingRequestTx(ctx, tx, app.CreateProcessingRequestCommand{CustomerID: f.CustomerID}, prepared)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Preview.PricingQuote.Pending) != 0 {
		t.Fatalf("customer inputs produced factory cost pending: %v", out.Preview.PricingQuote.Pending)
	}
	item.Materials = append(item.Materials, app.ProcessingMaterialPreview{MaterialID: 9999, OwnerType: "factory", ComponentType: "material", RequiredUnits: 50})
	prepared.Preview.Items[0] = item
	prepared.Preview.Materials = item.Materials
	out, err = repo.pricePreparedProcessingRequestTx(ctx, tx, app.CreateProcessingRequestCommand{CustomerID: f.CustomerID}, prepared)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Preview.PricingQuote.Pending) != 1 {
		t.Fatalf("factory input should retain pending actual cost: %v", out.Preview.PricingQuote.Pending)
	}
}

func TestPrivateProcessingMaterialPricesDistinguishPackagingFromFactoryIngredients(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerPortalTestDB(t)
	repo := NewRepository(pool, schema)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)

	addMaterial := func(name, kind, unit string, purchasePrice float64) app.ProcessingMaterialPreview {
		t.Helper()
		var id int64
		err := tx.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s.materials(code,name,kind,unit,cost_unit,purchase_price) VALUES($1,$1,$2,$3,$3,$4) RETURNING id", schema), name, kind, unit, purchasePrice).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return app.ProcessingMaterialPreview{MaterialID: id, ComponentType: "material", OwnerType: "factory"}
	}

	filter := addMaterial("挂耳滤袋", "pack", "个", 0.11)
	inner := addMaterial("挂耳内膜", "pack", "个", 0.10)
	materials := []app.ProcessingMaterialPreview{filter, inner}
	if err := repo.validatePrivateProductMaterialPricesTx(ctx, tx, materials, nil); err != nil {
		t.Fatalf("packaging without a separate customer charge: %v", err)
	}
	powder := addMaterial("咖啡粉", "other", "kg", 20)
	materials = append(materials, powder)
	err = repo.validatePrivateProductMaterialPricesTx(ctx, tx, materials, nil)
	if err == nil || err.Error() != "厂供原料「咖啡粉」尚未设置材料单价，请联系工厂" {
		t.Fatalf("expected missing customer price for the factory ingredient, got %v", err)
	}
	rules := []sales.OutsourceTemplateRule{{
		Basis:                 sales.BillingBasisFactoryMaterialConsumed,
		ProcessingRulePricing: sales.ProcessingRulePricing{MaterialID: powder.MaterialID},
	}}
	if err := repo.validatePrivateProductMaterialPricesTx(ctx, tx, materials, rules); err != nil {
		t.Fatalf("factory ingredient with an agreed price: %v", err)
	}
}
