package greenbatch

import (
	"context"
	"fmt"
	app "orderapp/internal/application/greenbatch"
	"strconv"
	"strings"
	"time"
)

const batchDatesDDL = `
 ALTER TABLE @.green_batches ADD COLUMN IF NOT EXISTS created_at timestamptz, ADD COLUMN IF NOT EXISTS updated_at timestamptz;
 DO $$ BEGIN
 IF EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('@.audit_logs') AND attname='ts' AND NOT attisdropped) AND EXISTS(SELECT 1 FROM @.green_batches WHERE created_at IS NULL) THEN
  UPDATE @.green_batches b SET created_at=a.created_at, updated_at=a.updated_at FROM
   (SELECT entity_id,min(ts) FILTER(WHERE action='create') created_at,max(ts) updated_at FROM @.audit_logs WHERE entity_type='green_batch' GROUP BY entity_id) a
  WHERE b.id=a.entity_id AND b.created_at IS NULL;
  UPDATE @.green_batches b SET updated_at=greatest(b.updated_at,r.last_update)
  FROM (SELECT t.batch_no,max(rr.updated_at) last_update FROM @.green_record_tables t JOIN @.green_record_rows rr ON rr.table_id=t.id WHERE t.batch_no IS NOT NULL GROUP BY t.batch_no) r
  WHERE b.no=r.batch_no AND (b.updated_at IS NULL OR b.updated_at<r.last_update);
 END IF; END $$;
 UPDATE @.green_batches SET created_at=coalesce(created_at,'epoch'::timestamptz),updated_at=coalesce(updated_at,created_at,'epoch'::timestamptz) WHERE created_at IS NULL OR updated_at IS NULL;
 ALTER TABLE @.green_batches ALTER created_at SET DEFAULT now(), ALTER updated_at SET DEFAULT now();
 CREATE OR REPLACE FUNCTION @.touch_green_batch_table() RETURNS trigger LANGUAGE plpgsql AS $green$
 BEGIN
  UPDATE @.green_batches SET updated_at=now() WHERE no=NEW.batch_no;
  RETURN NEW;
 END $green$;
 CREATE OR REPLACE FUNCTION @.touch_green_batch_row() RETURNS trigger LANGUAGE plpgsql AS $green$
 BEGIN
  UPDATE @.green_batches SET updated_at=now() WHERE no=(SELECT batch_no FROM @.green_record_tables WHERE id=NEW.table_id);
  RETURN NEW;
 END $green$;
 CREATE OR REPLACE TRIGGER green_batch_table_touch AFTER INSERT OR UPDATE ON @.green_record_tables FOR EACH ROW WHEN(NEW.batch_no IS NOT NULL) EXECUTE FUNCTION @.touch_green_batch_table();
 CREATE OR REPLACE TRIGGER green_batch_row_touch AFTER INSERT OR UPDATE ON @.green_record_rows FOR EACH ROW EXECUTE FUNCTION @.touch_green_batch_row();
 CREATE INDEX IF NOT EXISTS green_batch_created_idx ON @.green_batches(created_at,id) WHERE deleted_at IS NULL;
 CREATE INDEX IF NOT EXISTS green_batch_updated_idx ON @.green_batches(updated_at,id) WHERE deleted_at IS NULL;
`

// Keep template presence (table_fields) separate from saved readings. Only
// instance columns are business fields. The lateral lookup can stop on the
// first row with a reading, even when the first few columns are blank.
const filledTableFields = `ARRAY(
 SELECT t.field_id FROM @.green_record_tables t
 CROSS JOIN LATERAL (
  SELECT FROM @.green_record_rows r
  WHERE r.table_id=t.id AND r.vals <> '{}'::jsonb AND EXISTS (
   SELECT FROM jsonb_array_elements(t.cols) c
   WHERE NOT coalesce((c->>'deleted')::boolean,false)
    AND (r.vals->>(c->>'id')) ~ U&'[^[:space:]\00A0\3000]'
  )
  LIMIT 1
 ) filled
 WHERE t.batch_no=b.no AND t.scope='instance'
 ORDER BY t.field_id)`

func (s Store) Query(ctx context.Context, q app.BatchQuery) (app.BatchPage, error) {
	out := app.BatchPage{Rows: []app.Batch{}}
	col, order, op := "created_at", "DESC", "<"
	if q.Sort == "updated" {
		col = "updated_at"
	} else if q.Sort != "" && q.Sort != "created" {
		return out, bad("排序字段无效")
	}
	if q.Order == "asc" {
		order, op = "ASC", ">"
	} else if q.Order != "" && q.Order != "desc" {
		return out, bad("排序方向无效")
	}
	if q.Filters == nil {
		q.Filters = map[string]string{}
	}
	args := []any{strings.TrimSpace(q.Search), q.Filters}
	// Use scalar membership, so rack 1 cannot match 10. Keys come from the
	// filter object while values are expanded only inside their own dimension.
	sql := `SELECT ` + strings.ReplaceAll(columns, "green_batches.no", "b.no") + `, ` + filledTableFields + `,
 NULLIF(b.updated_at,'epoch'::timestamptz), ` + col + `,id FROM @.green_batches b WHERE deleted_at IS NULL AND
 ($1='' OR strpos(lower(no),lower($1))>0 OR strpos(lower(note),lower($1))>0 OR EXISTS (SELECT 1 FROM jsonb_each(vals) v JOIN jsonb_array_elements((SELECT config->'fields' FROM @.green_batch_config WHERE singleton)) f
  ON f->>'id'=v.key AND coalesce(f->>'legacy_kind',f->>'kind') IN ('text','date','range','number','link') CROSS JOIN LATERAL jsonb_array_elements_text(CASE WHEN jsonb_typeof(v.value)='array' THEN v.value ELSE jsonb_build_array(v.value) END) x WHERE strpos(lower(x),lower($1))>0)
 OR EXISTS(SELECT FROM jsonb_array_elements(issued) i WHERE i->>'kind'='text' AND strpos(lower(i->>'value'),lower($1))>0)
 OR EXISTS(SELECT FROM @.green_record_tables t JOIN @.green_record_rows r ON r.table_id=t.id CROSS JOIN LATERAL jsonb_each_text(r.vals) v JOIN jsonb_array_elements(t.cols) col ON col->>'id'=v.key AND col->>'kind'<>'image' AND NOT coalesce((col->>'deleted')::boolean,false)
 WHERE t.batch_no=b.no AND strpos(lower(v.value),lower($1))>0))
 AND NOT EXISTS (SELECT FROM jsonb_each_text($2::jsonb) f WHERE (coalesce(vals->f.key,'null'::jsonb)=to_jsonb(f.value) OR (jsonb_typeof(vals->f.key)='array' AND vals->f.key ? f.value)) IS NOT TRUE)`
	limit := 10
	if q.Cursor != "" {
		t, id, ok := strings.Cut(q.Cursor, "|")
		at, err := time.Parse(time.RFC3339Nano, t)
		if !ok || err != nil {
			return out, bad("游标无效")
		}
		last, err := strconv.ParseInt(id, 10, 64)
		if err != nil || last <= 0 {
			return out, bad("游标无效")
		}
		args = append(args, at, last)
		sql += " AND (" + col + ",id)" + op + "($3,$4)"
		limit = 5
	}
	sql += " ORDER BY " + col + " " + order + ",id " + order + fmt.Sprintf(" LIMIT %d", limit+1)
	rows, err := s.pool.Query(ctx, s.sql(sql), args...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	var cursor string
	for rows.Next() {
		if len(out.Rows) == limit {
			out.Next = cursor
			break
		}
		var b app.Batch
		var at time.Time
		var id int64
		if err = rows.Scan(&b.No, &b.Note, &b.Version, &b.Values, &b.Display, &b.Issued, &b.Corrections, &b.NumberFields, &b.TableFields, &b.FilledTableFields, &b.UpdatedAt, &at, &id); err != nil {
			return out, err
		}
		cursor = fmt.Sprintf("%s|%d", at.UTC().Format(time.RFC3339Nano), id)
		out.Rows = append(out.Rows, b)
	}
	return out, rows.Err()
}
