package bom

import (
	"fmt"
	"strings"
	"testing"

	bomapp "orderapp/internal/application/bom"
)

func TestCopySpecTemplateCustomerOwnershipPostgres(t *testing.T) {
	ctx, pool, schema := newPR600BomMaintenanceTestDB(t)
	_, err := pool.Exec(ctx, fmt.Sprintf(`
 INSERT INTO %[1]s.product_unit_definitions(code) VALUES ('袋'),('个') ON CONFLICT DO NOTHING;
 INSERT INTO %[1]s.customers(id,name) VALUES (101,'A'),(102,'B');
 INSERT INTO %[1]s.products(id,name,customer_id) VALUES (901,'A 产品',101),(902,'B 产品',102);
 INSERT INTO %[1]s.materials(id,code,name,unit,cost_unit,owner_customer_id) VALUES (201,'A-BAG','自带袋','个','个',101);
 INSERT INTO %[1]s.production_bom_spec_templates(id,code,name,owner_customer_id) VALUES (301,'source','来源',101);
 INSERT INTO %[1]s.production_bom_spec_template_versions(id,template_id,version_no,status) VALUES (401,301,'V001','draft');
 INSERT INTO %[1]s.production_bom_spec_template_variants(id,version_id,spec_key,name,inventory_unit,is_default,logistics_weight_g) VALUES (501,401,'250g','250g','袋',true,270);
 INSERT INTO %[1]s.production_bom_spec_template_variant_items(variant_id,is_main_input,component_type,consume_unit,qty_per_unit,sort_order) VALUES (501,true,'material','main_input_unit',0.25,1);
 INSERT INTO %[1]s.production_bom_spec_template_variant_items(variant_id,is_main_input,material_id,component_type,consume_unit,qty_per_unit,sort_order) VALUES (501,false,201,'material','个',1,2);`, schema))
	if err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool, schema)
	copy, err := repo.CopyProductionBomSpecTemplate(ctx, bomapp.CopyProductionBomSpecTemplateCommand{TemplateID: 301, SourceVersionID: 401, Name: "B 的模板", OwnerCustomerID: 102, Actor: "tester"})
	if err != nil {
		t.Fatal(err)
	}
	if copy.ID == 301 || copy.OwnerCustomerID != 102 || len(copy.Versions) != 1 || copy.Versions[0].Status != "draft" || len(copy.Variants) != 1 || len(copy.Variants[0].Items) != 2 {
		t.Fatalf("wrong copied template: %+v", copy)
	}
	item := copy.Variants[0].Items[1]
	if !item.RequiresReplacement || item.MaterialID != 201 || item.ComponentCode != "A-BAG" || item.QtyPerUnit != 1 {
		t.Fatalf("wrong copied item: %+v", item)
	}
	if _, err = repo.UpdateProductionBomSpecTemplateVersionDraft(ctx, bomapp.UpdateProductionBomSpecTemplateVersionDraftCommand{VersionID: copy.Versions[0].ID, Variants: copy.Variants, Actor: "tester"}); err != nil {
		t.Fatalf("save copied draft: %v", err)
	}
	copy, err = repo.GetProductionBomSpecTemplate(ctx, copy.ID, copy.Versions[0].ID)
	if err != nil || !copy.Variants[0].Items[1].RequiresReplacement {
		t.Fatalf("draft must preserve pending replacement: %+v %v", copy, err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err := validateSpecTemplateProductOwnerTx(ctx, tx, schema, copy.Versions[0].ID, 901); err == nil {
		t.Fatal("another customer's template accepted")
	}
	if err := validateSpecTemplateProductOwnerTx(ctx, tx, schema, copy.Versions[0].ID, 902); err != nil {
		t.Fatalf("owner's template rejected: %v", err)
	}
	err = repo.PublishProductionBomSpecTemplateVersion(ctx, bomapp.PublishProductionBomSpecTemplateVersionCommand{VersionID: copy.Versions[0].ID, Actor: "tester"})
	if err == nil || !strings.Contains(err.Error(), "属于其他客户") {
		t.Fatalf("cross-owner publish should fail: %v", err)
	}
}
