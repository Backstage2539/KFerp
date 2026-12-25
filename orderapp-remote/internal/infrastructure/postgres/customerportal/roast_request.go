package customerportal

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"math"
	app "orderapp/internal/application/customerportal"
	sales "orderapp/internal/application/sales"
	prod "orderapp/internal/infrastructure/postgres/production"
)

// Temporary node references are 1-based item numbers until INSERT returns
// actual item IDs. All allocations, including packaging, share one roast.
func (w *roastWork) build() []app.ProcessingRequestItemCommand {
	items := []app.ProcessingRequestItemCommand{}
	addMaterial := func(m roastMaterial, g float64, i int64, fill bool) {
		w.Plan.Nodes = append(w.Plan.Nodes, prod.RoastBatchNode{RequestItemID: i, OutputType: "material", OutputID: m.ID, BomVersionID: m.VersionID, Unit: m.Unit, Qty: g / portalProcessingWeightUnitGrams(m.Unit), Fill: fill})
	}
	grinds := map[int64]int{}
	add := func(id, qty int64, fill bool) {
		p := w.Products[id]
		i := int64(len(items) + 1)
		if p.Grind.ID > 0 {
			if idx, ok := grinds[p.Grind.ID]; ok {
				prev := &w.Plan.Nodes[idx]
				prev.Qty += float64(app.RoastCost(qty, p.DirectG)) / portalProcessingWeightUnitGrams(p.Grind.Unit)
				prev.Fill = prev.Fill || fill
			} else {
				grinds[p.Grind.ID] = len(w.Plan.Nodes)
				addMaterial(p.Grind, float64(app.RoastCost(qty, p.DirectG)), i, fill)
			}
		}
		v := p.Identity
		items = append(items, app.ProcessingRequestItemCommand{ProductID: v.ProductID, BomSpecID: v.BomSpecID, BomVariantID: v.BomVariantID, Qty: float64(qty)})
		w.Ordered = append(w.Ordered, p)
		w.Plan.Nodes = append(w.Plan.Nodes, prod.RoastBatchNode{RequestItemID: i, OutputType: "product", OutputID: v.ProductID, BomVersionID: v.BomVersionID, BomSpecID: v.BomSpecID, BomVariantID: v.BomVariantID, Unit: v.InventoryUnit, Qty: float64(qty), Fill: fill, Minimums: p.Minimums})
	}
	addMaterial(w.Raw, float64(w.Batch.OutputG), 1, false)
	for _, l := range w.Batch.Lines {
		if l.Qty == 0 {
			continue
		}
		add(l.TypeID, l.Qty, l.Fill)
		if l.BoxQty > 0 {
			add(l.BoxTypeID, l.BoxQty, true)
		}
	}
	return items
}
func (w *roastWork) operations(i int, ops []sales.OrderOperationOption) []sales.OrderOperationOption {
	result := []sales.OrderOperationOption{}
	for _, op := range ops {
		for _, n := range w.Plan.Nodes {
			if n.RequestItemID == int64(i)+1 && op.OutputType == n.OutputType && op.OutputID == n.OutputID && op.BomSpecID == n.BomSpecID {
				result = append(result, op)
				break
			}
		}
	}
	sortProcessingOperations(result)
	return result
}

// Reserve only the physical inputs. The in-process beans, powder and bagged
// components are supplied by this order, never by older warehouse stock.
func (w *roastWork) externalNeeds(i int, row *prod.CustomerProcessingResolvedItem) error {
	p := w.Ordered[i]
	for j, n := range w.Plan.Nodes {
		if n.OutputType == "product" && n.RequestItemID == int64(i)+1 {
			w.Plan.Nodes[j].MaterialSnapshot = json.RawMessage(row.MaterialSnapshot)
		}
	}
	var snapshot []portalProcessingMaterialSnapshotRow
	if err := json.Unmarshal([]byte(row.MaterialSnapshot), &snapshot); err != nil {
		return err
	}
	dst := snapshot[:0]
	external := row.Materials[:0]
	target := w.Raw.ID
	if p.Grind.ID != 0 {
		target = p.Grind.ID
	}
	for _, n := range row.Materials {
		if n.ComponentType == "finished_product" {
			src := w.Products[p.Edge.ParentID].Identity
			if n.MaterialID != src.ProductID || n.ComponentBOMSpecID != src.BomSpecID || n.ComponentBOMVariantID != src.BomVariantID || n.RequiredUnits != int64(row.Qty)*p.Edge.Bags {
				return app.ErrWorkOrderTypeUnavailable
			}
			continue
		}
		if n.MaterialID == target {
			continue
		}
		external = append(external, n)
	}
	for _, l := range snapshot {
		if l.ComponentType != "finished_product" && l.MaterialID != target {
			dst = append(dst, l)
		}
	}
	if i == 0 {
		// Largest cumulative remainder goes to the next component. Never round
		// every blend input up independently and reserve more than one batch.
		allocated := int64(0)
		cumulative := 0.0
		for j, l := range w.Raw.Inputs {
			g, _, err := processingMaterialRates(l)
			if err != nil {
				return err
			}
			cumulative += g / (w.Raw.Rate * portalProcessingWeightUnitGrams(w.Raw.Unit))
			next := int64(math.Round(cumulative * float64(w.Batch.InputG)))
			if j == len(w.Raw.Inputs)-1 {
				next = w.Batch.InputG
			}
			amount := next - allocated
			allocated = next
			if amount <= 0 {
				return app.ProcessingQuantityError("烘焙量过小，无法按配方配料")
			}
			external = append(external, prod.CustomerProcessingNeed{MaterialID: l.MaterialID, MaterialName: l.MaterialName, Unit: l.Unit, RequiredG: amount, GramsPerOutput: float64(amount) / row.Qty, ComponentType: "material"})
			l.BatchInputG = amount
			dst = append(dst, l)
		}
		row.InputG = w.Batch.InputG
	}
	row.Materials = external
	raw, err := json.Marshal(dst)
	row.MaterialSnapshot = string(raw)
	return err
}
func (w *roastWork) revision(p preparedProcessingRequest) (string, error) {
	ids := []int64{}
	for _, o := range w.Ordered {
		ids = append(ids, o.Edge.Config.VersionID)
	}
	data, err := json.Marshal([]any{w.Batch, w.Plan, w.Raw, ids, p.Preview.Items, p.Preview.PricingQuote, p.Warehouse})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}
func (r Repository) saveRoastTx(ctx context.Context, tx pgx.Tx, w *roastWork, request int64, ids []int64, warehouse string) error {
	w.Plan.RequestID = request
	for i, n := range w.Plan.Nodes {
		w.Plan.Nodes[i].RequestItemID = ids[n.RequestItemID-1]
	}
	for i, p := range w.Ordered {
		if p.Edge.Kind != "carton" {
			continue
		}
		prev := w.Ordered[i-1].Identity
		var qty int64
		for _, l := range w.Batch.Lines {
			if l.BoxTypeID == p.Option.TypeID {
				qty = l.BoxQty * p.Edge.Bags
			}
		}
		_, err := tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.customer_processing_supply_reservations(customer_id,supplier_request_item_id,consumer_request_item_id,component_type,component_id,component_bom_spec_id,supplier_product_id,supplier_bom_spec_id,supplier_unit_factor,required_g,required_units,source_received_qty,source_warehouse,supplier_bom_variant_id,supplier_material_id)
  VALUES($1,$2,$3,'finished_product',$4,$5,$4,$5,1,0,$6,0,$7,$8,0)`, r.schema), w.Plan.CustomerID, ids[i-1], ids[i], prev.ProductID, prev.BomSpecID, qty, warehouse, prev.BomVariantID)
		if err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s.processing_job_requests SET roast_batch=$2,roast_plan=$3 WHERE id=$1", r.schema), request, w.Batch, w.Plan)
	return err
}

func (w *roastWork) pricing(i int, m *sales.ProcessingBillingMetrics, item app.ProcessingRequestItem) {
	p := w.Ordered[i]
	m.BagsPerBox = float64(p.Edge.Bags)
	m.GramsPerUnit = float64(p.Option.WeightG)
	if p.Edge.Bags > 0 {
		m.GramsPerUnit *= m.BagsPerBox
	}
	m.ActualInputKG = 0
	if i == 0 {
		m.ActualInputKG = float64(w.Batch.InputG) / 1000
	}
	for _, op := range item.Operations {
		measure := sales.ProcessingOperationMeasure{InputKG: item.Qty * p.DirectG / 1000, OutputKG: item.Qty * m.GramsPerUnit / 1000, OutputQty: item.Qty, OutputUnit: item.InventoryUnit}
		if op.OutputType == "material" {
			measure.OutputUnit = "kg"
			if op.OutputID == w.Raw.ID {
				measure.InputKG = m.ActualInputKG
				measure.OutputKG = float64(w.Batch.OutputG) / 1000
			} else {
				for _, n := range w.Plan.Nodes {
					if n.OutputType == "material" && n.OutputID == op.OutputID {
						measure.OutputKG = n.Qty * portalProcessingWeightUnitGrams(n.Unit) / 1000
						measure.InputKG = measure.OutputKG * p.Grind.Rate
					}
				}
			}
			measure.OutputQty = measure.OutputKG
		} else if p.Edge.Bags > 0 {
			measure.InputKG = measure.OutputKG
		}
		m.Operations[op.OperationID] = measure
	}
	for _, l := range w.Batch.Lines {
		if l.TypeID == p.Option.TypeID && l.BoxQty > 0 {
			m.ActualUnits = float64(l.LooseQty)
		}
	}
	m.ActualOutputKG = m.ActualUnits * m.GramsPerUnit / 1000
}
