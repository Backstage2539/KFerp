package customerportal

import (
	"context"
	"fmt"
	"testing"

	app "orderapp/internal/application/customerportal"
)

func TestRoastPackagingUsesActiveCapacity(t *testing.T) {
	pool, schema, cmd := seedRoastExample(t)
	ctx := context.Background()
	repo := NewRepository(pool, schema)
	exec := func(q string) {
		t.Helper()
		if _, err := pool.Exec(ctx, fmt.Sprintf(q, schema)); err != nil {
			t.Fatal(err)
		}
	}
	// The 227 g retail pack consumes 230 g of roasted beans per bag.
	exec(`UPDATE %[1]s.production_bom_version_items SET material_loss_rate=.18 WHERE version_id IN
 (SELECT bom_version_id FROM %[1]s.production_bom_output_bindings b JOIN %[1]s.materials m ON b.output_id=m.id WHERE b.output_type='material' AND m.name='咖啡烘焙');
 UPDATE %[1]s.production_bom_version_items i SET qty_per_unit=.230 FROM %[1]s.production_bom_version_variants v, %[1]s.materials m
 WHERE v.id=i.variant_id AND m.id=i.material_id AND m.is_semi_finished AND v.bom_spec_id=(SELECT id FROM %[1]s.production_bom_specs WHERE spec_key='bag-227')`)
	types, err := repo.ListProcessingWorkOrderTypesForCustomer(ctx, cmd.CustomerID)
	if err != nil {
		t.Fatal(err)
	}
	selected := cmd.RoastBatch.Lines[1].TypeID
	for _, spec := range types {
		if spec.ID == selected {
			cmd.WorkOrderTypeID, cmd.TypeVersionID, cmd.BomSpecID = spec.ID, spec.VersionID, spec.BomSpecID
		}
	}
	cmd.RoastBatch = &app.RoastInput{Custom: true, InputG: 14000, Lines: []app.RoastChoice{{TypeID: selected, Fill: true}}}
	preview, err := repo.PreviewProcessingRequest(ctx, cmd)
	b := preview.RoastBatch
	if err != nil || !preview.CanSubmit || b == nil || b.OutputG != 11480 || b.RemainingG != 210 || len(b.Lines) != 1 || b.Lines[0].Qty != 49 || b.Lines[0].UsedG != 11270 {
		t.Fatalf("14 kg allocation: %+v %v", b, err)
	}
	cmd.RoastBatch.Revision = b.Revision
	exec(`UPDATE %s.manufacturing_workstation_capacities SET status='inactive' WHERE code='熟豆分装'`)
	preview, err = repo.PreviewProcessingRequest(ctx, cmd)
	if err != nil || preview.CanSubmit || preview.RoastBatch == nil || preview.RoastBatch.Error == "" {
		t.Fatalf("inactive packing capacity: %+v %v", preview.RoastBatch, err)
	}
	if _, err := repo.CreateProcessingRequest(ctx, cmd); err == nil {
		t.Fatal("submitted with inactive packing capacity")
	}
	exec(`UPDATE %s.manufacturing_workstation_capacities SET status='active' WHERE code='熟豆分装'`)
	job, err := repo.CreateProcessingRequest(ctx, cmd)
	if err != nil || len(job.Items) != 1 || job.Items[0].Qty != 49 || job.Items[0].BomSpecID != cmd.BomSpecID {
		t.Fatalf("14 kg request: %+v %v", job.Items, err)
	}
}
