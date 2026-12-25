package sales

import (
	"context"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/sales"
)

// Apply generic input and fixed charges once, on the shared roast. Generic
// deliverable charges exclude intermediates and singles actually put in boxes.
// Operation-specific rules still measure every piece produced on that machine.
func (r Repository) roastBillingRulesTx(ctx context.Context, tx pgx.Tx, m *app.ProcessingBillingMetrics, rules []app.OutsourceTemplateRule) ([]app.OutsourceTemplateRule, bool, error) {
	var batch int64
	var roast, product bool
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT coalesce((to_jsonb(w)->'sales_spec_snapshot_json'->>'roast_request_id')::bigint,0),
 coalesce(to_jsonb(w)->'sales_spec_snapshot_json'?'roast_input_g',false),coalesce(to_jsonb(w)->>'output_type'='product',false)
 FROM %s.work_orders w WHERE w.id=$1`, r.schema), m.WorkOrderID).Scan(&batch, &roast, &product)
	if err != nil || batch == 0 {
		return rules, false, err
	}
	filtered := make([]app.OutsourceTemplateRule, 0, len(rules))
	deliverables := false
	for _, rule := range rules {
		if rule.OperationID == 0 {
			switch rule.Basis {
			case app.BillingBasisActualInputKG, app.BillingBasisFixedPerWorkOrder:
				if !roast {
					continue
				}
			case app.BillingBasisActualOutputKG, app.BillingBasisActualUnits:
				if !product {
					continue
				}
				deliverables = true
			}
		}
		filtered = append(filtered, rule)
	}
	if !deliverables {
		return filtered, true, nil
	}
	var pending bool
	var consumed float64
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT coalesce(bool_or(w.status NOT IN('completed','cancelled','stopped')),false),
 coalesce(sum(r.consumed_units),0)::float8
 FROM %[1]s.work_order_dependencies d JOIN %[1]s.work_orders w ON w.id=d.work_order_id
 LEFT JOIN %[1]s.work_order_material_reservations r ON r.work_order_id=w.id AND r.component_type=d.component_type AND r.component_id=d.component_id AND r.component_bom_spec_id=d.component_bom_spec_id
 WHERE d.depends_on_work_order_id=$1 AND d.component_type='product' AND (w.sales_spec_snapshot_json->>'roast_request_id')::bigint=$2`, r.schema), m.WorkOrderID, batch).Scan(&pending, &consumed)
	if err != nil {
		return nil, true, err
	}
	if pending {
		return nil, true, fmt.Errorf("工单 %s 的装盒尚未结束，请在核对散袋实耗后结算", m.WorkOrderNo)
	}
	if consumed > 0 {
		if consumed > m.ActualUnits {
			return nil, true, fmt.Errorf("工单 %s 的装盒实耗超过单袋实产，请核对入库与领料", m.WorkOrderNo)
		}
		m.ActualOutputKG = math.Round(m.ActualOutputKG*(m.ActualUnits-consumed)/m.ActualUnits*1e6) / 1e6
		m.ActualUnits -= consumed
	}
	return filtered, true, nil
}
