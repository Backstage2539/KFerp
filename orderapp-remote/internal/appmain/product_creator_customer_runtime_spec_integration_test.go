package appmain

import (
	"context"
	"fmt"
	"testing"

	bomapp "orderapp/internal/application/bom"
	creatorapp "orderapp/internal/application/productcreator"
	postgresbom "orderapp/internal/infrastructure/postgres/bom"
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
		inputs := map[string]map[string]any{
			"raw": {"rows": []any{map[string]any{"row_id": "bean", "name": fmt.Sprintf("熟豆%d", index), "unit": "kg", "action": "create", "supply_mode": "purchase", "owner_type": "factory"}}},
			"bom": {"spec_template_version_id": version, "main_input_source_node_id": "raw", "main_input_source_row_id": "bean"},
			"out": {"name": fmt.Sprintf("客户商品%d", index), "action": "create", "owner": "customer", "customer_id": customer},
		}
		if index == 2 {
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
				t.Fatal("另一客户的规格模板被接受")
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
	}
}
