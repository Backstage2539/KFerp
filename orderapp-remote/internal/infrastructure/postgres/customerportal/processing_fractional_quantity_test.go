package customerportal

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	app "orderapp/internal/application/customerportal"
)

func TestHalfKilogramProcessingPersistsExactDemandAndMaterial(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerPortalTestDB(t)
	f := seedPortalProcessingBOMSpecFixture(t, ctx, pool, schema)
	ensureProcessingReadFixtures(t, ctx, pool, schema)
	repo := NewRepository(pool, schema)
	cmd := app.CreateProcessingRequestCommand{CustomerID: f.CustomerID, IdempotencyKey: "fractional-kg", CreatedByMiniUserID: 600}
	if err := json.Unmarshal([]byte(fmt.Sprintf(`[{"product_id":%d,"bom_spec_id":%d,"qty":0.5}]`, f.ProductID, f.BomSpecID)), &cmd.Items); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.PreviewProcessingRequest(ctx, cmd); err == nil {
		t.Fatal("half a bag accepted")
	}
	for _, sql := range []string{
		"UPDATE %s.production_bom_version_variants SET inventory_unit='kg' WHERE id=$1",
		"UPDATE %s.production_bom_version_items SET consume_unit='ratio_pct',ratio_pct=100 WHERE variant_id=$1 AND material_id=" + fmt.Sprint(f.BeanID),
		"DELETE FROM %s.production_bom_version_items WHERE variant_id=$1 AND material_id=" + fmt.Sprint(f.BagID),
	} {
		if _, err := pool.Exec(ctx, fmt.Sprintf(sql, schema), f.BomVariantID); err != nil {
			t.Fatal(err)
		}
	}
	// The producible limit must stay the same when only the preview quantity changes.
	if _, err := pool.Exec(ctx, fmt.Sprintf("UPDATE %s.production_bom_version_variants SET material_loss_rate=0.15 WHERE id=$1", schema), f.BomVariantID); err != nil {
		t.Fatal(err)
	}
	cmd.Items[0].Qty = .001
	small, err := repo.PreviewProcessingRequest(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Items[0].Qty = 1
	large, err := repo.PreviewProcessingRequest(ctx, cmd)
	if err != nil || small.Items[0].MaxProducibleQty != large.Items[0].MaxProducibleQty {
		t.Fatalf("available roast depends on preview size: %v vs %v (%v)", small.Items[0].MaxProducibleQty, large.Items[0].MaxProducibleQty, err)
	}
	if _, err = pool.Exec(ctx, fmt.Sprintf("UPDATE %s.production_bom_version_variants SET material_loss_rate=0 WHERE id=$1", schema), f.BomVariantID); err != nil {
		t.Fatal(err)
	}
	cmd.Items[0].Qty = .5
	preview, err := repo.PreviewProcessingRequest(ctx, cmd)
	if err != nil || !preview.CanSubmit || len(preview.Items) != 1 || preview.Items[0].NeedG != 500 {
		t.Fatalf("preview=%+v error=%v", preview, err)
	}
	assertPortalProcessingMaterialNeed(t, preview.Materials, f.BeanID, 500, 0)
	created, err := repo.CreateProcessingRequest(ctx, cmd)
	if err != nil || created.RequestedQty != 0.5 || created.TargetQty != 0.5 {
		t.Fatalf("created=%+v error=%v", created, err)
	}
	var amount float64
	var grams int64
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT target_qty,need_g FROM %s.customer_processing_production_demands WHERE request_item_id=$1", schema), created.Items[0].ID).Scan(&amount, &grams); err != nil || amount != 0.5 || grams != 500 {
		t.Fatalf("stored %v / %dg, %v", amount, grams, err)
	}
	replay, err := repo.CreateProcessingRequest(ctx, cmd)
	if err != nil || replay.ID != created.ID {
		t.Fatalf("replay %+v %v", replay, err)
	}
	increased, err := repo.IncreaseProcessingRequest(ctx, app.ProcessingIncreaseCommand{CustomerID: f.CustomerID, RequestID: created.ID, ItemID: created.Items[0].ID, ExpectedQty: 0.5, Qty: 0.75, IdempotencyKey: "increase-grams", Operator: "测试员"})
	if err != nil || increased.Items[0].Qty != .75 || increased.Items[0].MaterialReservedG != 750 {
		t.Fatalf("increased %+v %v", increased.Items, err)
	}
}
