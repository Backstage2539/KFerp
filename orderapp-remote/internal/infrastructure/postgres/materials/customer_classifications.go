package materials

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	catalogapp "orderapp/internal/application/catalog"
	materialsapp "orderapp/internal/application/materials"
	postgresinfra "orderapp/internal/infrastructure/postgres"
	catalogpg "orderapp/internal/infrastructure/postgres/catalog"
)

func (r Repository) CustomerCatalogNodes(ctx context.Context, customerID int64) ([]catalogapp.CustomerCatalogNode, error) {
	return catalogpg.NewRepository(r.pool, r.schema).CustomerCatalogNodes(ctx, customerID)
}

func (r Repository) CustomerClassificationMode(ctx context.Context, customerID int64) (string, bool, error) {
	return r.customerClassificationMode(ctx, r.pool, customerID)
}

// A product catalog alone does not select customer mode. Preserve existing
// material assignments to customer nodes outside the enabled material templates.
func (r Repository) customerClassificationMode(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, customerID int64) (string, bool, error) {
	var mode string
	var configured bool
	err := db.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(s.mode, CASE WHEN EXISTS (
			SELECT 1 FROM %[1]s.materials m
			JOIN %[1]s.business_group_assignments a ON a.object_id=m.id
				AND a.usage_key='material_catalog' AND a.object_key='material' AND a.object_ref=''
			JOIN %[1]s.customer_product_catalog_nodes n ON n.customer_id=m.owner_customer_id
				AND n.source_group_id=a.group_id AND n.source_item_id=a.group_item_id
			WHERE m.owner_customer_id=c.id AND a.group_id>0 AND NOT EXISTS (
				SELECT 1 FROM %[1]s.business_group_usages u
				JOIN %[1]s.business_groups g ON g.id=u.group_id AND g.active
				WHERE u.group_id=a.group_id AND u.active AND lower(u.usage_key)='material_catalog'
					AND left(lower(btrim(g.code)),8)<>'default_'
					AND btrim(g.name) NOT IN ('商品默认分组','生产 BOM 默认分组','仓库库存默认分组')
			)
		) THEN 'customer' ELSE 'default' END), s.customer_id IS NOT NULL
		FROM %[1]s.customers c
		LEFT JOIN %[1]s.customer_material_classification_settings s ON s.customer_id=c.id
		WHERE c.id=$1 AND c.active`, r.schema), customerID).Scan(&mode, &configured)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, materialsapp.ErrClassificationCustomer
	}
	return mode, configured, err
}

func (r Repository) SaveCustomerClassificationMode(ctx context.Context, customerID int64, mode, actor string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Serialize even the first save, when the settings row does not exist yet.
	var name string
	err = tx.QueryRow(ctx, "SELECT name FROM "+r.schema+".customers WHERE id=$1 AND active FOR UPDATE", customerID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return materialsapp.ErrClassificationCustomer
	}
	if err != nil {
		return err
	}
	old, _, err := r.customerClassificationMode(ctx, tx, customerID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_material_classification_settings(customer_id,mode,updated_by)
		VALUES($1,$2,$3)
		ON CONFLICT(customer_id) DO UPDATE SET mode=excluded.mode,updated_by=excluded.updated_by,updated_at=now()`, r.schema), customerID, mode, actor)
	if err != nil {
		return err
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, actor, "customer_material_classification", &customerID,
		"save_material_classification_mode", postgresinfra.StrPtr("material_classification_mode"), &old, &mode,
		postgresinfra.AuditMeta{"customer_id": customerID, "customer_name": name, "mode": mode}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
