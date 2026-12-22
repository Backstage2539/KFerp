package customerportal

import (
	app "orderapp/internal/application/greenbatch"
	"testing"
)

func testSharedGreenTables(t *testing.T, call func(string, string, any, int, any)) {
	t.Helper()
	type obj = map[string]any
	col := obj{"id": "temperature", "name": "棚温", "kind": "number"}
	table := obj{"id": "shed-log", "name": "晒棚日记", "columns": []obj{col}}
	call("POST", "/tables", table, 201, nil)
	call("POST", "/tables", table, 201, nil)
	base := "/tables/shed-log"
	row := obj{"id": "morning-1", "schema_version": 1, "values": obj{"temperature": 0}}
	call("POST", base+"/rows", row, 201, nil)
	call("POST", base+"/rows", row, 201, nil)
	table["version"] = 1
	col["kind"] = "text"
	call("PUT", base, table, 400, nil)
	col["kind"] = "number"
	col["deleted"] = true
	newCol := obj{"id": "reading-new", "name": "棚温", "kind": "text"}
	table["columns"] = []obj{col, newCol}
	call("PUT", base, table, 200, nil)
	row["version"] = 1
	row["schema_version"] = 2
	row["values"] = obj{"reading-new": "正常"}
	call("PUT", base+"/rows/morning-1", row, 200, nil)
	call("PUT", base+"/rows/morning-1", row, 409, nil)
	row["id"] = "evening-2"
	call("POST", base+"/rows", row, 201, nil)
	col["deleted"] = false
	col["name"] = "原棚温"
	table["version"] = 2
	call("PUT", base, table, 200, nil)
	var rows []struct {
		ID     string
		Values obj
	}
	call("GET", base+"/rows", nil, 200, &rows)
	if len(rows) != 2 || rows[1].Values["temperature"] != float64(0) || rows[1].Values["reading-new"] != "正常" || rows[0].Values["temperature"] != nil {
		t.Fatal(rows)
	}
	var cfg app.Config
	call("GET", "/config", nil, 200, &cfg)
	call("PUT", "/dimensions/rack/table", obj{"version": cfg.Version, "table_id": "shed-log"}, 400, nil)
	var historical app.Batch
	call("POST", "/tags", app.TagChange{Field: "yard", Name: "棚一", Code: "SH"}, 200, nil)
	call("POST", "/batches", obj{"request_id": "legacy-yard-001", "values": obj{"yard": "棚一"}, "config_version": cfg.Version}, 200, &historical)
	call("PUT", "/dimensions/yard/table", obj{"version": cfg.Version, "table_id": "shed-log"}, 200, &cfg)
	call("PUT", "/batches/"+historical.No, obj{"version": historical.Version, "config_version": cfg.Version, "values": obj{}}, 200, &historical)
	if string(historical.Values["yard"]) != "\"棚一\"" {
		t.Fatal(historical)
	}
	call("POST", "/batches", obj{"request_id": "invalid-yard-001", "values": obj{"yard": "棚一"}, "config_version": cfg.Version}, 400, nil)
	call("POST", "/tables", obj{"id": "second-log", "name": "第二张表", "columns": []obj{newCol}}, 201, nil)
	call("PUT", "/dimensions/yard/table", obj{"version": cfg.Version, "table_id": "second-log"}, 200, &cfg)
	call("GET", base+"/rows", nil, 200, &rows)
	if len(rows) != 2 {
		t.Fatal(rows)
	}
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

func testGreenRecordTypes(t *testing.T, call func(string, string, any, int, any), photo string, switchEmployee func()) {
	t.Helper()
	type obj = map[string]any
	cols := []obj{{"id": "time", "name": "测量时间", "kind": "datetime"}, {"id": "state", "name": "状态", "kind": "select", "options": []string{"翻晒", "收棚"}}, {"id": "temperature", "name": "棚温", "kind": "number"}, {"id": "photo", "name": "照片", "kind": "image"}, {"id": "note", "name": "备注", "kind": "text"}}
	table := obj{"id": "typed", "name": "综合记录", "columns": cols}
	call("POST", "/tables", table, 201, nil)
	var cfg app.Config
	call("GET", "/config", nil, 200, &cfg)
	call("PUT", "/dimensions/yard/table", obj{"version": cfg.Version, "table_id": "typed"}, 200, &cfg)
	values := obj{"time": "2026-12-21T16:45", "state": "翻晒", "temperature": 0, "photo": photo, "note": "第一遍"}
	row := obj{"id": "a", "schema_version": 1, "values": values}
	call("POST", "/tables/typed/rows", row, 201, nil)
	switchEmployee()
	row["version"] = 1
	values["state"] = "无效"
	call("PUT", "/tables/typed/rows/a", row, 400, nil)
	values["state"] = "收棚"
	values["temperature"] = 12.5
	call("PUT", "/tables/typed/rows/a", row, 200, nil)
	cols[3]["deleted"] = true
	table["version"] = 1
	call("PUT", "/tables/typed", table, 200, nil)
	row["version"] = 2
	row["schema_version"] = 2
	delete(values, "photo")
	call("PUT", "/tables/typed/rows/a", row, 200, nil)
	cols[3]["deleted"] = false
	table["version"] = 2
	call("PUT", "/tables/typed", table, 200, nil)
	var result []struct{ Values obj }
	call("GET", "/tables/typed/rows", nil, 200, &result)
	if len(result) != 1 || result[0].Values["photo"] != photo || result[0].Values["temperature"] != 12.5 || result[0].Values["time"] != "2026-12-21T16:45" {
		t.Fatal(result)
	}
	cols = append(cols, obj{"id": "empty", "name": "空列", "kind": "text"})
	table["columns"] = cols
	table["version"] = 3
	call("PUT", "/tables/typed", table, 200, nil)
	cols[5]["kind"] = "datetime"
	table["version"] = 4
	call("PUT", "/tables/typed", table, 200, nil)
}
