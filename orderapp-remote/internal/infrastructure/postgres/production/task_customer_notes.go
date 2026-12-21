package production

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"orderapp/internal/domain/operationnote"
	"slices"
)

// Both image reads and the task list resolve the same versions in a single database snapshot.
const taskNoteVersions = `WITH cards AS (
 SELECT id,work_order_id,operation_id,status FROM %[1]s.job_cards WHERE id=ANY($1::bigint[])
 ), queued AS (
 SELECT DISTINCT work_order_id,operation_id FROM cards c WHERE status IN ('pending','ready','released')
 AND EXISTS(SELECT 1 FROM %[1]s.customer_operation_note_versions v WHERE v.operation_id=c.operation_id)
 ), live AS MATERIALIZED (
 SELECT q.*,n.* FROM queued q CROSS JOIN LATERAL %[1]s.current_task_customer_notes(q.work_order_id,q.operation_id) n
 ), versions AS (
 SELECT c.id card_id,n.customer_id,n.customer_name,n.revision FROM cards c JOIN live n USING(work_order_id,operation_id) WHERE c.status IN ('pending','ready','released')
 UNION ALL SELECT c.id,s.customer_id,s.customer_name,s.revision FROM cards c JOIN %[1]s.job_card_customer_notes s ON s.job_card_id=c.id WHERE c.status NOT IN ('pending','ready','released')
 ) `

func (r Repository) TaskCustomerNotes(ctx context.Context, ids []int64) (map[int64][]operationnote.CustomerNote, error) {
	return loadTaskNotes(ctx, r.pool, r.schema, ids)
}

func loadTaskNotes(ctx context.Context, queryer workOrderDependencyQuerier, schema string, ids []int64) (map[int64][]operationnote.CustomerNote, error) {
	out := make(map[int64][]operationnote.CustomerNote)
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := queryer.Query(ctx, fmt.Sprintf(taskNoteVersions+`SELECT s.card_id,s.customer_id,s.customer_name,v.id,v.note,v.image_ids,v.entries FROM versions s JOIN %[1]s.customer_operation_note_versions v ON v.id=s.revision ORDER BY s.card_id,s.customer_id`, schema), ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var card int64
		var n operationnote.CustomerNote
		if err = rows.Scan(&card, &n.CustomerID, &n.CustomerName, &n.Revision, &n.Text, &n.ImageIDs, &n.Entries); err != nil {
			return nil, err
		}
		out[card] = append(out[card], n)
	}
	return out, rows.Err()
}

func (r Repository) TaskCustomerNoteImage(ctx context.Context, card, image int64, thumb bool) (operationnote.Image, error) {
	var img operationnote.Image
	err := r.pool.QueryRow(ctx, fmt.Sprintf(taskNoteVersions+`SELECT CASE WHEN $3 THEN 'image/jpeg' ELSE i.content_type END,CASE WHEN $3 THEN i.thumbnail ELSE i.original END
 FROM versions s JOIN %[1]s.customer_operation_note_versions v ON v.id=s.revision JOIN %[1]s.customer_operation_note_images i ON i.id=ANY(v.image_ids) WHERE i.id=$2 LIMIT 1`, r.schema), []int64{card}, image, thumb).Scan(&img.ContentType, &img.Data)
	return img, err
}

// Validate the versions actually captured by the status transition inside its posting transaction.
func checkSeenCustomerNotes(ctx context.Context, tx pgx.Tx, schema string, card int64, seen []int64) error {
	if seen == nil {
		return nil
	}
	var frozen []int64
	if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT coalesce(array_agg(revision ORDER BY revision),'{}') FROM %s.job_card_customer_notes WHERE job_card_id=$1", schema), card).Scan(&frozen); err != nil {
		return err
	}
	expected := slices.Clone(seen)
	slices.Sort(expected)
	if !slices.Equal(expected, frozen) {
		return fmt.Errorf("客户工序备注已更新，请刷新工位并重新核对图文")
	}
	return nil
}
