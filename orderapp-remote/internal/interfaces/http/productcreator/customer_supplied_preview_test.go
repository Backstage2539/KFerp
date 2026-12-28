package productcreator

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	app "orderapp/internal/application/productcreator"
	pg "orderapp/internal/infrastructure/postgres"
	creatorpg "orderapp/internal/infrastructure/postgres/productcreator"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v4"
)

func TestV8PreviewAPICustomerSuppliedRoastKeepsGrinding(t *testing.T) {
	dsn := os.Getenv("ORDERAPP_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("isolated PostgreSQL required")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	schema := fmt.Sprintf("pc_preview_%d", time.Now().UnixNano())
	_, err = tx.Exec(ctx, fmt.Sprintf(`
    CREATE SCHEMA %[1]s;
    CREATE TABLE %[1]s.customers(id bigint, name text, active bool);
    CREATE TABLE %[1]s.materials(id bigint, name text, unit text, owner_customer_id bigint, is_semi_finished bool, is_customer_supplied bool, deprecated_at timestamptz);
    CREATE TABLE %[1]s.business_group_assignments(id bigint, usage_key text, object_key text, object_id bigint, object_ref text, group_id bigint, group_item_id bigint);
    CREATE TABLE %[1]s.production_boms(id bigint, output_type text, output_material_id bigint, status text);
    CREATE TABLE %[1]s.production_bom_versions(id bigint, bom_id bigint, status text);
    CREATE TABLE %[1]s.production_bom_output_bindings(output_type text, output_id bigint, bom_id bigint, bom_version_id bigint, is_default bool);
    INSERT INTO %[1]s.customers VALUES(7, '来料客户', true);
    INSERT INTO %[1]s.materials VALUES(42, '客户送来的熟豆', 'kg', 7, false, true, NULL);`, schema))
	if err != nil {
		t.Fatal(err)
	}

	w := app.Workflow{Version: 8, Nodes: []app.Node{
		{ID: "raw", Kind: app.ModuleMaterial, Config: map[string]any{"data_role": "input", "supply_mode": "purchase"}},
		{ID: "roast", Kind: app.ModuleBOM, Config: map[string]any{"output_type": "material", "route_id": 1}},
		{ID: "semi", Name: "烘焙半成品物料", Kind: app.ModuleMaterial, Config: map[string]any{"data_role": "output", "supply_mode": "manufacture"}},
		{ID: "grind", Kind: app.ModuleBOM, Config: map[string]any{"output_type": "material", "route_id": 2}},
		{ID: "powder", Kind: app.ModuleMaterial, Config: map[string]any{"data_role": "output", "supply_mode": "manufacture"}},
		{ID: "pack", Kind: app.ModuleBOM, Config: map[string]any{"output_type": "product", "spec_template_version_id": 53}},
		{ID: "drip", Kind: app.ModuleProduct, Config: map[string]any{"data_role": "output"}},
	}, Edges: []app.Edge{
		{ID: "a", Source: "raw", SourceHandle: "material", Target: "roast", TargetHandle: "components", Kind: app.EdgeData},
		{ID: "b", Source: "roast", SourceHandle: "assembly", Target: "semi", TargetHandle: "from_bom", Kind: app.EdgeData},
		{ID: "c", Source: "semi", SourceHandle: "material", Target: "grind", TargetHandle: "components", Kind: app.EdgeData},
		{ID: "d", Source: "grind", SourceHandle: "assembly", Target: "powder", TargetHandle: "from_bom", Kind: app.EdgeData},
		{ID: "e", Source: "powder", SourceHandle: "material", Target: "pack", TargetHandle: "components", Kind: app.EdgeData},
		{ID: "f", Source: "pack", SourceHandle: "assembly", Target: "drip", TargetHandle: "from_bom", Kind: app.EdgeData},
	}}
	repo := &memoryRepository{run: app.Run{ID: 1, Revision: 1, Status: "draft", Workflow: w, Inputs: map[string]map[string]any{
		"__run_settings": {"default_customer_id": 7},
		"semi":           {"action": "reuse", "material_id": 42, "owner_customer_id": 7, "supply_mode": "manufacture"},
		"grind":          {"output_qty": 1, "output_unit": "kg", "components": []any{map[string]any{"row_id": "r", "source_node_id": "semi", "source_row_id": "output", "quantity": 1, "unit": "kg"}}},
		"powder":         {"action": "create", "name": "挂耳咖啡粉", "unit": "kg"},
		"pack":           {"main_input_source_node_id": "powder", "main_input_source_row_id": "output"},
		"drip":           {"action": "create", "name": "客户挂耳", "owner": "customer", "customer_id": 7},
	}}}
	service := app.NewService(repo)
	service.UseConfigurationExecutor(creatorpg.NewBusinessExecutor(schema, nil, nil, nil, nil, nil, nil))
	e := echo.New()
	RegisterRoutes(e, Dependencies{Creator: service})
	req := httptest.NewRequest(http.MethodPost, "/api/product-creator/runs/1/preview", strings.NewReader(`{"revision":1}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req.WithContext(pg.WithTransaction(ctx, tx)))
	var run app.Run
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &run) != nil || run.Preview == nil {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body.String())
	}
	if !run.Preview.Valid {
		t.Fatal(run.Preview.Issues)
	}
	steps := map[string]app.StepPreview{}
	for _, step := range run.Preview.Steps {
		steps[step.NodeID] = step
	}
	for id, want := range map[string]string{
		"raw": "skipped", "roast": "skipped", "semi": "reused",
		"grind": "ready", "powder": "ready", "pack": "ready", "drip": "ready",
	} {
		if steps[id].Status != want {
			t.Fatalf("%s: expected %s, got %+v", id, want, steps[id])
		}
	}
	materials, _ := steps["semi"].Details["material_objects"].([]any)
	if len(materials) != 1 || materials[0].(map[string]any)["consumed"] != true {
		t.Fatalf("expected the grinding recipe to use the selected beans: %+v", materials)
	}
	snapshot, _ := steps["semi"].Details["reference_snapshot"].(map[string]any)
	if snapshot["id"] != float64(42) || snapshot["owner_customer_id"] != float64(7) || snapshot["supply_mode"] != "customer_supplied" || snapshot["bom_id"] != float64(0) {
		t.Fatalf("expected customer's own beans without a roasting BOM: %+v", snapshot)
	}
}
