package productcreator

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	pg "orderapp/internal/infrastructure/postgres"
)

type greenOption struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Code       string `json:"code"`
	MaterialID int64  `json:"material_id,omitempty"`
}

func (r Repository) GreenReceiptOptions(ctx context.Context, owner int64, search string) (any, error) {
	get := func(query string) ([]greenOption, error) {
		rows, err := r.pool.Query(ctx, fmt.Sprintf(query, r.schema), owner, search)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, func(row pgx.CollectableRow) (greenOption, error) {
			var v greenOption
			err := row.Scan(&v.ID, &v.Name, &v.Code, &v.MaterialID)
			return v, err
		})
	}
	products, err := get(`SELECT p.id,p.name,coalesce(p.sku_code,''),coalesce(m.material_id,0) FROM %[1]s.products p LEFT JOIN %[1]s.customer_green_sale_materials m ON m.product_id=p.id AND m.customer_id=$1 WHERE p.active AND p.customer_id IN (0,$1) AND p.product_kind='green_bean' AND concat_ws(' ',p.name,p.sku_code) ILIKE '%%'||$2||'%%' ORDER BY p.name,p.id LIMIT 100`)
	if err != nil {
		return nil, err
	}
	materials, err := get(`SELECT id,name,code,0 FROM %s.materials WHERE owner_customer_id=$1 AND deprecated_at IS NULL AND NOT is_semi_finished AND kind IN ('green_bean','bean','other') AND unit IN ('kg','g','公斤','千克','克') AND concat_ws(' ',name,code) ILIKE '%%'||$2||'%%' ORDER BY name,id LIMIT 100`)
	if err != nil {
		return nil, err
	}
	return map[string]any{"products": products, "materials": materials}, nil
}
func (r Repository) BindGreenReceiptMaterial(ctx context.Context, owner, product, material int64, actor string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", fmt.Sprintf("green-sale/%d/%d", owner, product)); err != nil {
		return err
	}
	var id int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT m.id FROM %[1]s.materials m JOIN %[1]s.products p ON p.id=$2 AND p.active AND p.product_kind='green_bean' AND p.customer_id IN(0,$1) JOIN %[1]s.customers c ON c.id=$1 AND c.active WHERE m.id=$3 AND m.owner_customer_id=$1 AND NOT m.is_semi_finished AND m.kind IN('bean','green_bean','other') AND m.unit IN ('kg','g','公斤','千克','克') AND m.deprecated_at IS NULL FOR SHARE OF p,c,m`, r.schema), owner, product, material).Scan(&id)
	if err == pgx.ErrNoRows {
		return fmt.Errorf("请选择本客户的生豆原料和有效的生豆销售商品")
	}
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, fmt.Sprintf("INSERT INTO %s.customer_green_sale_materials(customer_id,product_id,material_id) VALUES($1,$2,$3) ON CONFLICT(customer_id,product_id) DO NOTHING", r.schema), owner, product, material)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		if err = tx.QueryRow(ctx, fmt.Sprintf("SELECT material_id FROM %s.customer_green_sale_materials WHERE customer_id=$1 AND product_id=$2", r.schema), owner, product).Scan(&id); err != nil {
			return err
		}
		if id != material {
			return fmt.Errorf("该销售商品已对应客户物料 #%d", id)
		}
	} else if err = pg.AuditInsertTx(ctx, tx, r.schema, actor, "material", &material, "bind_retained_green_sale", nil, nil, nil, pg.AuditMeta{"product_id": product, "customer_id": owner}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
