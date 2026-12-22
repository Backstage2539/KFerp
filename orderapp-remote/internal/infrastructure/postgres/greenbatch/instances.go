package greenbatch

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/greenbatch"
	pg "orderapp/internal/infrastructure/postgres"
)

// A batch row is the common lock even before its first table instance exists.
// Keep lock order consistent with ordinary batch saves: config, batch, template.
func (s Store) instanceField(ctx context.Context, tx pgx.Tx, no, id string, write bool) (app.Field, error) {
	lock := ""
	if write {
		lock = "FOR SHARE"
	}
	cfg, err := s.config(ctx, tx, lock)
	if err != nil {
		return app.Field{}, err
	}
	lock = ""
	if write {
		lock = "FOR UPDATE"
	}
	var activeNo string
	if err = tx.QueryRow(ctx, s.sql("SELECT no FROM @.green_batches WHERE no=$1 AND deleted_at IS NULL ")+lock, no).Scan(&activeNo); err != nil {
		return app.Field{}, missing(err)
	}
	for _, f := range cfg.Fields {
		if f.ID == id && f.Kind == "table" && (!write || f.Active) {
			return f, nil
		}
	}
	return app.Field{}, app.ErrMissing
}
func (s Store) instance(ctx context.Context, tx pgx.Tx, no string, f app.Field) (app.TableInstance, error) {
	state := app.TableInstance{FieldName: f.Name, Active: f.Active, Rows: []app.Record{}}
	var table app.Table
	err := tx.QueryRow(ctx, s.sql(`SELECT id,name,version,cols,column_order,template_id,revision,(SELECT count(*) FROM @.green_record_rows WHERE table_id=t.id)
 FROM @.green_record_tables t WHERE batch_no=$1 AND field_id=$2`), no, f.ID).Scan(&table.ID, &table.Name, &table.Version, &table.Columns, &table.ColumnOrder, &state.TemplateID, &state.Revision, &state.Count)
	if errors.Is(err, pgx.ErrNoRows) {
		return state, nil
	}
	if err != nil {
		return state, err
	}
	state.Table = &table
	return state, nil
}
func (s Store) Instance(ctx context.Context, no, field string, page int, byPosition bool) (app.TableInstance, error) {
	var state app.TableInstance
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		f, err := s.instanceField(ctx, tx, no, field, false)
		if err != nil {
			return err
		}
		state, err = s.instance(ctx, tx, no, f)
		if err != nil || state.Table == nil {
			return err
		}
		order := "seq DESC"
		if byPosition {
			order = "row_no ASC"
		}
		rows, err := tx.Query(ctx, s.sql("SELECT "+rowFields+" FROM @.green_record_rows WHERE table_id=$1 ORDER BY "+order+" LIMIT 50 OFFSET $2"), state.Table.ID, (page-1)*50)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			r, err := scanRecord(rows)
			if err != nil {
				return err
			}
			state.Rows = append(state.Rows, r)
		}
		return rows.Err()
	})
	return state, err
}
func (s Store) chooseTemplate(ctx context.Context, tx pgx.Tx, actor, no string, f app.Field, c app.TemplateChoice) (app.Table, error) {
	var dest app.Table
	state, err := s.instance(ctx, tx, no, f)
	if err != nil {
		return dest, err
	}
	if state.Revision != c.Revision {
		return dest, app.ErrConflict
	}
	if state.Table != nil && state.TemplateID == c.TemplateID {
		return *state.Table, nil
	}
	if state.Count > 0 && !c.Clear {
		return dest, bad("请先确认清空当前维度已有记录")
	}
	tmpl, err := s.table(ctx, tx, c.TemplateID, "template", "FOR SHARE")
	if err != nil {
		return dest, err
	}
	if tmpl.Version != c.TemplateVersion {
		return dest, app.ErrConflict
	}
	if state.Table == nil {
		dest, err = scanTable(tx.QueryRow(ctx, s.sql(`INSERT INTO @.green_record_tables(id,name,cols,scope,batch_no,field_id,template_id,column_order)
  VALUES(gen_random_uuid()::text,$1,$2,'instance',$3,$4,$5,$6) RETURNING id,name,version,cols,column_order`), tmpl.Name, tmpl.Columns, no, f.ID, tmpl.ID, tmpl.ColumnOrder))
	} else {
		if _, err = tx.Exec(ctx, s.sql("DELETE FROM @.green_record_rows WHERE table_id=$1"), state.Table.ID); err != nil {
			return dest, err
		}
		dest, err = scanTable(tx.QueryRow(ctx, s.sql(`UPDATE @.green_record_tables SET template_id=$2,name=$3,cols=$4,column_order=$5,version=version+1,revision=revision+1 WHERE id=$1
  RETURNING id,name,version,cols,column_order`), state.Table.ID, tmpl.ID, tmpl.Name, tmpl.Columns, tmpl.ColumnOrder))
	}
	if err != nil {
		return dest, err
	}
	err = pg.AuditInsertTx(ctx, tx, s.schema, actor, "green_batch_table", nil, "select_template", nil, nil, nil, pg.AuditMeta{"batch_no": no, "field": f.ID, "instance": dest.ID, "previous_template": state.TemplateID, "template": tmpl.ID, "template_version": tmpl.Version, "cleared_rows": state.Count})
	return dest, err
}
func (s Store) SelectTemplate(ctx context.Context, actor, no, field string, cmd app.TemplateChoice) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		f, err := s.instanceField(ctx, tx, no, field, true)
		if err != nil {
			return err
		}
		_, err = s.chooseTemplate(ctx, tx, actor, no, f, cmd)
		return err
	})
}
func (s Store) SaveInstanceRow(ctx context.Context, actor, no, field string, cmd app.RecordSave, create bool) (app.Record, error) {
	var saved app.Record
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		f, err := s.instanceField(ctx, tx, no, field, true)
		if err != nil {
			return err
		}
		state, err := s.instance(ctx, tx, no, f)
		if err != nil {
			return err
		}
		if state.Table == nil {
			return bad("请先选择模板")
		}
		saved, err = s.saveRecord(ctx, tx, actor, *state.Table, cmd, create)
		return err
	})
	return saved, err
}
func (s Store) SetColumnOrder(ctx context.Context, actor, no, field string, layout app.ColumnLayout) (int, error) {
	var revision int
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		f, err := s.instanceField(ctx, tx, no, field, true)
		if err != nil {
			return err
		}
		state, err := s.instance(ctx, tx, no, f)
		if err != nil {
			return err
		}
		if state.Table == nil {
			return app.ErrMissing
		}
		if state.Revision != layout.Revision {
			return app.ErrConflict
		}
		revision, err = s.storeLayout(ctx, tx, actor, *state.Table, layout.ColumnOrder)
		return err
	})
	return revision, err
}
func (s Store) storeLayout(ctx context.Context, tx pgx.Tx, actor string, table app.Table, order []string) (int, error) {
	if err := table.ValidateOrder(order); err != nil {
		return 0, err
	}
	var revision int
	err := tx.QueryRow(ctx, s.sql("UPDATE @.green_record_tables SET column_order=$2, revision=revision+1 WHERE id=$1 RETURNING revision"), table.ID, order).Scan(&revision)
	if err != nil {
		return 0, err
	}
	return revision, pg.AuditInsertTx(ctx, tx, s.schema, actor, "green_record_table", nil, "reorder_columns", nil, nil, nil, pg.AuditMeta{"table": table.ID, "before": table.Layout(table.ColumnOrder), "after": order})
}

func (s Store) MoveInstanceRow(ctx context.Context, actor, no, field, id string, move app.RowMove) (int, error) {
	var revision int
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		f, err := s.instanceField(ctx, tx, no, field, true)
		if err != nil {
			return err
		}
		state, err := s.instance(ctx, tx, no, f)
		if err != nil {
			return err
		}
		if state.Table == nil {
			return app.ErrMissing
		}
		if state.Revision != move.Revision {
			return app.ErrConflict
		}
		table := state.Table.ID
		var from, to int64
		err = tx.QueryRow(ctx, s.sql(`SELECT a.row_no,b.row_no FROM @.green_record_rows a JOIN @.green_record_rows b ON a.table_id=b.table_id
   WHERE a.table_id=$1 AND a.id=$2 AND b.id=$3`), table, id, move.TargetID).Scan(&from, &to)
		if err != nil {
			return missing(err)
		}
		revision = state.Revision
		if from == to {
			return nil
		}
		// The position constraint checks the complete statement, including displaced rows.
		_, err = tx.Exec(ctx, s.sql(`UPDATE @.green_record_rows SET row_no=CASE WHEN row_no=$2::bigint THEN $3::bigint
   WHEN $2::bigint<$3::bigint THEN row_no-1 ELSE row_no+1 END
   WHERE table_id=$1 AND row_no BETWEEN least($2::bigint,$3::bigint) AND greatest($2::bigint,$3::bigint)`), table, from, to)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, s.sql("UPDATE @.green_record_tables SET revision=revision+1 WHERE id=$1 RETURNING revision"), table).Scan(&revision)
		if err != nil {
			return err
		}
		return pg.AuditInsertTx(ctx, tx, s.schema, actor, "green_record_row", nil, "move_row", nil, nil, nil, pg.AuditMeta{"table": table, "row": id, "from": from, "to": to})
	})
	return revision, err
}
func (s Store) saveDraftTables(ctx context.Context, tx pgx.Tx, cfg app.Config, actor, no string, drafts map[string]app.DraftTable) error {
	for field, draft := range drafts {
		f, active := cfg.Active(field)
		if !active || f.Kind != "table" {
			return bad("表格维度已变更，请刷新")
		}
		table, err := s.chooseTemplate(ctx, tx, actor, no, f, app.TemplateChoice{TemplateID: draft.TemplateID, TemplateVersion: draft.TemplateVersion})
		if err != nil {
			return err
		}
		if len(draft.ColumnOrder) > 0 {
			if _, err = s.storeLayout(ctx, tx, actor, table, draft.ColumnOrder); err != nil {
				return err
			}
		}
		seen := map[string]bool{}
		for _, r := range draft.Rows {
			if seen[r.ID] {
				return bad("草稿中有重复记录")
			}
			seen[r.ID] = true
			if _, err = s.saveRecord(ctx, tx, actor, table, app.RecordSave{Record: r, SchemaVersion: table.Version}, true); err != nil {
				return fmt.Errorf("%s：%w", f.Name, err)
			}
		}
	}
	return nil
}
