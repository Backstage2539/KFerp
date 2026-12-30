package sales

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/sales"
	"orderapp/internal/domain/inventory"
)

// A ready batch has one final product and a graph of upstream work orders.
// Only the final receipt is billable. Its request item freezes the recipe and
// prices used by the entire graph, including any manufacturing shortfalls.
func (r Repository) dynamicProcessingBillingTx(ctx context.Context, tx pgx.Tx, customer, work, version int64, rules []app.OutsourceTemplateRule, change processingOverride) (app.ProcessingBillingMetrics, []app.ProcessingBillingLine, float64, error) {
	m := app.ProcessingBillingMetrics{WorkOrderID: work, DynamicProcessing: true}
	var request, itemID, product, spec, variant int64
	var line int
	var locked app.ProcessingQuote
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT wo.work_order_no,wo.product_name,to_char(wo.completed_at,'YYYY-MM-DD HH24:MI'),wo.product_id,wo.bom_spec_id,wo.bom_variant_id,
  p.id,i.id,i.line_no,p.pricing_quote FROM %[1]s.work_orders wo
  JOIN %[1]s.processing_job_request_items i ON i.id=wo.processing_request_item_id
  JOIN %[1]s.processing_job_requests p ON p.id=i.request_id AND p.customer_id=wo.customer_id
  WHERE wo.id=$1 AND wo.customer_id=$2 AND wo.status='completed' AND wo.completed_at IS NOT NULL
  AND wo.sales_spec_snapshot_json->>'processing_recursive_request_id'=p.id::text
  AND p.pricing_quote->>'dynamic_processing'='true'`, r.schema), work, customer).Scan(&m.WorkOrderNo, &m.ProductName, &m.CompletedAt, &product, &spec, &variant, &request, &itemID, &line, &locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, nil, 0, fmt.Errorf("请按原锁价选择已完成的最终商品工单，前道工序随成品合并结算")
	}
	if err != nil {
		return m, nil, 0, err
	}
	repriced := locked.TemplateVersionID != version && change.SourceVersion == locked.TemplateVersionID && change.Version == version
	if repriced {
		// Rebind prices in memory only. Keep the original batch, ordered
		// quantity, operation graph and exact product/spec identities.
		locked.TemplateVersionID = version
		locked.Lines = nil
	}
	if locked.TemplateVersionID != version || len(locked.Items) != 1 || locked.Items[0].LineNo != line || locked.Items[0].Dynamic == nil {
		return m, nil, 0, fmt.Errorf("工单 %s 缺少匹配的锁价明细", m.WorkOrderNo)
	}
	frozen := locked.Items[0]
	item := *frozen.Dynamic
	if product != item.ProductID || spec != item.BomSpecID || variant != item.BomVariantID {
		return m, nil, 0, fmt.Errorf("工单 %s 入库规格与加工申请不一致", m.WorkOrderNo)
	}
	m.OrderedQty, m.BatchQty, m.BatchUnit, m.EstimatedAmount = item.OrderedQty, item.Qty, item.InventoryUnit, locked.TotalAmount
	if repriced {
		// Set tiers from the frozen order quantities before substituting the
		// actual receipt and operation measures. Re-scaling the actual yield
		// could select a different tier on the upstream input weight.
		revised, e := app.CalculateDynamicProcessingQuote(locked, rules, []app.DynamicProcessingItem{item}, &locked)
		if e != nil {
			return m, nil, 0, e
		}
		locked.Lines = revised.Lines
	}
	if err = r.dynamicReceiptTx(ctx, tx, customer, work, itemID, &item, &m); err != nil {
		return m, nil, 0, err
	}
	if err = r.dynamicOperationMeasuresTx(ctx, tx, customer, request, itemID, frozen, &item, &m); err != nil {
		return m, nil, 0, err
	}
	item.FactoryMaterialNet = map[int64]app.ProcessingMaterialMeasure{}
	for _, id := range m.SourceWorkOrderIDs {
		var actual app.ProcessingBillingMetrics
		if err = r.loadFactoryMaterialNetTx(ctx, tx, customer, id, rules, &actual); err != nil {
			return m, nil, 0, err
		}
		for k, v := range actual.FactoryMaterialNet {
			n := item.FactoryMaterialNet[k]
			item.FactoryMaterialNet[k] = app.ProcessingMaterialMeasure{Grams: n.Grams + v.Grams, Units: n.Units + v.Units}
		}
	}
	if slices.ContainsFunc(rules, func(rule app.OutsourceTemplateRule) bool {
		return rule.Basis == app.BillingBasisFactoryMaterialActualCost
	}) {
		for _, id := range m.SourceWorkOrderIDs {
			if err = r.validateFactoryMaterialActualCostTx(ctx, tx, id); err != nil {
				return m, nil, 0, err
			}
			var runningID int64
			if err = tx.QueryRow(ctx, "SELECT running_item_id FROM "+r.schema+".work_orders WHERE id=$1", id).Scan(&runningID); err != nil {
				return m, nil, 0, err
			}
			cost, e := r.factoryMaterialActualCostTx(ctx, tx, id, runningID)
			if e != nil {
				return m, nil, 0, e
			}
			m.FactoryMaterialActualCost += cost
		}
	}
	charge, err := app.SettleDynamicProcessingItem(locked, rules, item, m)
	if err != nil {
		return m, nil, 0, err
	}
	if len(charge.Lines) == 0 {
		return m, nil, 0, fmt.Errorf("工单 %s 没有可核对的加工费，请检查工序和实绩", m.WorkOrderNo)
	}
	return m, charge.Lines, charge.TotalAmount, nil
}

func (r Repository) dynamicReceiptTx(ctx context.Context, tx pgx.Tx, customer, work, itemID int64, item *app.DynamicProcessingItem, m *app.ProcessingBillingMetrics) error {
	var grams, units float64
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(sum(si.qty_g),0)::float8,COALESCE(sum(si.qty_units),0)::float8
 FROM %[1]s.stock_entries se JOIN %[1]s.stock_entry_items si ON si.stock_entry_id=se.id
 WHERE se.work_order_id=$1 AND se.status='submitted' AND NOT se.is_return
 AND (se.purpose='manufacture' OR (to_jsonb(se)->>'entry_type'='finished_receipt' AND to_jsonb(se)->>'source_type' IN ('work_order_complete','operation_completion','operation_correction')))
 AND si.item_type='finished_product' AND si.owner_customer_id=$2 AND si.product_id=$3 AND si.bom_spec_id=$4 AND si.bom_variant_id=$5`, r.schema),
		work, customer, item.ProductID, item.BomSpecID, item.BomVariantID).Scan(&grams, &units)
	if err != nil {
		return err
	}
	if f := inventory.BulkWeightUnitGrams(item.InventoryUnit); f > 0 {
		units = grams / float64(f)
	}
	if units <= 0 {
		return fmt.Errorf("工单 %s 未找到该客户及规格的成品入库数量", m.WorkOrderNo)
	}
	m.ActualUnits, item.Qty = units, units
	m.ActualOutputKG = grams / 1000
	if grams == 0 {
		m.ActualOutputKG = units * item.GramsPerUnit / 1000
	}
	if item.BoxOperationID == 0 {
		return nil
	}
	if item.StockBags > 0 {
		var consumed *float64
		err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT SUM(consumed_units)::float8 FROM %[1]s.customer_processing_material_reservations
  WHERE customer_id=$1 AND request_item_id=$2 AND work_order_id=$3 AND source_owner_type='customer' AND source_customer_id=$1
  AND component_type='finished_product' AND COALESCE(NULLIF(component_product_id,0),material_id)=$4 AND component_bom_spec_id=$5
  AND status IN ('reserved','consumed')`, r.schema), customer, itemID, work, item.BagProductID, item.BagBomSpecID).Scan(&consumed)
		if err != nil {
			return err
		}
		if consumed == nil || *consumed < 0 {
			return fmt.Errorf("工单 %s 缺少该规格的现货袋实耗记录", m.WorkOrderNo)
		}
		item.StockBags = math.Min(*consumed, item.Qty*item.BagsPerBox)
	}
	m.StockBags, m.NewBags = item.StockBags, item.Qty*item.BagsPerBox-item.StockBags
	return nil
}

func (r Repository) dynamicOperationMeasuresTx(ctx context.Context, tx pgx.Tx, customer, request, itemID int64, frozen app.ProcessingQuoteItem, item *app.DynamicProcessingItem, m *app.ProcessingBillingMetrics) error {
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT w.id,w.status,j.operation_id,j.actual_input_qty::float8,j.actual_output_qty::float8,
 COALESCE(j.metrics_json->>'input_unit',''),COALESCE(j.metrics_json->>'inventory_unit',''),j.actual_minutes::float8
 FROM %[1]s.work_orders w LEFT JOIN %[1]s.job_cards j ON j.work_order_id=w.id AND j.status='completed'
 WHERE w.customer_id=$1 AND w.sales_spec_snapshot_json->>'processing_recursive_request_id'=$2::bigint::text
 AND (w.id=$3 OR w.sales_spec_snapshot_json->>'processing_consumer_request_item_id'=$4::bigint::text)
 AND w.status NOT IN ('cancelled','stopped') ORDER BY w.id,j.sequence_no,j.id`, r.schema), customer, request, m.WorkOrderID, itemID)
	if err != nil {
		return err
	}
	defer rows.Close()
	actual := make(map[int64]app.ProcessingOperationMeasure)
	kg := func(q float64, u string) float64 {
		if f := inventory.BulkWeightUnitGrams(u); f > 0 {
			return q * float64(f) / 1000
		}
		return q * processingGramsPerCount(frozen, u) / 1000
	}
	for rows.Next() {
		var wo int64
		var op *int64
		var status, inUnit, outUnit string
		var in, out, min *float64
		if err = rows.Scan(&wo, &status, &op, &in, &out, &inUnit, &outUnit, &min); err != nil {
			return err
		}
		if status != "completed" || op == nil || out == nil || in == nil || min == nil {
			return fmt.Errorf("加工申请尚有未完成的工序或缺少实绩，请核对工单 %d", wo)
		}
		if !slices.Contains(m.SourceWorkOrderIDs, wo) {
			m.SourceWorkOrderIDs = append(m.SourceWorkOrderIDs, wo)
		}
		expected, ok := item.Operations[*op]
		if !ok {
			continue
		}
		v := actual[*op]
		if v.OutputUnit != "" && v.OutputUnit != outUnit {
			return fmt.Errorf("同一工序实际产出单位不一致")
		}
		v.ProductID, v.BomSpecID = expected.ProductID, expected.BomSpecID
		v.InputKG += kg(*in, inUnit)
		v.OutputKG += kg(*out, outUnit)
		v.OutputQty += *out
		v.OutputUnit = outUnit
		v.Minutes += *min
		m.ActualMinutes += *min
		if wo == m.WorkOrderID {
			m.ActualInputKG += kg(*in, inUnit)
			if outUnit == item.InventoryUnit {
				v.OutputQty = item.Qty
				v.OutputKG = m.ActualOutputKG
			}
		}
		actual[*op] = v
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for id := range item.Operations {
		if _, ok := actual[id]; !ok {
			return fmt.Errorf("工单 %s 缺少锁定工序 %d 的完工实绩", m.WorkOrderNo, id)
		}
	}
	if m.NewBags > 0 && actual[item.BagOperationID].OutputQty < m.NewBags {
		return fmt.Errorf("工单 %s 的新制挂耳实绩不足，请核对装盒领用", m.WorkOrderNo)
	}
	item.Operations = actual
	return nil
}
