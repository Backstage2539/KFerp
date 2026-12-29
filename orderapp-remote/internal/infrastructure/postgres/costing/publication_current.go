package costing

import (
	"context"
	"fmt"

	"orderapp/internal/application/costing"
	"orderapp/internal/domain/pricepublication"
)

// Keep historical batches intact. Only the current view combines independent
// releases, and only within the same type, classification and owner scope.
func (r Repository) currentPublicationTables(ctx context.Context, db costingReader, where string, args []any, preference string) ([]costing.BeanListPublicationSummary, *costing.BeanListPublicationSummary, error) {
	// Bound the read using compact summary columns before accessing config_json.
	// A release with multiple rows, or a legacy release, must be a full batch.
	// For one-row batches the domain resolver checks the explicit marker below.
	rows, err := db.Query(ctx, fmt.Sprintf(`WITH ranked AS (
		SELECT id AS row_id, list_type AS kind, COALESCE(NULLIF(classification_template_id,0),product_type_category_id,0) AS group_id,
		       COALESCE(NULLIF(publication_release_id,''),'legacy:'||id::text) AS batch_key,
		       row_number() OVER (ORDER BY %[1]s published_at DESC NULLS LAST,id DESC) AS position_no
		FROM %[2]s.bean_list_publications WHERE %[3]s
	), history AS (
		SELECT * FROM ranked WHERE (kind,group_id)=(SELECT kind,group_id FROM ranked WHERE position_no=1)
	), boundary AS (
		SELECT max(position_no) AS last_position FROM history GROUP BY batch_key
		HAVING count(*)>1 OR batch_key LIKE 'legacy:%%'
		ORDER BY min(position_no) LIMIT 1
	)
	SELECT %[4]s,
		COALESCE(config_json->'publication_batch'->>'single_table','')='true',
		COALESCE(config_json->'publication_batch'->>'default_table_key','')
	FROM history h JOIN %[2]s.bean_list_publications p ON p.id=h.row_id
	LEFT JOIN boundary ON true
	WHERE last_position IS NULL OR h.position_no<=last_position
	ORDER BY h.position_no`, preference, r.schema, where, publicationSummaryColumns), args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var history []pricepublication.Table
	byID := map[int64]costing.BeanListPublicationSummary{}
	for rows.Next() {
		row, err := scanPublicationSummary(rows, true)
		if err != nil {
			return nil, nil, err
		}
		// The summary's legacy table_key is the decimal ID. The editor uses
		// legacy:<id> as its stable identity when publishing such a table.
		if row.ReleaseID == fmt.Sprintf("legacy:%d", row.ID) {
			row.TableKey = row.ReleaseID
		}
		history = append(history, pricepublication.Table{ID: row.ID, ReleaseID: row.ReleaseID, TableKey: row.TableKey, DefaultTableKey: row.DefaultTableKey, SingleTable: row.SingleTable, IsDefaultTable: row.IsDefaultTable})
		byID[row.ID] = row
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	ids, defaultID := pricepublication.CurrentTables(history)
	current := make([]costing.BeanListPublicationSummary, 0, len(ids))
	var selected *costing.BeanListPublicationSummary
	for _, id := range ids {
		row := byID[id]
		row.IsDefaultTable = id == defaultID
		if row.IsDefaultTable {
			selected = &row
		}
		current = append(current, row)
	}
	return current, selected, nil
}

func (r Repository) currentPublications(ctx context.Context, query costing.BeanListPublicationQuery) ([]costing.BeanListPublicationSummary, *costing.BeanListPublicationSummary, error) {
	where, args := publicationSummaryScope(query, "published")
	return r.currentPublicationTables(ctx, r.readDB(ctx), where, args, publicationSummaryPreferenceOrder(query))
}

func (r Repository) rejectCurrentPublicationArchive(ctx context.Context, tx costingReader, cmd costing.ArchiveBeanListPublicationsCommand) error {
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT DISTINCT list_type,COALESCE(NULLIF(classification_template_id,0),product_type_category_id,0)
		FROM %s.bean_list_publications WHERE id=ANY($1) AND status='published' AND deleted_at IS NULL`, r.schema), cmd.IDs)
	if err != nil {
		return err
	}
	type scope struct {
		listType string
		groupID  int64
	}
	var scopes []scope
	for rows.Next() {
		var s scope
		if err := rows.Scan(&s.listType, &s.groupID); err != nil {
			rows.Close()
			return err
		}
		scopes = append(scopes, s)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	selected := map[int64]bool{}
	for _, id := range cmd.IDs {
		selected[id] = true
	}
	for _, s := range scopes {
		tables, _, err := r.currentPublicationTables(ctx, tx, `publication_purpose=$1 AND owner_type=$2 AND owner_key=$3
			AND list_type=$4 AND COALESCE(NULLIF(classification_template_id,0),product_type_category_id,0)=$5
			AND status='published' AND deleted_at IS NULL`, []any{cmd.PublicationPurpose, cmd.OwnerType, cmd.OwnerKey, s.listType, s.groupID}, "")
		if err != nil {
			return err
		}
		for _, table := range tables {
			if selected[table.ID] {
				return fmt.Errorf("价格表「%s」仍是当前发布版本，请先撤回或发布新版本", table.TableName)
			}
		}
	}
	return nil
}
