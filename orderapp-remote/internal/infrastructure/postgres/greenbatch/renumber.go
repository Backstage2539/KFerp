package greenbatch

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/greenbatch"
	pg "orderapp/internal/infrastructure/postgres"
)

func (s Store) numberTaken(ctx context.Context, tx pgx.Tx, no string) (bool, error) {
	var taken bool
	// Soft-deleted batches keep their last number too.
	err := tx.QueryRow(ctx, s.sql(`SELECT EXISTS(SELECT FROM @.green_batches WHERE no=$1)
    OR EXISTS(SELECT FROM @.green_batch_number_history WHERE no=$1)`), no).Scan(&taken)
	return taken, err
}

// All writers lock the ledger config before touching a batch. The exclusive
// lock serializes changes of identity with saves, table writes and new links.
func (s Store) Renumber(ctx context.Context, actor, no string, cmd app.RenumberCommand) (app.Batch, error) {
	var result app.Batch
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		cfg, err := s.config(ctx, tx, "FOR UPDATE")
		if err != nil {
			return err
		}
		b, err := scanBatch(tx.QueryRow(ctx, s.sql("SELECT "+columns+" FROM @.green_batches WHERE no=$1 AND deleted_at IS NULL FOR UPDATE"), no))
		if err != nil {
			return err
		}
		if b.Version != cmd.Version || cfg.Version != cmd.ConfigVersion {
			return app.ErrConflict
		}

		previous := b.Issued
		switch cmd.Mode {
		case "manual":
			b.No, err = cmd.ManualNumber()
			if err != nil {
				return err
			}
			if b.No == no {
				return bad("新批次号与原批次号相同")
			}
			taken, err := s.numberTaken(ctx, tx, b.No)
			if err != nil {
				return err
			}
			if taken {
				return app.ErrNumberTaken
			}
		case "regenerate":
			input, err := cmd.Regeneration(cfg, b)
			if err != nil {
				return err
			}
			b.Issued, err = s.issueParts(ctx, tx, cfg, input, false)
			if err != nil {
				return err
			}
			b.NumberFields = numberFields(cfg)
			b.No, err = s.nextNumber(ctx, tx, b.Issued)
			if err != nil {
				return err
			}
		default:
			return bad("请选择手动改号或按规则重新生成")
		}

		b.Corrections = append(b.Corrections, app.Correction{Field: "batch_no", Name: "批次号", Before: no, After: b.No, Actor: actor, At: time.Now().UTC()})
		// Move the parent number and all referencing tables in one statement, so
		// the existing NO ACTION foreign key is valid at statement end. Table IDs,
		// row IDs, revisions and snapshots are never recreated.
		var id int64
		err = tx.QueryRow(ctx, s.sql(`WITH changed AS (
   UPDATE @.green_batches SET no=$2,issued=$3,number_fields=$4,corrections=$5,
     version=version+1,updated_at=now()
   WHERE no=$1 RETURNING id,version
  ), moved AS (
   UPDATE @.green_record_tables t SET batch_no=$2 FROM changed WHERE t.batch_no=$1
  ) SELECT id,version FROM changed`), no, b.No, b.Issued, b.NumberFields, b.Corrections).Scan(&id, &b.Version)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, s.sql("INSERT INTO @.green_batch_number_history(no,batch_id) VALUES($1,$2)"), no, id); err != nil {
			return err
		}
		updated, err := s.moveBatchLinks(ctx, tx, cfg, no, b.No)
		if err != nil {
			return err
		}
		meta := pg.AuditMeta{"batch_no": b.No, "previous_no": no, "mode": cmd.Mode, "version": b.Version, "previous_issued": previous, "issued": b.Issued, "linked_batches": updated}
		if err = pg.AuditInsertTx(ctx, tx, s.schema, actor, "green_batch", &id, "renumber", pg.StrPtr("批次号"), &no, &b.No, meta); err != nil {
			return err
		}
		result, err = s.get(ctx, tx, b.No)
		return err
	})
	return result, err
}

func numberFields(cfg app.Config) []string {
	var fields []string
	for _, p := range cfg.Rule {
		if p.Kind != "text" {
			fields = append(fields, p.Field)
		}
	}
	return fields
}

// Rewrite only exact elements of actual link fields, including retired and
// archived links. Never replace matching notes, text, tags or table readings.
func (s Store) moveBatchLinks(ctx context.Context, tx pgx.Tx, cfg app.Config, oldNo, newNo string) (int64, error) {
	var ids []string
	for _, f := range cfg.Fields {
		if f.Kind == "link" || f.LegacyKind == "link" {
			ids = append(ids, f.ID)
		}
	}
	if len(ids) == 0 {
		return 0, nil
	}
	changed, err := tx.Exec(ctx, s.sql(`WITH refs AS (
   SELECT b.id,jsonb_object_agg(v.key,
     array_replace(ARRAY(SELECT jsonb_array_elements_text(v.value)),$1::text,$2::text)) AS patch
   FROM @.green_batches b CROSS JOIN LATERAL jsonb_each(b.vals) v
   WHERE v.key=ANY($3::text[]) AND jsonb_typeof(v.value)='array' AND v.value ? $1
   GROUP BY b.id
  )
  UPDATE @.green_batches b SET vals=b.vals||refs.patch,version=b.version+1,updated_at=now()
  FROM refs WHERE b.id=refs.id`), oldNo, newNo, ids)
	return changed.RowsAffected(), err
}
