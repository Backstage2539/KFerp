package greenbatch

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	app "orderapp/internal/application/greenbatch"
)

func TestRackScanAtomicCandidateAndExactFilter(t *testing.T) {
	dsn := os.Getenv("ORDERAPP_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("needs isolated postgres")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	base := New(pool, fmt.Sprintf("rackscan%d", time.Now().UnixNano()))
	s, err := base.External(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DROP SCHEMA "+s.schema+" CASCADE")
	cfg, err := s.Config(ctx)
	if err != nil {
		t.Fatal(err)
	}
	yes := true
	change := app.Change{ID: "yard", Action: "field", Version: cfg.Version, ScanQR: &yes}
	if _, err = s.Change(ctx, "tester", change); err == nil {
		t.Fatal("enabled scanning on yard")
	}
	change.ID = "rack"
	change.Multiple = &yes
	cfg, err = s.Change(ctx, "tester", change)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err = s.Change(ctx, "tester", app.Change{Action: "rule", Version: cfg.Version, Rule: []app.RulePart{{Field: "rack", Code: "B"}}})
	if err != nil {
		t.Fatal(err)
	}
	cmd := app.Save{ConfigVersion: cfg.Version, RequestID: "rack-scanner-fixture", Batch: app.Batch{Values: map[string]json.RawMessage{"rack": json.RawMessage(`["1","2","0001","00001"]`)}}}
	preview, err := s.Preview(ctx, cmd)
	if err != nil || preview != "B00001+0001+1+2-01" {
		t.Fatalf("preview %q %v", preview, err)
	}
	assertCandidates := func(want int) {
		t.Helper()
		tags, e := s.Tags(ctx, "rack", "000", 1)
		if e != nil || len(tags) != want {
			t.Fatalf("candidates %v %v", tags, e)
		}
	}
	assertCandidates(0)
	cmd.Tables = map[string]app.DraftTable{"bad-field": {}}
	if _, err = s.Save(ctx, "tester", 7, "", cmd); err == nil {
		t.Fatal("invalid draft accepted")
	}
	assertCandidates(0)
	cmd.Tables = nil
	saved, err := s.Save(ctx, "tester", 7, "", cmd)
	if err != nil || saved.No != preview {
		t.Fatalf("save %s %v", saved.No, err)
	}
	assertCandidates(2)
	page, err := s.Query(ctx, app.BatchQuery{Filters: map[string]string{"rack": "0001"}})
	if err != nil || len(page.Rows) != 1 {
		t.Fatalf("filter %v %v", page, err)
	}
	page, err = s.Query(ctx, app.BatchQuery{Filters: map[string]string{"rack": "001"}})
	if err != nil || len(page.Rows) != 0 {
		t.Fatal("partial match", page, err)
	}
	// Two employees can introduce the same new rack from different batches.
	concurrent := cmd
	concurrent.Values = map[string]json.RawMessage{"rack": json.RawMessage(`"0020"`)}
	results := make(chan error, 2)
	for _, employee := range []int64{10, 11} {
		go func(id int64) {
			_, e := s.Save(ctx, "tester", id, "", concurrent)
			results <- e
		}(employee)
	}
	for range 2 {
		if e := <-results; e != nil {
			t.Fatal(e)
		}
	}
	tags, err := s.Tags(ctx, "rack", "0020", 1)
	if err != nil || len(tags) != 1 {
		t.Fatalf("duplicate rack %v %v", tags, err)
	}
	if err = s.SetTagVisibility(ctx, "tester", app.TagVisibility{Field: "rack", ID: tags[0].ID, Deleted: true}); err != nil {
		t.Fatal(err)
	}
	concurrent.RequestID = "rack-after-archive"
	if _, err = s.Preview(ctx, concurrent); err == nil {
		t.Fatal("preview accepted archived rack")
	}
	if _, err = s.Save(ctx, "tester", 7, "", concurrent); err == nil {
		t.Fatal("revived archived rack")
	}
	other, err := base.External(ctx, 9)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DROP SCHEMA "+other.schema+" CASCADE")
	page, err = other.Query(ctx, app.BatchQuery{Filters: map[string]string{"rack": "0001"}})
	if err != nil || len(page.Rows) != 0 {
		t.Fatalf("foreign rack in list: %v %v", page, err)
	}
}
