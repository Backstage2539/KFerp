package greenbatch

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/greenbatch"
)

func TestShortNumberUsesOnlyTagsForSeriesAndReservesPrintedPrefixes(t *testing.T) {
	dsn := os.Getenv("ORDERAPP_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set ORDERAPP_TEST_DATABASE_URL for isolated database test")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `CREATE TEMP TABLE green_batch_series(tag_ids bigint[] PRIMARY KEY,last_no bigint NOT NULL);
	CREATE TEMP TABLE green_batches(no text PRIMARY KEY);
	CREATE TEMP TABLE green_batch_number_history(no text PRIMARY KEY);
	CREATE TEMP TABLE green_batch_prefixes(prefix text PRIMARY KEY,tag_ids bigint[] NOT NULL)`)
	if err != nil {
		t.Fatal(err)
	}
	store := Store{schema: "pg_temp"}
	check := func(parts []app.IssuedPart, issue bool, want string) {
		t.Helper()
		got, err := store.shortNumber(ctx, tx, parts, issue)
		if want == "" {
			if !errors.Is(err, app.ErrInvalid) {
				t.Fatalf("wanted a validation error, got %q %v", got, err)
			}
		} else if got != want || err != nil {
			t.Fatalf("want %s, got %q %v", want, got, err)
		}
	}
	text := func(value string) []app.IssuedPart { return []app.IssuedPart{{Segment: value}} }
	check(text("试验07"), false, "试验07-01")
	check(text("试验07"), true, "试验07-01")
	check(text("试验08"), true, "试验08-02")
	tag := []app.IssuedPart{{Segment: "VB", Tag: &app.Tag{ID: 23}}}
	check(tag, true, "VB-01")
	check(text("VB"), false, "")
	check(text("VB"), true, "")
	check(text("GB-20260307"), false, "")
	check(text(strings.Repeat("字", 700)), false, "")
	check(text("试验07"), true, "试验07-03")
}
