package sales

import (
	"context"
	"errors"
	"fmt"
	app "orderapp/internal/application/sales"
	"orderapp/internal/domain/inventory"

	"github.com/jackc/pgx/v5"
)

func (r Repository) ListProcessingFactoryMaterialOptions(ctx context.Context) ([]app.ProcessingMaterialOption, error) {
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`SELECT id, name, unit FROM %s.materials
 WHERE owner_customer_id=0 AND deprecated_at IS NULL ORDER BY name,id`, r.schema))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[app.ProcessingMaterialOption])
}

func (r Repository) bindNegotiatedMaterialRuleTx(ctx context.Context, tx pgx.Tx, rule *app.OutsourceTemplateRuleInput) error {
	var unit string
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT name,unit FROM %s.materials
 WHERE id=$1 AND owner_customer_id=0 AND deprecated_at IS NULL FOR SHARE`, r.schema), rule.MaterialID).Scan(&rule.MaterialName, &unit)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("请选择有效的工厂物料")
	}
	if err != nil {
		return err
	}
	if rule.BillingUnit != unit && !(inventory.BulkWeightUnitGrams(unit) > 0 && inventory.BulkWeightUnitGrams(rule.BillingUnit) > 0) {
		return fmt.Errorf("%s的计价单位应与库存单位%s匹配", rule.MaterialName, unit)
	}
	return nil
}

// The reservation's consumed balances reflect its physical issues and all
// posted returns. Never charge a planned amount, a product component, or a
// customer-owned allocation just because it has the same material ID.
func (r Repository) loadFactoryMaterialNetTx(ctx context.Context, tx pgx.Tx, customerID, workOrderID int64, rules []app.OutsourceTemplateRule, metrics *app.ProcessingBillingMetrics) error {
	var ids []int64
	for _, rule := range rules {
		if rule.Basis == app.BillingBasisFactoryMaterialConsumed {
			ids = append(ids, rule.MaterialID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT material_id, SUM(consumed_g)::bigint, SUM(consumed_units)::bigint
 FROM %s.customer_processing_material_reservations
 WHERE work_order_id=$1 AND customer_id=$2 AND material_id=ANY($3)
   AND COALESCE(NULLIF(component_type,''),'material')='material'
   AND source_owner_type='factory' AND source_customer_id=0 AND status IN ('reserved','consumed')
 GROUP BY material_id`, r.schema), workOrderID, customerID, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	metrics.FactoryMaterialNet = map[int64]app.ProcessingMaterialMeasure{}
	for rows.Next() {
		var id int64
		var net app.ProcessingMaterialMeasure
		if err := rows.Scan(&id, &net.Grams, &net.Units); err != nil {
			return err
		}
		metrics.FactoryMaterialNet[id] = net
	}
	return rows.Err()
}
