package customerportal

import (
	"context"
	"fmt"
	"sort"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	app "orderapp/internal/application/greenbatch"
	pg "orderapp/internal/infrastructure/postgres/greenbatch"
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
	// An older installation kept only the last editor on the row itself.
	_, err = pool.Exec(ctx, "INSERT INTO "+schema+".green_record_rows(table_id,id,vals,actor,version) VALUES('old-shed','recovered','{}','更正员工',2),('old-shed','unknown','{}','更正员工',3)")
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, "INSERT INTO "+schema+".audit_logs(actor,entity_type,action,meta) VALUES('录入员工','green_record_row','save_row',jsonb_build_object('table','old-shed','row','recovered','at',now()-interval '1 hour','before',null))")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err = store.Ensure(ctx); err != nil {
			t.Fatal(err)
		}
	}
	old = nil
	call("GET", "/tables/old-shed/rows", nil, 200, &old)
	if len(old) != 3 || old[0].RowNo != 3 || old[0].CreatedAt != nil || old[0].CreatedBy != "" ||
		old[1].RowNo != 2 || old[1].CreatedAt == nil || !old[1].CreatedAt.Before(old[1].UpdatedAt) || old[1].CreatedBy != "录入员工" ||
		old[2].RowNo != 1 || old[2].CreatedAt == nil || !old[2].CreatedAt.Equal(old[2].UpdatedAt) || old[2].CreatedBy != "tester" {
		t.Fatal("legacy creation metadata", old)
	}
	call("POST", "/tables/old-shed/rows", greenObj{}, 409, nil)
	call("PUT", "/dimensions/yard/table", greenObj{}, 409, nil)
}
func testGreenInstances(t *testing.T, store pg.Store, call func(string, string, any, int, any), photo string, employee func()) {
	t.Helper()
	type obj = greenObj
	var cfg app.Config
	call("GET", "/config", nil, 200, &cfg)
	call("PUT", "/config", app.Change{Version: cfg.Version, Action: "add", Kind: "table", Name: "发酵数据"}, 200, &cfg)
	field := cfg.Fields[len(cfg.Fields)-1].ID
	employee()
	cols := []obj{{"id": "temp", "name": "温度", "kind": "number"}, {"id": "pic", "name": "照片", "kind": "image"}, {"id": "time", "name": "测量时间", "kind": "datetime"}, {"id": "state", "name": "状态", "kind": "select", "options": []string{"翻动", "静置"}}, {"id": "note", "name": "备注", "kind": "text"}}
	templateOrder := []string{":row", "note", "pic", "time", "state", "temp", ":time", ":actor"}
	draftOrder := []string{":row", "temp", "note", "time", "pic", "state", ":actor", ":time"}
	template := obj{"id": "ferment", "name": "厌氧发酵", "columns": cols, "column_order": templateOrder}
	call("POST", "/templates", template, 201, nil)
	delete(template, "column_order") // Older template editors omit the display order.
	call("POST", "/templates", obj{"id": "washed", "name": "常规发酵", "columns": []obj{cols[0]}}, 201, nil)
	row := obj{"id": "first", "row_no": 999, "created_at": "2000-01-01T00:00:00Z", "created_by": "冒名", "values": obj{"temp": 0, "pic": photo, "time": "2026-12-22T12:00", "state": "静置", "note": "第一行"}}
	draft := obj{"template_id": "ferment", "template_version": 1, "rows": []obj{row}}
	newBatch := obj{"request_id": "atomic-table-draft", "config_version": cfg.Version, "tables": obj{field: draft, "yard": obj{"template_id": "ferment", "template_version": 1, "rows": []obj{row}}}}
	var a, b app.Batch
	draft["column_order"] = draftOrder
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
	if fmt.Sprint(first.Table.ColumnOrder) != fmt.Sprint(draftOrder) || fmt.Sprint(get(path(a.No, "yard")).Table.ColumnOrder) != fmt.Sprint(templateOrder) {
		t.Fatal("instances should retain their own column order", first.Table)
	}
	if first.Count != 1 || string(first.Rows[0].Values["pic"]) != "\""+photo+"\"" {
		t.Fatal(first)
	}
	type metadata struct {
		No    int    `json:"row_no"`
		At    string `json:"created_at"`
		By    string `json:"created_by"`
		Actor string `json:"actor"`
	}
	var original struct{ Rows []metadata }
	call("GET", base, nil, 200, &original)
	if len(original.Rows) != 1 || original.Rows[0].No != 1 || original.Rows[0].At == "" || original.Rows[0].At == "2000-01-01T00:00:00Z" || original.Rows[0].By != original.Rows[0].Actor || original.Rows[0].By == "" {
		t.Fatal("missing server-generated row metadata", original.Rows)
	}
	var other struct{ Rows []metadata }
	call("GET", path(a.No, "yard"), nil, 200, &other)
	if other.Rows[0].No != 1 {
		t.Fatal("number crossed tables", other.Rows)
	}
	if copy := get(path(b.No, field)); copy.Table != nil || copy.Count != 0 {
		t.Fatal(copy)
	}
	call("PUT", path(b.No, field), obj{"template_id": "washed", "template_version": 1, "revision": 0}, 200, nil)
	secondCmd := obj{"id": "second", "schema_version": first.Table.Version, "values": obj{"temp": 24.5}}
	var second, retry metadata
	call("POST", base+"/rows", secondCmd, 201, &second)
	call("POST", base+"/rows", secondCmd, 201, &retry)
	if second.No != 2 || retry != second {
		t.Fatal("row number/retry", second, retry)
	}
	employee()
	change := obj{"template_id": "washed", "template_version": 1, "revision": first.Revision, "clear": true}
	call("PUT", base, change, 409, nil)
	next := get(base)
	if next.Count != 2 {
		t.Fatal(next)
	}
	edit := obj{"schema_version": first.Table.Version, "version": 1, "values": obj{"temp": 25}}
	var corrected metadata
	call("PUT", base+"/rows/second", edit, 200, &corrected)
	if corrected.No != 2 || corrected.At != second.At || corrected.By != second.By || corrected.Actor == second.Actor {
		t.Fatal("correction changed creation info", second, corrected)
	}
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
	var fresh metadata
	call("POST", base+"/rows", obj{"id": "restarted", "schema_version": get(base).Table.Version, "values": obj{"temp": 1}}, 201, &fresh)
	if fresh.No != 1 {
		t.Fatal("replacement did not restart numbering", fresh)
	}
	call("GET", "/tables/"+first.Table.ID+"/rows", nil, 404, nil)
	call("GET", "/templates/"+first.Table.ID, nil, 404, nil)
	testParallelTableRows(t, store, b.No, field, get(path(b.No, field)).Table.Version)
	ordered := path(b.No, field)
	before := get(ordered + "?order=position")
	if len(before.Rows) != 2 || before.Rows[0].RowNo != 1 {
		t.Fatal("position order", before.Rows)
	}
	source, target := before.Rows[1], before.Rows[0]
	movePath := ordered + "/rows/" + source.ID + "/position"
	move := obj{"target_id": target.ID, "revision": before.Revision}
	call("PUT", movePath, move, 200, nil)
	after := get(ordered + "?order=position")
	if after.Revision != before.Revision+1 || after.Rows[0].ID != source.ID || after.Rows[0].RowNo != 1 || after.Rows[1].RowNo != 2 || !after.Rows[0].CreatedAt.Equal(*source.CreatedAt) || after.Rows[0].CreatedBy != source.CreatedBy || after.Rows[0].Version != source.Version {
		t.Fatal("move", after)
	}
	call("PUT", movePath, move, 409, nil)
	move["revision"] = after.Revision
	move["target_id"] = "first"
	call("PUT", movePath, move, 404, nil)
	move["target_id"] = target.ID
	call("PUT", movePath, move, 200, nil)
	if get(ordered + "?order=position").Rows[1].ID != source.ID || get(path(a.No, "yard")).Rows[0].RowNo != 1 {
		t.Fatal("move down or isolation")
	}
	// Move the last row from the second page to the first position.
	for i := 3; i <= 51; i++ {
		call("POST", ordered+"/rows", obj{"id": fmt.Sprintf("page-row-%d", i), "schema_version": before.Table.Version, "values": obj{"temp": i}}, 201, nil)
	}
	pageTwo := get(ordered + "?order=position&page=2")
	if len(pageTwo.Rows) != 1 || pageTwo.Rows[0].RowNo != 51 {
		t.Fatal("second page", pageTwo)
	}
	call("PUT", ordered+"/rows/page-row-51/position", obj{"revision": pageTwo.Revision, "target_id": target.ID}, 200, nil)
	pageOne := get(ordered + "?order=position")
	pageTwo = get(ordered + "?order=position&page=2")
	if len(pageOne.Rows) != 50 || pageOne.Rows[0].ID != "page-row-51" || pageOne.Rows[49].RowNo != 50 || pageTwo.Rows[0].ID != "page-row-50" || pageTwo.Rows[0].RowNo != 51 {
		t.Fatal("cross-page move")
	}
	order := []string{":row", "temp", ":actor", ":time"}
	layout := obj{"revision": get(ordered).Revision, "column_order": order}
	call("PUT", ordered+"/column-order", layout, 200, nil)
	call("PUT", ordered+"/column-order", layout, 409, nil)
	var displayed struct {
		Table struct {
			Order []string `json:"column_order"`
		}
	}
	call("GET", ordered, nil, 200, &displayed)
	if fmt.Sprint(displayed.Table.Order) != fmt.Sprint(order) {
		t.Fatal(displayed)
	}
	layout["revision"] = get(ordered).Revision
	layout["column_order"] = []string{"temp", "temp"}
	call("PUT", ordered+"/column-order", layout, 400, nil)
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

func testParallelTableRows(t *testing.T, store pg.Store, no, field string, generation int) {
	t.Helper()
	type result struct {
		row app.Record
		err error
	}
	start := make(chan struct{})
	results := make(chan result, 2)
	for i := 0; i < 2; i++ {
		go func(i int) {
			<-start
			cmd := app.RecordSave{Record: app.Record{ID: fmt.Sprintf("parallel-%d", i)}, SchemaVersion: generation}
			row, err := store.SaveInstanceRow(context.Background(), fmt.Sprintf("员工%d", i), no, field, cmd, true)
			results <- result{row, err}
		}(i)
	}
	close(start)
	var numbers []int
	for i := 0; i < 2; i++ {
		r := <-results
		if r.err != nil {
			t.Fatal(r.err)
		}
		numbers = append(numbers, int(r.row.RowNo))
	}
	sort.Ints(numbers)
	if numbers[0] != 1 || numbers[1] != 2 {
		t.Fatal(numbers)
	}
}
