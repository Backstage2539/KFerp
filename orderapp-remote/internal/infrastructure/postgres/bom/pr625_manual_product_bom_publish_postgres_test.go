package bom

import (
	"fmt"
	"strings"
	"testing"

	bomapp "orderapp/internal/application/bom"
)

func TestManualProductBOMSpecGroupPublishesWithoutTemplateProvenancePostgres(t *testing.T) {
	ctx, pool, schema := newPR600BomMaintenanceTestDB(t)
	ensurePR600ProductPublishTestTables(t, ctx, pool, schema)
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.product_unit_definitions(code) VALUES('盒'),('条') ON CONFLICT(code) DO NOTHING;
		INSERT INTO %[1]s.products(id,name,active) VALUES(1001,'手工规格速溶商品',true);
		INSERT INTO %[1]s.materials(id,code,name,kind,unit,cost_unit,purchase_price)
		VALUES(1101,'PR625-INSTANT','速溶咖啡条','finished','条','条',1);
	`, schema)); err != nil {
		t.Fatal(err)
	}

	repo := NewRepository(pool, schema)
	created, err := repo.CreateProductionBom(ctx, bomapp.CreateProductionBomCommand{
		Name: "商品-速溶-黑咖", OutputType: "product", SpecificationMode: bomapp.ProductionBomSpecificationModeSpecGroup,
		OutputID: 1001, OutputProductID: 1001, OutputQty: 1, OutputUnit: "盒", Actor: "pr625-auditor",
		Variants: []bomapp.ProductionBomDraftVariant{
			{LogisticsWeightG: logisticsTestWeight(227),
				SpecKey: "box", Name: "盒装", InventoryUnit: "盒", IsDefault: true, SortOrder: 1,
				Items: []bomapp.ProductionBomDraftItem{{MaterialID: 1101, ComponentType: "material", ConsumeUnit: "条", QtyPerUnit: 10}},
			},
			{LogisticsWeightG: logisticsTestWeight(227),
				SpecKey: "stick", Name: "条装", InventoryUnit: "条", SortOrder: 2,
				Items: []bomapp.ProductionBomDraftItem{{MaterialID: 1101, ComponentType: "material", ConsumeUnit: "条", QtyPerUnit: 1}},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := publishProductionBOMVersionForMaintenanceTest(ctx, pool, repo, created.LatestVersionID, "pr625-auditor"); err != nil {
		t.Fatalf("publish manual specification group: %v", err)
	}
	if _, err := repo.BindProductProductionBom(ctx, bomapp.BindProductProductionBomCommand{
		ProductID: 1001, BomID: created.ID, Actor: "pr625-auditor",
	}); err != nil {
		t.Fatalf("bind manual specification group as product default BOM: %v", err)
	}

	var status string
	var templateVersionID, mainInputMaterialID, bindingCount int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT status,COALESCE(source_spec_template_version_id,0),COALESCE(main_input_material_id,0)
		FROM %s.production_bom_versions WHERE id=$1
	`, schema), created.LatestVersionID).Scan(&status, &templateVersionID, &mainInputMaterialID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*) FROM %s.production_bom_output_bindings
		WHERE output_type='product' AND output_id=1001 AND bom_id=$1 AND is_default=true
	`, schema), created.ID).Scan(&bindingCount); err != nil {
		t.Fatal(err)
	}
	if status != "published" || templateVersionID != 0 || mainInputMaterialID != 0 || bindingCount != 1 {
		t.Fatalf("manual BOM status/provenance/default=%s/%d/%d/%d", status, templateVersionID, mainInputMaterialID, bindingCount)
	}
}

func TestProductBOMSpecGroupRejectsPartialTemplateProvenancePostgres(t *testing.T) {
	ctx, pool, schema := newPR600BomMaintenanceTestDB(t)
	ensurePR600ProductPublishTestTables(t, ctx, pool, schema)
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.product_unit_definitions(code) VALUES('条') ON CONFLICT(code) DO NOTHING;
		INSERT INTO %[1]s.products(id,name,active) VALUES(1002,'来源不完整商品',true);
		INSERT INTO %[1]s.materials(id,code,name,kind,unit,cost_unit,purchase_price)
		VALUES(1102,'PR625-PARTIAL','来源不完整物料','finished','条','条',1);
	`, schema)); err != nil {
		t.Fatal(err)
	}

	repo := NewRepository(pool, schema)
	created, err := repo.CreateProductionBom(ctx, bomapp.CreateProductionBomCommand{
		Name: "来源不完整 BOM", OutputType: "product", SpecificationMode: bomapp.ProductionBomSpecificationModeSpecGroup,
		OutputID: 1002, OutputProductID: 1002, OutputQty: 1, OutputUnit: "条", Actor: "pr625-auditor",
		Variants: []bomapp.ProductionBomDraftVariant{{LogisticsWeightG: logisticsTestWeight(227),
			SpecKey: "stick", Name: "条装", InventoryUnit: "条", IsDefault: true,
			Items: []bomapp.ProductionBomDraftItem{{MaterialID: 1102, ComponentType: "material", ConsumeUnit: "条", QtyPerUnit: 1}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		UPDATE %s.production_bom_versions SET source_spec_template_version_id=999999 WHERE id=$1
	`, schema), created.LatestVersionID); err != nil {
		t.Fatal(err)
	}
	err = publishProductionBOMVersionForMaintenanceTest(ctx, pool, repo, created.LatestVersionID, "pr625-auditor")
	if err == nil || !strings.Contains(err.Error(), "规格与包材模板来源和规格主体物料必须同时配置") {
		t.Fatalf("partial specification-template provenance error=%v", err)
	}
}

func TestProductBOMDraftReordersSpecificationsPostgres(t *testing.T) {
	ctx, pool, schema := newPR600BomMaintenanceTestDB(t)
	ensurePR600ProductPublishTestTables(t, ctx, pool, schema)
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.product_unit_definitions(code) VALUES('盒'),('条') ON CONFLICT(code) DO NOTHING;
		INSERT INTO %[1]s.products(id,name,active) VALUES(1001,'速溶咖啡',true);
		INSERT INTO %[1]s.materials(id,code,name,kind,unit,cost_unit,purchase_price)
		VALUES(1101,'PR853-INSTANT','速溶咖啡条','finished','条','条',1);
	`, schema)); err != nil {
		t.Fatal(err)
	}
	variants := []bomapp.ProductionBomDraftVariant{
		{SpecKey: "box", Name: "盒装", Barcode: "6900000000853", InventoryUnit: "盒", IsDefault: true, SortOrder: 10,
			Items: []bomapp.ProductionBomDraftItem{{MaterialID: 1101, ComponentType: "material", ConsumeUnit: "条", QtyPerUnit: 10}}},
		{SpecKey: "stick", Name: "条装", Barcode: "6900000000854", InventoryUnit: "条", SortOrder: 20,
			Items: []bomapp.ProductionBomDraftItem{{MaterialID: 1101, ComponentType: "material", ConsumeUnit: "条", QtyPerUnit: 1}}},
	}
	repo := NewRepository(pool, schema)
	created, err := repo.CreateProductionBom(ctx, bomapp.CreateProductionBomCommand{
		Name: "速溶咖啡", OutputType: "product", SpecificationMode: bomapp.ProductionBomSpecificationModeSpecGroup,
		OutputID: 1001, OutputProductID: 1001, OutputQty: 1, OutputUnit: "盒", Actor: "test", Variants: variants,
	})
	if err != nil {
		t.Fatal(err)
	}
	read := func() []bomapp.ProductionBomVersionVariant {
		t.Helper()
		detail, err := repo.GetProductionBomDetail(ctx, created.ID, created.LatestVersionID)
		if err != nil || len(detail.Variants) != 2 {
			t.Fatalf("read variants=%+v err=%v", detail.Variants, err)
		}
		return detail.Variants
	}
	for i, row := range read() {
		if row.SpecKey != variants[i].SpecKey || row.BomSpecID <= 0 {
			t.Fatalf("initial specification %d: %+v", i, row)
		}
		variants[i].BomSpecID, variants[i].BomVariantID = row.BomSpecID, row.ID
	}

	// Keep the request in its original order so that insertion order cannot mask a missing sort.
	variants[0].SortOrder, variants[1].SortOrder = 20, 10
	_, err = repo.UpdateProductionBomDraftWorkspace(ctx, bomapp.ProductionBomDraftWorkspaceCommand{
		Bom:     bomapp.UpdateProductionBomCommand{ID: created.ID, Actor: "test"},
		Version: bomapp.UpdateProductionBomVersionDraftCommand{VersionID: created.LatestVersionID, Actor: "test", Variants: variants},
	})
	if err != nil {
		t.Fatal(err)
	}
	for i, got := range read() {
		want := variants[1-i]
		if got.BomSpecID != want.BomSpecID || got.SpecKey != want.SpecKey || got.Barcode != want.Barcode ||
			got.SortOrder != want.SortOrder || got.IsDefault != want.IsDefault || len(got.Items) != 1 ||
			got.Items[0].MaterialID != want.Items[0].MaterialID || got.Items[0].QtyPerUnit != want.Items[0].QtyPerUnit {
			t.Errorf("specification %d: got %+v, want %+v", i, got, want)
		}
	}
}
