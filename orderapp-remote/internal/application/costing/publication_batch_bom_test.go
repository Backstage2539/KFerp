package costing

import (
	"context"
	"errors"
	"testing"
)

type countingBOMBatchRepo struct {
	batchRepoFake
	lookups     map[[3]int64]int
	orderChecks int
}

var errUnexpectedBOM = errors.New("unexpected BOM specification")

func (r *countingBOMBatchRepo) ResolveProductBOMSpecIdentity(_ context.Context, parent, spec, variant int64) (ProductBOMSpecIdentity, error) {
	key := [3]int64{parent, spec, variant}
	r.lookups[key]++
	if key != [3]int64{10, 71, 91} {
		return ProductBOMSpecIdentity{}, errUnexpectedBOM
	}
	return ProductBOMSpecIdentity{
		ParentProductID: parent, BomSpecID: spec, BomVariantID: variant, BomID: 51, BomVersionID: 61,
		SpecKey: "bag", SpecName: "227g袋", InventoryUnit: "袋", Active: true, Published: true, MigrationState: "cutover",
	}, nil
}

func (r *countingBOMBatchRepo) ValidateBeanListOrderability(context.Context, PublishBeanListCommand) error {
	r.orderChecks++
	return nil
}

func bomBatchFixture(count int) BeanListBatchCommand {
	cmd := batchFixture(count)
	for i := range cmd.Tables {
		cmd.Tables[i].Config["product_spec_selections"] = []any{map[string]any{
			"parent_product_id": 10, "bom_spec_id": 71, "bom_variant_id": 91, "selection_source": "explicit",
		}}
		var rows []any
		for _, qty := range []int{1, 10, 30} {
			row := namedBatchValidContent()["price_rows"].([]any)[0].(map[string]any)
			row["parent_product_id"], row["bom_spec_id"], row["bom_variant_id"], row["min_qty"] = 10, 71, 91, qty
			rows = append(rows, row)
		}
		cmd.Tables[i].Content["price_rows"] = rows
	}
	return cmd
}

func TestPublishBatchResolvesBOMOncePerTable(t *testing.T) {
	repo := &countingBOMBatchRepo{lookups: map[[3]int64]int{}}
	service := NewService(repo)
	for request := 1; request <= 2; request++ {
		if _, err := service.PublishBeanListBatch(context.Background(), bomBatchFixture(2)); err != nil {
			t.Fatal(err)
		}
		if got := repo.lookups[[3]int64{10, 71, 91}]; got != request*2 || repo.orderChecks != request*2 {
			t.Fatalf("request %d: BOM lookups=%d, orderability checks=%d, want one each per table", request, got, repo.orderChecks)
		}
		for _, cmd := range repo.commands {
			for _, raw := range cmd.Content["price_rows"].([]any) {
				row := raw.(map[string]any)
				if row["bom_spec_snapshot"] == nil || row["inventory_unit"] != "袋" {
					t.Fatalf("missing BOM snapshot: %+v", row)
				}
			}
		}
	}
}

func TestPublishBatchRejectsMismatchedBOMLookup(t *testing.T) {
	for _, field := range []string{"parent_product_id", "bom_spec_id", "bom_variant_id"} {
		t.Run(field, func(t *testing.T) {
			repo := &countingBOMBatchRepo{lookups: map[[3]int64]int{}}
			cmd := bomBatchFixture(1)
			// Historical tables may have price rows without explicit selections.
			delete(cmd.Tables[0].Config, "product_spec_selections")
			rows := cmd.Tables[0].Content["price_rows"].([]any)
			rows[2].(map[string]any)[field] = 222
			_, err := NewService(repo).PublishBeanListBatch(context.Background(), cmd)
			if !errors.Is(err, errUnexpectedBOM) || repo.calls != 0 || len(repo.lookups) != 2 {
				t.Fatalf("err=%v writes=%d BOM lookups=%v", err, repo.calls, repo.lookups)
			}
		})
	}
}
