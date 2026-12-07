package productcreator

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	bomapp "orderapp/internal/application/bom"
	app "orderapp/internal/application/productcreator"
)

func TestCreatorClassificationUsesExactCustomerNodesAcrossStages(t *testing.T) {
	dsn := os.Getenv("ORDERAPP_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("isolated PostgreSQL required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	schema := fmt.Sprintf("pc_stage_class_%d", time.Now().UnixNano())
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		CREATE SCHEMA %[1]s;
		CREATE TABLE %[1]s.business_groups(id bigint PRIMARY KEY,name text,active bool);
		CREATE TABLE %[1]s.business_group_items(id bigint PRIMARY KEY,group_id bigint,name text,active bool);
		CREATE TABLE %[1]s.business_group_usages(group_id bigint,usage_key text,active bool);
		CREATE TABLE %[1]s.customer_product_catalog_nodes(
			id bigint PRIMARY KEY,customer_id bigint,source_group_id bigint,source_item_id bigint,parent_source_item_id bigint,name text);
		INSERT INTO %[1]s.business_groups VALUES(15,'工厂目录',true);
		INSERT INTO %[1]s.business_group_items VALUES(16,15,'工厂浅烘',true);
		INSERT INTO %[1]s.business_group_usages VALUES(15,'material_catalog',true),(15,'production_bom',true);
		INSERT INTO %[1]s.customer_product_catalog_nodes VALUES
			(104,41,15,0,0,'孟也目录'),(106,41,15,16,0,'孟也浅烘'),(201,42,15,16,0,'其他客户');
	`, schema)); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	e := BusinessExecutor{pool: pool, schema: schema}
	choose := func(nodeID int64) map[string]any {
		return map[string]any{"classification_group_id": 15, "classification_item_id": 16, "classification_customer_node_id": nodeID}
	}
	for _, usage := range []string{"material_catalog", "production_bom"} {
		name, id, err := e.runClassification(ctx, 41, usage, choose(106))
		if err != nil || name != "孟也目录 / 孟也浅烘" || id != 106 {
			t.Fatalf("%s: classification %q/%d, err = %v", usage, name, id, err)
		}
	}
	if name, id, err := e.runClassification(ctx, 41, "production_bom", choose(0)); err != nil || name != "孟也目录 / 孟也浅烘" || id != 106 {
		t.Fatalf("legacy selection did not resolve the customer's node: %q/%d %v", name, id, err)
	}
	if _, _, err := e.runClassification(ctx, 41, "production_bom", choose(201)); err == nil {
		t.Fatal("accepted a classification node from a different customer")
	}
	if _, _, err := e.runClassification(ctx, 41, "product_catalog", choose(106)); err == nil {
		t.Fatal("accepted a classification not enabled for the output usage")
	}
	if _, _, err := e.runClassification(ctx, 0, "production_bom", choose(106)); err == nil {
		t.Fatal("accepted a customer classification for factory output")
	}
}

func TestCreatorProcessingPreviewListsOnlySelectedProductSpecifications(t *testing.T) {
	run := app.Run{Workflow: app.Workflow{Version: 8, Nodes: []app.Node{
		{ID: "pack-a", Kind: app.ModuleBOM},
		{ID: "a", Kind: app.ModuleProduct, Config: map[string]any{"data_role": "output"}},
		{ID: "b", Kind: app.ModuleProduct, Config: map[string]any{"data_role": "output"}},
	}, Edges: []app.Edge{{Kind: app.EdgeData, Source: "pack-a", SourceHandle: "assembly", Target: "a", TargetHandle: "from_bom"}}},
		Inputs: map[string]map[string]any{
			"a": {"customer_id": 41, "enable_processing": true},
			"b": {"customer_id": 41, "enable_processing": false},
		},
	}
	details := map[string]map[string]any{
		"pack-a": {"specification_template": map[string]any{"variants": []bomapp.ProductionBomSpecTemplateVariant{
			{Name: "250g", ProcessRouteID: 4}, {Name: "500g"},
		}}},
	}
	issues := inspectProcessingOutputPreview(run, details)
	if len(issues) != 1 || issues[0].NodeID != "a" || issues[0].Code != "processing_route_required" {
		t.Fatalf("expected an actionable issue for A's missing route, got %#v", issues)
	}
	configuration := details["a"]["processing"].(map[string]any)
	if names := configuration["spec_names"].([]string); len(names) != 1 || names[0] != "250g" {
		t.Fatalf("wrong specs for A: %#v", configuration)
	}
	if _, exists := details["b"]; exists {
		t.Fatalf("B should have no processing preview: %#v", details["b"])
	}
}

func TestCreatorScopePreviewsMixedMaterialsAndRejectsOtherCustomers(t *testing.T) {
	run := app.Run{Workflow: app.Workflow{Version: 8, Nodes: []app.Node{
		{ID: "raw", Kind: app.ModuleMaterial},
		{ID: "roast", Kind: app.ModuleBOM},
	}}, Inputs: map[string]map[string]any{
		"roast": {"owner_customer_id": 41, "components": []map[string]any{
			{"row_id": "1", "source_node_id": "raw", "source_row_id": "factory"},
			{"row_id": "2", "source_node_id": "raw", "source_row_id": "same-customer"},
			{"row_id": "3", "source_node_id": "raw", "source_row_id": "other-customer"},
		}},
	}}
	issues := inspectCreatorBOMOwners(run, map[string]map[string]int64{"raw": {
		"factory": 0, "same-customer": 41, "other-customer": 42,
	}})
	if len(issues) != 1 || issues[0].Field != "components.3.source_node_id" {
		t.Fatalf("wrong BOM ownership result: %#v", issues)
	}
}
