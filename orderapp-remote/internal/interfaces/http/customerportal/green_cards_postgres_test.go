package customerportal

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/url"
	app "orderapp/internal/application/greenbatch"
	pg "orderapp/internal/infrastructure/postgres/greenbatch"
	"strings"
	"testing"
)

func testGreenCards(t *testing.T, call func(string, string, any, int, any)) {
	t.Helper()
	var cfg app.Config
	call("GET", "/settings", nil, 200, &cfg)
	apply := func(ch app.Change) { ch.Version = cfg.Version; call("PUT", "/config", ch, 200, &cfg) }
	apply(app.Change{Action: "rename_group", ID: "加工与干燥", Name: "处理记录"})
	apply(app.Change{Action: "field", ID: "rack", Group: "入库记录", Code: "B", Color: "#ABCDEF"})
	apply(app.Change{Action: "rule", Rule: []app.RulePart{{Field: "variety"}, {Field: "process"}, {Field: "rack", Kind: "range"}, {Field: "quantity", Kind: "number"}, {Field: "fruit_date", Kind: "date", Format: "YMD"}}})
	f, _ := cfg.Active("rack")
	if f.Group != "入库记录" || f.Color != "#ABCDEF" {
		t.Fatal(f)
	}
	call("POST", "/tags", app.TagChange{Field: "process", Name: "露天"}, 400, nil)
	call("POST", "/tags", app.TagChange{Field: "yard", Name: "33F"}, 200, nil)
	previousRule := append([]app.RulePart(nil), cfg.Rule...)
	apply(app.Change{Action: "rule", Rule: []app.RulePart{{Field: "yard", Code: "Y"}}})
	var yard app.Batch
	call("POST", "/batches", map[string]any{"config_version": cfg.Version, "request_id": "yard-direct", "values": map[string]string{"yard": "33F"}}, 200, &yard)
	if yard.No != "Y33F-01" {
		t.Fatal(yard.No)
	}
	apply(app.Change{Action: "field", ID: "yard", ValueMode: "tag"})
	call("POST", "/tags", app.TagChange{Field: "yard", Name: "03f", Code: "ZZ"}, 200, nil)
	issueYard := func(requestID string) string {
		var b app.Batch
		call("POST", "/batches", map[string]any{"config_version": cfg.Version, "request_id": requestID, "values": map[string]string{"yard": "03f"}}, 200, &b)
		return b.No
	}
	originalNo := issueYard("yard-tag-mode")
	apply(app.Change{Action: "field", ID: "yard", ValueMode: "value"})
	if next := issueYard("yard-value-mode"); originalNo != "YZZ-01" || next != "Y03f-02" {
		t.Fatal("yard tag identity and literal", originalNo, next)
	}
	var original app.Batch
	call("GET", "/batches/"+originalNo, nil, 200, &original)
	if original.No != originalNo {
		t.Fatal(original.No)
	}
	apply(app.Change{Action: "rule", Rule: previousRule})
	call("POST", "/tags", app.TagChange{Field: "rack", Name: "101"}, 400, nil)
	var t1, t2 app.Tag
	for _, out := range []*app.Tag{&t1, &t2} {
		call("POST", "/tags", app.TagChange{Field: "rack", Name: "2f"}, 200, out)
	}
	if t1.ID != t2.ID || t1.Code != "" {
		t.Fatal(t1, t2)
	}
	var candidates []app.Tag
	call("GET", "/tags?field=rack", nil, 200, &candidates)
	if len(candidates) != 1 || candidates[0].Name != "2f" {
		t.Fatal(candidates)
	}
	values := map[string]any{"variety": "黄波旁", "process": "水洗", "rack": "2f", "quantity": 125.5, "fruit_date": "2026-03-07"}
	cmd := map[string]any{"config_version": cfg.Version, "values": values, "request_id": "cards-number-1"}
	var preview struct{ No string }
	var b app.Batch
	for i, want := range []string{"VB-PW-B2f-Q125.5-D260307-01", "VB-PW-B2f-Q130-D260307-02"} {
		cmd["request_id"] = fmt.Sprintf("cards-number-%d", i)
		if i == 1 {
			values["quantity"] = 130
		}
		call("POST", "/preview", cmd, 200, &preview)
		call("POST", "/batches", cmd, 200, &b)
		call("POST", "/batches", cmd, 200, &b)
		if b.No != want || b.No != preview.No {
			t.Fatal(b.No, preview)
		}
	}
	for _, field := range []string{"rack", "quantity", "fruit_date"} {
		delete(values, field)
	}
	cmd["request_id"] = "cards-partial"
	call("POST", "/batches", cmd, 200, &b)
	if b.No != "VB-PW-01" {
		t.Fatal(b.No)
	}
	no := b.No
	values["rack"] = "32"
	cmd["version"] = b.Version
	call("PUT", "/batches/"+url.PathEscape(no), cmd, 200, &b)
	if b.No != no || len(b.Corrections) != 1 || b.Corrections[0].After != "32" {
		t.Fatal(b)
	}
	cmd["values"] = map[string]any{}
	cmd["request_id"] = "cards-blank-number"
	call("POST", "/preview", cmd, 200, &preview)
	call("POST", "/batches", cmd, 200, &b)
	if !strings.HasPrefix(b.No, "GB-") || b.No != preview.No {
		t.Fatal(b.No, preview)
	}
	for _, v := range []string{"1", "100"} {
		cmd["values"] = map[string]any{"rack": v}
		call("POST", "/preview", cmd, 200, &preview)
		if preview.No != "B"+v+"-01" {
			t.Fatal(preview)
		}
	}
	cmd["values"] = map[string]any{"rack": "032"}
	call("POST", "/preview", cmd, 400, nil)
	call("POST", "/tags", app.TagChange{Field: "rack", Name: "032"}, 200, nil)
	call("POST", "/preview", cmd, 200, &preview)
	if preview.No != "B032-01" {
		t.Fatal(preview)
	}
	cmd["values"] = map[string]any{"quantity": 0}
	call("POST", "/preview", cmd, 200, &preview)
	if preview.No != "Q0-01" {
		t.Fatal(preview)
	}
}

// Recreate the preceding release's text rack, tag identity and issued series.
func testGreenRackUpgrade(t *testing.T, pool *pgxpool.Pool, schema string, store pg.Store) {
	t.Helper()
	ctx := context.Background()
	cfg, err := store.Config(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Groups = nil
	for i := range cfg.Fields {
		if cfg.Fields[i].ID == "rack" {
			cfg.Fields[i].Kind = "text"
		}
	}
	cfg.TagFields = append(cfg.TagFields, "rack")
	cfg.Rule = []app.RulePart{{Field: "rack", Code: "R"}}
	if _, err = pool.Exec(ctx, "UPDATE "+schema+".green_batch_config SET config=$1", cfg); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err = pool.QueryRow(ctx, "UPDATE "+schema+".green_batch_tags SET code='TEN' WHERE field_id='rack' AND name='10' RETURNING id").Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "INSERT INTO "+schema+".green_batch_series VALUES($1,8)", []int64{id}); err != nil {
		t.Fatal(err)
	}
	if err = store.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	cfg, err = store.Config(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Rule[0].Kind != "range" || cfg.Rule[0].Code != "R" {
		t.Fatal(cfg.Rule)
	}
	var cmd app.Save
	cmd.ConfigVersion = cfg.Version
	cmd.RequestID = "rack-upgrade-test"
	cmd.Values = map[string]json.RawMessage{"rack": json.RawMessage(`"10"`)}
	b, err := store.Save(ctx, "tester", 3, "", cmd)
	if err != nil || b.No != "R10-09" || b.Issued[0].Tag.ID != id {
		t.Fatal(b.No, err)
	}
}
