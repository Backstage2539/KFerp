package customerportal

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	app "orderapp/internal/application/customerportal"
)

func TestPhysicalProcessingComponentKeepsItsBoundVariant(t *testing.T) {
	pool, schema := newCustomerPortalTestDB(t)
	ctx := context.Background()
	f := seedPortalProcessingBOMSpecFixture(t, ctx, pool, schema)
	ensureProcessingReadFixtures(t, ctx, pool, schema)
	repo := NewRepository(pool, schema)
	job, err := repo.CreateProcessingRequest(ctx, app.CreateProcessingRequestCommand{CustomerID: f.CustomerID, IdempotencyKey: "test-frozen-component", Items: []app.ProcessingRequestItemCommand{{ProductID: f.ProductID, BomSpecID: f.BomSpecID, Qty: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	outputSpec, outputVariant := seedPortalProcessingNonDefaultPublishedSpec(t, ctx, pool, schema, f)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var outputVersion int64
	if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT version_id FROM %s.production_bom_version_variants WHERE id=$1", schema), outputVariant).Scan(&outputVersion); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf("DELETE FROM %s.production_bom_version_items WHERE version_id=$1", schema), outputVersion); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.production_bom_version_items(version_id,variant_id,material_id,component_type,component_product_id,component_bom_spec_id,consume_unit,qty_per_unit)VALUES($1,$2,0,'product',$3,$4,'pcs',1)`, schema), outputVersion, outputVariant, f.ProductID, f.BomSpecID); err != nil {
		t.Fatal(err)
	}
	resolved, err := repo.resolveProcessingBOMSpecTargetTx(ctx, tx, portalProcessingOutputIdentity{Canonical: true, ProductID: f.ProductID, BomVersionID: outputVersion, BomSpecID: outputSpec, BomVariantID: outputVariant, InventoryUnit: "盒", OutputGrams: 227}, 1)
	if err != nil {
		t.Fatal(err)
	}
	var lines []map[string]any
	if err = json.Unmarshal([]byte(resolved.MaterialSnapshot), &lines); err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || lines[0]["component_bom_variant_id"] != float64(f.BomVariantID) {
		t.Errorf("missing component variant %d in frozen snapshot: %s", f.BomVariantID, resolved.MaterialSnapshot)
	}
	key := processingComponentKey("finished_product", f.ProductID, 0, f.BomSpecID)
	p := preparedProcessingRequest{SourcesByKey: map[string][]processingAvailabilitySource{key: {{OwnerType: "customer", SourceCustomerID: f.CustomerID, WarehouseCode: "W", AvailableUnits: 1}}}}
	if err = repo.reserveProcessingItemTx(ctx, tx, f.CustomerID, job.ID, job.Items[0].ID, resolved, p); err != nil {
		t.Fatal(err)
	}
	var spec, variant int64
	if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT bom_spec_id,bom_variant_id FROM %s.customer_processing_material_reservations WHERE request_id=$1 AND component_type='finished_product'", schema), job.ID).Scan(&spec, &variant); err != nil || spec != f.BomSpecID || variant != f.BomVariantID {
		t.Fatalf("stored component %d/%d want %d/%d: %v", spec, variant, f.BomSpecID, f.BomVariantID, err)
	}
}
