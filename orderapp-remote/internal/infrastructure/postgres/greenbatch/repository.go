package greenbatch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	app "orderapp/internal/application/greenbatch"
	pg "orderapp/internal/infrastructure/postgres"
)

type Store struct {
	pool   *pgxpool.Pool
	schema string
}

func New(pool *pgxpool.Pool, schema string) Store {
	return Store{pool, pgx.Identifier{schema}.Sanitize()}
}
func (s Store) sql(q string) string { return strings.ReplaceAll(q, "@.", s.schema+".") }
func (s Store) Ensure(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, s.sql(`
 CREATE TABLE IF NOT EXISTS @.green_batch_config(singleton boolean PRIMARY KEY CHECK(singleton), config jsonb NOT NULL);
 CREATE TABLE IF NOT EXISTS @.green_batch_numbers(day text PRIMARY KEY, last_no bigint NOT NULL);
 CREATE TABLE IF NOT EXISTS @.green_batches(id bigserial PRIMARY KEY, no text UNIQUE NOT NULL, employee_id bigint NOT NULL, request_id text NOT NULL, version integer NOT NULL DEFAULT 1, vals jsonb NOT NULL, display text[], UNIQUE(employee_id,request_id));
 CREATE TABLE IF NOT EXISTS @.green_batch_photos(id uuid PRIMARY KEY DEFAULT gen_random_uuid(), mime text NOT NULL, content bytea NOT NULL);
 `))
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, s.sql("INSERT INTO @.green_batch_config VALUES(true,$1) ON CONFLICT DO NOTHING"), app.Initial())
	if err != nil {
		return err
	}
	return s.ensureTags(ctx)
}

type queryRow interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (s Store) config(ctx context.Context, q queryRow, lock string) (app.Config, error) {
	var cfg app.Config
	err := q.QueryRow(ctx, s.sql("SELECT config FROM @.green_batch_config WHERE singleton ")+lock).Scan(&cfg)
	return cfg, err
}
func (s Store) Config(ctx context.Context) (app.Config, error) { return s.config(ctx, s.pool, "") }
func (s Store) Change(ctx context.Context, actor string, cmd app.Change) (app.Config, error) {
	var cfg app.Config
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		cfg, err = s.config(ctx, tx, "FOR UPDATE")
		if err != nil {
			return err
		}
		// A version is consumed exactly once, including when a removed name is reused.
		if err = cfg.Apply(cmd, fmt.Sprintf("field_%d", cfg.Version)); err != nil {
			return err
		}
		if cmd.Action == "tagging" && cmd.Enabled {
			if err = s.importTags(ctx, tx, []string{cmd.ID}); err != nil {
				return err
			}
		}
		if cmd.Action == "rule" {
			if err = s.checkPrefixes(ctx, tx, cfg); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, s.sql("UPDATE @.green_batch_config SET config=$1 WHERE singleton"), cfg); err != nil {
			return err
		}
		return pg.AuditInsertTx(ctx, tx, s.schema, actor, "green_batch_config", nil, cmd.Action, nil, nil, nil, pg.AuditMeta{"change": cmd})
	})
	return cfg, err
}

const columns = "no,version,vals,display,issued,corrections"

func scanBatch(row pgx.Row) (app.Batch, error) {
	var b app.Batch
	err := row.Scan(&b.No, &b.Version, &b.Values, &b.Display, &b.Issued, &b.Corrections)
	if errors.Is(err, pgx.ErrNoRows) {
		err = app.ErrMissing
	}
	return b, err
}
func (s Store) Get(ctx context.Context, no string) (app.Batch, error) {
	return scanBatch(s.pool.QueryRow(ctx, s.sql("SELECT "+columns+" FROM @.green_batches WHERE no=$1"), no))
}
func (s Store) List(ctx context.Context, search string, page int) ([]app.Batch, error) {
	rows, err := s.pool.Query(ctx, s.sql("SELECT "+columns+" FROM @.green_batches WHERE strpos(no,upper($1))>0 ORDER BY id DESC LIMIT 30 OFFSET $2"), strings.TrimSpace(search), (page-1)*30)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []app.Batch{}
	for rows.Next() {
		b, err := scanBatch(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, b)
	}
	return list, rows.Err()
}

var requestKey = regexp.MustCompile(`^[a-zA-Z0-9_-]{8,100}$`)

func (s Store) Save(ctx context.Context, actor string, employee int64, no string, cmd app.Save) (app.Batch, error) {
	var saved app.Batch
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var existing app.Batch
		if no == "" {
			if !requestKey.MatchString(cmd.RequestID) {
				return fmt.Errorf("%w：缺少提交标识", app.ErrInvalid)
			}
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", fmt.Sprintf("green:%d:%s", employee, cmd.RequestID)); err != nil {
				return err
			}
			previous, err := scanBatch(tx.QueryRow(ctx, s.sql("SELECT "+columns+" FROM @.green_batches WHERE employee_id=$1 AND request_id=$2"), employee, cmd.RequestID))
			if err == nil {
				saved = previous
				return nil
			}
			if !errors.Is(err, app.ErrMissing) {
				return err
			}
		}
		cfg, err := s.config(ctx, tx, "FOR SHARE")
		if err != nil {
			return err
		}
		if cmd.ConfigVersion != cfg.Version {
			return app.ErrConflict
		}
		if err = cfg.Selection(cmd.Display); err != nil {
			return err
		}
		if no != "" {
			existing, err = scanBatch(tx.QueryRow(ctx, s.sql("SELECT "+columns+" FROM @.green_batches WHERE no=$1 FOR UPDATE"), no))
			if err != nil {
				return err
			}
			if cmd.Version != existing.Version {
				return app.ErrConflict
			}
		}
		values := map[string]json.RawMessage{}
		for id, value := range existing.Values {
			if _, active := cfg.Active(id); !active {
				values[id] = value
			}
		}
		ids := make([]string, 0, len(cmd.Values))
		for id := range cmd.Values {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			value := cmd.Values[id]
			field, ok := cfg.Active(id)
			if !ok {
				return fmt.Errorf("%w：维度已停用", app.ErrInvalid)
			}
			refs, err := field.Validate(value)
			if err != nil {
				return err
			}
			if err = s.checkRefs(ctx, tx, field.Kind, no, refs); err != nil {
				return err
			}
			if slices.Contains(cfg.TagFields, id) {
				name := strings.TrimSpace(rawText(value))
				if name != "" {
					if _, _, err := s.ensureTag(ctx, tx, id, name); err != nil {
						return err
					}
					if no == "" || rawText(existing.Values[id]) != rawText(value) {
						value, _ = json.Marshal(name)
					}
				}
			}
			values[id] = value
		}
		saved.Issued = existing.Issued
		saved.Corrections = existing.Corrections
		var id int64
		action := "update"
		if no == "" {
			action = "create"
			saved.Issued, err = s.issueParts(ctx, tx, cfg, values)
			if err != nil {
				return err
			}
			no, err = s.nextNumber(ctx, tx, saved.Issued)
			if err != nil {
				return err
			}

			err = tx.QueryRow(ctx, s.sql("INSERT INTO @.green_batches(no,employee_id,request_id,vals,display,issued) VALUES($1,$2,$3,$4,$5,$6) RETURNING id,version"), no, employee, cmd.RequestID, values, cmd.Display, saved.Issued).Scan(&id, &saved.Version)
		} else {
			for _, part := range existing.Issued {
				before, after := rawText(existing.Values[part.Field]), rawText(values[part.Field])
				if before == after {
					continue
				}
				if strings.TrimSpace(after) == "" {
					return bad("请填写发号维度「" + part.FieldName + "」")
				}
				if cfg.Numbered(part.Field) {
					tag, err := s.findTag(ctx, tx, part.Field, strings.TrimSpace(after))
					if err != nil {
						return err
					}
					if tag.Code == "" {
						return bad("请为更正后的标签设置代表值")
					}
				}
				saved.Corrections = append(saved.Corrections, app.Correction{Field: part.Field, Name: part.FieldName, Before: before, After: after, Actor: actor, At: time.Now().UTC()})
			}
			err = tx.QueryRow(ctx, s.sql("UPDATE @.green_batches SET vals=$2, display=$3, corrections=$4, version=version+1 WHERE no=$1 RETURNING id,version"), no, values, cmd.Display, saved.Corrections).Scan(&id, &saved.Version)
		}
		if err != nil {
			return err
		}
		saved.No = no
		saved.Values = values
		saved.Display = cmd.Display
		meta := pg.AuditMeta{"batch_no": no, "version": saved.Version}
		if len(saved.Corrections) > len(existing.Corrections) {
			meta["corrections"] = saved.Corrections[len(existing.Corrections):]
		}
		return pg.AuditInsertTx(ctx, tx, s.schema, actor, "green_batch", &id, action, nil, nil, nil, meta)
	})
	return saved, err
}
func (s Store) checkRefs(ctx context.Context, tx pgx.Tx, kind, no string, refs []string) error {
	if len(refs) == 0 {
		return nil
	}
	var count int
	query := "SELECT count(*) FROM @.green_batches WHERE no=ANY($1) AND no<>$2"
	args := []any{refs, no}
	if kind == "image" {
		query = "SELECT count(*) FROM @.green_batch_photos WHERE id::text=$1"
		args = []any{refs[0]}
	}
	if err := tx.QueryRow(ctx, s.sql(query), args...).Scan(&count); err != nil {
		return err
	}
	if count != len(refs) {
		return fmt.Errorf("%w：图片或关联批次无效", app.ErrInvalid)
	}
	return nil
}
func (s Store) Photo(ctx context.Context, id string) (string, []byte, error) {
	var mime string
	var data []byte
	err := s.pool.QueryRow(ctx, s.sql("SELECT mime,content FROM @.green_batch_photos WHERE id::text=$1"), id).Scan(&mime, &data)
	if errors.Is(err, pgx.ErrNoRows) {
		err = app.ErrMissing
	}
	return mime, data, err
}
func (s Store) AddPhoto(ctx context.Context, actor, mime string, data []byte) (string, error) {
	var id string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, s.sql("INSERT INTO @.green_batch_photos(mime,content) VALUES($1,$2) RETURNING id::text"), mime, data).Scan(&id); err != nil {
			return err
		}
		return pg.AuditInsertTx(ctx, tx, s.schema, actor, "green_batch_photo", nil, "upload", nil, nil, nil, pg.AuditMeta{"photo_id": id})
	})
	return id, err
}
