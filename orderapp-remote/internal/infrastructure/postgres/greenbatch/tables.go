package greenbatch

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/greenbatch"
	pg "orderapp/internal/infrastructure/postgres"
)

const tableDDL = `
 CREATE TABLE IF NOT EXISTS @.green_record_tables(id text PRIMARY KEY,name text NOT NULL,version integer NOT NULL DEFAULT 1,cols jsonb NOT NULL);
 CREATE TABLE IF NOT EXISTS @.green_record_rows(table_id text NOT NULL REFERENCES @.green_record_tables(id),id text NOT NULL,
 version integer NOT NULL DEFAULT 1,vals jsonb NOT NULL,actor text NOT NULL,updated_at timestamptz NOT NULL DEFAULT now(),
 seq bigserial UNIQUE,PRIMARY KEY(table_id,id));
 CREATE INDEX IF NOT EXISTS green_record_rows_page ON @.green_record_rows(table_id,seq DESC);
 ALTER TABLE @.green_batch_tags ADD COLUMN IF NOT EXISTS deleted boolean NOT NULL DEFAULT false;
 ALTER TABLE @.green_record_tables ADD COLUMN IF NOT EXISTS scope text NOT NULL DEFAULT 'archive',
 ADD COLUMN IF NOT EXISTS batch_no text REFERENCES @.green_batches(no), ADD COLUMN IF NOT EXISTS field_id text,
 ADD COLUMN IF NOT EXISTS template_id text REFERENCES @.green_record_tables(id),
 ADD COLUMN IF NOT EXISTS legacy_source text REFERENCES @.green_record_tables(id),
 ADD COLUMN IF NOT EXISTS revision integer NOT NULL DEFAULT 1;
 CREATE UNIQUE INDEX IF NOT EXISTS green_table_slot ON @.green_record_tables(batch_no,field_id);
 CREATE UNIQUE INDEX IF NOT EXISTS green_template_source ON @.green_record_tables(legacy_source);
 INSERT INTO @.green_record_tables(id,name,cols,scope,legacy_source)
 SELECT gen_random_uuid()::text,t.name,t.cols,'template',t.id FROM @.green_record_tables t
 WHERE t.scope='archive' AND NOT EXISTS(SELECT 1 FROM @.green_record_tables m WHERE m.legacy_source=t.id)
 ON CONFLICT(legacy_source) DO NOTHING;
`

func missing(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return app.ErrMissing
	}
	return err
}
func scanTable(row pgx.Row) (app.Table, error) {
	var t app.Table
	err := row.Scan(&t.ID, &t.Name, &t.Version, &t.Columns)
	return t, missing(err)
}
func (s Store) table(ctx context.Context, q queryRow, id, scope, lock string) (app.Table, error) {
	return scanTable(q.QueryRow(ctx, s.sql("SELECT id,name,version,cols FROM @.green_record_tables WHERE id=$1 AND scope=$2 ")+lock, id, scope))
}
func (s Store) Table(ctx context.Context, id, scope string) (app.Table, error) {
	return s.table(ctx, s.pool, id, scope, "")
}
func (s Store) Tables(ctx context.Context, scope string) ([]app.Table, error) {
	rows, err := s.pool.Query(ctx, s.sql("SELECT id,name,version,cols FROM @.green_record_tables WHERE scope=$1 ORDER BY name,id"), scope)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []app.Table{}
	for rows.Next() {
		v, err := scanTable(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, v)
	}
	return result, rows.Err()
}
func (s Store) SaveTable(ctx context.Context, actor string, t app.Table, create bool) (app.Table, error) {
	t.Name = strings.TrimSpace(t.Name)
	if err := t.Validate(); err != nil {
		return t, err
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if create {
			result, err := tx.Exec(ctx, s.sql("INSERT INTO @.green_record_tables(id,name,cols,scope) VALUES ($1,$2,$3,'template') ON CONFLICT DO NOTHING"), t.ID, t.Name, t.Columns)
			if err != nil {
				return err
			}
			if result.RowsAffected() == 0 {
				t, err = s.table(ctx, tx, t.ID, "template", "")
				return err
			}
			t.Version = 1
		} else {
			old, err := s.table(ctx, tx, t.ID, "template", "FOR UPDATE")
			if err != nil {
				return err
			}
			if old.Version != t.Version {
				return app.ErrConflict
			}
			if err = s.validateColumns(ctx, tx, old, t); err != nil {
				return err
			}
			t.Version++
			if _, err = tx.Exec(ctx, s.sql("UPDATE @.green_record_tables SET name=$2,version=$3,cols=$4 WHERE id=$1"), t.ID, t.Name, t.Version, t.Columns); err != nil {
				return err
			}
		}
		return pg.AuditInsertTx(ctx, tx, s.schema, actor, "green_record_table", nil, "save_schema", nil, nil, nil, pg.AuditMeta{"table": t})
	})
	return t, err
}
func (s Store) validateColumns(ctx context.Context, tx pgx.Tx, old, next app.Table) error {
	byID := map[string]app.Column{}
	for _, col := range next.Columns {
		byID[col.ID] = col
	}
	for _, before := range old.Columns {
		after, ok := byID[before.ID]
		if !ok {
			return bad("删除列时请保留原列标识并移入已删除列")
		}
		if before.Kind != after.Kind || (before.Kind == "select" && !slices.Equal(before.Options, after.Options)) {
			var blocked bool
			err := tx.QueryRow(ctx, s.sql("SELECT EXISTS(SELECT 1 FROM @.green_record_rows WHERE table_id IN (SELECT id FROM @.green_record_tables WHERE template_id=$1 OR id=(SELECT legacy_source FROM @.green_record_tables WHERE id=$1)) AND vals ? $2 AND ($3 OR NOT ((vals->>$2)=ANY($4::text[]))))"), old.ID, before.ID, before.Kind != after.Kind, append([]string{}, after.Options...)).Scan(&blocked)
			if err != nil {
				return err
			}
			if blocked {
				return bad("该列已有记录，请删除旧列后新增列，或保留已用选项")
			}
		}
	}
	return nil
}

const rowFields = "id,version,vals,actor,updated_at"

func scanRecord(r pgx.Row) (app.Record, error) {
	var v app.Record
	err := r.Scan(&v.ID, &v.Version, &v.Values, &v.Actor, &v.UpdatedAt)
	return v, missing(err)
}
func (s Store) Records(ctx context.Context, id string, page int) ([]app.Record, error) {
	if _, err := s.Table(ctx, id, "archive"); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, s.sql("SELECT "+rowFields+" FROM @.green_record_rows WHERE table_id=$1 ORDER BY seq DESC LIMIT 50 OFFSET $2"), id, (page-1)*50)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []app.Record{}
	for rows.Next() {
		v, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, v)
	}
	return result, rows.Err()
}
func (s Store) ArchiveCorrections(ctx context.Context, id, row string, page int) ([]app.RowCorrection, error) {
	if _, err := s.Table(ctx, id, "archive"); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, s.sql(`SELECT actor,meta->>'at',meta->'before',meta->'after' FROM @.audit_logs
 WHERE entity_type='green_record_row' AND action='save_row' AND meta->>'table'=$1 AND meta->>'row'=$2
 AND jsonb_typeof(meta->'before')='object' ORDER BY (meta->>'at')::timestamptz DESC LIMIT 50 OFFSET $3`), id, row, (page-1)*50)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []app.RowCorrection{}
	for rows.Next() {
		var entry app.RowCorrection
		if err = rows.Scan(&entry.Actor, &entry.At, &entry.Before, &entry.After); err != nil {
			return nil, err
		}
		result = append(result, entry)
	}
	return result, rows.Err()
}
func (s Store) saveRecord(ctx context.Context, tx pgx.Tx, actor string, table app.Table, cmd app.RecordSave, create bool) (app.Record, error) {
	var saved app.Record
	if !app.ValidRecordID(cmd.ID) {
		return saved, bad("记录标识无效")
	}
	tableID := table.ID
	old, err := scanRecord(tx.QueryRow(ctx, s.sql("SELECT "+rowFields+" FROM @.green_record_rows WHERE table_id=$1 AND id=$2 FOR UPDATE"), tableID, cmd.ID))
	if cmd.SchemaVersion != table.Version {
		return saved, app.ErrConflict
	}
	if create && err == nil {
		saved = old
		return saved, nil
	}
	if !create && err != nil || create && !errors.Is(err, app.ErrMissing) {
		return saved, err
	}
	if !create && old.Version != cmd.Version {
		return saved, app.ErrConflict
	}
	values := map[string]json.RawMessage{}
	live := map[string]app.Column{}
	for _, c := range table.Columns {
		if !c.Deleted {
			live[c.ID] = c
		} else if raw, ok := old.Values[c.ID]; ok {
			values[c.ID] = raw
		}
	}
	for id, raw := range cmd.Values {
		c, ok := live[id]
		if !ok {
			return saved, bad("列已删除或不存在")
		}
		if string(raw) == "null" || string(raw) == `""` {
			continue
		}
		refs, err := c.ValidateValue(raw)
		if err != nil {
			return saved, err
		}
		if err = s.checkRefs(ctx, tx, c.Kind, "", refs); err != nil {
			return saved, err
		}
		values[id] = raw
	}
	query := "UPDATE @.green_record_rows SET vals=$3,actor=$4,updated_at=now(),version=version+1 WHERE table_id=$1 AND id=$2"
	if create {
		query = "INSERT INTO @.green_record_rows(table_id,id,vals,actor) VALUES($1,$2,$3,$4)"
	}
	saved, err = scanRecord(tx.QueryRow(ctx, s.sql(query+" RETURNING "+rowFields), tableID, cmd.ID, values, actor))
	if err != nil {
		return saved, err
	}
	if _, err = tx.Exec(ctx, s.sql("UPDATE @.green_record_tables SET revision=revision+1 WHERE id=$1"), tableID); err != nil {
		return saved, err
	}
	return saved, pg.AuditInsertTx(ctx, tx, s.schema, actor, "green_record_row", nil, "save_row", nil, nil, nil, pg.AuditMeta{"table": tableID, "row": cmd.ID, "before": old.Values, "after": values, "at": saved.UpdatedAt})
}
