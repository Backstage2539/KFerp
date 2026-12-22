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
func (s Store) table(ctx context.Context, q queryRow, id, lock string) (app.Table, error) {
	return scanTable(q.QueryRow(ctx, s.sql("SELECT id,name,version,cols FROM @.green_record_tables WHERE id=$1 ")+lock, id))
}
func (s Store) Table(ctx context.Context, id string) (app.Table, error) {
	return s.table(ctx, s.pool, id, "")
}
func (s Store) Tables(ctx context.Context) ([]app.Table, error) {
	rows, err := s.pool.Query(ctx, s.sql("SELECT id,name,version,cols FROM @.green_record_tables ORDER BY name,id"))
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
			result, err := tx.Exec(ctx, s.sql("INSERT INTO @.green_record_tables(id,name,cols) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING"), t.ID, t.Name, t.Columns)
			if err != nil {
				return err
			}
			if result.RowsAffected() == 0 {
				t, err = s.table(ctx, tx, t.ID, "")
				return err
			}
			t.Version = 1
		} else {
			old, err := s.table(ctx, tx, t.ID, "FOR UPDATE")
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
			err := tx.QueryRow(ctx, s.sql("SELECT EXISTS(SELECT 1 FROM @.green_record_rows WHERE table_id=$1 AND vals ? $2 AND ($3 OR NOT ((vals->>$2)=ANY($4::text[]))))"), old.ID, before.ID, before.Kind != after.Kind, append([]string{}, after.Options...)).Scan(&blocked)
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
func (s Store) BindTable(ctx context.Context, actor, field string, b app.Binding) (app.Config, error) {
	var cfg app.Config
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		cfg, err = s.config(ctx, tx, "FOR UPDATE")
		if err != nil {
			return err
		}
		if cfg.Version != b.Version {
			return app.ErrConflict
		}
		i := slices.IndexFunc(cfg.Fields, func(f app.Field) bool { return f.Active && f.ID == field })
		if i < 0 {
			return app.ErrMissing
		}
		if cfg.Numbered(field) {
			return bad("请先在批次号规则中移除此维度")
		}
		if _, err = s.table(ctx, tx, b.TableID, ""); err != nil {
			return err
		}
		old := cfg.Fields[i].TableID
		if old == b.TableID {
			return nil
		}
		cfg.Fields[i].TableID = b.TableID
		cfg.Version++
		if _, err = tx.Exec(ctx, s.sql("UPDATE @.green_batch_config SET config=$1 WHERE singleton"), cfg); err != nil {
			return err
		}
		return pg.AuditInsertTx(ctx, tx, s.schema, actor, "green_batch_config", nil, "bind_table", &field, &old, &b.TableID, nil)
	})
	return cfg, err
}

const rowFields = "id,version,vals,actor,updated_at"

func scanRecord(r pgx.Row) (app.Record, error) {
	var v app.Record
	err := r.Scan(&v.ID, &v.Version, &v.Values, &v.Actor, &v.UpdatedAt)
	return v, missing(err)
}
func (s Store) Records(ctx context.Context, id string, page int) ([]app.Record, error) {
	if _, err := s.Table(ctx, id); err != nil {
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
func (s Store) SaveRecord(ctx context.Context, actor, tableID string, cmd app.RecordSave, create bool) (app.Record, error) {
	var saved app.Record
	if !app.ValidRecordID(cmd.ID) {
		return saved, bad("记录标识无效")
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		table, err := s.table(ctx, tx, tableID, "FOR SHARE")
		if err != nil {
			return err
		}
		if create {
			if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "green-row:"+tableID+":"+cmd.ID); err != nil {
				return err
			}
		}
		old, err := scanRecord(tx.QueryRow(ctx, s.sql("SELECT "+rowFields+" FROM @.green_record_rows WHERE table_id=$1 AND id=$2 FOR UPDATE"), tableID, cmd.ID))
		if create && err == nil {
			saved = old
			return nil
		}
		if !create && err != nil || create && !errors.Is(err, app.ErrMissing) {
			return err
		}
		if table.Version != cmd.SchemaVersion || !create && old.Version != cmd.Version {
			return app.ErrConflict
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
				return bad("列已删除或不存在")
			}
			if string(raw) == "null" || string(raw) == `""` {
				continue
			}
			refs, err := c.ValidateValue(raw)
			if err != nil {
				return err
			}
			if err = s.checkRefs(ctx, tx, c.Kind, "", refs); err != nil {
				return err
			}
			values[id] = raw
		}
		query := "UPDATE @.green_record_rows SET vals=$3,actor=$4,updated_at=now(),version=version+1 WHERE table_id=$1 AND id=$2"
		if create {
			query = "INSERT INTO @.green_record_rows(table_id,id,vals,actor) VALUES($1,$2,$3,$4)"
		}
		saved, err = scanRecord(tx.QueryRow(ctx, s.sql(query+" RETURNING "+rowFields), tableID, cmd.ID, values, actor))
		if err != nil {
			return err
		}
		return pg.AuditInsertTx(ctx, tx, s.schema, actor, "green_record_row", nil, "save_row", nil, nil, nil, pg.AuditMeta{"table": tableID, "row": cmd.ID, "before": old.Values, "after": values, "at": saved.UpdatedAt})
	})
	return saved, err
}
