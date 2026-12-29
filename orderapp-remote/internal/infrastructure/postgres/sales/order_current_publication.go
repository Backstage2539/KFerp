package sales

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"orderapp/internal/domain/pricepublication"

	"github.com/jackc/pgx/v5"
)

// isCurrentDefaultOrderPublicationTx mirrors the order-form default-publication
// rules for one customer and one selected publication. SaveOrder calls it while
// holding a SHARE table lock, so a publish cannot change the default between
// validation and commit.
func isCurrentDefaultOrderPublicationTx(ctx context.Context, tx pgx.Tx, schema string, customerID, publicationID int64, listType string, explicitPublic ...bool) (bool, error) {
	if customerID <= 0 || publicationID <= 0 || strings.TrimSpace(listType) == "" {
		return false, nil
	}
	query := fmt.Sprintf(`
		WITH selected AS (
			SELECT b.id, b.owner_type, b.owner_key, b.list_type,
			       COALESCE(NULLIF(b.classification_template_id,0), NULLIF(b.product_type_category_id,0), 0) AS group_id
			FROM %[1]s.bean_list_publications b
			WHERE b.id=$2
			  AND b.list_type=$3
			  AND b.status='published'
			  AND b.publication_purpose='factory_supply'
		),
		eligible AS (
			SELECT s.*
			FROM selected s
			WHERE (
				s.owner_type='customer'
				AND s.owner_key=($1::bigint)::text
				AND (
					s.group_id>0 OR NOT EXISTS (
						SELECT 1 FROM %[1]s.bean_list_publications classified
						WHERE classified.owner_type='customer' AND classified.owner_key=($1::bigint)::text
						  AND classified.list_type=s.list_type AND classified.status='published'
						  AND classified.publication_purpose='factory_supply'
						  AND COALESCE(NULLIF(classified.classification_template_id,0), NULLIF(classified.product_type_category_id,0), 0)>0
					)
				)
			) OR (
				s.owner_type='official'
				AND (
					s.group_id>0 OR NOT EXISTS (
						SELECT 1 FROM %[1]s.bean_list_publications classified
						WHERE classified.owner_type='official' AND classified.list_type=s.list_type
						  AND classified.status='published' AND classified.publication_purpose='factory_supply'
						  AND COALESCE(NULLIF(classified.classification_template_id,0), NULLIF(classified.product_type_category_id,0), 0)>0
					)
				)
				AND ($4::boolean OR NOT EXISTS (
					SELECT 1 FROM %[1]s.bean_list_publications customer_version
					WHERE customer_version.owner_type='customer' AND customer_version.owner_key=($1::bigint)::text
					  AND customer_version.list_type=s.list_type
					  AND customer_version.status='published' AND customer_version.publication_purpose='factory_supply'
					  AND (
						COALESCE(NULLIF(customer_version.classification_template_id,0), NULLIF(customer_version.product_type_category_id,0), 0)=s.group_id
						OR (
							COALESCE(NULLIF(customer_version.classification_template_id,0), NULLIF(customer_version.product_type_category_id,0), 0)=0
							AND NOT EXISTS (
								SELECT 1 FROM %[1]s.bean_list_publications customer_classified
								WHERE customer_classified.owner_type='customer' AND customer_classified.owner_key=($1::bigint)::text
								  AND customer_classified.list_type=s.list_type
								  AND customer_classified.status='published' AND customer_classified.publication_purpose='factory_supply'
								  AND COALESCE(NULLIF(customer_classified.classification_template_id,0), NULLIF(customer_classified.product_type_category_id,0), 0)>0
							)
						)
					  )
				))
			)
		)
		SELECT b.id, COALESCE(b.config_json->'publication_batch','{}'::jsonb)
		FROM eligible s JOIN %[1]s.bean_list_publications b
		  ON b.list_type=s.list_type AND b.owner_type=s.owner_type AND b.owner_key=s.owner_key
		  AND b.status='published' AND b.publication_purpose='factory_supply'
		  AND COALESCE(NULLIF(b.classification_template_id,0), NULLIF(b.product_type_category_id,0), 0)=s.group_id
		ORDER BY b.published_at DESC NULLS LAST, b.id DESC
	`, schema)
	rows, err := tx.Query(ctx, query, customerID, publicationID, strings.TrimSpace(listType), len(explicitPublic) > 0 && explicitPublic[0])
	if err != nil {
		return false, err
	}
	defer rows.Close()
	var tables []pricepublication.Table
	for rows.Next() {
		var id int64
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			return false, err
		}
		var table pricepublication.Table
		if err := json.Unmarshal(raw, &table); err != nil {
			return false, err
		}
		table.ID = id
		tables = append(tables, table)
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	ids, _ := pricepublication.CurrentTables(tables)
	return slices.Contains(ids, publicationID), nil
}
