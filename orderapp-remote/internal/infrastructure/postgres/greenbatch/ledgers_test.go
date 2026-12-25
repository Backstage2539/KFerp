package greenbatch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xuri/excelize/v2"
	"image"
	"image/png"
	app "orderapp/internal/application/greenbatch"
	"os"
	"slices"
	"testing"
	"time"
)

func TestIsolatedExternalLedgerExportAndCursor(t *testing.T) {
	dsn := os.Getenv("ORDERAPP_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("needs isolated postgres")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	base := New(pool, fmt.Sprintf("test_ledger_%d", time.Now().UnixNano()))
	var stores []Store
	for _, id := range []int64{1, 2} {
		s, err := base.External(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Exec(ctx, "DROP SCHEMA "+s.schema+" CASCADE")
		stores = append(stores, s)
	}
	a, b := stores[0], stores[1]
	cfg, err := a.Config(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err = a.Change(ctx, "tester", app.Change{Action: "quick_filters", Version: cfg.Version, QuickFiltersVersion: 1, Fields: []string{"farmer", "rack"}})
	if err != nil {
		t.Fatal(err)
	}
	enabled := true
	cfg, err = a.Change(ctx, "tester", app.Change{Action: "field", ID: "rack", Multiple: &enabled, Version: cfg.Version})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err = a.Change(ctx, "tester", app.Change{Action: "rule", Rule: []app.RulePart{{Field: "rack", Code: "B"}}, Version: cfg.Version})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err = a.Change(ctx, "tester", app.Change{Action: "add", Kind: "table", Name: "发酵数据", Version: cfg.Version})
	if err != nil {
		t.Fatal(err)
	}
	field := cfg.Fields[len(cfg.Fields)-1].ID
	tmpl, err := a.SaveTable(ctx, "tester", app.Table{ID: "fermentation", Name: "温度", Columns: []app.Column{{ID: "temp", Name: "液温", Kind: "number"}, {ID: "proof", Name: "照片", Kind: "image"}}}, true)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	imageID, err := a.AddPhoto(ctx, "tester", "image/png", buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = b.Photo(ctx, imageID); !errors.Is(err, app.ErrMissing) {
		t.Fatal("foreign photo", err)
	}
	rawID, _ := json.Marshal(imageID)
	var batches []app.Batch
	for i := 0; i < 18; i++ {
		cmd := app.Save{RequestID: fmt.Sprintf("request-%03d", i), ConfigVersion: cfg.Version, Batch: app.Batch{Values: map[string]json.RawMessage{"rack": []byte(`["3","1","2"]`), "photo": rawID}}}
		if i < 2 {
			cmd.Tables = map[string]app.DraftTable{field: {TemplateID: tmpl.ID, TemplateVersion: tmpl.Version, Rows: []app.Record{{ID: "reading", Values: map[string]json.RawMessage{"temp": []byte(fmt.Sprint(25 + i)), "proof": rawID}}}}}
		}
		batch, err := a.Save(ctx, "tester", 1, "", cmd)
		if err != nil {
			t.Fatal(err)
		}
		batches = append(batches, batch)
	}
	if batches[0].No != "B1+2+3-01" || batches[1].No != "B1+2+3-02" {
		t.Fatal(batches[:2])
	}
	if _, err := b.Get(ctx, batches[0].No); !errors.Is(err, app.ErrMissing) {
		t.Fatal("foreign batch", err)
	}
	if other, _ := b.Config(ctx); len(other.Rule) != 0 || len(other.Fields) != 14 {
		t.Fatal("foreign config")
	}
	if tables, _ := b.Tables(ctx, "template"); len(tables) != 0 {
		t.Fatal("foreign templates")
	}
	configB, err := b.Config(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if configB.QuickFiltersVersion != 1 || !slices.Equal(configB.QuickFilters, []string{"variety", "process", "rack"}) {
		t.Fatal("another external ledger inherited custom shortcuts")
	}
	// A legacy client editing fields and numbering settings must not overwrite shortcuts.
	if after, err := a.Config(ctx); err != nil || after.QuickFiltersVersion != 2 || !slices.Equal(after.QuickFilters, []string{"farmer", "rack"}) {
		t.Fatal("lost custom shortcuts after config changes", err)
	}
	configB, err = b.Change(ctx, "B", app.Change{Action: "field", ID: "rack", Multiple: &enabled, Version: configB.Version})
	if err != nil {
		t.Fatal(err)
	}
	configB, err = b.Change(ctx, "B", app.Change{Action: "rule", Rule: []app.RulePart{{Field: "rack", Code: "B"}}, Version: configB.Version})
	if err != nil {
		t.Fatal(err)
	}
	other, err := b.Save(ctx, "B", 2, "", app.Save{RequestID: "external-b-1", ConfigVersion: configB.Version, Batch: app.Batch{Values: map[string]json.RawMessage{"rack": []byte(`["2","3","1"]`)}}})
	if err != nil || other.No != batches[0].No {
		t.Fatalf("independent sequence: %s %v", other.No, err)
	}
	if page, err := b.Query(ctx, app.BatchQuery{}); err != nil || len(page.Rows) != 1 || len(page.Rows[0].FilledTableFields) != 0 {
		t.Fatal("same batch number inherited another ledger's readings", page, err)
	}
	data, err := b.Export(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	otherBook, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	r, err := otherBook.GetRows("批次总表")
	if err != nil || len(otherBook.GetSheetList()) != 1 || len(r) != 2 {
		t.Fatal("wrong ledger export", err)
	}
	otherBook.Close()

	for _, query := range []app.BatchQuery{{Search: "25"}, {Search: "B1+2+3-01", Filters: map[string]string{"rack": "1"}}} {
		page, err := a.Query(ctx, query)
		if err != nil || len(page.Rows) != 1 || page.Rows[0].No != batches[0].No {
			t.Fatalf("search: %v %v", page, err)
		}
	}
	for _, sort := range []string{"created", "updated"} {
		for _, order := range []string{"asc", "desc"} {
			q := app.BatchQuery{Sort: sort, Order: order, Filters: map[string]string{"rack": "1"}}
			seen := map[string]bool{}
			for _, limit := range []int{10, 5, 3} {
				page, err := a.Query(ctx, q)
				if err != nil || len(page.Rows) != limit {
					t.Fatalf("page: %d %v", len(page.Rows), err)
				}
				for _, batch := range page.Rows {
					var want []string
					if batch.No == batches[0].No || batch.No == batches[1].No {
						want = []string{field}
					}
					if !slices.Equal(batch.FilledTableFields, want) {
						t.Fatal("wrong table milestone in paginated list", batch.No, batch.FilledTableFields)
					}
					if seen[batch.No] {
						t.Fatal("duplicate")
					}
					seen[batch.No] = true
				}
				q.Cursor = page.Next
			}
			if q.Cursor != "" {
				t.Fatal("extra page")
			}
		}
	}
	page, err := a.Query(ctx, app.BatchQuery{Filters: map[string]string{"rack": "10"}})
	if err != nil || len(page.Rows) != 0 {
		t.Fatal(page, err)
	}
	if err = a.Delete(ctx, "tester", batches[17].No, 1); err != nil {
		t.Fatal(err)
	}
	for _, photos := range []bool{false, true} {
		data, err := a.Export(ctx, photos)
		if err != nil {
			t.Fatal(err)
		}
		f, err := excelize.OpenReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		sheets := f.GetSheetList()
		if len(sheets) != 3 {
			t.Fatal(sheets)
		}
		rows, _ := f.GetRows(sheets[0])
		if len(rows) != 18 {
			t.Fatal("active rows", len(rows))
		}
		for i, sheet := range sheets[1:] {
			r, _ := f.GetRows(sheet)
			if len(r) != 2 || r[1][0] != batches[i].No || r[1][3] != fmt.Sprint(25+i) {
				t.Fatal(sheet, r)
			}
			pics, err := f.GetPictures(sheet, "E2")
			if err != nil || (len(pics) > 0) != photos {
				t.Fatal("pictures", photos, len(pics), err)
			}
		}
		f.Close()
	}
}
