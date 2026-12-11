package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// CustomerClassification resolves a node in the owner's catalog, including uniquely mapped legacy drafts.
func CustomerClassification(ctx context.Context, reader interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, schema string, ownerID, groupID, itemID, nodeID int64) (string, int64, error) {
	var name string
	query := fmt.Sprintf(`WITH RECURSIVE category_path AS (
		SELECT id,source_group_id,source_item_id,parent_source_item_id,name,ARRAY[id] visited,0 depth
		FROM %[1]s.customer_product_catalog_nodes WHERE customer_id=$1 AND source_group_id=$2 AND source_item_id=$3 AND ($4=0 OR id=$4)
		UNION ALL
		SELECT c.id,c.source_group_id,c.source_item_id,c.parent_source_item_id,c.name,p.visited||c.id,p.depth+1
		FROM %[1]s.customer_product_catalog_nodes c JOIN category_path p ON c.customer_id=$1 AND c.source_group_id=p.source_group_id
			AND c.source_item_id=p.parent_source_item_id AND p.source_item_id<>0 AND NOT c.id=ANY(p.visited)
	) SELECT min(id) FILTER (WHERE depth=0),string_agg(name,' / ' ORDER BY depth DESC) FROM category_path HAVING count(*) FILTER (WHERE depth=0)=1`, schema)
	if err := reader.QueryRow(ctx, query, ownerID, groupID, itemID, nodeID).Scan(&nodeID, &name); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", 0, fmt.Errorf("分类不属于当前客户，请选择该客户的目录")
		}
		return "", 0, err
	}
	return name, nodeID, nil
}

// ProductionBomOwnerSQL refers to the joined direct output. Missing outputs have an unknown owner.
const ProductionBomOwnerSQL = `CASE WHEN pb.output_type='material' AND om.id IS NOT NULL THEN COALESCE(om.owner_customer_id,0) WHEN COALESCE(NULLIF(pb.output_type,''),'product')='product' AND op.id IS NOT NULL THEN COALESCE(op.customer_id,0) END`

func ProductionBomOwner(ctx context.Context, tx pgx.Tx, schema string, bomID int64) (int64, error) {
	var owner *int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT %s FROM %s.production_boms pb LEFT JOIN %s.products op ON op.id=pb.output_product_id LEFT JOIN %s.materials om ON om.id=pb.output_material_id WHERE pb.id=$1 FOR UPDATE OF pb`, ProductionBomOwnerSQL, schema, schema, schema), bomID).Scan(&owner)
	if err != nil {
		return 0, err
	}
	if owner == nil {
		return 0, fmt.Errorf("BOM 归属待确认，请先核对产出档案")
	}
	return *owner, nil
}
