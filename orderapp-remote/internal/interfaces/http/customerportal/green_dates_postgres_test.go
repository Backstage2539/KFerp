package customerportal

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	app "orderapp/internal/application/greenbatch"
)

func testDateDimension(t *testing.T, call func(string, string, any, int, any)) {
	t.Helper()
	var cfg app.Config
	call("GET", "/config", nil, 200, &cfg)
	call("PUT", "/config", app.Change{Action: "add", Version: cfg.Version, Name: "开始发酵时间", Kind: "date", Code: "FD"}, 200, &cfg)
	id := cfg.Fields[len(cfg.Fields)-1].ID
	call("PUT", "/config", app.Change{Action: "rule", Version: cfg.Version, Rule: []app.RulePart{{Kind: "date", Field: id, Format: "YMD"}}}, 200, &cfg)
	var first, next app.Batch
	create := func(key, day string, code int, result any) {
		t.Helper()
		call("POST", "/batches", greenObj{"config_version": cfg.Version, "request_id": key, "values": greenObj{id: day}}, code, result)
	}
	create("invalid-date", "2099-02-29", 400, nil)
	create("future-date", "2096-02-29", 200, &first)
	create("adjacent-date", "2096-03-01", 200, &next)
	if !strings.HasPrefix(first.No, "FD960229-") || !strings.HasPrefix(next.No, "FD960301-") {
		t.Fatal("datetime number prefix", first.No, next.No)
	}
	check := func(day string, want ...string) {
		t.Helper()
		filters, err := json.Marshal(map[string]string{id: day})
		if err != nil {
			t.Fatal(err)
		}
		var page app.BatchPage
		call("GET", "/list?filters="+url.QueryEscape(string(filters)), nil, 200, &page)
		if len(page.Rows) != len(want) || len(want) > 0 && page.Rows[0].No != want[0] {
			t.Fatal("date filter", day, page.Rows, want)
		}
	}
	check("2096-02-29", first.No)
	check("2096-03-01", next.No)
	check("2096-02")
	var page app.BatchPage
	call("GET", "/list?q=2096-02-29", nil, 200, &page)
	if len(page.Rows) != 1 || page.Rows[0].No != first.No {
		t.Fatal("date search", page.Rows)
	}
	var copy app.Batch
	call("POST", "/batches", greenObj{"copy_from": first.No, "request_id": "copied-ferment-date", "config_version": cfg.Version, "values": first.Values}, 200, &copy)
	if string(copy.Values[id]) != `"2096-02-29"` || copy.No == first.No {
		t.Fatal("date copy", copy)
	}
	var edited app.Batch
	call("PUT", "/batches/"+first.No, greenObj{"version": first.Version, "config_version": cfg.Version, "values": greenObj{id: "2096-03-02"}}, 200, &edited)
	if edited.No != first.No || len(edited.Corrections) != 1 || edited.Corrections[0].Field != id {
		t.Fatal("date edit", edited)
	}
	check("2096-02-29", copy.No)
	check("2096-03-02", first.No)
	call("PUT", "/batches/"+first.No, greenObj{"version": edited.Version, "config_version": cfg.Version, "values": greenObj{}}, 200, nil)
	check("2096-03-02")
}
