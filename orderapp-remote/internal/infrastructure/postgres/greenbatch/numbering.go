package greenbatch

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/greenbatch"
)

// A prefix already printed on bags belongs to its original combination. Check
// only prefixes that can actually be formed by the proposed ordered rule.
func (s Store) checkPrefixes(ctx context.Context, tx pgx.Tx, cfg app.Config) error {
	rule := cfg.Rule
	if len(rule) == 0 {
		return nil
	}
	// A date or a free text segment is only known at entry. Protect its actual
	// prefix at preview and again in the same transaction as issue.
	for _, part := range rule {
		field, _ := cfg.Active(part.Field)
		if field.UsesValue() || part.Kind != "" && part.Kind != "tag" {
			return nil
		}
	}
	var conflict string
	err := tx.QueryRow(ctx, s.sql(`WITH rule AS (
  SELECT part->>'field' field_id,part->>'code' code,pos::int
  FROM jsonb_array_elements($1::jsonb) WITH ORDINALITY AS r(part,pos)
 ), segments AS (
 SELECT r.pos,r.code||t.code segment,t.id FROM rule r JOIN @.green_batch_tags t USING(field_id) WHERE t.code<>''
 )
 SELECT p.prefix FROM @.green_batch_prefixes p
 JOIN segments s ON split_part(p.prefix,'-',s.pos)=s.segment
 WHERE cardinality(string_to_array(p.prefix,'-'))=$2
 GROUP BY p.prefix,p.tag_ids HAVING count(*)=$2 AND array_agg(s.id ORDER BY s.id)<>p.tag_ids
 UNION ALL
 SELECT a.segment||'-'||b.segment FROM segments a JOIN segments b ON a.pos=1 AND b.pos=2
 WHERE $2=2 AND a.segment='GB' AND b.segment ~ '^[0-9]{8}$' LIMIT 1`), rule, len(rule)).Scan(&conflict)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	names := make([]string, 0, len(rule))
	for _, part := range rule {
		field, _ := cfg.Active(part.Field)
		names = append(names, field.Name)
	}
	return bad("「" + strings.Join(names, "、") + "」的编号前缀 " + conflict + " 已被其他组合或日期编号使用，请调整代表值")
}

func (s Store) issueParts(ctx context.Context, tx pgx.Tx, cfg app.Config, cmd app.Save, preview bool) ([]app.IssuedPart, error) {
	parts := make([]app.IssuedPart, 0, len(cfg.Rule))
	for key := range cmd.TextValues {
		if !slices.ContainsFunc(cfg.Rule, func(p app.RulePart) bool { return p.Kind == "text" && p.Field == key }) {
			return nil, bad("手填项不属于当前规则")
		}
	}
	for _, p := range cfg.Rule {
		part := app.IssuedPart{RulePart: p}
		field, _ := cfg.Active(p.Field)
		part.FieldName = field.Name
		value := strings.TrimSpace(rawText(cmd.Values[p.Field]))
		if p.Kind == "text" {
			value = strings.TrimSpace(cmd.TextValues[p.Field])
			part.FieldName = p.Name
		}
		if value == "" {
			continue
		}
		part.Value = value
		switch p.Kind {
		case "text", "date":
			segment, err := p.InputSegment(value)
			if err != nil {
				return nil, err
			}
			part.Segment = p.Code + segment
		case "number":
			if _, err := field.Validate(cmd.Values[p.Field]); err != nil {
				return nil, err
			}
			// PostgreSQL stores batch numbers as JSONB numeric. Render the exact
			// same decimal for exponent notation and trailing zeroes in a preview.
			if err := tx.QueryRow(ctx, "SELECT trim_scale($1::numeric)::text", value).Scan(&part.Value); err != nil {
				return nil, err
			}
			part.Segment = p.Code + part.Value
		default:
			names, err := field.SelectionValues(cmd.Values[p.Field])
			if err != nil {
				return nil, err
			}
			var segments []string
			for _, name := range names {
				var tag app.Tag
				if preview && field.IsRack() && field.ScanQR && !field.Regular(name) {
					if !field.ValidChoice(name) {
						return nil, bad("晒架号无效")
					}
					tag, err = s.findTag(ctx, tx, field.ID, name)
					if errors.Is(err, pgx.ErrNoRows) {
						// A new rack has no issued series. Use a non-persistent ID only for the read-only preview.
						tag, err = app.Tag{ID: -1, Name: name}, nil
					}
				} else if p.Kind == "range" {
					tag, err = s.rangeTag(ctx, tx, field, name)
				} else {
					tag, err = s.findTag(ctx, tx, p.Field, name)
				}
				if errors.Is(err, pgx.ErrNoRows) || err == nil && p.Kind != "range" && !field.UsesValue() && tag.Code == "" {
					return nil, bad("请为「" + field.Name + " · " + name + "」设置代表值")
				}
				if err != nil {
					return nil, err
				}
				segment := tag.Code
				if p.Kind == "range" {
					segment = tag.Name
				} else if field.UsesValue() {
					segment, err = (app.RulePart{Kind: "text", Name: field.Name}).InputSegment(name)
					if err != nil {
						return nil, err
					}
				}
				segments = append(segments, segment)
				if len(names) == 1 {
					part.Tag = &tag
				} else {
					part.Tags = append(part.Tags, tag)
				}
			}
			part.Value = strings.Join(names, "、")
			part.Segment = p.Code + strings.Join(segments, "+")
		}
		parts = append(parts, part)
	}
	return parts, nil
}

var legacyPrefix = regexp.MustCompile(`^GB-[0-9]{8}$`)

func (s Store) shortNumber(ctx context.Context, tx pgx.Tx, parts []app.IssuedPart, issue bool) (string, error) {
	// Keep a non-nil empty array for the shared sequence of rules without tags.
	ids := make([]int64, 0, len(parts))
	segments := make([]string, len(parts))
	for i, p := range parts {
		if p.Tag != nil {
			ids = append(ids, p.Tag.ID)
		}
		for _, tag := range p.Tags {
			ids = append(ids, tag.ID)
		}
		segments[i] = p.Segment
	}
	slices.Sort(ids)
	prefix := strings.Join(segments, "-")
	// Leave room for index tuple headers and the counter in the unique number.
	if len(prefix) > 2048 || len(ids) > 256 {
		return "", bad("批次号过长，请缩短手填内容或减少编号组成项")
	}
	if legacyPrefix.MatchString(prefix) {
		return "", bad("编号前缀与旧日期批次号冲突，请调整编号内容")
	}
	var n int64
	if issue {
		used, err := tx.Exec(ctx, s.sql("INSERT INTO @.green_batch_prefixes AS p VALUES($1,$2) ON CONFLICT(prefix) DO UPDATE SET prefix=EXCLUDED.prefix WHERE p.tag_ids=EXCLUDED.tag_ids"), prefix, ids)
		if err != nil {
			return "", err
		}
		if used.RowsAffected() != 1 {
			return "", bad("编号前缀冲突，请联系管理员")
		}
		err = tx.QueryRow(ctx, s.sql("INSERT INTO @.green_batch_series AS s VALUES($1,1) ON CONFLICT(tag_ids) DO UPDATE SET last_no=s.last_no+1 RETURNING last_no"), ids).Scan(&n)
		if err != nil {
			return "", err
		}
	} else {
		var conflict bool
		err := tx.QueryRow(ctx, s.sql(`SELECT 1+COALESCE((SELECT last_no FROM @.green_batch_series WHERE tag_ids=$1),0),
			EXISTS(SELECT 1 FROM @.green_batch_prefixes WHERE prefix=$2 AND tag_ids<>$1)`), ids, prefix).Scan(&n, &conflict)
		if err != nil {
			return "", err
		}
		if conflict {
			return "", bad("编号前缀冲突，请联系管理员")
		}
	}
	no, last, err := s.availableNumber(ctx, tx, prefix, n, 2)
	if err == nil && issue && last != n {
		_, err = tx.Exec(ctx, s.sql("UPDATE @.green_batch_series SET last_no=$2 WHERE tag_ids=$1"), ids, last)
	}
	return no, err
}
func (s Store) Preview(ctx context.Context, cmd app.Save) (string, error) {
	var no string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		cfg, err := s.config(ctx, tx, "FOR SHARE")
		if err != nil {
			return err
		}
		if cmd.ConfigVersion != cfg.Version {
			return app.ErrConflict
		}
		if len(cfg.Rule) == 0 {
			return nil
		}
		parts, err := s.issueParts(ctx, tx, cfg, cmd, true)
		if err != nil {
			return err
		}
		if len(parts) == 0 {
			no, err = s.dayNumber(ctx, tx, false)
		} else {
			no, err = s.shortNumber(ctx, tx, parts, false)
		}
		return err
	})
	return no, err
}
func (s Store) nextNumber(ctx context.Context, tx pgx.Tx, parts []app.IssuedPart) (string, error) {
	if len(parts) > 0 {
		return s.shortNumber(ctx, tx, parts, true)
	}
	return s.dayNumber(ctx, tx, true)
}

func (s Store) dayNumber(ctx context.Context, tx pgx.Tx, issue bool) (string, error) {
	var day string
	var n int64
	query := `SELECT d,1+COALESCE((SELECT last_no FROM @.green_batch_numbers WHERE day=d),0) FROM (SELECT to_char(now() AT TIME ZONE 'Asia/Shanghai','YYYYMMDD') AS d) today`
	if issue {
		query = `INSERT INTO @.green_batch_numbers AS counters VALUES(to_char(now() AT TIME ZONE 'Asia/Shanghai','YYYYMMDD'),1) ON CONFLICT(day) DO UPDATE SET last_no=counters.last_no+1 RETURNING day,last_no`
	}
	if err := tx.QueryRow(ctx, s.sql(query)).Scan(&day, &n); err != nil {
		return "", err
	}
	no, last, err := s.availableNumber(ctx, tx, "GB-"+day, n, 4)
	if err == nil && issue && last != n {
		_, err = tx.Exec(ctx, s.sql("UPDATE @.green_batch_numbers SET last_no=$2 WHERE day=$1"), day, last)
	}
	return no, err
}

// Manual labels can reserve future suffixes without changing a sequence.
// Issuers already hold its row lock; previews use the same skip logic without
// modifying the counter.
func (s Store) availableNumber(ctx context.Context, tx pgx.Tx, prefix string, n int64, width int) (string, int64, error) {
	for {
		no := fmt.Sprintf("%s-%0*d", prefix, width, n)
		taken, err := s.numberTaken(ctx, tx, no)
		if err != nil {
			return "", 0, err
		}
		if !taken {
			return no, n, nil
		}
		n++
	}
}
