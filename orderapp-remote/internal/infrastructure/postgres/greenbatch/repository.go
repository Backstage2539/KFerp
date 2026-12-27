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
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	app "orderapp/internal/application/greenbatch"
	pg "orderapp/internal/infrastructure/postgres"
)

type Store struct {
	pool    *pgxpool.Pool
	schema  string
	ledgers *ledgerCache
}
type ledgerCache struct {
	mu    sync.Mutex
	ready map[int64]bool
}

func New(pool *pgxpool.Pool, schema string) Store {
	return Store{pool, pgx.Identifier{schema}.Sanitize(), &ledgerCache{ready: map[int64]bool{}}}
}
func (s Store) sql(q string) string { return strings.ReplaceAll(q, "@.", s.schema+".") }
func (s Store) Ensure(ctx context.Context) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return s.install(ctx, tx) })
}
func (s Store) install(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, s.sql(`
 CREATE TABLE IF NOT EXISTS @.green_batch_config(singleton boolean PRIMARY KEY CHECK(singleton), config jsonb NOT NULL);
 CREATE TABLE IF NOT EXISTS @.green_batch_numbers(day text PRIMARY KEY, last_no bigint NOT NULL);
 CREATE TABLE IF NOT EXISTS @.green_batches(id bigserial PRIMARY KEY, no text UNIQUE NOT NULL, employee_id bigint NOT NULL, request_id text NOT NULL, version integer NOT NULL DEFAULT 1, vals jsonb NOT NULL, display text[], UNIQUE(employee_id,request_id));
 CREATE TABLE IF NOT EXISTS @.green_batch_number_history(no text PRIMARY KEY, batch_id bigint NOT NULL REFERENCES @.green_batches(id), changed_at timestamptz NOT NULL DEFAULT now());
 CREATE INDEX IF NOT EXISTS green_batch_history_batch ON @.green_batch_number_history(batch_id);
 ALTER TABLE @.green_batches ADD COLUMN IF NOT EXISTS deleted_at timestamptz, ADD COLUMN IF NOT EXISTS note text NOT NULL DEFAULT '';
 CREATE TABLE IF NOT EXISTS @.green_batch_photos(id uuid PRIMARY KEY DEFAULT gen_random_uuid(), mime text NOT NULL, content bytea NOT NULL);
 `))
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, s.sql("INSERT INTO @.green_batch_config VALUES(true,$1) ON CONFLICT DO NOTHING"), app.Initial())
	if err != nil {
		return err
	}
	if err = s.installTags(ctx, tx); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, s.sql(batchDatesDDL))
	return err
}

type queryRow interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (s Store) config(ctx context.Context, q queryRow, lock string) (app.Config, error) {
	var cfg app.Config
	err := q.QueryRow(ctx, s.sql("SELECT config FROM @.green_batch_config WHERE singleton ")+lock).Scan(&cfg)
	return cfg, err
}
func (s Store) Config(ctx context.Context) (app.Config, error) {
	cfg, err := s.config(ctx, s.pool, "")
	if err == nil {
		cfg.NormalizeQuickFilters()
	}
	return cfg, err
}

func quickFilterSummary(cfg app.Config) string {
	cfg.NormalizeQuickFilters()
	if len(cfg.QuickFilters) == 0 {
		return "仅保留筛选入口"
	}
	names := make([]string, 0, len(cfg.QuickFilters))
	for _, id := range cfg.QuickFilters {
		field, _ := cfg.Active(id)
		names = append(names, field.Name)
	}
	return strings.Join(names, "、")
}

func groupDisplaySummary(cfg app.Config, group string) string {
	ids, ok := cfg.GroupDisplays[group]
	if !ok {
		return "跟随默认展示"
	}
	if len(ids) == 0 {
		return "不展示维度"
	}
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		if f, ok := cfg.Active(id); ok {
			names = append(names, f.Name)
		}
	}
	return strings.Join(names, "、")
}

func (s Store) Change(ctx context.Context, actor string, cmd app.Change) (app.Config, error) {
	var cfg app.Config
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		cfg, err = s.config(ctx, tx, "FOR UPDATE")
		if err != nil {
			return err
		}
		var field, before, after *string
		switch cmd.Action {
		case "group_display", "reset_group_display":
			field = pg.StrPtr("分类展示 · " + cmd.ID)
			before = pg.StrPtr(groupDisplaySummary(cfg, cmd.ID))
		case "quick_filters":
			field = pg.StrPtr("首页快捷筛选")
			before = pg.StrPtr(quickFilterSummary(cfg))
		}
		// Only dimension config changes consume the version used for new field IDs.
		wasTagged := slices.Contains(cfg.TagFields, cmd.ID)
		if err = cfg.Apply(cmd, fmt.Sprintf("field_%d", cfg.Version)); err != nil {
			return err
		}
		if (cmd.Action == "tagging" && cmd.Enabled) || (cmd.Action == "field" && !wasTagged && slices.Contains(cfg.TagFields, cmd.ID)) {
			if err = s.importTags(ctx, tx, []string{cmd.ID}); err != nil {
				return err
			}
		}
		if cmd.Action == "add" || cmd.Action == "field" {
			if err = s.seedRanges(ctx, tx, cfg); err != nil {
				return err
			}
		}
		if cmd.Action == "rule" || cmd.Action == "field" {
			if err = s.checkPrefixes(ctx, tx, cfg); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, s.sql("UPDATE @.green_batch_config SET config=$1 WHERE singleton"), cfg); err != nil {
			return err
		}
		switch cmd.Action {
		case "group_display", "reset_group_display":
			after = pg.StrPtr(groupDisplaySummary(cfg, cmd.ID))
		case "quick_filters":
			after = pg.StrPtr(quickFilterSummary(cfg))
		}
		return pg.AuditInsertTx(ctx, tx, s.schema, actor, "green_batch_config", nil, cmd.Action, field, before, after, pg.AuditMeta{"change": cmd})
	})
	return cfg, err
}

const columns = "no,note,version,vals,display,issued,corrections,number_fields,ARRAY(SELECT t.field_id FROM @.green_record_tables t WHERE t.batch_no=green_batches.no ORDER BY t.field_id)"

func batchScanFields(b *app.Batch) []any {
	return []any{&b.No, &b.Note, &b.Version, &b.Values, &b.Display, &b.Issued, &b.Corrections, &b.NumberFields, &b.TableFields}
}

func scanBatch(row pgx.Row) (app.Batch, error) {
	var b app.Batch
	err := row.Scan(batchScanFields(&b)...)
	if errors.Is(err, pgx.ErrNoRows) {
		err = app.ErrMissing
	}
	return b, err
}
func (s Store) Get(ctx context.Context, no string) (app.Batch, error) {
	return s.get(ctx, s.pool, no)
}
func (s Store) get(ctx context.Context, q queryRow, no string) (app.Batch, error) {
	return scanBatchDetail(q.QueryRow(ctx, s.sql("SELECT "+detailColumns+" FROM @.green_batches b WHERE b.no=$1 AND b.deleted_at IS NULL"), no))
}
func (s Store) List(ctx context.Context, search string, page int) ([]app.Batch, error) {
	rows, err := s.pool.Query(ctx, s.sql("SELECT "+columns+" FROM @.green_batches WHERE deleted_at IS NULL AND (strpos(upper(no),upper($1))>0 OR EXISTS(SELECT FROM @.green_batch_number_history h WHERE h.batch_id=green_batches.id AND strpos(upper(h.no),upper($1))>0)) ORDER BY id DESC LIMIT 30 OFFSET $2"), strings.TrimSpace(search), (page-1)*30)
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
			var previousNo string
			err := tx.QueryRow(ctx, s.sql("SELECT no FROM @.green_batches WHERE employee_id=$1 AND request_id=$2"), employee, cmd.RequestID).Scan(&previousNo)
			if err == nil {
				saved, err = s.get(ctx, tx, previousNo)
				return err
			}
			if !errors.Is(err, pgx.ErrNoRows) {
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
		var source app.Batch
		if no == "" && cmd.CopyFrom != "" {
			source, err = s.get(ctx, tx, cmd.CopyFrom)
			if errors.Is(err, app.ErrMissing) {
				return bad("被复制的原批次已不存在")
			}
			if err != nil {
				return err
			}
		}
		if err = cfg.Selection(cmd.Display); err != nil {
			return err
		}
		if no != "" {
			existing, err = scanBatch(tx.QueryRow(ctx, s.sql("SELECT "+columns+" FROM @.green_batches WHERE no=$1 AND deleted_at IS NULL FOR UPDATE"), no))
			if err != nil {
				return err
			}
			if cmd.Version != existing.Version {
				return app.ErrConflict
			}
		}
		values := map[string]json.RawMessage{}
		for id, value := range existing.Values {
			if field, active := cfg.Active(id); !active || field.Kind == "table" {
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
			if field.Kind == "table" {
				if no != "" && rawText(existing.Values[id]) == rawText(value) {
					continue
				}
				return bad("表格维度请在批次卡片内录入")
			}
			// Existing selections survive retirement of a tag or switching its field back to single-select.
			if no != "" && (field.Kind == "text" || field.Kind == "range") && sameSelection(existing.Values[id], value) {
				values[id] = existing.Values[id]
				continue
			}
			// Retain the ordered gallery after the dimension switches back to single-photo mode.
			if field.Kind == "image" && !field.Multiple && len(value) > 0 && value[0] == '[' && (sameSelection(existing.Values[id], value) || sameSelection(source.Values[id], value)) {
				field.Multiple = true
			}
			refs, err := field.Validate(value)
			if err != nil {
				return err
			}
			if err = s.checkRefs(ctx, tx, field.Kind, no, refs); err != nil {
				return err
			}
			if (field.Kind == "range" || slices.Contains(cfg.TagFields, id)) && (no == "" || string(existing.Values[id]) != string(value)) {
				names, err := field.SelectionValues(value)
				if err != nil {
					return err
				}
				for _, name := range names {
					if field.Kind == "range" {
						if field.IsRack() && field.ScanQR && !field.Regular(name) {
							_, err = s.saveRangeChoice(ctx, tx, actor, field, name)
						} else {
							_, err = s.rangeTag(ctx, tx, field, name)
						}
						if err != nil {
							return err
						}
					} else if slices.Contains(cfg.TagFields, id) {
						tag, err := s.findTag(ctx, tx, id, name)
						if errors.Is(err, pgx.ErrNoRows) || err == nil && !field.UsesValue() && tag.Code == "" {
							return bad("请为「" + field.Name + " · " + name + "」设置代表值")
						}
						if err != nil {
							return err
						}
					}
				}
				if field.Multiple {
					value, _ = json.Marshal(names)
				} else {
					value, _ = json.Marshal(names[0])
				}
			}
			values[id] = value
		}
		saved.Note = existing.Note
		if cmd.Note != nil {
			saved.Note = *cmd.Note
		}
		saved.Issued = existing.Issued
		saved.Corrections = existing.Corrections
		var id int64
		action := "update"
		if no == "" {
			action = "create"
			saved.NumberFields = numberFields(cfg)
			saved.Issued, err = s.issueParts(ctx, tx, cfg, cmd, false)
			if err != nil {
				return err
			}
			no, err = s.nextNumber(ctx, tx, saved.Issued)
			if err != nil {
				return err
			}

			err = tx.QueryRow(ctx, s.sql("INSERT INTO @.green_batches(no,employee_id,request_id,vals,display,issued,number_fields,note) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id,version"), no, employee, cmd.RequestID, values, cmd.Display, saved.Issued, saved.NumberFields, saved.Note).Scan(&id, &saved.Version)
		} else {
			// Older batches only recorded the parts printed on the label.
			names := map[string]string{}
			for _, part := range existing.Issued {
				if part.Kind == "text" {
					if v, ok := cmd.TextValues[part.Field]; ok && v != part.Value {
						return bad("已发号的手填项「" + part.FieldName + "」不能修改")
					}
				} else {
					names[part.Field] = part.FieldName
				}
			}
			for _, field := range cfg.Fields {
				name, printed := names[field.ID]
				if !printed && !slices.Contains(existing.NumberFields, field.ID) {
					continue
				}
				before, after := rawText(existing.Values[field.ID]), rawText(values[field.ID])
				if before == after {
					continue
				}
				if !printed {
					name = field.Name
				}
				saved.Corrections = append(saved.Corrections, app.Correction{Field: field.ID, Name: name, Before: before, After: after, Actor: actor, At: time.Now().UTC()})
			}
			err = tx.QueryRow(ctx, s.sql("UPDATE @.green_batches SET vals=$2, display=$3, corrections=$4, note=$5, updated_at=now(), version=version+1 WHERE no=$1 RETURNING id,version"), no, values, cmd.Display, saved.Corrections, saved.Note).Scan(&id, &saved.Version)
		}
		if err != nil {
			return err
		}
		if len(cmd.Tables) > 0 {
			if action != "create" {
				return bad("已建批次请在表格卡片中保存记录")
			}
			if err = s.saveDraftTables(ctx, tx, cfg, actor, no, cmd.Tables); err != nil {
				return err
			}
		}
		saved.TableFields = existing.TableFields
		if action == "create" {
			for field := range cmd.Tables {
				saved.TableFields = append(saved.TableFields, field)
			}
			sort.Strings(saved.TableFields)
		}
		saved.No = no
		saved.Values = values
		saved.Display = cmd.Display
		meta := pg.AuditMeta{"batch_no": no, "version": saved.Version}
		if action == "create" && cmd.CopyFrom != "" {
			meta["copied_from"] = cmd.CopyFrom
		}
		if len(saved.Corrections) > len(existing.Corrections) {
			meta["corrections"] = saved.Corrections[len(existing.Corrections):]
		}
		return pg.AuditInsertTx(ctx, tx, s.schema, actor, "green_batch", &id, action, nil, nil, nil, meta)
	})
	return saved, err
}
func (s Store) Delete(ctx context.Context, actor, no string, version int) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Saves hold a shared config lock while checking and writing source links.
		// Taking it exclusively keeps a new reference from racing this deletion.
		if _, err := s.config(ctx, tx, "FOR UPDATE"); err != nil {
			return err
		}
		var id int64
		var current int
		var deleted bool
		err := tx.QueryRow(ctx, s.sql("SELECT id,version,deleted_at IS NOT NULL FROM @.green_batches WHERE no=$1"), no).Scan(&id, &current, &deleted)
		if errors.Is(err, pgx.ErrNoRows) {
			return app.ErrMissing
		}
		if err != nil || deleted {
			return err
		}
		if version != current {
			return app.ErrConflict
		}

		// Only link dimensions, including retired ones, prevent deletion.
		var referrer string
		err = tx.QueryRow(ctx, s.sql(`SELECT b.no FROM @.green_batches b
			WHERE b.deleted_at IS NULL AND EXISTS (
				SELECT 1 FROM jsonb_each(b.vals) v JOIN jsonb_array_elements((SELECT config->'fields' FROM @.green_batch_config WHERE singleton)) f ON f->>'id'=v.key WHERE (f->>'kind'='link' OR f->>'legacy_kind'='link') AND jsonb_typeof(v.value)='array' AND v.value ? $1
			) ORDER BY b.id LIMIT 1`), no).Scan(&referrer)
		if err == nil {
			return fmt.Errorf("%w：%s", app.ErrReferenced, referrer)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if _, err = tx.Exec(ctx, s.sql("UPDATE @.green_batches SET deleted_at=now(), version=version+1 WHERE id=$1"), id); err != nil {
			return err
		}
		return pg.AuditInsertTx(ctx, tx, s.schema, actor, "green_batch", &id, "delete", nil, nil, nil, pg.AuditMeta{"batch_no": no, "version": current + 1})
	})
}

func (s Store) checkRefs(ctx context.Context, tx pgx.Tx, kind, no string, refs []string) error {
	if len(refs) == 0 {
		return nil
	}
	var count int
	query := "SELECT count(*) FROM @.green_batches WHERE deleted_at IS NULL AND no=ANY($1) AND no<>$2"
	args := []any{refs, no}
	if kind == "image" {
		query = "SELECT count(*) FROM @.green_batch_photos WHERE id::text=ANY($1)"
		args = []any{refs}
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

func sameSelection(before, after json.RawMessage) bool {
	if string(before) == string(after) {
		return true
	}
	if len(before) == 0 || len(after) == 0 || before[0] != '[' || after[0] != '[' {
		return false
	}
	var a, b []string
	return json.Unmarshal(before, &a) == nil && json.Unmarshal(after, &b) == nil && slices.Equal(a, b)
}
