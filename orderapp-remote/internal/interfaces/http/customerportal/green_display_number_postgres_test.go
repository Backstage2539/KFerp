package customerportal

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"

	app "orderapp/internal/application/greenbatch"
)

func TestGreenDisplayPoliciesHTTP(t *testing.T) {
	f := newGreenHTTPFixture(t)
	call := f.call
	type config struct {
		Version  int                 `json:"version"`
		Groups   []string            `json:"groups"`
		Policies map[string][]string `json:"group_displays"`
		Defaults []string            `json:"defaults"`
	}
	var cfg config
	call("GET", "/settings", nil, 200, &cfg)
	group := cfg.Groups[0]
	defaults := slices.Clone(cfg.Defaults)
	save := func(action, name string, ids []string, status int) {
		t.Helper()
		var got config
		call("PUT", "/config", app.Change{Action: action, ID: name, Fields: ids, Version: cfg.Version}, status, &got)
		if status == 200 {
			cfg = got
		}
	}
	f.portal.me.Permissions = []string{app.Write}
	save("group_display", group, []string{"quantity"}, 403)
	f.portal.me.Permissions = []string{app.Write, app.Configure}
	for _, ids := range [][]string{nil, {"unknown"}, {"quantity", "quantity"}, {"plot", "farmer", "fruit_date", "quantity", "variety", "ripeness", "process", "special", "secondary", "drying", "rack"}} {
		save("group_display", group, ids, 400)
	}
	save("group_display", "unknown", []string{"rack"}, 404)
	v := cfg.Version
	save("group_display", group, []string{"rack", "quantity"}, 200)
	call("PUT", "/config", app.Change{Action: "reset_group_display", ID: group, Version: v}, 409, nil)
	call("PUT", "/config", app.Change{Action: "rename_group", ID: group, Name: "收购", Version: cfg.Version}, 200, nil)
	var renamed config
	call("GET", "/config", nil, 200, &renamed)
	if !slices.Equal(renamed.Policies["收购"], []string{"rack", "quantity"}) || len(renamed.Policies) != 1 || !slices.Equal(renamed.Defaults, defaults) {
		t.Fatal(renamed)
	}
	cfg = renamed
	save("group_display", "收购", []string{}, 200)
	var empty config
	call("GET", "/config", nil, 200, &empty)
	if ids := empty.Policies["收购"]; ids == nil || len(ids) != 0 {
		t.Fatal("explicit empty policy lost", empty)
	}
	save("reset_group_display", "收购", nil, 200)
	if len(cfg.Policies) != 0 || !slices.Equal(cfg.Defaults, defaults) {
		t.Fatal("reset affected default", cfg)
	}
	var audits int
	if err := f.pool.QueryRow(context.Background(), "SELECT count(*) FROM "+f.schema+".audit_logs WHERE entity_type='green_batch_config' AND action IN ('group_display','reset_group_display') AND field IS NOT NULL AND old_value IS NOT NULL AND new_value IS NOT NULL").Scan(&audits); err != nil || audits != 3 {
		t.Fatal("policy audit", audits, err)
	}
}

func TestGreenRenumberHTTP(t *testing.T) {
	f := newGreenHTTPFixture(t)
	call := f.call
	var cfg app.Config
	call("GET", "/settings", nil, 200, &cfg)
	change := func(c app.Change) {
		t.Helper()
		c.Version = cfg.Version
		cfg = app.Config{}
		call("PUT", "/config", c, 200, &cfg)
	}
	change(app.Change{Action: "add", Kind: "link", Name: "来源批次"})
	link := cfg.Fields[len(cfg.Fields)-1].ID
	change(app.Change{Action: "add", Kind: "table", Name: "发酵记录"})
	table := cfg.Fields[len(cfg.Fields)-1].ID
	call("POST", "/templates", greenObj{"id": "ferment", "name": "发酵", "columns": []greenObj{{"id": "temp", "name": "温度", "kind": "number"}}}, 201, nil)
	draft := greenObj{"template_id": "ferment", "template_version": 1, "rows": []greenObj{{"id": "first", "values": greenObj{"temp": 0}}}}
	create := greenObj{"config_version": cfg.Version, "request_id": "original-state", "tables": greenObj{table: draft}, "values": greenObj{"quantity": 12.5}, "display": []string{"quantity"}, "note": "原记录"}
	var source, target app.Batch
	call("POST", "/batches", create, 200, &source)
	original := source.No
	call("POST", "/batches", greenObj{"config_version": cfg.Version, "request_id": "linked-state", "values": greenObj{link: []string{source.No}}}, 200, &target)
	firstVersion := target.Version
	change(app.Change{Action: "rule", Rule: []app.RulePart{{Field: "quantity", Kind: "number"}, {Field: "text_bag", Kind: "text", Name: "编号"}}})
	path := func(no string) string { return "/batches/" + url.PathEscape(no) }
	edit := func(mode, no string) greenObj {
		return greenObj{"version": source.Version, "config_version": cfg.Version, "mode": mode, "no": no}
	}
	renumber := func(cmd greenObj, status int) {
		t.Helper()
		var got app.Batch
		call("POST", path(source.No)+"/renumber", cmd, status, &got)
		if status != 200 {
			return
		}
		if got.Version != source.Version+1 || got.Note != "原记录" || string(got.Values["quantity"]) != "12.5" || !slices.Equal(got.Display, []string{"quantity"}) || !slices.Contains(got.TableFields, table) {
			t.Fatal("identity or data lost", got)
		}
		if len(got.Corrections) == 0 {
			t.Fatal("missing correction", got)
		}
		last := got.Corrections[len(got.Corrections)-1]
		if last.Before != source.No || last.After != got.No || last.Actor == "" || last.At.IsZero() {
			t.Fatal(last)
		}
		source = got
	}
	f.portal.me.Permissions = []string{app.Write}
	renumber(edit("unknown", "bad"), 400)
	for _, bad := range []string{"   ", "-", "bad/no", strings.Repeat("甲", 101), source.No} {
		renumber(edit("manual", bad), 400)
	}
	stale := edit("manual", "abc")
	stale["version"] = source.Version + 1
	renumber(stale, 409)
	stale = edit("regenerate", "")
	stale["config_version"] = cfg.Version - 1
	renumber(stale, 409)
	renumber(edit("manual", target.No), 409)
	const manual = "新号-01+B_1.5"
	renumber(edit("manual", " "+manual+" "), 200)
	if source.No != manual {
		t.Fatal(source)
	}
	call("GET", path(original), nil, 404, nil)
	renumber(edit("manual", original), 409)
	var retry app.Batch
	call("POST", "/batches", create, 200, &retry)
	if retry.No != source.No {
		t.Fatal("retried creation not idempotent", retry)
	}
	var detail app.Batch
	call("GET", path(source.No), nil, 200, &detail)
	if !slices.Contains(detail.FilledTableFields, table) {
		t.Fatal("detail must retain the current milestone", detail.No)
	}
	var tab struct{ Rows []app.Record }
	call("GET", path(source.No)+"/tables/"+table, nil, 200, &tab)
	if len(tab.Rows) != 1 || string(tab.Rows[0].Values["temp"]) != "0" {
		t.Fatal("reading lost", tab)
	}
	cmd := edit("regenerate", "")
	cmd["inputs"] = greenObj{"text_bag": "007"}
	renumber(cmd, 200)
	if source.No != "Q12.5-007-01" {
		t.Fatal("wrong new rule", source.No)
	}
	renumber(edit("regenerate", ""), 200)
	if source.No != "Q12.5-007-02" {
		t.Fatal("failed to retain custom segment", source.No)
	}
	if len(source.Corrections) != 3 {
		t.Fatal("wrong audit history", source.Corrections)
	}
	call("GET", path(target.No), nil, 200, &target)
	var refs []string
	if json.Unmarshal(target.Values[link], &refs) != nil || !slices.Equal(refs, []string{source.No}) || target.Version <= firstVersion {
		t.Fatal("source link lost", target)
	}
	call("DELETE", fmt.Sprintf("%s?version=%d", path(source.No), source.Version), nil, 409, nil)
	for _, no := range []string{original, manual} {
		var list []app.Batch
		var page app.BatchPage
		call("GET", "/batches?q="+url.QueryEscape(no), nil, 200, &list)
		call("GET", "/list?q="+url.QueryEscape(no), nil, 200, &page)
		for _, batches := range [][]app.Batch{list, page.Rows} {
			if !slices.ContainsFunc(batches, func(b app.Batch) bool { return b.No == source.No }) {
				t.Fatal("old number not searchable", no, batches)
			}
		}
	}
	var count int
	if err := f.pool.QueryRow(context.Background(), "SELECT count(*) FROM "+f.schema+".audit_logs a JOIN "+f.schema+".green_batches b ON b.id=a.entity_id WHERE a.entity_type='green_batch' AND a.action='renumber' AND b.no=$1", source.No).Scan(&count); err != nil || count != 3 {
		t.Fatal("audit entries", count, err)
	}
	f.portal.me.AccountType = "green_external"
	f.portal.me.EmployeeID = 826
	renumber(edit("manual", "outside"), 404)
	var external app.BatchPage
	call("GET", "/list?q="+url.QueryEscape(manual), nil, 200, &external)
	if len(external.Rows) > 0 {
		t.Fatal("external ledger leaked", external)
	}
}
