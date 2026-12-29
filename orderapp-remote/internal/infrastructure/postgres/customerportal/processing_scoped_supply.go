package customerportal

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/customerportal"
	"orderapp/internal/infrastructure/postgres/customerstock"
	production "orderapp/internal/infrastructure/postgres/production"
)

// Available batches and outstanding commitments use the same owner and warehouse keys.
// Customers' beans can only be supplemented by another batch owned by that customer.
func (r Repository) processingScopedSupplyTx(ctx context.Context, tx pgx.Tx, customerID, id int64, kind string, specID, specG int64, lock bool, exactVariant ...int64) ([]processingAvailabilitySource, app.ProcessingMaterialPreview, error) {
	return r.processingOwnerScopedSupplyTx(ctx, tx, customerID, id, kind, specID, specG, lock, "", exactVariant...)
}

func (r Repository) processingOwnerScopedSupplyTx(ctx context.Context, tx pgx.Tx, customerID, id int64, kind string, specID, specG int64, lock bool, owner string, exactVariant ...int64) ([]processingAvailabilitySource, app.ProcessingMaterialPreview, error) {
	return r.processingOwnerSupplyWithRefsTx(ctx, tx, customerID, id, kind, specID, specG, lock, owner, nil, exactVariant...)
}

func (r Repository) processingOwnerSupplyWithRefsTx(ctx context.Context, tx pgx.Tx, customerID, id int64, kind string, specID, specG int64, lock bool, owner string, refs *processingReservationRefs, exactVariant ...int64) ([]processingAvailabilitySource, app.ProcessingMaterialPreview, error) {
	var summary app.ProcessingMaterialPreview
	if lock {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1)),pg_advisory_xact_lock(hashtextextended($2,0))`, fmt.Sprintf("mini-direct-ship:%d", customerID), fmt.Sprintf("customer-processing:%s:%d:%d", kind, id, specG)); err != nil {
			return nil, summary, err
		}
	}
	query := `SELECT loc.warehouse, w.kind,b.owner_customer_id,w.is_virtual AND w.customer_id=$1,SUM(loc.qty_g)::bigint,SUM(loc.qty_units)::bigint
 FROM %[1]s.material_batches b JOIN %[1]s.material_batch_locations loc ON loc.material_batch_id=b.id
 JOIN %[1]s.materials m ON m.id=b.material_id JOIN %[1]s.warehouses w ON w.code=loc.warehouse
 WHERE b.material_id=$2 AND b.status='active' AND COALESCE(b.quality_status,'unchecked') NOT IN ('hold','reject')
 AND w.active AND w.customer_id IN(0,$1)
 AND CASE $3::text WHEN 'factory' THEN b.owner_customer_id=0 AND w.customer_id=0
 WHEN 'customer' THEN b.owner_customer_id=$1
 ELSE b.owner_customer_id=$1 OR (b.owner_customer_id=0 AND lower(m.kind) IN ('pack','packaging','packaging_material','package','包材','包装材料')) END
 GROUP BY loc.warehouse,w.kind,b.owner_customer_id,w.is_virtual,w.customer_id`
	if kind == "finished_product" {
		query = `SELECT coalesce(last_move.warehouse,'finished_goods') AS warehouse,w.kind,b.owner_customer_id,w.is_virtual AND w.customer_id=$1,SUM(b.remaining_g)::bigint,SUM(b.remaining_units)::bigint
  FROM %[1]s.stock_batches b LEFT JOIN LATERAL (SELECT warehouse FROM %[1]s.stock_ledger_entries l WHERE l.item_type=b.item_type AND l.item_id=b.item_id AND l.bom_spec_id=b.bom_spec_id AND l.source_batch_code=b.batch_code AND l.owner_customer_id=b.owner_customer_id ORDER BY l.id DESC LIMIT 1) last_move ON true
  JOIN %[1]s.warehouses w ON w.code=coalesce(last_move.warehouse,'finished_goods') AND w.active AND w.customer_id IN (0,$1)
  WHERE b.owner_customer_id=$1 AND b.item_type='finished_product' AND b.item_id=$2 AND b.bom_spec_id=$3 AND b.spec_g=$4 AND ($5::bigint IS NULL OR b.bom_variant_id=$5)
  AND (b.remaining_g>0 OR b.remaining_units>0) AND COALESCE(b.quality_status,'unchecked') NOT IN ('hold','reject')
  GROUP BY last_move.warehouse,w.kind,b.owner_customer_id,w.is_virtual,w.customer_id`
	}
	args := []any{customerID, id}
	if kind == "finished_product" {
		var variant any
		if len(exactVariant) > 0 {
			variant = exactVariant[0]
		}
		args = append(args, specID, specG, variant)
	} else {
		args = append(args, owner)
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(query+` ORDER BY 3 DESC,1`, r.schema), args...)
	if err != nil {
		return nil, summary, err
	}
	var sources []processingAvailabilitySource
	for rows.Next() {
		var source processingAvailabilitySource
		if err := rows.Scan(&source.WarehouseCode, &source.WarehouseKind, &source.SourceCustomerID, &source.BoundWarehouse, &source.AvailableG, &source.AvailableUnits); err != nil {
			rows.Close()
			return nil, summary, err
		}
		source.OwnerType = "customer"
		if source.SourceCustomerID == 0 {
			source.OwnerType = "factory"
		}
		sources = append(sources, source)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, summary, err
	}
	for i := range sources {
		s := &sources[i]
		trace := refs != nil && owner == "customer" && s.SourceCustomerID == customerID && kind == "material"
		var reservedG, reservedN int64
		holds, err := customerstock.ProcessingWarehouseHoldRowsTx(ctx, tx, r.schema, kind, id, specID, s.SourceCustomerID, s.WarehouseCode, 0, 0)
		for _, h := range holds {
			reservedG += h.G
			reservedN += h.Units
			if trace && h.RequestItemID > 0 && (h.G > 0 || h.Units > 0) {
				refs.add(processingComponentKey(kind, id, specG, specID), h.RequestItemID, 0)
			}
		}
		if err != nil {
			return nil, summary, err
		}
		var otherG, otherN int64
		var workIDs []int64
		err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(SUM(GREATEST(0,b.reserved_g-b.consumed_g-b.returned_g)),0)::bigint,COALESCE(SUM(GREATEST(0,b.reserved_units-b.consumed_units-b.returned_units)),0)::bigint,
   array_agg(b.work_order_id) FILTER (WHERE $6 AND b.work_order_id>0 AND (b.reserved_g>b.consumed_g+b.returned_g OR b.reserved_units>b.consumed_units+b.returned_units))
   FROM %[1]s.work_order_material_reservation_batches b WHERE b.component_id=$1 AND b.component_type=CASE WHEN $2='finished_product' THEN 'product' ELSE $2 END AND b.component_bom_spec_id=$3 AND b.owner_customer_id=$4 AND b.warehouse=$5 AND b.status='reserved'`, r.schema), id, kind, specID, s.SourceCustomerID, s.WarehouseCode, trace).Scan(&otherG, &otherN, &workIDs)
		if err != nil {
			return nil, summary, err
		}
		for _, workID := range workIDs {
			refs.add(processingComponentKey(kind, id, specG, specID), 0, workID)
		}
		reservedG += otherG
		reservedN += otherN
		if kind == "finished_product" {
			if err = tx.QueryRow(ctx, `SELECT coalesce(sum(held_g),0)::bigint,coalesce(sum(held_units),0)::bigint FROM (`+customerstock.OpenProcessingBatchHoldsSQL(r.schema)+`)h WHERE product_id=$2 AND bom_spec_id=$3 AND warehouse=$4`, customerID, id, specID, s.WarehouseCode).Scan(&otherG, &otherN); err != nil {
				return nil, summary, err
			}
			reservedG += otherG
			reservedN += otherN
			var hasDeductions bool
			if err = tx.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, r.schema+".order_stock_deductions").Scan(&hasDeductions); err != nil {
				return nil, summary, err
			}
			outstanding := ""
			if hasDeductions {
				outstanding = fmt.Sprintf(` AND NOT EXISTS(SELECT 1 FROM %s.order_stock_deductions d WHERE d.order_id=a.order_id)`, r.schema)
			}
			err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(SUM(GREATEST(0,a.allocated_g)),0)::bigint,COALESCE(SUM(GREATEST(0,a.allocated_units)),0)::bigint FROM %[1]s.order_stock_batch_allocations a JOIN %[1]s.stock_batches b ON b.id=a.batch_id JOIN %[1]s.orders o ON o.id=a.order_id AND NOT o.is_void WHERE b.owner_customer_id=$1 AND a.product_id=$2 AND a.bom_spec_id=$3 AND a.warehouse=$4`, r.schema)+outstanding, customerID, id, specID, s.WarehouseCode).Scan(&otherG, &otherN)
			if err != nil {
				return nil, summary, err
			}
			reservedG += otherG
			reservedN += otherN
		}
		s.AvailableG = nonnegativeInt64(s.AvailableG - reservedG)
		s.AvailableUnits = nonnegativeInt64(s.AvailableUnits - reservedN)
		summary.ReservedG += reservedG
		summary.ReservedUnits += reservedN
		summary.AvailableG += s.AvailableG
		summary.AvailableUnits += s.AvailableUnits
		if s.OwnerType == "customer" {
			summary.CustomerInventoryG += s.AvailableG
			summary.CustomerInventoryUnits += s.AvailableUnits
		} else {
			summary.FactoryInventoryG += s.AvailableG
			summary.FactoryInventoryUnits += s.AvailableUnits
		}
	}
	if len(exactVariant) > 0 || owner == "factory" {
		return sources, summary, nil
	}
	// A published one-input, weight-based manufacturing BOM can supply its intermediate
	// from the exact upstream product. Its frozen ratio includes the intermediate loss.
	virtual, err := r.processingVirtualSourcesTx(ctx, tx, customerID, id, kind, specID)
	if err != nil {
		return nil, summary, err
	}
	for _, s := range virtual {
		summary.VirtualAvailableG += s.AvailableG
		summary.VirtualAvailableUnits += s.AvailableUnits
	}
	summary.AvailableG += summary.VirtualAvailableG
	summary.AvailableUnits += summary.VirtualAvailableUnits
	return append(sources, virtual...), summary, nil
}

type processingIntermediateRecipe struct {
	inputName               string
	product, spec, material int64
	factor                  float64
}

func (r processingIntermediateRecipe) matches(s app.ProcessingStockSource) bool {
	if r.factor <= 0 {
		return false
	}
	if s.InventoryType == "semi_finished" {
		return r.product == 0 && s.ItemID > 0 && r.material == s.ItemID
	}
	return isWorkOrderProductSource(s) && s.ProductID > 0 && r.product == s.ProductID && r.spec == s.BomSpecID
}

func (r Repository) processingIntermediateRecipeTx(ctx context.Context, tx pgx.Tx, customerID, id int64) (processingIntermediateRecipe, error) {
	return r.intermediateRecipeTx(ctx, tx, customerID, id, false)
}

func (r Repository) intermediateRecipeTx(ctx context.Context, tx pgx.Tx, customerID, id int64, customerInput bool) (processingIntermediateRecipe, error) {
	var inputName string
	var supplierID, supplierSpec, materialID int64
	var outputPerInput float64
	var qty, ratio, loss, outputQty float64
	var consume, unit string
	var components int
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT i.component_product_id,i.component_bom_spec_id,i.material_id,i.consume_unit,i.qty_per_unit::float8,i.ratio_pct::float8,COALESCE(NULLIF(i.material_loss_rate,0),v.material_loss_rate,0)::float8,v.output_qty::float8,v.output_unit,COALESCE(source.name,''),
  (SELECT count(*) FROM %[1]s.production_bom_version_items x WHERE x.version_id=v.id AND x.variant_id=0 AND (x.ratio_pct>0 OR x.qty_per_unit>0))
  FROM %[1]s.production_bom_output_bindings b JOIN %[1]s.production_boms bom ON bom.id=b.bom_id AND bom.status='active' AND bom.output_type='material' AND bom.output_material_id=b.output_id JOIN %[1]s.production_bom_versions v ON v.id=b.bom_version_id AND v.bom_id=bom.id AND v.status='published'
  JOIN %[1]s.production_bom_version_items i ON i.version_id=v.id AND i.variant_id=0
  LEFT JOIN %[1]s.materials source ON i.component_type='material' AND source.id=i.material_id AND source.deprecated_at IS NULL
  AND CASE WHEN $3 THEN source.owner_customer_id=$2 AND source.is_customer_supplied AND NOT source.is_semi_finished
    AND source.id<>b.output_id AND lower(trim(source.unit)) IN ('kg','g','千克','克','公斤')
    ELSE source.is_semi_finished AND source.owner_customer_id IN (0,$2) END
  LEFT JOIN %[1]s.products p ON p.id=i.component_product_id AND p.customer_id=$2 AND p.active
  JOIN %[1]s.materials m ON m.id=b.output_id AND m.owner_customer_id=$2 AND m.deprecated_at IS NULL
  WHERE b.output_type='material' AND b.output_id=$1 AND b.is_default
  AND (NOT $3 OR (m.is_semi_finished AND NOT m.is_customer_supplied AND source.id IS NOT NULL AND i.component_product_id=0 AND i.component_bom_spec_id=0))
  AND ((i.component_type IN ('product','finished_product') AND p.id IS NOT NULL AND i.component_bom_spec_id>0) OR source.id IS NOT NULL) ORDER BY i.id LIMIT 1`, r.schema), id, customerID, customerInput).Scan(&supplierID, &supplierSpec, &materialID, &consume, &qty, &ratio, &loss, &outputQty, &unit, &inputName, &components)
	if err == pgx.ErrNoRows {
		return processingIntermediateRecipe{}, nil
	}
	if err != nil {
		return processingIntermediateRecipe{}, err
	}
	if components != 1 || loss < 0 || loss >= 1 || (customerInput && (outputQty <= 0 || portalProcessingWeightUnitGrams(unit) <= 0)) {
		return processingIntermediateRecipe{}, nil
	}
	if consume == "ratio_pct" && ratio == 100 {
		outputPerInput = 1 - loss
	} else if qty > 0 && portalProcessingWeightUnitGrams(consume) > 0 && portalProcessingWeightUnitGrams(unit) > 0 {
		outputPerInput = outputQty * portalProcessingWeightUnitGrams(unit) / (qty * portalProcessingWeightUnitGrams(consume)) * (1 - loss)
	} else {
		return processingIntermediateRecipe{}, nil
	}
	return processingIntermediateRecipe{inputName: inputName, product: supplierID, spec: supplierSpec, material: materialID, factor: outputPerInput}, nil
}

const processingFutureBalance = `greatest(0,i.target_qty-coalesce(inbound.qty,0)-coalesce(shipping.qty,0)-coalesce(used.qty,0))`

var processingFutureBalanceJoins = `
 LEFT JOIN LATERAL (
  SELECT SUM(CASE WHEN lower(i.inventory_unit) IN ('kg','千克','公斤') AND si.qty_g>0 THEN si.qty_g/1000.0
         WHEN lower(i.inventory_unit) IN ('g','克') AND si.qty_g>0 THEN si.qty_g ELSE si.qty_units END) qty
  FROM %[1]s.stock_entries se
  JOIN %[1]s.stock_entry_items si ON si.stock_entry_id=se.id AND si.item_type='finished_product' AND si.product_id=i.product_id
     AND si.bom_spec_id=i.bom_spec_id AND si.owner_customer_id=$1
     AND (coalesce((to_jsonb(si)->>'bom_variant_id')::bigint,0)=0 OR (to_jsonb(si)->>'bom_variant_id')::bigint=i.bom_variant_id)
     AND (coalesce(to_jsonb(si)->>'to_warehouse','')='' OR to_jsonb(si)->>'to_warehouse'=i.target_warehouse)
  WHERE i.linked_work_order_id>0 AND se.work_order_id=i.linked_work_order_id AND se.status='submitted' AND NOT se.is_return
    AND (se.purpose='manufacture' OR se.entry_type='finished_receipt')
 ) inbound ON true
 LEFT JOIN LATERAL (
  SELECT SUM(greatest(0,reserved_qty-greatest(converted_qty,converted_native_qty)-released_qty)) qty
  FROM %[1]s.customer_processing_output_reservations WHERE processing_request_item_id=i.id AND status IN ('reserved','partially_converted')
 ) shipping ON true
 LEFT JOIN LATERAL (
  SELECT SUM(greatest(0,` + customerstock.ProcessingSourceQuantitySQL("v", "required", "i.inventory_unit") + `-v.source_received_qty)) qty
  FROM %[1]s.customer_processing_supply_reservations v WHERE supplier_request_item_id=i.id AND status IN ('reserved','partially_converted')
 ) used ON true`

func (r Repository) processingVirtualSourcesTx(ctx context.Context, tx pgx.Tx, customerID, id int64, kind string, specID int64) ([]processingAvailabilitySource, error) {
	supplierID, supplierSpec := id, specID
	outputPerInput := float64(1)
	if kind != "finished_product" {
		recipe, err := r.processingIntermediateRecipeTx(ctx, tx, customerID, id)
		if err != nil || recipe.product <= 0 || recipe.factor <= 0 {
			return nil, err
		}
		supplierID, supplierSpec, outputPerInput = recipe.product, recipe.spec, recipe.factor
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT i.id,i.inventory_unit,i.target_warehouse,
 `+processingFutureBalance+`::float8
 FROM %[1]s.processing_job_request_items i JOIN %[1]s.processing_job_requests r ON r.id=i.request_id AND r.customer_id=$1 AND r.material_reservation_validated
 LEFT JOIN %[1]s.work_orders w ON w.id=i.linked_work_order_id
`+processingFutureBalanceJoins+`
 WHERE i.product_id=$2 AND i.bom_spec_id=$3 AND i.status NOT IN ('cancelled','completed') AND r.status NOT IN ('cancelled','completed') AND coalesce(w.status,'') NOT IN ('completed','cancelled','stopped') ORDER BY r.created_at,i.id`, r.schema), customerID, supplierID, supplierSpec)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []processingAvailabilitySource
	for rows.Next() {
		s := processingAvailabilitySource{SupplierProductID: supplierID, SupplierSpecID: supplierSpec, SourceCustomerID: customerID, OwnerType: "virtual"}
		var unit string
		var qty float64
		if err := rows.Scan(&s.SupplierItemID, &unit, &s.WarehouseCode, &qty); err != nil {
			return nil, err
		}
		factor := portalProcessingWeightUnitGrams(strings.TrimSpace(unit))
		if factor > 0 {
			s.SourceGramsPerUnit = factor
			s.SupplierUnitFactor = factor * outputPerInput
			s.AvailableG = int64(math.Floor(qty*s.SupplierUnitFactor + 1e-8))
		} else if kind == "finished_product" {
			s.SupplierUnitFactor = 1
			s.AvailableUnits = int64(math.Floor(qty))
		}
		if s.AvailableG > 0 || s.AvailableUnits > 0 {
			out = append(out, s)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if kind != "finished_product" {
		// Warehouse stock can supply the first selected operation without an open upstream job.
		real, _, e := r.processingScopedSupplyTx(ctx, tx, customerID, supplierID, "finished_product", supplierSpec, 0, false)
		if e != nil {
			return nil, e
		}
		for _, stock := range real {
			if stock.OwnerType != "customer" || stock.AvailableG <= 0 {
				continue
			}
			grams := int64(math.Floor(float64(stock.AvailableG)*outputPerInput + 1e-8))
			if grams <= 0 {
				continue
			}
			stock.OwnerType = "virtual"
			stock.Grounded = true
			stock.SupplierProductID = supplierID
			stock.SupplierSpecID = supplierSpec
			stock.SupplierUnitFactor = outputPerInput
			stock.AvailableG = grams
			stock.AvailableUnits = 0
			out = append(out, stock)
		}
		// Physical roast has priority over another order's future roast.
		sort.SliceStable(out, func(i, j int) bool { return out[i].Grounded && !out[j].Grounded })
	}
	return out, nil
}

func (r Repository) reserveProcessingVirtualSourceTx(ctx context.Context, tx pgx.Tx, customerID, consumerItemID int64, need production.CustomerProcessingNeed, s processingAvailabilitySource) error {
	// Re-read after earlier rows in this request. Different stage projections may
	// describe the same physical future output and must share the supplier budget.
	var options []processingAvailabilitySource
	var err error
	if s.StockInputType == customerMaterialInput {
		recipe, e := r.intermediateRecipeTx(ctx, tx, customerID, need.MaterialID, true)
		if e != nil {
			return e
		}
		if recipe.material != s.SupplierMaterialID || recipe.factor != s.SupplierUnitFactor {
			return app.ErrProcessingStockRouteUnavailable
		}
		options, _, err = r.processingCustomerInputSourcesTx(ctx, tx, customerID, recipe, true, nil)
	} else if s.StockInputType != "" {
		source := app.ProcessingStockSource{SupplierRequestItemID: s.SupplierItemID, InventoryType: s.StockInputType, ItemID: s.SupplierProductID, ProductID: s.SupplierProductID, BomSpecID: s.SupplierSpecID, BomVariantID: s.SupplierVariantID}
		if s.SupplierMaterialID > 0 {
			source.ItemID = s.SupplierMaterialID
		}
		options, _, err = r.processingStockSupplyTx(ctx, tx, customerID, need, processingStockBinding{Source: source, Grounded: s.Grounded || need.ComponentType == "material"}, true)
	} else {
		options, err = r.processingVirtualSourcesTx(ctx, tx, customerID, need.MaterialID, need.ComponentType, need.ComponentBOMSpecID)
	}
	if err != nil {
		return err
	}
	enough := false
	for _, v := range options {
		if v.SupplierItemID == s.SupplierItemID && v.Grounded == s.Grounded && v.WarehouseCode == s.WarehouseCode && v.AvailableG >= s.AvailableG && v.AvailableUnits >= s.AvailableUnits {
			enough = true
			break
		}
	}
	if !enough {
		return fmt.Errorf("上游工单可预订数量已变化，请重新试算")
	}
	received := float64(0)
	var supplier any = s.SupplierItemID
	if s.Grounded {
		supplier = nil
		received = math.Ceil(float64(s.AvailableG)/s.SupplierUnitFactor - 1e-8)
	}
	var reservationID int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %[1]s.customer_processing_supply_reservations(customer_id,supplier_request_item_id,consumer_request_item_id,component_type,component_id,component_bom_spec_id,supplier_product_id,supplier_bom_spec_id,supplier_unit_factor,required_g,required_units,source_received_qty,source_warehouse,supplier_bom_variant_id,supplier_material_id)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15) RETURNING id`, r.schema), customerID, supplier, consumerItemID, need.ComponentType, need.MaterialID, need.ComponentBOMSpecID, s.SupplierProductID, s.SupplierSpecID, s.SupplierUnitFactor, s.AvailableG, s.AvailableUnits, received, s.WarehouseCode, s.SupplierVariantID, s.SupplierMaterialID).Scan(&reservationID)
	if err == nil && s.Grounded {
		_, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.customer_processing_supply_batch_holds(reservation_id,stock_batch_id,warehouse,source_g)VALUES($1,0,$2,$3)`, r.schema), reservationID, s.WarehouseCode, int64(received))
	}
	return err
}

// Different components in one request can draw on the same roast. Carry its
// source-unit balance between BOM lines so preview and submission agree.
type processingPreviewBudget map[string]float64

func (used processingPreviewBudget) available(sources []processingAvailabilitySource, id, spec int64, kind string, needG, needN int64) (removedG, removedN, virtualG, virtualN int64) {
	for i := range sources {
		s := &sources[i]
		key := ""
		factor := s.SupplierUnitFactor
		switch {
		case s.SupplierItemID > 0:
			key = fmt.Sprintf("request/%d", s.SupplierItemID)
		case s.Grounded && s.SupplierMaterialID > 0:
			key = fmt.Sprintf("material/%d/%d/%s", s.SourceCustomerID, s.SupplierMaterialID, s.WarehouseCode)
		case kind == "material" && !s.Grounded && s.OwnerType != "virtual":
			key = fmt.Sprintf("material/%d/%d/%s", s.SourceCustomerID, id, s.WarehouseCode)
			factor = 1
		case s.Grounded:
			key = fmt.Sprintf("stored/%d/%d/%d/%s", s.SourceCustomerID, s.SupplierProductID, s.SupplierSpecID, s.WarehouseCode)
		case kind == "finished_product":
			key = fmt.Sprintf("stored/%d/%d/%d/%s", s.SourceCustomerID, id, spec, s.WarehouseCode)
			factor = 1
		}
		if key != "" && factor > 0 {
			oldG, oldN := s.AvailableG, s.AvailableUnits
			nativeGrams := s.SourceGramsPerUnit
			if nativeGrams <= 0 {
				nativeGrams = 1
			}
			s.RawAvailableG = nonnegativeInt64(s.RawAvailableG - int64(math.Round(used[key]*nativeGrams)))
			s.AvailableG = nonnegativeInt64(oldG - int64(math.Ceil(used[key]*factor-1e-8)))
			s.AvailableUnits = nonnegativeInt64(oldN - int64(math.Ceil(used[key]-1e-8)))
			removedG += oldG - s.AvailableG
			removedN += oldN - s.AvailableUnits
			if s.OwnerType == "virtual" {
				virtualG += oldG - s.AvailableG
				virtualN += oldN - s.AvailableUnits
			}
			occupied := float64(minInt64(needG, s.AvailableG))/factor + float64(minInt64(needN, s.AvailableUnits))
			if s.Grounded || s.SupplierItemID > 0 {
				occupied = math.Ceil(occupied*nativeGrams-1e-8) / nativeGrams
			}
			used[key] += occupied
		}
		needG -= minInt64(needG, s.AvailableG)
		needN -= minInt64(needN, s.AvailableUnits)
	}
	return
}
