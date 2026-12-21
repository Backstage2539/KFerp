package customerportal

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	app "orderapp/internal/application/greenbatch"
	pg "orderapp/internal/infrastructure/postgres/greenbatch"
)

func testGreenShortNumbers(t *testing.T, pool *pgxpool.Pool, schema string, store pg.Store, call func(string, string, any, int, any), oldLink, oldNo string) {
	t.Helper()
	ctx := context.Background()
	// Seed values exactly as a legacy deployment stored them, before it knew about tags.
	for i, name := range []string{"　水洗 ", "水洗", "传统水洗", "  ", "Washed", "washed"} {
		vals := map[string]string{"process": name}
		if _, err := pool.Exec(ctx, "INSERT INTO "+schema+".green_batches(no,employee_id,request_id,vals) VALUES($1,1,$2,$3)", fmt.Sprintf("legacy-%d", i), fmt.Sprintf("legacy-%d", i), vals); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, "UPDATE "+schema+".green_batch_config SET config=config-'tag_fields'"); err != nil {
		t.Fatal(err)
	}
	if err := store.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	var cfg app.Config
	call("GET", "/settings", nil, 200, &cfg)
	if len(cfg.TagFields) != 10 || len(cfg.Rule) != 0 {
		t.Fatal(cfg)
	}
	var candidates []app.Tag
	call("GET", "/tags?field=process", nil, 200, &candidates)
	if len(candidates) != 4 {
		t.Fatal("trim/dedup", candidates)
	}
	var legacy app.Batch
	call("GET", "/batches/legacy-0", nil, 200, &legacy)
	var original string
	if err := json.Unmarshal(legacy.Values["process"], &original); err != nil || original != "　水洗 " {
		t.Fatal("rewrote old batch", legacy)
	}
	setTag := func(method, field, name, code, previous string, status int) {
		call(method, "/tags", app.TagChange{Field: field, Name: name, Code: code, Previous: previous}, status, nil)
	}
	const workers = 5
	var wg sync.WaitGroup
	ids := make(chan int64, workers)
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tag, err := store.SetTag(ctx, "employee", app.TagChange{Field: "plot", Name: "南坡", Code: "2"}, false)
			if err != nil {
				errs <- err
				return
			}
			ids <- tag.ID
		}()
	}
	wg.Wait()
	close(ids)
	var identity int64
	for id := range ids {
		if identity != 0 && id != identity {
			t.Fatal("duplicate tags")
		}
		identity = id
	}
	if len(errs) > 0 {
		t.Fatal(<-errs)
	}
	rule := []app.RulePart{{Field: "plot", Code: "D"}, {Field: "process", Code: "P"}}
	call("PUT", "/config", app.Change{Version: cfg.Version, Action: "rule", Rule: rule}, 200, &cfg)
	setTag("POST", "process", "水洗", "", "", 400)
	setTag("POST", "process", "水洗", "w", "", 200)
	setTag("POST", "process", "日晒", "S", "", 200)
	setTag("POST", "process", "湿刨", "W", "", 400)
	setTag("POST", "process", "水洗", "X", "", 400)
	cmd := app.Save{RequestID: "short-test-01", ConfigVersion: cfg.Version, Batch: app.Batch{Values: map[string]json.RawMessage{"plot": json.RawMessage(`"南坡"`)}}}
	call("POST", "/preview", cmd, 200, nil)
	cmd.Values["process"] = json.RawMessage(`"传统水洗"`)
	call("POST", "/preview", cmd, 400, nil)
	call("POST", "/batches", cmd, 400, nil)
	cmd.Values["process"] = json.RawMessage(`"水洗"`)
	var preview struct{ No string }
	for i := 0; i < 2; i++ {
		call("POST", "/preview", cmd, 200, &preview)
		if preview.No != "D2-PW-01" {
			t.Fatal(preview)
		}
	}
	var eighth app.Batch
	for i := 1; i <= 8; i++ {
		cmd.RequestID = fmt.Sprintf("short-test-%02d", i)
		call("POST", "/batches", cmd, 200, &eighth)
		if eighth.No != fmt.Sprintf("D2-PW-%02d", i) {
			t.Fatal(eighth)
		}
	}
	// Save a source link to the printed number before a code edit and correction.
	call("PUT", "/config", app.Change{Version: cfg.Version, Action: "add", Name: "合批来源", Kind: "link"}, 200, &cfg)
	links := cfg.Fields[len(cfg.Fields)-1].ID
	legacy.Values[links] = json.RawMessage(`["D2-PW-08"]`)
	call("PUT", "/batches/"+legacy.No, app.Save{Batch: legacy, ConfigVersion: cfg.Version}, 200, &legacy)
	setTag("PUT", "process", "水洗", "WS", "wrong", 409)
	setTag("PUT", "process", "水洗", "WS", "W", 200)
	setTag("POST", "process", "另一种", "W", "", 400) // Historical prefix still belongs to 水洗.
	call("GET", "/settings", nil, 200, &cfg)
	cmd.ConfigVersion = cfg.Version
	call("POST", "/preview", cmd, 200, &preview)
	if preview.No != "D2-PWS-09" {
		t.Fatal("lost serial", preview)
	}
	cmd.RequestID = "short-test-09"
	var ninth app.Batch
	call("POST", "/batches", cmd, 200, &ninth)
	if ninth.No != preview.No || ninth.Issued[1].Tag.Code != "WS" {
		t.Fatal(ninth)
	}
	nos := make(chan string, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			v := cmd
			v.RequestID = fmt.Sprintf("short-next-%d", i%2)
			b, err := store.Save(ctx, "tester", 5, "", v)
			if err != nil {
				errs <- err
				return
			}
			nos <- b.No
		}(i)
	}
	wg.Wait()
	close(nos)
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for n := range nos {
		found[n] = true
	}
	if len(found) != 2 || !found["D2-PWS-10"] || !found["D2-PWS-11"] {
		t.Fatal(found)
	}
	setTag("POST", "process", "蜜处理", "H", "", 200)
	eighth.Values["process"] = json.RawMessage(`"蜜处理"`)
	call("PUT", "/batches/"+eighth.No, app.Save{ConfigVersion: cfg.Version, Batch: eighth}, 200, &eighth)
	if eighth.No != "D2-PW-08" || eighth.Issued[1].Tag.Name != "水洗" || eighth.Issued[1].Tag.Code != "W" || len(eighth.Corrections) != 1 {
		t.Fatal(eighth)
	}
	correction := eighth.Corrections[0]
	if correction.Before != "水洗" || correction.After != "蜜处理" || correction.Actor == "" || correction.At.IsZero() {
		t.Fatal(correction)
	}
	call("GET", "/batches/"+legacy.No, nil, 200, &legacy)
	if string(legacy.Values[links]) != `["D2-PW-08"]` {
		t.Fatal(legacy)
	}
	var old app.Batch
	call("GET", "/batches/"+oldNo, nil, 200, &old)
	if !strings.HasPrefix(old.No, "GB-") || old.Values[oldLink] == nil {
		t.Fatal(old)
	}
	cmd.RequestID = "another-combo"
	cmd.Values["process"] = json.RawMessage(`"蜜处理"`)
	call("POST", "/batches", cmd, 200, &ninth)
	if ninth.No != "D2-PH-01" {
		t.Fatal(ninth)
	}
	slices.Reverse(rule)
	call("PUT", "/config", app.Change{Version: cfg.Version, Action: "rule", Rule: rule}, 200, &cfg)
	cmd.ConfigVersion = cfg.Version
	cmd.Values["process"] = json.RawMessage(`"水洗"`)
	call("POST", "/preview", cmd, 200, &preview)
	if preview.No != "PWS-D2-12" {
		t.Fatal(preview)
	}
}
