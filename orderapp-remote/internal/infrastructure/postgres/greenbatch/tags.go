package greenbatch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/greenbatch"
	pg "orderapp/internal/infrastructure/postgres"
)

// Use the same Unicode whitespace set as strings.TrimSpace for imported text.
const whitespace = " \t\n\v\f\r\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000"

func bad(message string) error { return fmt.Errorf("%w：%s", app.ErrInvalid, message) }
func (s Store) installTags(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, s.sql(`
 CREATE TABLE IF NOT EXISTS @.green_batch_tags(
  id bigserial PRIMARY KEY, field_id text NOT NULL, name text NOT NULL, code text NOT NULL DEFAULT '');
 CREATE UNIQUE INDEX IF NOT EXISTS green_batch_tag_names ON @.green_batch_tags(field_id,md5(name));
 CREATE UNIQUE INDEX IF NOT EXISTS green_batch_tag_codes ON @.green_batch_tags(field_id,code) WHERE code<>'';
 CREATE TABLE IF NOT EXISTS @.green_batch_series(tag_ids bigint[] PRIMARY KEY,last_no bigint NOT NULL);
 CREATE TABLE IF NOT EXISTS @.green_batch_prefixes(prefix text PRIMARY KEY,tag_ids bigint[] NOT NULL);
 ALTER TABLE @.green_batches ADD COLUMN IF NOT EXISTS issued jsonb NOT NULL DEFAULT '[]',
 ADD COLUMN IF NOT EXISTS corrections jsonb NOT NULL DEFAULT '[]', ADD COLUMN IF NOT EXISTS number_fields text[];
 ALTER TABLE @.green_batch_tags ADD COLUMN IF NOT EXISTS range_special boolean NOT NULL DEFAULT false;
 `+tableDDL))
	if err != nil {
		return err
	}
	cfg, err := s.config(ctx, tx, "FOR UPDATE")
	if err != nil {
		return err
	}
	upgrade := cfg.Groups == nil || cfg.TagFields == nil
	if cfg.TagFields == nil {
		cfg.TagFields = cfg.DefaultTagFields()
		if err = s.importTags(ctx, tx, cfg.TagFields); err != nil {
			return err
		}
	}
	cfg.UpgradeCards()
	for i := range cfg.Fields {
		f := &cfg.Fields[i]
		if f.TableID != "" {
			f.LegacyKind = f.Kind
			f.Kind = "table"
			f.TableID = ""
			cfg.TagFields = slices.DeleteFunc(cfg.TagFields, func(id string) bool { return id == f.ID })
			upgrade = true
		}
	}
	if err = s.seedRanges(ctx, tx, cfg); err != nil {
		return err
	}
	if !upgrade {
		return nil
	}
	cfg.Version++
	_, err = tx.Exec(ctx, s.sql("UPDATE @.green_batch_config SET config=$1 WHERE singleton"), cfg)
	return err
}
func (s Store) importTags(ctx context.Context, tx pgx.Tx, ids []string) error {
	_, err := tx.Exec(ctx, s.sql(`INSERT INTO @.green_batch_tags(field_id,name)
 SELECT DISTINCT kv.key,btrim(kv.value #>> '{}',$2)
 FROM @.green_batches b CROSS JOIN LATERAL jsonb_each(b.vals) kv
 WHERE b.deleted_at IS NULL AND kv.key=ANY($1) AND jsonb_typeof(kv.value)='string' AND btrim(kv.value #>> '{}',$2)<>''
 ON CONFLICT DO NOTHING`), ids, whitespace)
	return err
}
func (s Store) Tags(ctx context.Context, field, query string, page int) ([]app.Tag, error) {
	return s.TagCandidates(ctx, field, query, page, false)
}
func (s Store) TagCandidates(ctx context.Context, field, query string, page int, deleted bool) ([]app.Tag, error) {
	rows, err := s.pool.Query(ctx, s.sql(`SELECT id,name,code FROM @.green_batch_tags WHERE field_id=$1
 AND (range_special OR NOT EXISTS (SELECT 1 FROM @.green_batch_config c, jsonb_array_elements(c.config->'fields') f WHERE f->>'id'=$1 AND f->>'kind'='range'))
 AND deleted=$4 AND strpos(lower(name),lower($2))>0 ORDER BY (name=$2) DESC,name,id LIMIT 50 OFFSET $3`), field, strings.TrimSpace(query), (page-1)*50, deleted)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tags := []app.Tag{}
	for rows.Next() {
		var t app.Tag
		if err = rows.Scan(&t.ID, &t.Name, &t.Code); err != nil {
			return nil, err
		}
		tags = append(tags, t)
	}
	return tags, rows.Err()
}
func (s Store) findTag(ctx context.Context, tx pgx.Tx, field, name string) (app.Tag, error) {
	var tag app.Tag
	var deleted bool
	err := tx.QueryRow(ctx, s.sql("SELECT id,name,code,deleted FROM @.green_batch_tags WHERE field_id=$1 AND md5(name)=md5($2) AND name=$2"), field, name).Scan(&tag.ID, &tag.Name, &tag.Code, &deleted)
	if err == nil && deleted {
		return tag, bad("此标签已删除，请在维度管理中恢复")
	}
	return tag, err
}
func (s Store) ensureTag(ctx context.Context, tx pgx.Tx, field, name string) (app.Tag, bool, error) {
	tag, err := s.findTag(ctx, tx, field, name)
	if !errors.Is(err, pgx.ErrNoRows) {
		return tag, false, err
	}
	result, err := tx.Exec(ctx, s.sql("INSERT INTO @.green_batch_tags(field_id,name) VALUES($1,$2) ON CONFLICT DO NOTHING"), field, name)
	if err != nil {
		return tag, false, err
	}
	tag, err = s.findTag(ctx, tx, field, name)
	if errors.Is(err, pgx.ErrNoRows) {
		err = bad("标签名称冲突，请调整后重试")
	}
	return tag, result.RowsAffected() == 1, err
}

func (s Store) SetTag(ctx context.Context, actor string, cmd app.TagChange, manage bool) (app.Tag, error) {
	var tag app.Tag
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		cfg, err := s.config(ctx, tx, "FOR UPDATE")
		if err != nil {
			return err
		}
		field, active := cfg.Active(cmd.Field)
		if field.Kind == "table" {
			return bad("此维度已关联表格")
		}
		if active && field.Kind == "range" {
			name := strings.TrimSpace(cmd.Name)
			tag, err = s.saveRangeChoice(ctx, tx, actor, field, name)
			return err
		}
		if !active || !slices.Contains(cfg.TagFields, cmd.Field) {
			return bad("该维度未启用标签")
		}
		name := strings.TrimSpace(cmd.Name)
		if name == "" || utf8.RuneCountInString(name) > 4000 {
			return bad("请填写有效的标签名称")
		}
		if field.UsesValue() {
			var created bool
			tag, created, err = s.ensureTag(ctx, tx, field.ID, name)
			if err != nil || !created {
				return err
			}
			return pg.AuditInsertTx(ctx, tx, s.schema, actor, "green_batch_tag", &tag.ID, "add_value", nil, nil, nil, pg.AuditMeta{"field": field.ID, "name": name})
		}
		code := strings.TrimSpace(cmd.Code)
		if code != "" {
			code, err = app.Code(code)
			if err != nil {
				return err
			}
		}
		var created bool
		tag, created, err = s.ensureTag(ctx, tx, cmd.Field, name)
		if err != nil {
			return err
		}
		if !manage && tag.Code != "" {
			if code == "" || code == tag.Code {
				return nil
			}
			return bad("此标签已有代表值 " + tag.Code + "，请由管理员修改")
		}
		if code == "" {
			return bad("请填写标签代表值")
		}
		if !created && tag.Code == code {
			return nil
		}
		if manage && cmd.Previous != tag.Code {
			return app.ErrConflict
		}
		before := tag.Code
		if code != "" {
			var used string
			err = tx.QueryRow(ctx, s.sql("SELECT name FROM @.green_batch_tags WHERE field_id=$1 AND code=$2 AND id<>$3"), cmd.Field, code, tag.ID).Scan(&used)
			if err == nil {
				return bad("代表值 " + code + " 已用于「" + used + "」")
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		if before != code {
			if _, err = tx.Exec(ctx, s.sql("UPDATE @.green_batch_tags SET code=$1 WHERE id=$2"), code, tag.ID); err != nil {
				return err
			}
			if cfg.Numbered(cmd.Field) {
				if err = s.checkPrefixes(ctx, tx, cfg); err != nil {
					return err
				}
				if before != "" {
					cfg.Version++
					if _, err = tx.Exec(ctx, s.sql("UPDATE @.green_batch_config SET config=$1 WHERE singleton"), cfg); err != nil {
						return err
					}
				}
			}
		}
		tag.Code = code
		return pg.AuditInsertTx(ctx, tx, s.schema, actor, "green_batch_tag", &tag.ID, "set_tag", nil, &before, &code, pg.AuditMeta{"field": cmd.Field, "name": name})
	})
	return tag, err
}
func (s Store) saveRangeChoice(ctx context.Context, tx pgx.Tx, actor string, field app.Field, name string) (app.Tag, error) {
	if !field.ValidChoice(name) {
		return app.Tag{}, bad("请选择区间内的数字，或输入有效的特殊架位")
	}
	tag, _, err := s.ensureTag(ctx, tx, field.ID, name)
	if err != nil || field.Regular(name) {
		return tag, err
	}
	res, err := tx.Exec(ctx, s.sql("UPDATE @.green_batch_tags SET range_special=true WHERE id=$1 AND NOT range_special"), tag.ID)
	if err != nil || res.RowsAffected() == 0 {
		return tag, err
	}
	err = pg.AuditInsertTx(ctx, tx, s.schema, actor, "green_batch_tag", &tag.ID, "add_range_choice", nil, nil, nil, pg.AuditMeta{"field": field.ID, "name": name})
	return tag, err
}

func (s Store) seedRanges(ctx context.Context, tx pgx.Tx, cfg app.Config) error {
	for _, f := range cfg.Fields {
		if f.Active && f.Kind == "range" {
			_, err := tx.Exec(ctx, s.sql("INSERT INTO @.green_batch_tags(field_id,name) SELECT $1,n::text FROM generate_series($2::int,$3::int) n WHERE NOT EXISTS (SELECT 1 FROM @.green_batch_tags t WHERE t.field_id=$1 AND md5(t.name)=md5(n::text)) ON CONFLICT DO NOTHING"), f.ID, f.Min, f.Max)
			if err != nil {
				return err
			}
		}
	}
	return nil
}
func (s Store) rangeTag(ctx context.Context, tx pgx.Tx, f app.Field, value string) (app.Tag, error) {
	var tag app.Tag
	err := tx.QueryRow(ctx, s.sql("SELECT id,name,code FROM @.green_batch_tags WHERE field_id=$1 AND md5(name)=md5($2) AND name=$2 AND NOT deleted AND ($3 OR range_special)"), f.ID, value, f.Regular(value)).Scan(&tag.ID, &tag.Name, &tag.Code)
	if errors.Is(err, pgx.ErrNoRows) {
		err = bad("请选择有效的" + f.Name + "，新架位请先保存到候选")
	}
	return tag, err
}
func rawText(v json.RawMessage) string {
	var value string
	if json.Unmarshal(v, &value) == nil {
		return value
	}
	return string(v)
}
