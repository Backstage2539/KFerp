package sales

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	production "orderapp/internal/application/production"
	app "orderapp/internal/application/sales"
	"slices"
)

// The final order and its intermediate operations each freeze their own link
// to the original request item. A historic demand has only one work pointer.
const processingWorkRequestItem = `COALESCE(NULLIF(NULLIF(to_jsonb(wo)->'sales_spec_snapshot_json'->>'processing_request_item_id',''),'0'),
 NULLIF(NULLIF(to_jsonb(wo)->'sales_spec_snapshot_json'->>'processing_consumer_request_item_id',''),'0'))`

const processingWorkDemandJoin = `(CASE WHEN ` + processingWorkRequestItem + ` IS NOT NULL THEN
 ` + processingWorkRequestItem + `=to_jsonb(d)->>'request_item_id' AND (to_jsonb(wo)->>'customer_id')::bigint=d.customer_id
 ELSE wo.id=d.linked_work_order_id AND COALESCE((to_jsonb(wo)->>'customer_id')::bigint,0) IN(0,d.customer_id) END)`

// Candidates and all repricing/confirmation paths accept unlinked historic
// work, but a linked request and its parent must both still be billable.
const processingRequestJoins = ` LEFT JOIN %[1]s.processing_job_requests p ON p.id=(to_jsonb(d)->>'request_id')::bigint AND p.customer_id=d.customer_id
 LEFT JOIN %[1]s.processing_job_requests parent ON parent.id=(to_jsonb(p)->>'dynamic_parent_id')::bigint AND parent.customer_id=d.customer_id`

const processingRequestEligible = `(COALESCE((to_jsonb(d)->>'request_id')::bigint,0)=0 OR p.id IS NOT NULL)
    AND (COALESCE((to_jsonb(p)->>'dynamic_parent_id')::bigint,0)=0 OR parent.id IS NOT NULL)
    AND COALESCE(to_jsonb(p)->>'status','')<>'cancelled' AND COALESCE(to_jsonb(parent)->>'status','')<>'cancelled'
    AND COALESCE((to_jsonb(p)->>'replaced_by_request_id')::bigint,0)=0
    AND COALESCE((to_jsonb(parent)->>'replaced_by_request_id')::bigint,0)=0`

func (r Repository) ListProcessingOperationOptions(ctx context.Context) ([]app.ProcessingOperationOption, error) {
	rows, err := r.pool.Query(ctx, fmt.Sprintf("SELECT id,name FROM %s.manufacturing_operations WHERE status='active' ORDER BY name,id", r.schema))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[app.ProcessingOperationOption])
}

// Old unpriced requests continue through the finance template chooser. A billing
// run has one version, so requests locked to different versions require separate runs.
func (r Repository) frozenProcessingBillingVersionTx(ctx context.Context, tx pgx.Tx, customerID int64, ids []int64) (int64, error) {
	if !relationExistsTx(ctx, tx, r.schema+".processing_job_requests") {
		return 0, nil
	}
	var low, high int64
	var eligible bool
	// Match the unbilled list even when a request was cancelled or superseded
	// between preview and confirmation. A missing link is valid only for old
	// demands which never referenced a request.
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(min(version),0),COALESCE(max(version),0),COALESCE(bool_and(valid),true)
 FROM (
 SELECT COALESCE((to_jsonb(p)->'pricing_quote'->>'template_version_id')::bigint,0) AS version,
        `+processingRequestEligible+` AS valid
 FROM %[1]s.customer_processing_production_demands d
 JOIN %[1]s.work_orders wo ON `+processingWorkDemandJoin+`
`+processingRequestJoins+`
 WHERE d.customer_id=$1 AND wo.id=ANY($2)
 ) requests`, r.schema), customerID, ids).Scan(&low, &high, &eligible)
	if err != nil {
		return 0, err
	}
	if !eligible {
		return 0, fmt.Errorf("加工申请或母单已取消、被替换或归属不符，请刷新费用列表")
	}
	if relationExistsTx(ctx, tx, r.schema+".order_purchase_processing_jobs") {
		var minPurchase, maxPurchase int64
		err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT coalesce(min((a.quote->>'template_version_id')::bigint),0),coalesce(max((a.quote->>'template_version_id')::bigint),0)
 FROM %[1]s.order_purchase_processing a JOIN %[1]s.order_purchase_processing_jobs j USING(source_item_id) WHERE a.customer_id=$1 AND j.work_order_id=ANY($2)`, r.schema), customerID, ids).Scan(&minPurchase, &maxPurchase)
		if err != nil {
			return 0, err
		}
		if minPurchase > 0 {
			if low == 0 && high == 0 {
				low = minPurchase
			} else if minPurchase < low {
				low = minPurchase
			}
			if maxPurchase > high {
				high = maxPurchase
			}
		}
	}
	if low != high {
		return 0, fmt.Errorf("所选工单的锁定价目版本不同，请按版本分别出账")
	}
	return high, nil
}
func (r Repository) addProcessingServiceMetricsTx(ctx context.Context, tx pgx.Tx, customerID, workOrderID int64, rules []app.OutsourceTemplateRule, m *app.ProcessingBillingMetrics) error {
	var priceItem app.ProcessingQuoteItem
	var haveQuote bool
	if relationExistsTx(ctx, tx, r.schema+".processing_job_request_items") {
		rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT to_jsonb(p)->'pricing_quote',i.line_no FROM %[1]s.customer_processing_production_demands d JOIN %[1]s.work_orders wo ON `+processingWorkDemandJoin+` JOIN %[1]s.processing_job_requests p ON p.id=d.request_id AND p.customer_id=d.customer_id JOIN %[1]s.processing_job_request_items i ON i.id=d.request_item_id AND i.request_id=p.id WHERE d.customer_id=$1 AND wo.id=$2`, r.schema), customerID, workOrderID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var quote *app.ProcessingQuote
			var no int
			if err := rows.Scan(&quote, &no); err != nil {
				rows.Close()
				return err
			}
			if quote == nil {
				continue
			}
			for _, it := range quote.Items {
				if it.LineNo != no {
					continue
				}
				if haveQuote && (priceItem.BagsPerBox != it.BagsPerBox || priceItem.GramsPerUnit != it.GramsPerUnit || priceItem.InventoryUnit != it.InventoryUnit || !slices.Equal(priceItem.OperationIDs, it.OperationIDs)) {
					rows.Close()
					return fmt.Errorf("合并工单的原始计价单位或工序不同")
				}
				if quote.DynamicProcessing {
					rows.Close()
					return fmt.Errorf("动态加工申请缺少递归工单关联，请核对加工申请")
				}
				if app.DynamicProcessingEnabled(rules) {
					for _, line := range quote.Lines {
						if line.LineNo == no {
							m.LockedLines = append(m.LockedLines, line)
						}
					}
				}
				priceItem = it
				haveQuote = true
			}
		}
		if err = rows.Err(); err != nil {
			return err
		}
		rows.Close()
	}
	required := map[int64]bool{}
	for _, rule := range rules {
		if rule.OperationID > 0 && (!haveQuote || slices.Contains(priceItem.OperationIDs, rule.OperationID)) {
			required[rule.OperationID] = true
		}
	}
	if !haveQuote && len(required) == 0 {
		return nil
	}
	m.BagsPerBox = priceItem.BagsPerBox
	m.InventoryUnit = priceItem.InventoryUnit
	m.GramsPerUnit = priceItem.GramsPerUnit
	m.Operations = map[int64]app.ProcessingOperationMeasure{}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT j.sequence_no,j.operation_id,j.actual_input_qty::float8,j.actual_output_qty::float8, COALESCE(j.metrics_json->>'input_unit',''),COALESCE(j.metrics_json->>'inventory_unit',''),j.actual_minutes::float8
 FROM %s.job_cards j WHERE j.work_order_id=$1 AND j.status='completed' ORDER BY j.sequence_no,j.id`, r.schema), workOrderID)
	if err != nil {
		return err
	}
	defer rows.Close()
	firstSeq, lastSeq := -1, -1
	var firstInputKG, lastOutputKG, lastUnits float64
	var firstKnown, lastKnown, lastUnitsKnown bool
	for rows.Next() {
		var seq int
		var id int64
		var input, output, minutes float64
		var inputUnit, outputUnit string
		if err := rows.Scan(&seq, &id, &input, &output, &inputUnit, &outputUnit, &minutes); err != nil {
			return err
		}
		kg := func(q float64, u string) float64 {
			if f := production.OperationUnitFactor(u); f > 0 {
				return q * f / 1000
			}
			return processingGramsPerCount(priceItem, u) * q / 1000
		}
		measure := m.Operations[id]
		if measure.OutputUnit != "" && measure.OutputUnit != outputUnit && required[id] {
			return fmt.Errorf("同一工序使用了不同的产出单位，请核对实际记录")
		}
		measure.InputKG += kg(input, inputUnit)
		measure.OutputKG += kg(output, outputUnit)
		measure.OutputQty += output
		measure.OutputUnit = outputUnit
		measure.Minutes += minutes
		if !haveQuote || slices.Contains(priceItem.OperationIDs, id) {
			m.Operations[id] = measure
		}
		if firstSeq < 0 {
			firstSeq = seq
			firstKnown = true
		}
		if seq == firstSeq {
			firstKnown = firstKnown && (production.OperationUnitFactor(inputUnit) > 0 || processingGramsPerCount(priceItem, inputUnit) > 0)
			firstInputKG += kg(input, inputUnit)
		}
		if seq != lastSeq {
			lastSeq = seq
			lastOutputKG = 0
			lastUnits = 0
			lastKnown = true
			lastUnitsKnown = true
		}
		lastOutputKG += kg(output, outputUnit)
		lastKnown = lastKnown && (production.OperationUnitFactor(outputUnit) > 0 || processingGramsPerCount(priceItem, outputUnit) > 0)
		lastUnits += output
		lastUnitsKnown = lastUnitsKnown && outputUnit != "" && outputUnit == m.InventoryUnit
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if haveQuote && firstKnown {
		m.ActualInputKG = firstInputKG
	}
	if haveQuote && lastKnown {
		m.ActualOutputKG = lastOutputKG
	}
	if haveQuote && lastUnitsKnown {
		m.ActualUnits = lastUnits
	}
	for _, rule := range rules {
		if !required[rule.OperationID] {
			continue
		}
		op, ok := m.Operations[rule.OperationID]
		if !ok {
			continue
		}
		if rule.Basis == app.BillingBasisActualInputKG && op.InputKG <= 0 || rule.Basis == app.BillingBasisActualOutputKG && op.OutputKG <= 0 || rule.Basis == app.BillingBasisActualUnits && op.OutputUnit == "" {
			return fmt.Errorf("%s缺少可核对的工序实绩或单位，请核对工单", rule.Name)
		}
	}
	return nil
}
func processingGramsPerCount(it app.ProcessingQuoteItem, unit string) float64 {
	if unit == "" {
		return 0
	}
	if unit == it.InventoryUnit {
		return it.GramsPerUnit
	}
	if it.BagsPerBox > 0 {
		if unit == "袋" && it.InventoryUnit == "盒" {
			return it.GramsPerUnit / it.BagsPerBox
		}
		if unit == "盒" && it.InventoryUnit == "袋" {
			return it.GramsPerUnit * it.BagsPerBox
		}
	}
	return 0
}

// A legacy job without a completion log can only be measured from its first
// completed operation. Later cards reuse that input. Do not guess a unit or
// use a partial sum when any of the cards for that operation is ambiguous.
func (r Repository) completedProcessingInputKGTx(ctx context.Context, tx pgx.Tx, workOrderID int64) (float64, error) {
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT j.actual_input_qty::float8,COALESCE(to_jsonb(j)->'metrics_json'->>'input_unit','')
		FROM %s.job_cards j WHERE j.work_order_id=$1 AND to_jsonb(j)->>'status'='completed'
		ORDER BY (to_jsonb(j)->>'sequence_no')::int FETCH FIRST 1 ROW WITH TIES`, r.schema), workOrderID)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var kg float64
	valid := true
	for rows.Next() {
		var qty float64
		var unit string
		if err := rows.Scan(&qty, &unit); err != nil {
			return 0, err
		}
		factor := production.OperationUnitFactor(unit)
		if qty <= 0 || factor <= 0 {
			valid = false
		}
		kg += qty * factor / 1000
	}
	if !valid {
		return 0, rows.Err()
	}
	return kg, rows.Err()
}
