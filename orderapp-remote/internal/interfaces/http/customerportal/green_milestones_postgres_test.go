package customerportal

import (
	"context"
	"net/url"
	"reflect"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	app "orderapp/internal/application/greenbatch"
)

func testGreenMilestones(t *testing.T, pool *pgxpool.Pool, schema string, call func(string, string, any, int, any), photo string) {
	t.Helper()
	var cfg app.Config
	call("GET", "/settings", nil, 200, &cfg)
	addTable := func(name string) string {
		t.Helper()
		call("PUT", "/config", app.Change{Version: cfg.Version, Action: "add", Kind: "table", Name: name}, 200, &cfg)
		return cfg.Fields[len(cfg.Fields)-1].ID
	}
	field := addTable("干燥测量")
	other := addTable("复测")
	instances := []string{field, other}
	slices.Sort(instances)
	table := app.Table{ID: "moisture", Name: "含水率", Columns: []app.Column{
		{ID: "temp", Kind: "number", Name: "温度"}, {ID: "memo", Kind: "text", Name: "备注"},
		{ID: "photo", Kind: "image", Name: "照片"}, {ID: "time", Kind: "datetime", Name: "时间"},
		{ID: "choice", Kind: "select", Name: "状态", Options: []string{"翻动", "静置"}},
	}}
	call("POST", "/templates", table, 201, nil)
	call("POST", "/templates", app.Table{ID: "replacement", Name: "温度", Columns: table.Columns[:1]}, 201, nil)
	newBatch := func(key string, values greenObj) string {
		t.Helper()
		draft := greenObj{"template_id": table.ID, "template_version": 1}
		if values != nil {
			draft["rows"] = []greenObj{{"id": "reading", "values": values}}
		}
		var b app.Batch
		call("POST", "/batches", greenObj{"request_id": key, "config_version": cfg.Version, "tables": greenObj{
			field: draft, other: greenObj{"template_id": table.ID, "template_version": 1},
		}}, 200, &b)
		return b.No
	}
	check := func(no string, filled bool) app.Batch {
		t.Helper()
		var page app.BatchPage
		call("GET", "/list?q="+url.QueryEscape(no), nil, 200, &page)
		var want []string
		if filled {
			want = []string{field}
		}
		if len(page.Rows) != 1 || page.Rows[0].No != no || !slices.Equal(page.Rows[0].TableFields, instances) || !slices.Equal(page.Rows[0].FilledTableFields, want) {
			t.Fatalf("list %s expected filled_table_fields %v, got %+v", no, want, page.Rows)
		}
		// Filtering must observe the same table data as the milestone track.
		dimension, _ := cfg.Active(field)
		query := "q=" + url.QueryEscape(no) + "&stage=" + url.QueryEscape(dimension.Group)
		var staged app.BatchPage
		call("GET", "/list?"+query, nil, 200, &staged)
		var stats struct{ Matched int }
		call("GET", "/sum?field=quantity&"+query, nil, 200, &stats)
		if (len(staged.Rows) == 1) != filled || stats.Matched != len(staged.Rows) {
			t.Fatalf("stage %s: filled=%t, listed=%d, matched=%d", dimension.Group, filled, len(staged.Rows), stats.Matched)
		}
		return page.Rows[0]
	}
	no := newBatch("milestone-zero", greenObj{"temp": 0})
	empty := newBatch("milestone-template", nil)
	check(empty, false)
	before := check(no, true)
	group := cfg.Groups[0]
	move := greenObj{"version": cfg.Version, "action": "move_group", "id": group, "delta": 1}
	call("PUT", "/config", move, 200, &cfg)
	call("PUT", "/config", move, 409, nil)
	call("PUT", "/config", app.Change{Version: cfg.Version, Action: "field", ID: field, Group: group}, 200, &cfg)
	call("GET", "/config", nil, 200, &cfg)
	if f, ok := cfg.Active(field); !ok || f.Group != group || cfg.Groups[1] != group || !reflect.DeepEqual(before, check(no, true)) {
		t.Fatal("moving cards or groups changed the batch or did not persist")
	}
	ctx := context.Background()
	var moves int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+schema+".audit_logs WHERE entity_type='green_batch_config' AND action='move_group' AND meta->'change'->>'id'=$1 AND meta->'change'->>'delta'='1'", group).Scan(&moves); err != nil || moves != 1 {
		t.Fatal("expected one audited move", moves, err)
	}
	base := "/batches/" + no + "/tables/" + field
	for i, values := range []greenObj{{}, {"memo": " \t\n　"}, {"photo": photo}, {"choice": "静置"}, {"time": "2026-12-22T12:00"}, {"memo": "已翻动"}} {
		call("PUT", base+"/rows/reading", greenObj{"version": i + 1, "schema_version": 1, "values": values}, 200, nil)
		check(no, i >= 2)
	}
	var state app.TableInstance
	call("GET", base, nil, 200, &state)
	// Simulate a historical instance retaining a value in a deleted column.
	if _, err := pool.Exec(ctx, "UPDATE "+schema+".green_record_tables SET cols=jsonb_set(cols,'{1,deleted}','true') WHERE id=$1", state.Table.ID); err != nil {
		t.Fatal(err)
	}
	check(no, false)
	call("POST", base+"/rows", greenObj{"id": "new", "schema_version": 1, "values": greenObj{"temp": 12}}, 201, nil)
	check(no, true)
	call("GET", base, nil, 200, &state)
	call("PUT", base, greenObj{"template_id": "replacement", "template_version": 1, "revision": state.Revision, "clear": true}, 200, nil)
	check(no, false)
}
