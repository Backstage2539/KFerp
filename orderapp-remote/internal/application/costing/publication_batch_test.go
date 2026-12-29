package costing

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

type batchRepoFake struct {
	fakeRepo
	calls    int
	commands []PublishBeanListCommand
}

func (r *batchRepoFake) SaveBeanListBatch(_ context.Context, commands []PublishBeanListCommand, publish bool) ([]BeanListPublication, error) {
	r.calls++
	r.commands = commands
	rows := make([]BeanListPublication, len(commands))
	for i, cmd := range commands {
		rows[i] = BeanListPublication{ID: int64(i + 1), Version: cmd.Version, Config: cmd.Config, Content: cmd.Content}
	}
	return rows, nil
}

func batchFixture(count int) BeanListBatchCommand {
	cmd := BeanListBatchCommand{PublishBeanListCommand: PublishBeanListCommand{ListType: "commercial", Version: "V3.0.6", OwnerType: "official"}, DefaultTableKey: "table-1"}
	for i := 1; i <= count; i++ {
		cmd.Tables = append(cmd.Tables, BeanListBatchTable{Key: fmt.Sprintf("table-%d", i), Name: fmt.Sprintf("规格%d价格表", i), Config: map[string]any{}, Content: namedBatchValidContent()})
	}
	return cmd
}

func TestBeanListBatchNamesDefaultAndAtomicValidation(t *testing.T) {
	for _, count := range []int{1, 2, 4} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			r := &batchRepoFake{}
			cmd := batchFixture(count)
			cmd.Tables[0].Name = "  227g价格表  "
			result, err := NewService(r).SaveBeanListDraftBatch(context.Background(), cmd)
			if err != nil {
				t.Fatal(err)
			}
			if r.calls != 1 || len(result.Tables) != count {
				t.Fatalf("batch=%+v calls=%d", result, r.calls)
			}
			for i, c := range r.commands {
				meta := BeanListBatchMetadata(c.Config)
				if c.Version != "V3.0.6" || meta.TableKey != fmt.Sprintf("table-%d", i+1) || meta.IsDefaultTable != (i == 0) {
					t.Fatalf("command=%+v meta=%+v", c, meta)
				}
			}
			if BeanListBatchMetadata(r.commands[0].Config).TableName != "227g价格表" {
				t.Fatal("name not trimmed")
			}
		})
	}
	for _, kind := range []string{"empty", "duplicate", "no-default", "duplicate-key", "no-tables", "invalid-last"} {
		t.Run(kind, func(t *testing.T) {
			r := &batchRepoFake{}
			cmd := batchFixture(3)
			switch kind {
			case "empty":
				cmd.Tables[1].Name = " "
			case "duplicate":
				cmd.Tables[1].Name = " " + cmd.Tables[0].Name + " "
			case "no-default":
				cmd.DefaultTableKey = "missing"
			case "duplicate-key":
				cmd.Tables[1].Key = cmd.Tables[0].Key
			case "no-tables":
				cmd.Tables = nil
			case "invalid-last":
				cmd.Tables[2].Config = map[string]any{"product_spec_selections": []any{map[string]any{"sku_id": -1}}}
			}
			_, err := NewService(r).SaveBeanListDraftBatch(context.Background(), cmd)
			if err == nil || r.calls != 0 {
				t.Fatalf("err=%v calls=%d", err, r.calls)
			}
		})
	}
}

func TestBeanListBatchRejectsEmptyPublishedTableAndDoesNotMutateInput(t *testing.T) {
	r := &batchRepoFake{}
	cmd := batchFixture(2)
	cmd.Tables[1].Content = map[string]any{}
	_, err := NewService(r).PublishBeanListBatch(context.Background(), cmd)
	if err == nil || !strings.Contains(err.Error(), "规格2价格表") || r.calls != 0 {
		t.Fatalf("err=%v calls=%d", err, r.calls)
	}
	if _, ok := cmd.Tables[0].Config["publication_batch"]; ok {
		t.Fatal("input was mutated")
	}
}

func TestNamedPublicationPDFFilenameAndMetadata(t *testing.T) {
	row := BeanListPublication{ID: 23, ListType: "commercial", Version: "V3.0.6", Config: map[string]any{"publication_batch": map[string]any{"release_id": "batch-1", "table_key": "a", "table_name": "227g价格表", "is_default_table": true, "direct_ship_enabled": true}}}
	if got := beanListPublicationPDFFilename(row); !strings.Contains(got, "227g价格表") || !strings.Contains(got, "V3.0.6") {
		t.Fatalf("filename=%s", got)
	}
	meta := BeanListBatchMetadata(row.Config)
	if meta.ReleaseID != "batch-1" || !meta.IsDefaultTable || !meta.DirectShipEnabled {
		t.Fatalf("meta=%+v", meta)
	}
}

func TestPublishBeanListBatchFreezesDirectShipFlag(t *testing.T) {
	r := &batchRepoFake{}
	cmd := batchFixture(1)
	cmd.Tables[0].DirectShipEnabled = true
	result, err := NewService(r).PublishBeanListBatch(context.Background(), cmd)
	if err != nil {
		t.Fatalf("PublishBeanListBatch: %v", err)
	}
	if len(result.Tables) != 1 || !result.Tables[0].PublicationTableMetadata.DirectShipEnabled {
		t.Fatalf("direct ship metadata not frozen: %#v", result.Tables)
	}
}

func TestNamedPublicationPDFCacheIdentityDoesNotCollideWithinVersion(t *testing.T) {
	keys := map[string]bool{}
	for _, id := range []int64{1, 2, 3} {
		key := beanListPublicationPDFCacheKey(BeanListPublication{ID: id, Version: "V3.0.6"})
		if keys[key] {
			t.Fatal("PDF cache collision")
		}
		keys[key] = true
	}
}

func TestBeanListBatchRejectsRowsWithoutPrices(t *testing.T) {
	r := &batchRepoFake{}
	cmd := batchFixture(1)
	cmd.Tables[0].Content = map[string]any{"groups": []any{map[string]any{"items": []any{map[string]any{"product_id": 10, "name": "无价商品"}}}}, "price_rows": []any{map[string]any{"product_id": 10}}}
	if _, err := NewService(r).PublishBeanListBatch(context.Background(), cmd); err == nil || r.calls != 0 {
		t.Fatalf("unpriced table published: calls=%d err=%v", r.calls, err)
	}
}

func namedBatchValidContent() map[string]any {
	return map[string]any{"price_rows": []any{map[string]any{
		"product_id": 10, "final_unit_price": 30, "fixed_unit_price": 30, "price_unit": "袋", "inventory_unit": "袋", "inventory_conversion_json": map[string]any{"袋": map[string]any{"袋": 1}},
		"group_snapshot": map[string]any{"name": "咖啡豆"}, "group_source": "product_catalog", "pricing_mode": "fixed_price", "pricing_mode_source": "product", "cost_source_snapshot": map[string]any{"source": "fixed_price"}, "customer_reference_snapshot": map[string]any{}, "manual_adjusted": false,
	}}}
}
func TestBeanListBatchPublishesOneTwoAndManyTables(t *testing.T) {
	for _, count := range []int{1, 2, 4} {
		repo := &batchRepoFake{}
		result, err := NewService(repo).PublishBeanListBatch(context.Background(), batchFixture(count))
		if err != nil || len(result.Tables) != count || repo.calls != 1 {
			t.Fatalf("count=%d result=%+v err=%v", count, result, err)
		}
	}
}

func TestSingleTablePublicationPreservesRequestedDefaultAndValidation(t *testing.T) {
	for _, tc := range []struct {
		name                      string
		count                     int
		def                       string
		draft, invalid, wantError bool
	}{
		{"non-default", 1, "table-2", false, false, false},
		{"invalid price", 1, "table-1", false, true, true},
		{"multiple tables", 2, "table-1", false, false, true},
		{"no default", 1, " ", false, false, true},
		{"draft remains a batch", 1, "table-1", true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := batchFixture(tc.count)
			cmd.DefaultTableKey = tc.def
			if err := json.Unmarshal([]byte(`{"single_table":true}`), &cmd); err != nil {
				t.Fatal(err)
			}
			cmd.Tables[0].Config["publication_batch"] = map[string]any{"table_key": "forged", "single_table": false}
			if tc.invalid {
				cmd.Tables[0].Content["price_rows"].([]any)[0].(map[string]any)["final_unit_price"] = 0
			}
			r := &batchRepoFake{}
			s := NewService(r)
			var err error
			if tc.draft {
				_, err = s.SaveBeanListDraftBatch(context.Background(), cmd)
			} else {
				_, err = s.PublishBeanListBatch(context.Background(), cmd)
			}
			if tc.wantError {
				if err == nil || r.calls != 0 {
					t.Fatalf("error=%v writes=%d", err, r.calls)
				}
				return
			}
			if err != nil || len(r.commands) != 1 {
				t.Fatalf("err=%v commands=%d", err, len(r.commands))
			}
			meta := r.commands[0].Config["publication_batch"].(map[string]any)
			if meta["single_table"] != true || meta["default_table_key"] != tc.def || meta["is_default_table"] != false || meta["table_key"] != "table-1" {
				t.Fatalf("metadata=%+v", meta)
			}
		})
	}
}
