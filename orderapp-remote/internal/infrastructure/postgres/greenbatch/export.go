package greenbatch

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/xuri/excelize/v2"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	app "orderapp/internal/application/greenbatch"
	"slices"
	"strings"
	"time"
	"unicode"
)

type workbook struct {
	photoRow int
	file     *excelize.File
	store    Store
	tx       pgx.Tx
	photos   bool
	used     map[string]bool
}

func (w *workbook) sheet(no, name string) (string, error) {
	base := strings.Trim(strings.Map(func(r rune) rune {
		if strings.ContainsRune("[]:*?/\\", r) || unicode.IsControl(r) {
			return '－'
		}
		return r
	}, no+"－"+name), "' ")
	for n := 1; ; n++ {
		suffix := ""
		if n > 1 {
			suffix = fmt.Sprintf(" (%d)", n)
		}
		label := []rune(base)
		if len(label) > 31-len(suffix) {
			label = label[:31-len(suffix)]
		}
		sheet := strings.TrimRight(string(label), "'") + suffix
		key := strings.ToLower(sheet)
		if !w.used[key] {
			w.used[key] = true
			_, err := w.file.NewSheet(sheet)
			return sheet, err
		}
	}
}

func (w *workbook) value(ctx context.Context, sheet string, col, row int, kind string, raw json.RawMessage) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	cell, err := excelize.CoordinatesToCellName(col, row)
	if err != nil {
		return err
	}
	if kind == "image" {
		if !w.photos {
			return w.file.SetCellStr(sheet, cell, "有照片")
		}
		var id string
		if err = json.Unmarshal(raw, &id); err != nil {
			return err
		}
		var mime string
		var content []byte
		if err = w.tx.QueryRow(ctx, w.store.sql("SELECT mime,content FROM @.green_batch_photos WHERE id::text=$1"), id).Scan(&mime, &content); err != nil {
			return err
		}
		if len(content) >= app.PhotoLimit {
			mime, content, err = app.CompactPhoto(ctx, content)
			if err != nil {
				return err
			}
		}
		ext := map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif"}[mime]
		if err = w.file.SetRowHeight(sheet, row, 72); err != nil {
			return err
		}
		return w.file.AddPictureFromBytes(sheet, cell, &excelize.Picture{Extension: ext, File: content, Format: &excelize.GraphicOptions{AutoFit: true, LockAspectRatio: true, AltText: "记录照片"}})
	}
	if kind == "number" {
		var n float64
		if json.Unmarshal(raw, &n) == nil {
			return w.file.SetCellValue(sheet, cell, n)
		}
	}
	var names []string
	if raw[0] == '[' && json.Unmarshal(raw, &names) == nil {
		return w.file.SetCellStr(sheet, cell, strings.Join(names, "、"))
	}
	return w.file.SetCellStr(sheet, cell, rawText(raw))
}

// Keep the summary one row per batch. Galleries get one picture per row on a detail sheet.
func (w *workbook) batchValue(ctx context.Context, sheet string, col, row int, no, name, kind string, raw json.RawMessage) error {
	if kind != "image" || len(raw) == 0 || raw[0] != '[' {
		return w.value(ctx, sheet, col, row, kind, raw)
	}
	var photos []json.RawMessage
	if err := json.Unmarshal(raw, &photos); err != nil {
		return err
	}
	if len(photos) == 1 {
		return w.value(ctx, sheet, col, row, kind, photos[0])
	}
	cell, err := excelize.CoordinatesToCellName(col, row)
	if err != nil {
		return err
	}
	if err = w.file.SetCellStr(sheet, cell, fmt.Sprintf("%d 张照片", len(photos))); err != nil || !w.photos || len(photos) == 0 {
		return err
	}
	const gallery = "批次照片"
	if w.photoRow == 0 {
		if _, err = w.file.NewSheet(gallery); err != nil {
			return err
		}
		if err = w.header(gallery, []string{"批次号", "维度", "序号", "照片"}); err != nil {
			return err
		}
		w.photoRow = 1
	}
	if err = w.file.SetCellHyperLink(sheet, cell, fmt.Sprintf("'%s'!A%d", gallery, w.photoRow+1), "Location"); err != nil {
		return err
	}
	for i, photo := range photos {
		w.photoRow++
		data := []interface{}{no, name, i + 1}
		if err = w.file.SetSheetRow(gallery, fmt.Sprintf("A%d", w.photoRow), &data); err != nil {
			return err
		}
		if err = w.value(ctx, gallery, 4, w.photoRow, "image", photo); err != nil {
			return err
		}
	}
	return nil
}
func (w *workbook) header(sheet string, labels []string) error {
	for i, label := range labels {
		cell, err := excelize.CoordinatesToCellName(i+1, 1)
		if err != nil {
			return err
		}
		if err = w.file.SetCellStr(sheet, cell, label); err != nil {
			return err
		}
	}
	col, err := excelize.ColumnNumberToName(len(labels))
	if err != nil {
		return err
	}
	return w.file.SetColWidth(sheet, "A", col, 24)
}
func (w *workbook) detail(ctx context.Context, b app.Batch, f app.Field) (string, error) {
	state, err := w.store.instance(ctx, w.tx, b.No, f)
	if err != nil || state.Table == nil || state.Count == 0 {
		return "", err
	}
	sheet, err := w.sheet(b.No, f.Name)
	if err != nil {
		return "", err
	}
	table := state.Table
	cols := map[string]app.Column{}
	for _, c := range table.Columns {
		cols[c.ID] = c
	}
	layout := table.Layout(table.ColumnOrder)
	labels := []string{"批次号", "维度"}
	meta := map[string]string{":row": "序号", ":time": "时间", ":actor": "操作人"}
	for _, id := range layout {
		label := meta[id]
		if label == "" {
			label = cols[id].Name
		}
		labels = append(labels, label)
	}
	if err = w.header(sheet, labels); err != nil {
		return "", err
	}
	rows, err := w.tx.Query(ctx, w.store.sql("SELECT "+rowFields+" FROM @.green_record_rows WHERE table_id=$1 ORDER BY row_no"), table.ID)
	if err != nil {
		return "", err
	}
	records, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (app.Record, error) { return scanRecord(r) })
	if err != nil {
		return "", err
	}
	for i, r := range records {
		row := i + 2
		if err = w.file.SetCellStr(sheet, fmt.Sprintf("A%d", row), b.No); err != nil {
			return "", err
		}
		if err = w.file.SetCellStr(sheet, fmt.Sprintf("B%d", row), f.Name); err != nil {
			return "", err
		}
		for j, id := range layout {
			cell, e := excelize.CoordinatesToCellName(j+3, row)
			if e != nil {
				return "", e
			}
			switch id {
			case ":row":
				err = w.file.SetCellValue(sheet, cell, r.RowNo)
			case ":time":
				if r.CreatedAt != nil {
					err = w.file.SetCellStr(sheet, cell, r.CreatedAt.In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04:05"))
				}
			case ":actor":
				actor := r.CreatedBy
				if parts := strings.SplitN(actor, ":", 3); len(parts) == 3 && parts[0] == "mini-employee" {
					actor = parts[2]
				}
				err = w.file.SetCellStr(sheet, cell, actor)
			default:
				err = w.value(ctx, sheet, j+3, row, cols[id].Kind, r.Values[id])
			}
			if err != nil {
				return "", err
			}
		}
	}
	return sheet, nil
}
func (s Store) Export(ctx context.Context, photos bool) ([]byte, error) {
	const summary = "批次总表"
	file := excelize.NewFile()
	defer file.Close()
	if err := file.SetSheetName("Sheet1", summary); err != nil {
		return nil, err
	}
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		w := workbook{file: file, store: s, tx: tx, photos: photos, used: map[string]bool{summary: true}}
		cfg, err := s.config(ctx, tx, "")
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, s.sql("SELECT "+columns+" FROM @.green_batches WHERE deleted_at IS NULL ORDER BY id"))
		if err != nil {
			return err
		}
		batches, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (app.Batch, error) { return scanBatch(r) })
		if err != nil {
			return err
		}
		labels := []string{"批次号"}
		for _, f := range cfg.Fields {
			labels = append(labels, f.Name)
		}
		// Hand-entered numbering segments can survive retirement of their rule.
		custom := map[string]int{}
		for _, b := range batches {
			for _, part := range b.Issued {
				if part.Kind == "text" && custom[part.Field] == 0 {
					labels = append(labels, part.FieldName)
					custom[part.Field] = len(labels)
				}
			}
		}
		labels = append(labels, "批次备注")
		if err = w.header(summary, labels); err != nil {
			return err
		}
		for i, b := range batches {
			if err = ctx.Err(); err != nil {
				return err
			}
			row := i + 2
			if err = file.SetCellStr(summary, fmt.Sprintf("A%d", row), b.No); err != nil {
				return err
			}
			noteCell, e := excelize.CoordinatesToCellName(len(labels), row)
			if e != nil {
				return e
			}
			if err = file.SetCellStr(summary, noteCell, b.Note); err != nil {
				return err
			}
			for j, f := range cfg.Fields {
				kind := f.Kind
				if kind == "table" && slices.Contains(b.TableFields, f.ID) {
					sheet, err := w.detail(ctx, b, f)
					if err != nil {
						return err
					}
					if sheet != "" {
						cell, e := excelize.CoordinatesToCellName(j+2, row)
						if e != nil {
							return e
						}
						if e = file.SetCellStr(summary, cell, sheet); e != nil {
							return e
						}
						if e = file.SetCellHyperLink(summary, cell, "'"+strings.ReplaceAll(sheet, "'", "''")+"'!A1", "Location"); e != nil {
							return e
						}
						continue
					}
					kind = f.LegacyKind
				}
				if kind == "table" {
					kind = f.LegacyKind
				}
				if err = w.batchValue(ctx, summary, j+2, row, b.No, f.Name, kind, b.Values[f.ID]); err != nil {
					return err
				}
			}
			for _, part := range b.Issued {
				if part.Kind == "text" {
					cell, e := excelize.CoordinatesToCellName(custom[part.Field], row)
					if e != nil {
						return e
					}
					if e = file.SetCellStr(summary, cell, part.Value); e != nil {
						return e
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out, err := file.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
