package sales

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/sales"
)

// The selectable identity is the product and its stable BOM spec. Variant IDs
// change when publishing a recipe revision, and are frozen by each order.
const processingSpecColumns = `SELECT p.id,s.id,p.name,COALESCE(NULLIF(v.spec_name_snapshot,''),s.name),COALESCE(NULLIF(v.inventory_unit,''),s.inventory_unit)`

const processingSpecSource = `
 FROM %[1]s.production_bom_output_bindings b
 JOIN %[1]s.products p ON p.id=b.output_id AND p.active
 JOIN %[1]s.production_boms bom ON bom.id=b.bom_id AND bom.output_type='product' AND bom.output_product_id=p.id AND bom.status='active'
 JOIN %[1]s.production_bom_versions ver ON ver.id=b.bom_version_id AND ver.bom_id=b.bom_id AND ver.status='published'
 JOIN %[1]s.production_bom_version_variants v ON v.version_id=ver.id
 JOIN %[1]s.production_bom_specs s ON s.id=v.bom_spec_id AND s.bom_id=b.bom_id`

const processingSpecFilter = ` WHERE b.output_type='product' AND b.is_default`

func (r Repository) ListProcessingSpecOptions(ctx context.Context) ([]app.ProcessingSpecOption, error) {
	// Ownership only helps users find a spec. Shared products and owners without
	// a portal binding must remain selectable, including on existing rules.
	const query = processingSpecColumns + `,
 COALESCE(s.code,''),COALESCE(p.customer_id,0),COALESCE(c.name,''),COALESCE(profile.processing_price_template_id,0)` + processingSpecSource + `
 LEFT JOIN %[1]s.customers c ON c.id=p.customer_id
 LEFT JOIN %[1]s.customer_portal_profiles profile ON profile.customer_id=p.customer_id` + processingSpecFilter + `
 ORDER BY p.name,v.sort_order,s.id`
	rows, err := r.pool.Query(ctx, fmt.Sprintf(query, r.schema))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[app.ProcessingSpecOption])
}

func (r Repository) bindDynamicRuleTx(ctx context.Context, tx pgx.Tx, rule *app.OutsourceTemplateRuleInput) error {
	rule.CombinedOperationName, rule.ProductName, rule.SpecName = "", "", ""
	if rule.CombinedOperationID > 0 {
		if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT name FROM %s.manufacturing_operations WHERE id=$1 AND status='active' FOR SHARE", r.schema), rule.CombinedOperationID).Scan(&rule.CombinedOperationName); err != nil {
			return fmt.Errorf("制袋工序无效，请重新选择: %w", err)
		}
	}
	if rule.ProductID > 0 {
		var id, spec int64
		var unit string
		const query = processingSpecColumns + processingSpecSource + processingSpecFilter + " AND p.id=$1 AND s.id=$2 FOR SHARE OF p,b,ver,v,s"
		if err := tx.QueryRow(ctx, fmt.Sprintf(query, r.schema), rule.ProductID, rule.BomSpecID).Scan(&id, &spec, &rule.ProductName, &rule.SpecName, &unit); err != nil {
			if err == pgx.ErrNoRows {
				return fmt.Errorf("商品规格已变更，请重新选择已发布的规格")
			}
			return err
		}
		if rule.CombinedOperationID > 0 && unit != "盒" {
			return fmt.Errorf("组合计价请选择盒装商品规格")
		}
	}
	return nil
}
