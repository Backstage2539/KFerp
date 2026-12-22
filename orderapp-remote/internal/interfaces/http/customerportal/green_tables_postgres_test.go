package customerportal

import (
	app "orderapp/internal/application/greenbatch"
	"testing"
)

func testArchivedGreenTags(t *testing.T, call func(string, string, any, int, any)) {
	t.Helper()
	type obj = map[string]any
	var cfg app.Config
	call("GET", "/config", nil, 200, &cfg)
	var tag app.Tag
	call("POST", "/tags", app.TagChange{Field: "process", Name: "待恢复", Code: "NEW"}, 200, &tag)
	call("PUT", "/config", app.Change{Action: "rule", Version: cfg.Version, Rule: []app.RulePart{{Field: "process"}}}, 200, &cfg)
	cmd := obj{"config_version": cfg.Version, "request_id": "tag-archive-001", "values": obj{"process": tag.Name}}
	var first, second app.Batch
	call("POST", "/batches", cmd, 200, &first)
	change := obj{"field": "process", "id": tag.ID, "deleted": true}
	call("PUT", "/tags/visibility", change, 200, nil)
	call("POST", "/tags", app.TagChange{Field: "process", Name: tag.Name, Code: tag.Code}, 400, nil)
	cmd["request_id"] = "tag-archive-002"
	call("POST", "/preview", cmd, 400, nil)
	call("POST", "/batches", cmd, 400, nil)
	cmd["version"] = first.Version
	call("PUT", "/batches/"+first.No, cmd, 200, &first)
	var tags []app.Tag
	call("GET", "/tags?field=process&q=待恢复", nil, 200, &tags)
	if len(tags) != 0 {
		t.Fatal(tags)
	}
	change["deleted"] = false
	call("PUT", "/tags/visibility", change, 200, nil)
	call("GET", "/tags?field=process&q=待恢复", nil, 200, &tags)
	call("POST", "/batches", cmd, 200, &second)
	if first.No != "PNEW-01" || second.No != "PNEW-02" {
		t.Fatal(first.No, second.No)
	}
	if len(tags) != 1 || tags[0] != tag {
		t.Fatal(tags)
	}
}
