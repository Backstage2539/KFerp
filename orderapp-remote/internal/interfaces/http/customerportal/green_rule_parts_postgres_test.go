package customerportal

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	app "orderapp/internal/application/greenbatch"
)

// Exercise the same encoded identifiers the mini program sends to Echo.
func testGreenRuleParts(t *testing.T, call func(string, string, any, int, any), link string) {
	t.Helper()
	var cfg app.Config
	call("GET", "/settings", nil, 200, &cfg)
	for _, tag := range []app.TagChange{
		{Field: "variety", Name: "黄波旁", Code: "B"},
		{Field: "rack", Name: "32", Code: "32"},
		{Field: "process", Name: "水洗", Code: "W", Previous: "WS"},
	} {
		call("PUT", "/tags", tag, 200, nil)
	}
	call("GET", "/settings", nil, 200, &cfg)
	parts := []map[string]string{
		{"field": "variety", "code": "V"}, {"field": "process", "code": "P"}, {"field": "rack", "code": "R"},
		{"kind": "date", "field": "fruit_date", "format": "YMD"}, {"kind": "text", "field": "text_bag", "name": "编号"},
	}
	rule := func(parts []map[string]string) {
		call("PUT", "/config", map[string]any{"action": "rule", "version": cfg.Version, "rule": parts}, 200, &cfg)
	}
	rule(parts)
	vals := map[string]any{"variety": "黄波旁", "rack": "32", "process": "水洗", "fruit_date": "2026-03-07", "farmer": "张", "quantity": 0}
	cmd := map[string]any{"config_version": cfg.Version, "values": vals, "display": []string{"process", "rack"}, "request_id": "mixed-rule-batch-1"}
	for _, route := range []string{"/preview", "/batches"} {
		call("POST", route, cmd, 400, nil)
	}
	cmd["text_values"] = map[string]string{"text_bag": "试验a07"}
	var preview struct{ No string }
	call("POST", "/preview", cmd, 200, &preview)
	snapshotNo := "VB-PW-R32-260307-试验a07-01"
	if preview.No != snapshotNo {
		t.Fatalf("preview %q", preview.No)
	}
	var first, second, third app.Batch
	call("POST", "/batches", cmd, 200, &first)
	call("POST", "/batches", cmd, 200, &first)
	if first.No != snapshotNo || len(first.Issued) != 5 {
		t.Fatal(first)
	}
	path := "/batches/" + url.PathEscape(first.No)
	var detail app.Batch
	call("GET", path, nil, 200, &detail)
	if len(detail.Values) != 6 || string(detail.Values["quantity"]) != "0" || len(detail.Display) != 2 {
		t.Fatal(detail)
	}
	var list []app.Batch
	call("GET", "/batches?q="+url.QueryEscape("试验A07"), nil, 200, &list)
	if len(list) != 1 || list[0].No != snapshotNo {
		t.Fatal(list)
	}
	parts[3]["format"] = "MD"
	parts[4]["name"] = "袋码"
	rule(parts)
	vals["fruit_date"] = "2027-01-01"
	vals[link] = []string{first.No}
	cmd["config_version"] = cfg.Version
	cmd["request_id"] = "mixed-rule-batch-2"
	cmd["copy_from"] = first.No
	cmd["text_values"] = map[string]string{"text_bag": "008"}
	call("POST", "/batches", cmd, 200, &second)
	if second.No != "VB-PW-R32-0101-008-02" {
		t.Fatal(second.No)
	}
	call("DELETE", path+"?version=1", nil, 409, nil)
	// Changing the factory rule cannot relabel or erase historical input.
	rule(parts[:3])
	cmd["config_version"] = cfg.Version
	cmd["request_id"] = "mixed-rule-batch-3"
	delete(cmd, "text_values")
	call("POST", "/batches", cmd, 200, &third)
	if third.No != "VB-PW-R32-03" {
		t.Fatal(third.No)
	}
	detail.Values["fruit_date"] = json.RawMessage(`"2026-03-08"`)
	call("PUT", path, app.Save{Batch: detail, ConfigVersion: cfg.Version}, 200, &detail)
	var snap struct {
		No     string
		Issued []struct {
			Kind, Value, Segment string
			FieldName            string `json:"field_name"`
		}
		Corrections []app.Correction
	}
	call("GET", path, nil, 200, &snap)
	if snap.No != snapshotNo || len(snap.Issued) != 5 || snap.Issued[4].FieldName != "编号" || snap.Issued[4].Value != "试验a07" || snap.Issued[3].Segment != "260307" || len(snap.Corrections) != 1 || snap.Corrections[0].Field != "fruit_date" {
		t.Fatal(snap)
	}
	call("DELETE", "/batches/"+url.PathEscape(second.No)+"?version=1", nil, 200, nil)
	call("DELETE", "/batches/"+url.PathEscape(third.No)+"?version=1", nil, 200, nil)
	call("DELETE", path+"?version=2", nil, 200, nil)
	call("GET", path, nil, 404, nil)
	rule([]map[string]string{})
	var legacy app.Batch
	call("POST", "/batches", app.Save{ConfigVersion: cfg.Version, RequestID: "mixed-legacy-again"}, 200, &legacy)
	if !strings.HasPrefix(legacy.No, "GB-") || len(legacy.Issued) != 0 {
		t.Fatal(legacy)
	}
}
