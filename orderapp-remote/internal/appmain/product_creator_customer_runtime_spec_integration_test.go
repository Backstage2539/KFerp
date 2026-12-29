package appmain

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"

	bomapp "orderapp/internal/application/bom"
	creatorapp "orderapp/internal/application/productcreator"
	postgresbom "orderapp/internal/infrastructure/postgres/bom"
	creatorhttp "orderapp/internal/interfaces/http/productcreator"
)

func TestProductCreatorRuntimeSpecTwoCustomerPackaging(t *testing.T) {
	pool, schema, creatorSvc := pr747CreatorFixture(t)
	ctx := context.Background()
	var route int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT r.id FROM %s.process_routes r JOIN %s.process_route_operations o ON o.route_id=r.id WHERE r.status='active' AND o.standard_cost_capacity_id=10 ORDER BY r.id LIMIT 1`, schema, schema)).Scan(&route); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.product_unit_definitions(code,name,unit_type,allow_decimal,active) VALUES ('件','件','other',false,true) ON CONFLICT(code) DO UPDATE SET active=true,deleted_at=NULL`, schema)); err != nil {
		t.Fatal(err)
	}
	bomSvc := bomapp.NewService(postgresbom.NewRepository(pool, schema))
	if _, err := pool.Exec(ctx, fmt.Sprintf(`SELECT setval(pg_get_serial_sequence('%s.business_templates','id'), (SELECT max(id) FROM %s.business_templates), true)`, schema, schema)); err != nil {
		t.Fatal(err)
	}
	workflow := creatorapp.Workflow{Version: 8, Nodes: []creatorapp.Node{
		{ID: "raw", Kind: creatorapp.ModuleMaterial, Name: "原料", Config: map[string]any{"data_role": "input", "supply_mode": "purchase"}},
		{ID: "bom", Kind: creatorapp.ModuleBOM, Name: "包装BOM", Config: map[string]any{"output_type": "product"}},
		{ID: "out", Kind: creatorapp.ModuleProduct, Name: "成品", Config: map[string]any{"data_role": "output"}},
	}, Edges: []creatorapp.Edge{productCreatorEdge("raw-bom", "raw", "material", "bom", "components"), productCreatorEdge("bom-out", "bom", "assembly", "out", "from_bom")}}
	creatorTemplate, err := creatorSvc.SaveTemplate(ctx, creatorapp.TemplateSave{Name: "共同创建器", Workflow: workflow, Actor: "integration-test"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = creatorSvc.PublishTemplate(ctx, creatorTemplate.ID, creatorTemplate.Revision, "integration-test"); err != nil {
		t.Fatal(err)
	}
	var firstVersion int64
	for index := 1; index <= 2; index++ {
		var customer, pack int64
		if err = pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customers(name) VALUES ($1) RETURNING id`, schema), fmt.Sprintf("客户%d", index)).Scan(&customer); err != nil {
			t.Fatal(err)
		}
		if err = pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.materials(code,name,kind,unit,cost_unit,owner_customer_id) VALUES ($1,'同名包材','pack','个','个',$2) RETURNING id`, schema), fmt.Sprintf("PACK-%d", index), customer).Scan(&pack); err != nil {
			t.Fatal(err)
		}
		spec, err := bomSvc.CreateProductionBomSpecTemplate(ctx, bomapp.CreateProductionBomSpecTemplateCommand{Name: fmt.Sprintf("客户%d模板", index), OwnerCustomerID: customer, Actor: "integration-test"})
		if err != nil {
			t.Fatal(err)
		}
		version := spec.Versions[0].ID
		weight := 250.0
		variants := []bomapp.ProductionBomSpecTemplateVariant{{LogisticsWeightG: &weight, SpecKey: "bag", Name: "250g", InventoryUnit: "件", IsDefault: true, ProcessRouteID: route, Items: []bomapp.ProductionBomSpecTemplateVariantDraftItem{
			{IsMainInput: true, ProductionBomDraftItem: bomapp.ProductionBomDraftItem{ComponentType: "material", ConsumeUnit: "main_input_unit", QtyPerUnit: 0.25}},
			{ProductionBomDraftItem: bomapp.ProductionBomDraftItem{ComponentType: "material", MaterialID: pack, ConsumeUnit: "个", QtyPerUnit: 1}},
		}}}
		second := variants[0]
		second.SpecKey, second.Name, second.IsDefault, second.SortOrder = "bag500", "500g", false, 20
		third := variants[0]
		third.SpecKey, third.Name, third.IsDefault, third.SortOrder = "bag1000", "1000g", false, 30
		variants = append(variants, second, third)
		if _, err = bomSvc.UpdateProductionBomSpecTemplateVersionDraft(ctx, bomapp.UpdateProductionBomSpecTemplateVersionDraftCommand{VersionID: version, Actor: "integration-test", Variants: variants}); err != nil {
			t.Fatal(err)
		}
		if err = bomSvc.PublishProductionBomSpecTemplateVersion(ctx, bomapp.PublishProductionBomSpecTemplateVersionCommand{VersionID: version, Actor: "integration-test"}); err != nil {
			t.Fatal(err)
		}
		run, err := creatorSvc.StartRun(ctx, creatorTemplate.ID, "integration-test")
		if err != nil {
			t.Fatal(err)
		}
		if run.Inputs["bom"]["spec_selection_pending"] != true {
			t.Fatalf("new run missing pending selection marker: %+v", run.Inputs)
		}
		if index == 1 {
			// A pre-feature draft has no marker and retains the full template.
			if _, err := pool.Exec(ctx, fmt.Sprintf(`UPDATE %s.product_creator_runs SET inputs='{}'::jsonb WHERE id=$1`, schema), run.ID); err != nil {
				t.Fatal(err)
			}
		}
		inputs := map[string]map[string]any{
			"raw": {"rows": []any{map[string]any{"row_id": "bean", "name": fmt.Sprintf("熟豆%d", index), "unit": "kg", "action": "create", "supply_mode": "purchase", "owner_type": "factory"}}},
			"bom": {"spec_template_version_id": version, "main_input_source_node_id": "raw", "main_input_source_row_id": "bean"},
			"out": {"name": fmt.Sprintf("客户商品%d", index), "action": "create", "owner": "customer", "customer_id": customer},
		}
		if index == 2 {
			inputs["bom"]["selected_spec_keys"] = []string{"bag500", "bag1000"}
			inputs["bom"]["spec_template_version_id"] = firstVersion
			run, err = creatorSvc.SaveRunDraft(ctx, run.ID, run.Revision, inputs, nil, "integration-test")
			if err != nil {
				t.Fatal(err)
			}
			run, err = creatorSvc.PreviewRun(ctx, run.ID, run.Revision, "integration-test")
			if err != nil {
				t.Fatal(err)
			}
			if run.Preview.Valid {
				t.Fatal("另一客户的规格与包材模板被接受")
			}
			inputs["bom"]["spec_template_version_id"] = version
		}
		if index == 1 {
			firstVersion = version
		}
		run, err = creatorSvc.SaveRunDraft(ctx, run.ID, run.Revision, inputs, nil, "integration-test")
		if err != nil {
			t.Fatal(err)
		}
		run, err = creatorSvc.PreviewRun(ctx, run.ID, run.Revision, "integration-test")
		if err != nil {
			t.Fatal(err)
		}
		if !run.Preview.Valid {
			t.Fatalf("customer %d preview: %+v", index, run.Preview.Issues)
		}
		var previewKeys []string
		var previewDefault string
		for _, step := range run.Preview.Steps {
			if step.NodeID != "bom" {
				continue
			}
			config := step.Details["specification_template"].(map[string]any)
			for _, raw := range config["variants"].([]any) {
				row := raw.(map[string]any)
				previewKeys = append(previewKeys, row["spec_key"].(string))
				if row["is_default"] == true {
					previewDefault = row["spec_key"].(string)
				}
			}
		}
		if index == 2 && (len(previewKeys) != 2 || previewDefault != "bag500") {
			t.Fatalf("subset preview/default %v %q", previewKeys, previewDefault)
		}
		_, err = creatorSvc.CommitConfiguration(ctx, run.ID, run.Revision, fmt.Sprintf("customer-runtime-%d", index), "integration-test")
		if err != nil {
			if e, ok := err.(creatorapp.ExecutionError); ok {
				t.Fatalf("commit issues: %+v", e.Issues)
			}
			t.Fatal(err)
		}
		var actualPack, actualOwner int64
		err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT i.material_id,p.customer_id FROM %s.products p JOIN %s.production_boms b ON b.output_product_id=p.id JOIN %s.production_bom_versions v ON v.bom_id=b.id AND v.status='published' JOIN %s.production_bom_version_items i ON i.version_id=v.id WHERE p.name=$1 AND i.material_id=$2`, schema, schema, schema, schema), fmt.Sprintf("客户商品%d", index), pack).Scan(&actualPack, &actualOwner)
		if err != nil || actualPack != pack || actualOwner != customer {
			t.Fatalf("wrong BOM material/owner: %d/%d err %v", actualPack, actualOwner, err)
		}
		var specCount int
		var selectedDefault string
		var selectionExplicit bool
		err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*), max(s.spec_key) FILTER (WHERE bv.is_default), bool_or(v.template_spec_selection_explicit) FROM %s.products p JOIN %s.production_boms b ON b.output_product_id=p.id JOIN %s.production_bom_versions v ON v.bom_id=b.id AND v.status='published' JOIN %s.production_bom_version_variants bv ON bv.version_id=v.id JOIN %s.production_bom_specs s ON s.id=bv.bom_spec_id WHERE p.name=$1`, schema, schema, schema, schema, schema), fmt.Sprintf("客户商品%d", index)).Scan(&specCount, &selectedDefault, &selectionExplicit)
		if err != nil {
			t.Fatal(err)
		}
		if index == 1 && (specCount != 3 || selectedDefault != "bag" || selectionExplicit) {
			t.Fatalf("legacy all specs count=%d default=%q explicit=%v", specCount, selectedDefault, selectionExplicit)
		}
		if index == 2 && (specCount != 2 || selectedDefault != "bag500" || !selectionExplicit) {
			t.Fatalf("subset count=%d default=%q explicit=%v", specCount, selectedDefault, selectionExplicit)
		}
		if index == 2 {
			e := echo.New()
			e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
				return func(c echo.Context) error {
					c.Set("basic_auth_admin", true)
					c.Set("actor", "integration-http")
					return next(c)
				}
			})
			creatorhttp.RegisterRoutes(e, creatorhttp.Dependencies{Creator: creatorSvc})
			send := func(method, path string, body any) creatorapp.Run {
				t.Helper()
				data, marshalErr := json.Marshal(body)
				if marshalErr != nil {
					t.Fatal(marshalErr)
				}
				req := httptest.NewRequest(method, path, bytes.NewReader(data))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Idempotency-Key", "http-spec-subset")
				rec := httptest.NewRecorder()
				e.ServeHTTP(rec, req)
				if rec.Code < 200 || rec.Code >= 300 {
					t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
				}
				var result creatorapp.Run
				if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				return result
			}
			fresh := send(http.MethodPost, "/api/product-creator/runs", map[string]any{"template_id": creatorTemplate.ID})
			if fresh.Inputs["bom"]["spec_selection_pending"] != true {
				t.Fatalf("HTTP new run missing marker: %+v", fresh.Inputs)
			}
			path := fmt.Sprintf("/api/product-creator/runs/%d", fresh.ID)
			delete(inputs["bom"], "selected_spec_keys")
			inputs["bom"]["spec_selection_pending"] = false
			fresh = send(http.MethodPut, path+"/draft", map[string]any{"revision": fresh.Revision, "inputs": inputs})
			if fresh.Inputs["bom"]["spec_selection_pending"] != true {
				t.Fatalf("missing selection bypassed marker: %+v", fresh.Inputs)
			}
			fresh = send(http.MethodPost, path+"/preview", map[string]any{"revision": fresh.Revision})
			if fresh.Preview == nil || fresh.Preview.Valid {
				t.Fatalf("missing selection preview accepted: %+v", fresh.Preview)
			}
			inputs["bom"]["selected_spec_keys"] = []string{"bag500", "bag1000"}
			inputs["out"]["name"] = "HTTP客户商品"
			inputs["bom"]["default_spec_key"] = "bag1000"
			fresh = send(http.MethodPut, path+"/draft", map[string]any{"revision": fresh.Revision, "inputs": inputs})
			fresh = send(http.MethodGet, path, nil)
			if fresh.Inputs["bom"]["default_spec_key"] != "bag1000" {
				t.Fatalf("draft lost default: %+v", fresh.Inputs)
			}
			fresh = send(http.MethodPost, path+"/preview", map[string]any{"revision": fresh.Revision})
			if fresh.Preview == nil || !fresh.Preview.Valid {
				t.Fatalf("HTTP preview: %+v", fresh.Preview)
			}
			var previewDefault string
			for _, step := range fresh.Preview.Steps {
				if step.NodeID == "bom" {
					config := step.Details["specification_template"].(map[string]any)
					for _, x := range config["variants"].([]any) {
						row := x.(map[string]any)
						if row["is_default"] == true {
							previewDefault = row["spec_key"].(string)
						}
					}
				}
			}
			if previewDefault != "bag1000" {
				t.Fatalf("HTTP preview default=%q", previewDefault)
			}
			_ = send(http.MethodPost, path+"/commit", map[string]any{"revision": fresh.Revision})
			var count int
			var actualDefault string
			err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*), max(s.spec_key) FILTER (WHERE bv.is_default) FROM %s.products p JOIN %s.production_boms b ON b.output_product_id=p.id JOIN %s.production_bom_versions v ON v.bom_id=b.id AND v.status='published' JOIN %s.production_bom_version_variants bv ON bv.version_id=v.id JOIN %s.production_bom_specs s ON s.id=bv.bom_spec_id WHERE p.name=$1`, schema, schema, schema, schema, schema), "HTTP客户商品").Scan(&count, &actualDefault)
			if err != nil || count != 2 || actualDefault != previewDefault {
				t.Fatalf("HTTP persisted count=%d default=%q err=%v", count, actualDefault, err)
			}
		}

	}
}
