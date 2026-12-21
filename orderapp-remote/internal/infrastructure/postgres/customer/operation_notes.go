package customer

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"orderapp/internal/domain/operationnote"
	db "orderapp/internal/infrastructure/postgres"
	"slices"
	"strings"
)

func (r Repository) OperationNotes(ctx context.Context, customer int64) ([]operationnote.Option, error) {
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`SELECT op.id,op.name,op.status='active',coalesce(v.id,0),coalesce(v.note,''),coalesce(v.image_ids,'{}'),v.entries
 FROM %[1]s.manufacturing_operations op LEFT JOIN LATERAL (SELECT id,note,image_ids,entries FROM %[1]s.customer_operation_note_versions
 WHERE customer_id=$1 AND operation_id=op.id ORDER BY id DESC LIMIT 1)v ON true
 WHERE op.status='active' OR v.note<>'' OR cardinality(v.image_ids)>0 ORDER BY op.name,op.id`, r.schema), customer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []operationnote.Option{}
	for rows.Next() {
		var o operationnote.Option
		if err = rows.Scan(&o.ID, &o.Name, &o.Active, &o.Revision, &o.Text, &o.ImageIDs, &o.Entries); err != nil {
			return nil, err
		}
		items = append(items, o)
	}
	return items, rows.Err()
}

func (r Repository) SaveOperationNote(ctx context.Context, c operationnote.Save) (operationnote.Note, error) {
	var out operationnote.Note
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	// Serialize edits, including concurrent first saves, without locking any production task.
	var owner int64
	if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT id FROM %s.customers WHERE id=$1 FOR UPDATE", r.schema), c.CustomerID).Scan(&owner); err != nil {
		return out, err
	}
	var active bool
	if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT status='active' FROM %s.manufacturing_operations WHERE id=$1 FOR SHARE", r.schema), c.OperationID).Scan(&active); err != nil {
		return out, err
	}
	var previous operationnote.Note
	err = tx.QueryRow(ctx, fmt.Sprintf("SELECT id,note,image_ids,entries FROM %s.customer_operation_note_versions WHERE customer_id=$1 AND operation_id=$2 ORDER BY id DESC LIMIT 1", r.schema), c.CustomerID, c.OperationID).Scan(&previous.Revision, &previous.Text, &previous.ImageIDs, &previous.Entries)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	if previous.Revision != c.Revision {
		return out, operationnote.ErrChanged
	}
	entries := c.NewEntries
	if entries == nil {
		if len(previous.Entries) > 1 {
			return out, operationnote.ErrChanged
		}
		entries = []operationnote.EntryUpload{{
			Entry:         operationnote.Entry{Text: c.Text, ImageIDs: c.ImageIDs},
			NewImageCount: len(c.Images),
		}}
	}
	if err = validateOperationNoteEntries(entries, previous.ImageIDs, len(c.Images), active); err != nil {
		return out, err
	}
	out.Entries = make([]operationnote.Entry, 0, len(entries))
	out.ImageIDs = make([]int64, 0, len(c.Images)+len(previous.ImageIDs))
	texts := make([]string, 0, len(entries))
	nextImage := 0
	for _, input := range entries {
		entry := operationnote.Entry{Text: strings.TrimSpace(input.Text), ImageIDs: append([]int64{}, input.ImageIDs...)}
		for _, img := range c.Images[nextImage : nextImage+input.NewImageCount] {
			var id int64
			err = tx.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s.customer_operation_note_images(customer_id,operation_id,content_type,original,thumbnail) VALUES($1,$2,$3,$4,$5) RETURNING id", r.schema), c.CustomerID, c.OperationID, img.ContentType, img.Data, img.Thumbnail).Scan(&id)
			if err != nil {
				return out, err
			}
			entry.ImageIDs = append(entry.ImageIDs, id)
		}
		nextImage += input.NewImageCount
		if entry.Text == "" && len(entry.ImageIDs) == 0 {
			continue
		}
		if entry.Text != "" {
			texts = append(texts, entry.Text)
		}
		out.Entries = append(out.Entries, entry)
		out.ImageIDs = append(out.ImageIDs, entry.ImageIDs...)
	}
	if slices.EqualFunc(out.Entries, previous.GroupedEntries(), func(a, b operationnote.Entry) bool {
		return a.Text == b.Text && slices.Equal(a.ImageIDs, b.ImageIDs)
	}) {
		return previous, nil
	}
	// Keep legacy read fields and image authorization in sync with the grouped entries.
	out.Text = strings.Join(texts, "\n\n")
	err = tx.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s.customer_operation_note_versions(customer_id,operation_id,note,image_ids,entries) VALUES($1,$2,$3,$4,$5) RETURNING id", r.schema), c.CustomerID, c.OperationID, out.Text, out.ImageIDs, out.Entries).Scan(&out.Revision)
	if err != nil {
		return out, err
	}
	err = db.AuditInsertTx(ctx, tx, r.schema, c.Actor, "customer", &c.CustomerID, "update", db.StrPtr("customer_operation_note"), &previous.Text, &out.Text, db.AuditMeta{"operation_id": c.OperationID, "previous_revision": previous.Revision, "revision": out.Revision, "image_ids": out.ImageIDs, "entries": out.Entries})
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

func validateOperationNoteEntries(entries []operationnote.EntryUpload, previousImageIDs []int64, uploads int, active bool) error {
	remaining := uploads
	used := make(map[int64]bool)
	for _, entry := range entries {
		if entry.NewImageCount < 0 || entry.NewImageCount > remaining {
			return fmt.Errorf("参考图片数量与备注不匹配")
		}
		remaining -= entry.NewImageCount
		if !active && (len(entry.ImageIDs) > 0 || entry.NewImageCount > 0 || strings.TrimSpace(entry.Text) != "") {
			return fmt.Errorf("此工序已停用")
		}
		for _, id := range entry.ImageIDs {
			if used[id] || !slices.Contains(previousImageIDs, id) {
				return fmt.Errorf("参考图片已变更，请刷新")
			}
			used[id] = true
		}
	}
	if remaining != 0 {
		return fmt.Errorf("参考图片数量与备注不匹配")
	}
	return nil
}

func (r Repository) OperationNoteImage(ctx context.Context, customer, operation, id int64, thumb bool) (operationnote.Image, error) {
	var img operationnote.Image
	err := r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT CASE WHEN $4 THEN 'image/jpeg' ELSE content_type END,CASE WHEN $4 THEN thumbnail ELSE original END
 FROM %[1]s.customer_operation_note_images WHERE customer_id=$1 AND operation_id=$2 AND id=$3 AND id=ANY((SELECT image_ids FROM %[1]s.customer_operation_note_versions WHERE customer_id=$1 AND operation_id=$2 ORDER BY id DESC LIMIT 1)::bigint[])`, r.schema), customer, operation, id, thumb).Scan(&img.ContentType, &img.Data)
	return img, err
}
