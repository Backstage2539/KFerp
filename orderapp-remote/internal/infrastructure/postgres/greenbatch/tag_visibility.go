package greenbatch

import (
	"context"
	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/greenbatch"
	pg "orderapp/internal/infrastructure/postgres"
)

func (s Store) SetTagVisibility(ctx context.Context, actor string, cmd app.TagVisibility) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		cfg, err := s.config(ctx, tx, "FOR UPDATE")
		if err != nil {
			return err
		}
		f, active := cfg.Active(cmd.Field)
		if !active {
			return app.ErrMissing
		}
		var name string
		var special, deleted bool
		err = tx.QueryRow(ctx, s.sql("SELECT name,range_special,deleted FROM @.green_batch_tags WHERE field_id=$1 AND id=$2 FOR UPDATE"), cmd.Field, cmd.ID).Scan(&name, &special, &deleted)
		if err != nil {
			return missing(err)
		}
		if f.Kind == "range" && (!special || f.Regular(name)) {
			return bad("常规数值请在区间设置中调整")
		}
		if deleted == cmd.Deleted {
			return nil
		}
		if _, err = tx.Exec(ctx, s.sql("UPDATE @.green_batch_tags SET deleted=$2 WHERE id=$1"), cmd.ID, cmd.Deleted); err != nil {
			return err
		}
		action := "restore_tag"
		if cmd.Deleted {
			action = "archive_tag"
		}
		return pg.AuditInsertTx(ctx, tx, s.schema, actor, "green_batch_tag", &cmd.ID, action, nil, nil, nil, pg.AuditMeta{"field": cmd.Field, "name": name})
	})
}
