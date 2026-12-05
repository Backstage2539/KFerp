package customerportal

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/customerportal"
)

// Product creator requires a published specification even for weight-based bulk
// output. Keep the single kilogram variant reusable by route and yield. Its
// placeholder input is replaced with the customer's exact source on the order.
func (r Repository) bindBulkRoastSpec(ctx context.Context, tx pgx.Tx, p *app.ProcessingWorkOrderType, actor string) error {
	code := fmt.Sprintf("CP-BULK-KG-%d-%s", p.RouteID, strconv.FormatFloat(p.YieldRate, 'f', -1, 64))
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", r.schema+":"+code); err != nil {
		return err
	}
	var templateID int64
	err := tx.QueryRow(ctx, fmt.Sprintf("SELECT id FROM %s.production_bom_spec_templates WHERE code=$1", r.schema), code).Scan(&templateID)
	if err == nil {
		return tx.QueryRow(ctx, fmt.Sprintf(`SELECT ver.id,v.id FROM %[1]s.production_bom_spec_template_versions ver JOIN %[1]s.production_bom_spec_template_variants v ON v.version_id=ver.id AND v.spec_key='bulk-kg' WHERE ver.template_id=$1 AND ver.version_no='v1' AND ver.status='published'`, r.schema), templateID).Scan(&p.SpecTemplateVersionID, &p.SpecTemplateVariantID)
	}
	if err != pgx.ErrNoRows {
		return err
	}
	err = tx.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s.production_bom_spec_templates(code,name,created_by,updated_by) VALUES($1,'代烘焙 · 散装公斤规格',$2,$2) RETURNING id", r.schema), code, actor).Scan(&templateID)
	if err != nil {
		return err
	}
	err = tx.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s.production_bom_spec_template_versions(template_id,version_no,status,created_by,published_by,published_at)VALUES($1,'v1','published',$2,$2,now()) RETURNING id", r.schema), templateID, actor).Scan(&p.SpecTemplateVersionID)
	if err != nil {
		return err
	}
	err = tx.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s.production_bom_spec_template_variants(version_id,spec_key,name,inventory_unit,is_default,process_route_id,material_loss_rate,logistics_weight_g)VALUES($1,'bulk-kg','散装熟豆','kg',true,$2,0,1000)RETURNING id", r.schema), p.SpecTemplateVersionID, p.RouteID).Scan(&p.SpecTemplateVariantID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf("INSERT INTO %s.production_bom_spec_template_variant_items(variant_id,is_main_input,consume_unit,qty_per_unit)VALUES($1,true,'main_input_unit',$2)", r.schema), p.SpecTemplateVariantID, 1/p.YieldRate)
	return err
}
