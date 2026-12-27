package greenbatch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	app "orderapp/internal/application/greenbatch"
)

func renumberStore(t *testing.T) Store {
	t.Helper()
	dsn := os.Getenv("ORDERAPP_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("needs isolated postgres")
	}
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	pool, err := pgxpool.New(ctx, dsn)
	must(err)
	t.Cleanup(pool.Close)
	base := New(pool, fmt.Sprintf("renumber%d", time.Now().UnixNano()))
	s, err := base.External(ctx, 15)
	must(err)
	t.Cleanup(func() { pool.Exec(ctx, "DROP SCHEMA "+s.schema+" CASCADE") })
	return s
}

func TestRenumberPreservesInstanceAndReservesManualNumbers(t *testing.T) {
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	s := renumberStore(t)
	pool := s.pool
	cfg, err := s.Config(ctx)
	must(err)
	cfg, err = s.Change(ctx, "tester", app.Change{Action: "add", Kind: "table", Name: "发酵数据", Version: cfg.Version})
	must(err)
	field := cfg.Fields[len(cfg.Fields)-1].ID
	tmpl, err := s.SaveTable(ctx, "tester", app.Table{ID: "ferment", Name: "发酵", Columns: []app.Column{{ID: "temp", Name: "液温", Kind: "number"}}}, true)
	must(err)
	cfg, err = s.Change(ctx, "tester", app.Change{Action: "rule", Version: cfg.Version, Rule: []app.RulePart{{Field: "text_code", Kind: "text", Name: "编号"}}})
	must(err)
	cmd := app.Save{RequestID: "original-request", ConfigVersion: cfg.Version, TextValues: map[string]string{"text_code": "试验07"},
		Tables: map[string]app.DraftTable{field: {TemplateID: tmpl.ID, TemplateVersion: tmpl.Version, Rows: []app.Record{{ID: "reading", Values: map[string]json.RawMessage{"temp": []byte("28")}}}}}}
	first, err := s.Save(ctx, "tester", 15, "", cmd)
	must(err)
	if first.No != "试验07-01" {
		t.Fatal(first)
	}
	renumber := func(b app.Batch, mode, no string) (app.Batch, error) {
		return s.Renumber(ctx, "tester", b.No, app.RenumberCommand{Mode: mode, No: no, Version: b.Version, ConfigVersion: cfg.Version})
	}
	second, err := renumber(first, "manual", "试验07-02")
	must(err)
	if second.No != "试验07-02" || second.Version != first.Version+1 || len(second.Issued) != 1 || len(second.TableFields) != 1 {
		t.Fatal(second)
	}
	if second.UpdatedAt == nil || len(second.FilledTableFields) != 1 || second.FilledTableFields[0] != field {
		t.Fatalf("renumbered response lost the table milestone: %+v", second)
	}
	if _, err = renumber(second, "manual", first.No); !errors.Is(err, app.ErrConflict) || strings.Contains(err.Error(), "刷新") {
		t.Fatalf("expected a number conflict without a stale-edit prompt, got %v", err)
	}
	// A failed audit write must roll back the number, its sequence, and the table move.
	_, err = pool.Exec(ctx, s.sql("ALTER TABLE @.audit_logs ADD CONSTRAINT reject_change CHECK (action<>'renumber') NOT VALID"))
	must(err)
	if _, err = renumber(second, "regenerate", ""); err == nil {
		t.Fatal("audit failure did not abort")
	}
	_, err = pool.Exec(ctx, s.sql("ALTER TABLE @.audit_logs DROP CONSTRAINT reject_change"))
	must(err)
	inst, err := s.Instance(ctx, second.No, field, 1, true)
	must(err)
	if inst.Count != 1 || string(inst.Rows[0].Values["temp"]) != "28" {
		t.Fatal(inst)
	}
	preview, err := s.Preview(ctx, cmd)
	must(err)
	third, err := renumber(second, "regenerate", "")
	must(err)
	if preview != "试验07-03" || third.No != preview || len(third.Corrections) != 2 {
		t.Fatalf("preview %q, batch %+v", preview, third)
	}
	after, err := s.Instance(ctx, third.No, field, 1, true)
	must(err)
	if after.Count != 1 || after.Table.ID != inst.Table.ID || after.Rows[0].ID != inst.Rows[0].ID {
		t.Fatalf("table replaced: %+v", after)
	}
	replay, err := s.Save(ctx, "tester", 15, "", cmd)
	must(err)
	if replay.No != third.No {
		t.Fatal(replay)
	}
	// The same collision rules apply when all numbering components are blank.
	cmd.TextValues = nil
	dateNo, err := s.Preview(ctx, cmd)
	must(err)
	if !strings.HasSuffix(dateNo, "-0001") {
		t.Fatal(dateNo)
	}
	fourth, err := renumber(third, "manual", dateNo)
	must(err)
	dayPreview, err := s.Preview(ctx, cmd)
	must(err)
	if !strings.HasSuffix(dayPreview, "-0002") {
		t.Fatal(dayPreview)
	}
	final, err := s.Renumber(ctx, "tester", fourth.No, app.RenumberCommand{Mode: "regenerate", Inputs: map[string]string{"text_code": ""}, Version: fourth.Version, ConfigVersion: cfg.Version})
	must(err)
	if final.No != dayPreview || len(final.Issued) > 0 {
		t.Fatal(final)
	}
	old, err := s.List(ctx, second.No, 1)
	must(err)
	if len(old) != 1 || old[0].No != final.No {
		t.Fatalf("old number not searchable: %v", old)
	}
	oldPage, err := s.Query(ctx, app.BatchQuery{Search: first.No})
	must(err)
	if len(oldPage.Rows) != 1 || oldPage.Rows[0].No != final.No {
		t.Fatal(oldPage)
	}
}

func TestRenumberConcurrentClaimsAndRetiredLinks(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	s := renumberStore(t)
	cfg, err := s.Config(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err = s.Change(ctx, "tester", app.Change{Action: "add", Name: "来源", Kind: "link", Version: cfg.Version})
	if err != nil {
		t.Fatal(err)
	}
	link := cfg.Fields[len(cfg.Fields)-1].ID
	create := func(id string, links []string, note string) app.Batch {
		t.Helper()
		cmd := app.Save{RequestID: id, ConfigVersion: cfg.Version, Note: &note}
		if len(links) > 0 {
			raw, _ := json.Marshal(links)
			cmd.Values = map[string]json.RawMessage{link: raw}
		}
		b, err := s.Save(ctx, "tester", 15, "", cmd)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	left, right := create("batch-left", nil, ""), create("batch-right", nil, "")
	ref := create("batch-link", []string{left.No, right.No}, left.No+", "+right.No)
	cfg, err = s.Change(ctx, "tester", app.Change{Action: "remove", ID: link, Version: cfg.Version})
	if err != nil {
		t.Fatal(err)
	}
	rename := func(b app.Batch, no string) (app.Batch, error) {
		return s.Renumber(ctx, "tester", b.No, app.RenumberCommand{Mode: "manual", No: no, Version: b.Version, ConfigVersion: cfg.Version})
	}
	if _, err = s.Renumber(ctx, "tester", "not-here", app.RenumberCommand{Mode: "manual", No: "ok", Version: 1, ConfigVersion: cfg.Version - 1}); !errors.Is(err, app.ErrMissing) {
		t.Fatalf("missing batch with different config: %v", err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, b := range []app.Batch{left, right} {
		go func(source app.Batch) {
			<-start
			_, err := rename(source, "同号-001")
			results <- err
		}(b)
	}
	close(start)
	one, two := <-results, <-results
	if !((one == nil && errors.Is(two, app.ErrConflict)) || (two == nil && errors.Is(one, app.ErrConflict))) {
		t.Fatalf("must have one winner: %v / %v", one, two)
	}
	winner, err := s.Get(ctx, "同号-001")
	if err != nil {
		t.Fatal(err)
	}
	if len(winner.Corrections) != 1 || len(winner.Issued) != 0 {
		t.Fatalf("no rule: %+v", winner)
	}
	src, err := s.Get(ctx, ref.No)
	if err != nil {
		t.Fatal(err)
	}
	if src.Version != ref.Version+1 || src.Note != ref.Note {
		t.Fatalf("reference version or note: %+v", src)
	}
	var links []string
	if json.Unmarshal(src.Values[link], &links) != nil || len(links) != 2 {
		t.Fatal(src)
	}
	for i, b := range []app.Batch{left, right} {
		want := b.No
		if want == winner.Corrections[0].Before {
			want = winner.No
		}
		if links[i] != want {
			t.Fatalf("wrong retired links %v", links)
		}
	}
	if err = s.Delete(ctx, "tester", winner.No, winner.Version); !errors.Is(err, app.ErrReferenced) {
		t.Fatalf("retired link lost: %v", err)
	}
	if err = s.Delete(ctx, "tester", ref.No, src.Version); err != nil {
		t.Fatal(err)
	}
	if _, err = rename(winner, ref.No); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("deleted number reused: %v", err)
	}
	regenerated, err := s.Renumber(ctx, "tester", winner.No, app.RenumberCommand{Mode: "regenerate", Version: winner.Version, ConfigVersion: cfg.Version})
	if err != nil || !strings.HasPrefix(regenerated.No, "GB-") {
		t.Fatal(regenerated, err)
	}
}
