package greenbatch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xuri/excelize/v2"
	app "orderapp/internal/application/greenbatch"
)

func TestNotesAndOrderedPhotos(t *testing.T) {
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
	base := New(pool, fmt.Sprintf("notes%d", time.Now().UnixNano()))
	s, err := base.External(ctx, 11)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DROP SCHEMA "+s.schema+" CASCADE")
	cfg, err := s.Config(ctx)
	if err != nil {
		t.Fatal(err)
	}
	multiple := true
	change := app.Change{Action: "field", ID: "photo", Multiple: &multiple, Version: cfg.Version}
	cfg, err = s.Change(ctx, "test", change)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err = png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 3, 3))); err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for i := 0; i < 2; i++ {
		id, e := s.AddPhoto(ctx, "test", "image/png", buf.Bytes())
		if e != nil {
			t.Fatal(e)
		}
		ids = append(ids, id)
	}
	raw := func(ids []string) json.RawMessage { v, _ := json.Marshal(ids); return v }
	note := "摊薄翻晒\n次日复查"
	var fields []string
	for _, f := range cfg.Fields {
		fields = append(fields, f.ID)
	}
	if cfg.Selection(fields[:10]) != nil || cfg.Selection(fields[:11]) == nil {
		t.Fatal("expected ten display fields to be the limit")
	}
	cmd := app.Save{RequestID: "notes-photos-01", ConfigVersion: cfg.Version, Note: &note, Batch: app.Batch{Values: map[string]json.RawMessage{"photo": raw(ids)}}}
	batch, err := s.Save(ctx, "test", 11, "", cmd)
	if err != nil {
		t.Fatal(err)
	}
	page, err := s.Query(ctx, app.BatchQuery{Search: "翻晒"})
	if err != nil || len(page.Rows) != 1 || page.Rows[0].UpdatedAt == nil || page.Rows[0].Note != note || !sameSelection(page.Rows[0].Values["photo"], raw(ids)) {
		t.Fatalf("search %#v %v", page, err)
	}
	created := *page.Rows[0].UpdatedAt
	for _, include := range []bool{false, true} {
		data, e := s.Export(ctx, include)
		if e != nil {
			t.Fatal(e)
		}
		book, e := excelize.OpenReader(bytes.NewReader(data))
		if e != nil {
			t.Fatal(e)
		}
		rows, e := book.GetRows("批次总表")
		if e != nil || len(rows) < 2 || rows[1][len(rows[1])-1] != note {
			t.Fatalf("summary %v %v", rows, e)
		}
		if include {
			for _, cell := range []string{"D2", "D3"} {
				pics, e := book.GetPictures("批次照片", cell)
				if e != nil || len(pics) != 1 {
					t.Fatalf("%s pictures %v %v", cell, pics, e)
				}
			}
		} else if len(book.GetSheetList()) != 1 {
			t.Fatal(book.GetSheetList())
		}
		book.Close()
	}
	cmd.Version = batch.Version
	cmd.Note = nil
	for _, bad := range [][]string{{ids[0], "not-in-this-ledger"}, {ids[0], ids[0]}} {
		cmd.Values["photo"] = raw(bad)
		if _, err = s.Save(ctx, "test", 11, batch.No, cmd); !errors.Is(err, app.ErrInvalid) {
			t.Fatalf("accepted bad refs %v %v", bad, err)
		}
	}
	multiple = false
	change.Version = cfg.Version
	cfg, err = s.Change(ctx, "test", change)
	if err != nil {
		t.Fatal(err)
	}
	cmd.ConfigVersion = cfg.Version
	cmd.Values["photo"] = raw(ids)
	batch, err = s.Save(ctx, "test", 11, batch.No, cmd)
	if err != nil || batch.Note != note {
		t.Fatalf("old client %v %v", batch, err)
	}
	cmd.Version = 0
	cmd.RequestID = "notes-photos-02"
	if _, err = s.Save(ctx, "test", 11, "", cmd); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("single-select accepted new gallery %v", err)
	}
	empty := ""
	cmd.Note = &empty
	cmd.Version = batch.Version
	cmd.Values["photo"], _ = json.Marshal(ids[1])
	batch, err = s.Save(ctx, "test", 11, batch.No, cmd)
	if err != nil || batch.Note != "" {
		t.Fatalf("replace and clear %v %v", batch, err)
	}
	page, err = s.Query(ctx, app.BatchQuery{Search: batch.No, Sort: "created"})
	if err != nil || len(page.Rows) != 1 || page.Rows[0].UpdatedAt == nil || !page.Rows[0].UpdatedAt.After(created) {
		t.Fatalf("actual update time under creation sort %v %v", page, err)
	}
}
