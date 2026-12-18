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
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`SELECT op.id,op.name,op.status='active',coalesce(v.id,0),coalesce(v.note,''),coalesce(v.image_ids,'{}')
 FROM %[1]s.manufacturing_operations op LEFT JOIN LATERAL (SELECT id,note,image_ids FROM %[1]s.customer_operation_note_versions
 WHERE customer_id=$1 AND operation_id=op.id ORDER BY id DESC LIMIT 1)v ON true
 WHERE op.status='active' OR v.note<>'' OR cardinality(v.image_ids)>0 ORDER BY op.name,op.id`, r.schema), customer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []operationnote.Option{}
	for rows.Next() {
		var o operationnote.Option
		if err = rows.Scan(&o.ID, &o.Name, &o.Active, &o.Revision, &o.Text, &o.ImageIDs); err != nil {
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
	err = tx.QueryRow(ctx, fmt.Sprintf("SELECT id,note,image_ids FROM %s.customer_operation_note_versions WHERE customer_id=$1 AND operation_id=$2 ORDER BY id DESC LIMIT 1", r.schema), c.CustomerID, c.OperationID).Scan(&previous.Revision, &previous.Text, &previous.ImageIDs)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	if previous.Revision != c.Revision {
		return out, operationnote.ErrChanged
	}
	if !active && (len(c.Images)+len(c.ImageIDs) > 0 || strings.TrimSpace(c.Text) != "") {
		return out, fmt.Errorf("此工序已停用")
	}
	out.Text = strings.TrimSpace(c.Text)
	out.ImageIDs = make([]int64, 0, len(c.ImageIDs)+len(c.Images))
	for _, id := range c.ImageIDs {
		if !slices.Contains(previous.ImageIDs, id) || slices.Contains(out.ImageIDs, id) {
			return out, fmt.Errorf("参考图片已变更，请刷新")
		}
		out.ImageIDs = append(out.ImageIDs, id)
	}
	for _, img := range c.Images {
		var id int64
		err = tx.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s.customer_operation_note_images(customer_id,operation_id,content_type,original,thumbnail) VALUES($1,$2,$3,$4,$5) RETURNING id", r.schema), c.CustomerID, c.OperationID, img.ContentType, img.Data, img.Thumbnail).Scan(&id)
		if err != nil {
			return out, err
		}
		out.ImageIDs = append(out.ImageIDs, id)
	}
	if out.Text == previous.Text && slices.Equal(out.ImageIDs, previous.ImageIDs) {
		return previous, nil
	}
	err = tx.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s.customer_operation_note_versions(customer_id,operation_id,note,image_ids) VALUES($1,$2,$3,$4) RETURNING id", r.schema), c.CustomerID, c.OperationID, out.Text, out.ImageIDs).Scan(&out.Revision)
	if err != nil {
		return out, err
	}
	err = db.AuditInsertTx(ctx, tx, r.schema, c.Actor, "customer", &c.CustomerID, "update", db.StrPtr("customer_operation_note"), &previous.Text, &out.Text, db.AuditMeta{"operation_id": c.OperationID, "previous_revision": previous.Revision, "revision": out.Revision, "image_ids": out.ImageIDs})
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

func (r Repository) OperationNoteImage(ctx context.Context, customer, operation, id int64, thumb bool) (operationnote.Image, error) {
	var img operationnote.Image
	err := r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT CASE WHEN $4 THEN 'image/jpeg' ELSE content_type END,CASE WHEN $4 THEN thumbnail ELSE original END
 FROM %[1]s.customer_operation_note_images WHERE customer_id=$1 AND operation_id=$2 AND id=$3 AND id=ANY((SELECT image_ids FROM %[1]s.customer_operation_note_versions WHERE customer_id=$1 AND operation_id=$2 ORDER BY id DESC LIMIT 1)::bigint[])`, r.schema), customer, operation, id, thumb).Scan(&img.ContentType, &img.Data)
	return img, err
}
