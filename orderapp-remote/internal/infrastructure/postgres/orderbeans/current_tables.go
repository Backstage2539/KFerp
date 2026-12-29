package orderbeans

import (
	"context"
	"encoding/json"
	"fmt"

	"orderapp/internal/domain/pricepublication"
)

// CurrentPublicationIDs ranks automatic order pricing sources. Resolve table
// membership before filtering by product so a newly removed product cannot
// reappear from a superseded version. Explicit publication IDs bypass ranking.
func CurrentPublicationIDs(ctx context.Context, q rowQuerier, schema, customerKey, listType string) ([]int64, error) {
	query := fmt.Sprintf(`
        SELECT COALESCE(json_agg(json_build_object(
            'id', id, 'owner', owner_type,
            'type', COALESCE(NULLIF(classification_template_id,0), product_type_category_id,0),
            'batch', config_json->'publication_batch'
        ) ORDER BY (owner_type='customer') DESC, published_at DESC NULLS LAST,id DESC), '[]'::json)
        FROM %s.bean_list_publications
        WHERE status='published' AND publication_purpose='factory_supply' AND list_type=$1
          AND (owner_type='official' OR ($2<>'' AND owner_type='customer' AND owner_key=$2))
    `, schema)
	var raw []byte
	if err := q.QueryRow(ctx, query, listType, customerKey).Scan(&raw); err != nil {
		return nil, err
	}
	var rows []struct {
		ID    int64
		Owner string
		Type  int64
		Batch pricepublication.Table
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	type group struct {
		owner    string
		category int64
	}
	groups := make(map[group][]pricepublication.Table)
	var order []group
	for _, row := range rows {
		key := group{row.Owner, row.Type}
		if len(groups[key]) == 0 {
			order = append(order, key)
		}
		row.Batch.ID = row.ID
		groups[key] = append(groups[key], row.Batch)
	}
	var ids []int64
	for _, key := range order {
		active, primary := pricepublication.CurrentTables(groups[key])
		ids = append(ids, primary)
		for _, id := range active {
			if id != primary {
				ids = append(ids, id)
			}
		}
	}
	return ids, nil
}
