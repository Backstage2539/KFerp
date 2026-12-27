package sales

import (
	"context"
	"encoding/json"
	"fmt"

	salesapp "orderapp/internal/application/sales"

	"github.com/jackc/pgx/v5"
)

const orderPublicationTraceSQL = `
	SELECT b.id,
	       COALESCE(NULLIF(to_jsonb(b)->'config_json'->'publication_batch'->>'table_name',''),b.product_type_name,''),
	       b.owner_type,b.owner_key,
	       CASE WHEN b.owner_type='official' THEN '工厂公共' ELSE COALESCE(c.name,'客户 #'||b.owner_key) END,
	       COALESCE(b.version_no,''),to_char(b.published_at AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS')
	FROM %[1]s.bean_list_publications b
	LEFT JOIN %[1]s.customers c ON c.id::text=b.owner_key AND b.owner_type='customer'`

type orderPublicationTrace struct {
	id          int64
	name        string
	ownerType   string
	ownerKey    string
	ownerName   string
	version     string
	publishedAt string
}

func (p *orderPublicationTrace) scan(row pgx.Row) error {
	return row.Scan(&p.id, &p.name, &p.ownerType, &p.ownerKey, &p.ownerName, &p.version, &p.publishedAt)
}

func (p orderPublicationTrace) apply(source map[string]any) (string, error) {
	if source == nil {
		source = map[string]any{}
	}
	source["price_list_name"] = p.name
	source["price_list_owner_type"] = p.ownerType
	source["price_list_owner_key"] = p.ownerKey
	source["price_list_owner_name"] = p.ownerName
	source["price_list_published_at"] = p.publishedAt
	source["version"] = p.version
	source["publication_id"] = p.id
	result, err := json.Marshal(source)
	return string(result), err
}

// New writes freeze metadata from the selected publication.
func orderPublicationTraceSnapshot(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, schema string, id int64, raw string, preserve bool) (string, error) {
	if id <= 0 {
		return raw, nil
	}
	var source map[string]any
	_ = json.Unmarshal([]byte(raw), &source)
	if preserve && source["price_list_published_at"] != nil {
		return raw, nil
	}
	var p orderPublicationTrace
	err := p.scan(q.QueryRow(ctx, fmt.Sprintf(orderPublicationTraceSQL+" WHERE b.id=$1", schema), id))
	if err == pgx.ErrNoRows {
		return raw, nil
	}
	if err != nil {
		return "", err
	}
	return p.apply(source)
}

// Historical lines may share a publication but have different prices and production
// snapshots. Read each missing publication once and merge only its metadata.
func (r Repository) enrichOrderPublicationTraces(ctx context.Context, items []salesapp.OrderEditItem) error {
	type pendingLine struct {
		index  int
		source map[string]any
	}
	pending := make(map[int64][]pendingLine)
	var ids []int64
	for i := range items {
		id := items[i].BeanListPublicationID
		if id <= 0 {
			continue
		}
		var source map[string]any
		_ = json.Unmarshal([]byte(items[i].PriceSourceJSON), &source)
		if source["price_list_published_at"] != nil {
			continue
		}
		if len(pending[id]) == 0 {
			ids = append(ids, id)
		}
		pending[id] = append(pending[id], pendingLine{i, source})
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := r.pool.Query(ctx, fmt.Sprintf(orderPublicationTraceSQL+" WHERE b.id=ANY($1)", r.schema), ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var p orderPublicationTrace
		if err := p.scan(rows); err != nil {
			return err
		}
		for _, line := range pending[p.id] {
			raw, err := p.apply(line.source)
			if err != nil {
				return err
			}
			items[line.index].PriceSourceJSON = raw
		}
	}
	return rows.Err()
}
