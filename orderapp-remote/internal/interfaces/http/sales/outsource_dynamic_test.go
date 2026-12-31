package sales

import (
	"context"
	"encoding/json"
	"github.com/labstack/echo/v4"
	"net/http/httptest"
	app "orderapp/internal/application/sales"
	"strings"
	"testing"
)

func TestDynamicProcessingTemplateAPI(t *testing.T) {
	repo := &templateEditorRepo{}
	e := echo.New()
	registerOutsourceSettingsRoutes(e, app.NewService(repo))
	submit := func(rules string, want int) {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/outsource/templates", strings.NewReader(`{"name":"分批加工","rules":[`+rules+`]}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("want %d got %d %s", want, rec.Code, rec.Body.String())
		}
	}
	const combo = `{"name":"组合","fee_type":"processing","basis":"actual_units","dynamic_processing":true,"product_id":10,"bom_spec_id":11,"operation_id":9,"combined_operation_id":8,"billing_unit":"盒","unit_price":12}`
	const pure = `{"name":"装盒","fee_type":"processing","basis":"actual_units","operation_id":9,"billing_unit":"盒","unit_price":2}`
	submit(combo+","+pure, 200)
	data, _ := json.Marshal(repo.saved[0])
	if !strings.Contains(string(data), `"combined_operation_id":8`) || !strings.Contains(string(data), `"dynamic_processing":true`) {
		t.Errorf("lost lock settings: %s", data)
	}
	submit(strings.Replace(combo, `"combined_operation_id":8`, `"combined_operation_id":9`, 1)+","+pure, 400)
	submit(strings.Replace(combo, `"product_id":10`, `"product_id":0`, 1)+","+pure, 400)
	submit(combo+","+pure+","+pure, 400)
	submit(combo, 400)

	// Each selected spec has its own row, even when edited as one rule.
	const first = `{"name":"装盒","fee_type":"processing","basis":"actual_units","dynamic_processing":true,"spec_group":2,"product_id":10,"bom_spec_id":11,"operation_id":9,"billing_unit":"盒","unit_price":1,"tiers":[{"min_quantity":0,"unit_price":1}]}`
	second := strings.Replace(first, `"bom_spec_id":11`, `"bom_spec_id":12`, 1)
	submit(pure+","+first+","+second, 200)
	data, _ = json.Marshal(repo.saved[1].Rules)
	if strings.Count(string(data), `"spec_group":2`) != 2 {
		t.Errorf("group lost or copied to general price: %s", data)
	}
	submit(first+","+first, 400)
	submit(first+","+strings.Replace(second, `"unit_price":1}]`, `"unit_price":2}]`, 1), 400)
	submit(first+","+strings.Replace(second, `"operation_id":9`, `"operation_id":8`, 1), 400)
	submit(strings.Replace(first, `"spec_group":2`, `"spec_group":-1`, 1), 400)
	submit(strings.Replace(first, `"product_id":10,"bom_spec_id":11,`, "", 1), 400)
	submit(`{"name":"滤纸","fee_type":"material","dynamic_processing":true,"basis":"factory_material_consumed","spec_group":1,"material_id":9,"billing_unit":"个","unit_price":1}`, 400)
	if len(repo.saved) != 2 {
		t.Fatalf("invalid group reached repository: %d saves", len(repo.saved))
	}
}

func (*templateEditorRepo) ListProcessingSpecOptions(context.Context) ([]app.ProcessingSpecOption, error) {
	return []app.ProcessingSpecOption{{
		ProductID: 10, BomSpecID: 11, ProductName: "定制", SpecName: "十袋装", InventoryUnit: "盒", SpecCode: "BOM-SPEC-000011",
		OwnerCustomerID: 19, OwnerCustomerName: "测试客户", ProcessingPriceTemplateID: 42,
	}}, nil
}

func TestDynamicProcessingTemplateOptions(t *testing.T) {
	e := echo.New()
	registerOutsourceSettingsRoutes(e, app.NewService(&templateEditorRepo{}))
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest("GET", "/api/outsource/templates", nil))
	var got struct {
		Specs []struct {
			BomSpecID         int64  `json:"bom_spec_id"`
			SpecCode          string `json:"spec_code"`
			OwnerCustomerID   int64  `json:"owner_customer_id"`
			OwnerCustomerName string `json:"owner_customer_name"`
			TemplateID        int64  `json:"processing_price_template_id"`
		} `json:"specs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 200 || len(got.Specs) != 1 || got.Specs[0].BomSpecID != 11 ||
		got.Specs[0].SpecCode != "BOM-SPEC-000011" || got.Specs[0].OwnerCustomerID != 19 ||
		got.Specs[0].OwnerCustomerName != "测试客户" || got.Specs[0].TemplateID != 42 {
		t.Fatal(rec.Body.String(), err)
	}
}
