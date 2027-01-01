package customerfulfillment

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/customerfulfillment"
	"orderapp/internal/domain/inventory"
	salespg "orderapp/internal/infrastructure/postgres/sales"
)

// Resolve only visible groups. A parent PJ may contain several batches, and
// one batch may have both review and priced rows. Never infer a relationship
// from a product name, a shared parent number, or adjacent work order IDs.
func (r *Repository) attachProcessingOutputs(ctx context.Context, tx pgx.Tx, customerID int64, rows []app.BillingCharge, work []salespg.UnbilledProcessingItem) error {
	byWork := make(map[int64]*app.BillingCharge)
	for i := range rows {
		if rows[i].ChargeType != processingWorkCharge {
			continue
		}
		for _, line := range rows[i].ProcessingItems {
			byWork[line.SourceID] = &rows[i]
		}
	}
	if len(byWork) == 0 {
		return nil
	}
	// Choose the charged sibling before looking at the page. If every
	// sibling still needs review, the output belongs on that review row.
	anchor := make(map[int64]int64)
	flowAnchor := make(map[int64]int64)
	for _, item := range work {
		if len(item.Lines) > 0 && item.FlowWorkOrderID != 0 {
			flowAnchor[item.FlowWorkOrderID] = item.WorkOrderID
		}
		if len(item.Lines) > 0 || (item.NeedsReview && anchor[item.RequestID] == 0) {
			anchor[item.RequestID] = item.WorkOrderID
		}
	}
	var ids, demands []int64
	outputs := make(map[int64]salespg.UnbilledProcessingItem)
	for _, item := range work {
		free := !item.NeedsReview && len(item.Lines) == 0
		// Also carry an unpriced upstream operation in an identified flow.
		// It has no finished-product demand and is never a billing source.
		if item.OutputDemandID == 0 && !(free && item.FlowWorkOrderID != 0) {
			continue
		}
		if free {
			id := anchor[item.RequestID]
			if item.FlowWorkOrderID != 0 {
				id = flowAnchor[item.FlowWorkOrderID]
			}
			byWork[item.WorkOrderID] = byWork[id]
		}
		if byWork[item.WorkOrderID] == nil {
			continue
		}
		ids = append(ids, item.WorkOrderID)
		demands = append(demands, item.OutputDemandID)
		outputs[item.WorkOrderID] = item
	}
	if len(ids) == 0 {
		return nil
	}

	// A submitted receipt is authoritative. For older work without a receipt
	// use only the last completed operation, summing parallel cards in one unit.
	records, err := tx.Query(ctx, fmt.Sprintf(`SELECT w.id,
  COALESCE(NULLIF(d.spec_name,''),NULLIF(w.sales_spec_snapshot_json->>'spec_label',''),CASE WHEN w.spec_g>0 THEN w.spec_g::text||'g' END,''),
  COALESCE(NULLIF(d.inventory_unit,''),NULLIF(to_jsonb(w)->>'inventory_unit',''),cards.unit,''),
  receipt.recorded, COALESCE(receipt.units,0)::float8, COALESCE(receipt.grams,0)::float8,
  COALESCE(cards.operation,''),COALESCE(cards.qty,0)::float8,COALESCE(cards.unit,'')
 FROM unnest($2::bigint[],$3::bigint[]) AS picked(work_id,demand_id)
 JOIN %[1]s.work_orders w ON w.id=picked.work_id AND COALESCE(w.customer_id,0) IN (0,$1)
 LEFT JOIN %[1]s.customer_processing_production_demands d ON d.id=picked.demand_id AND d.customer_id=$1
  AND (COALESCE(d.product_id,0)=0 OR d.product_id=w.product_id)
  AND (COALESCE(d.bom_spec_id,0)=0 OR d.bom_spec_id=w.bom_spec_id)
  AND (COALESCE(d.bom_variant_id,0)=0 OR d.bom_variant_id=w.bom_variant_id)
 LEFT JOIN LATERAL (
  SELECT count(*)>0 recorded, SUM(si.qty_units) units,SUM(si.qty_g) grams
  FROM %[1]s.stock_entries se JOIN %[1]s.stock_entry_items si ON si.stock_entry_id=se.id
  WHERE se.work_order_id=w.id AND se.status='submitted' AND NOT se.is_return
  AND (se.purpose='manufacture' OR (to_jsonb(se)->>'entry_type'='finished_receipt' AND to_jsonb(se)->>'source_type' IN ('work_order_complete','operation_completion','operation_correction')))
  AND si.item_type='finished_product' AND si.owner_customer_id=$1 AND si.product_id=w.product_id
  AND si.bom_spec_id=w.bom_spec_id AND si.bom_variant_id=w.bom_variant_id
  AND (w.bom_spec_id>0 OR COALESCE(w.spec_g,0)=0 OR (to_jsonb(si)->>'spec_g')::bigint=w.spec_g)
 ) receipt ON true
 LEFT JOIN LATERAL (
  SELECT max(to_jsonb(j)->>'operation') operation,sum(j.actual_output_qty) qty,
   CASE WHEN count(DISTINCT coalesce(j.metrics_json->>'inventory_unit',''))=1 THEN max(j.metrics_json->>'inventory_unit') END AS unit
  FROM %[1]s.job_cards j WHERE j.work_order_id=w.id AND j.status='completed'
  GROUP BY j.sequence_no ORDER BY j.sequence_no DESC NULLS LAST LIMIT 1
 ) cards ON true
 WHERE picked.demand_id=0 OR d.id IS NOT NULL
 ORDER BY w.id`, r.schema), customerID, ids, demands)
	if err != nil {
		return err
	}
	defer records.Close()
	for records.Next() {
		var id int64
		var spec, unit, operation, cardUnit string
		var recorded bool
		var units, grams, qty float64
		if err := records.Scan(&id, &spec, &unit, &recorded, &units, &grams, &operation, &qty, &cardUnit); err != nil {
			return err
		}
		item := outputs[id]
		o := app.BillingProcessingOutput{
			WorkOrderID: id, WorkOrderNo: item.WorkOrderNo, BatchNo: item.BatchNo,
			ProductName: item.ProductName, SpecName: spec, Unit: unit, OperationName: operation,
			Uncharged: !item.NeedsReview && len(item.Lines) == 0,
		}
		if item.FlowWorkOrderID != 0 {
			o.FlowWorkOrderID, o.VersionID, o.VersionNo = item.FlowWorkOrderID, item.VersionID, item.VersionNo
		}
		switch {
		case recorded:
			if f := inventory.BulkWeightUnitGrams(unit); f > 0 {
				units = grams / float64(f)
			}
			o.Quantity = &units
		case qty > 0 && cardUnit != "" && cardUnit == unit:
			o.Quantity = &qty
		case item.ProductQuantity > 0:
			o.Quantity, o.Unit = &item.ProductQuantity, item.ProductUnit
		}
		group := byWork[id]
		group.ProcessingOutputs = append(group.ProcessingOutputs, o)
	}
	return records.Err()
}
