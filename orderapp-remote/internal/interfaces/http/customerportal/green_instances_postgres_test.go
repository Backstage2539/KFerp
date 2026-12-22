package customerportal

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
	app "orderapp/internal/application/greenbatch"
	pg "orderapp/internal/infrastructure/postgres/greenbatch"
	"testing"
)

type greenObj = map[string]any

func testInstanceMigration(t *testing.T, pool *pgxpool.Pool, schema string, store pg.Store, call func(string, string, any, int, any), photo string) {
	t.Helper()
	ctx := context.Background()
	// Simulate a PR-808 shared table, existing readings and binding.
	_, err := pool.Exec(ctx, "INSERT INTO "+schema+".green_record_tables(id,name,cols) VALUES('old-shed','晒棚','[{\"id\":\"temp\",\"name\":\"温度\",\"kind\":\"number\"}]'); INSERT INTO "+schema+".green_record_rows(table_id,id,vals,actor) VALUES('old-shed','old-row','{\"temp\":0}','tester')")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "UPDATE "+schema+".green_record_tables SET cols=cols || '[{\"id\":\"pic\",\"name\":\"照片\",\"kind\":\"image\",\"deleted\":true}]'::jsonb WHERE id='old-shed'"); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "UPDATE "+schema+".green_record_rows SET vals=vals || jsonb_build_object('pic',$1::text) WHERE table_id='old-shed'", photo); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "INSERT INTO "+schema+".audit_logs(actor,entity_type,action,meta) VALUES ('测量员','green_record_row','save_row',jsonb_build_object('table','old-shed','row','old-row','at',now(),'before','{\"temp\":12}'::jsonb,'after','{\"temp\":0}'::jsonb))"); err != nil {
		t.Fatal(err)
	}
	var oldBatch app.Batch
	cfg, err := store.Config(ctx)
	if err != nil {
		t.Fatal(err)
	}
	call("POST", "/batches", greenObj{"config_version": cfg.Version, "request_id": "historical-yard-with-value"}, 200, &oldBatch)
	if _, err = pool.Exec(ctx, "UPDATE "+schema+".green_batches SET vals=jsonb_set(vals,'{yard}',to_jsonb('旧晒场'::text)) WHERE no=$1", oldBatch.No); err != nil {
		t.Fatal(err)
	}
	for i, f := range cfg.Fields {
		if f.ID == "yard" {
			cfg.Fields[i].TableID = "old-shed"
		}
	}
	if _, err = pool.Exec(ctx, "UPDATE "+schema+".green_batch_config SET config=$1", cfg); err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 2; n++ {
		if err = store.Ensure(ctx); err != nil {
			t.Fatal(err)
		}
	}
	cfg = app.Config{}
	call("GET", "/config", nil, 200, &cfg)
	f, _ := cfg.Active("yard")
	if f.Kind != "table" || f.LegacyKind != "text" || f.TableID != "" {
		t.Fatal(f)
	}
	var templates []app.Table
	call("GET", "/templates", nil, 200, &templates)
	if len(templates) != 1 || templates[0].Name != "晒棚" {
		t.Fatal(templates)
	}
	var old []app.Record
	call("GET", "/tables/old-shed/rows", nil, 200, &old)
	if len(old) != 1 || string(old[0].Values["temp"]) != "0" || string(old[0].Values["pic"]) != "\""+photo+"\"" || len(templates[0].Columns) != 2 || !templates[0].Columns[1].Deleted {
		t.Fatal(old)
	}
	call("PUT", "/batches/"+oldBatch.No, greenObj{"version": oldBatch.Version, "config_version": cfg.Version, "values": greenObj{}}, 200, &oldBatch)
	if string(oldBatch.Values["yard"]) != "\"旧晒场\"" {
		t.Fatal(oldBatch)
	}
	var changes []app.RowCorrection
	call("GET", "/tables/old-shed/rows/old-row/corrections", nil, 200, &changes)
	if len(changes) != 1 || changes[0].Actor != "测量员" || string(changes[0].Before["temp"]) != "12" || string(changes[0].After["temp"]) != "0" {
		t.Fatal(changes)
	}
	call("POST", "/tables/old-shed/rows", greenObj{}, 409, nil)
	call("PUT", "/dimensions/yard/table", greenObj{}, 409, nil)
}
func testGreenInstances(t *testing.T, call func(string, string, any, int, any), photo string, employee func()) {
	t.Helper()
	type obj = greenObj
	var cfg app.Config
	call("GET", "/config", nil, 200, &cfg)
	call("PUT", "/config", app.Change{Version: cfg.Version, Action: "add", Kind: "table", Name: "发酵数据"}, 200, &cfg)
	field := cfg.Fields[len(cfg.Fields)-1].ID
	employee()
	cols := []obj{{"id": "temp", "name": "温度", "kind": "number"}, {"id": "pic", "name": "照片", "kind": "image"}, {"id": "time", "name": "测量时间", "kind": "datetime"}, {"id": "state", "name": "状态", "kind": "select", "options": []string{"翻动", "静置"}}, {"id": "note", "name": "备注", "kind": "text"}}
	template := obj{"id": "ferment", "name": "厌氧发酵", "columns": cols}
	call("POST", "/templates", template, 201, nil)
	call("POST", "/templates", obj{"id": "washed", "name": "常规发酵", "columns": []obj{cols[0]}}, 201, nil)
	row := obj{"id": "first", "values": obj{"temp": 0, "pic": photo, "time": "2026-12-22T12:00", "state": "静置", "note": "第一行"}}
	draft := obj{"template_id": "ferment", "template_version": 1, "rows": []obj{row}}
	newBatch := obj{"request_id": "atomic-table-draft", "config_version": cfg.Version, "tables": obj{field: draft, "yard": draft}}
	var a, b app.Batch
	draft["template_version"] = 6
	call("POST", "/batches", newBatch, 409, nil)
	draft["template_version"] = 1
	call("POST", "/batches", newBatch, 200, &a)
	call("POST", "/batches", newBatch, 200, &a)
	call("POST", "/batches", obj{"request_id": "copied-table-empty", "config_version": cfg.Version, "copy_from": a.No}, 200, &b)
	path := func(no, id string) string { return "/batches/" + no + "/tables/" + id }
	base := path(a.No, field)
	type result struct {
		Table    *app.Table
		Revision int
		Count    int
		Rows     []app.Record
	}
	get := func(url string) result { var s result; call("GET", url, nil, 200, &s); return s }
	first := get(base)
	if first.Count != 1 || string(first.Rows[0].Values["pic"]) != "\""+photo+"\"" {
		t.Fatal(first)
	}
	if copy := get(path(b.No, field)); copy.Table != nil || copy.Count != 0 {
		t.Fatal(copy)
	}
	call("PUT", path(b.No, field), obj{"template_id": "washed", "template_version": 1, "revision": 0}, 200, nil)
	call("POST", base+"/rows", obj{"id": "second", "schema_version": first.Table.Version, "values": obj{"temp": 24.5}}, 201, nil)
	change := obj{"template_id": "washed", "template_version": 1, "revision": first.Revision, "clear": true}
	call("PUT", base, change, 409, nil)
	next := get(base)
	if next.Count != 2 {
		t.Fatal(next)
	}
	edit := obj{"schema_version": first.Table.Version, "version": 1, "values": obj{"temp": 25}}
	call("PUT", base+"/rows/second", edit, 200, nil)
	call("PUT", base+"/rows/second", edit, 409, nil)
	change["revision"] = next.Revision
	call("PUT", base, change, 409, nil)
	next = get(base)
	if next.Count != 2 || string(next.Rows[0].Values["temp"]) != "25" {
		t.Fatal(next)
	}
	change["revision"] = next.Revision
	change["clear"] = false
	call("PUT", base, change, 400, nil)
	change["clear"] = true
	call("PUT", base, change, 200, nil)
	switched := get(base)
	if switched.Count != 0 || switched.Table.Name != "常规发酵" {
		t.Fatal(switched)
	}
	call("POST", base+"/rows", obj{"id": "stale", "schema_version": first.Table.Version, "values": obj{"temp": 50}}, 409, nil)
	change["template_id"] = "ferment"
	change["revision"] = switched.Revision
	call("PUT", base, change, 200, nil)
	if get(base).Count != 0 || get(path(a.No, "yard")).Count != 1 || get(path(b.No, field)).Table.Name != "常规发酵" {
		t.Fatal("switch isolation")
	}
	call("GET", "/tables/"+first.Table.ID+"/rows", nil, 404, nil)
	call("GET", "/templates/"+first.Table.ID, nil, 404, nil)
	template["version"] = 1
	cols[0]["kind"] = "text"
	call("PUT", "/templates/ferment", template, 400, nil)
	cols[0]["kind"] = "number"
	cols[0]["deleted"] = true
	call("PUT", "/templates/ferment", template, 200, nil)
	template["version"] = 2
	cols[0]["deleted"] = false
	cols[0]["name"] = "液温"
	call("PUT", "/templates/ferment", template, 200, nil)
	if get(path(a.No, "yard")).Table.Columns[0].Name != "温度" {
		t.Fatal("instance schema changed")
	}
}
